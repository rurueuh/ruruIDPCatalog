package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) (*store, *httptest.Server) {
	s := &store{root: t.TempDir()}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/post/", s.postShare)
	mux.HandleFunc("GET /api/v2/{id}", s.getShare)
	mux.HandleFunc("PUT /storage/files/{kind}/{parent}/{id}", s.putFile)
	mux.HandleFunc("GET /storage/files/{kind}/{parent}/{id}", s.getFile)
	mux.HandleFunc("GET /storage/rooms/{id}", s.getRoom)
	mux.HandleFunc("PUT /storage/rooms/{id}", s.putRoom)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return s, srv
}

func do(t *testing.T, method, url string, body []byte, header map[string]string) (*http.Response, []byte) {
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	out.ReadFrom(resp.Body)
	return resp, out.Bytes()
}

func TestShareLink(t *testing.T) {
	_, srv := testServer(t)
	resp, body := do(t, "POST", srv.URL+"/api/v2/post/", []byte("encrypted"), nil)
	var res struct{ ID string }
	if resp.StatusCode != 200 || json.Unmarshal(body, &res) != nil || res.ID == "" {
		t.Fatalf("post = %d %s", resp.StatusCode, body)
	}
	if resp, body = do(t, "GET", srv.URL+"/api/v2/"+res.ID, nil, nil); resp.StatusCode != 200 || string(body) != "encrypted" {
		t.Errorf("get = %d %s", resp.StatusCode, body)
	}
	if resp, _ = do(t, "GET", srv.URL+"/api/v2/..%2Fetc", nil, nil); resp.StatusCode != 404 {
		t.Errorf("traversal = %d", resp.StatusCode)
	}
	if resp, body = do(t, "POST", srv.URL+"/api/v2/post/", bytes.Repeat([]byte("x"), maxScene+1), nil); resp.StatusCode != 413 || !strings.Contains(string(body), "RequestTooLargeError") {
		t.Errorf("too large = %d %s", resp.StatusCode, body)
	}
}

func TestFilesAreWrittenOnce(t *testing.T) {
	_, srv := testServer(t)
	url := srv.URL + "/storage/files/rooms/abc123/file1"
	if resp, _ := do(t, "PUT", url, []byte("first"), nil); resp.StatusCode != 201 {
		t.Fatalf("put = %d", resp.StatusCode)
	}
	if resp, _ := do(t, "PUT", url, []byte("second"), nil); resp.StatusCode != 200 {
		t.Errorf("second put = %d", resp.StatusCode)
	}
	if _, body := do(t, "GET", url, nil, nil); string(body) != "first" {
		t.Errorf("a stored file was replaced: %s", body)
	}
	if resp, _ := do(t, "PUT", srv.URL+"/storage/files/other/abc/file1", []byte("x"), nil); resp.StatusCode != 404 {
		t.Errorf("unknown kind = %d", resp.StatusCode)
	}
}

func TestRoomVersions(t *testing.T) {
	_, srv := testServer(t)
	url := srv.URL + "/storage/rooms/room1"
	scene := func(v int) []byte {
		b, _ := json.Marshal(map[string]any{"sceneVersion": v, "iv": "aXY=", "ciphertext": "Y3Q="})
		return b
	}
	if resp, _ := do(t, "GET", url, nil, nil); resp.StatusCode != 404 {
		t.Fatalf("missing room = %d", resp.StatusCode)
	}
	resp, _ := do(t, "PUT", url, scene(1), map[string]string{"If-None-Match": "*"})
	if resp.StatusCode != 200 {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	first := resp.Header.Get("ETag")
	if resp, _ := do(t, "PUT", url, scene(2), map[string]string{"If-None-Match": "*"}); resp.StatusCode != 412 {
		t.Errorf("second create = %d", resp.StatusCode)
	}
	if resp, _ := do(t, "PUT", url, scene(2), map[string]string{"If-Match": first}); resp.StatusCode != 200 {
		t.Errorf("update = %d", resp.StatusCode)
	}
	if resp, _ := do(t, "PUT", url, scene(3), map[string]string{"If-Match": first}); resp.StatusCode != 412 {
		t.Errorf("stale update = %d", resp.StatusCode)
	}
	resp, body := do(t, "GET", url, nil, nil)
	if !strings.Contains(string(body), `"sceneVersion":2`) || resp.Header.Get("ETag") == first {
		t.Errorf("room = %s etag %s", body, resp.Header.Get("ETag"))
	}
	if resp, _ := do(t, "PUT", url, []byte(`{"hello":1}`), nil); resp.StatusCode != 400 {
		t.Errorf("not a scene = %d", resp.StatusCode)
	}
}

func TestSweepRemovesOldRooms(t *testing.T) {
	s, srv := testServer(t)
	do(t, "PUT", srv.URL+"/storage/rooms/old", []byte(`{"sceneVersion":1,"iv":"a","ciphertext":"b"}`), nil)
	do(t, "PUT", srv.URL+"/storage/files/rooms/old/f", []byte("x"), nil)
	do(t, "PUT", srv.URL+"/storage/rooms/new", []byte(`{"sceneVersion":1,"iv":"a","ciphertext":"b"}`), nil)
	past := time.Now().Add(-100 * 24 * time.Hour)
	os.Chtimes(s.path("rooms", "old"), past, past)
	s.sweep(90 * 24 * time.Hour)
	if _, err := os.Stat(s.path("rooms", "old")); err == nil {
		t.Errorf("old room kept")
	}
	if _, err := os.Stat(s.path("files", "rooms", "old")); err == nil {
		t.Errorf("old room files kept")
	}
	if _, err := os.Stat(s.path("rooms", "new")); err != nil {
		t.Errorf("recent room removed")
	}
}
