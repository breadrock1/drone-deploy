DRONE_BIN_FILE_PATH := ./bin/drone-deploy
DEPLOY_SERVER_BIN_FILE_PATH := ./bin/deploy-server

SWAG_CMD := swag
MOCKERY_CMD := mockery

GIT_HASH := $(shell git log --format="%h" -n 1)

build:
	go build -o $(DRONE_BIN_FILE_PATH) ./cmd/drone-deploy
	go build -o $(DEPLOY_SERVER_BIN_FILE_PATH) ./cmd/deploy-server

run: build
	$(DRONE_BIN_FILE_PATH)

swagger:
	$(SWAG_CMD) init -g deploy-server/httpserver/httpserver.go -o docs/swagger -d ./cmd --parseDependency --parseInternal

mockery:
	$(MOCKERY_CMD) --config .mockery.yml

test:
	go test -race ./...

unit-tests:
	go test -v ./internal/...

gen-docs:
	mdbook build docs/book

.PHONY: build run swagger mockery test unit-tests gen-docs
