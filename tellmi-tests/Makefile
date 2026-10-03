.PHONY: air protoc test dev server

protoc:
	rm -f ./internal/pb/*.go
	mkdir -p ./internal/pb
	protoc -I ./proto \
	--go_out ./internal/pb --go_opt paths=source_relative \
	--go-grpc_out ./internal/pb --go-grpc_opt paths=source_relative \
	proto/*.proto

test:
	FAIL_USER_UPDATED=0 go test -v -cover ./...
etest:
	FAIL_USER_UPDATED=1 go test -v -cover ./...
