# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM oven/bun:1.4.4-alpine AS frontend-builder
WORKDIR /workspace/frontend

COPY frontend/package.json frontend/bun.lock ./
RUN bun ci

COPY frontend/ ./
RUN bun run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS backend-builder
WORKDIR /workspace

ARG TARGETOS
ARG TARGETARCH

COPY go.mod go.sum ./
RUN go mod download

COPY backend/ ./backend/
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/server ./backend/cmd/server

FROM alpine:3.23
WORKDIR /app

# ca-certificates, wget (HEALTHCHECK), and tzdata (Asia/Shanghai natural month/year boundaries).
RUN apk add --no-cache ca-certificates wget tzdata \
    && addgroup -S app \
    && adduser -S app -G app \
    && mkdir -p /app/frontend/out \
    && chown -R app:app /app

COPY --from=backend-builder /out/server /app/server
COPY --from=frontend-builder /workspace/frontend/out /app/frontend/out

ENV APP_ENV=production \
    SERVER_ADDR=:9310 \
    UI_DIST=/app/frontend/out \
    TZ=Asia/Shanghai

EXPOSE 9310 9311

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD sh -c 'port="${SERVER_ADDR##*:}"; wget -qO- "http://127.0.0.1:${port:-9310}/api/health" >/dev/null || exit 1'

USER app
ENTRYPOINT ["/app/server"]
