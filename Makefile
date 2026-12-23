APP := transcoder
BASE_URL_PATH ?= /
LDFLAGS := -s -w -X main.baseURLPath=$(BASE_URL_PATH)
EXE := $(shell go env GOEXE)

.PHONY: web build build-all test clean

web:
	cd web && pnpm install --frozen-lockfile && pnpm run build

build: web
	mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP)$(EXE) .

build-all: web
	mkdir -p build
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o build/$(APP)-windows-amd64.exe .
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o build/$(APP)-linux-amd64 .
	GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o build/$(APP)-darwin-arm64 .

test:
	go test ./...

clean:
	rm -rf bin build web/dist
