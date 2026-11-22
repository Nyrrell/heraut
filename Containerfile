# heraut image: one static Go binary on a distroless base
# (CA certificates and tzdata, no shell, non-root user 65532).
#
#   podman build -t localhost/heraut:latest .
#
# The web client build stage is added with the web client (MVP step 6).

FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /heraut ./cmd/heraut

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /heraut /heraut
USER 65532:65532
ENV HERAUT_LISTEN=:8080 \
    HERAUT_DATA_DIR=/data
EXPOSE 8080
VOLUME /data
# No HEALTHCHECK here: it is ignored in the OCI image format.
# The Quadlet declares it (HealthCmd=/heraut healthcheck).
ENTRYPOINT ["/heraut"]
CMD ["serve"]
