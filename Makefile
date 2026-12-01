.PHONY: help web build-web demo run test vet fmt build docker

help: ## show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-8s %s\n", $$1, $$2}'

web: ## install deps and build the dashboard into internal/webui/dist
	cd web && npm ci && npm run build

build-web: ## rebuild the dashboard, installing deps only when missing
	@test -d web/node_modules || (cd web && npm ci)
	cd web && npm run build

demo: build-web ## run with mock telemetry and the embedded dashboard
	DEMO_MODE=true go run -tags embedui ./cmd/server

run: build-web ## run with values from .env and the embedded dashboard
	go run -tags embedui ./cmd/server

test: ## run all Go tests
	go test ./...

vet: ## run go vet
	go vet ./...

fmt: ## format the Go tree
	gofmt -w .

build: web ## static linux binary with the dashboard embedded
	CGO_ENABLED=0 GOOS=linux go build -tags embedui -trimpath -ldflags="-w -s" -o bin/pve-pulse ./cmd/server

docker: ## build and start the container (dashboard embedded)
	docker compose up -d --build
