# StreakIt API — Postman test guide (by role)

Base URL: `http://localhost:8080`

## Postman setup

1. Create an environment with:
   - `baseUrl` = `http://localhost:8080`
   - `venueId`, `artistId`, `artistId2`, `eventId`, `adminUserId`, `partnerId`, `liveEventId`, `attendeeId` (fill from responses)
2. Cookie jar: enable **Send cookies** / **Store cookies** (auth uses HttpOnly cookies).
3. For every **POST / PATCH / PUT / DELETE**, set header:
   - `Content-Type: application/json`
   - even if the body is empty (`{}` or no fields).
4. Do **not** put tokens in `Authorization`. Login sets `access_token` + `refresh_token` cookies.

Bootstrap super admin (from `.env`):

- email: `owner@streakit.local`
- password: `change-me-on-first-login` (or whatever you set)

Roles: `super_admin`, `admin`, `partner`, `attendee`. Use a separate cookie jar per role.

---

# Role A — Super Admin (full staff access)

Run these **in order**. Save IDs from responses into env vars.

## A0. Health (no auth)

### 1. Live

- `GET {{baseUrl}}/health`
- Body: none

### 2. Ready

- `GET {{baseUrl}}/ready`
- Body: none

---

## A1. Auth

### 3. Login (super admin)

- `POST {{baseUrl}}/api/v1/auth/login`
- Headers: `Content-Type: application/json`

```json
{
  "email": "owner@streakit.local",
  "password": "change-me-on-first-login"
}
```

Expected: `200`, user profile in `data`, cookies set.

### 4. Me

- `GET {{baseUrl}}/api/v1/auth/me`
- Cookies: automatic after login

### 5. Change password (optional — then re-login)

- `POST {{baseUrl}}/api/v1/auth/password`

```json
{
  "current_password": "change-me-on-first-login",
  "new_password": "super-admin-pass-12"
}
```

Note: revokes all refresh tokens; login again with the new password.

### 6. Refresh

- `POST {{baseUrl}}/api/v1/auth/refresh`
- Headers: `Content-Type: application/json`
- Body: `{}`
- Needs `refresh_token` cookie

### 7. Logout (run near the end of a session)

- `POST {{baseUrl}}/api/v1/auth/logout`
- Headers: `Content-Type: application/json`
- Body: `{}`

---

## A2. Team (super_admin only for writes)

### 8. Create admin user

- Login as super admin if needed, then:
- `POST {{baseUrl}}/api/v1/team/users`

```json
{
  "name": "Ravi Kumar",
  "email": "ravi@streakit.local",
  "password": "admin-password-12",
  "role": "admin"
}
```

Save `data.id` → `adminUserId`

### 9. List team users

- `GET {{baseUrl}}/api/v1/team/users?page=1&page_size=20`

### 10. Get team user

- `GET {{baseUrl}}/api/v1/team/users/{{adminUserId}}`

### 11. Update team user (name/email only)

- `PATCH {{baseUrl}}/api/v1/team/users/{{adminUserId}}`

```json
{
  "name": "Ravi K.",
  "email": "ravi.k@streakit.local"
}
```

### 12. Change role

- `POST {{baseUrl}}/api/v1/team/users/{{adminUserId}}/role`

```json
{
  "role": "admin"
}
```

### 13. Block user

- `POST {{baseUrl}}/api/v1/team/users/{{adminUserId}}/block`
- Headers: `Content-Type: application/json`
- Body: `{}`

### 14. Unblock user

- `POST {{baseUrl}}/api/v1/team/users/{{adminUserId}}/unblock`
- Headers: `Content-Type: application/json`
- Body: `{}`

---

## A3. Venues

### 15. Create venue

- `POST {{baseUrl}}/api/v1/venues`

```json
{
  "name": "Blue Frog",
  "city": "Mumbai",
  "address": "Mathuradas Mills, Lower Parel",
  "info": "Entry from Gate 2",
  "timezone": "Asia/Kolkata"
}
```

Save `data.id` → `venueId`, note `data.version`

### 16. List venues

- `GET {{baseUrl}}/api/v1/venues?page=1&page_size=20&city=Mumbai&status=active`

### 17. Get venue

- `GET {{baseUrl}}/api/v1/venues/{{venueId}}`

### 18. Update venue (optimistic lock — send current `version`)

- `PATCH {{baseUrl}}/api/v1/venues/{{venueId}}`

```json
{
  "version": 1,
  "name": "Blue Frog Mumbai",
  "info": "Updated info"
}
```

### 19. Retire venue

- `POST {{baseUrl}}/api/v1/venues/{{venueId}}/retire`
- Body: `{}`

### 20. Restore venue

- `POST {{baseUrl}}/api/v1/venues/{{venueId}}/restore`
- Body: `{}`

---

## A4. Artists

### 21. Create artist

- `POST {{baseUrl}}/api/v1/artists`

```json
{
  "name": "Prateek Kuhad"
}
```

Save `data.id` → `artistId`

### 22. Create support artist

- `POST {{baseUrl}}/api/v1/artists`

```json
{
  "name": "When Chai Met Toast"
}
```

Save `data.id` → `artistId2`

### 23. List artists

- `GET {{baseUrl}}/api/v1/artists?page=1&page_size=20&status=active`

### 24. Get artist

- `GET {{baseUrl}}/api/v1/artists/{{artistId}}`

### 25. Update artist

- `PATCH {{baseUrl}}/api/v1/artists/{{artistId}}`

```json
{
  "name": "Prateek Kuhad Live"
}
```

### 26. Hide artist

- `POST {{baseUrl}}/api/v1/artists/{{artistId}}/hide`
- Body: `{}`

### 27. Unhide artist

- `POST {{baseUrl}}/api/v1/artists/{{artistId}}/unhide`
- Body: `{}`

---

## A5. Events + lineup + lifecycle

### 28. Create event (draft)

- `POST {{baseUrl}}/api/v1/events`

```json
{
  "venue_id": "{{venueId}}",
  "title": "Cold/Mess Tour",
  "description": "Acoustic night",
  "doors_open_at": "2026-12-20T18:30:00Z",
  "scheduled_start_at": "2026-12-20T19:30:00Z",
  "expected_end_at": "2026-12-20T22:30:00Z",
  "ticket_url": "https://tickets.example.com/e/123"
}
```

Save `data.id` → `eventId`, note `data.version`

### 29. List events

- `GET {{baseUrl}}/api/v1/events?page=1&page_size=20&publish_state=draft&status=scheduled`

### 30. Get event

- `GET {{baseUrl}}/api/v1/events/{{eventId}}`

### 31. Update event

- `PATCH {{baseUrl}}/api/v1/events/{{eventId}}`

```json
{
  "version": 1,
  "title": "Cold/Mess Tour — Mumbai",
  "description": "Doors at 6:30 PM"
}
```

### 32. Replace lineup (need ≥1 headliner before publish)

- `PUT {{baseUrl}}/api/v1/events/{{eventId}}/lineup`

```json
{
  "lineup": [
    {
      "artist_id": "{{artistId}}",
      "billing": "headliner",
      "sort_order": 0
    },
    {
      "artist_id": "{{artistId2}}",
      "billing": "support",
      "sort_order": 1
    }
  ]
}
```

### 33. Publish

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/publish`
- Body: `{}`

Requires: active venue, `scheduled_start_at`, ≥1 headliner, valid times.

### 34. Unpublish

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/unpublish`
- Body: `{}`

### 35. Publish again

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/publish`
- Body: `{}`

### 36. Postpone (new times required)

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/postpone`

```json
{
  "doors_open_at": "2027-01-10T18:30:00Z",
  "scheduled_start_at": "2027-01-10T19:30:00Z",
  "expected_end_at": "2027-01-10T22:30:00Z"
}
```

### 37. Cancel

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/cancel`
- Body: `{}`

### 38. Restore (cancelled → scheduled)

- `POST {{baseUrl}}/api/v1/events/{{eventId}}/restore`
- Body: `{}`

---

## A6. Audit

### 39. List audit log

- `GET {{baseUrl}}/api/v1/audit?page=1&page_size=20&sort=-created_at`

### 40. Filter audit by entity

- `GET {{baseUrl}}/api/v1/audit?entity_type=event&entity_id={{eventId}}`

---

# Role B — Admin (catalog + read team/audit; no team writes)

Use a separate Postman cookie jar / browser profile, or logout super admin first.

## B1. Login as admin

### 41. Login

- `POST {{baseUrl}}/api/v1/auth/login`

```json
{
  "email": "ravi.k@streakit.local",
  "password": "admin-password-12"
}
```

(Use the email/password from steps 8/11.)

### 42. Me

- `GET {{baseUrl}}/api/v1/auth/me`

Expected `role`: `admin`

---

## B2. Allowed for admin

### 43. List team (read OK)

- `GET {{baseUrl}}/api/v1/team/users`

### 44. Create venue

- `POST {{baseUrl}}/api/v1/venues`

```json
{
  "name": "Nesco Center",
  "city": "Mumbai",
  "timezone": "Asia/Kolkata"
}
```

### 45. Create artist

- `POST {{baseUrl}}/api/v1/artists`

```json
{
  "name": "Nucleya"
}
```

### 46. Create / publish event (same shape as A5)

- Same as steps 28–33 with admin cookies.

### 47. Read audit

- `GET {{baseUrl}}/api/v1/audit?page=1&page_size=20`

---

## B3. Forbidden for admin (expect 403)

### 48. Create team user — should fail

- `POST {{baseUrl}}/api/v1/team/users`

```json
{
  "name": "Should Fail",
  "email": "fail@streakit.local",
  "password": "password-12chars",
  "role": "admin"
}
```

Expected: `403` `forbidden`

### 49. Block user — should fail

- `POST {{baseUrl}}/api/v1/team/users/{{adminUserId}}/block`
- Body: `{}`

Expected: `403`

### 50. Change role — should fail

- `POST {{baseUrl}}/api/v1/team/users/{{adminUserId}}/role`

```json
{
  "role": "super_admin"
}
```

Expected: `403`

---

## B4. Partners and event scope (admin)

### 51. Create partner

- `POST {{baseUrl}}/api/v1/partners`

```json
{
  "name": "Club Owner",
  "email": "partner@streakit.local",
  "password": "partner-password-12"
}
```

Expected: `201`, `role` = `partner`, `created_by` = this admin. Save `data.id` → `partnerId`

### 52. List / get / update partner

- `GET {{baseUrl}}/api/v1/partners?status=active&q=club`
- `GET {{baseUrl}}/api/v1/partners/{{partnerId}}`
- `PATCH {{baseUrl}}/api/v1/partners/{{partnerId}}`

```json
{ "name": "Club Owner Mumbai" }
```

### 53. Create an event that is open for check-in now

- `POST {{baseUrl}}/api/v1/events` with `scheduled_start_at` set to the **current** UTC time
  and no `doors_open_at` / `expected_end_at` (check-in is then open from 2h before to 8h after)

```json
{
  "venue_id": "{{venueId}}",
  "title": "Tonight",
  "scheduled_start_at": "<now, e.g. 2026-12-26T14:00:00Z>"
}
```

Save `data.id` → `liveEventId`. Set a lineup (step 32), but **do not publish yet**.

### 54. Assign the partner

- `PUT {{baseUrl}}/api/v1/events/{{liveEventId}}/partner`

```json
{ "partner_id": "{{partnerId}}" }
```

Expected: `200`, `version` goes up by 1. Send `null` to clear. `{}` → `422`.

### 55. Scope check with a second admin

Create another admin (step 8) and log in as them in a new cookie jar:

- `GET {{baseUrl}}/api/v1/events/{{liveEventId}}` → `404`
- `GET {{baseUrl}}/api/v1/partners/{{partnerId}}` → `404`
- `GET {{baseUrl}}/api/v1/partners` → does not contain the partner

---

# Role C — Attendee

### 56. Register (no login needed)

- `POST {{baseUrl}}/api/v1/auth/register`

```json
{
  "name": "Asha Rao",
  "email": "asha@example.com",
  "password": "attendee-password-12"
}
```

Expected: `201`, `role` = `attendee`, cookies set. Same email again → `409`. Adding `"role"` → `422`.

### 57. Draft is hidden

- `GET {{baseUrl}}/api/v1/attendee/events/{{liveEventId}}` → `404`

Now publish `{{liveEventId}}` as the admin (step 33).

### 58. Browse

- `GET {{baseUrl}}/api/v1/attendee/events?page=1&page_size=20`
- `GET {{baseUrl}}/api/v1/attendee/events/{{liveEventId}}` → `200` with lineup and `venue` (`id`, `name`, `city`, `timezone` only)

### 59. Feedback before check-in

- `POST {{baseUrl}}/api/v1/attendee/events/{{liveEventId}}/feedback` with `{ "rating": 5 }` → `409`

### 60. Check in

- `POST {{baseUrl}}/api/v1/attendee/events/{{liveEventId}}/check-in`
- Body: `{}`

Expected: `201`, `points` 10, `current_streak` 1, `new_badges` `["first_checkin"]`. Again → `409`.

### 61. Leave feedback

- `POST {{baseUrl}}/api/v1/attendee/events/{{liveEventId}}/feedback`

```json
{ "rating": 5, "comment": "Great sound" }
```

Expected: `201`. Again → `409`. Rating 0 or 6 → `422`.

### 62. History, progress, share

- `GET {{baseUrl}}/api/v1/attendee/history` → each item has `venue.name` and `venue.city`
- `GET {{baseUrl}}/api/v1/attendee/me/progress`
- `GET {{baseUrl}}/api/v1/attendee/badges/first_checkin/share`
- `GET {{baseUrl}}/api/v1/attendee/badges/streak_7/share` → `404` (not earned)

### 63. Forbidden for attendee

- `GET {{baseUrl}}/api/v1/venues` → `403`
- `GET {{baseUrl}}/api/v1/venues/{{venueId}}` → `403`
- `GET {{baseUrl}}/api/v1/partners` → `403`

---

# Role D — Partner

### 64. Login

- `POST {{baseUrl}}/api/v1/auth/login` with the email/password from step 51

### 65. My events, stats, feedback

- `GET {{baseUrl}}/api/v1/partner/events`
- `GET {{baseUrl}}/api/v1/partner/events/{{liveEventId}}` → has `venue.name` and `venue.city`; no `created_by`, `updated_by` or `version`
- `GET {{baseUrl}}/api/v1/partner/events/{{liveEventId}}/stats` → attendance 1, average 5
- `GET {{baseUrl}}/api/v1/partner/events/{{liveEventId}}/feedback` → name and rating, no email

### 66. Not allowed

- `GET {{baseUrl}}/api/v1/partner/events/{{eventId}}` (not assigned) → `404` (no venue name in the body)
- `GET {{baseUrl}}/api/v1/events` → `403`
- `GET {{baseUrl}}/api/v1/venues` → `403`
- `GET {{baseUrl}}/api/v1/venues/{{venueId}}` → `403`

---

# Staff follow-up

### 67. Stats and feedback as staff

- `GET {{baseUrl}}/api/v1/events/{{liveEventId}}/stats`
- `GET {{baseUrl}}/api/v1/events/{{liveEventId}}/feedback?sort=-rating`

### 68. Attendees

- `GET {{baseUrl}}/api/v1/attendees` — super admin: all; admin: only people who checked in to their events. Save an ID → `attendeeId`
- `POST {{baseUrl}}/api/v1/attendees/{{attendeeId}}/block` — super admin `200`, admin `403`
- `POST {{baseUrl}}/api/v1/attendees/{{attendeeId}}/unblock` — super admin

### 69. Block the partner

- `POST {{baseUrl}}/api/v1/partners/{{partnerId}}/block` → `200`; the partner's next request is `401`
- `POST {{baseUrl}}/api/v1/partners/{{partnerId}}/unblock`

---

# Quick permission matrix

| Area | super_admin | admin | partner | attendee |
|------|-------------|-------|---------|----------|
| Auth (login/me/password/refresh/logout) | yes | yes | yes | yes |
| Team create/update/block/role | yes | no (403) | no | no |
| Team list/get | yes | yes | no | no |
| Venues / artists | yes | yes | no | no |
| Events (staff routes) | all | own only (else 404) | no | no |
| Partners | all | own only (else 404) | no | no |
| Attendees list/get | all | of own events | no | no |
| Attendees block/unblock | yes | no (403) | no | no |
| `/partner/*` | no (403) | no (403) | assigned events | no |
| `/attendee/*` | no (403) | no (403) | no | yes |
| Audit list | yes | yes | no | no |

---

# Common errors while testing

| Symptom | Likely cause |
|---------|----------------|
| `401 unauthorized` | Not logged in / cookie missing |
| `401 token_expired` | Access JWT expired → call `/auth/refresh` |
| `403 forbidden` | Wrong role for the route |
| `404 not_found` on an ID that exists | The row is outside your scope (another admin's event or partner, unassigned event, draft) |
| `409` on check-in | Already checked in, event cancelled, or outside the check-in window |
| `409 conflict` | Stale `version` on venue/event PATCH |
| `422 validation_error` | Missing/invalid fields |
| CSRF-like failure on empty POST | Missing `Content-Type: application/json` |
