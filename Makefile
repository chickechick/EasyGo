.PHONY: help build run test fmt vet clean compile deploy-local deploy-ganache test-contract

BINARY := bin/easygo

help:
	@echo "Available targets:"
	@echo "  build           Build the Go HTTP server binary"
	@echo "  run             Run the Go HTTP server (uses config.json / env vars)"
	@echo "  test            Run all Go unit tests"
	@echo "  fmt             Format Go source files"
	@echo "  vet             Run go vet"
	@echo "  compile         Compile Solidity contracts with Hardhat"
	@echo "  test-contract   Run Hardhat smart contract tests"
	@echo "  deploy-local    Deploy contract to Hardhat local node (127.0.0.1:8545)"
	@echo "  deploy-ganache  Deploy contract to Ganache (127.0.0.1:7545)"
	@echo "  clean           Remove build artifacts"

build:
	go build -o $(BINARY) ./cmd/server

run:
	go run ./cmd/server

test:
	go test -v -race ./...

fmt:
	gofmt -s -w .

vet:
	go vet ./...

compile:
	npx hardhat compile

test-contract:
	npx hardhat test

deploy-local:
	npx hardhat run scripts/deploy.js --network localhost

deploy-ganache:
	npx hardhat run scripts/deploy.js --network ganache

clean:
	rm -rf bin artifacts cache
