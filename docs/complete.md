# StreakIt API: what was built and how it works

This explains the whole backend after `docs/plan.md` was implemented: who can do what, how a request travels through the code, and what happens at each step. The diagrams are Mermaid; GitHub shows them directly, and VS Code needs a Mermaid preview extension.

**Contents**

1. [The big picture](#1-the-big-picture)
2. [The four roles](#2-the-four-roles)
3. [The full journey of one event](#3-the-full-journey-of-one-event)
4. [How a request travels through the code](#4-how-a-request-travels-through-the-code)
5. [Login and sessions](#5-login-and-sessions)
6. [Who can see which row](#6-who-can-see-which-row)
7. [Event lifecycle](#7-event-lifecycle)
8. [Assigning a partner](#8-assigning-a-partner)
9. [Check-in, points, streaks and badges](#9-check-in-points-streaks-and-badges)
10. [Feedback and stats](#10-feedback-and-stats)
11. [Blocking an account](#11-blocking-an-account)
12. [Database](#12-database)
13. [All endpoints](#13-all-endpoints)
14. [Error codes](#14-error-codes)
15. [Where to find things in the code](#15-where-to-find-things-in-the-code)
16. [Run it and try it](#16-run-it-and-try-it)
17. [Differences from the plan, and known gaps](#17-differences-from-the-plan-and-known-gaps)

---

## 1. The big picture

Staff create events and partners. Attendees register themselves, check in to events and rate them. Partners read the results for the events assigned to them.

```mermaid
flowchart LR
    SA[Super admin] -->|creates| AD[Admin]
    SA -->|manages everything| EV
    AD -->|creates| PA[Partner]
    AD -->|creates and publishes| EV[Event]
    AD -->|assigns partner to| EV
    AT[Attendee] -->|registers, then checks in to| EV
    AT -->|rates| EV
    EV -->|attendance, ratings, comments| PA
    EV -->|points, streak, badges| AT
```

Before this work the API had only super admin and admin, plus team, venues, artists, events and audit. This is what was added:

| Added | What it does |
| --- | --- |
| Partner and attendee roles | Two more kinds of account on the same login |
| Self-registration | Attendees sign up; nobody else can |
| Partner accounts | Staff create, edit and block partners |
| Admin scoping | An admin now sees only their own events and partners |
| Partner assignment | Link one partner to an event |
| Check-in | One per attendee per event, inside a time window |
| Points, streaks, badges | Updated automatically by a check-in |
| Feedback and stats | One rating per attendee per event, plus totals |
| Partner portal, attendee app routes | Separate route groups for each role |

---

## 2. The four roles

| Action | Super admin | Admin | Partner | Attendee |
| --- | --- | --- | --- | --- |
| Log in, log out, change own password | yes | yes | yes | yes |
| Create the account | setup or super admin | super admin | any staff | self-registration |
| Read the team list | yes | yes | no | no |
| Create, block or change role of team members | yes | no | no | no |
| Venues and artists | yes | yes | no | no |
| Create events | yes | yes | no | no |
| See events | all | own only | assigned only | published only |
| Edit, publish, cancel events | all | own only | no | no |
| Manage partners | all | own only | no | no |
| See attendees | all | those who attended own events | no | no |
| Block attendees | yes | no | no | no |
| See stats and feedback | all events | own events | assigned events | no |
| Check in, rate, history, badges | no | no | no | yes |
| Audit log | yes | yes | no | no |

"Own" means `created_by` is that admin.

---

## 3. The full journey of one event

```mermaid
sequenceDiagram
    autonumber
    actor A as Admin
    participant API as StreakIt API
    actor P as Partner
    actor F as Attendee

    A->>API: POST /partners
    A->>API: POST /venues and POST /artists
    A->>API: POST /events (starts as draft)
    A->>API: PUT /events/:id/lineup
    A->>API: PUT /events/:id/partner
    A->>API: POST /events/:id/publish
    Note over API: Attendees can see the event from here on

    F->>API: POST /auth/register
    API-->>F: Logged in through cookies
    F->>API: GET /attendee/events
    Note over F,API: Doors open
    F->>API: POST /attendee/events/:id/check-in
    API-->>F: 10 points, streak 1, badge first_checkin
    F->>API: POST /attendee/events/:id/feedback
    API-->>F: Saved, badge first_feedback awarded
    F->>API: GET /attendee/badges/first_checkin/share
    API-->>F: Text ready to post

    P->>API: POST /auth/login
    P->>API: GET /partner/events/:id/stats
    API-->>P: Attendance 1, average rating
    P->>API: GET /partner/events/:id/feedback
    API-->>P: Name, rating, comment (never the email)
```

---

## 4. How a request travels through the code

Every request takes the same path. Each layer has one job and only talks to the next one.

```mermaid
flowchart TD
    C[Client] --> MW
    subgraph MW[Middleware]
        direction LR
        M1[Request ID] --> M2[Logger] --> M3[Panic recovery] --> M4[CORS] --> M5[Body limit] --> M6[JSON only] --> M7[Logged in?] --> M8[Right role?]
    end
    MW --> H[Handler<br/>read and validate input]
    H --> S[Service<br/>business rules, scope, transaction, audit]
    S --> R[Repository<br/>database queries]
    R --> D[(PostgreSQL)]
    H --> O[Response envelope<br/>success, message, data or error]
    O --> C
```

| Layer | Folder | Never does |
| --- | --- | --- |
| Routes | `internal/routes` | Business logic |
| Handler | `internal/handler` | Business rules or SQL |
| Service | `internal/service` | HTTP or Ent imports |
| Repository | `internal/repository/entrepo` | Business rules |

There are two permission checks, and both matter:

1. **Middleware** checks the role: "is this caller an admin at all?" Failing gives `403`.
2. **Service** checks the row: "is this *their* event?" Failing gives `404`.

---

## 5. Login and sessions

Tokens live in HttpOnly cookies and never appear in a response body.

| Cookie | Default lifetime | Purpose |
| --- | --- | --- |
| `access_token` | 15 minutes | Sent with every request |
| `refresh_token` | 7 days | Only used to get a new pair |

```mermaid
sequenceDiagram
    autonumber
    actor U as Any user
    participant API
    participant DB as PostgreSQL

    alt New attendee
        U->>API: POST /auth/register {name, email, password}
        API->>API: Rate limit, validate, hash password
        API->>DB: Save user (role is always attendee), session, audit
    else Existing user
        U->>API: POST /auth/login {email, password}
        API->>API: Rate limit, compare password, check not blocked
        API->>DB: Save last login, session, audit
    end
    API-->>U: Both cookies set

    U->>API: Any request with access_token
    API->>DB: Load the user (role and status are always fresh)
    API-->>U: Response

    Note over U,API: 15 minutes later
    U->>API: Any request
    API-->>U: 401 token_expired
    U->>API: POST /auth/refresh
    API->>DB: Cancel old refresh token, save a new one
    API-->>U: New cookies, retry the request
```

If a refresh token that was already used is sent again, the API treats it as stolen and ends every session of that user.

Registration has no `role` field. Sending one is rejected with `422`, so nobody can sign up as staff or partner.

---

## 6. Who can see which row

This single rule decides every event read. It lives in `internal/service/common.go` (`eventVisible` for one event, `scopeEvents` for lists).

```mermaid
flowchart TD
    Q[Request for an event] --> R{Role?}
    R -->|super admin| OK[Allowed]
    R -->|admin| A{created_by = me?}
    R -->|partner| P{partner_id = me?}
    R -->|attendee| T{Published?}
    A -->|yes| OK
    P -->|yes| OK
    T -->|yes| OK
    A -->|no| N[404 not found]
    P -->|no| N
    T -->|no| N
```

**Why 404 and not 403?** A `403` would confirm that the ID exists. The message is also identical to the one for a missing ID, so the two cannot be told apart.

Venue catalog reads stay staff-only. Partners and attendees get `403` from `/venues`. They learn a venue's name and city only as a `venue` object on an event they can already see:

```json
"venue": { "id": "...", "name": "Blue Frog", "city": "Mumbai", "timezone": "Asia/Kolkata" }
```

The address, info, status and version of a venue are never included. Guessing another event id still returns `404` and no venue body.

---

## 7. Event lifecycle

An event has a publish state (`draft` or `published`) and a status (`scheduled` or `cancelled`).

```mermaid
stateDiagram-v2
    state "Draft, scheduled" as D
    state "Published, scheduled" as P
    state "Published, cancelled" as C

    [*] --> D: create
    D --> P: publish
    P --> D: unpublish
    P --> P: postpone (new times)
    P --> C: cancel
    C --> P: restore

    note right of D: Hidden from attendees
    note right of P: Check-in possible
    note right of C: Visible, check-in refused
```

Publishing needs an active venue, a start time, times in the right order, and at least one headliner. Any other move returns `409`.

Each change adds 1 to `version`. `PATCH` must send the current version, so two people editing at once cannot silently overwrite each other.

---

## 8. Assigning a partner

`PUT /events/:id/partner` with `{"partner_id": "<uuid>"}`, or `{"partner_id": null}` to clear.

```mermaid
flowchart TD
    A[PUT /events/:id/partner] --> B{partner_id in body?}
    B -->|missing| E1[422 required]
    B -->|null or uuid| C{Event in my scope?}
    C -->|no| E2[404]
    C -->|yes| D{Value?}
    D -->|null| CL[Clear partner]
    D -->|uuid| F{Is a partner I may use?}
    F -->|no| E3[422 partner not found]
    F -->|yes| G{Active?}
    G -->|no| E4[422 partner is blocked]
    G -->|yes| S[Save partner]
    CL --> V[version + 1, audit event.partner_assign]
    S --> V
```

An empty body `{}` is an error on purpose, so a client bug cannot remove a partner by accident.

---

## 9. Check-in, points, streaks and badges

### What happens on check-in

Everything inside the box is one database transaction: either all of it is saved or none of it.

```mermaid
flowchart TD
    S[POST /attendee/events/:id/check-in] --> V{Published?}
    V -->|no| N[404]
    V -->|yes| ST{Scheduled, and inside the window?}
    ST -->|no| X1[409]
    ST -->|yes| T1
    subgraph TX[One transaction]
        T1[Lock the attendee's row] --> T2{Already checked in?}
        T2 -->|no| T3[Save check-in]
        T3 --> T4[+10 points, new streak, longest streak]
        T4 --> T5[Audit check_in.create]
        T5 --> T6[Award badges not held yet<br/>and audit each one]
    end
    T2 -->|yes| X2[409 Already checked in]
    T6 --> OK[201 with points, streak and new badges]
```

### When check-in is open

| | If set on the event | If not set |
| --- | --- | --- |
| Opens | `doors_open_at` | 2 hours before the start |
| Closes | `expected_end_at` | 8 hours after the start |

Check-in is on trust: there is no ticket, QR or location check yet.

### How the streak moves

Days are **UTC** calendar days, counted from the previous check-in.

```mermaid
flowchart LR
    A[Check-in] --> B{Days since the last one?}
    B -->|first ever| C[Streak = 1]
    B -->|same day| D[No change]
    B -->|1 to 30| E[Streak + 1]
    B -->|31 or more| F[Back to 1]
```

UTC midnight is 5:30 AM in India. A show at 9 PM and an after-party at 1 AM IST therefore count as the same day.

`longest_streak` keeps the best value and never goes down.

### Badges

| Code | Title | Earned by |
| --- | --- | --- |
| `first_checkin` | First night out | First check-in |
| `streak_3` | On a streak | Streak of 3 |
| `streak_7` | Week of shows | Streak of 7 |
| `events_10` | Regular | 10 different events |
| `first_feedback` | Heard | First rating |

Each badge is given once. The list is in `internal/domain/engagement.go`. The share endpoint returns text such as `I earned First night out on StreakIt: Checked in to your first event.`; it does not create an image or post anywhere.

---

## 10. Feedback and stats

```mermaid
flowchart TD
    A[POST /attendee/events/:id/feedback] --> B{Rating 1 to 5,<br/>comment up to 1000 characters?}
    B -->|no| E1[422]
    B -->|yes| P{Event published?}
    P -->|no| E0[404]
    P -->|yes| C{Checked in?}
    C -->|no| E2[409 Check in before leaving feedback]
    C -->|yes| D{Already rated?}
    D -->|yes| E3[409]
    D -->|no| S[Save, audit, first_feedback badge if new]
    S --> R1[GET /events/:id/feedback and /stats<br/>staff]
    S --> R2[GET /partner/events/:id/feedback and /stats<br/>partner]
```

Stats look like this. `average_rating` is `null` until someone rates the event.

```json
{ "attendance_count": 120, "feedback_count": 45, "average_rating": 4.35 }
```

Privacy: a feedback row shows the attendee's name, rating, comment and date, never the email or user ID. Comments are also left out of the audit log, because every admin can read that log.

---

## 11. Blocking an account

There is no hard delete. "Delete" in `idea.md` means **block**, and it can be undone.

```mermaid
sequenceDiagram
    actor S as Staff
    participant API
    participant DB as PostgreSQL
    actor U as Blocked user

    S->>API: POST /partners/:id/block
    API->>DB: Status = blocked, cancel all refresh tokens, audit
    API-->>S: 200
    U->>API: Any request with the old cookie
    API->>DB: Load user
    API-->>U: 401, takes effect immediately
    U->>API: POST /auth/login
    API-->>U: 401 Invalid email or password
```

| Account | Endpoint | Who can block |
| --- | --- | --- |
| Admin or super admin | `/team/users/:id/block` | Super admin (never themselves or the last super admin) |
| Partner | `/partners/:id/block` | Super admin, or the admin who created them |
| Attendee | `/attendees/:id/block` | Super admin |

---

## 12. Database

All four roles share the `users` table. The new tables are `check_ins`, `feedback` and `user_badges`.

```mermaid
erDiagram
    users ||--o{ refresh_tokens : "has sessions"
    users |o--o{ events : "is partner of"
    users ||--o{ check_ins : makes
    users ||--o{ feedback : writes
    users ||--o{ user_badges : earns
    venues ||--o{ events : hosts
    events ||--o{ lineup_entries : has
    artists ||--o{ lineup_entries : "plays in"
    events ||--o{ check_ins : receives
    events ||--o{ feedback : receives

    users {
        uuid id PK
        string name
        string email UK
        string password_hash
        enum role "super_admin, admin, partner, attendee"
        enum status "active, blocked"
        uuid created_by "new: staff who made this partner"
        int points "new"
        int current_streak "new"
        int longest_streak "new"
        timestamp last_check_in_at "new"
        timestamp last_login_at
    }
    refresh_tokens {
        uuid id PK
        uuid user_id FK
        string token_hash UK
        timestamp expires_at
        timestamp revoked_at
    }
    venues {
        uuid id PK
        string name
        string city
        string timezone
        enum status "active, retired"
        int version
    }
    artists {
        uuid id PK
        string name
        string slug UK
        enum status "active, hidden"
    }
    events {
        uuid id PK
        uuid venue_id FK
        uuid partner_id FK "new, can be empty"
        string title
        timestamp doors_open_at
        timestamp scheduled_start_at
        timestamp expected_end_at
        enum publish_state "draft, published"
        enum status "scheduled, cancelled, postponed"
        int version
        uuid created_by "decides admin scope"
        uuid updated_by
    }
    lineup_entries {
        uuid id PK
        uuid event_id FK
        uuid artist_id FK
        enum billing "headliner, support"
        int sort_order
    }
    check_ins {
        uuid id PK
        uuid user_id FK
        uuid event_id FK
        timestamp checked_in_at
    }
    feedback {
        uuid id PK
        uuid user_id FK
        uuid event_id FK
        int rating "1 to 5"
        string comment
    }
    user_badges {
        uuid id PK
        uuid user_id FK
        enum badge_code
        timestamp awarded_at
    }
    audit_logs {
        uuid id PK
        uuid actor_id "empty for system actions"
        string action
        string entity_type
        uuid entity_id
        json before
        json after
        string request_id
    }
```

The database itself also refuses duplicates: one check-in per user and event, one feedback per user and event, one badge of each kind per user.

`audit_logs` has no foreign keys. It is a plain history of who changed what.

---

## 13. All endpoints

62 in total, 25 of them new (marked **new**). Paths start with `/api/v1`. `POST`, `PUT` and `PATCH` need `Content-Type: application/json`, even with an empty body.

```mermaid
flowchart LR
    V["/api/v1"] --> PUB[Public]
    V --> ANY[Any logged-in user]
    V --> STF[Staff]
    V --> PRT[Partner]
    V --> ATT[Attendee]
    PUB --> p1["/auth/register, login, refresh, logout"]
    ANY --> a1["/auth/me, /auth/password"]
    STF --> s1["/team/users"]
    STF --> s2["/partners"]
    STF --> s3["/attendees"]
    STF --> s4["/venues, /artists"]
    STF --> s5["/events"]
    STF --> s6["/audit"]
    PRT --> r1["/partner/events"]
    ATT --> t1["/attendee/events, history,<br/>me/progress, badges"]
```

Mind the plurals: `/partners` and `/attendees` are for **staff** managing accounts. `/partner` and `/attendee` are for that person's **own** use.

### Auth

| Method | Path | Access | |
| --- | --- | --- | --- |
| POST | `/auth/register` | public | **new** |
| POST | `/auth/login` | public | |
| POST | `/auth/refresh` | public | |
| POST | `/auth/logout` | public | |
| GET | `/auth/me` | any role | |
| POST | `/auth/password` | any role | |

### Attendee

| Method | Path | Purpose | |
| --- | --- | --- | --- |
| GET | `/attendee/events` | Published events, with venue name and city | **new** |
| GET | `/attendee/events/:id` | One event with venue and lineup | **new** |
| POST | `/attendee/events/:id/check-in` | Check in | **new** |
| POST | `/attendee/events/:id/feedback` | Rate | **new** |
| GET | `/attendee/history` | Events attended with venue, newest first | **new** |
| GET | `/attendee/me/progress` | Points, streaks, badges | **new** |
| GET | `/attendee/badges/:code/share` | Share text | **new** |

### Partner

| Method | Path | Purpose | |
| --- | --- | --- | --- |
| GET | `/partner/events` | My assigned events, with venue name and city | **new** |
| GET | `/partner/events/:id` | One of them, with venue and lineup | **new** |
| GET | `/partner/events/:id/stats` | Attendance and rating | **new** |
| GET | `/partner/events/:id/feedback` | Ratings and comments | **new** |

### Staff: accounts

| Method | Path | Access | |
| --- | --- | --- | --- |
| GET | `/team/users`, `/team/users/:id` | staff | |
| POST | `/team/users` | super admin | |
| PATCH | `/team/users/:id` | super admin | |
| POST | `/team/users/:id/block`, `/unblock`, `/role` | super admin | |
| GET | `/partners`, `/partners/:id` | staff, scoped | **new** |
| POST | `/partners` | staff | **new** |
| PATCH | `/partners/:id` | staff, scoped | **new** |
| POST | `/partners/:id/block`, `/unblock` | staff, scoped | **new** |
| GET | `/attendees`, `/attendees/:id` | staff, scoped | **new** |
| POST | `/attendees/:id/block`, `/unblock` | super admin | **new** |

### Staff: catalog, events, audit

| Method | Path | Access | |
| --- | --- | --- | --- |
| GET, POST | `/venues` | staff | partners and attendees get `403` |
| GET, PATCH | `/venues/:id` | staff | partners and attendees get `403` |
| POST | `/venues/:id/retire`, `/restore` | staff | |
| GET, POST | `/artists` | staff | |
| GET, PATCH | `/artists/:id` | staff | |
| POST | `/artists/:id/hide`, `/unhide` | staff | |
| GET, POST | `/events` | staff, list is now scoped | |
| GET, PATCH | `/events/:id` | staff, now scoped | |
| PUT | `/events/:id/lineup` | staff, now scoped | |
| POST | `/events/:id/publish`, `/unpublish`, `/cancel`, `/postpone`, `/restore` | staff, now scoped | |
| PUT | `/events/:id/partner` | staff, scoped | **new** |
| GET | `/events/:id/stats` | staff, scoped | **new** |
| GET | `/events/:id/feedback` | staff, scoped | **new** |
| GET | `/audit` | staff | |

Health checks `GET /health` and `GET /ready` are public, and also available without the `/api/v1` prefix.

Lists accept `page`, `page_size` (up to 100) and `sort` (add `-` for descending).

---

## 14. Error codes

```json
{ "success": false, "message": "...", "error": { "code": "conflict" } }
```

| HTTP | Code | Typical cause |
| --- | --- | --- |
| 401 | `unauthorized` | Not logged in, or blocked |
| 401 | `token_expired` | Call `/auth/refresh`, then retry |
| 401 | `invalid_credentials` | Wrong email or password, or blocked |
| 403 | `forbidden` | Wrong role for this route |
| 404 | `not_found` | Missing, or not yours to see |
| 409 | `conflict` | Duplicate, wrong state, old `version`, or check-in closed |
| 415 | `unsupported_media_type` | Missing JSON content type |
| 422 | `validation_error` | Bad input; `error.fields` says which |
| 429 | `rate_limited` | Too many login or register attempts |

---

## 15. Where to find things in the code

| I want to change... | Look in |
| --- | --- |
| A URL or who may call it | `internal/routes/routes.go` |
| Who can see which event or partner | `internal/service/common.go` |
| Points, check-in window, streak rule | `internal/service/engagement.go` |
| Badge titles and text | `internal/domain/engagement.go` |
| Partner accounts | `internal/service/partner.go` |
| Attendee accounts for staff | `internal/service/attendee.go` |
| Block, and rules shared by all accounts | `internal/service/account.go` |
| Register and login | `internal/service/auth.go` |
| JSON fields in and out | `internal/dto/` |
| Database queries | `internal/repository/entrepo/` |
| Tables | `ent/schema/`, then `make generate` and `make migrate-diff name=...` |

---

## 16. Run it and try it

**Local**

```sh
make db-up     # Postgres in Docker
make run       # creates tables and the super admin, serves on :8080
```

Open <http://localhost:8080/swagger/index.html>, call `POST /auth/login`, and the other calls are logged in automatically. Step-by-step requests for every role are in [postman-api-test.md](postman-api-test.md).

**An existing staging or production database** needs the new migration, `migrations/20261226130526_admin_partner_attendee.sql`, before the new code is deployed:

```sh
make migrate-apply DATABASE_URL='postgres://...'
```

It only adds columns, tables and indexes. Existing users and events are kept.

**Tests**

```sh
make test               # unit and HTTP tests
make test-integration   # against real Postgres
```

---

## 17. Differences from the plan, and known gaps

**Changed on purpose**

| Plan | What was built | Why |
| --- | --- | --- |
| Save the check-in, then lock the attendee | Lock first | Two check-ins at once by the same person caused a real Postgres deadlock in testing |
| Try to award a badge, ignore a duplicate error | Look up held badges first | In Postgres a duplicate error cancels the whole transaction, including the check-in |
| Collect attendee IDs, then filter users by them | One SQL filter | Keeps paging correct and works with large events |
| (not specified) | Feedback comments are not in the audit log | Every admin can read the audit log |

**Effects to know about**

- Admins who could see every event before now see only the ones they created. Super admins still see everything.
- Partner event responses do not include `created_by`, `updated_by`, `version` or `partner_id`, and their lineup has no `artist_status`. Staff responses still have them.
- Changing `role` on `/team/users` works only between admin and super admin.

**Gaps in the current plan**

- Check-in is on trust. Anyone registered can check in to an open event from anywhere.
- An admin's audit log still shows actions by all staff.
- Rate limits are kept in memory per server process, so several instances each count separately.
