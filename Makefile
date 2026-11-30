.PHONY: help demo run test vet fmt build docker

help: ## show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-8s %s\n", $$1, $$2}'

demo: ## run with mock telemetry (no Proxmox needed)
	DEMO_MODE=true go run ./cmd/server

run: ## run with values from .env
	go run ./cmd/server

test: ## run all tests
	go test ./...

vet: ## run go vet
	go vet ./...

fmt: ## format the tree
	gofmt -w .

build: ## static linux binary in bin/
	CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-w -s" -o bin/pve-pulse ./cmd/server

docker: ## build and start the container
	docker compose up -d --build
