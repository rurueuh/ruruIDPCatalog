FROM node:26-alpine AS build
RUN apk add --no-cache git
RUN git init -q /src && cd /src && git fetch -q --depth 1 https://github.com/excalidraw/excalidraw-room.git 03ff435860b508d7cd9e005cfc90f7977ae2a593 && git checkout -q FETCH_HEAD && rm -rf .git package.json yarn.lock
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-fund --no-audit && npx tsc && npm prune --omit=dev --no-fund --no-audit

FROM gcr.io/distroless/nodejs26-debian13
WORKDIR /excalidraw-room
COPY --from=build /src/LICENSE ./
COPY --from=build /src/node_modules ./node_modules
COPY --from=build /src/dist ./dist
COPY start.js ./
EXPOSE 80
CMD ["start.js"]
