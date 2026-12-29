package handler_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/niteshs1/streakit-api/internal/auth"
	"github.com/niteshs1/streakit-api/internal/domain"
)

const api = "/api/v1"

// field reads one string field from a response's data object.
func field(t *testing.T, e envelope, name string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}
	s, _ := m[name].(string)
	return s
}

// draftEvent creates a publishable draft (starting now) over HTTP.
func (a *app) draftEvent(c *http.Cookie) string {
	a.t.Helper()
	venue := field(a.t, expect(a.t, a.do("POST", api+"/venues", `{"name":"V","city":"Pune"}`, c), 201, ""), "id")
	artist := field(a.t, expect(a.t, a.do("POST", api+"/artists", `{"name":"Band"}`, c), 201, ""), "id")
	start := time.Now().UTC().Format(time.RFC3339)
	id := field(a.t, expect(a.t, a.do("POST", api+"/events", `{"venue_id":"`+venue+`","title":"Show","scheduled_start_at":"`+start+`"}`, c), 201, ""), "id")
	expect(a.t, a.do("PUT", api+"/events/"+id+"/lineup", `{"lineup":[{"artist_id":"`+artist+`","billing":"headliner"}]}`, c), 200, "")
	return id
}

func TestRegister_SetsCookiesAndRejectsRole(t *testing.T) {
	a := newApp(t)
	body := `{"name":"Asha","email":"asha@x.io","password":"` + password + `"`
	expect(t, a.do("POST", api+"/auth/register", body+`,"role":"partner"}`), 422, "validation_error")

	w := a.do("POST", api+"/auth/register", body+`}`)
	e := expect(t, w, http.StatusCreated, "")
	if field(t, e, "role") != "attendee" || strings.Contains(string(e.Data), "token") {
		t.Fatalf("unexpected profile %s", e.Data)
	}
	for _, name := range []string{auth.AccessCookieName, auth.RefreshCookieName} {
		if c := cookieByName(w, name); c == nil || !c.HttpOnly || !c.Secure {
			t.Fatalf("cookie %s: %+v", name, c)
		}
	}
	expect(t, a.do("GET", api+"/auth/me", "", cookieByName(w, auth.AccessCookieName)), 200, "")
	expect(t, a.do("POST", api+"/auth/register", body+`}`), http.StatusConflict, "conflict")
}

func TestRoleGates(t *testing.T) {
	a := newApp(t)
	cookies := map[string]*http.Cookie{
		"super":    a.accessCookie(a.user("o@x.io", domain.RoleSuperAdmin)),
		"admin":    a.accessCookie(a.user("a@x.io", domain.RoleAdmin)),
		"partner":  a.accessCookie(a.user("p@x.io", domain.RolePartner)),
		"attendee": a.accessCookie(a.user("f@x.io", domain.RoleAttendee)),
	}
	const id = "/0b9c2f3e-8a1d-4c55-9f2e-3d1b7a6c9e10"
	staff, partner, attendee := []string{"super", "admin"}, []string{"partner"}, []string{"attendee"}
	routes := []struct {
		method, path string
		allowed      []string
	}{
		{"GET", "/team/users", staff}, {"GET", "/venues", staff}, {"GET", "/artists", staff},
		{"GET", "/events", staff}, {"POST", "/events", staff}, {"GET", "/audit", staff},
		{"PUT", "/events" + id + "/partner", staff}, {"GET", "/events" + id + "/stats", staff}, {"GET", "/events" + id + "/feedback", staff},
		{"GET", "/partners", staff}, {"POST", "/partners", staff}, {"PATCH", "/partners" + id, staff},
		{"POST", "/partners" + id + "/block", staff}, {"POST", "/partners" + id + "/unblock", staff},
		{"GET", "/attendees", staff}, {"GET", "/attendees" + id, staff},
		{"POST", "/attendees" + id + "/block", []string{"super"}}, {"POST", "/attendees" + id + "/unblock", []string{"super"}},
		{"GET", "/partner/events", partner}, {"GET", "/partner/events" + id, partner},
		{"GET", "/partner/events" + id + "/stats", partner}, {"GET", "/partner/events" + id + "/feedback", partner},
		{"GET", "/attendee/events", attendee}, {"GET", "/attendee/events" + id, attendee},
		{"POST", "/attendee/events" + id + "/check-in", attendee}, {"POST", "/attendee/events" + id + "/feedback", attendee},
		{"GET", "/attendee/history", attendee}, {"GET", "/attendee/me/progress", attendee}, {"GET", "/attendee/badges/streak_3/share", attendee},
	}
	for _, r := range routes {
		expect(t, a.do(r.method, api+r.path, "{}"), http.StatusUnauthorized, "unauthorized")
		for role, cookie := range cookies {
			allowed := false
			for _, x := range r.allowed {
				allowed = allowed || x == role
			}
			w := a.do(r.method, api+r.path, "{}", cookie)
			if forbidden := w.Code == http.StatusForbidden; forbidden == allowed {
				t.Errorf("%s %s as %s: status %d, allowed=%v", r.method, r.path, role, w.Code, allowed)
			}
		}
	}
}

func TestNewPostRoutesRequireJSON(t *testing.T) {
	a := newApp(t)
	for _, path := range []string{"/auth/register", "/partners", "/attendee/events/0b9c2f3e-8a1d-4c55-9f2e-3d1b7a6c9e10/check-in"} {
		w := httptest.NewRecorder()
		a.router.ServeHTTP(w, httptest.NewRequest("POST", api+path, nil))
		expect(t, w, http.StatusUnsupportedMediaType, "unsupported_media_type")
	}
}

// TestFourRoleJourney walks the plan's manual verification over HTTP.
func TestFourRoleJourney(t *testing.T) {
	a := newApp(t)
	super := a.accessCookie(a.user("o@x.io", domain.RoleSuperAdmin))
	adminA := a.accessCookie(a.user("a@x.io", domain.RoleAdmin))
	adminB := a.accessCookie(a.user("b@x.io", domain.RoleAdmin))

	partnerID := field(t, expect(t, a.do("POST", api+"/partners", `{"name":"Club","email":"p@x.io","password":"`+password+`"}`, adminA), 201, ""), "id")
	event := a.draftEvent(adminA)
	eventPath := api + "/events/" + event
	fanEvent := api + "/attendee/events/" + event

	// Partner assignment: a missing key must not clear, bad UUIDs are 422.
	expect(t, a.do("PUT", eventPath+"/partner", `{}`, adminA), 422, "validation_error")
	expect(t, a.do("PUT", eventPath+"/partner", `{"partner_id":"nope"}`, adminA), 422, "validation_error")
	assigned := expect(t, a.do("PUT", eventPath+"/partner", `{"partner_id":"`+partnerID+`"}`, adminA), 200, "")
	if field(t, assigned, "partner_id") != partnerID {
		t.Fatalf("partner not assigned: %s", assigned.Data)
	}

	expect(t, a.do("GET", eventPath, "", adminB), 404, "not_found")
	expect(t, a.do("GET", api+"/partners/"+partnerID, "", adminB), 404, "not_found")
	expect(t, a.do("GET", eventPath, "", super), 200, "")

	reg := a.do("POST", api+"/auth/register", `{"name":"Asha","email":"asha@x.io","password":"`+password+`"}`)
	expect(t, reg, 201, "")
	fan := cookieByName(reg, auth.AccessCookieName)

	// Drafts are invisible to attendees.
	expect(t, a.do("GET", fanEvent, "", fan), 404, "not_found")
	expect(t, a.do("POST", fanEvent+"/check-in", "", fan), 404, "not_found")
	expect(t, a.do("POST", eventPath+"/publish", "", adminA), 200, "")
	detail := expect(t, a.do("GET", fanEvent, "", fan), 200, "")
	for _, key := range []string{"created_by", "updated_by", "partner_id", "publish_state", "version"} {
		if strings.Contains(string(detail.Data), `"`+key+`"`) {
			t.Errorf("attendee event leaks %s", key)
		}
	}
	if !strings.Contains(string(detail.Data), `"artist_name":"Band"`) {
		t.Errorf("lineup missing: %s", detail.Data)
	}

	expect(t, a.do("POST", fanEvent+"/feedback", `{"rating":5}`, fan), 409, "conflict")
	checkIn := expect(t, a.do("POST", fanEvent+"/check-in", "", fan), 201, "")
	if !strings.Contains(string(checkIn.Data), `"new_badges":["first_checkin"]`) {
		t.Fatalf("check-in: %s", checkIn.Data)
	}
	expect(t, a.do("POST", fanEvent+"/check-in", "", fan), 409, "conflict")
	expect(t, a.do("POST", fanEvent+"/feedback", `{"rating":6}`, fan), 422, "validation_error")
	expect(t, a.do("POST", fanEvent+"/feedback", `{"rating":5,"comment":"Great"}`, fan), 201, "")

	progress := expect(t, a.do("GET", api+"/attendee/me/progress", "", fan), 200, "")
	if !strings.Contains(string(progress.Data), `"points":10`) || !strings.Contains(string(progress.Data), "first_checkin") {
		t.Fatalf("progress: %s", progress.Data)
	}
	expect(t, a.do("GET", api+"/attendee/badges/first_checkin/share", "", fan), 200, "")
	expect(t, a.do("GET", api+"/attendee/badges/streak_7/share", "", fan), 404, "not_found")
	expect(t, a.do("GET", api+"/attendee/badges/bogus/share", "", fan), 422, "validation_error")
	history := expect(t, a.do("GET", api+"/attendee/history", "", fan), 200, "")
	if !strings.Contains(string(history.Data), event) {
		t.Fatalf("history: %s", history.Data)
	}

	login := a.do("POST", api+"/auth/login", `{"email":"p@x.io","password":"`+password+`"}`)
	expect(t, login, 200, "")
	partner := cookieByName(login, auth.AccessCookieName)
	stats := expect(t, a.do("GET", api+"/partner/events/"+event+"/stats", "", partner), 200, "")
	if string(stats.Data) != `{"attendance_count":1,"feedback_count":1,"average_rating":5}` {
		t.Fatalf("stats: %s", stats.Data)
	}
	feedback := expect(t, a.do("GET", api+"/partner/events/"+event+"/feedback", "", partner), 200, "")
	if !strings.Contains(string(feedback.Data), "Asha") || strings.Contains(string(feedback.Data), "asha@x.io") {
		t.Fatalf("feedback: %s", feedback.Data)
	}

	expect(t, a.do("PUT", eventPath+"/partner", `{"partner_id":null}`, adminA), 200, "")
	expect(t, a.do("GET", api+"/partner/events/"+event, "", partner), 404, "not_found")
}

// object decodes a response's data into a generic map.
func object(t *testing.T, e envelope) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func firstItem(t *testing.T, e envelope) map[string]any {
	t.Helper()
	items, _ := object(t, e)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("want one item, got %s", e.Data)
	}
	return items[0].(map[string]any)
}

// TestVenueDisplayWithoutCatalogAccess covers plan section 13: partners and
// attendees see a venue's name and city only on events they can already read.
func TestVenueDisplayWithoutCatalogAccess(t *testing.T) {
	a := newApp(t)
	adminA := a.accessCookie(a.user("a@x.io", domain.RoleAdmin))
	adminB := a.accessCookie(a.user("b@x.io", domain.RoleAdmin))
	fan := a.accessCookie(a.user("secret-fan@x.io", domain.RoleAttendee))
	partnerID := field(t, expect(t, a.do("POST", api+"/partners", `{"name":"Club","email":"p@x.io","password":"`+password+`"}`, adminA), 201, ""), "id")
	partner := cookieByName(a.do("POST", api+"/auth/login", `{"email":"p@x.io","password":"`+password+`"}`), auth.AccessCookieName)

	venueID := field(t, expect(t, a.do("POST", api+"/venues",
		`{"name":"Blue Frog","city":"Mumbai","address":"Secret Lane","info":"Staff gate code"}`, adminA), 201, ""), "id")
	artist := field(t, expect(t, a.do("POST", api+"/artists", `{"name":"Band"}`, adminA), 201, ""), "id")
	newEvent := func() string {
		id := field(t, expect(t, a.do("POST", api+"/events",
			`{"venue_id":"`+venueID+`","title":"Show","scheduled_start_at":"`+time.Now().UTC().Format(time.RFC3339)+`"}`, adminA), 201, ""), "id")
		expect(t, a.do("PUT", api+"/events/"+id+"/lineup", `{"lineup":[{"artist_id":"`+artist+`","billing":"headliner"}]}`, adminA), 200, "")
		return id
	}
	// Same venue, but only the first event is assigned and published.
	assigned, other := newEvent(), newEvent()
	expect(t, a.do("PUT", api+"/events/"+assigned+"/partner", `{"partner_id":"`+partnerID+`"}`, adminA), 200, "")
	expect(t, a.do("POST", api+"/events/"+assigned+"/publish", "", adminA), 200, "")
	expect(t, a.do("POST", api+"/attendee/events/"+assigned+"/check-in", "", fan), 201, "")
	expect(t, a.do("POST", api+"/attendee/events/"+assigned+"/feedback", `{"rating":5}`, fan), 201, "")

	checkVisible := func() {
		t.Helper()
		reads := map[string]map[string]any{
			"partner detail":   object(t, expect(t, a.do("GET", api+"/partner/events/"+assigned, "", partner), 200, "")),
			"partner list":     firstItem(t, expect(t, a.do("GET", api+"/partner/events", "", partner), 200, "")),
			"attendee detail":  object(t, expect(t, a.do("GET", api+"/attendee/events/"+assigned, "", fan), 200, "")),
			"attendee list":    firstItem(t, expect(t, a.do("GET", api+"/attendee/events", "", fan), 200, "")),
			"attendee history": firstItem(t, expect(t, a.do("GET", api+"/attendee/history", "", fan), 200, "")),
		}
		for name, event := range reads {
			// Exact match: any extra venue field is a leak.
			want := map[string]any{"id": venueID, "name": "Blue Frog", "city": "Mumbai", "timezone": "Asia/Kolkata"}
			if got, _ := event["venue"].(map[string]any); !maps.Equal(got, want) {
				t.Errorf("%s: venue = %v, want %v", name, got, want)
			}
			if event["venue_id"] != venueID {
				t.Errorf("%s: venue_id missing", name)
			}
			for _, key := range []string{"created_by", "updated_by", "version", "partner_id"} {
				if _, ok := event[key]; ok {
					t.Errorf("%s leaks %s", name, key)
				}
			}
			raw, _ := json.Marshal(event)
			for _, secret := range []string{"Secret Lane", "Staff gate code", "secret-fan@", "artist_status"} {
				if strings.Contains(string(raw), secret) {
					t.Errorf("%s leaks %q", name, secret)
				}
			}
		}
	}
	checkVisible()

	// Out of scope: 404 and nothing about the venue.
	for path, cookie := range map[string]*http.Cookie{
		"/partner/events/" + other:  partner,
		"/attendee/events/" + other: fan,
		"/events/" + assigned:       adminB,
	} {
		w := a.do("GET", api+path, "", cookie)
		expect(t, w, http.StatusNotFound, "not_found")
		if body := strings.ToLower(w.Body.String()); strings.Contains(body, "venue") || strings.Contains(body, "blue frog") {
			t.Errorf("%s: 404 body mentions the venue: %s", path, body)
		}
	}

	// The catalog stays closed, even for the venue of their own event.
	for _, cookie := range []*http.Cookie{partner, fan} {
		expect(t, a.do("GET", api+"/venues", "", cookie), http.StatusForbidden, "forbidden")
		expect(t, a.do("GET", api+"/venues/"+venueID, "", cookie), http.StatusForbidden, "forbidden")
	}

	// Retiring the venue does not hide it from events that already use it.
	expect(t, a.do("POST", api+"/venues/"+venueID+"/retire", "", adminA), 200, "")
	checkVisible()
}
