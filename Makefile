
GOLANGCI_VERSION := v2.15.0
BIN := bin
LINTER := $(BIN)/golangci-lint-$(GOLANGCI_VERSION)

# Configuration
ADDR ?= :4242
SERVER ?= localhost:4242
NAME ?=
WORLD ?= world/world.yaml

.PHONY: help install build run-server run-client run-client-gui lint fmt test clean

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

install: $(LINTER) ## Install dependencies and tools
	go mod download

$(LINTER):
	mkdir -p $(BIN)
	GOBIN=$(CURDIR)/$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
	mv $(BIN)/golangci-lint $@

build: ## Build server and both clients into bin/
	mkdir -p $(BIN)
	go build -o $(BIN)/tap-server ./server
	go build -o $(BIN)/tap-cli ./client/cli
	go build -o $(BIN)/tap-gui ./client/gui

run-server: ## Run the server (ADDR=, WORLD=)
	go run ./server -addr $(ADDR) -world $(WORLD)

run-client: ## Run the CLI client (SERVER=, NAME=)
	go run ./client/cli -addr $(SERVER) $(if $(NAME),-name $(NAME))

run-client-gui: ## Run the GUI client (SERVER=)
	go run ./client/gui -addr $(SERVER)

lint: $(LINTER) ## Run linters and format check
	$(LINTER) run ./...
	$(LINTER) fmt --diff

fmt: $(LINTER) ## Format the code
	$(LINTER) fmt

test: ## Run tests with the race detector
	go test -race ./...

clean: ## Remove build output
	rm -rf $(BIN)
