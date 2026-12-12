# Plugin "linux" für FerrumNix. Bauen aus der Wurzel von FerrumTix:
#   docker build -f plugins/linux/Dockerfile -t ghcr.io/bitpainter75/ferrumtix-linux .
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY sdk sdk
COPY plugins/linux plugins/linux
ARG VERSION=0.1.0
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ferrumtix-linux ./plugins/linux

# su-exec: das Plugin läuft als PUID:PGID (entrypoint.sh), nie als root. tzdata: TZ wirkt.
FROM docker.io/library/alpine:3.23
RUN apk add --no-cache su-exec tzdata && mkdir -p /data
COPY --from=build /out/ferrumtix-linux /usr/local/bin/ferrumtix-linux
COPY plugins/linux/entrypoint.sh /entrypoint.sh
ENV PUID=1000 PGID=1000 FERRUMTIX_DATA=/data FERRUMTIX_LISTEN=:8080 FERRUMNIX_URL=http://ferrumnix:8080
VOLUME /data
EXPOSE 8080
LABEL org.opencontainers.image.title="FerrumTix Linux plugin" org.opencontainers.image.licenses="AGPL-3.0-or-later" org.opencontainers.image.source="https://github.com/Bitpainter75/FerrumTix"
ENTRYPOINT ["/entrypoint.sh", "/usr/local/bin/ferrumtix-linux"]
