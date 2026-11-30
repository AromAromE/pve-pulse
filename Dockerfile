# syntax=docker/dockerfile:1

# --- Stage 0: dashboard ------------------------------------------------------
FROM node:22-alpine AS web

WORKDIR /web

# Vite writes to ../internal/webui/dist, so /internal/webui/dist is the output.
COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

# --- Stage 1: build ----------------------------------------------------------
FROM golang:1.25-alpine AS builder

WORKDIR /src

# Dependencies first: this layer is cached until go.mod/go.sum change, so Go
# source edits never trigger a full module download.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /internal/webui/dist ./internal/webui/dist

# embedui bakes the dashboard into the binary: one container serves API + UI.
# CGO_ENABLED=0 -> fully static binary, runs on an empty Alpine rootfs.
# -trimpath      -> no absolute host paths inside the binary (reproducible).
# -ldflags "-w -s" -> drop DWARF + symbol table.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -tags embedui \
    -trimpath \
    -ldflags="-w -s" \
    -o /out/pve-pulse ./cmd/server

# --- Stage 2: runtime --------------------------------------------------------
FROM alpine:3.22

# ca-certificates: outbound TLS to Proxmox and the Hermes webhook.
# tzdata: correct local timestamps in logs.
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 appuser

COPY --from=builder /out/pve-pulse /usr/local/bin/pve-pulse

# Never run as root: a container escape should not hand over the daemon.
USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["pve-pulse"]
