# StudApp

Backend учебного приложения: Go + PostgreSQL. [Архитектура](docs/ARCHITECTURE.md), [план первой итерации](docs/plans/iteration-01-project-setup.md).

## Запуск через Docker

Нужны Docker с Compose, GNU Make, Bash и curl.

```bash
make env
make up
make health
```

`make up` запускает PostgreSQL, выполняет миграции Flyway и запускает backend. Ожидаемый ответ `/health` - `{"status":"ok"}`.

Параметры - в `.env`. Приложение доступно на `localhost:8080`, БД `studapp` - на `localhost:5433`. `APP_PORT` и `POSTGRES_PORT` меняют внешние порты, `FLYWAY_USER` и `FLYWAY_PASSWORD` задают реквизиты БД. При смене реквизитов обновите также локальную `DATABASE_URL`.

Для повторного запуска выполните `make down`, затем `make up`. Данные сохраняются в именованном томе `postgres_data`. Пароль БД задается при создании тома.

## Локальный запуск backend

Нужны Go 1.25+, запущенная PostgreSQL 18 и [Flyway CLI 13.13.0](https://documentation.red-gate.com/flyway/reference/usage/command-line) в `.tools/flyway-13.13.0`.

```bash
make env
make migrate
make validate
make run
```

`DATABASE_URL` и `FLYWAY_*` в `.env` должны указывать на одну БД. Логи выводятся в JSON, остановка backend - `Ctrl+C`.

## Команды

| Команда | Назначение |
| --- | --- |
| `make env` | Создать `.env`, сохранив существующий файл |
| `make up` | Собрать и запустить сервисы в Docker |
| `make down` | Остановить сервисы с сохранением данных |
| `make logs` | Смотреть логи сервисов Docker |
| `make build` | Собрать `bin/studapp` |
| `make run` | Собрать и запустить backend локально |
| `make migrate` | Применить миграции локальным Flyway |
| `make validate` | Проверить миграции локальным Flyway |
| `make health` | Проверить `/health` на порте `APP_PORT` |
| `make test` | Выполнить тестирование |
| `make check` | Сборка, тестирование и `go vet` |
