package entrepo

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/ent"
	"github.com/niteshs1/streakit-api/ent/feedback"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const feedbackEntity = "Feedback"

type FeedbackRepo struct{ base }

func NewFeedbackRepo(c *ent.Client) *FeedbackRepo { return &FeedbackRepo{base{c}} }

var _ repository.FeedbackRepository = (*FeedbackRepo)(nil)

func toFeedback(f *ent.Feedback) *domain.Feedback {
	out := &domain.Feedback{
		ID: f.ID, UserID: f.UserID, EventID: f.EventID,
		Rating: f.Rating, Comment: f.Comment, CreatedAt: f.CreatedAt,
	}
	if f.Edges.User != nil {
		out.AttendeeName = f.Edges.User.Name
	}
	return out
}

func (r *FeedbackRepo) Create(ctx context.Context, f *domain.Feedback) (*domain.Feedback, error) {
	row, err := r.db(ctx).Feedback.Create().
		SetUserID(f.UserID).
		SetEventID(f.EventID).
		SetRating(f.Rating).
		SetComment(f.Comment).
		Save(ctx)
	if err != nil {
		return nil, mapErr(err, feedbackEntity, "You already left feedback for this event")
	}
	return toFeedback(row), nil
}

func (r *FeedbackRepo) GetByUserAndEvent(ctx context.Context, userID, eventID uuid.UUID) (*domain.Feedback, error) {
	row, err := r.db(ctx).Feedback.Query().Where(feedback.UserID(userID), feedback.EventID(eventID)).Only(ctx)
	if err != nil {
		return nil, mapErr(err, feedbackEntity, "")
	}
	return toFeedback(row), nil
}

func (r *FeedbackRepo) ListByEvent(ctx context.Context, eventID uuid.UUID, p domain.PageRequest) (domain.PageResult[domain.Feedback], error) {
	q := r.db(ctx).Feedback.Query().Where(feedback.EventID(eventID))
	total, err := q.Clone().Count(ctx)
	if err != nil {
		return domain.PageResult[domain.Feedback]{}, mapErr(err, feedbackEntity, "")
	}

	field, desc := p.SortField()
	rows, err := q.WithUser().Order(order[feedback.OrderOption](field, desc)...).
		Offset(p.Offset()).Limit(p.PageSize).All(ctx)
	if err != nil {
		return domain.PageResult[domain.Feedback]{}, mapErr(err, feedbackEntity, "")
	}

	items := make([]domain.Feedback, len(rows))
	for i, row := range rows {
		items[i] = *toFeedback(row)
	}
	return domain.PageResult[domain.Feedback]{Items: items, Page: p.Page, PageSize: p.PageSize, Total: total}, nil
}

func (r *FeedbackRepo) StatsByEvent(ctx context.Context, eventID uuid.UUID) (int, *float64, error) {
	var rows []struct {
		Count int             `sql:"count"`
		Avg   sql.NullFloat64 `sql:"avg"` // NULL when there are no rows
	}
	err := r.db(ctx).Feedback.Query().
		Where(feedback.EventID(eventID)).
		Aggregate(ent.As(ent.Count(), "count"), ent.As(ent.Mean(feedback.FieldRating), "avg")).
		Scan(ctx, &rows)
	if err != nil {
		return 0, nil, mapErr(err, feedbackEntity, "")
	}
	if len(rows) == 0 || !rows[0].Avg.Valid {
		return 0, nil, nil
	}
	return rows[0].Count, &rows[0].Avg.Float64, nil
}
