SHELL := /bin/bash
.SHELLFLAGS := -ec

FLYWAY := .tools/flyway-13.13.0/flyway

# Настройки приложения и Flyway берем из .env.
load_env = set -a; source ./.env; set +a;

.PHONY: build env run migrate validate health test check up down logs

build:
	go build -o bin/studapp ./cmd/studapp

env:
	@test -e .env || cp .env.example .env

run: build
	@$(load_env) exec ./bin/studapp

migrate:
	@$(load_env) "$(FLYWAY)" -configFiles=flyway.toml migrate

validate:
	@$(load_env) "$(FLYWAY)" -configFiles=flyway.toml validate

health:
	@$(load_env) curl -fsS "http://localhost:$${APP_PORT:-8080}/health"

test:
	go test ./...

check: build test
	go vet ./...

up: env
	docker compose up --build -d --wait

down:
	docker compose down

logs:
	docker compose logs -f
