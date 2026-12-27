# ── Stage 1: build ───────────────────────────────────────────
FROM golang:1.27-alpine AS build
WORKDIR /src

# dependencies first, so this layer is cached between builds
COPY go.mod go.sum ./
RUN go mod download

# then the source code
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ── Stage 2: run ─────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]