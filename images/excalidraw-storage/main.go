package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

const (
	maxScene = 8 << 20
	maxFile  = 4 << 20
)

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type store struct {
	root    string
	minFree float64
	mu      sync.Mutex
}

func (s *store) path(parts ...string) string {
	return filepath.Join(append([]string{s.root}, parts...)...)
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		w.Write([]byte(`{"error_class":"RequestTooLargeError"}`))
		return nil, false
	}
	if err != nil || len(data) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return nil, false
	}
	return data, true
}

func etag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func newID() (string, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func serveFile(w http.ResponseWriter, path, contentType string, cache bool) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, nil)
		return
	}
	if err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	if cache {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("ETag", etag(data))
	}
	w.Write(data)
}

func (s *store) postShare(w http.ResponseWriter, r *http.Request) {
	if s.full() {
		http.Error(w, "storage full", http.StatusInsufficientStorage)
		return
	}
	data, ok := readBody(w, r, maxScene)
	if !ok {
		return
	}
	id, err := newID()
	if err == nil {
		err = write(s.path("links", id), data)
	}
	if err != nil {
		log.Printf("save share link: %v", err)
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"id": id})
}

func (s *store) getShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	serveFile(w, s.path("links", id), "application/octet-stream", true)
}

func filesKind(kind string) bool {
	return kind == "rooms" || kind == "shareLinks"
}

func (s *store) putFile(w http.ResponseWriter, r *http.Request) {
	kind, parent, id := r.PathValue("kind"), r.PathValue("parent"), r.PathValue("id")
	if !filesKind(kind) || !validID.MatchString(parent) || !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if s.full() {
		http.Error(w, "storage full", http.StatusInsufficientStorage)
		return
	}
	data, ok := readBody(w, r, maxFile)
	if !ok {
		return
	}
	path := s.path("files", kind, parent, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(path); err == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := write(path, data); err != nil {
		log.Printf("save file: %v", err)
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *store) getFile(w http.ResponseWriter, r *http.Request) {
	kind, parent, id := r.PathValue("kind"), r.PathValue("parent"), r.PathValue("id")
	if !filesKind(kind) || !validID.MatchString(parent) || !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	serveFile(w, s.path("files", kind, parent, id), "application/octet-stream", true)
}

func (s *store) getRoom(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	serveFile(w, s.path("rooms", id), "application/json", false)
}

func (s *store) putRoom(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if s.full() {
		http.Error(w, "storage full", http.StatusInsufficientStorage)
		return
	}
	data, ok := readBody(w, r, maxScene)
	if !ok {
		return
	}
	var scene struct {
		SceneVersion *int64 `json:"sceneVersion"`
		IV           string `json:"iv"`
		Ciphertext   string `json:"ciphertext"`
	}
	if json.Unmarshal(data, &scene) != nil || scene.SceneVersion == nil || scene.IV == "" || scene.Ciphertext == "" {
		http.Error(w, "not a scene", http.StatusBadRequest)
		return
	}
	path := s.path("rooms", id)
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	if m := r.Header.Get("If-Match"); m != "" && (!exists || m != etag(current)) {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if r.Header.Get("If-None-Match") == "*" && exists {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if err := write(path, data); err != nil {
		log.Printf("save room: %v", err)
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("ETag", etag(data))
	w.WriteHeader(http.StatusOK)
}

func (s *store) sweep(maxAge time.Duration) {
	cutoff := time.Now().Add(-maxAge)
	rooms, _ := os.ReadDir(s.path("rooms"))
	for _, e := range rooms {
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		s.mu.Lock()
		os.Remove(s.path("rooms", e.Name()))
		os.RemoveAll(s.path("files", "rooms", e.Name()))
		s.mu.Unlock()
		log.Printf("removed room %s, unused since %s", e.Name(), info.ModTime().Format(time.DateOnly))
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	s := &store{root: env("STORAGE_DIR", "/data")}
	free, err := strconv.ParseFloat(env("STORAGE_MIN_FREE", "0.1"), 64)
	if err != nil {
		log.Fatalf("STORAGE_MIN_FREE: %v", err)
	}
	s.minFree = free
	days, err := strconv.Atoi(env("ROOM_RETENTION_DAYS", "90"))
	if err != nil {
		log.Fatalf("ROOM_RETENTION_DAYS: %v", err)
	}
	if err := os.MkdirAll(s.root, 0o750); err != nil {
		log.Fatal(err)
	}
	if days > 0 {
		go func() {
			for {
				s.sweep(time.Duration(days) * 24 * time.Hour)
				time.Sleep(6 * time.Hour)
			}
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/post/", s.postShare)
	mux.HandleFunc("GET /api/v2/{id}", s.getShare)
	mux.HandleFunc("PUT /storage/files/{kind}/{parent}/{id}", s.putFile)
	mux.HandleFunc("GET /storage/files/{kind}/{parent}/{id}", s.getFile)
	mux.HandleFunc("GET /storage/rooms/{id}", s.getRoom)
	mux.HandleFunc("PUT /storage/rooms/{id}", s.putRoom)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	addr := ":" + env("PORT", "8080")
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: time.Minute}
	log.Printf("excalidraw storage on %s, data in %s", addr, s.root)
	log.Fatal(srv.ListenAndServe())
}
