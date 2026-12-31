# StreakIt API — Flow Diagram

High-level request/response and startup flows for the StreakIt API. For a full walkthrough of roles and features, see [complete.md](complete.md).

## 1. Application startup

```mermaid
flowchart TD
    A[main.main] --> B[run]
    B --> C[config.Load env/.env]
    C --> D[Init slog JSON logger]
    D --> E[signal.NotifyContext<br/>SIGINT, SIGTERM]
    E --> F[database.NewPostgres<br/>pgx pool]
    F --> G[server.New<br/>wire repos, services, handlers]
    G --> H[net.Listen TCP]
    H --> I[http.Server.Serve goroutine]
    I --> J{Wait}
    J -- server error --> K[Return error]
    J -- signal --> L[ctx.Done]
    L --> M[Shutdown with timeout]
    M --> N[Close DB pool]
    N --> O[Exit 0]
```

## 2. Layered architecture

```mermaid
flowchart LR
    Client[HTTP Client / Swagger UI] --> Router[Gin Engine<br/>internal/routes]
    Router --> MW[Middleware<br/>RequestID · Logger · CORS · RequireJSON · RequireAuth · RequireRole]
    MW --> Handler[Handlers<br/>internal/handler]
    Handler --> Service[Services<br/>internal/service]
    Service --> Repo[Repositories<br/>internal/repository/entrepo]
    Repo --> Ent[Ent ORM<br/>ent/]
    Ent --> DB[(PostgreSQL)]
    Service --> Auth[Auth<br/>JWT + bcrypt]
    Service --> Audit[Audit log]
    Handler --> Resp[response<br/>+ apperror]
    Resp --> Client
```

## 3. Request lifecycle

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gin Router
    participant M as Middleware Chain
    participant H as Handler
    participant S as Service
    participant R as Repository (ent)
    participant D as PostgreSQL

    C->>G: HTTP Request (cookie: access_token)
    G->>M: RequestID → Logger → CORS → RequireJSON
    M->>M: RequireAuth (parse JWT from cookie)
    M->>M: RequireRole (staff / partner / attendee)
    M->>H: Validated context + reqctx
    H->>H: bind + validate DTO
    H->>S: Call service method
    S->>R: Repo op (tx if needed)
    R->>D: SQL via ent
    D-->>R: Rows
    R-->>S: Domain entity
    S->>S: Write audit entry
    S-->>H: Result / apperror
    H-->>C: JSON response (response pkg)
```

## 4. Authentication flow

```mermaid
sequenceDiagram
    participant U as User
    participant API as /api/v1/auth
    participant AS as AuthService
    participant DB as Postgres

    U->>API: POST /auth/login {email, password}
    API->>AS: Login
    AS->>DB: Find user, bcrypt compare
    AS-->>API: access + refresh JWT
    API-->>U: Set-Cookie: access_token, refresh_token (HttpOnly)

    U->>API: GET /auth/me  (cookie)
    API->>AS: RequireAuth middleware validates JWT
    AS-->>API: claims
    API-->>U: current user profile

    U->>API: POST /auth/refresh (refresh cookie)
    API-->>U: rotated access_token

    U->>API: POST /auth/logout
    API-->>U: clear cookies
```

## 5. Route map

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

Team writes and attendee block/unblock are super admin only. Full list: [complete.md](complete.md#13-all-endpoints).

## 6. Domain entities (ent)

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

## 7. Packages

| Package | Responsibility |
|---|---|
| `cmd/api` | Binary entrypoint, lifecycle, graceful shutdown |
| `internal/config` | Env-driven config loader |
| `internal/database` | pgx pool bootstrap |
| `internal/server` | DI: build repos → services → handlers → router |
| `internal/routes` | URL → handler wiring + per-route middleware |
| `internal/middleware` | RequestID, logger, CORS, JSON guard, auth, role |
| `internal/handler` | HTTP binding, validation, response shaping |
| `internal/service` | Business rules, auth, slugs, audit |
| `internal/repository/entrepo` | Ent-backed data access |
| `internal/repository/memrepo` | In-memory impls for tests |
| `internal/domain` | Core types, roles, errors |
| `internal/dto` | Request/response payloads |
| `internal/apperror` | Typed errors mapped to HTTP |
| `internal/response` | Uniform JSON envelope |
| `internal/auth` | JWT + bcrypt helpers |
| `internal/reqctx` | Request-scoped values (user, request id) |
| `internal/patch` | PATCH merge helpers |
| `internal/ratelimit` | Rate limiter |
| `internal/integration` | External integrations |
| `ent/` | Generated ent schema and client |
| `migrations/` | Atlas SQL migrations |
