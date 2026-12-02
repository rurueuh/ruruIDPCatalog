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
storage="${EXCALIDRAW_STORAGE_URL:-}"
backend="${EXCALIDRAW_STORAGE_BACKEND:-}"

check EXCALIDRAW_WS_SERVER_URL "$ws"
check EXCALIDRAW_BACKEND_GET_URL "$get"
check EXCALIDRAW_BACKEND_POST_URL "$post"
check EXCALIDRAW_AI_BACKEND "$ai"
check EXCALIDRAW_STORAGE_URL "$storage"
check EXCALIDRAW_STORAGE_BACKEND "$backend"

find "$root" -type f \( -name '*.js' -o -name '*.html' \) -exec sed -i \
  -e "s|__EXCALIDRAW_WS_SERVER_URL__|$ws|g" \
  -e "s|__EXCALIDRAW_BACKEND_GET_URL__|$get|g" \
  -e "s|__EXCALIDRAW_BACKEND_POST_URL__|$post|g" \
  -e "s|__EXCALIDRAW_AI_BACKEND__|$ai|g" \
  -e "s|__EXCALIDRAW_STORAGE_URL__|$storage|g" \
  {} +

mkdir -p /etc/nginx/storage.d
rm -f /etc/nginx/storage.d/proxy.conf
if [ -n "$backend" ]; then
  case "$backend" in
    http://*|https://*) ;;
    *)
      echo "EXCALIDRAW_STORAGE_BACKEND must start with http:// or https://" >&2
      exit 1
      ;;
  esac
  ns=$(awk '$1 == "nameserver" { print $2; exit }' /etc/resolv.conf)
  case "$ns" in
    *:*) ns="[$ns]" ;;
  esac
  cat > /etc/nginx/storage.d/proxy.conf <<EOF
resolver ${ns:-127.0.0.11} valid=30s;
set \$storage_backend ${backend%/};

location /api/v2/ {
    client_max_body_size 10m;
    proxy_pass \$storage_backend;
}

location /storage/ {
    client_max_body_size 10m;
    proxy_pass \$storage_backend;
}
EOF
fi
