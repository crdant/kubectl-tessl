.PHONY: build test vet snapshot

build:
	go build -o bin/kubectl-tessl .

test:
	go test ./...

vet:
	go vet ./...

snapshot:
	goreleaser release --snapshot --clean
