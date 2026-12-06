# Go is not required on the host: every Go command runs in a container.
# Podman by default (rootless: the files written in the repo stay yours);
# make CONTAINER=docker … works too, but a rootful Docker leaves them to
# root.
CONTAINER ?= podman
GO_IMAGE ?= docker.io/library/golang:1.27-alpine
IMAGE    ?= localhost/heraut:latest
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# glibc (not alpine): web/node_modules holds native binaries (rolldown),
# so it stays usable by an npm run on the host.
NODE_IMAGE ?= docker.io/library/node:26-slim

# npm runs in a container too, in web/, with a persistent cache.
NPM = $(CONTAINER) run --rm \
	-v $(CURDIR)/web:/web:Z \
	-v heraut-npmcache:/root/.npm \
	-w /web \
	$(NODE_IMAGE) npm

GO = $(CONTAINER) run --rm \
	-v $(CURDIR):/src:Z \
	-v heraut-gocache:/root/.cache \
	-w /src \
	-e CGO_ENABLED=0 \
	-e GOMODCACHE=/root/.cache/go-mod \
	$(GO_IMAGE) go

.PHONY: test vet fmt-check check tidy build image clean web-install web-build web-demo screenshots web-check web-test tools-test docs docs-serve icons android-image android-keystore android android-secrets android-debug dev dev-admin

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Fails if any file is not gofmt-formatted.
fmt-check:
	$(CONTAINER) run --rm -v $(CURDIR):/src:Z -w /src $(GO_IMAGE) \
		sh -c 'out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi'

check: fmt-check vet test web-check web-test tools-test

tidy:
	$(GO) mod tidy

build: web-build
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/heraut ./cmd/heraut

image:
	$(CONTAINER) build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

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

# The online demo (src/mock): web/dist-demo, a static site.
web-demo: web/node_modules
	$(NPM) run build:demo

# The documentation's screenshots (docs/*/screenshots), from the demo, in
# a headless Chromium (web/scripts/screenshots.mjs). The image's version
# follows playwright in web/package.json.
PLAYWRIGHT_IMAGE ?= mcr.microsoft.com/playwright:v1.65.2-noble
# The version shown: the last tag.
screenshots: web/node_modules
	VITE_DEMO_VERSION=$(shell git describe --tags --abbrev=0) $(CONTAINER) run --rm -v $(CURDIR)/web:/web:Z -v heraut-npmcache:/root/.npm \
		-w /web -e VITE_DEMO_VERSION $(NODE_IMAGE) npm run build:demo
	$(CONTAINER) run --rm --ipc=host -v $(CURDIR)/web:/web:Z -v $(CURDIR)/docs:/docs:Z -w /web \
		$(PLAYWRIGHT_IMAGE) node scripts/screenshots.mjs /web/dist-demo /docs

web-check: web/node_modules
	$(NPM) run check

web-test: web/node_modules
	$(NPM) test

# --- Android app (V2) ---
# Build environment (JDK, Gradle, Android SDK), built once. Releases are
# built by GitHub Actions on each tag; these targets are for local tests.
ANDROID_RUN = $(CONTAINER) run --rm -v $(CURDIR)/android:/src/android:Z -v heraut-gradle:/home/gradle/.gradle \
	-e GRADLE_USER_HOME=/home/gradle/.gradle -w /src/android localhost/heraut-android-build
# Signing key of the releases: keep it (and its password) safe, every
# update must be signed with it. GitHub gets them as repository secrets
# (make android-secrets).
ANDROID_KEYS ?= $(HOME)/.config/heraut/android

android-image:
	$(CONTAINER) build -t localhost/heraut-android-build android

android-keystore:
	@if [ -e $(ANDROID_KEYS)/release.jks ]; then echo "$(ANDROID_KEYS)/release.jks exists, kept"; exit 0; fi; \
	mkdir -p $(ANDROID_KEYS) && chmod 700 $(ANDROID_KEYS) && \
	(umask 077; head -c 32 /dev/urandom | base64 | tr -d '/+=' >$(ANDROID_KEYS)/release.pass) && \
	$(CONTAINER) run --rm -v $(ANDROID_KEYS):/keys:Z localhost/heraut-android-build sh -c \
	  'keytool -genkeypair -keystore /keys/release.jks -storetype PKCS12 -alias heraut -keyalg RSA -keysize 4096 \
	   -validity 36500 -dname "CN=heraut" -storepass "$$(cat /keys/release.pass)" -keypass "$$(cat /keys/release.pass)" 2>&1 | tail -1' && \
	chmod 600 $(ANDROID_KEYS)/release.* && echo "keystore: $(ANDROID_KEYS)/release.jks (back it up with release.pass)"

# Signed release APK into android/dist (heraut.apk, version.json). heraut
# serves what is in $$HERAUT_DATA_DIR/android: copy it there to test.
android:
	$(CONTAINER) run --rm -v $(CURDIR)/android:/src/android:Z -v $(ANDROID_KEYS):/keys:ro,Z \
	  -v heraut-gradle:/home/gradle/.gradle -e GRADLE_USER_HOME=/home/gradle/.gradle \
	  -e HERAUT_KEYSTORE=/keys/release.jks -e HERAUT_KEYSTORE_PASSWORD_FILE=/keys/release.pass \
	  localhost/heraut-android-build /src/android/build-release.sh "$(VERSION)" /src/android/dist

# The two repository secrets of the release workflow (Settings → Secrets
# and variables → Actions), printed once to paste them.
android-secrets:
	@echo "ANDROID_KEYSTORE_BASE64:"; base64 -w0 $(ANDROID_KEYS)/release.jks; echo; \
	echo "ANDROID_KEYSTORE_PASSWORD:"; cat $(ANDROID_KEYS)/release.pass

# Debug APK (adb install android/app/build/outputs/apk/debug/app-debug.apk).
android-debug:
	$(ANDROID_RUN) gradle --no-daemon -q assembleDebug

# App icons from their SVG sources (web/icons/), for the web client and
# the Android app; needs rsvg-convert.
ANDROID_RES = android/app/src/main/res
icons:
	cp web/icons/icon.svg web/public/favicon.svg
	rsvg-convert -w 192 -h 192 web/icons/icon.svg -o web/public/icons/icon-192.png
	rsvg-convert -w 512 -h 512 web/icons/icon.svg -o web/public/icons/icon-512.png
	rsvg-convert -w 512 -h 512 web/icons/maskable.svg -o web/public/icons/maskable-512.png
	rsvg-convert -w 96 -h 96 web/icons/badge.svg -o web/public/icons/badge-96.png
	rsvg-convert -w 432 -h 432 web/icons/launcher.svg -o $(ANDROID_RES)/drawable-nodpi/ic_launcher_full.png
	rsvg-convert -w 432 -h 432 web/icons/launcher-mono.svg -o $(ANDROID_RES)/drawable-nodpi/ic_launcher_mono.png
	for d in mdpi:24 hdpi:36 xhdpi:48 xxhdpi:72 xxxhdpi:96; do \
		rsvg-convert -w $${d#*:} -h $${d#*:} web/icons/badge.svg -o $(ANDROID_RES)/drawable-$${d%:*}/ic_notification.png; \
	done

# tools/heraut-notify against a fake server: needs bash, curl and python3 on the host.
tools-test:
	python3 -m unittest discover -s tools/heraut-notify

# --- documentation site (mkdocs.yml) ---

PY_IMAGE ?= docker.io/library/python:3.13-alpine
MKDOCS_RUN = $(CONTAINER) run --rm -v $(CURDIR):/src:Z -v heraut-pipcache:/root/.cache/pip -w /src \
	-e NO_MKDOCS_2_WARNING=1
MKDOCS_SETUP = pip install -q --root-user-action=ignore -r site-docs/requirements.txt

# Strict build in site/: fails on a broken link or anchor, as the workflow does.
docs:
	$(MKDOCS_RUN) $(PY_IMAGE) sh -c '$(MKDOCS_SETUP) && mkdocs build'

# Live preview on http://localhost:8000 (reloads on save).
docs-serve:
	$(MKDOCS_RUN) -p 127.0.0.1:8000:8000 $(PY_IMAGE) sh -c '$(MKDOCS_SETUP) && exec mkdocs serve -a 0.0.0.0:8000'

# --- development ---

# make dev: heraut on :8080 (data in ./data) and Vite on :5173 with hot
# reload; open http://localhost:5173. Vite proxies /api to :8080, and the
# public URL is Vite's so that the Origin check and login links match.
DEV_ENV = HERAUT_DATA_DIR=$(CURDIR)/data HERAUT_PUBLIC_URL=http://localhost:5173

dev: build
	@mkdir -p data
	@env $(DEV_ENV) HERAUT_LISTEN=127.0.0.1:8080 HERAUT_LOG_LEVEL=debug ./bin/heraut serve & \
	server=$$!; trap 'kill $$server 2>/dev/null' EXIT INT TERM; \
	$(CONTAINER) run --rm -it --network host \
		-v $(CURDIR)/web:/web:Z -v heraut-npmcache:/root/.npm -w /web \
		$(NODE_IMAGE) npm run dev

# make dev-admin ARGS='login-link', ARGS='token create test --channel x'…
dev-admin:
	@env $(DEV_ENV) ./bin/heraut admin $(ARGS)
