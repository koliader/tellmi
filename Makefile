GO_MODULES := pkg services/gateway services/posts services/users tests
SQLC_SERVICES := services/users services/posts
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

LOCAL_STACK := deploy/local/run-local.sh
# Image tags live in run-local.sh, which runs them; read them from there.
image_tag = $(shell sed -n 's/^$(1)_IMG="\(.*\)"/\1/p' $(LOCAL_STACK))

.PHONY: env build build-go build-web test lint lint-go lint-web images run stop proto sqlc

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
	docker build -f services/Dockerfile --build-arg SERVICE=users -t $(call image_tag,USERS) .
	docker build -f services/Dockerfile --build-arg SERVICE=posts -t $(call image_tag,POSTS) .
	docker build -f services/Dockerfile --build-arg SERVICE=gateway --target service -t $(call image_tag,GATEWAY) .
	docker build -t $(call image_tag,CLIENT) web

# Expects the shared `rbm` and `redis` containers to be running (see run-local.sh).
run: images
	OBSERVABILITY=$${OBSERVABILITY:-1} $(LOCAL_STACK)

stop:
	$(LOCAL_STACK) stop

proto:
	$(MAKE) -C pkg protoc

sqlc:
	@for s in $(SQLC_SERVICES); do echo "==> sqlc $$s"; (cd $$s && sqlc generate) || exit 1; done
