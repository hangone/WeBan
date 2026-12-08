# WeBan 镜像
#   client — 客户端，不带浏览器
#   server — 验证码服务 + Obscura
#   all    — 两者放在同一容器，客户端调用本容器里的服务。默认目标，发布为 latest

FROM --platform=$BUILDPLATFORM golang:1.24-bookworm AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal/ internal/
COPY config.example.toml ./
COPY answer/answer.json answer/answer.json

ARG TARGETOS TARGETARCH
ARG APP_VERSION
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -mod=readonly -trimpath \
      -ldflags="-X github.com/hangone/WeBan/internal/version.BuildVersion=${APP_VERSION}" \
      -o /out/WeBan .


FROM debian:stable-slim AS certs

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

FROM scratch AS client

COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/ /app/
WORKDIR /app
ENV WB_DATA_DIR=/app/data \
    ENVIRONMENT=docker \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
VOLUME ["/app/data"]
ENTRYPOINT ["/app/WeBan"]

FROM debian:stable-slim AS obscura

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
ARG TARGETARCH
ADD https://api.github.com/repos/h4ckf0r0day/obscura/releases/latest /tmp/obscura-release.json
RUN set -eu \
    && case "$TARGETARCH" in \
         amd64) arch=x86_64 ;; \
         arm64) arch=aarch64 ;; \
         *) echo "unsupported arch: $TARGETARCH" >&2; exit 1 ;; \
       esac \
    && url=$(grep -o "https://[^\"]*/obscura-${arch}-linux.tar.gz" /tmp/obscura-release.json | head -1) \
    && test -n "$url" \
    && echo "obscura $url" \
    && curl -fsSL -o /tmp/obscura.tar.gz "$url" \
    && mkdir -p /opt/obscura-dist \
    && tar -xzf /tmp/obscura.tar.gz -C /opt/obscura-dist \
    && bin=$(find /opt/obscura-dist -type f -name obscura) \
    && cp "$bin" /opt/obscura \
    && chmod 755 /opt/obscura \
    && rm -rf /tmp/obscura.tar.gz /opt/obscura-dist /tmp/obscura-release.json
COPY docker/obscura-root.sh /obscura-root.sh
RUN sh /obscura-root.sh
COPY --from=builder /out/ /outroot/app/
RUN chmod 755 /outroot/app/WeBan

FROM scratch AS server

COPY --from=obscura /outroot/ /
WORKDIR /app
ENV WB_DATA_DIR=/app/data \
    ENVIRONMENT=docker \
    WB_IMAGE_MODE=server \
    WB_HOST=0.0.0.0 \
    WB_OBSCURA_BIN=/obscura \
    OBSCURA_ALLOW_PRIVATE_NETWORK=1 \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
VOLUME ["/app/data"]
EXPOSE 8765
ENTRYPOINT ["/app/WeBan"]

FROM scratch AS all

COPY --from=obscura /outroot/ /
WORKDIR /app
ENV WB_DATA_DIR=/app/data \
    ENVIRONMENT=docker \
    WB_IMAGE_MODE=all \
    WB_OBSCURA_BIN=/obscura \
    OBSCURA_ALLOW_PRIVATE_NETWORK=1 \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
VOLUME ["/app/data"]
ENTRYPOINT ["/app/WeBan"]
