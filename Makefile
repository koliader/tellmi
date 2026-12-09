GO_MODULES := pkg services/gateway services/posts services/users tests
SQLC_SERVICES := services/users services/posts
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

# Code generators are pinned. protoc-gen-go, protoc-gen-go-grpc and sqlc are
# installed into bin/ at exactly these versions; protoc comes from the system
# and must match PROTOC_VERSION. Generated code is committed: regenerate with
# make proto / make sqlc, never edit it by hand.
PROTOC_VERSION := 36.2
PROTOC_GEN_GO_VERSION := v1.36.6
PROTOC_GEN_GO_GRPC_VERSION := v1.5.1
SQLC_VERSION := v1.30.0
TOOLS_BIN := $(CURDIR)/bin
PROTOC_GEN_GO := $(TOOLS_BIN)/.protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
PROTOC_GEN_GO_GRPC := $(TOOLS_BIN)/.protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)
SQLC := $(TOOLS_BIN)/.sqlc@$(SQLC_VERSION)

COMPOSE := docker compose -f deploy/local/compose.yaml
# Telemetry backends start with the stack unless OBSERVABILITY=0.
OBSERVABILITY ?= 1
STACK_ENV := $(if $(filter 1,$(OBSERVABILITY)),COMPOSE_PROFILES=observability OTEL_SDK_DISABLED=false,OTEL_SDK_DISABLED=true)

.PHONY: env build build-go build-web test test-db lint lint-go lint-web images run stop ps logs reset proto sqlc check-protoc

ENV_TEMPLATES := $(wildcard services/*/app.env.example tests/app.env.example)

# Creates each missing app.env from its app.env.example; never overwrites.
env: $(ENV_TEMPLATES:.example=)

%/app.env: | %/app.env.example
	cp $*/app.env.example $@

build: build-go build-web

build-go:
	@for m in $(GO_MODULES); do echo "==> go build $$m"; (cd $$m && go build ./...) || exit 1; done

build-web:
	cd web && pnpm install --frozen-lockfile && pnpm build

# -p 1: the users integration tests share one database between packages.
# They read DB_SOURCE from services/users/app.env unless it is set in the environment.
test:
	@for m in $(GO_MODULES); do echo "==> go test $$m"; (cd $$m && go test -race -p 1 -count=1 ./...) || exit 1; done

# A separate, migrated users database for the integration tests, on the
# stack's Postgres: they clear outbox_events, which the running users
# service reads. Needs make run first; safe to repeat.
TEST_DB_URL := postgresql://root:secret@postgres:5432/tellmi_users_test?sslmode=disable
test-db:
	$(COMPOSE) exec -T postgres sh -c "psql -U root -d postgres -tc \"SELECT 1 FROM pg_database WHERE datname = 'tellmi_users_test'\" | grep -q 1 || psql -U root -d postgres -c 'CREATE DATABASE tellmi_users_test'"
	$(COMPOSE) run --rm --no-deps --entrypoint migrate migrate-users -path /app/migration -database "$(TEST_DB_URL)" up

lint: lint-go lint-web

lint-go:
	@for m in $(GO_MODULES); do echo "==> golangci-lint $$m"; (cd $$m && $(GOLANGCI_LINT) run --config $(CURDIR)/.golangci.yml ./...) || exit 1; done

lint-web:
	cd web && pnpm lint

images:
	$(COMPOSE) build

# Builds, migrates and starts everything; returns once the services are up.
run:
	$(STACK_ENV) $(COMPOSE) up -d --build --wait

ps:
	$(COMPOSE) --profile observability ps

logs:
	$(COMPOSE) --profile observability logs -f $(SERVICE)

# Stops and removes the containers; data volumes are kept.
stop:
	$(COMPOSE) --profile observability down

# Like stop, and also deletes the database and telemetry volumes.
reset:
	$(COMPOSE) --profile observability down -v

proto: check-protoc $(PROTOC_GEN_GO) $(PROTOC_GEN_GO_GRPC)
	PATH="$(TOOLS_BIN):$$PATH" $(MAKE) -C pkg protoc

sqlc: $(SQLC)
	@for s in $(SQLC_SERVICES); do echo "==> sqlc $$s"; (cd $$s && $(TOOLS_BIN)/sqlc generate) || exit 1; done

check-protoc:
	@v=$$(protoc --version | awk '{print $$2}'); \
	[ "$$v" = "$(PROTOC_VERSION)" ] || { echo "protoc $(PROTOC_VERSION) required, found $$v"; exit 1; }

# A stamp file per tool version: changing a version above reinstalls the tool.
$(PROTOC_GEN_GO):
	GOBIN=$(TOOLS_BIN) go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	touch $@

$(PROTOC_GEN_GO_GRPC):
	GOBIN=$(TOOLS_BIN) go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)
	touch $@

$(SQLC):
	GOBIN=$(TOOLS_BIN) go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	touch $@
