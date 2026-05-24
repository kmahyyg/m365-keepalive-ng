VERSION ?= $(shell git describe --long --dirty --tags 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION) -s -w

.PHONY: build frontend backend clean dev-backend

build: frontend backend

frontend:
	cd frontend && pnpm install && pnpm run build
	rm -rf backend/static && cp -r frontend/dist backend/static

backend:
	cd backend && go build -ldflags "$(LDFLAGS)" -trimpath -o ../bin/m365keepalive .

clean:
	rm -rf frontend/dist frontend/.svelte-kit backend/static bin/

dev-backend:
	cd backend && go run .
