# Plugin "linux" für FerrumNix. Bauen aus der Wurzel von FerrumTix:
#   docker build -f plugins/linux/Dockerfile -t ghcr.io/bitpainter75/ferrumtix-linux .
FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY sdk sdk
COPY plugins/linux plugins/linux
ARG VERSION=0.1.0
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ferrumtix-linux ./plugins/linux

FROM docker.io/library/alpine:3.23
RUN adduser -D -H -u 1000 ferrumtix && mkdir -p /data && chown ferrumtix:ferrumtix /data
COPY --from=build /out/ferrumtix-linux /usr/local/bin/ferrumtix-linux
USER ferrumtix
ENV FERRUMTIX_DATA=/data FERRUMTIX_LISTEN=:8080 FERRUMNIX_URL=http://ferrumnix:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/ferrumtix-linux"]
