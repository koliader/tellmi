air:
	go install github.com/air-verse/air@latest
createdb:
	 docker exec -it pg16 createdb --username=root --owner=root tellmi_posts
dropdb:
	 docker exec -it pg16 dropdb tellmi_posts
mu:
	migrate -path internal/store/db/migration -database "postgresql://root:secret@127.0.0.1:5432/tellmi_posts?sslmode=disable" -verbose up
md:
	migrate -path internal/store/db/migration -database "postgresql://root:secret@127.0.0.1:5432/tellmi_posts?sslmode=disable" -verbose down
sqlc:
	sqlc generate
gen:
	make sqlc
test:
	go test -v -cover ./...
evans:
	 evans --host localhost --port 8082 -r repl
dev:
	air -c .air.toml
server:
	go run cmd/main.go
