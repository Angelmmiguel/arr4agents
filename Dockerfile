# syntax=docker/dockerfile:1

# Build on the native platform and cross-compile: Go needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/arr4agents ./cmd/arr4agents

FROM alpine:3.25
# bash and nano make it easy to inspect and edit the config from a shell.
# BusyBox also provides vi.
RUN apk add --no-cache bash ca-certificates nano tzdata \
    && addgroup -g 1000 arr4agents \
    && adduser -D -H -u 1000 -G arr4agents arr4agents \
    && mkdir /config && chown arr4agents:arr4agents /config
COPY --from=build /out/arr4agents /usr/local/bin/arr4agents
COPY config.example.toml /config.example.toml

ENV ARR4AGENTS_CONFIG=/config/config.toml \
    ARR4AGENTS_SERVER_LISTEN=0.0.0.0:8080
VOLUME /config
EXPOSE 8080
USER arr4agents

HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=2s \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/arr4agents"]
