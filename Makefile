GO_MODULES := pkg services/gateway services/posts services/users tests
SQLC_SERVICES := services/users services/posts
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

COMPOSE := docker compose -f deploy/local/compose.yaml
# Telemetry backends start with the stack unless OBSERVABILITY=0.
OBSERVABILITY ?= 1
STACK_ENV := $(if $(filter 1,$(OBSERVABILITY)),COMPOSE_PROFILES=observability OTEL_SDK_DISABLED=false,OTEL_SDK_DISABLED=true)

.PHONY: env build build-go build-web test lint lint-go lint-web images run stop ps logs reset proto sqlc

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
	@for m in $(GO_MODULES); do echo "==> go test $$m"; (cd $$m && go test -p 1 -count=1 ./...) || exit 1; done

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

proto:
	$(MAKE) -C pkg protoc

sqlc:
	@for s in $(SQLC_SERVICES); do echo "==> sqlc $$s"; (cd $$s && sqlc generate) || exit 1; done
