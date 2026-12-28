package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

const attendeeEntity = "Attendee"

// AttendeeAdminService is the staff view of attendees. Super admins see
// everyone; admins only attendees who checked in to one of their events.
// Only super admins can block.
type AttendeeAdminService interface {
	List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error)
	Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
	Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
	Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error)
}

type AttendeeAdminDeps struct {
	Tx            repository.TxManager
	Users         repository.UserRepository
	CheckIns      repository.CheckInRepository
	RefreshTokens repository.RefreshTokenRepository
	Audit         repository.AuditRepository
	Clock         Clock
}

type attendeeAdminService struct {
	AttendeeAdminDeps
	status accountStatus
}

func NewAttendeeAdminService(d AttendeeAdminDeps) AttendeeAdminService {
	return &attendeeAdminService{
		AttendeeAdminDeps: d,
		status:            accountStatus{tx: d.Tx, users: d.Users, tokens: d.RefreshTokens, audit: auditor{d.Audit}, clock: clockOrDefault(d.Clock)},
	}
}

func (s *attendeeAdminService) List(ctx context.Context, actor domain.Actor, f repository.UserFilter) (domain.PageResult[domain.User], error) {
	if err := requireStaff(actor); err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	page, err := normalizePage(f.PageRequest, userSorts, "-created_at")
	if err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	f.PageRequest = page
	f.Roles = []domain.Role{domain.RoleAttendee}
	if !actor.IsSuperAdmin() {
		f.AttendedEventsBy = &actor.ID
	}
	res, err := s.Users.List(ctx, f)
	return toPage(res), err
}

func (s *attendeeAdminService) Get(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	if err := requireStaff(actor); err != nil {
		return nil, err
	}
	u, err := s.Users.GetByID(ctx, id)
	if err != nil {
		return nil, renameNotFound(err, attendeeEntity)
	}
	if err := isAttendee(u); err != nil {
		return nil, err
	}
	if !actor.IsSuperAdmin() {
		ok, err := s.CheckIns.AttendedEventsBy(ctx, id, actor.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, apperror.NotFound(attendeeEntity)
		}
	}
	return u, nil
}

func (s *attendeeAdminService) Block(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	if err := requireSuperAdmin(actor); err != nil {
		return nil, err
	}
	return s.status.set(ctx, actor, id, domain.UserBlocked, ActionAttendeeBlock, attendeeEntity, isAttendee)
}

func (s *attendeeAdminService) Unblock(ctx context.Context, actor domain.Actor, id uuid.UUID) (*domain.User, error) {
	if err := requireSuperAdmin(actor); err != nil {
		return nil, err
	}
	return s.status.set(ctx, actor, id, domain.UserActive, ActionAttendeeUnblock, attendeeEntity, isAttendee)
}

func isAttendee(u *domain.User) error {
	if u.Role != domain.RoleAttendee {
		return apperror.NotFound(attendeeEntity)
	}
	return nil
}
