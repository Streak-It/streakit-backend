package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/ratelimit"
	"github.com/niteshs1/streakit-api/internal/repository"
	"github.com/niteshs1/streakit-api/internal/service"
)

var ctx = context.Background()

func (e *env) actor(t *testing.T, email string, role domain.Role) domain.Actor {
	t.Helper()
	return actorOf(e.user(t, email, role, domain.UserActive))
}

func (e *env) partner(t *testing.T, by domain.Actor, email string) *domain.User {
	t.Helper()
	p, err := e.partners.Create(ctx, by, service.CreatePartnerInput{Name: "Club", Email: email, Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// publishedEvent creates an event by owner that starts at start.
func (e *env) publishedEvent(t *testing.T, owner domain.Actor, start time.Time) *domain.Event {
	t.Helper()
	v, err := e.venues.Create(ctx, owner, service.CreateVenueInput{Name: "V", City: "Goa"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := e.artists.Create(ctx, owner, service.CreateArtistInput{Name: "Band"})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := e.events.Create(ctx, owner, service.CreateEventInput{VenueID: v.ID, Title: "Show", ScheduledStartAt: &start})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.events.ReplaceLineup(ctx, owner, ev.ID, []repository.LineupInput{{ArtistID: a.ID, Billing: domain.Headliner}}); err != nil {
		t.Fatal(err)
	}
	if ev, err = e.events.Publish(ctx, owner, ev.ID); err != nil {
		t.Fatal(err)
	}
	return ev
}

// checkInAt publishes a fresh event starting at `at` and checks in to it.
func (e *env) checkInAt(t *testing.T, owner, fan domain.Actor, at time.Time) *domain.CheckInResult {
	t.Helper()
	ev := e.publishedEvent(t, owner, at)
	e.now = at
	res, err := e.engagement.CheckIn(ctx, fan, ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// ---- Register ----

func TestRegister_CreatesAttendee(t *testing.T) {
	e := newEnv(t)
	u, session, err := e.auth.Register(ctx, service.RegisterInput{Name: " Asha ", Email: " Asha@X.io ", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != domain.RoleAttendee || u.Email != "asha@x.io" || u.Name != "Asha" || u.CreatedBy != nil {
		t.Fatalf("unexpected user %+v", u)
	}
	if session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatal("missing session")
	}
	if a := e.repos.Store.AuditEntries(); len(a) != 1 || a[0].Action != service.ActionAuthRegister || a[0].After["password_hash"] != nil {
		t.Fatalf("audit: %+v", a)
	}

	_, _, err = e.auth.Register(ctx, service.RegisterInput{Name: "B", Email: "asha@x.io", Password: testPassword})
	wantCode(t, err, apperror.CodeConflict)
	_, _, err = e.auth.Register(ctx, service.RegisterInput{Name: "B", Email: "b@x.io", Password: "short"})
	wantField(t, err, "password")
}

func TestRegister_SharesLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	r := e.repos
	svc := service.NewAuthService(service.AuthDeps{
		Tx: r.Tx, Users: r.Users, RefreshTokens: r.RefreshTokens, Audit: r.Audit,
		Hasher: e.hasher, Tokens: e.tokens, RefreshMinter: e.minter, RefreshTTL: time.Hour,
		IPLimiter: ratelimit.New(1, time.Minute),
	})
	_, _, err := svc.Login(ctx, service.LoginInput{Email: "a@x.io", Password: "x", ClientIP: "1.1.1.1"})
	wantCode(t, err, apperror.CodeInvalidCredentials)
	_, _, err = svc.Register(ctx, service.RegisterInput{Name: "B", Email: "b@x.io", Password: testPassword, ClientIP: "1.1.1.1"})
	wantCode(t, err, apperror.CodeRateLimited)
}

// ---- Team isolation ----

func TestTeamList_ExcludesPartnersAndAttendees(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "o@x.io", domain.RoleSuperAdmin)
	partner := e.partner(t, owner, "p@x.io")
	fan := e.user(t, "f@x.io", domain.RoleAttendee, domain.UserActive)

	page, err := e.team.List(ctx, repository.UserFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].ID != owner.ID {
		t.Fatalf("team list leaked non-staff: %+v", page.Items)
	}

	// Reads and every write treat non-staff IDs as missing.
	for _, id := range []uuid.UUID{partner.ID, fan.ID} {
		_, err = e.team.Get(ctx, id)
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.team.Update(ctx, owner, id, service.UpdateUserInput{Name: ptr("X")})
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.team.Block(ctx, owner, id)
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.team.Unblock(ctx, owner, id)
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.team.ChangeRole(ctx, owner, id, domain.RoleAdmin)
		wantCode(t, err, apperror.CodeNotFound)
	}

	// The team API cannot mint non-staff accounts either.
	_, err = e.team.Create(ctx, owner, service.CreateUserInput{Name: "N", Email: "n@x.io", Password: testPassword, Role: domain.RolePartner})
	wantField(t, err, "role")
}

// ---- Partners ----

func TestPartner_AdminSeesOnlyOwn(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "o@x.io", domain.RoleSuperAdmin)
	a, b := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "b@x.io", domain.RoleAdmin)
	pa := e.partner(t, a, "pa@x.io")
	e.partner(t, b, "pb@x.io")

	if pa.Role != domain.RolePartner || pa.CreatedBy == nil || *pa.CreatedBy != a.ID {
		t.Fatalf("unexpected partner %+v", pa)
	}
	list, err := e.partners.List(ctx, a, repository.UserFilter{})
	if err != nil || list.Total != 1 || list.Items[0].ID != pa.ID {
		t.Fatalf("admin list: %v %+v", err, list.Items)
	}
	if list, _ := e.partners.List(ctx, owner, repository.UserFilter{}); list.Total != 2 {
		t.Fatalf("super admin sees %d partners, want 2", list.Total)
	}

	_, errScope := e.partners.Get(ctx, b, pa.ID)
	wantCode(t, errScope, apperror.CodeNotFound)
	_, errMissing := e.partners.Get(ctx, b, uuid.New())
	if apperror.From(errScope).Message != apperror.From(errMissing).Message {
		t.Fatal("out-of-scope and missing partners are distinguishable")
	}
	_, err = e.partners.Update(ctx, b, pa.ID, service.UpdateUserInput{Name: ptr("X")})
	wantCode(t, err, apperror.CodeNotFound)
	_, errScope = e.partners.Block(ctx, b, pa.ID)
	_, errMissing = e.partners.Block(ctx, b, uuid.New())
	if apperror.From(errScope).Message != apperror.From(errMissing).Message {
		t.Fatal("out-of-scope and missing partners are distinguishable on block")
	}

	// The partner API never touches staff accounts.
	_, err = e.partners.Block(ctx, owner, b.ID)
	wantCode(t, err, apperror.CodeNotFound)
	if _, err := e.partners.Update(ctx, owner, pa.ID, service.UpdateUserInput{Name: ptr("New")}); err != nil {
		t.Fatal(err)
	}
}

func TestPartner_BlockRevokesSessionsAndStopsLogin(t *testing.T) {
	e := newEnv(t)
	a := e.actor(t, "a@x.io", domain.RoleAdmin)
	p := e.partner(t, a, "p@x.io")
	login := service.LoginInput{Email: "p@x.io", Password: testPassword}
	if _, _, err := e.auth.Login(ctx, login); err != nil {
		t.Fatal(err)
	}

	_, err := e.partners.Unblock(ctx, a, p.ID)
	wantCode(t, err, apperror.CodeConflict)
	if _, err := e.partners.Block(ctx, a, p.ID); err != nil {
		t.Fatal(err)
	}
	if n := e.repos.Store.ActiveTokenCount(p.ID); n != 0 {
		t.Fatalf("%d sessions survived the block", n)
	}
	_, _, err = e.auth.Login(ctx, login)
	wantCode(t, err, apperror.CodeInvalidCredentials)
	_, err = e.partners.Block(ctx, a, p.ID)
	wantCode(t, err, apperror.CodeConflict)
	if _, err := e.partners.Unblock(ctx, a, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.auth.Login(ctx, login); err != nil {
		t.Fatal(err)
	}
}

// ---- Event scope ----

func TestEvent_AdminCannotAccessOthersEvent(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "o@x.io", domain.RoleSuperAdmin)
	a, b := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "b@x.io", domain.RoleAdmin)
	ev := e.publishedEvent(t, a, e.now)

	calls := map[string]func(domain.Actor) error{
		"get":   func(x domain.Actor) error { _, err := e.events.Get(ctx, x, ev.ID); return err },
		"stats": func(x domain.Actor) error { _, err := e.engagement.EventStats(ctx, x, ev.ID); return err },
		"update": func(x domain.Actor) error {
			_, err := e.events.Update(ctx, x, ev.ID, service.UpdateEventInput{Version: ev.Version})
			return err
		},
		"lineup": func(x domain.Actor) error { _, err := e.events.ReplaceLineup(ctx, x, ev.ID, nil); return err },
		"feedback": func(x domain.Actor) error {
			_, err := e.engagement.ListEventFeedback(ctx, x, ev.ID, domain.PageRequest{})
			return err
		},
		"publish":   func(x domain.Actor) error { _, err := e.events.Publish(ctx, x, ev.ID); return err },
		"unpublish": func(x domain.Actor) error { _, err := e.events.Unpublish(ctx, x, ev.ID); return err },
		"cancel":    func(x domain.Actor) error { _, err := e.events.Cancel(ctx, x, ev.ID); return err },
		"restore":   func(x domain.Actor) error { _, err := e.events.Restore(ctx, x, ev.ID); return err },
		"postpone": func(x domain.Actor) error {
			_, err := e.events.Postpone(ctx, x, ev.ID, service.PostponeInput{ScheduledStartAt: e.now})
			return err
		},
		"assign": func(x domain.Actor) error { _, err := e.events.AssignPartner(ctx, x, ev.ID, nil); return err },
	}
	for name, call := range calls {
		if err := call(b); !apperror.HasCode(err, apperror.CodeNotFound) {
			t.Errorf("%s by another admin: want not_found, got %v", name, err)
		}
	}

	if list, _ := e.events.List(ctx, b, repository.EventFilter{}); list.Total != 0 {
		t.Fatal("other admin's list includes the event")
	}
	// A caller-supplied filter must not widen the scope.
	if list, _ := e.events.List(ctx, b, repository.EventFilter{CreatedBy: &a.ID}); list.Total != 0 {
		t.Fatal("scope overridden by filter")
	}
	if list, _ := e.events.List(ctx, a, repository.EventFilter{}); list.Total != 1 {
		t.Fatal("creator cannot list own event")
	}
	if _, err := e.events.Get(ctx, owner, ev.ID); err != nil {
		t.Fatalf("super admin get: %v", err)
	}
	if _, err := e.events.Cancel(ctx, owner, ev.ID); err != nil {
		t.Fatalf("super admin cancel: %v", err)
	}
}

func TestAssignPartner_AdminCannotUseOthersPartner(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "o@x.io", domain.RoleSuperAdmin)
	a, b := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "b@x.io", domain.RoleAdmin)
	pa, pb := e.partner(t, a, "pa@x.io"), e.partner(t, b, "pb@x.io")
	ev := e.publishedEvent(t, a, e.now)

	for name, id := range map[string]uuid.UUID{"other admin's partner": pb.ID, "staff user": b.ID, "missing": uuid.New()} {
		_, err := e.events.AssignPartner(ctx, a, ev.ID, &id)
		if !apperror.HasCode(err, apperror.CodeValidation) {
			t.Fatalf("%s: got %v", name, err)
		}
		wantField(t, err, "partner_id")
	}

	got, err := e.events.AssignPartner(ctx, a, ev.ID, &pa.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PartnerID == nil || *got.PartnerID != pa.ID || got.Version != ev.Version+1 {
		t.Fatalf("unexpected event %+v", got)
	}
	entries := e.repos.Store.AuditEntries()
	if last := entries[len(entries)-1]; last.Action != service.ActionEventPartnerAssign || last.After["partner_id"] != pa.ID.String() {
		t.Fatalf("audit: %+v", last)
	}

	if got, err = e.events.AssignPartner(ctx, a, ev.ID, nil); err != nil || got.PartnerID != nil {
		t.Fatalf("clear: %v %+v", err, got)
	}
	if _, err := e.events.AssignPartner(ctx, owner, ev.ID, &pb.ID); err != nil {
		t.Fatalf("super admin may assign any partner: %v", err)
	}
	if _, err := e.partners.Block(ctx, a, pa.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.events.AssignPartner(ctx, a, ev.ID, &pa.ID)
	wantField(t, err, "partner_id")
}

func TestPartnerPortal_SeesOnlyAssignedEvents(t *testing.T) {
	e := newEnv(t)
	a := e.actor(t, "a@x.io", domain.RoleAdmin)
	p1, p2 := e.partner(t, a, "p1@x.io"), e.partner(t, a, "p2@x.io")
	ev := e.publishedEvent(t, a, e.now)
	other := e.publishedEvent(t, a, e.now) // unassigned
	if _, err := e.events.AssignPartner(ctx, a, ev.ID, &p1.ID); err != nil {
		t.Fatal(err)
	}

	if list, err := e.events.List(ctx, actorOf(p1), repository.EventFilter{}); err != nil || list.Total != 1 || list.Items[0].ID != ev.ID {
		t.Fatalf("p1 list: %v %+v", err, list.Items)
	}
	if list, _ := e.events.List(ctx, actorOf(p2), repository.EventFilter{}); list.Total != 0 {
		t.Fatal("p2 sees unassigned events")
	}
	if _, err := e.engagement.EventStats(ctx, actorOf(p1), ev.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{ev.ID, other.ID} {
		_, err := e.events.Get(ctx, actorOf(p2), id)
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.engagement.EventStats(ctx, actorOf(p2), id)
		wantCode(t, err, apperror.CodeNotFound)
		_, err = e.engagement.ListEventFeedback(ctx, actorOf(p2), id, domain.PageRequest{})
		wantCode(t, err, apperror.CodeNotFound)
	}
	// Assigned partners are read-only.
	_, err := e.events.Cancel(ctx, actorOf(p1), ev.ID)
	wantCode(t, err, apperror.CodeNotFound)
	_, err = e.events.Create(ctx, actorOf(p1), service.CreateEventInput{VenueID: ev.VenueID})
	wantCode(t, err, apperror.CodeForbidden)
}

// ---- Check-in ----

func TestCheckIn_AwardsPointsAndFirstBadge(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)

	res := e.checkInAt(t, owner, fan, e.now)
	if res.Points != 10 || res.CurrentStreak != 1 || res.LongestStreak != 1 || !slices.Equal(res.NewBadges, []domain.BadgeCode{domain.BadgeFirstCheckin}) {
		t.Fatalf("unexpected result %+v", res)
	}

	var actions []string
	for _, a := range e.repos.Store.AuditEntries() {
		if a.ActorID != nil && *a.ActorID == fan.ID {
			actions = append(actions, a.Action)
		}
	}
	if !slices.Equal(actions, []string{service.ActionCheckInCreate, service.ActionBadgeAward}) {
		t.Fatalf("audit actions %v", actions)
	}

	// Same day, second event: more points, same streak, no repeat badge.
	res = e.checkInAt(t, owner, fan, e.now.Add(time.Minute))
	if res.Points != 20 || res.CurrentStreak != 1 || res.NewBadges == nil || len(res.NewBadges) != 0 {
		t.Fatalf("unexpected second result %+v", res)
	}
}

func TestCheckIn_DuplicateConflict(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	res := e.checkInAt(t, owner, fan, e.now)
	_, err := e.engagement.CheckIn(ctx, fan, res.EventID)
	wantCode(t, err, apperror.CodeConflict)
	if p, _ := e.engagement.Progress(ctx, fan); p.Points != 10 {
		t.Fatalf("duplicate changed points to %d", p.Points)
	}
}

func TestCheckIn_OutsideWindow(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	start := e.now
	ev := e.publishedEvent(t, owner, start)
	for _, at := range []time.Time{start.Add(-2*time.Hour - time.Second), start.Add(8*time.Hour + time.Second)} {
		e.now = at
		_, err := e.engagement.CheckIn(ctx, fan, ev.ID)
		wantCode(t, err, apperror.CodeConflict)
	}
	e.now = start.Add(-2 * time.Hour) // boundary is inclusive
	if _, err := e.engagement.CheckIn(ctx, fan, ev.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCheckIn_EventMustBePublishedAndScheduled(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	ev := e.publishedEvent(t, owner, e.now)

	_, err := e.engagement.CheckIn(ctx, owner, ev.ID)
	wantCode(t, err, apperror.CodeForbidden)
	_, err = e.engagement.CheckIn(ctx, fan, uuid.New())
	wantCode(t, err, apperror.CodeNotFound)

	if _, err := e.events.Cancel(ctx, owner, ev.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.engagement.CheckIn(ctx, fan, ev.ID)
	wantCode(t, err, apperror.CodeConflict)

	if _, err := e.events.Restore(ctx, owner, ev.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.events.Unpublish(ctx, owner, ev.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.engagement.CheckIn(ctx, fan, ev.ID)
	wantCode(t, err, apperror.CodeNotFound)
}

func TestCheckIn_StreakAndCountBadges(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	wantNew := map[int][]domain.BadgeCode{
		1: {domain.BadgeFirstCheckin}, 3: {domain.BadgeStreak3}, 7: {domain.BadgeStreak7}, 10: {domain.BadgeEvents10},
	}
	start := e.now
	for i := 1; i <= 11; i++ {
		res := e.checkInAt(t, owner, fan, start.AddDate(0, 0, i))
		if res.CurrentStreak != i || res.Points != i*10 || !slices.Equal(res.NewBadges, wantNew[i]) && len(res.NewBadges)+len(wantNew[i]) > 0 {
			t.Fatalf("check-in %d: %+v, want new badges %v", i, res, wantNew[i])
		}
	}
	p, err := e.engagement.Progress(ctx, fan)
	if err != nil || len(p.Badges) != 4 {
		t.Fatalf("progress: %v %+v", err, p)
	}
	h, err := e.engagement.History(ctx, fan, domain.PageRequest{PageSize: 5})
	if err != nil || h.Total != 11 || len(h.Items) != 5 || !h.Items[0].CheckedInAt.After(h.Items[1].CheckedInAt) || h.Items[0].Title != "Show" {
		t.Fatalf("history: %v %+v", err, h)
	}
}

func TestStreak_ResetsAfter31Days(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	start := e.now
	e.checkInAt(t, owner, fan, start)
	if res := e.checkInAt(t, owner, fan, start.AddDate(0, 0, 30)); res.CurrentStreak != 2 {
		t.Fatalf("30 day gap broke the streak: %+v", res)
	}
	if res := e.checkInAt(t, owner, fan, start.AddDate(0, 0, 61)); res.CurrentStreak != 1 || res.LongestStreak != 2 {
		t.Fatalf("31 day gap: %+v", res)
	}
}

func TestShareBadge(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	_, err := e.engagement.ShareBadge(ctx, fan, domain.BadgeFirstCheckin)
	wantCode(t, err, apperror.CodeNotFound)
	_, err = e.engagement.ShareBadge(ctx, fan, "nope")
	wantField(t, err, "code")

	e.checkInAt(t, owner, fan, e.now)
	s, err := e.engagement.ShareBadge(ctx, fan, domain.BadgeFirstCheckin)
	if err != nil || s.ShareText != "I earned First night out on StreakIt: Checked in to your first event." {
		t.Fatalf("share: %v %+v", err, s)
	}
}

// ---- Feedback ----

func TestFeedback_RequiresCheckIn(t *testing.T) {
	e := newEnv(t)
	owner, fan := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "f@x.io", domain.RoleAttendee)
	ev := e.publishedEvent(t, owner, e.now)

	_, err := e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: 5})
	wantCode(t, err, apperror.CodeConflict)
	if _, err := e.engagement.CheckIn(ctx, fan, ev.ID); err != nil {
		t.Fatal(err)
	}
	for _, r := range []int{0, 6} {
		_, err = e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: r})
		wantField(t, err, "rating")
	}
	_, err = e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: 5, Comment: strings.Repeat("x", 1001)})
	wantField(t, err, "comment")

	if _, err := e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: 5}); err != nil {
		t.Fatal(err)
	}
	_, err = e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: 4})
	wantCode(t, err, apperror.CodeConflict)

	// A second event's feedback must not award first_feedback again.
	res := e.checkInAt(t, owner, fan, e.now.Add(time.Minute))
	if _, err := e.engagement.SubmitFeedback(ctx, fan, res.EventID, service.FeedbackInput{Rating: 3}); err != nil {
		t.Fatal(err)
	}
	p, _ := e.engagement.Progress(ctx, fan)
	n := 0
	for _, b := range p.Badges {
		if b.Code == domain.BadgeFirstFeedback {
			n++
		}
	}
	if n != 1 || p.Points != 20 {
		t.Fatalf("want one first_feedback badge and no points for feedback: %+v", p)
	}
}

func TestFeedback_HidesEmailInView(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "a@x.io", domain.RoleAdmin)
	fan := e.user(t, "secret@x.io", domain.RoleAttendee, domain.UserActive)
	res := e.checkInAt(t, owner, actorOf(fan), e.now)
	if _, err := e.engagement.SubmitFeedback(ctx, actorOf(fan), res.EventID, service.FeedbackInput{Rating: 4, Comment: "Loud"}); err != nil {
		t.Fatal(err)
	}
	page, err := e.engagement.ListEventFeedback(ctx, owner, res.EventID, domain.PageRequest{})
	if err != nil || page.Total != 1 || page.Items[0].AttendeeName != "Test" || page.Items[0].Comment != "Loud" {
		t.Fatalf("feedback: %v %+v", err, page)
	}
	raw, _ := json.Marshal(page)
	if strings.Contains(string(raw), "secret@") || strings.Contains(string(raw), fan.ID.String()) {
		t.Fatalf("attendee identity leaked: %s", raw)
	}
}

func TestEventStats(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "a@x.io", domain.RoleAdmin)
	ev := e.publishedEvent(t, owner, e.now)
	st, err := e.engagement.EventStats(ctx, owner, ev.ID)
	if err != nil || st.AttendanceCount != 0 || st.FeedbackCount != 0 || st.AverageRating != nil {
		t.Fatalf("empty stats: %v %+v", err, st)
	}
	for i, rating := range []int{5, 4, 4, 0} { // the last one leaves no feedback
		fan := e.actor(t, fmt.Sprintf("f%d@x.io", i), domain.RoleAttendee)
		if _, err := e.engagement.CheckIn(ctx, fan, ev.ID); err != nil {
			t.Fatal(err)
		}
		if rating > 0 {
			if _, err := e.engagement.SubmitFeedback(ctx, fan, ev.ID, service.FeedbackInput{Rating: rating}); err != nil {
				t.Fatal(err)
			}
		}
	}
	st, _ = e.engagement.EventStats(ctx, owner, ev.ID)
	if st.AttendanceCount != 4 || st.FeedbackCount != 3 || st.AverageRating == nil || *st.AverageRating != 4.33 {
		t.Fatalf("stats: %+v", st)
	}
}

// ---- Attendee admin ----

func TestAttendeeAdmin_ScopeAndBlock(t *testing.T) {
	e := newEnv(t)
	owner := e.actor(t, "o@x.io", domain.RoleSuperAdmin)
	a, b := e.actor(t, "a@x.io", domain.RoleAdmin), e.actor(t, "b@x.io", domain.RoleAdmin)
	fan := e.actor(t, "f@x.io", domain.RoleAttendee)
	e.actor(t, "idle@x.io", domain.RoleAttendee)
	e.checkInAt(t, a, fan, e.now)

	for name, tt := range map[string]struct {
		actor domain.Actor
		want  int
	}{"super admin": {owner, 2}, "event owner": {a, 1}, "other admin": {b, 0}} {
		if list, err := e.attendees.List(ctx, tt.actor, repository.UserFilter{}); err != nil || list.Total != tt.want {
			t.Fatalf("%s: %v, total %d want %d", name, err, list.Total, tt.want)
		}
	}
	if _, err := e.attendees.Get(ctx, a, fan.ID); err != nil {
		t.Fatal(err)
	}
	_, err := e.attendees.Get(ctx, b, fan.ID)
	wantCode(t, err, apperror.CodeNotFound)
	_, err = e.attendees.Get(ctx, owner, a.ID) // staff are not attendees
	wantCode(t, err, apperror.CodeNotFound)

	_, err = e.attendees.Block(ctx, a, fan.ID)
	wantCode(t, err, apperror.CodeForbidden)
	if _, err := e.attendees.Block(ctx, owner, fan.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = e.auth.Login(ctx, service.LoginInput{Email: "f@x.io", Password: testPassword})
	wantCode(t, err, apperror.CodeInvalidCredentials)
	if _, err := e.attendees.Unblock(ctx, owner, fan.ID); err != nil {
		t.Fatal(err)
	}
}
