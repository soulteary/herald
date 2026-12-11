# syntax=docker/dockerfile:1

# Keep the builder aligned with the shared Stargate container baseline.
# Compile on the build host; GOOS/GOARCH below select the target binary.
# CGO is disabled, so the Go toolchain need not run under target emulation.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS builder

# Only the packages actually needed to build a CGO_ENABLED=0 static binary.
# git is used by the Go toolchain for VCS stamping; ca-certificates lets module
# fetches over HTTPS validate. gcc/musl-dev are NOT needed for a pure-Go static
# build and are intentionally omitted. UPX is installed conditionally below.
RUN apk add --no-cache git ca-certificates

WORKDIR /app
ENV GO111MODULE=on CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE
# UPX compression is OFF by default: it slows builds, complicates debugging and
# has broken on some platforms. Enable explicitly with --build-arg USE_UPX=1.
ARG USE_UPX=0

# TARGETOS/TARGETARCH are injected by buildx for multi-arch builds; fall back to
# the host arch for plain `docker build` so cross-format binaries are avoided.
ARG TARGETOS
ARG TARGETARCH
RUN BUILD_DATE=${BUILD_DATE:-$(date +%FT%T%z)} && \
    ARCH=${TARGETARCH:-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/;s/armv7l/arm/')} && \
    OS=${TARGETOS:-linux} && \
    GOOS=$OS GOARCH=$ARCH go build \
      -trimpath \
      -ldflags "-w -s \
        -X 'github.com/soulteary/version-kit/v4.Version=$VERSION' \
        -X 'github.com/soulteary/version-kit/v4.Commit=$COMMIT' \
        -X 'github.com/soulteary/version-kit/v4.BuildDate=$BUILD_DATE'" \
      -o /out/herald ./main.go

RUN if [ "$USE_UPX" = "1" ]; then \
      apk add --no-cache upx && \
      upx -9 -o /out/herald.min /out/herald && mv /out/herald.min /out/herald; \
    fi

# Runtime stage: distroless-style minimal Alpine. No curl/shell tools are added;
# the container runs as a fixed non-root UID/GID and the healthcheck is defined
# in docker-compose (or orchestrator) against the app's own /livez endpoint.
FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS runtime

# Create a dedicated non-root user with a fixed, well-known UID/GID so file
# ownership and PodSecurity policies are predictable across environments.
RUN addgroup -g 10001 -S herald && \
    adduser -u 10001 -S -G herald -H -s /sbin/nologin herald && \
    apk upgrade --no-cache && \
    apk add --no-cache ca-certificates

COPY --from=builder /out/herald /bin/herald

RUN mkdir -p /var/lib/herald/audit && chown 10001:10001 /var/lib/herald/audit && chmod 0700 /var/lib/herald/audit
ENV AUDIT_SPOOL_DIR=/var/lib/herald/audit

USER 10001:10001
WORKDIR /app
EXPOSE 8082
ENTRYPOINT ["/bin/herald"]
