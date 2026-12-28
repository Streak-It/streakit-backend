// Package service implements business rules. Services depend only on
// repository interfaces and domain types, never on Ent or HTTP.
package service

import (
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

// Clock returns the current time; injectable for tests.
type Clock func() time.Time

func systemClock() time.Time { return time.Now().UTC() }

func clockOrDefault(c Clock) Clock {
	if c == nil {
		return systemClock
	}
	return c
}

// Limiter is a rate limiter keyed by an arbitrary string.
type Limiter interface {
	Allow(key string) bool
}

func requireSuperAdmin(a domain.Actor) error {
	if !a.IsSuperAdmin() {
		return apperror.Forbidden("Only a super admin can perform this action")
	}
	return nil
}

func requireStaff(a domain.Actor) error {
	if !a.IsStaff() {
		return apperror.Forbidden("")
	}
	return nil
}

func requireAttendee(a domain.Actor) error {
	if a.Role != domain.RoleAttendee {
		return apperror.Forbidden("")
	}
	return nil
}

func requireStaffOrPartner(a domain.Actor) error {
	if !a.IsStaff() && a.Role != domain.RolePartner {
		return apperror.Forbidden("")
	}
	return nil
}

// ---- Scope: who may see which row ----
//
// Out-of-scope rows are reported as not_found, never forbidden, so callers
// cannot probe which IDs exist.

// eventVisibleToStaff allows super admins everything and admins their own.
func eventVisibleToStaff(actor domain.Actor, e *domain.Event) error {
	if actor.IsSuperAdmin() || (actor.IsAdmin() && e.CreatedBy == actor.ID) {
		return nil
	}
	return apperror.NotFound("Event")
}

// eventVisible is the read rule for every role. Keep it in step with
// scopeEvents, which applies the same rule to lists.
func eventVisible(actor domain.Actor, e *domain.Event) error {
	switch actor.Role {
	case domain.RolePartner:
		if e.PartnerID != nil && *e.PartnerID == actor.ID {
			return nil
		}
	case domain.RoleAttendee:
		if e.PublishState == domain.Published {
			return nil
		}
	default:
		return eventVisibleToStaff(actor, e)
	}
	return apperror.NotFound("Event")
}

// scopeEvents narrows a list filter to the events the actor may read.
func scopeEvents(actor domain.Actor, f *repository.EventFilter) error {
	switch actor.Role {
	case domain.RoleSuperAdmin:
	case domain.RoleAdmin:
		f.CreatedBy = &actor.ID
	case domain.RolePartner:
		f.PartnerID = &actor.ID
	case domain.RoleAttendee:
		f.PublishState = ptr(domain.Published)
	default:
		return apperror.Forbidden("")
	}
	return nil
}

// partnerVisibleToStaff allows super admins every partner and admins the
// partners they created. Non-partner accounts are never visible.
func partnerVisibleToStaff(actor domain.Actor, u *domain.User) error {
	if u.Role == domain.RolePartner &&
		(actor.IsSuperAdmin() || (actor.IsAdmin() && u.CreatedBy != nil && *u.CreatedBy == actor.ID)) {
		return nil
	}
	return apperror.NotFound(partnerEntity)
}

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func validateEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" {
		return apperror.Field("email", "must be a valid email address")
	}
	return nil
}

// requiredText trims s and returns a field error if empty.
func requiredText(field, s string) (string, *apperror.FieldError) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", &apperror.FieldError{Field: field, Message: "required"}
	}
	return s, nil
}

// fieldErrors collects field errors and returns a validation error if any.
type fieldErrors []apperror.FieldError

func (f *fieldErrors) add(fe *apperror.FieldError) {
	if fe != nil {
		*f = append(*f, *fe)
	}
}

func (f *fieldErrors) addf(field, msg string, args ...any) {
	*f = append(*f, apperror.FieldError{Field: field, Message: fmt.Sprintf(msg, args...)})
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return apperror.Validation("Validation failed", f...)
}

// normalizePage applies paging defaults and checks the sort key against an
// allow-list (which also keeps raw input out of ORDER BY).
func normalizePage(p domain.PageRequest, allowed []string, defaultSort string) (domain.PageRequest, error) {
	p = p.Normalize()
	if p.Sort == "" {
		p.Sort = defaultSort
	}
	field, _ := p.SortField()
	if !slices.Contains(allowed, field) {
		return p, apperror.Field("sort", "must be one of: "+strings.Join(allowed, ", ")+" (prefix with - for descending)")
	}
	return p, nil
}

func ptr[T any](v T) *T { return &v }

// toPage converts a repository page into a domain page (identity helper
// that keeps service signatures uniform).
func toPage[T any](r domain.PageResult[T]) domain.PageResult[T] {
	if r.Items == nil {
		r.Items = []T{}
	}
	return r
}
