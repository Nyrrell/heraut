# Go is not required on the host: every Go command runs in a container.
GO_IMAGE ?= docker.io/library/golang:1.27-alpine
IMAGE    ?= localhost/heraut:latest
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# glibc (not alpine): web/node_modules holds native binaries (rolldown),
# so it stays usable by an npm run on the host.
NODE_IMAGE ?= docker.io/library/node:26-slim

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

.PHONY: test vet fmt-check check tidy build image clean web-install web-build web-check web-test tools-test icons dev dev-admin

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Fails if any file is not gofmt-formatted.
fmt-check:
	podman run --rm -v $(CURDIR):/src:Z -w /src $(GO_IMAGE) \
		sh -c 'out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi'

check: fmt-check vet test web-check web-test tools-test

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

# App icons from their SVG sources (web/icons/); needs rsvg-convert.
icons:
	cp web/icons/icon.svg web/public/favicon.svg
	rsvg-convert -w 192 -h 192 web/icons/icon.svg -o web/public/icons/icon-192.png
	rsvg-convert -w 512 -h 512 web/icons/icon.svg -o web/public/icons/icon-512.png
	rsvg-convert -w 512 -h 512 web/icons/maskable.svg -o web/public/icons/maskable-512.png
	rsvg-convert -w 96 -h 96 web/icons/badge.svg -o web/public/icons/badge-96.png

# tools/notify against a fake server: needs bash, curl and python3 on the host.
tools-test:
	python3 -m unittest discover -s tools/notify

# --- development ---

# make dev: heraut on :8080 (data in ./data) and Vite on :5173 with hot
# reload; open http://localhost:5173. Vite proxies /api to :8080, and the
# public URL is Vite's so that the Origin check and login links match.
DEV_ENV = HERAUT_DATA_DIR=$(CURDIR)/data HERAUT_PUBLIC_URL=http://localhost:5173

dev: build
	@mkdir -p data
	@env $(DEV_ENV) HERAUT_LISTEN=127.0.0.1:8080 HERAUT_LOG_LEVEL=debug ./bin/heraut serve & \
	server=$$!; trap 'kill $$server 2>/dev/null' EXIT INT TERM; \
	podman run --rm -it --network host \
		-v $(CURDIR)/web:/web:Z -v heraut-npmcache:/root/.npm -w /web \
		$(NODE_IMAGE) npm run dev

# make dev-admin ARGS='login-link', ARGS='token create test --channel x'…
dev-admin:
	@env $(DEV_ENV) ./bin/heraut admin $(ARGS)
