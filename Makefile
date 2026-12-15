.DEFAULT: build

build: lint
	@go build ./...

test: generate
	@go test -short -cover -coverprofile=coverage.txt ./...

lint: generate
	@go tool -modfile=tools/staticcheck.mod staticcheck ./...
	@go tool -modfile=tools/golangci-lint.mod golangci-lint run ./...

generate:
	@go tool -modfile=tools/mockery.mod mockery --config .mockery.yaml

benchmark: generate
	@go test -bench=. -benchmem
