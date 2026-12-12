# StudApp

Учебный кабинет с регистрацией и входом по email и выбором заведения. Сервер на Go находится в `backend/`, веб-интерфейс на React и TypeScript - в `frontend/`. [Архитектура](docs/ARCHITECTURE.md) · [OpenAPI](backend/api/openapi.yaml)

## Запуск и первый администратор

Выполняйте команды из корня проекта. Docker Compose поднимет PostgreSQL, применит миграции Flyway и запустит API и веб-интерфейс.

```bash
make up
make health
```

На пустой базе создайте первое заведение и администратора. Терминал запросит пароль из 8–128 символов и скроет ввод.

```bash
ADMIN_EMAIL=admin@example.test INSTITUTION_NAME='Учебное заведение' make create-admin
```

1. Откройте StudApp и выберите «Создать учетную запись». Зарегистрируйтесь с другим email. Затем войдите и проверьте экран «Нет доступных заведений». [StudApp](http://localhost:5173)
2. В отдельном профиле браузера войдите как администратор и откройте «Группы и роли» → «Участники» → «Добавить в заведение». Укажите email зарегистрированного пользователя и при необходимости назначьте роль.
3. Обновите кабинет пользователя. Должно появиться назначенное заведение. Выйдите в одной вкладке и обновите вторую. Откроется форма входа.

## Тестовые пользователи

Для ручных проверок можно наполнить базу локального StudApp тестовыми пользователями, группами и занятиями. Команда запросит общий пароль для новых тестовых учетных записей. У уже подготовленных пользователей действуют их текущие пароли.

```bash
make up
make test-data
```

Войдите на обычном адресе приложения с одной из учетных записей ниже. [StudApp](http://localhost:5173)

| Пользователь | Доступ сразу после подготовки |
| --- | --- |
| `admin@example.test` | Администратор заведения А |
| `admin-b@example.test` | Администратор заведения Б |
| `teacher@example.test` | Преподаватель «Математики» в А. Вторая дисциплина «История» подходит для проверки ограничения по дисциплине |
| `student@example.test` | Студент группы «А-101» в А, преподаватель «Информатики» в Б |
| `single@example.test` | Студент в А |
| `empty@example.test` | Учетная запись без членств, которую можно добавить в новую группу |

### Проверка через веб-интерфейс

1. Войдите как `admin@example.test`, откройте «Группы и роли» и создайте группу. Добавьте `single@example.test` по email. Нажмите на email в составе группы, выберите «Назначить роль», затем «Студент» и созданную группу. В карточке участника появятся роль и название группы.
2. В отдельном профиле браузера войдите как `teacher@example.test`. Откройте «Ассистенты дисциплин», выберите «Математика», найдите участника по email и назначьте его ассистентом. После обновления кабинета участника появится роль «Ассистент».

Во вкладке **«Участники»** отображаются первые 15 человек выбранного заведения. Кнопка **«Показать больше»** добавляет следующую порцию. Нажмите на email участника, чтобы открыть его роли.

### Проверка групп через API

После подготовки тестовых данных выполните в Bash с установленным `jq`. Пример входит администратором А, создает группу, добавляет в нее участника и запрашивает состав.

```bash
(
  set -euo pipefail
  origin=${E2E_BASE_URL:-http://localhost:5173}
  api="$origin/api"
  jar=$(mktemp)
  trap 'rm -f "$jar"' EXIT
  request() {
    curl -fsS -b "$jar" -c "$jar" -H "Origin: $origin" -H 'Content-Type: application/json' "$@"
  }

  read -rsp 'Пароль тестовых пользователей: ' password
  echo
  printf '%s' "$password" | jq -Rs '{email:"admin@example.test", password:.}' |
    request --data-binary @- "$api/account/login"

  institution=$(request "$api/account/session" | jq -er '.institutions[] | select(.name == "Заведение А") | .id')
  request -X PUT -d "{\"institutionId\":$institution}" "$api/account/session/institution" >/dev/null
  groups="$api/administration/institutions/$institution/groups"
  group=$(request -d "{\"name\":\"Практика-$(date +%s)\"}" "$groups" | jq -er '.id')
  request -d '{"email":"single@example.test"}' "$groups/$group/members" >/dev/null
  request "$groups/$group/members" | jq
  request -X POST "$api/account/logout"
)
```

В списке группы появится `single@example.test`. Повторная отправка того же участника в ту же группу сохраняет одну запись. Назначения, отзыв членства и настройки описаны в [OpenAPI](backend/api/openapi.yaml).

## Настройки

`WEB_PORT` задает порт сайта (5173), `APP_PORT` - порт API (8080), `POSTGRES_PORT` - порт PostgreSQL (5433). `APP_ORIGIN` задает точный адрес сайта для проверки изменяющих запросов. В Compose по умолчанию это `http://localhost` с портом `WEB_PORT`. Для развертывания за HTTPS-прокси укажите внешний адрес с `https://`. Сервер установит для cookie флаг `Secure`.

Cookie `studapp_session` содержит идентификатор текущего сеанса. Сервер хранит его хеш и проверяет срок действия при запросе. `SESSION_TTL` по умолчанию равен `24h`. Выход завершает текущий сеанс.

## Команды

| Команда | Действие |
| --- | --- |
| `make env`, `make up` | Подготовить конфигурацию, собрать и запустить сервисы |
| `make create-admin` | Создать первое заведение и администратора с заданными `ADMIN_EMAIL` и `INSTITUTION_NAME` |
| `make test-data` | Подготовить тестовые учетные записи и занятия в базе запущенного StudApp |
| `make health`, `make logs` | Проверить готовность Go и БД, посмотреть логи |
| `make down` | Остановить сервисы с сохранением тома PostgreSQL |
| `make migrate`, `make validate` | Применить и проверить миграции локальным Flyway |
| `make build`, `make run` | Собрать сервер и запустить его локально с настройками из `.env` |
| `make test`, `make check` | Запустить проверки Go и frontend, для `check` также сборку и `go vet` |

Для разработки вне Docker нужны Go 1.25, PostgreSQL 18, Flyway CLI 13.13.0 в `.tools/flyway-13.13.0/` и Node.js 22.12+ с npm. Укажите в `.env` подключения к одной БД для `DATABASE_URL` и `FLYWAY_*`. Выполните `make migrate`, затем `make run`. В другом терминале выполните `npm --prefix frontend ci` и `npm --prefix frontend run dev`. По умолчанию Vite направляет запросы в Go на порт 8080, для другого адреса задайте `BACKEND_URL`.

## Автоматическая проверка

```bash
npm --prefix frontend ci
make check
```

Для интеграционной проверки миграций и сессий задайте `ACCOUNT_TEST_DATABASE_URL` с адресом локальной PostgreSQL и запустите `make test`. Проверки Go создают и удаляют временные схемы в этой базе.

Playwright по умолчанию обращается к StudApp на порту 5173. Браузерные сценарии создают записи и меняют назначения в локальной базе. Для их запуска подготовьте тестовые данные и введите действующий общий пароль тестовых пользователей.

```bash
npm --prefix frontend exec -- playwright install chromium
read -rsp 'Пароль тестовых пользователей: ' TEST_USERS_PASSWORD
echo
TEST_USERS_PASSWORD="$TEST_USERS_PASSWORD" npm --prefix frontend run e2e
```

Если локальный сайт запущен на другом порту, задайте его адрес в `E2E_BASE_URL`.

## Расписание в кабинете

Откройте **«Расписание»** в личном кабинете. StudApp показывает текущую неделю в часовом поясе заведения. Кнопки «Предыдущая», «Сегодня» и «Следующая» переключают недели. Нажмите на занятие, чтобы открыть его карточку.

1. Войдите как `admin@example.test` и откройте тестовую неделю. Нажмите **«Создать занятие»**, выберите дисциплину «Математика» и найдите группу А-101 через поиск. Укажите email `teacher@example.test` и время. [Тестовая неделя в StudApp](http://localhost:5173/schedule?week=2026-12-07)
2. Откройте созданное занятие и нажмите **«Перенести»**. Укажите дату следующей недели и подтвердите. Карточка сохранит свой ID, а список откроет новую неделю.
3. В отдельном профиле браузера войдите как `student@example.test` и выберите заведение А. Откройте новую неделю и найдите перенесенное занятие. В профиле администратора отмените его и обновите кабинет студента. У занятия появится статус **«Отменено»**.

## Расписание занятий через API

После подготовки тестовых данных у группы А-101 есть математика 11 и 15 декабря 2026 года. У А-102 и заведения Б отдельные занятия. Часовой пояс хранится в `institutions.time_zone` (для примера `Europe/Moscow`, для новых записей по умолчанию `UTC`). Неделя определяется по началу занятия с местного понедельника включительно до следующего понедельника.

1. На сайте войдите как `admin@example.test` и выберите заведение А. В отдельном профиле браузера войдите как `student@example.test` и выберите А. В обоих профилях откройте расписание недели. Студент видит свою группу, администратор - обе. [Расписание недели](http://localhost:5173/api/schedule/lessons?week=2026-12-07)
2. В консоли страницы администратора выполните код ниже. Он создает отдельное занятие на основе справочных ID тестовой группы и выводит ссылку на карточку.

   ```js
   const url = '/api/schedule/lessons'
   const week = await (await fetch(url + '?week=2026-12-14')).json()
   const sample = week.lessons.find(l => l.groups.some(g => g.name === 'А-101'))
   async function send(method, path, data) {
     const response = await fetch(path, {
       method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(data)
     })
     if (!response.ok) throw Error(await response.text())
     return response.json()
   }
   const lesson = await send('POST', url, {
     disciplineId: sample.discipline.id, teacherId: sample.teacher.id,
     groupIds: sample.groups.map(g => g.id),
     startsAt: '2026-12-11T15:00:00+03:00', endsAt: '2026-12-11T16:00:00+03:00'
   })
   const card = url + '/' + lesson.id
   console.log(location.origin + card)
   ```

3. Откройте ссылку в профиле студента. В консоли администратора перенесите занятие на следующую неделю. Проверьте обе недели и ту же карточку у студента.

   ```js
   await send('PATCH', card, {action: 'move', startsAt: '2026-12-14T10:00:00+03:00', endsAt: '2026-12-14T11:00:00+03:00'})
   ```

4. Выполните `await send('PATCH', card, {action: 'cancel'})`. При обновлении карточки студент увидит `cancelled: true`. Повторная отмена сохраняет результат. При переключении студента на заведение Б ссылка на занятие А возвращает `404`, после выхода - `401`.

Автоматическая приемка через HTTP использует две независимые сессии. В `frontend/` с заданным `TEST_USERS_PASSWORD` выполните `npm run e2e -- schedule.api.spec.ts --project=desktop`. Интеграционный Go-сценарий использует `ACCOUNT_TEST_DATABASE_URL`, выполняется из `backend/` командой `go test ./internal/app -run TestScheduleHTTP -v` и создает отдельную схему. [Контракт API](backend/api/openapi.yaml)
