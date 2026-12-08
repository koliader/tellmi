.PHONY: air test dev server

air:
	go install github.com/air-verse/air@latest


test:
	go test -v -cover ./...

dev:
	air -c .air.toml

server:
	go run cmd/main.go
