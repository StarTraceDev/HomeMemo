FROM node:24-bookworm-slim AS ui
WORKDIR /build/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY web/index.html web/tsconfig.json web/vite.config.ts ./
COPY web/src/ src/
COPY web/public/ public/
RUN npm run build

FROM golang:1.26-bookworm AS build
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/homememo/ cmd/homememo/
COPY internal/ internal/
COPY migrations/ migrations/
COPY web/assets.go web/
COPY --from=ui /build/web/dist/ web/dist/
# Only the container listens on its bridge. Compose publishes on host loopback.
RUN CGO_ENABLED=1 go build -trimpath -tags sqlite_fts5,production \
    -ldflags="-s -w -X main.listenAddress=:8787" -o /homememo ./cmd/homememo

FROM debian:bookworm-slim
COPY --from=build /homememo /usr/local/bin/homememo
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/homememo", "-settings", "/store/settings"]
