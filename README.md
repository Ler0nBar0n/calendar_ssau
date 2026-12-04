# Календарь студенческих мероприятий (бэкенд на Go)

Бэкенд написан по ТЗ «Календарь студенческих мероприятий»: Go 1.22+, PostgreSQL 16, JWT, три роли
(`student`, `organizer`, `admin`), календарь с загруженностью дней, генерация документов (docx → PDF).

## Быстрый старт (Docker)

```bash
cp .env.example .env        # необязательно: без .env берутся настройки для разработки
docker compose up --build
```

| Что | Адрес |
|---|---|
| Фронтенд | http://localhost:8080 |
| API | http://localhost:8000/api/v1 |
| Swagger UI | http://localhost:8000/docs |
| ReDoc | http://localhost:8000/redoc |
| Проверка состояния | http://localhost:8000/health |

При старте сервер сам применяет миграции и создаёт тестовые данные (повторный запуск ничего не дублирует).
Первая сборка долгая: в образ ставится LibreOffice для конвертации в PDF.

**Тестовые пользователи** (пароль из `SEED_ADMIN_PASSWORD`, по умолчанию `Passw0rd123`):

| Email | Роль |
|---|---|
| admin@calendar.local | admin |
| organizer@calendar.local | organizer |
| student1@calendar.local, student2@calendar.local, student3@calendar.local | student |

Тестовые мероприятия приходятся на ноябрь 2026 года; после этой даты запись на них закрыта
(«мероприятие уже закончилось»), поэтому для проверки записи создайте новое мероприятие через `/admin/events`.

## Запуск без Docker

```bash
cd backend
go mod tidy                                   # один раз: создаст go.sum
export DATABASE_URL="postgres://calendar:calendar@localhost:5432/calendar?sslmode=disable"
go run ./cmd/server                           # миграции + сид + API на :8000
go run ./cmd/server migrate down              # откатить все миграции
go run ./cmd/docgen                           # по одному образцу каждого документа в ./docgen_out
```

Для PDF нужен LibreOffice (`soffice` в PATH, либо переменная `SOFFICE_PATH`) и кириллические шрифты.

## Настройки (переменные окружения)

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `DATABASE_URL` | `postgres://calendar:calendar@localhost:5432/calendar?sslmode=disable` | подключение к БД |
| `SECRET_KEY` | dev-значение | секрет подписи JWT |
| `ACCESS_TOKEN_EXPIRE_MINUTES` | 60 | срок жизни токена |
| `STORAGE_DIR` | `./storage` | где лежат сгенерированные документы |
| `TEMPLATES_DIR` | `./templates` | папка с `.docx`-шаблонами |
| `CORS_ORIGINS` | `http://localhost:8080,http://localhost:5173` | разрешённые origin через запятую |
| `SEED_ADMIN_PASSWORD` | `Passw0rd123` | пароль тестовых пользователей |
| `SIGNER_NAME` | `Иванов Иван Иванович` | подписант в документах |
| `PORT` / `SOFFICE_PATH` | `8000` / `soffice` | порт и путь к LibreOffice |

## Архитектура

```mermaid
flowchart LR
    F[Фронтенд nginx :8080] -- /api --> B[Go API :8000]
    B --> P[(PostgreSQL)]
    B --> S[(storage: docx/pdf)]
    B -. soffice --headless .-> L[LibreOffice]
```

```
backend/
  cmd/server        точка входа: миграции → сид → HTTP
  cmd/docgen        образцы документов (проверка шаблонов)
  migrations/       SQL-миграции (встроены в бинарник), up/down
  templates/        exemption.docx, thanks.docx, memo.docx
  internal/
    config/         настройки из окружения
    db/             подключение, запуск миграций, сид
    security/       bcrypt и JWT
    api/            обработчики: auth, events, admin, calendar, documents, references
    services/       ics, storage, documents (подстановка в docx + PDF)
    docs/           OpenAPI (/openapi.json), Swagger UI, ReDoc
```

Каждая задача ТЗ лежит в своём файле: `auth.go` (2), `events.go` (3), `admin.go` (4), `calendar.go` (5),
`documents.go` (7), `references.go` (8). Все ошибки возвращаются как `{"detail": "текст"}`; время — UTC, ISO 8601.

## Права доступа

| Действие | student | organizer | admin |
|---|:-:|:-:|:-:|
| Просмотр опубликованных мероприятий, запись и отмена, личный календарь, свои документы | ✅ | — | — |
| Просмотр всех мероприятий (включая черновики) | — | ✅ | ✅ |
| Создание мероприятий, отметка посещаемости, генерация документов | — | своё | ✅ |
| Пользователи и смена ролей, удаление документов, справочники (запись) | — | — | ✅ |

## Модель данных

```mermaid
erDiagram
    users ||--o{ events : "создаёт (created_by)"
    categories ||--o{ events : категория
    events ||--o{ registrations : запись
    users ||--o{ registrations : студент
    users ||--o{ personal_plans : планы
    users ||--o{ documents : "получает (user_id)"
    events |o--o{ documents : повод
    document_templates {
        bigint id PK
        text kind "exemption | thanks | memo"
        text file_path
        boolean is_active
    }
    users {
        bigint id PK
        text email UK
        text password_hash
        text full_name
        text role "student | organizer | admin"
        text group_name
        timestamptz created_at
    }
    categories {
        bigint id PK
        text name UK
    }
    events {
        bigint id PK
        text title
        text description
        text location
        bigint category_id FK
        timestamptz starts_at
        timestamptz ends_at
        int capacity "NULL = без ограничения"
        text status "draft | published | cancelled"
        bigint created_by FK
    }
    registrations {
        bigint id PK
        bigint event_id FK
        bigint user_id FK
        text status "registered | cancelled"
        boolean attended "NULL = не отмечено"
        timestamptz created_at
    }
    personal_plans {
        bigint id PK
        bigint user_id FK
        text title
        timestamptz starts_at
        timestamptz ends_at
        text note
    }
    documents {
        bigint id PK
        text kind
        bigint user_id FK
        bigint event_id FK
        text docx_path
        text pdf_path
        bigint created_by FK
        timestamptz created_at
    }
```

Ограничения: `ends_at > starts_at`, `capacity > 0`, `UNIQUE(event_id, user_id)`; записи и планы удаляются вместе с
пользователем или мероприятием (`ON DELETE CASCADE`); индексы по `events(starts_at, category_id, status)`,
`registrations(user_id)`, `personal_plans(user_id, starts_at)` и GIN `pg_trgm` по `events.title` для поиска.

## Важные правила

* **Запись на мероприятие** выполняется в одной транзакции с блокировкой строки мероприятия (`SELECT … FOR UPDATE`),
  поэтому последнее место не достанется двоим одновременно.
* **Загруженность дня** считается по числу занятий (мероприятия + личные планы): 0–1 — `green`, 2 — `yellow`,
  3–4 — `orange`, 5 и больше — `red`. Пороги — константы в начале `calendar.go`.
* **Удаление мероприятия** с записями не удаляет его, а переводит в `cancelled`.
* **Посещаемость** отмечается только после начала мероприятия и только у записанных студентов.
* **Документы**: теги вида `{{ student_name }}` в `.docx`-шаблонах заменяются данными, затем LibreOffice
  делает PDF. Шаблоны можно править в Word — достаточно сохранить теги (даже если Word разбил тег на части).
  Теги: `exemption` — `student_name, group_name, event_title, event_date, event_place, date_from, date_to, issue_date, signer_name`;
  `thanks` — `student_name, event_title, event_date, role, issue_date, signer_name`;
  `memo` — `author_name, recipient_name, subject, body, issue_date`.
* Файлы документов хранятся под именами `<uuid>.docx|pdf`; пользовательский ввод в путь не попадает.

## Примеры запросов

```bash
API=http://localhost:8000/api/v1

# вход и токен
TOKEN=$(curl -s $API/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"student1@calendar.local","password":"Passw0rd123"}' | jq -r .access_token)

# список мероприятий ноября, поиск по названию
curl -s "$API/events?date_from=2026-11-01&date_to=2026-11-30&q=лекция" -H "Authorization: Bearer $TOKEN"

# запись на мероприятие и отмена
curl -s -X POST   $API/events/5/register -H "Authorization: Bearer $TOKEN"
curl -s -X DELETE $API/events/5/register -H "Authorization: Bearer $TOKEN"

# загруженность по дням месяца и занятия дня
curl -s "$API/calendar/month?year=2026&month=12" -H "Authorization: Bearer $TOKEN"
curl -s "$API/calendar/day?date=2026-12-10"      -H "Authorization: Bearer $TOKEN"

# личный план и экспорт в .ics
curl -s $API/calendar/plans -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Библиотека","starts_at":"2026-12-10T14:00:00Z","ends_at":"2026-12-10T15:00:00Z"}'
curl -s "$API/calendar/export.ics" -H "Authorization: Bearer $TOKEN" -o calendar.ics

# генерация документа (организатор/админ) и скачивание PDF
ADMIN=$(curl -s $API/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"admin@calendar.local","password":"Passw0rd123"}' | jq -r .access_token)
curl -s $API/documents/generate -H "Authorization: Bearer $ADMIN" -H 'Content-Type: application/json' \
  -d '{"kind":"thanks","user_id":3,"event_id":1,"extra":{"role":"докладчик"}}'
curl -s "$API/documents/1/download?format=pdf" -H "Authorization: Bearer $ADMIN" -o thanks.pdf
```

## Тесты

```bash
cd backend
go test ./...                                   # модульные тесты (БД не нужна)
TEST_DATABASE_URL="postgres://calendar:calendar@localhost:5432/calendar_test?sslmode=disable" go test ./...
```

Интеграционные тесты (`internal/api`) требуют **отдельную пустую БД**: перед каждым тестом схема пересоздаётся
(`migrate down` → `up`), поэтому не указывайте рабочую базу. Тест генерации PDF пропускается, если `soffice` не найден.
Покрыто: регистрация и вход, просроченный и поддельный токен, права ролей, запись (дубль, нет мест, гонка 8 запросов
за одно место, закончившееся мероприятие), посещаемость, загруженность дней, изоляция личных планов, `.ics`, доступ к документам,
справочники, формат ошибок.
