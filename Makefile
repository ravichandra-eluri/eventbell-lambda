BINARY := bootstrap
ZIP := eventbell-lambda.zip

.PHONY: test build package clean

test:
	go test ./...

build:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o $(BINARY) ./cmd/lambda

package: build
	zip -j $(ZIP) $(BINARY)

clean:
	rm -f $(BINARY) $(ZIP)
