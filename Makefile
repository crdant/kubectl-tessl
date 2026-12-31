.PHONY: build test vet

build:
	go build -o bin/kubectl-tessl .

test:
	go test ./...

vet:
	go vet ./...
