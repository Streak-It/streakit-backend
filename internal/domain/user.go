// Package domain holds the core business types returned by services.
// It has no dependency on Ent, HTTP or any framework.
package domain

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleSuperAdmin Role = "super_admin"
	RoleAdmin      Role = "admin"
	RolePartner    Role = "partner"
	RoleAttendee   Role = "attendee"
)

func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleAdmin, RolePartner, RoleAttendee:
		return true
	}
	return false
}

// IsStaff reports whether the role belongs to the StreakIt team.
func (r Role) IsStaff() bool { return r == RoleSuperAdmin || r == RoleAdmin }

type UserStatus string

const (
	UserActive  UserStatus = "active"
	UserBlocked UserStatus = "blocked"
)

type User struct {
	ID           uuid.UUID
	Name         string
	Email        string
	PasswordHash string // never serialised or audited
	Role         Role
	Status       UserStatus
	LastLoginAt  *time.Time
	// CreatedBy is the staff member who created a partner; nil otherwise.
	CreatedBy *uuid.UUID
	// Engagement counters, only used by attendees.
	Points        int
	CurrentStreak int
	LongestStreak int
	LastCheckInAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (u *User) IsActive() bool { return u.Status == UserActive }

// Actor is the authenticated caller performing an action.
type Actor struct {
	ID   uuid.UUID
	Role Role
}

func (a Actor) IsSuperAdmin() bool { return a.Role == RoleSuperAdmin }
func (a Actor) IsAdmin() bool      { return a.Role == RoleAdmin }
func (a Actor) IsStaff() bool      { return a.Role.IsStaff() }

// RefreshToken is a stored (hashed) refresh session.
type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}
