package memrepo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
)

// attendedEventsBy reports whether userID checked in to an event created
// by creatorID (caller holds lock).
func (s *Store) attendedEventsBy(userID, creatorID uuid.UUID) bool {
	for _, c := range s.checkIns {
		if e := s.events[c.EventID]; c.UserID == userID && e != nil && e.CreatedBy == creatorID {
			return true
		}
	}
	return false
}

// ---- Check-ins ----

type CheckInRepo struct{ s *Store }

func (r *CheckInRepo) Create(_ context.Context, c *domain.CheckIn) (*domain.CheckIn, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, x := range r.s.checkIns {
		if x.UserID == c.UserID && x.EventID == c.EventID {
			return nil, apperror.Conflict("Already checked in")
		}
	}
	row := *c
	row.ID, row.Event = uuid.New(), nil
	r.s.checkIns[row.ID] = &row
	out := row
	return &out, nil
}

func (r *CheckInRepo) GetByUserAndEvent(_ context.Context, userID, eventID uuid.UUID) (*domain.CheckIn, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, c := range r.s.checkIns {
		if c.UserID == userID && c.EventID == eventID {
			out := *c
			return &out, nil
		}
	}
	return nil, apperror.NotFound("Check-in")
}

func (r *CheckInRepo) count(match func(*domain.CheckIn) bool) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n := 0
	for _, c := range r.s.checkIns {
		if match(c) {
			n++
		}
	}
	return n, nil
}

func (r *CheckInRepo) CountByEvent(_ context.Context, eventID uuid.UUID) (int, error) {
	return r.count(func(c *domain.CheckIn) bool { return c.EventID == eventID })
}

func (r *CheckInRepo) CountByUser(_ context.Context, userID uuid.UUID) (int, error) {
	return r.count(func(c *domain.CheckIn) bool { return c.UserID == userID })
}

func (r *CheckInRepo) ListByUser(_ context.Context, userID uuid.UUID, p domain.PageRequest) (domain.PageResult[domain.CheckIn], error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var items []domain.CheckIn
	for _, c := range r.s.checkIns {
		if c.UserID == userID {
			row := *c
			if e, ok := r.s.events[c.EventID]; ok {
				ec := *e
				row.Event = &ec
			}
			items = append(items, row)
		}
	}
	_, desc := p.SortField()
	sortByCreated(items, func(c domain.CheckIn) time.Time { return c.CheckedInAt }, desc)
	return page(items, p), nil
}

func (r *CheckInRepo) AttendedEventsBy(_ context.Context, userID, creatorID uuid.UUID) (bool, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return r.s.attendedEventsBy(userID, creatorID), nil
}

// ---- Feedback ----

type FeedbackRepo struct{ s *Store }

func (r *FeedbackRepo) Create(_ context.Context, f *domain.Feedback) (*domain.Feedback, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, x := range r.s.feedback {
		if x.UserID == f.UserID && x.EventID == f.EventID {
			return nil, apperror.Conflict("You already left feedback for this event")
		}
	}
	row := *f
	row.ID, row.CreatedAt = uuid.New(), r.s.now()
	r.s.feedback[row.ID] = &row
	out := row
	return &out, nil
}

func (r *FeedbackRepo) GetByUserAndEvent(_ context.Context, userID, eventID uuid.UUID) (*domain.Feedback, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, f := range r.s.feedback {
		if f.UserID == userID && f.EventID == eventID {
			out := *f
			return &out, nil
		}
	}
	return nil, apperror.NotFound("Feedback")
}

func (r *FeedbackRepo) ListByEvent(_ context.Context, eventID uuid.UUID, p domain.PageRequest) (domain.PageResult[domain.Feedback], error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var items []domain.Feedback
	for _, f := range r.s.feedback {
		if f.EventID == eventID {
			row := *f
			if u, ok := r.s.users[f.UserID]; ok {
				row.AttendeeName = u.Name
			}
			items = append(items, row)
		}
	}
	_, desc := p.SortField()
	sortByCreated(items, func(f domain.Feedback) time.Time { return f.CreatedAt }, desc)
	return page(items, p), nil
}

func (r *FeedbackRepo) StatsByEvent(_ context.Context, eventID uuid.UUID) (int, *float64, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	count, sum := 0, 0
	for _, f := range r.s.feedback {
		if f.EventID == eventID {
			count++
			sum += f.Rating
		}
	}
	if count == 0 {
		return 0, nil, nil
	}
	avg := float64(sum) / float64(count)
	return count, &avg, nil
}

// ---- Badges ----

type BadgeRepo struct{ s *Store }

func (r *BadgeRepo) Award(_ context.Context, userID uuid.UUID, code domain.BadgeCode, at time.Time) (*domain.UserBadge, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, b := range r.s.badges {
		if b.UserID == userID && b.Code == code {
			return nil, apperror.Conflict("Badge already awarded")
		}
	}
	row := domain.UserBadge{ID: uuid.New(), UserID: userID, Code: code, AwardedAt: at}
	r.s.badges[row.ID] = &row
	out := row
	return &out, nil
}

func (r *BadgeRepo) ListByUser(_ context.Context, userID uuid.UUID) ([]domain.UserBadge, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	items := []domain.UserBadge{}
	for _, b := range r.s.badges {
		if b.UserID == userID {
			items = append(items, *b)
		}
	}
	sortByCreated(items, func(b domain.UserBadge) time.Time { return b.AwardedAt }, false)
	return items, nil
}

func (r *BadgeRepo) Get(_ context.Context, userID uuid.UUID, code domain.BadgeCode) (*domain.UserBadge, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, b := range r.s.badges {
		if b.UserID == userID && b.Code == code {
			out := *b
			return &out, nil
		}
	}
	return nil, apperror.NotFound("Badge")
}
