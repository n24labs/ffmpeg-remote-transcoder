APP := transcoder
BASE_URL_PATH ?= /
LDFLAGS := -s -w -X main.baseURLPath=$(BASE_URL_PATH)
EXE := $(shell go env GOEXE)
RELEASE_DIR := release

.PHONY: web build build-all release test clean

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

define PACKAGE
	rm -rf $(RELEASE_DIR)/.stage
	mkdir -p $(RELEASE_DIR)/.stage/docs
	cp build/$(APP)-$(1)$(2) $(RELEASE_DIR)/.stage/$(APP)$(2)
	cp LICENSE $(RELEASE_DIR)/.stage/LICENSE
	cp resources/release-attachment.config.minimal.yaml $(RELEASE_DIR)/.stage/config.yaml
	cp resources/release-attachment.config.empty.yaml $(RELEASE_DIR)/.stage/tmpl.yaml
	cp example.config.yaml example.tmpl.yaml $(RELEASE_DIR)/.stage/docs/
	cp docs/AGENTS.md $(RELEASE_DIR)/.stage/AGENTS.md
	rm -f $(RELEASE_DIR)/$(APP)-$(1).zip
	(cd $(RELEASE_DIR)/.stage && 7z a -tzip -mx=9 -bso0 -bsp0 "../$(APP)-$(1).zip" "$(APP)$(2)" LICENSE config.yaml tmpl.yaml docs AGENTS.md)
	rm -rf $(RELEASE_DIR)/.stage
endef

release: build-all
	mkdir -p $(RELEASE_DIR)
	$(call PACKAGE,windows-amd64,.exe)
	$(call PACKAGE,linux-amd64,)
	$(call PACKAGE,darwin-arm64,)
	@echo "Release archives written to $(RELEASE_DIR)/"

test:
	go test ./...

clean:
	rm -rf bin build $(RELEASE_DIR) web/dist
