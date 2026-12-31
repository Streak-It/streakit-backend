# Remaining Admin, Partner, and Attendee Implementation Plan

> **For agentic workers:** Implement this plan task-by-task. Do not expand into Green Room orgs, approval queues, maps, or the PDF product. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Extend the existing StreakIt staff API so admin, partner, and attendee roles work as specified in `idea.md`, on top of the super admin / admin foundation that is already in the repo.

**Architecture:** Keep the current request path: Router → Middleware → Handler → Service → Repository → Ent → Postgres. Add partner and attendee as user roles. Scope admin event/partner access by `created_by`. Add check-in, feedback, points, streaks, and badges. Services still never import Ent.

**Tech stack:** Go, Gin, Ent, Postgres, cookie JWT, existing `{success, message, data}` envelope.

## Global constraints

- Base path `/api/v1`. Every response is `{success, message, data}` or `{success:false, message, error:{code, fields?}}`.
- Mutating requests must send `Content-Type: application/json`, including empty-body actions.
- Auth is HttpOnly cookies (`access_token`, `refresh_token`). Never return tokens in JSON. Never read `Authorization`.
- Access JWT TTL default `15m`. Refresh TTL default `168h`.
- Password policy: minimum 12 characters; reject inputs longer than 72 bytes.
- Status changes use `POST /:id/<action>`. Field edits use `PATCH`.
- Soft status only: block / retire / hide / cancel. No hard deletes.
- `idea.md` "delete" means **block**.
- Ignore Supabase, maps, MFA, SMTP, and approval queues from `docs/StreakIt-Admin-Panels.pdf`.
- Follow existing layering in `docs/staff-foundation-api.md`.
- Services and handlers never import `ent`. Only `internal/database` and `internal/repository/entrepo` may.
- After schema changes: `make generate`, then `make migrate-diff name=<name>`. Local empty DBs may use `DATABASE_AUTO_MIGRATE=true`. Staging/prod apply Atlas migrations.
- Tests: `make test` for unit/handler; `make test-integration` for Postgres.
- Do not commit unless the user asks.

---

## 1. What is already built

The staff foundation is live. Do not rewrite it.

| Area | Status | Where |
| --- | --- | --- |
| Roles `super_admin`, `admin` | Done | `internal/domain/user.go`, `ent/schema/user.go` |
| Cookie JWT login / refresh / logout / me / password | Done | `internal/service/auth.go`, `internal/handler/auth.go` |
| Super admin bootstrap | Done | `AuthService.Bootstrap` |
| Team CRUD, block, role change | Done, super admin writes | `internal/service/team.go`, `internal/routes/routes.go` |
| Venues, artists, events, lineup, publish state machine | Done, any staff | `internal/service/venue.go`, `artist.go`, `event.go` |
| Audit list | Done, any staff | `internal/handler/audit.go` |
| Event `created_by` / `updated_by` stored | Done, **not used for authz** | `ent/schema/event.go` |
| Partner / attendee / check-in / feedback / streaks | Missing | not in repo |

Current staff gate:

```55:56:internal/routes/routes.go
	// Everything below requires an authenticated staff member.
	s := api.Group("", authed, staff)
```

Current roles:

```13:18:internal/domain/user.go
const (
	RoleSuperAdmin Role = "super_admin"
	RoleAdmin      Role = "admin"
)

func (r Role) Valid() bool { return r == RoleSuperAdmin || r == RoleAdmin }
```

Event list/get currently take no actor, so every admin sees every event:

```46:49:internal/service/event.go
type EventService interface {
	Create(ctx context.Context, actor domain.Actor, in CreateEventInput) (*domain.Event, error)
	List(ctx context.Context, f repository.EventFilter) (domain.PageResult[domain.Event], error)
	Get(ctx context.Context, id uuid.UUID) (*domain.Event, error)
```

---

## 2. Locked product rules

These decisions are final for this slice.

1. Four roles: `super_admin`, `admin`, `partner`, `attendee`.
2. Partner is a **user role**, not an organization.
3. Super admin sees and manages everything.
4. Admin sees and manages only **partners they created** and **events they created**. Other partners/events return `404`, not `403`, so IDs do not leak.
5. Venues and artists stay a **shared staff catalog**. Any admin may create/list/edit them so they can build events. Partners and attendees never call `/venues` or `/artists`.
6. Staff create partner accounts (email, name, password). No partner self-signup.
7. Attendees self-register with email/password. Same cookies as staff.
8. Check-in is honor-system: logged-in attendee checks in on a published event. No ticket vendor check, no geofence.
9. Partner sees only events assigned to them (`events.partner_id`), plus attendance count, ratings, and feedback. Partners never see attendee email.
10. Admin and super admin can read feedback/stats for events they are allowed to see.
11. Block remains the delete substitute. Blocking a user revokes all of that user's refresh tokens.
12. `/team/users` stays staff-only and must never list partners or attendees.

### Permission matrix

| Action | super_admin | admin | partner | attendee |
| --- | --- | --- | --- | --- |
| Login / refresh / logout / me / change own password | yes | yes | yes | yes |
| Register as attendee | public | public | public | public |
| Team users read | yes | yes | no | no |
| Team users write | yes | no | no | no |
| Venues / artists CRUD and status | yes | yes | no | no |
| See venue name/city on an event they can already read | yes | own events | assigned events | published events |
| Create event | yes | yes | no | no |
| List/get/mutate events | all | own `created_by` only | assigned only, read | published only, read |
| Assign partner to event | any event, any partner | own event, own partner | no | no |
| Create/list/update/block partners | all | own `created_by` only | no | no |
| List attendees | all | attendees of own events | no | no |
| Block/unblock attendees | yes | no | no | no |
| Read event feedback/stats | all events | own events | assigned events | no |
| Check in, history, progress, badges, share | no | no | no | yes |
| Submit rating/feedback | no | no | no | yes, after check-in |
| Audit log | yes | yes | no | no |

Staff hitting partner/attendee routes → `403`. Partner hitting staff routes → `403`. Out-of-scope IDs → `404`.

---

## 3. Assumptions (do not reopen)

- Register creates `role=attendee` only and sets session cookies, same as login.
- Register uses the same IP + email rate-limit buckets as login.
- Check-in allowed only when `publish_state=published` and `status=scheduled`.
- Check-in window: start = `doors_open_at` if set, else `scheduled_start_at - 2h`. End = `expected_end_at` if set, else `scheduled_start_at + 8h`. Outside the window → `409 conflict`.
- Duplicate check-in → `409 conflict`.
- Feedback requires a prior check-in for that event. One feedback row per attendee per event. Second submit → `409`.
- Rating is integer 1–5. Comment optional, max 1000 chars.
- Points: `+10` on the first successful check-in of an event. No points for feedback.
- Streak uses UTC calendar dates of `checked_in_at`. First check-in ever: `current_streak=1`. Next check-in on the same UTC date: streak unchanged. Next check-in on a later UTC date within 30 days of the previous check-in date: `current_streak += 1`. Gap of 31+ days: `current_streak = 1`. Always set `longest_streak = max(longest_streak, current_streak)`.
- Badges awarded in the same transaction as the triggering action, never duplicated:
  - `first_checkin`: first successful check-in
  - `streak_3`: `current_streak >= 3`
  - `streak_7`: `current_streak >= 7`
  - `events_10`: 10 distinct event check-ins
  - `first_feedback`: first feedback submit
- Share endpoint returns title, description, and share text only. No image generation, no Instagram API.
- Feedback lists for staff/partner include `attendee_name`, `rating`, `comment`, `created_at`. Never email, never attendee id.
- Average rating is `null` when feedback count is 0. Otherwise round to 2 decimal places.
- Existing published events keep `partner_id` null until assigned. Unassigned events are invisible to partners.
- Admin audit list stays global (current behavior). Do not scope audit in this slice.
- `GET /auth/me` works for all four roles and returns `id, name, email, role`.

---

## 4. Data model

Every new table uses `BaseMixin`: UUID `id`, `created_at`, `updated_at` (`timestamptz` UTC). See `ent/schema/mixin.go`.

### 4.1 `users` (modify `ent/schema/user.go`)

| Field | Change |
| --- | --- |
| `role` | enum add `partner`, `attendee`. Default stays `admin` for staff creates. |
| `created_by` | optional nullable UUID. Set to actor id when staff creates a partner. Null for bootstrap super admin, staff created by super admin, and self-registered attendees. |
| `points` | int, default 0, min 0 |
| `current_streak` | int, default 0, min 0 |
| `longest_streak` | int, default 0, min 0 |
| `last_check_in_at` | optional nullable timestamptz. Used for streak math. |

Indexes: keep `(role, status)`. Add `(created_by)` and `(role, created_by)`.

`UserRepository.List` must support filtering by role set and `created_by`. Team list must pass roles `{super_admin, admin}` so partners/attendees never appear.

### 4.2 `events` (modify `ent/schema/event.go`)

| Field | Change |
| --- | --- |
| `partner_id` | optional nullable UUID, FK to `users.id`. Must be a user with `role=partner`. |

Indexes: add `partner_id`, add `created_by`.

Add Ent edges: `event.partner` → user, `user.partner_events`.

`EventFilter` gains `CreatedBy *uuid.UUID` and `PartnerID *uuid.UUID`.

`EventUpdate` gains `PartnerID **uuid.UUID` (`nil` unchanged, `&nil` clear, `&&id` set) **or** a dedicated repository method `SetPartner`. Prefer a dedicated `SetPartner(ctx, eventID, expectedVersion, partnerID *uuid.UUID, updatedBy)` so PATCH event fields cannot silently change partner.

Event responses add `partner_id` (`null` when unset).

### 4.3 `check_ins` (new `ent/schema/check_in.go`)

| Field | Notes |
| --- | --- |
| `user_id` | required UUID FK → users |
| `event_id` | required UUID FK → events |
| `checked_in_at` | timestamptz, default now UTC |

Unique `(user_id, event_id)`. Indexes: `user_id`, `event_id`.

### 4.4 `feedback` (new `ent/schema/feedback.go`)

| Field | Notes |
| --- | --- |
| `user_id` | required UUID FK → users |
| `event_id` | required UUID FK → events |
| `rating` | int, 1–5 |
| `comment` | optional string, max 1000 |

Unique `(user_id, event_id)`. Indexes: `event_id`.

### 4.5 `user_badges` (new `ent/schema/user_badge.go`)

| Field | Notes |
| --- | --- |
| `user_id` | required UUID FK → users |
| `badge_code` | enum: `first_checkin`, `streak_3`, `streak_7`, `events_10`, `first_feedback` |
| `awarded_at` | timestamptz |

Unique `(user_id, badge_code)`.

Badge catalog is code, not a table:

```go
var BadgeCatalog = map[domain.BadgeCode]domain.Badge{
    domain.BadgeFirstCheckin: {Code: domain.BadgeFirstCheckin, Title: "First night out", Description: "Checked in to your first event."},
    domain.BadgeStreak3:      {Code: domain.BadgeStreak3, Title: "On a streak", Description: "Checked in on 3 streak days."},
    domain.BadgeStreak7:      {Code: domain.BadgeStreak7, Title: "Week of shows", Description: "Checked in on 7 streak days."},
    domain.BadgeEvents10:     {Code: domain.BadgeEvents10, Title: "Regular", Description: "Checked in to 10 events."},
    domain.BadgeFirstFeedback:{Code: domain.BadgeFirstFeedback, Title: "Heard", Description: "Left your first event rating."},
}
```

Share text format: `"I earned {title} on StreakIt: {description}"`.

### 4.6 Domain types to add

Create `internal/domain/engagement.go` and extend `internal/domain/user.go` / `catalog.go` / `audit.go`.

```go
const (
    RolePartner  Role = "partner"
    RoleAttendee Role = "attendee"
)

func (r Role) Valid() bool {
    switch r {
    case RoleSuperAdmin, RoleAdmin, RolePartner, RoleAttendee:
        return true
    }
    return false
}

func (r Role) IsStaff() bool { return r == RoleSuperAdmin || r == RoleAdmin }

func (a Actor) IsAdmin() bool { return a.Role == RoleAdmin }
func (a Actor) IsStaff() bool { return a.Role.IsStaff() }
```

Add to `User`: `CreatedBy *uuid.UUID`, `Points int`, `CurrentStreak int`, `LongestStreak int`, `LastCheckInAt *time.Time`.

Add to `Event`: `PartnerID *uuid.UUID`.

Audit entity types: add `check_in`, `feedback`, `badge`. Keep `user` for partner/attendee account mutations.

---

## 5. HTTP API

All new routes live under `/api/v1`. Cookie auth unless marked public.

### 5.1 Auth

| Method | Path | Access | Notes |
| --- | --- | --- | --- |
| POST | `/auth/register` | public | body `{name, email, password}`. Creates attendee, sets cookies, returns profile. Duplicate email → `409`. |
| POST | `/auth/login` | public | works for all four roles |
| POST | `/auth/refresh` | public | unchanged |
| POST | `/auth/logout` | public | unchanged |
| GET | `/auth/me` | any authenticated role | currently behind `authed` only; keep that |
| POST | `/auth/password` | any authenticated role | unchanged |

`ProfileResponse.Role` enums become `super_admin, admin, partner, attendee`.

Register request:

```json
{ "name": "Asha Rao", "email": "asha@example.com", "password": "a-long-attendee-password" }
```

### 5.2 Partners (staff)

Prefix `/partners`. Super admin: all partners. Admin: `created_by = actor.id` only.

| Method | Path | Body | Success |
| --- | --- | --- | --- |
| POST | `/partners` | `{name, email, password}` | 201 partner user |
| GET | `/partners` | query `page, page_size, sort, status, q` | page of partners |
| GET | `/partners/:id` | | partner user |
| PATCH | `/partners/:id` | `{name?, email?}` | partner user |
| POST | `/partners/:id/block` | empty JSON | partner user; revoke refresh tokens |
| POST | `/partners/:id/unblock` | empty JSON | partner user |

Partner response (never `password_hash`):

```json
{
  "id": "...",
  "name": "Club Owner",
  "email": "partner@example.com",
  "role": "partner",
  "status": "active",
  "created_by": "...",
  "last_login_at": null,
  "created_at": "...",
  "updated_at": "..."
}
```

Rules:

- Create always sets `role=partner` and `created_by=actor.id`.
- Admin get/update/block of another admin's partner → `404`.
- Super admin may act on any partner.
- Cannot change a partner into staff via this API.
- Blocking an already blocked partner → `409`. Unblocking an active partner → `409`.

### 5.3 Events (staff): behavior change

Keep existing paths in `internal/routes/routes.go`. Change service signatures so every method receives `domain.Actor`.

Admin rules, applied in the service after load:

- List: force `CreatedBy = actor.ID`.
- Get / PATCH / lineup / publish / unpublish / cancel / postpone / restore: if `event.created_by != actor.ID` → `404`.
- Create: unchanged; `created_by` already set from actor.

New route:

| Method | Path | Body | Notes |
| --- | --- | --- | --- |
| PUT | `/events/:id/partner` | `{ "partner_id": "<uuid>" }` or `{ "partner_id": null }` | assign or clear |

Assign rules:

- Event must be in actor scope.
- Non-null `partner_id` must be an **active** user with `role=partner`.
- Admin may assign only partners they created.
- Super admin may assign any active partner.
- Blocked partner → `422` field `partner_id`.
- Success increments event `version` and audits `event.partner_assign`.

Staff engagement reads, same event scope as get:

| Method | Path | Response `data` |
| --- | --- | --- |
| GET | `/events/:id/stats` | `{attendance_count, feedback_count, average_rating}` |
| GET | `/events/:id/feedback` | page of `{attendee_name, rating, comment, created_at}` |

### 5.4 Attendees (staff)

| Method | Path | Access |
| --- | --- | --- |
| GET | `/attendees` | super admin: all attendees. admin: attendees who checked in to at least one event the admin created |
| GET | `/attendees/:id` | same scope; otherwise `404` |
| POST | `/attendees/:id/block` | super admin only |
| POST | `/attendees/:id/unblock` | super admin only |

Attendee list item: `id, name, email, status, points, current_streak, longest_streak, last_login_at, created_at`. Staff may see attendee email. Partners may not.

Query: `page, page_size, sort, status, q`.

### 5.5 Partner self routes

Group `/partner`, `RequireRole(partner)`.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/partner/events` | events where `partner_id = actor.id`. Query: `page, page_size, sort, publish_state, status` |
| GET | `/partner/events/:id` | `404` if not assigned to this partner |
| GET | `/partner/events/:id/stats` | same stats shape as staff |
| GET | `/partner/events/:id/feedback` | no emails, no attendee ids |

Partners cannot create or edit events in this slice.

Partner event list/detail must include a venue display summary so the portal can show where the show is, without opening the staff venue catalog. See [section 13](#13-follow-up-venue-display-without-leaking-other-peoples-data).

### 5.6 Attendee self routes

Group `/attendee`, `RequireRole(attendee)`.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/attendee/events` | `publish_state=published` only. Cancelled published events may appear with `status=cancelled` so history stays consistent. Query: `page, page_size, sort, venue_id` |
| GET | `/attendee/events/:id` | `404` unless published |
| POST | `/attendee/events/:id/check-in` | empty JSON body |
| GET | `/attendee/history` | page of `{event_id, title, venue_id, scheduled_start_at, status, checked_in_at}` newest first |
| GET | `/attendee/me/progress` | `{points, current_streak, longest_streak, badges:[{code, title, description, awarded_at}]}` |
| GET | `/attendee/badges/:code/share` | `{code, title, description, share_text}`. `404` if not awarded. Invalid code → `422` |
| POST | `/attendee/events/:id/feedback` | `{rating, comment?}`. Requires check-in |

Attendee event payload is the public subset: no `created_by`, `updated_by`, `partner_id`, or draft fields. Include lineup.

Attendee event list/detail and history must also include the same venue display summary. Attendees still cannot call `/venues`. See [section 13](#13-follow-up-venue-display-without-leaking-other-peoples-data).

Check-in success `data`:

```json
{
  "event_id": "...",
  "checked_in_at": "...",
  "points": 10,
  "current_streak": 1,
  "longest_streak": 1,
  "new_badges": ["first_checkin"]
}
```

### 5.7 Unchanged staff routes

`/venues`, `/artists`, `/audit`, `/team/users` keep current paths and stay staff-only. Team list/get must ignore partner and attendee rows: get of a partner id on `/team/users/:id` → `404`. Partner or attendee cookie on `/venues` or `/venues/:id` → `403`.

### 5.8 Error codes (existing)

Use only codes in `internal/apperror/apperror.go`:

| Situation | Code | HTTP |
| --- | --- | --- |
| bad body/query | `validation_error` | 422 |
| missing/invalid cookie | `unauthorized` | 401 |
| expired access cookie | `token_expired` | 401 |
| wrong role | `forbidden` | 403 |
| missing or out-of-scope row | `not_found` | 404 |
| duplicate email, duplicate check-in, duplicate feedback, illegal state, already blocked | `conflict` | 409 |
| register/login rate limit | `rate_limited` | 429 |

---

## 6. Layering and files

### Create

- `ent/schema/check_in.go`
- `ent/schema/feedback.go`
- `ent/schema/user_badge.go`
- `internal/domain/engagement.go`
- `internal/dto/partner.go`
- `internal/dto/attendee.go`
- `internal/dto/engagement.go`
- `internal/repository/entrepo/checkins.go`
- `internal/repository/entrepo/feedback.go`
- `internal/repository/entrepo/badges.go`
- `internal/service/partner.go`
- `internal/service/attendee.go`
- `internal/service/engagement.go`
- `internal/handler/partner.go`
- `internal/handler/attendee_admin.go`
- `internal/handler/partner_portal.go`
- `internal/handler/attendee.go`
- `migrations/<timestamp>_admin_partner_attendee.sql` via `make migrate-diff name=admin_partner_attendee`

### Modify

- `ent/schema/user.go`, `ent/schema/event.go`
- `internal/domain/user.go`, `internal/domain/catalog.go`, `internal/domain/audit.go`
- `internal/dto/user.go`, `internal/dto/catalog.go`
- `internal/repository/repository.go`
- `internal/repository/entrepo/users.go`, `events.go`
- `internal/repository/memrepo/memrepo.go`
- `internal/service/auth.go`, `team.go`, `event.go`, `audit.go`, `common.go`
- `internal/handler/auth.go`, `event.go`, `team.go`
- `internal/routes/routes.go`
- `internal/server/server.go`
- `internal/service/service_test.go`, `internal/handler/handler_test.go`, `internal/integration/integration_test.go`
- `cmd/api/main.go` swagger description
- `README.md`, `docs/flow.md`, `docs/postman-api-test.md`
- regenerate `docs/swagger/*` with `make swagger`

### Service interfaces to add

```go
type PartnerService interface {
    Create(ctx context.Context, actor domain.Actor, in CreatePartnerInput) (*domain.User, error)
    List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error)
    Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
    Update(ctx context.Context, actor domain.Actor, id uuid.UUID, in UpdateUserInput) (*domain.User, error)
    Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
    Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
}

type EventService interface {
    Create(ctx context.Context, actor domain.Actor, in CreateEventInput) (*domain.Event, error)
    List(ctx context.Context, actor domain.Actor, f repository.EventFilter) (domain.PageResult[domain.Event], error)
    Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error)
    Update(ctx context.Context, actor domain.Actor, id uuid.UUID, in UpdateEventInput) (*domain.Event, error)
    ReplaceLineup(ctx context.Context, actor domain.Actor, id uuid.UUID, entries []repository.LineupInput) (*domain.Event, error)
    Publish(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error)
    Unpublish(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error)
    Cancel(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error)
    Postpone(ctx context.Context, actor domain.Actor, id uuid.UUID, in PostponeInput) (*domain.Event, error)
    Restore(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error)
    AssignPartner(ctx context.Context, actor domain.Actor, id uuid.UUID, partnerID *uuid.UUID) (*domain.Event, error)
}

type EngagementService interface {
    CheckIn(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.CheckInResult, error)
    SubmitFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, in FeedbackInput) (*domain.Feedback, error)
    EventStats(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.EventStats, error)
    ListEventFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, page domain.PageRequest) (domain.PageResult[domain.FeedbackView], error)
    History(ctx context.Context, actor domain.Actor, page domain.PageRequest) (domain.PageResult[domain.AttendanceHistoryItem], error)
    Progress(ctx context.Context, actor domain.Actor) (*domain.Progress, error)
    ShareBadge(ctx context.Context, actor domain.Actor, code domain.BadgeCode) (*domain.BadgeShare, error)
}

type AttendeeAdminService interface {
    List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error)
    Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
    Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
    Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
}
```

`AuthService` gains:

```go
Register(ctx context.Context, in RegisterInput) (*domain.User, *Session, error)
```

`RegisterInput`: `Name, Email, Password, ClientIP`.

Scope helper in `internal/service/common.go`:

```go
func eventVisibleToStaff(actor domain.Actor, e *domain.Event) error {
    if actor.IsSuperAdmin() {
        return nil
    }
    if actor.IsAdmin() && e.CreatedBy == actor.ID {
        return nil
    }
    return apperror.NotFound("Event")
}
```

Partner portal uses `e.PartnerID != nil && *e.PartnerID == actor.ID`, else `404`.

### Repositories to add

```go
type CheckInRepository interface {
    Create(ctx context.Context, c *domain.CheckIn) (*domain.CheckIn, error)
    GetByUserAndEvent(ctx context.Context, userID, eventID uuid.UUID) (*domain.CheckIn, error)
    CountByEvent(ctx context.Context, eventID uuid.UUID) (int, error)
    CountByUser(ctx context.Context, userID uuid.UUID) (int, error)
    ListByUser(ctx context.Context, userID uuid.UUID, page domain.PageRequest) (domain.PageResult[domain.CheckIn], error)
    ListUserIDsByEventIDs(ctx context.Context, eventIDs []uuid.UUID) ([]uuid.UUID, error)
}

type FeedbackRepository interface {
    Create(ctx context.Context, f *domain.Feedback) (*domain.Feedback, error)
    GetByUserAndEvent(ctx context.Context, userID, eventID uuid.UUID) (*domain.Feedback, error)
    ListByEvent(ctx context.Context, eventID uuid.UUID, page domain.PageRequest) (domain.PageResult[domain.Feedback], error)
    StatsByEvent(ctx context.Context, eventID uuid.UUID) (count int, avg *float64, error)
}

type BadgeRepository interface {
    Award(ctx context.Context, userID uuid.UUID, code domain.BadgeCode, at time.Time) (*domain.UserBadge, error) // conflict if already awarded; treat as success in service
    ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.UserBadge, error)
    Get(ctx context.Context, userID uuid.UUID, code domain.BadgeCode) (*domain.UserBadge, error)
}
```

`UserRepository` additions:

```go
List(ctx context.Context, f UserFilter) // add Roles []domain.Role and CreatedBy *uuid.UUID
UpdateEngagement(ctx context.Context, id uuid.UUID, points, currentStreak, longestStreak int, lastCheckInAt time.Time) (*domain.User, error)
```

Keep `UserUpdate` for profile/status/password. Do not overload it with points unless simpler; a dedicated method is clearer.

### Audit actions to add in `internal/service/audit.go`

- `auth.register`
- `partner.create`, `partner.update`, `partner.block`, `partner.unblock`
- `event.partner_assign`
- `attendee.block`, `attendee.unblock`
- `check_in.create`
- `feedback.create`
- `badge.award`

Never audit `password_hash`. Partner/attendee snapshots may include email because audit is staff-only.

### Route split in `internal/routes/routes.go`

```go
authed := middleware.RequireAuth(opts.Authenticator)
superAdmin := middleware.RequireRole(domain.RoleSuperAdmin)
staff := middleware.RequireRole(domain.RoleSuperAdmin, domain.RoleAdmin)
partner := middleware.RequireRole(domain.RolePartner)
attendee := middleware.RequireRole(domain.RoleAttendee)

a.POST("/register", h.Auth.Register)
a.GET("/me", authed, h.Auth.Me)
a.POST("/password", authed, h.Auth.ChangePassword)

s := api.Group("", authed, staff)
// existing team, venues, artists, events, audit
// plus partners, attendees, event partner/stats/feedback

p := api.Group("/partner", authed, partner)
f := api.Group("/attendee", authed, attendee)
```

`Register` is public and must sit next to login, before auth middleware.

Wire new handlers in `routes.Handlers` and `internal/server/server.go`. Update `handler_test.go` `newApp` the same way.

---

## 7. Check-in transaction (must be atomic)

Inside one `Tx.WithinTx`:

1. Load event. Missing or not published → `404`.
2. Status not `scheduled` → `409`.
3. Now outside window → `409` `"Check-in is not open for this event"`.
4. Insert check-in. Unique violation → `409` `"Already checked in"`.
5. Lock attendee row. Compute points/streak. Update user engagement fields.
6. Award newly earned badges.
7. Audit `check_in.create` and each `badge.award`.
8. Commit. Any error rolls back check-in, points, streak, and badges together.

Inject `Clock` into engagement service so tests can freeze time.

Streak helper (pure, unit-test this):

```go
func nextStreak(current int, last *time.Time, now time.Time) int {
    if last == nil {
        return 1
    }
    lastDay := last.UTC().Truncate(24 * time.Hour)
    nowDay := now.UTC().Truncate(24 * time.Hour)
    days := int(nowDay.Sub(lastDay).Hours() / 24)
    switch {
    case days <= 0:
        if current < 1 {
            return 1
        }
        return current
    case days <= 30:
        return current + 1
    default:
        return 1
    }
}
```

---

## 8. Implementation tasks

Do these in order. After each task, run the listed command. Do not start the next task on a red test.

### Task 1: Schema and migration

**Files:** `ent/schema/user.go`, `ent/schema/event.go`, new check-in/feedback/badge schemas.

- [x] Add user role values, `created_by`, points, streaks, `last_check_in_at`.
- [x] Add `events.partner_id` optional FK.
- [x] Add `check_ins`, `feedback`, `user_badges` with unique indexes above.
- [x] Run `make generate`.
- [x] Run `make migrate-diff name=admin_partner_attendee`.
- [x] Confirm generated SQL adds columns/tables and does not drop existing staff tables.

Expected: `ent/` regenerates; new file appears under `migrations/`.

### Task 2: Domain, DTOs, repositories

**Files:** domain, dto, `repository.go`, entrepo, memrepo.

- [x] Extend domain roles and user/event structs.
- [x] Add engagement domain types.
- [x] Extend `UserFilter` with `Roles` and `CreatedBy`.
- [x] Extend `EventFilter` with `CreatedBy` and `PartnerID`.
- [x] Implement Ent + memrepo for users/events changes and new tables.
- [x] Map unique violations to `conflict`.
- [x] Run `go test ./internal/repository/... ./internal/domain/...` if tests exist; otherwise `make test` after compile.

Memrepo must enforce unique email, unique check-in, unique feedback, unique badge, and event version conflicts, matching entrepo.

### Task 3: Auth register and role helpers

**Files:** `internal/service/auth.go`, `internal/handler/auth.go`, `internal/dto/user.go`, `internal/domain/user.go`, tests.

- [x] Write failing tests: register creates attendee and sets cookies; duplicate email `409`; short password `422`; partner cannot be created via register.
- [x] Implement `Register`. Reuse login rate limit, bcrypt, session issue, audit `auth.register`.
- [x] Update `Role.Valid()` and swagger enums.
- [x] `make test`

Register must **not** allow choosing a role in the body.

### Task 4: Team list isolation

**Files:** `internal/service/team.go`, `internal/repository/entrepo/users.go`, memrepo, tests.

- [x] Team list always filters roles to `super_admin` and `admin`.
- [x] Team get of partner/attendee id returns `404`.
- [x] Existing last-super-admin tests still pass.
- [x] `make test`

### Task 5: Partner staff API

**Files:** `internal/service/partner.go`, `internal/handler/partner.go`, routes, server wiring, tests.

- [x] Tests: admin lists only own partners; admin get of other admin's partner `404`; super admin sees all; block revokes refresh tokens; admin can create partner.
- [x] Implement service + handler + routes under staff group.
- [x] `make test`

### Task 6: Admin event scoping and partner assignment

**Files:** `internal/service/event.go`, `internal/handler/event.go`, dto, tests.

- [x] Change `List`/`Get` to accept actor.
- [x] Tests: admin A cannot get/patch/publish admin B's event (`404`); super admin can; admin list excludes others' events.
- [x] Existing event tests must pass actor. Use the event creator as actor.
- [x] Implement `PUT /events/:id/partner`.
- [x] Tests: admin cannot assign another admin's partner; cannot assign a staff user; can clear with `null`.
- [x] `make test`

This task **will** break current `EventService.List/Get` call sites. Update handlers and tests in the same task.

### Task 7: Check-in, streaks, points, badges

**Files:** `internal/service/engagement.go`, repositories, tests.

- [x] Unit-test `nextStreak` for first day, same day, +1 day, +30 days, +31 days.
- [x] Tests: check-in on draft event `404`; cancelled `409`; outside window `409`; duplicate `409`; success awards 10 points and `first_checkin`.
- [x] Tests: 10th distinct check-in awards `events_10`; streak 3 awards `streak_3`.
- [x] Implement atomic check-in.
- [x] `make test`

### Task 8: Feedback and stats

**Files:** engagement service, tests.

- [x] Tests: feedback without check-in `409` or `403` (use `409` `"Check in before leaving feedback"`); rating 0 or 6 → `422`; duplicate `409`; success awards `first_feedback` once.
- [x] Stats: attendance count, feedback count, average; empty average is null.
- [x] Admin cannot read stats for another admin's event (`404`).
- [x] Partner cannot read stats for unassigned event (`404`).
- [x] Feedback list never includes email.
- [x] `make test`

### Task 9: Partner portal and attendee portal handlers

**Files:** partner/attendee handlers, routes, handler tests.

- [x] Handler tests: partner cookie on `/events` → `403`; attendee cookie on `/venues` → `403`; staff cookie on `/partner/events` → `403`.
- [x] Attendee can list published events and cannot see drafts (`404` on get).
- [x] Register + check-in + progress + share happy path via httptest cookies.
- [x] `make test`

### Task 10: Staff attendee admin

**Files:** `internal/service/attendee.go`, `internal/handler/attendee_admin.go`.

- [x] Super admin lists all attendees and can block/unblock.
- [x] Admin lists only attendees who checked in to own events.
- [x] Admin block → `403`.
- [x] Blocked attendee login → `invalid_credentials`.
- [x] `make test`

### Task 11: Integration tests

**Files:** `internal/integration/integration_test.go`.

- [x] Unique `(user_id, event_id)` on check-in and feedback.
- [x] Check-in + points + badge commit together; forced audit failure rolls back check-in (reuse `FailAudit` pattern if integration uses real audit; otherwise keep this in service tests with memrepo).
- [x] Admin scoping against real SQL filters.
- [x] `make test-integration`

### Task 12: Docs and OpenAPI

- [x] Update swagger comments on every new handler.
- [x] Update `cmd/api/main.go` title/description to the four-role API.
- [x] `make swagger`
- [x] Update `README.md` roles and route summary.
- [x] Update `docs/flow.md` route map and ER diagram.
- [x] Extend `docs/postman-api-test.md` with partner, attendee, admin-scope cases.
- [x] `make test` and `make vet`

---

## 9. Test cases that must exist

Service (`internal/service/service_test.go` or new `engagement_test.go`):

- `TestRegister_CreatesAttendee`
- `TestTeamList_ExcludesPartnersAndAttendees`
- `TestPartner_AdminSeesOnlyOwn`
- `TestEvent_AdminCannotAccessOthersEvent`
- `TestAssignPartner_AdminCannotUseOthersPartner`
- `TestCheckIn_AwardsPointsAndFirstBadge`
- `TestCheckIn_DuplicateConflict`
- `TestCheckIn_OutsideWindow`
- `TestStreak_ResetsAfter31Days`
- `TestFeedback_RequiresCheckIn`
- `TestFeedback_HidesEmailInView`
- `TestPartnerPortal_SeesOnlyAssignedEvents`

Handler (`internal/handler/handler_test.go`):

- Register sets HttpOnly cookies
- Partner cannot call staff event create
- Attendee cannot call `/partners`
- Admin get of another admin's event returns 404
- Missing JSON content type still 415 on new POST routes

Integration:

- Unique check-in constraint
- Unique feedback constraint
- Event list filter by `created_by`

---

## 10. Manual verification

```sh
make db-up
make run
```

Then:

1. Login as bootstrap super admin.
2. Create admin A and admin B.
3. As A, create partner P and an event; assign P.
4. As B, `GET /events/{A's event}` → 404; `GET /partners` does not include P.
5. Register attendee, list published events, check in, submit rating.
6. As P, `GET /partner/events/{id}` includes `venue.name` and `venue.city` for that assigned event; stats show attendance 1 and the rating; feedback has name, no email. `GET /venues` as P → `403`.
7. As attendee, `GET /attendee/me/progress` shows points 10 and `first_checkin`.
8. Super admin can still see A and B events.

Use cookie auth and `Content-Type: application/json`. Swagger: `http://localhost:8080/swagger/index.html`.

---

## 11. Out of scope

- Partner organizations / Green Room members
- Approval / change-request engine
- Venue polygons / geofence / QR tickets
- Ticket-domain allow-list
- Hard deletes
- MFA, email invites, SMTP
- Instagram or other social posting APIs
- Frontend panels
- Vercel / production deploy
- Changing venue/artist catalog to per-admin ownership
- Scoping the staff audit log

Room for later: nullable `org_id` on events if partners become organizations; real ticket verification.

---

## 13. Follow-up: venue display without leaking other people's data

**Status:** implemented. Partner and attendee event payloads and attendee history include the nested `venue` object below. `/venues` is still staff-only.

**Goal:** let a partner or attendee see the venue name and city of an event they are already allowed to read. Do **not** give them the venue catalog, and do **not** let them look up a venue by id.

### Why `/venues` stays closed

`GET /venues` and `GET /venues/:id` list or return any venue in the system, including venues that host other partners' events. Opening those routes to partners or attendees would leak other people's catalog data.

Keep this gate:

- Partner cookie on `/venues` or `/venues/:id` → `403`
- Attendee cookie on `/venues` or `/venues/:id` → `403`
- Do not add `/partner/venues` or `/attendee/venues`
- Do not add a public venue lookup by `venue_id`

Venue display is allowed only as fields **embedded on an event the caller can already see**.

### Scope rule (same as event reads)

Reuse `eventVisible` / `scopeEvents` in `internal/service/common.go`. Load venue display data only after the event is in scope.

| Caller | May see venue name/city for |
| --- | --- |
| super admin | every event |
| admin | events they created |
| partner | events assigned to them (`partner_id = me`) |
| attendee | published events, and history of events they checked in to |

If the event is out of scope, return `404` as today. Do not return venue fields for that id. A partner must not learn the venue of an unassigned event, even if they guess the event id.

A partner assigned to event A at venue V may see V's display fields on event A. They still must not see:

- other venues
- other events at venue V that are not assigned to them
- venue `address`, `info`, `status`, or `version` (staff catalog fields)
- artist catalog via `/artists`

Retired venues: if a published event still points at a later-retired venue, show the stored name and city on that event. Do not hide the event. Do not let the partner list retired venues.

### Payload

Add a nested object. Keep `venue_id` for clients that already use it.

```json
{
  "venue_id": "0b9c2f3e-8a1d-4c55-9f2e-3d1b7a6c9e10",
  "venue": {
    "id": "0b9c2f3e-8a1d-4c55-9f2e-3d1b7a6c9e10",
    "name": "Blue Frog",
    "city": "Mumbai",
    "timezone": "Asia/Kolkata"
  }
}
```

Allowed venue fields for partner and attendee: `id`, `name`, `city`, `timezone`.

Do **not** put these on partner/attendee event payloads: `address`, `info`, `status`, `version`, `created_at`, `updated_at`.

Staff event payloads may keep the current shape (`venue_id` only), because staff can already call `GET /venues/:id`. Adding the same nested `venue` object on staff responses is optional and must not change staff authorization.

Apply the nested `venue` object to:

- `GET /partner/events`
- `GET /partner/events/:id`
- `GET /attendee/events`
- `GET /attendee/events/:id`
- `GET /attendee/history` (history may use `venue_name` and `venue_city` instead of the nested object, but still only for events in that attendee's history)

Stats and feedback routes do not need venue fields.

### Implementation notes for Claude

Load venues in the repository with the event, the same way lineup already loads artist name. Do not make the partner handler call `VenueService.Get` in a loop without a scope check. Prefer batch load by the venue ids of the already-scoped event page.

Suggested files:

- Modify: `internal/domain/catalog.go` (optional `Venue` on `Event` for display)
- Modify: `internal/repository/entrepo/events.go`, `internal/repository/memrepo/memrepo.go`
- Modify: `internal/dto/catalog.go` only if staff payloads change
- Modify: `internal/dto/partner.go` or add partner event DTOs so partner responses are not forced to reuse staff `EventResponse` if that would leak `created_by` / `updated_by`. Partner currently reuses staff event DTOs; if that stays, still add `venue` and do not add extra staff-only venue fields.
- Modify: `internal/dto/attendee.go`, `internal/dto/engagement.go` (history)
- Modify: `internal/handler/partner_portal.go`, `internal/handler/attendee.go`
- Tests: `internal/handler/roles_test.go`, service/handler tests, `internal/integration/integration_test.go`
- Docs after code lands: `docs/complete.md`, `docs/postman-api-test.md`, swagger

Partner event responses today reuse staff `EventResponse`, which includes `created_by` and `updated_by`. That is a separate leak. When adding venue display, switch partner list/detail to a partner-safe DTO that omits `created_by`, `updated_by`, and `version`. Keep `partner_id` only if the portal needs it; it will always be the caller.

### Security tests (must exist)

- [x] Partner `GET /partner/events/:id` for an assigned event returns `venue.name` and `venue.city`
- [x] Partner `GET /partner/events/:id` for an unassigned event returns `404` and no venue body
- [x] Partner `GET /venues` → `403`
- [x] Partner `GET /venues/:id` for the venue of their own event → `403`
- [x] Attendee `GET /attendee/events/:id` for a published event returns `venue.name` and `venue.city`
- [x] Attendee `GET /attendee/events/:id` for a draft → `404` and no venue body
- [x] Attendee `GET /venues` → `403`
- [x] Partner event JSON does not contain venue `address`, `info`, `status`, or `version`
- [x] Partner event JSON does not contain attendee emails
- [x] Admin B still cannot read admin A's event, so cannot read that event's embedded venue either (`404`)

### Done when

- Partner portal can show venue name and city from `/partner/events` without calling `/venues`
- Attendee screens can do the same from `/attendee/events` and `/attendee/history`
- `/venues` remains staff-only
- Out-of-scope event ids still return `404` with no venue details
- `make test` passes

---

## 12. Done when

- All four roles can log in with cookies.
- Admin cannot see another admin's partners or events.
- Partner sees only assigned events, counts, ratings, and feedback without emails.
- Follow-up in section 13: partner and attendee event reads include venue name and city; `/venues` stays staff-only.
- Attendee can register, browse published events, check in, keep streak/points/badges, share badge text, and leave one rating.
- `make test` passes.
- `make test-integration` passes when Postgres is available.
- Swagger documents the new routes.
- Existing staff venue/artist/event/team flows still work for super admin, and for admin within the new event scope.
