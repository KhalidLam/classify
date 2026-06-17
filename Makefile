.PHONY: build run test lint vet tidy docker-up docker-down clean

BIN := bin/classify

build:
	go build -o $(BIN) ./cmd/classify

run: build
	./$(BIN)

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

lint:
	@which golangci-lint > /dev/null 2>&1 || (echo "golangci-lint not installed; run: brew install golangci-lint" && exit 1)
	golangci-lint run ./...

tidy:
	go mod tidy

docker-up:
	docker compose up --build -d
	@echo "Service started. Try: curl -s http://localhost:8080/healthz"

docker-down:
	docker compose down

clean:
	rm -rf $(BIN)
