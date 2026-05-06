.PHONY: build install uninstall test snapshot clean

BINARY := skillchain
GOBIN  := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)

build:
	go build -o $(BINARY) ./cmd/skillchain

install:
	go install ./cmd/skillchain
	ln -sf $(GOBIN)/$(BINARY) $(GOBIN)/sc

uninstall:
	rm -f $(GOBIN)/$(BINARY) $(GOBIN)/sc

test:
	go test ./...

# Test the full release pipeline locally without publishing.
# Requires: go install github.com/goreleaser/goreleaser/v2@latest
snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -f $(BINARY)
	rm -rf dist/
