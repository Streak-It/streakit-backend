package service

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const (
	PointsPerCheckIn = 10

	// Check-in window defaults, used when the event has no explicit times.
	checkInOpensBefore = 2 * time.Hour
	checkInClosesAfter = 8 * time.Hour

	// A streak survives a gap of up to this many UTC calendar days.
	streakMaxGapDays = 30
)

type FeedbackInput struct {
	Rating  int
	Comment string
}

// EngagementService covers what happens around an event: check-ins,
// points, streaks, badges, ratings and the stats built from them.
type EngagementService interface {
	CheckIn(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.CheckInResult, error)
	SubmitFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, in FeedbackInput) (*domain.Feedback, error)
	EventStats(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.EventStats, error)
	ListEventFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, page domain.PageRequest) (domain.PageResult[domain.FeedbackView], error)
	History(ctx context.Context, actor domain.Actor, page domain.PageRequest) (domain.PageResult[domain.AttendanceHistoryItem], error)
	Progress(ctx context.Context, actor domain.Actor) (*domain.Progress, error)
	ShareBadge(ctx context.Context, actor domain.Actor, code domain.BadgeCode) (*domain.BadgeShare, error)
}

type EngagementDeps struct {
	Tx       repository.TxManager
	Users    repository.UserRepository
	Events   repository.EventRepository
	CheckIns repository.CheckInRepository
	Feedback repository.FeedbackRepository
	Badges   repository.BadgeRepository
	Audit    repository.AuditRepository
	Clock    Clock
}

type engagementService struct {
	EngagementDeps
	audit auditor
}

func NewEngagementService(d EngagementDeps) EngagementService {
	d.Clock = clockOrDefault(d.Clock)
	return &engagementService{EngagementDeps: d, audit: auditor{d.Audit}}
}

// ---- Rules ----

// nextStreak returns the streak after a check-in at now. Days are UTC
// calendar days: same day keeps the streak, a gap of 1-30 days extends it,
// anything longer restarts it at 1.
func nextStreak(current int, last *time.Time, now time.Time) int {
	if last == nil {
		return 1
	}
	lastDay := last.UTC().Truncate(24 * time.Hour)
	nowDay := now.UTC().Truncate(24 * time.Hour)
	days := int(nowDay.Sub(lastDay).Hours() / 24)
	switch {
	case days <= 0:
		return max(current, 1)
	case days <= streakMaxGapDays:
		return current + 1
	default:
		return 1
	}
}

// checkInWindow returns when check-in opens and closes (both inclusive).
// start is the event's scheduled start.
func checkInWindow(e *domain.Event, start time.Time) (opens, closes time.Time) {
	opens, closes = start.Add(-checkInOpensBefore), start.Add(checkInClosesAfter)
	if e.DoorsOpenAt != nil {
		opens = *e.DoorsOpenAt
	}
	if e.ExpectedEndAt != nil {
		closes = *e.ExpectedEndAt
	}
	return opens, closes
}

func requireCheckInOpen(e *domain.Event, now time.Time) error {
	if e.Status != domain.EventScheduled {
		return apperror.Conflict("Cannot check in to an event that is " + string(e.Status))
	}
	closed := apperror.Conflict("Check-in is not open for this event")
	if e.ScheduledStartAt == nil {
		return closed
	}
	opens, closes := checkInWindow(e, *e.ScheduledStartAt)
	if now.Before(opens) || now.After(closes) {
		return closed
	}
	return nil
}

// checkInBadges lists the badges a user qualifies for after a check-in.
func checkInBadges(streak, totalCheckIns int) []domain.BadgeCode {
	codes := []domain.BadgeCode{domain.BadgeFirstCheckin}
	if streak >= 3 {
		codes = append(codes, domain.BadgeStreak3)
	}
	if streak >= 7 {
		codes = append(codes, domain.BadgeStreak7)
	}
	if totalCheckIns >= 10 {
		codes = append(codes, domain.BadgeEvents10)
	}
	return codes
}

// ---- Attendee actions ----

// CheckIn stores the check-in, points, streak, badges and audit rows in one
// transaction: either all of them happen or none do.
func (s *engagementService) CheckIn(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.CheckInResult, error) {
	if err := requireAttendee(actor); err != nil {
		return nil, err
	}

	var result *domain.CheckInResult
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		now := s.now()
		event, err := s.visibleEvent(ctx, actor, eventID)
		if err != nil {
			return err
		}
		if err := requireCheckInOpen(event, now); err != nil {
			return err
		}

		// Lock the attendee before inserting. The insert's foreign key takes
		// a shared lock on this row, so locking afterwards could deadlock two
		// parallel check-ins by the same user.
		user, err := s.Users.LockByID(ctx, actor.ID)
		if err != nil {
			return err
		}
		checkIn, err := s.CheckIns.Create(ctx, &domain.CheckIn{UserID: actor.ID, EventID: eventID, CheckedInAt: now})
		if err != nil {
			return err
		}

		points := user.Points + PointsPerCheckIn
		streak := nextStreak(user.CurrentStreak, user.LastCheckInAt, now)
		longest := max(user.LongestStreak, streak)
		if _, err := s.Users.UpdateEngagement(ctx, actor.ID, points, streak, longest, now); err != nil {
			return err
		}

		if err := s.audit.record(ctx, &actor.ID, ActionCheckInCreate, domain.EntityCheckIn, checkIn.ID, nil, map[string]any{
			"event_id":       eventID.String(),
			"checked_in_at":  timeValue(&now),
			"points":         points,
			"current_streak": streak,
		}); err != nil {
			return err
		}

		total, err := s.CheckIns.CountByUser(ctx, actor.ID)
		if err != nil {
			return err
		}
		newBadges, err := s.awardMissing(ctx, actor, checkInBadges(streak, total), now)
		if err != nil {
			return err
		}

		result = &domain.CheckInResult{
			EventID: eventID, CheckedInAt: now,
			Points: points, CurrentStreak: streak, LongestStreak: longest,
			NewBadges: newBadges,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *engagementService) SubmitFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, in FeedbackInput) (*domain.Feedback, error) {
	if err := requireAttendee(actor); err != nil {
		return nil, err
	}
	comment := strings.TrimSpace(in.Comment)
	var errs fieldErrors
	if in.Rating < domain.MinRating || in.Rating > domain.MaxRating {
		errs.addf("rating", "must be between %d and %d", domain.MinRating, domain.MaxRating)
	}
	if utf8.RuneCountInString(comment) > domain.MaxFeedbackComment {
		errs.addf("comment", "must be at most %d characters", domain.MaxFeedbackComment)
	}
	if err := errs.err(); err != nil {
		return nil, err
	}

	var created *domain.Feedback
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.visibleEvent(ctx, actor, eventID); err != nil {
			return err
		}
		// Serialises badge awards for this attendee; see CheckIn.
		if _, err := s.Users.LockByID(ctx, actor.ID); err != nil {
			return err
		}
		if _, err := s.CheckIns.GetByUserAndEvent(ctx, actor.ID, eventID); err != nil {
			if apperror.HasCode(err, apperror.CodeNotFound) {
				return apperror.Conflict("Check in before leaving feedback")
			}
			return err
		}

		var err error
		created, err = s.Feedback.Create(ctx, &domain.Feedback{UserID: actor.ID, EventID: eventID, Rating: in.Rating, Comment: comment})
		if err != nil {
			return err
		}
		// The comment stays out of the audit log: that log is visible to every
		// admin, while feedback is limited to the event's own staff.
		if err := s.audit.record(ctx, &actor.ID, ActionFeedbackCreate, domain.EntityFeedback, created.ID, nil, map[string]any{
			"event_id": eventID.String(),
			"rating":   in.Rating,
		}); err != nil {
			return err
		}
		_, err = s.awardMissing(ctx, actor, []domain.BadgeCode{domain.BadgeFirstFeedback}, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// awardMissing awards the badges in codes the user does not hold yet and
// returns the new ones. The caller must hold the user's row lock: awarding
// a held badge would violate a unique key and abort the transaction.
func (s *engagementService) awardMissing(ctx context.Context, actor domain.Actor, codes []domain.BadgeCode, now time.Time) ([]domain.BadgeCode, error) {
	held, err := s.Badges.ListByUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	has := make(map[domain.BadgeCode]bool, len(held))
	for _, b := range held {
		has[b.Code] = true
	}

	awarded := []domain.BadgeCode{}
	for _, code := range codes {
		if has[code] {
			continue
		}
		badge, err := s.Badges.Award(ctx, actor.ID, code, now)
		if err != nil {
			return nil, err
		}
		if err := s.audit.record(ctx, &actor.ID, ActionBadgeAward, domain.EntityBadge, badge.ID, nil, map[string]any{
			"badge_code": string(code),
		}); err != nil {
			return nil, err
		}
		awarded = append(awarded, code)
	}
	return awarded, nil
}

// ---- Attendee reads ----

func (s *engagementService) History(ctx context.Context, actor domain.Actor, page domain.PageRequest) (domain.PageResult[domain.AttendanceHistoryItem], error) {
	var out domain.PageResult[domain.AttendanceHistoryItem]
	if err := requireAttendee(actor); err != nil {
		return out, err
	}
	page, err := normalizePage(page, []string{"checked_in_at"}, "-checked_in_at")
	if err != nil {
		return out, err
	}
	res, err := s.CheckIns.ListByUser(ctx, actor.ID, page)
	if err != nil {
		return out, err
	}
	return mapItems(res, func(c domain.CheckIn) domain.AttendanceHistoryItem {
		item := domain.AttendanceHistoryItem{EventID: c.EventID, CheckedInAt: c.CheckedInAt}
		if c.Event != nil {
			item.Title = c.Event.Title
			item.VenueID = c.Event.VenueID
			item.Venue = c.Event.Venue
			item.ScheduledStartAt = c.Event.ScheduledStartAt
			item.Status = c.Event.Status
		}
		return item
	}), nil
}

func (s *engagementService) Progress(ctx context.Context, actor domain.Actor) (*domain.Progress, error) {
	if err := requireAttendee(actor); err != nil {
		return nil, err
	}
	u, err := s.Users.GetByID(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	held, err := s.Badges.ListByUser(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	badges := make([]domain.EarnedBadge, len(held))
	for i, b := range held {
		badges[i] = domain.EarnedBadge{Badge: domain.BadgeCatalog[b.Code], AwardedAt: b.AwardedAt}
	}
	return &domain.Progress{Points: u.Points, CurrentStreak: u.CurrentStreak, LongestStreak: u.LongestStreak, Badges: badges}, nil
}

func (s *engagementService) ShareBadge(ctx context.Context, actor domain.Actor, code domain.BadgeCode) (*domain.BadgeShare, error) {
	if err := requireAttendee(actor); err != nil {
		return nil, err
	}
	if !code.Valid() {
		return nil, apperror.Field("code", "is not a known badge")
	}
	if _, err := s.Badges.Get(ctx, actor.ID, code); err != nil {
		return nil, err
	}
	return ptr(domain.BadgeCatalog[code].Share()), nil
}

// ---- Staff and partner reads ----

func (s *engagementService) EventStats(ctx context.Context, actor domain.Actor, eventID uuid.UUID) (*domain.EventStats, error) {
	if err := requireStaffOrPartner(actor); err != nil {
		return nil, err
	}
	if _, err := s.visibleEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	attendance, err := s.CheckIns.CountByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	count, avg, err := s.Feedback.StatsByEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if avg != nil {
		avg = ptr(math.Round(*avg*100) / 100)
	}
	return &domain.EventStats{AttendanceCount: attendance, FeedbackCount: count, AverageRating: avg}, nil
}

func (s *engagementService) ListEventFeedback(ctx context.Context, actor domain.Actor, eventID uuid.UUID, page domain.PageRequest) (domain.PageResult[domain.FeedbackView], error) {
	var out domain.PageResult[domain.FeedbackView]
	if err := requireStaffOrPartner(actor); err != nil {
		return out, err
	}
	page, err := normalizePage(page, []string{"created_at", "rating"}, "-created_at")
	if err != nil {
		return out, err
	}
	if _, err := s.visibleEvent(ctx, actor, eventID); err != nil {
		return out, err
	}
	res, err := s.Feedback.ListByEvent(ctx, eventID, page)
	if err != nil {
		return out, err
	}
	return mapItems(res, func(f domain.Feedback) domain.FeedbackView {
		return domain.FeedbackView{AttendeeName: f.AttendeeName, Rating: f.Rating, Comment: f.Comment, CreatedAt: f.CreatedAt}
	}), nil
}

// ---- Helpers ----

func (s *engagementService) visibleEvent(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.Event, error) {
	e, err := s.Events.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := eventVisible(actor, e); err != nil {
		return nil, err
	}
	return e, nil
}

// now is truncated to Postgres precision so the time we return equals the
// time we store.
func (s *engagementService) now() time.Time { return s.Clock().UTC().Truncate(time.Microsecond) }

func mapItems[T, R any](p domain.PageResult[T], fn func(T) R) domain.PageResult[R] {
	items := make([]R, len(p.Items))
	for i, it := range p.Items {
		items[i] = fn(it)
	}
	return domain.PageResult[R]{Items: items, Page: p.Page, PageSize: p.PageSize, Total: p.Total}
}
