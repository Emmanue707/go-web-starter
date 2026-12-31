CGO_ENABLED ?= 0
export CGO_ENABLED

BIN_DIR := bin
SERVER := $(BIN_DIR)/server
WORKER := $(BIN_DIR)/worker
DBCHECK := $(BIN_DIR)/dbcheck
SEEDLOAD := $(BIN_DIR)/seedload
VERSION ?= dev
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)

COMPOSE_LOADTEST := docker compose -f docker-compose.yml -f docker-compose.loadtest.yml

.PHONY: build run worker test test-race vet fmt fmt-check tidy docker-up docker-down docker-build dbcheck explain seed-load loadtest-up loadtest-smoke loadtest-ramp

build: $(SERVER) $(WORKER) $(DBCHECK) $(SEEDLOAD)

$(SERVER):
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(SERVER) ./cmd/server

$(WORKER):
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(WORKER) ./cmd/worker

$(DBCHECK):
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(DBCHECK) ./cmd/dbcheck

$(SEEDLOAD):
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(SEEDLOAD) ./cmd/seedload

run: build
	./$(SERVER)

worker: build
	./$(WORKER)

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)"

tidy:
	go mod tidy

dbcheck: build
	./$(DBCHECK)

explain:
	./scripts/explain.sh

seed-load: build
	./$(SEEDLOAD)

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-build:
	docker build --build-arg VERSION=$(VERSION) --build-arg BUILD_TIME=$(BUILD_TIME) -t go-web-starter:$(VERSION) .

loadtest-up:
	$(COMPOSE_LOADTEST) up -d --build
	$(MAKE) seed-load

loadtest-smoke:
	k6 run loadtest/smoke.js

loadtest-ramp:
	k6 run loadtest/ramp.js