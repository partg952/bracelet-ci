# BraceletCI: build the dashboard into the binary, then the three services.
#
#   make build      dashboard + Go binaries in bin/
#   make build-go   Go binaries only, with whatever dashboard is already there
#   make dashboard  npm ci + vite build, copied into cmd/bracelet-ci/frontend_dist
#   make test       go test ./...

BIN_DIR := bin
FRONTEND_DIST := cmd/bracelet-ci/frontend_dist

.PHONY: all build build-go dashboard test vet clean

all: build

build: dashboard build-go

build-go:
	go build -o $(BIN_DIR)/bracelet-ci ./cmd/bracelet-ci
	go build -o $(BIN_DIR)/bracelet-db-service ./cmd/bracelet-DB-service
	go build -o $(BIN_DIR)/bracelet-worker ./cmd/bracelet-worker

# The Go embed needs the directory to exist, and git only tracks the .gitkeep
# in it, so recreate the placeholder after clearing the old build.
dashboard:
	cd frontend && npm ci && npm run build
	rm -rf $(FRONTEND_DIST)
	mkdir -p $(FRONTEND_DIST)
	touch $(FRONTEND_DIST)/.gitkeep
	cp -R frontend/dist/. $(FRONTEND_DIST)/

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)
	rm -rf $(FRONTEND_DIST)
	mkdir -p $(FRONTEND_DIST)
	touch $(FRONTEND_DIST)/.gitkeep
