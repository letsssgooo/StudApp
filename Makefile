SHELL := /bin/bash
.SHELLFLAGS := -ec

FLYWAY := ../.tools/flyway-13.13.0/flyway
load_env = set -a; source ./.env; set +a;

.PHONY: build env run migrate validate health test check up down logs create-admin test-data

build:
	cd backend && go build -o ../bin/studapp ./cmd/studapp

env:
	@test -e .env || cp .env.example .env

run: build
	@$(load_env) exec ./bin/studapp

migrate validate:
	@$(load_env) cd backend && "$(FLYWAY)" -configFiles=flyway.toml $@

health:
	@$(load_env) curl -fsS "http://localhost:$${APP_PORT:-8080}/health"

test:
	cd backend && go test ./...
	cd frontend && npm test

check: build test
	cd backend && go vet ./...
	cd frontend && npm run build

up: env
	docker compose up --build -d --wait

create-admin:
	@: "$${ADMIN_EMAIL:?Укажите ADMIN_EMAIL}" "$${INSTITUTION_NAME:?Укажите INSTITUTION_NAME}"; \
	IFS= read -rsp 'Пароль первого администратора: ' admin_password; echo; \
	printf '%s' "$$admin_password" | docker compose exec -T app create-admin --email "$$ADMIN_EMAIL" --institution "$$INSTITUTION_NAME"

test-data:
	@if [[ -z "$${TEST_USERS_PASSWORD:-}" ]]; then IFS= read -rsp 'Пароль тестовых пользователей: ' TEST_USERS_PASSWORD; echo; fi; \
	export TEST_USERS_PASSWORD; docker compose exec -T -e TEST_USERS_PASSWORD app test-data

down:
	docker compose down

logs:
	docker compose logs -f
