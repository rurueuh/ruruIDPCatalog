#!/bin/sh
set -eu

root=/usr/share/nginx/html

check() {
  case "$2" in
    *[!A-Za-z0-9:/._-]*)
      echo "$1 holds characters that are not allowed in a URL" >&2
      exit 1
      ;;
  esac
}

ws="${EXCALIDRAW_WS_SERVER_URL:-}"
get="${EXCALIDRAW_BACKEND_GET_URL:-/api/v2/}"
post="${EXCALIDRAW_BACKEND_POST_URL:-/api/v2/post/}"
ai="${EXCALIDRAW_AI_BACKEND:-/api/ai}"

check EXCALIDRAW_WS_SERVER_URL "$ws"
check EXCALIDRAW_BACKEND_GET_URL "$get"
check EXCALIDRAW_BACKEND_POST_URL "$post"
check EXCALIDRAW_AI_BACKEND "$ai"

find "$root" -type f \( -name '*.js' -o -name '*.html' \) -exec sed -i \
  -e "s|__EXCALIDRAW_WS_SERVER_URL__|$ws|g" \
  -e "s|__EXCALIDRAW_BACKEND_GET_URL__|$get|g" \
  -e "s|__EXCALIDRAW_BACKEND_POST_URL__|$post|g" \
  -e "s|__EXCALIDRAW_AI_BACKEND__|$ai|g" \
  {} +
