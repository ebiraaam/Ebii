GO ?= go

.PHONY: test build-linux-amd64 build-linux-arm64

test:
	$(GO) test ./...

build-linux-amd64:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags='-s -w' -o dist/tunnelhub-linux-amd64 ./cmd/panel

build-linux-arm64:
	mkdir -p dist
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags='-s -w' -o dist/tunnelhub-linux-arm64 ./cmd/panel
