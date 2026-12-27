FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /excalidraw-storage .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /excalidraw-storage /excalidraw-storage
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/excalidraw-storage"]
