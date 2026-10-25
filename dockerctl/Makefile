BIN := dockerctl

.PHONY: tidy build test run build-all clean

tidy:
	go mod tidy

build: tidy
	go build -o $(BIN) .

test: tidy
	go vet ./...
	go test ./...

run: tidy
	go run . list

# Cross-compile static binaries into ./dist
build-all: tidy
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/$(BIN)-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o dist/$(BIN)-linux-arm64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/$(BIN)-darwin-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/$(BIN)-windows-amd64.exe .

clean:
	rm -rf $(BIN) dist
