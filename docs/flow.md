# StreakIt Staff API — Flow Diagram

High-level request/response and startup flows for the StreakIt Staff API.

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
    M->>M: RequireRole (SuperAdmin / Admin)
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
    API-->>U: current staff profile

    U->>API: POST /auth/refresh (refresh cookie)
    API-->>U: rotated access_token

    U->>API: POST /auth/logout
    API-->>U: clear cookies
```

## 5. Route map

```mermaid
flowchart TD
    Root["/"] --> Health["/health, /ready"]
    Root --> Swagger["/swagger/*"]
    Root --> V1["/api/v1 (RequireJSON)"]

    V1 --> AuthG["/auth<br/>login, refresh, logout, me, password"]
    V1 --> Protected[authed + staff role]

    Protected --> Team["/team/users<br/>list, get, create*, update*, block*, unblock*, role*"]
    Protected --> Venues["/venues<br/>CRUD + retire/restore"]
    Protected --> Artists["/artists<br/>CRUD + hide/unhide"]
    Protected --> Events["/events<br/>CRUD + lineup, publish, unpublish, cancel, postpone, restore"]
    Protected --> Audit["/audit list"]

    classDef sa fill:#fde,stroke:#c39;
    class Team sa;
```

`*` = SuperAdmin only.

## 6. Domain entities (ent)

```mermaid
erDiagram
    StaffUser ||--o{ AuditLog : "performs"
    StaffUser {
        uuid id
        string email
        string password_hash
        enum role
        bool blocked
    }
    Venue ||--o{ Event : "hosts"
    Artist }o--o{ Event : "lineup"
    Event {
        uuid id
        string slug
        enum status
        timestamp starts_at
    }
    Venue {
        uuid id
        string slug
        bool retired
    }
    Artist {
        uuid id
        string slug
        bool hidden
    }
    AuditLog {
        uuid id
        string action
        jsonb payload
        timestamp at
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
