# notifier image: one static Go binary on a distroless base
# (CA certificates and tzdata, no shell, non-root user 65532).
#
#   podman build -t localhost/notifier:latest .
#
# The web client build stage is added with the web client (MVP step 6).

FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /notifier ./cmd/notifier

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /notifier /notifier
USER 65532:65532
ENV NOTIFIER_LISTEN=:8080 \
    NOTIFIER_DATA_DIR=/data
EXPOSE 8080
VOLUME /data
# No HEALTHCHECK here: it is ignored in the OCI image format.
# The Quadlet declares it (HealthCmd=/notifier healthcheck).
ENTRYPOINT ["/notifier"]
CMD ["serve"]
