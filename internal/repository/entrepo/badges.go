package entrepo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/ent"
	"github.com/niteshs1/streakit-api/ent/userbadge"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const badgeEntity = "Badge"

type BadgeRepo struct{ base }

func NewBadgeRepo(c *ent.Client) *BadgeRepo { return &BadgeRepo{base{c}} }

var _ repository.BadgeRepository = (*BadgeRepo)(nil)

func toBadge(b *ent.UserBadge) *domain.UserBadge {
	return &domain.UserBadge{ID: b.ID, UserID: b.UserID, Code: domain.BadgeCode(b.BadgeCode), AwardedAt: b.AwardedAt}
}

func (r *BadgeRepo) Award(ctx context.Context, userID uuid.UUID, code domain.BadgeCode, at time.Time) (*domain.UserBadge, error) {
	row, err := r.db(ctx).UserBadge.Create().
		SetUserID(userID).
		SetBadgeCode(userbadge.BadgeCode(code)).
		SetAwardedAt(at.UTC()).
		Save(ctx)
	if err != nil {
		return nil, mapErr(err, badgeEntity, "Badge already awarded")
	}
	return toBadge(row), nil
}

func (r *BadgeRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.UserBadge, error) {
	rows, err := r.db(ctx).UserBadge.Query().
		Where(userbadge.UserID(userID)).
		Order(userbadge.ByAwardedAt(), userbadge.ByID()).
		All(ctx)
	if err != nil {
		return nil, mapErr(err, badgeEntity, "")
	}
	out := make([]domain.UserBadge, len(rows))
	for i, row := range rows {
		out[i] = *toBadge(row)
	}
	return out, nil
}

func (r *BadgeRepo) Get(ctx context.Context, userID uuid.UUID, code domain.BadgeCode) (*domain.UserBadge, error) {
	row, err := r.db(ctx).UserBadge.Query().
		Where(userbadge.UserID(userID), userbadge.BadgeCodeEQ(userbadge.BadgeCode(code))).
		Only(ctx)
	if err != nil {
		return nil, mapErr(err, badgeEntity, "")
	}
	return toBadge(row), nil
}
