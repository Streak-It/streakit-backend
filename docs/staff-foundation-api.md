# Staff foundation API

Design for the first StreakIt backend slice.

Stack: Go, Gin, Ent, Postgres. Auth: JWT in HttpOnly session cookies (email + password login). No token storage in `localStorage`.

Scope: **super admin** and **admin** only. Team catalog writes go live immediately and are logged. Partners, attendees, approval queues, venue maps, check-in, and streaks are out of this slice.

Sources: [idea.md](../idea.md), [StreakIt-Admin-Panels.pdf](StreakIt-Admin-Panels.pdf). Ignore Supabase from the PDF; this API uses Postgres and JWT.

---

## Context

The app in [`cmd/api/main.go`](../cmd/api/main.go) already loads config, connects Postgres through Ent, optionally syncs schema, and serves health checks with a `{success, message, data}` envelope. This slice extends that layout.

Today, wiring and migration kickoff live in `main.go`. **Move wiring into `internal/server`** so `main.go` stays thin (load config → connect DB → `server.New(...)` → listen). Health, `NoRoute`, and recovery handlers currently use `gin.H` directly; they move to the shared `response` package.

The stub [`ent/schema/user.go`](../ent/schema/user.go) and [`internal/domain/user.go`](../internal/domain/user.go) (today: `ID int`) are replaced. Domain keeps package path `internal/domain`; the `User` type becomes UUID-based.

Role mapping from the PDF:

| This slice  | PDF Mixing Desk |
| ----------- | --------------- |
| super_admin | Owner           |
| admin       | Ops / Editor    |

Moderator, Analyst, Green Room (partners), and the fan app stay for later.

**Hard delete:** [idea.md](../idea.md) says the super admin can delete users/events. This slice intentionally uses **soft status only** (block / retire / hide / cancel / unpublish). Hard delete can be added later if product requires it.

---

## Layering

One request path:

```text
Router → Middleware → Handler → Service → Repository → Ent → Postgres
```

| Layer      | Responsibility |
| ---------- | -------------- |
| Handler    | Bind JSON, call service, write response envelope. No Ent, no business rules. |
| Service    | Business rules (who may do what, time order, last-super-admin guard). Writes audit in the same transaction. |
| Repository | Interfaces. Ent implementation lives in `repository/entrepo`. |
| Domain     | Structs in `internal/domain` returned by services (replace the existing int-ID stub). |
| DTO        | Request and response shapes in `internal/dto`. |
| Errors     | Typed app errors with a stable `code`. One mapper → HTTP status + failure envelope. |

**Ent import rule:** services and handlers never import `ent`. `internal/database` and `entrepo` may. Transactions go through a `TxManager` interface (e.g. `WithinTx(ctx, fn)`) implemented with Ent; repositories read the transactional client from context when present.

---

## Response envelope and errors

### Success

```json
{
  "success": true,
  "message": "...",
  "data": {}
}
```

### Failure

```json
{
  "success": false,
  "message": "...",
  "error": {
    "code": "validation_error",
    "fields": [{ "field": "email", "message": "required" }]
  }
}
```

`error.fields` is present only for `validation_error`. Otherwise omit `fields` or use `null`.

### Error codes and HTTP status

| Code                   | HTTP | When |
| ---------------------- | ---- | ---- |
| `validation_error`     | 422  | Request body / query failed validation |
| `invalid_credentials`  | 401  | Bad email/password, or blocked user on login/refresh (same message — no enumeration) |
| `unauthorized`         | 401  | Missing / invalid access cookie |
| `token_expired`        | 401  | Access JWT expired; client should call `POST /auth/refresh` |
| `forbidden`            | 403  | Authenticated but wrong role / self-action denied |
| `not_found`            | 404  | Entity missing |
| `conflict`             | 409  | Unique violation, optimistic-lock version mismatch, illegal state transition |
| `rate_limited`         | 429  | Login (and similar) rate limit |
| `internal_error`       | 500  | Unexpected failure (generic message to client) |

Typed Go errors use these same code strings (one naming scheme).

### List response shape

```json
{
  "success": true,
  "message": "OK",
  "data": {
    "items": [],
    "page": 1,
    "page_size": 20,
    "total": 0
  }
}
```

---

## Auth and roles

- Email + password. No public signup. No email sender.
- Super admin creates an admin by setting email, name, and password in the API.
- Passwords: bcrypt. Policy: minimum **12** characters; reject inputs longer than **72** bytes (bcrypt truncation). Same rules for bootstrap `SUPERADMIN_PASSWORD`.
- **Session cookies only** — never return tokens in the JSON body for `localStorage` / `sessionStorage`.

### Cookie model

| Cookie          | Contents                        | Flags |
| --------------- | ------------------------------- | ----- |
| `access_token`  | JWT (claims below), short TTL   | `HttpOnly`, `Secure` (prod), `SameSite=Lax`, `Path=/` |
| `refresh_token` | Opaque random token             | `HttpOnly`, `Secure` (prod), `SameSite=Lax`, `Path=/api/v1/auth` |

- Access JWT default TTL: `15m`.
- Refresh cookie TTL matches `JWT_REFRESH_TTL` (default **`168h`** — Go `time.ParseDuration` does not accept `7d`).
- Login and refresh: `Set-Cookie` for both. Response body is user profile only (`id`, `name`, `email`, `role`) — no tokens.
- Logout: clear both cookies (`Max-Age=0`) and revoke that refresh row.

### JWT

- Algorithm: **HS256 only**; verify with algorithm pinned (reject `none` / unexpected algs).
- Claims: `sub` (user UUID), `role`, `iat`, `exp`.
- `JWT_SECRET`: required, minimum **32 bytes**. Reject empty / placeholder values in production.

### Middleware (every authenticated request)

1. Read `access_token` cookie (not `Authorization: Bearer`).
2. Verify JWT (alg + signature + expiry). Expired → `token_expired`.
3. **Load the user from the DB** using `sub`. Take **role and status from the DB**, not from the token claims (stale role / block within the 15m window).
4. If user missing or `blocked` → `unauthorized` / `invalid_credentials` as appropriate for the route.
5. Store caller on context. Role middleware allows `super_admin` or both roles.

### Refresh rules

- Rotate refresh on every successful refresh; store only a hash; unique index on `token_hash`.
- **Reuse detection:** if a presented refresh token is already revoked or unknown-but-looks-like-ours, **revoke all refresh tokens for that user**.
- On **block**, **role change**, or **password change**: revoke **all** of that user’s refresh tokens and clear cookies if it is the current session.

### Login security

- Rate-limit `POST /auth/login` (e.g. per IP + per email bucket). Exceeded → `rate_limited`.
- Unknown email: still run bcrypt against a dummy hash so timing matches a real miss. Always return `invalid_credentials` with the same message for wrong password, unknown email, and blocked account.
- Successful login updates `last_login_at` and is audited. Failed login is **not** written to the audit log (noise / enumeration surface).

### CSRF and CORS (decision)

- Default assumption: admin UI and API are **same-site** (e.g. `app.streakit…` and `api.streakit…`). `SameSite=Lax` is enough; no double-submit CSRF token in this slice.
- Additionally require `Content-Type: application/json` on state-changing routes (POST / PATCH / PUT / DELETE) so simple form posts cannot trigger mutations.
- If the UI is on a different site, set `CORS_ORIGINS` to that exact origin, enable `Allow-Credentials: true`, and never use `*`. Clients use `credentials: "include"`. Cross-site would need an extra CSRF mechanism later; not in this slice.

### Bootstrap

- On startup: if at least one active `super_admin` exists → do nothing.
- If none exist and `SUPERADMIN_EMAIL` / `SUPERADMIN_PASSWORD` / `SUPERADMIN_NAME` are all set and valid → create that user.
- If none exist and env is incomplete → **fail startup** with a clear error (do not warn-and-continue with an open system).

### Config (new)

| Variable              | Notes |
| --------------------- | ----- |
| `JWT_SECRET`          | Required; ≥ 32 bytes; reject placeholders in production |
| `JWT_ACCESS_TTL`      | Default `15m` |
| `JWT_REFRESH_TTL`     | Default `168h` (not `7d`) |
| `COOKIE_SECURE`       | Default true in production / staging; false locally over http |
| `COOKIE_DOMAIN`       | Optional; empty = host-only |
| `CORS_ORIGINS`        | Comma-separated origins allowed with credentials; empty = no CORS |
| `LOGIN_RATE_LIMIT_*`  | Tunables for login rate limit (exact keys at implementation) |
| `SUPERADMIN_EMAIL`    | Bootstrap only |
| `SUPERADMIN_PASSWORD` | Bootstrap only; must pass password policy |
| `SUPERADMIN_NAME`     | Bootstrap only |

### Permissions

| Action | super_admin | admin |
| ------ | ----------- | ----- |
| Login / refresh / logout / me / change own password | yes | yes |
| Create / update team users; block / unblock; change role | yes | no |
| List team users | yes | yes |
| Venues / artists / events CRUD and status actions | yes | yes |
| Read audit log | yes | yes |

Extra guards:

- Last active super admin cannot be blocked or demoted.
- A user **cannot block themselves** or **change their own role**.
- Password change: `POST /auth/password` with current + new; revokes all refresh tokens for that user.

### Soft status (intentional; no hard delete)

- users → `blocked` / `active`
- venues → `retired` / `active`
- artists → `hidden` / `active`
- events → see state machine below

---

## Data model

Every table has:

- `id` (UUID, primary key)
- `created_at`, `updated_at` (`timestamptz`, UTC)

Omit geometry, orgs, ticket-domain allow-lists, and change requests so they can be added later without renaming these tables.

### Migrations (UUID switch)

- Current stub User uses **int** ids. `Schema.Create` will **not** rewrite an existing int `id` column to UUID.
- **Local / empty DBs:** drop and recreate (document in README / Makefile, e.g. `db-reset`).
- **Production path:** auto-migrate stays **off** in production ([`config.go`](../internal/config/config.go)). Introduce **Atlas versioned migrations** generated from Ent schemas for any environment that already has data. Until Atlas is wired, treat schema changes as “drop local DB + `Schema.Create` in development only.”

### User

| Field | Notes |
| ----- | ----- |
| name | required |
| email | trim + lower-case before save; unique index |
| password_hash | never appear in API or audit `before`/`after` |
| role | `super_admin` \| `admin` |
| status | `active` \| `blocked` |
| last_login_at | nullable |

### Refresh token

| Field | Notes |
| ----- | ----- |
| user_id | FK → user |
| token_hash | unique index |
| expires_at | |
| revoked_at | nullable |

### Venue

| Field | Notes |
| ----- | ----- |
| name, city | required |
| address, info | optional text |
| timezone | IANA name (e.g. `Asia/Kolkata`); default `Asia/Kolkata` for this product |
| status | `active` \| `retired` |
| version | int, start at 1; **optimistic locking on PATCH** |

### Artist

| Field | Notes |
| ----- | ----- |
| name | required |
| slug | unique; generated from name; on rename, regenerate; on collision append `-2`, `-3`, … |
| status | `active` \| `hidden` |

### Event

| Field | Notes |
| ----- | ----- |
| venue_id | required FK |
| title | optional |
| description | optional |
| doors_open_at | nullable `timestamptz` (UTC) |
| scheduled_start_at | nullable in draft; **required to publish** |
| expected_end_at | nullable |
| ticket_url | optional; if set, `https` only, no userinfo |
| publish_state | `draft` \| `published` |
| status | `scheduled` \| `cancelled` \| `postponed` |
| version | int; **optimistic locking on PATCH** — client sends `version`, mismatch → `conflict` |
| created_by, updated_by | user UUIDs |

Times are stored as **`timestamptz` in UTC**. Venue `timezone` is for display / later window logic, not for rewriting stored instants.

### Lineup row

| Field | Notes |
| ----- | ----- |
| event_id, artist_id | unique together `(event_id, artist_id)` |
| billing | `headliner` \| `support` |
| sort_order | int |

Replacing the lineup is one request (`PUT`).

### Audit log

| Field | Notes |
| ----- | ----- |
| actor_id | **nullable** (system / bootstrap) |
| action | e.g. `user.create`, `event.publish`, `auth.login` |
| entity_type, entity_id | |
| before, after | JSON of changed fields only; **never** `password_hash` |
| request_id | from request-id middleware |
| created_at | |

- Inserts only from application code (no updates/deletes via API).
- Audited: successful login, password change, and all catalog / team mutations.
- Not audited: failed login.
- Indexes: `(entity_type, entity_id)`, `actor_id`, `created_at`.

### Catalog rules

1. When comparing times, ignore nulls; if both ends of a pair are set, require doors ≤ start ≤ end.
2. Publish requires: venue `active`, `scheduled_start_at` set, at least one `headliner`, and times that satisfy rule 1.
3. **Retired venue / hidden artist:** cannot be newly attached on publish or lineup replace. An already-published event may keep historical links after a later retire/hide (no auto-unpublish).
4. Cancel / postpone / unpublish / restore follow the state machine below.
5. Ticket URL, if set, must be `https` with no userinfo. Domain allow-list comes later.
6. Artist slug: see Artist table. Unique index enforces uniqueness.

### Event state machine

| From | Action | To |
| ---- | ------ | --- |
| draft + scheduled | `publish` | published + scheduled |
| published + scheduled | `unpublish` | draft + scheduled |
| published + scheduled | `cancel` | published + cancelled |
| published + scheduled | `postpone` (new times required) | published + **scheduled** (times updated; brief `postponed` only if new start unknown — this slice always requires new times, so result is scheduled) |
| published + cancelled | `restore` | published + scheduled |
| draft + \* | `cancel` | not allowed (delete-as-draft stays draft; or soft-cancel only when published) |

`postponed` status is reserved if we later allow “date unknown”; for this slice, postpone always supplies new times and lands on `scheduled`.

Optimistic locking: every `PATCH` on venue/event includes `version`; success increments `version`.

---

## HTTP API

Base path: `/api/v1`.

Swagger UI via swaggo, generated into `docs/swagger`, mounted in every environment (including production) unless `SWAGGER_ENABLED=false`. Document cookie auth with `@securityDefinitions.apikey` / `@in cookie` (cookie name `access_token`).

**Status-change style (one pattern):** dedicated `POST …/:id/<action>` endpoints for status transitions. Field edits use `PATCH`. No “block via PATCH body” mixed style.

### Auth

- `POST /auth/login` — sets cookies; body returns user only
- `POST /auth/refresh` — rotates refresh + new access cookie; body returns user only
- `POST /auth/logout` — clears cookies, revokes refresh
- `GET /auth/me` — access cookie + DB user
- `POST /auth/password` — `{ current_password, new_password }`; revokes all refresh tokens

### Team (writes: super_admin only)

- `POST /team/users`
- `GET /team/users`
- `GET /team/users/:id`
- `PATCH /team/users/:id` — name / email only (not status or role)
- `POST /team/users/:id/block`
- `POST /team/users/:id/unblock`
- `POST /team/users/:id/role` — body `{ "role": "admin" | "super_admin" }`

### Venues

- `POST /venues`
- `GET /venues`
- `GET /venues/:id`
- `PATCH /venues/:id` — includes `version`
- `POST /venues/:id/retire`
- `POST /venues/:id/restore`

### Artists

- `POST /artists`
- `GET /artists`
- `GET /artists/:id`
- `PATCH /artists/:id`
- `POST /artists/:id/hide`
- `POST /artists/:id/unhide`

### Events

- `POST /events`
- `GET /events`
- `GET /events/:id`
- `PATCH /events/:id` — includes `version`
- `PUT /events/:id/lineup`
- `POST /events/:id/publish`
- `POST /events/:id/unpublish`
- `POST /events/:id/cancel`
- `POST /events/:id/postpone` — body with new times
- `POST /events/:id/restore` — from cancelled back to scheduled

### Audit

- `GET /audit` — filters: `entity_type`, `entity_id`, `actor_id`, `from`, `to` (timestamptz range); sort `created_at desc` default; optional `sort=created_at| -created_at`

### Lists

- Query: `page`, `page_size` (default 20, max 100), optional `sort`
- Filters: venues by city/name/status; artists by name/status; events by publish_state/status/venue_id
- Response: `{ items, page, page_size, total }` inside `data`

### Validation

Gin validator tags → `validation_error` with `error.fields`.

---

## Package layout

```text
internal/
  apperror/            # typed errors + codes
  response/            # success / failure envelope (also health, NoRoute, recovery)
  auth/                # bcrypt + JWT issue/verify
  middleware/auth.go   # cookie JWT + DB user load
  domain/              # replace existing stub types
  dto/
  repository/          # interfaces + TxManager
  repository/entrepo/  # Ent implementations (only place besides database that imports ent)
  service/             # Auth, Team, Venue, Artist, Event, Audit (+ interfaces)
  handler/
  routes/
  server/              # move wiring here from main.go
ent/schema/
docs/swagger/          # generated OpenAPI
```

Atlas migration files (when added): e.g. `migrations/` at repo root, generated from Ent; production applies versioned SQL, not `Schema.Create`.

---

## Tests

**Unit / handler (no Postgres):**

- Service tests with fake repositories: login failure, blocked user, last-super-admin guard, self-block denied, publish without headliner, time-order rejection, version conflict.
- Handler tests with `httptest`: login sets HttpOnly cookie flags; missing cookie; `token_expired`; admin hitting a super-admin route; password change.

**Integration (real Postgres via testcontainers or compose):**

- Event create + audit row commit in one transaction (rollback leaves neither).
- Refresh rotation and reuse → all sessions revoked.
- Unique constraints: email, slug, lineup `(event_id, artist_id)`, refresh `token_hash`.

`make test` remains `go test -race -v ./...` (as in the current Makefile).

---

## Build order

1. `apperror`, `response`, JWT/cookie config, auth helpers, CORS middleware, move wiring into `internal/server`, Swagger skeleton.
2. Replace stub User / domain; add refresh tokens, venues, artists, events, lineup, audit; regenerate Ent; document local DB reset; start Atlas path for non-dev.
3. Login (rate limit + timing-safe miss), refresh (reuse detection), logout, me, password change, super-admin bootstrap (fail if missing), team user management with refresh revocation rules.
4. Venue / artist / event services with optimistic locking, lineup, state-machine actions, audit in the same transaction.
5. Handlers, auth + role middleware (DB user load), `/api/v1` routes, cookie Swagger security.
6. Unit + integration tests above.

---

## Out of scope

- Partner orgs / Green Room
- Fan accounts, check-in, streaks, badges, ratings
- Approval / change-request engine
- Venue polygons / geofence
- Ticket-domain allow-list
- MFA, email invites / SMTP
- Cross-site CSRF tokens (only needed if UI leaves same-site)
- Hard deletes

Room for later: nullable `org_id` on events, richer `postponed` without a date.
