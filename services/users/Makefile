air:
	go install github.com/air-verse/air@latest
createdb:
	 docker exec -it pg16 createdb --username=root --owner=root tellmi_users
dropdb:
	 docker exec -it pg16 dropdb tellmi_users
mu:
	migrate -path internal/store/db/migration -database "postgresql://root:secret@127.0.0.1:5432/tellmi_users?sslmode=disable" -verbose up
md:
	migrate -path internal/store/db/migration -database "postgresql://root:secret@127.0.0.1:5432/tellmi_users?sslmode=disable" -verbose down
sqlc:
	sqlc generate
test:
	# integration tests share the dev DB (outbox_events); -p 1 serializes
	# packages so they don't interfere with each other
	go test -p 1 -v -cover ./...
evans:
	 evans --host localhost --port 8081 -r repl
dev:
	air -c .air.toml
server:
	go run cmd/main.go
