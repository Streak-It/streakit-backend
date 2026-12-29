package integration

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
	"github.com/niteshs1/streakit-api/internal/service"
)

func actorOf(u *domain.User) domain.Actor { return domain.Actor{ID: u.ID, Role: u.Role} }

func (s *stack) engagement(audit repository.AuditRepository) service.EngagementService {
	return service.NewEngagementService(service.EngagementDeps{
		Tx: s.tx, Users: s.users, Events: s.events, CheckIns: s.checkIns, Feedback: s.feedback, Badges: s.badges, Audit: audit,
	})
}

// liveEvent inserts a published event that is open for check-in now.
func (s *stack) liveEvent(t *testing.T, owner *domain.User) *domain.Event {
	t.Helper()
	start := time.Now().UTC()
	e, err := s.events.Create(context.Background(), &domain.Event{
		VenueID: s.venue(t).ID, Title: "Show", ScheduledStartAt: &start,
		PublishState: domain.Published, Status: domain.EventScheduled, CreatedBy: owner.ID, UpdatedBy: owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// failOn fails the audit write for one action, after earlier writes in the
// same transaction have already happened.
type failOn struct {
	repository.AuditRepository
	action string
}

var errAudit = errors.New("audit write failed")

func (f failOn) Create(ctx context.Context, e *domain.AuditEntry) error {
	if e.Action == f.action {
		return errAudit
	}
	return f.AuditRepository.Create(ctx, e)
}

func TestCheckInAndFeedbackUniqueConstraints(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	fan := s.user(t, "f@x.io", domain.RoleAttendee)
	ev := s.liveEvent(t, s.user(t, "a@x.io", domain.RoleAdmin))

	checkIn := &domain.CheckIn{UserID: fan.ID, EventID: ev.ID, CheckedInAt: time.Now()}
	if _, err := s.checkIns.Create(ctx, checkIn); err != nil {
		t.Fatal(err)
	}
	_, err := s.checkIns.Create(ctx, checkIn)
	wantCode(t, err, apperror.CodeConflict)

	fb := &domain.Feedback{UserID: fan.ID, EventID: ev.ID, Rating: 5}
	if _, err := s.feedback.Create(ctx, fb); err != nil {
		t.Fatal(err)
	}
	_, err = s.feedback.Create(ctx, fb)
	wantCode(t, err, apperror.CodeConflict)

	if _, err := s.badges.Award(ctx, fan.ID, domain.BadgeStreak3, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err = s.badges.Award(ctx, fan.ID, domain.BadgeStreak3, time.Now())
	wantCode(t, err, apperror.CodeConflict)
}

func TestCheckInCommitsOrRollsBackTogether(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	fan := s.user(t, "f@x.io", domain.RoleAttendee)
	ev := s.liveEvent(t, s.user(t, "a@x.io", domain.RoleAdmin))

	// badge.award is the last write, so everything else must be undone.
	_, err := s.engagement(failOn{s.audit, service.ActionBadgeAward}).CheckIn(ctx, actorOf(fan), ev.ID)
	if !errors.Is(err, errAudit) {
		t.Fatalf("want audit failure, got %v", err)
	}
	u, _ := s.users.GetByID(ctx, fan.ID)
	if u.Points != 0 || u.CurrentStreak != 0 || u.LastCheckInAt != nil {
		t.Fatalf("counters survived rollback: %+v", u)
	}
	if c, b, a := s.client.CheckIn.Query().CountX(ctx), s.client.UserBadge.Query().CountX(ctx), s.client.AuditLog.Query().CountX(ctx); c+b+a != 0 {
		t.Fatalf("rows survived rollback: %d check-ins, %d badges, %d audit", c, b, a)
	}

	res, err := s.engagement(s.audit).CheckIn(ctx, actorOf(fan), ev.ID)
	if err != nil || res.Points != 10 || len(res.NewBadges) != 1 {
		t.Fatalf("check-in: %v %+v", err, res)
	}
	u, _ = s.users.GetByID(ctx, fan.ID)
	if u.Points != 10 || u.CurrentStreak != 1 || u.LastCheckInAt == nil || !u.LastCheckInAt.Equal(res.CheckedInAt) {
		t.Fatalf("counters: %+v", u)
	}
}

// Parallel check-ins by one user must neither deadlock nor lose points.
func TestConcurrentCheckIns(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	fan := s.user(t, "f@x.io", domain.RoleAttendee)
	owner := s.user(t, "a@x.io", domain.RoleAdmin)
	svc := s.engagement(s.audit)

	const events, attempts = 10, 2
	errs := make(chan error, events*attempts)
	var wg sync.WaitGroup
	for range events {
		ev := s.liveEvent(t, owner)
		for range attempts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := svc.CheckIn(ctx, actorOf(fan), ev.ID)
				errs <- err
			}()
		}
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		if err == nil {
			ok++
		} else {
			wantCode(t, err, apperror.CodeConflict)
		}
	}
	p, err := svc.Progress(ctx, actorOf(fan))
	if err != nil {
		t.Fatal(err)
	}
	if ok != events || p.Points != events*service.PointsPerCheckIn || len(p.Badges) != 2 {
		t.Fatalf("%d succeeded, progress %+v", ok, p)
	}
}

func TestScopesAndStatsAgainstSQL(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	owner := s.user(t, "o@x.io", domain.RoleSuperAdmin)
	a, b := s.user(t, "a@x.io", domain.RoleAdmin), s.user(t, "b@x.io", domain.RoleAdmin)
	fan, fan2 := s.user(t, "f@x.io", domain.RoleAttendee), s.user(t, "f2@x.io", domain.RoleAttendee)
	partners := service.NewPartnerService(service.PartnerDeps{Tx: s.tx, Users: s.users, RefreshTokens: s.refresh, Audit: s.audit, Hasher: s.hasher})
	attendees := service.NewAttendeeAdminService(service.AttendeeAdminDeps{Tx: s.tx, Users: s.users, CheckIns: s.checkIns, RefreshTokens: s.refresh, Audit: s.audit})
	events, eng := s.eventService(), s.engagement(s.audit)

	p, err := partners.Create(ctx, actorOf(a), service.CreatePartnerInput{Name: "Club", Email: "p@x.io", Password: "integration-password"})
	if err != nil {
		t.Fatal(err)
	}
	ev, ev2 := s.liveEvent(t, a), s.liveEvent(t, a)
	s.liveEvent(t, b)
	assigned, err := events.AssignPartner(ctx, actorOf(a), ev.ID, &p.ID)
	if err != nil || assigned.PartnerID == nil || *assigned.PartnerID != p.ID || assigned.Version != 2 {
		t.Fatalf("assign: %v %+v", err, assigned)
	}

	for name, tt := range map[string]struct {
		actor                       *domain.User
		wantEvents, wantP, wantFans int
	}{"super": {owner, 3, 1, 2}, "a": {a, 2, 1, 2}, "b": {b, 1, 0, 0}} {
		if tt.actor == a { // check in once, before a's row is evaluated
			for _, f := range []*domain.User{fan, fan2} {
				if _, err := eng.CheckIn(ctx, actorOf(f), ev.ID); err != nil {
					t.Fatal(err)
				}
			}
			// A second event must not duplicate the attendee in the list.
			if _, err := eng.CheckIn(ctx, actorOf(fan), ev2.ID); err != nil {
				t.Fatal(err)
			}
		}
		el, err1 := events.List(ctx, actorOf(tt.actor), repository.EventFilter{})
		pl, err2 := partners.List(ctx, actorOf(tt.actor), repository.UserFilter{})
		fl, err3 := attendees.List(ctx, actorOf(tt.actor), repository.UserFilter{})
		if err := errors.Join(err1, err2, err3); err != nil {
			t.Fatal(err)
		}
		if el.Total != tt.wantEvents || pl.Total != tt.wantP || fl.Total != tt.wantFans || len(fl.Items) != tt.wantFans {
			t.Fatalf("%s sees %d events, %d partners, %d attendees; want %+v", name, el.Total, pl.Total, fl.Total, tt)
		}
	}
	_, err = attendees.Get(ctx, actorOf(b), fan.ID)
	wantCode(t, err, apperror.CodeNotFound)
	if _, err := attendees.Get(ctx, actorOf(a), fan.ID); err != nil {
		t.Fatal(err)
	}
	if l, err := events.List(ctx, actorOf(p), repository.EventFilter{}); err != nil || l.Total != 1 || l.Items[0].ID != ev.ID {
		t.Fatalf("partner list: %v %+v", err, l)
	}

	// The venue summary is joined on every read a partner or attendee makes.
	wantVenue := domain.VenueSummary{ID: ev.VenueID, Name: "V", City: "Pune", Timezone: "Asia/Kolkata"}
	pl, _ := events.List(ctx, actorOf(p), repository.EventFilter{})
	pe, err := events.Get(ctx, actorOf(p), ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]*domain.VenueSummary{"list": pl.Items[0].Venue, "get": pe.Venue} {
		if v == nil || *v != wantVenue {
			t.Fatalf("%s venue = %+v, want %+v", name, v, wantVenue)
		}
	}

	// Stats: NULL average first, then a rounded mean.
	st, err := eng.EventStats(ctx, actorOf(p), ev.ID)
	if err != nil || st.AttendanceCount != 2 || st.FeedbackCount != 0 || st.AverageRating != nil {
		t.Fatalf("stats without feedback: %v %+v", err, st)
	}
	// 1000 multi-byte characters: the limit is characters, not bytes.
	long := strings.Repeat("म", domain.MaxFeedbackComment)
	if _, err := eng.SubmitFeedback(ctx, actorOf(fan), ev.ID, service.FeedbackInput{Rating: 5, Comment: long}); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.SubmitFeedback(ctx, actorOf(fan2), ev.ID, service.FeedbackInput{Rating: 4}); err != nil {
		t.Fatal(err)
	}
	st, err = eng.EventStats(ctx, actorOf(p), ev.ID)
	if err != nil || st.FeedbackCount != 2 || st.AverageRating == nil || *st.AverageRating != 4.5 {
		t.Fatalf("stats: %v %+v", err, st)
	}
	fb, err := eng.ListEventFeedback(ctx, actorOf(p), ev.ID, domain.PageRequest{Sort: "-rating"})
	if err != nil || fb.Total != 2 || fb.Items[0].Rating != 5 || fb.Items[0].AttendeeName != "U" {
		t.Fatalf("feedback: %v %+v", err, fb)
	}
	h, err := eng.History(ctx, actorOf(fan), domain.PageRequest{})
	if err != nil || h.Total != 2 || h.Items[0].EventID != ev2.ID || h.Items[0].Title != "Show" ||
		h.Items[0].Venue == nil || h.Items[0].Venue.ID != ev2.VenueID || h.Items[0].Venue.City != "Pune" {
		t.Fatalf("history: %v %+v", err, h)
	}
}
