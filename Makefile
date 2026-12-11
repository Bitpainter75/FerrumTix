# FerrumTix: Plugins für FerrumNix.
VERSION ?= $(shell cat VERSION 2>/dev/null || echo 0.1.0)

.PHONY: build test vet image-linux backup

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/ferrumtix-linux ./plugins/linux
	CGO_ENABLED=0 go build -trimpath -o bin/demosshd ./tools/demosshd

test:
	go test -race ./...

vet:
	go vet ./...

# Abbild des Plugins "linux" lokal bauen (docker oder podman).
image-linux:
	$(shell command -v docker || command -v podman) build -f plugins/linux/Dockerfile --build-arg VERSION=$(VERSION) -t ghcr.io/bitpainter75/ferrumtix-linux:$(VERSION) .

# Sichern: Skript im privaten Repository FerrumBuild (FerrumTix, FerrumBuild, FerrumNix).
backup:
	../FerrumBuild/FerrumTix/ci/backup-repos.sh
