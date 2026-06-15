BINARY := foundry
PKG := ./cmd/foundry
VERSION := $(shell git describe --tags --always 2>/dev/null || echo dev)
HTMX_VERSION := 2.0.4
VENDOR := internal/web/static/vendor/htmx.min.js

.PHONY: build run test vet tidy vendor-htmx clean dist

build: vendor-htmx
	@mkdir -p bin
	go build -ldflags "-s -w" -o bin/$(BINARY) $(PKG)

run: build
	./bin/$(BINARY) serve

test:
	go test ./...

vet:
	go vet ./...

tidy:
	go mod tidy

# Vendor htmx into the embedded assets so the binary is fully self-contained.
vendor-htmx:
	@test -f $(VENDOR) || ( mkdir -p $(dir $(VENDOR)) && \
		curl -fsSL https://unpkg.com/htmx.org@$(HTMX_VERSION)/dist/htmx.min.js -o $(VENDOR) )

clean:
	rm -rf bin dist

# Cross-compile release binaries.
dist: vendor-htmx
	@mkdir -p dist
	GOOS=linux   GOARCH=amd64 go build -ldflags "-s -w" -o dist/$(BINARY)-linux-amd64   $(PKG)
	GOOS=linux   GOARCH=arm64 go build -ldflags "-s -w" -o dist/$(BINARY)-linux-arm64   $(PKG)
	GOOS=darwin  GOARCH=amd64 go build -ldflags "-s -w" -o dist/$(BINARY)-darwin-amd64  $(PKG)
	GOOS=darwin  GOARCH=arm64 go build -ldflags "-s -w" -o dist/$(BINARY)-darwin-arm64  $(PKG)
	GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o dist/$(BINARY)-windows-amd64.exe $(PKG)
