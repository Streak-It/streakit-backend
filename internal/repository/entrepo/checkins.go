package entrepo

import (
	"context"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/ent"
	"github.com/niteshs1/streakit-api/ent/checkin"
	"github.com/niteshs1/streakit-api/ent/event"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const checkInEntity = "Check-in"

type CheckInRepo struct{ base }

func NewCheckInRepo(c *ent.Client) *CheckInRepo { return &CheckInRepo{base{c}} }

var _ repository.CheckInRepository = (*CheckInRepo)(nil)

func toCheckIn(c *ent.CheckIn) *domain.CheckIn {
	out := &domain.CheckIn{ID: c.ID, UserID: c.UserID, EventID: c.EventID, CheckedInAt: c.CheckedInAt}
	if c.Edges.Event != nil {
		out.Event = toEvent(c.Edges.Event)
	}
	return out
}

func (r *CheckInRepo) Create(ctx context.Context, c *domain.CheckIn) (*domain.CheckIn, error) {
	row, err := r.db(ctx).CheckIn.Create().
		SetUserID(c.UserID).
		SetEventID(c.EventID).
		SetCheckedInAt(c.CheckedInAt.UTC()).
		Save(ctx)
	if err != nil {
		return nil, mapErr(err, checkInEntity, "Already checked in")
	}
	return toCheckIn(row), nil
}

func (r *CheckInRepo) GetByUserAndEvent(ctx context.Context, userID, eventID uuid.UUID) (*domain.CheckIn, error) {
	row, err := r.db(ctx).CheckIn.Query().Where(checkin.UserID(userID), checkin.EventID(eventID)).Only(ctx)
	if err != nil {
		return nil, mapErr(err, checkInEntity, "")
	}
	return toCheckIn(row), nil
}

func (r *CheckInRepo) CountByEvent(ctx context.Context, eventID uuid.UUID) (int, error) {
	n, err := r.db(ctx).CheckIn.Query().Where(checkin.EventID(eventID)).Count(ctx)
	return n, mapErr(err, checkInEntity, "")
}

func (r *CheckInRepo) CountByUser(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := r.db(ctx).CheckIn.Query().Where(checkin.UserID(userID)).Count(ctx)
	return n, mapErr(err, checkInEntity, "")
}

func (r *CheckInRepo) ListByUser(ctx context.Context, userID uuid.UUID, p domain.PageRequest) (domain.PageResult[domain.CheckIn], error) {
	q := r.db(ctx).CheckIn.Query().Where(checkin.UserID(userID))
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return domain.PageResult[domain.CheckIn]{}, mapErr(err, checkInEntity, "")
	}

	field, desc := p.SortField()
	rows, err := q.WithEvent(func(q *ent.EventQuery) { q.WithVenue(withVenueSummary) }).
		Order(order[checkin.OrderOption](field, desc)...).
		Offset(p.Offset()).Limit(p.PageSize).All(ctx)
	if err != nil {
		return domain.PageResult[domain.CheckIn]{}, mapErr(err, checkInEntity, "")
	}

	items := make([]domain.CheckIn, len(rows))
	for i, row := range rows {
		items[i] = *toCheckIn(row)
	}
	return domain.PageResult[domain.CheckIn]{Items: items, Page: p.Page, PageSize: p.PageSize, Total: total}, nil
}

func (r *CheckInRepo) AttendedEventsBy(ctx context.Context, userID, creatorID uuid.UUID) (bool, error) {
	ok, err := r.db(ctx).CheckIn.Query().
		Where(checkin.UserID(userID), checkin.HasEventWith(event.CreatedBy(creatorID))).
		Exist(ctx)
	return ok, mapErr(err, checkInEntity, "")
}
