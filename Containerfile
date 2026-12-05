# heraut image: one static Go binary on a distroless base
# (CA certificates and tzdata, no shell, non-root user 65532).
#
#   podman build -t localhost/heraut:latest .
#
# Stage 1 builds the web client, stage 2 embeds it in the Go binary.

FROM docker.io/library/node:26-alpine@sha256:454d0b047f8c94058fee4e5c4c05c6ff84eb61989321c334cbb6f343f295a9eb AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM docker.io/library/golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /heraut ./cmd/heraut
# Empty data folder, owned by the non-root user: some Docker versions create
# a new named volume as root when the image has no folder to copy it from.
RUN mkdir /data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /heraut /heraut
COPY --from=build --chown=65532:65532 /data /data
USER 65532:65532
ENV HERAUT_LISTEN=:8080 \
    HERAUT_DATA_DIR=/data
EXPOSE 8080
VOLUME /data
# No HEALTHCHECK here: it is ignored in the OCI image format.
# The Quadlet declares it (HealthCmd=/heraut healthcheck).
ENTRYPOINT ["/heraut"]
CMD ["serve"]
