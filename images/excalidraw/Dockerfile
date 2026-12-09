ARG VERSION

FROM node:26-bookworm AS build
ARG VERSION
RUN git clone --depth 1 --branch "v${VERSION}" https://github.com/excalidraw/excalidraw.git /src
WORKDIR /src
COPY build.env /tmp/build.env
COPY storage.ts excalidraw-app/data/firebase.ts
RUN grep -o '^[A-Z0-9_]*' /tmp/build.env | while read -r key; do sed -i "/^${key}=/d" .env.production; done \
 && cat /tmp/build.env >> .env.production
RUN yarn --network-timeout 600000 && yarn build:app:docker

FROM nginx:1.27-alpine
COPY --from=build /src/excalidraw-app/build /usr/share/nginx/html
COPY --from=build /src/packages/excalidraw/fonts/Assistant /usr/share/nginx/html/fonts/Assistant
RUN cd /usr/share/nginx/html  && grep -rl 'excalidraw.nyc3.cdn.digitaloceanspaces.com/oss/' . | xargs -r sed -i 's|https://excalidraw.nyc3.cdn.digitaloceanspaces.com/oss/|/|g'  && sed -i 's|https://scripts.simpleanalyticscdn.com/latest.js|/noop.js|g' index.html  && : > noop.js  && ! grep -rlE 'digitaloceanspaces|simpleanalyticscdn' .
COPY default.conf /etc/nginx/conf.d/default.conf
COPY runtime-config.sh /docker-entrypoint.d/40-runtime-config.sh
RUN chmod +x /docker-entrypoint.d/40-runtime-config.sh
HEALTHCHECK CMD wget -q -O /dev/null http://localhost || exit 1
