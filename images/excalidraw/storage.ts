import { reconcileElements } from "@excalidraw/excalidraw";
import type {
  ExcalidrawElement,
  FileId,
  OrderedExcalidrawElement,
} from "@excalidraw/excalidraw/element/types";
import { getSceneVersion } from "@excalidraw/excalidraw/element";
import type Portal from "../collab/Portal";
import { restoreElements } from "@excalidraw/excalidraw/data/restore";
import type {
  AppState,
  BinaryFileData,
  BinaryFileMetadata,
  DataURL,
} from "@excalidraw/excalidraw/types";
import { decompressData } from "@excalidraw/excalidraw/data/encode";
import {
  encryptData,
  decryptData,
} from "@excalidraw/excalidraw/data/encryption";
import { MIME_TYPES } from "@excalidraw/excalidraw/constants";
import type { SyncableExcalidrawElement } from ".";
import { getSyncableElements } from ".";
import { initializeApp } from "firebase/app";
import { getStorage } from "firebase/storage";
import type { Socket } from "socket.io-client";
import type { RemoteExcalidrawElement } from "@excalidraw/excalidraw/data/reconcile";

const STORAGE_URL = "__EXCALIDRAW_STORAGE_URL__".replace(/\/+$/, "");

export const loadFirebaseStorage = async () => {
  return getStorage(initializeApp({}));
};

type StoredScene = {
  sceneVersion: number;
  iv: string;
  ciphertext: string;
};

const toBase64 = (bytes: Uint8Array) => {
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary);
};

const fromBase64 = (value: string) =>
  Uint8Array.from(atob(value), (c) => c.charCodeAt(0));

const cleanPrefix = (prefix: string) => prefix.replace(/^\/+/, "");

const encryptElements = async (
  key: string,
  elements: readonly ExcalidrawElement[],
) => {
  const encoded = new TextEncoder().encode(JSON.stringify(elements));
  const { encryptedBuffer, iv } = await encryptData(key, encoded);
  return { ciphertext: encryptedBuffer, iv };
};

const decryptElements = async (
  data: StoredScene,
  roomKey: string,
): Promise<readonly ExcalidrawElement[]> => {
  const decrypted = await decryptData(
    fromBase64(data.iv),
    fromBase64(data.ciphertext),
    roomKey,
  );
  return JSON.parse(new TextDecoder("utf-8").decode(new Uint8Array(decrypted)));
};

const createSceneDocument = async (
  elements: readonly SyncableExcalidrawElement[],
  roomKey: string,
): Promise<StoredScene> => {
  const { ciphertext, iv } = await encryptElements(roomKey, elements);
  return {
    sceneVersion: getSceneVersion(elements),
    ciphertext: toBase64(new Uint8Array(ciphertext)),
    iv: toBase64(iv),
  };
};

class SceneVersionCache {
  private static cache = new WeakMap<Socket, number>();
  static get = (socket: Socket) => SceneVersionCache.cache.get(socket);
  static set = (
    socket: Socket,
    elements: readonly SyncableExcalidrawElement[],
  ) => {
    SceneVersionCache.cache.set(socket, getSceneVersion(elements));
  };
}

export const isSavedToFirebase = (
  portal: Portal,
  elements: readonly ExcalidrawElement[],
): boolean => {
  if (portal.socket && portal.roomId && portal.roomKey) {
    return SceneVersionCache.get(portal.socket) === getSceneVersion(elements);
  }
  return true;
};

export const saveFilesToFirebase = async ({
  prefix,
  files,
}: {
  prefix: string;
  files: { id: FileId; buffer: Uint8Array }[];
}) => {
  const erroredFiles: FileId[] = [];
  const savedFiles: FileId[] = [];

  await Promise.all(
    files.map(async ({ id, buffer }) => {
      try {
        const response = await fetch(
          `${STORAGE_URL}/storage/${cleanPrefix(prefix)}/${id}`,
          { method: "PUT", body: buffer },
        );
        if (!response.ok) {
          throw new Error(`storage answered ${response.status}`);
        }
        savedFiles.push(id);
      } catch (error: any) {
        erroredFiles.push(id);
      }
    }),
  );

  return { savedFiles, erroredFiles };
};

const fetchScene = async (roomId: string) => {
  const response = await fetch(`${STORAGE_URL}/storage/rooms/${roomId}`, {
    cache: "no-store",
  });
  if (response.status === 404) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`storage answered ${response.status}`);
  }
  return {
    scene: (await response.json()) as StoredScene,
    etag: response.headers.get("ETag"),
  };
};

export const saveToFirebase = async (
  portal: Portal,
  elements: readonly SyncableExcalidrawElement[],
  appState: AppState,
) => {
  const { roomId, roomKey, socket } = portal;
  if (!roomId || !roomKey || !socket || isSavedToFirebase(portal, elements)) {
    return null;
  }

  for (let attempt = 0; attempt < 5; attempt++) {
    const previous = await fetchScene(roomId);
    let storedScene: StoredScene;
    if (!previous) {
      storedScene = await createSceneDocument(elements, roomKey);
    } else {
      const prevStoredElements = getSyncableElements(
        restoreElements(await decryptElements(previous.scene, roomKey), null),
      );
      const reconciledElements = getSyncableElements(
        reconcileElements(
          elements,
          prevStoredElements as OrderedExcalidrawElement[] as RemoteExcalidrawElement[],
          appState,
        ),
      );
      storedScene = await createSceneDocument(reconciledElements, roomKey);
    }

    const headers: Record<string, string> = {
      "Content-Type": "application/json",
    };
    if (previous?.etag) {
      headers["If-Match"] = previous.etag;
    } else {
      headers["If-None-Match"] = "*";
    }
    const response = await fetch(`${STORAGE_URL}/storage/rooms/${roomId}`, {
      method: "PUT",
      headers,
      body: JSON.stringify(storedScene),
    });
    if (response.status === 412) {
      continue;
    }
    if (!response.ok) {
      throw new Error(`storage answered ${response.status}`);
    }

    const storedElements = getSyncableElements(
      restoreElements(await decryptElements(storedScene, roomKey), null),
    );
    SceneVersionCache.set(socket, storedElements);
    return storedElements;
  }
  throw new Error("the room changed too often while saving, try again");
};

export const loadFromFirebase = async (
  roomId: string,
  roomKey: string,
  socket: Socket | null,
): Promise<readonly SyncableExcalidrawElement[] | null> => {
  const stored = await fetchScene(roomId);
  if (!stored) {
    return null;
  }
  const elements = getSyncableElements(
    restoreElements(await decryptElements(stored.scene, roomKey), null),
  );
  if (socket) {
    SceneVersionCache.set(socket, elements);
  }
  return elements;
};

export const loadFilesFromFirebase = async (
  prefix: string,
  decryptionKey: string,
  filesIds: readonly FileId[],
) => {
  const loadedFiles: BinaryFileData[] = [];
  const erroredFiles = new Map<FileId, true>();

  await Promise.all(
    [...new Set(filesIds)].map(async (id) => {
      try {
        const response = await fetch(
          `${STORAGE_URL}/storage/${cleanPrefix(prefix)}/${id}`,
        );
        if (response.status < 400) {
          const arrayBuffer = await response.arrayBuffer();
          const { data, metadata } = await decompressData<BinaryFileMetadata>(
            new Uint8Array(arrayBuffer),
            { decryptionKey },
          );
          const dataURL = new TextDecoder().decode(data) as DataURL;
          loadedFiles.push({
            mimeType: metadata.mimeType || MIME_TYPES.binary,
            id,
            dataURL,
            created: metadata?.created || Date.now(),
            lastRetrieved: metadata?.created || Date.now(),
          });
        } else {
          erroredFiles.set(id, true);
        }
      } catch (error: any) {
        erroredFiles.set(id, true);
        console.error(error);
      }
    }),
  );

  return { loadedFiles, erroredFiles };
};
