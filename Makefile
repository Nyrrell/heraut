# Go is not required on the host: every Go command runs in a container.
GO_IMAGE ?= docker.io/library/golang:1.27-alpine
IMAGE    ?= localhost/heraut:latest
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

GO = podman run --rm \
	-v $(CURDIR):/src:Z \
	-v heraut-gocache:/root/.cache \
	-w /src \
	-e CGO_ENABLED=0 \
	-e GOMODCACHE=/root/.cache/go-mod \
	$(GO_IMAGE) go

.PHONY: test vet fmt-check check tidy build image clean

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Fails if any file is not gofmt-formatted.
fmt-check:
	podman run --rm -v $(CURDIR):/src:Z -w /src $(GO_IMAGE) \
		sh -c 'out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi'

check: fmt-check vet test

tidy:
	$(GO) mod tidy

build:
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/heraut ./cmd/heraut

image:
	podman build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

clean:
	rm -rf bin/
