.DEFAULT_GOAL := help

VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0)
INSTALL_DIR  ?= $(HOME)/terraform-dev
MIRROR_DIR   ?= $(HOME)/terraform-mirror/github.com/nimbus-all-cloud/provider/$(VERSION)/$(shell go env GOOS)_$(shell go env GOARCH)

.PHONY: help setup build test vet fmt-check install mirror nx-verify verify clean

help:
	@echo "terraform-provider-nimbus targets:"
	@echo "  build      Build the provider binary"
	@echo "  test       Run provider unit tests"
	@echo "  vet        Run go vet"
	@echo "  fmt-check  Verify Go formatting"
	@echo "  install    Install binary to $(INSTALL_DIR)"
	@echo "  mirror     Install binary to local Terraform filesystem mirror"
	@echo "  verify     Run fmt-check, vet, test, and build"
	@echo "  clean      Remove built binary"

setup:
	npm ci --no-audit --no-fund

build:
	go build -trimpath -ldflags="-s -w" -o terraform-provider-nimbus .

test:
	go test -count=1 ./...

vet:
	go vet ./...

fmt-check:
	@test -z "$$(gofmt -l .)" || { echo "unformatted files:"; gofmt -l .; exit 1; }

install: build
	mkdir -p "$(INSTALL_DIR)"
	cp terraform-provider-nimbus "$(INSTALL_DIR)/terraform-provider-nimbus"

mirror: build
	mkdir -p "$(MIRROR_DIR)"
	cp terraform-provider-nimbus "$(MIRROR_DIR)/terraform-provider-nimbus"

nx-verify:
	npx nx run provider:verify

verify:
	@bash scripts/verify.sh

clean:
	rm -f terraform-provider-nimbus
