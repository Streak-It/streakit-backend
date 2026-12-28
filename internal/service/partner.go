package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/auth"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const partnerEntity = "Partner"

type CreatePartnerInput struct {
	Name     string
	Email    string
	Password string
}

// PartnerService manages partner accounts. Super admins see every partner;
// admins only the ones they created (others are reported as not found).
type PartnerService interface {
	Create(ctx context.Context, actor domain.Actor, in CreatePartnerInput) (*domain.User, error)
	List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error)
	Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
	Update(ctx context.Context, actor domain.Actor, id uuid.UUID, in UpdateUserInput) (*domain.User, error)
	Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
	Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
}

type PartnerDeps struct {
	Tx            repository.TxManager
	Users         repository.UserRepository
	RefreshTokens repository.RefreshTokenRepository
	Audit         repository.AuditRepository
	Hasher        *auth.PasswordHasher
	Clock         Clock
}

type partnerService struct {
	PartnerDeps
	audit  auditor
	status accountStatus
}

func NewPartnerService(d PartnerDeps) PartnerService {
	a := auditor{d.Audit}
	return &partnerService{
		PartnerDeps: d,
		audit:       a,
		status:      accountStatus{tx: d.Tx, users: d.Users, tokens: d.RefreshTokens, audit: a, clock: clockOrDefault(d.Clock)},
	}
}

func (s *partnerService) Create(ctx context.Context, actor domain.Actor, in CreatePartnerInput) (*domain.User, error) {
	if err := requireStaff(actor); err != nil {
		return nil, err
	}
	name, email, errs := validateNewAccount(in.Name, in.Email, in.Password)
	if err := errs.err(); err != nil {
		return nil, err
	}
	hash, err := s.Hasher.Hash(in.Password)
	if err != nil {
		return nil, err
	}

	var created *domain.User
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		created, err = s.Users.Create(ctx, &domain.User{
			Name:         name,
			Email:        email,
			PasswordHash: hash,
			Role:         domain.RolePartner,
			Status:       domain.UserActive,
			CreatedBy:    &actor.ID,
		})
		if err != nil {
			return err
		}
		return s.audit.record(ctx, &actor.ID, ActionPartnerCreate, domain.EntityUser, created.ID, nil, userSnapshot(created))
	})
	return created, err
}

func (s *partnerService) List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error) {
	if err := requireStaff(actor); err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	page, err := normalizePage(f.PageRequest, userSorts, "-created_at")
	if err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	f.PageRequest = page
	f.Roles = []domain.Role{domain.RolePartner}
	if !actor.IsSuperAdmin() {
		f.CreatedBy = &actor.ID
	}
	res, err := s.Users.List(ctx, f)
	return toPage(res), err
}

func (s *partnerService) Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	u, err := s.Users.GetByID(ctx, id)
	if err != nil {
		return nil, renameNotFound(err, partnerEntity)
	}
	if err := partnerVisibleToStaff(actor, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *partnerService) Update(ctx context.Context, actor domain.Actor, id uuid.UUID, in UpdateUserInput) (*domain.User, error) {
	upd, err := profileUpdate(in)
	if err != nil {
		return nil, err
	}

	var updated *domain.User
	err = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		cur, err := s.Users.LockByID(ctx, id)
		if err != nil {
			return renameNotFound(err, partnerEntity)
		}
		if err := partnerVisibleToStaff(actor, cur); err != nil {
			return err
		}
		if profileUnchanged(cur, upd) {
			updated = cur
			return nil
		}
		if updated, err = s.Users.Update(ctx, id, upd); err != nil {
			return err
		}
		return s.audit.record(ctx, &actor.ID, ActionPartnerUpdate, domain.EntityUser, id, userSnapshot(cur), userSnapshot(updated))
	})
	return updated, err
}

func (s *partnerService) Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	return s.status.set(ctx, actor, id, domain.UserBlocked, ActionPartnerBlock, partnerEntity, visibleTo(actor))
}

func (s *partnerService) Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	return s.status.set(ctx, actor, id, domain.UserActive, ActionPartnerUnblock, partnerEntity, visibleTo(actor))
}

func visibleTo(actor domain.Actor) func(*domain.User) error {
	return func(u *domain.User) error { return partnerVisibleToStaff(actor, u) }
}
