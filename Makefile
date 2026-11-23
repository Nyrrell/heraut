# Go is not required on the host: every Go command runs in a container.
GO_IMAGE ?= docker.io/library/golang:1.27-alpine
IMAGE    ?= localhost/heraut:latest
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

NODE_IMAGE ?= docker.io/library/node:26-alpine

# npm runs in a container too, in web/, with a persistent cache.
NPM = podman run --rm \
	-v $(CURDIR)/web:/web:Z \
	-v heraut-npmcache:/root/.npm \
	-w /web \
	$(NODE_IMAGE) npm

GO = podman run --rm \
	-v $(CURDIR):/src:Z \
	-v heraut-gocache:/root/.cache \
	-w /src \
	-e CGO_ENABLED=0 \
	-e GOMODCACHE=/root/.cache/go-mod \
	$(GO_IMAGE) go

.PHONY: test vet fmt-check check tidy build image clean web-install web-build web-check web-test

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Fails if any file is not gofmt-formatted.
fmt-check:
	podman run --rm -v $(CURDIR):/src:Z -w /src $(GO_IMAGE) \
		sh -c 'out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi'

check: fmt-check vet test web-check web-test

tidy:
	$(GO) mod tidy

build: web-build
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/heraut ./cmd/heraut

image:
	podman build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

clean:
	rm -rf bin/ web/node_modules
	find web/dist -mindepth 1 ! -name .gitkeep -delete

# --- web client (web/) ---

web/node_modules: web/package.json web/package-lock.json
	$(NPM) ci
	@touch web/node_modules

# Updates package-lock.json after a change in package.json.
web-install:
	$(NPM) install

web-build: web/node_modules
	$(NPM) run build

web-check: web/node_modules
	$(NPM) run check

web-test: web/node_modules
	$(NPM) test
