# StreakIt API

Event backend for four roles — Go, Gin, Ent, Postgres.

- How everything works, with diagrams: [docs/complete.md](docs/complete.md)
- Request walkthrough for Postman: [docs/postman-api-test.md](docs/postman-api-test.md)
- Original staff design: [docs/staff-foundation-api.md](docs/staff-foundation-api.md)

## Roles and routes

| Role | Account created by | Routes (under `/api/v1`) | Sees |
| --- | --- | --- | --- |
| `super_admin` | bootstrap / super admin | `/team/users`, `/partners`, `/attendees`, `/venues`, `/artists`, `/events`, `/audit` | everything |
| `admin` | super admin | same, without team writes or attendee blocking | own events and partners, attendees of own events |
| `partner` | staff | `/partner/events` (read-only, with stats and feedback) | assigned events |
| `attendee` | self (`POST /auth/register`) | `/attendee/...` (events, check-in, feedback, history, progress, badges) | published events |

A wrong role gets `403`; a row outside your scope gets `404`.

## Quick start

```sh
cp .env.example .env        # set JWT_SECRET and SUPERADMIN_* (see comments)
make db-up                  # Postgres via docker compose
make run                    # migrates (dev), bootstraps the super admin, serves :8080
```

Swagger UI: <http://localhost:8080/swagger/index.html> (on in every environment,
including production; set `SWAGGER_ENABLED=false` to hide it).
Call `POST /auth/login` first — the session lives in HttpOnly cookies, so the
UI's "Try it out" calls are authenticated automatically.

Endpoints are grouped by who can call them: Public, Any logged-in user, Super
Admin (`super_admin`), Admin (Sub-admin) (`admin`), Partner and Attendee. An
endpoint shared by several roles is listed under each one. Inside a role they are
split by resource (Events, Venues, ...), using tags named `Role - Resource`.

### Upgrading an existing local DB

The first version used integer user IDs; this slice uses UUIDs and
`Schema.Create` cannot change a column type. Reset your **local** DB once
(this deletes all local data):

```sh
make db-reset && make run
```

## Layout

```text
cmd/api              entrypoint (config → DB → server.New → listen)
cmd/migrate          generates versioned SQL migrations from the Ent schema
ent/schema           Ent schemas (only entrepo + database import ent)
internal/server      wiring of repos → services → handlers → router
internal/routes      URL map + per-route auth/role middleware
internal/handler     bind → service → envelope (no business rules)
internal/service     business rules, transactions, audit
internal/repository  interfaces + TxManager; entrepo (Ent) and memrepo (tests)
internal/dto         request/response shapes
internal/domain      core types
internal/apperror    typed errors with stable codes
internal/response    {success, message, data|error} envelope
internal/auth        bcrypt, HS256 JWT, refresh tokens
migrations/          Atlas-format versioned migrations
docs/swagger         generated OpenAPI (make swagger)
```

## Common tasks

| Task | Command |
| --- | --- |
| Unit + handler tests | `make test` |
| Integration tests (real Postgres) | `make test-integration` |
| Regenerate Ent code | `make generate` |
| Regenerate Swagger | `make swagger` |
| New migration after schema change | `make migrate-diff name=<name>` |
| Apply migrations (staging/prod, needs Atlas CLI) | `make migrate-apply DATABASE_URL=...` |

### Using Neon (hosted Postgres)

Paste the Neon connection string into `.env` as `DATABASE_URL=...` and you're
done. You don't need `make db-up` or Docker. `DATABASE_URL` overrides the
`DATABASE_HOST`/`PORT`/`USER`/`PASSWORD`/`NAME`/`SSLMODE` fields.

- App: use the **pooled** string (host contains `-pooler`).
- Migrations: use the **direct** string, e.g.
  `make migrate-apply DATABASE_URL='postgresql://...neon.tech/neondb?sslmode=require'`.
- Neon free tier suspends idle compute, so the first request after a pause can
  take a second or two while it wakes.

In staging/production keep `DATABASE_AUTO_MIGRATE=false` (the default there)
and apply `migrations/` with Atlas.

## API conventions

- Base path `/api/v1`. Every response: `{success, message, data}` or
  `{success:false, message, error:{code, fields?}}`.
- Mutating requests must send `Content-Type: application/json` (CSRF guard),
  even when they have no body (e.g. `POST /events/:id/publish`).
- `401 token_expired` → call `POST /auth/refresh`, then retry.
- `PATCH` on venues and events requires the current `version`; a stale
  version returns `409 conflict`.
- Status changes use `POST /:id/<action>` (block, retire, hide, publish, …).
- There are no hard deletes; "delete" means block / retire / hide / cancel.
