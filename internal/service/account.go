package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/auth"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
)

// Rules shared by every kind of account: staff, partner and attendee.

// validateNewAccount normalises name and email and checks the password
// policy. Extra field errors can be added by the caller before err().
func validateNewAccount(name, email, password string) (cleanName, cleanEmail string, errs fieldErrors) {
	cleanName, fe := requiredText("name", name)
	errs.add(fe)
	cleanEmail = normalizeEmail(email)
	if cleanEmail == "" {
		errs.addf("email", "required")
	} else if validateEmail(cleanEmail) != nil {
		errs.addf("email", "must be a valid email address")
	}
	if err := auth.ValidatePassword(password); err != nil {
		errs.addf("password", "%s", err.Error())
	}
	return cleanName, cleanEmail, errs
}

// profileUpdate validates a name/email edit.
func profileUpdate(in UpdateUserInput) (repository.UserUpdate, error) {
	var (
		errs fieldErrors
		upd  repository.UserUpdate
	)
	if in.Name != nil {
		name, fe := requiredText("name", *in.Name)
		errs.add(fe)
		upd.Name = &name
	}
	if in.Email != nil {
		email := normalizeEmail(*in.Email)
		if validateEmail(email) != nil {
			errs.addf("email", "must be a valid email address")
		}
		upd.Email = &email
	}
	return upd, errs.err()
}

// profileUnchanged reports whether upd would not change u.
func profileUnchanged(u *domain.User, upd repository.UserUpdate) bool {
	return (upd.Name == nil || *upd.Name == u.Name) && (upd.Email == nil || *upd.Email == u.Email)
}

// accountStatus blocks and unblocks non-staff accounts.
type accountStatus struct {
	tx     repository.TxManager
	users  repository.UserRepository
	tokens repository.RefreshTokenRepository
	audit  auditor
	clock  Clock
}

// set moves an account to status. inScope runs on the locked row and must
// return not_found for accounts the actor may not see. Blocking also
// revokes every refresh token of the account.
func (a accountStatus) set(ctx context.Context, actor domain.Actor, id uuid.UUID, status domain.UserStatus, action, entity string, inScope func(*domain.User) error) (*domain.User, error) {
	var updated *domain.User
	err := a.tx.WithinTx(ctx, func(ctx context.Context) error {
		cur, err := a.users.LockByID(ctx, id)
		if err != nil {
			return renameNotFound(err, entity)
		}
		if err := inScope(cur); err != nil {
			return err
		}
		if cur.Status == status {
			if status == domain.UserBlocked {
				return apperror.Conflict(entity + " is already blocked")
			}
			return apperror.Conflict(entity + " is not blocked")
		}
		if updated, err = a.users.Update(ctx, id, repository.UserUpdate{Status: &status}); err != nil {
			return err
		}
		if status == domain.UserBlocked {
			if err := a.tokens.RevokeAllForUser(ctx, id, a.clock()); err != nil {
				return err
			}
		}
		return a.audit.record(ctx, &actor.ID, action, domain.EntityUser, id, userSnapshot(cur), userSnapshot(updated))
	})
	return updated, err
}

// renameNotFound makes a missing row and an out-of-scope row produce the
// same message, so the response never reveals that an ID exists.
func renameNotFound(err error, entity string) error {
	if apperror.HasCode(err, apperror.CodeNotFound) {
		return apperror.NotFound(entity)
	}
	return err
}
