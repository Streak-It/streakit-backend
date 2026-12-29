package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/apperror"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/patch"
	"github.com/niteshs1/streakit-api/internal/repository"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

type CreatePartnerRequest struct {
	Name     string `json:"name" binding:"required,max=100" example:"Club Owner"`
	Email    string `json:"email" binding:"required,email,max=255" example:"partner@example.com"`
	Password string `json:"password" binding:"required,max=256" minLength:"12" example:"a-long-partner-password"`
}

func (r CreatePartnerRequest) ToInput() service.CreatePartnerInput {
	return service.CreatePartnerInput{Name: r.Name, Email: r.Email, Password: r.Password}
}

// AccountListQuery filters partner and attendee lists.
type AccountListQuery struct {
	PageQuery
	Status string `form:"status" binding:"omitempty,oneof=active blocked" enums:"active,blocked"`
	// Q matches name or email.
	Q string `form:"q" binding:"omitempty,max=100"`
}

func (q AccountListQuery) ToFilter() repository.UserFilter {
	return repository.UserFilter{
		PageRequest: q.ToDomain(),
		Status:      optEnum[domain.UserStatus](q.Status),
		Query:       q.Q,
	}
}

type PartnerResponse struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name" example:"Club Owner"`
	Email       string            `json:"email" example:"partner@example.com"`
	Role        domain.Role       `json:"role" enums:"partner" example:"partner"`
	Status      domain.UserStatus `json:"status" enums:"active,blocked"`
	CreatedBy   *uuid.UUID        `json:"created_by"`
	LastLoginAt *time.Time        `json:"last_login_at"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func ToPartner(u *domain.User) PartnerResponse {
	return PartnerResponse{
		ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, Status: u.Status, CreatedBy: u.CreatedBy,
		LastLoginAt: utcPtr(u.LastLoginAt), CreatedAt: u.CreatedAt.UTC(), UpdatedAt: u.UpdatedAt.UTC(),
	}
}

func ToPartnerPage(p domain.PageResult[domain.User]) response.Page[PartnerResponse] {
	return mapPage(p, ToPartner)
}

// AssignPartnerRequest: partner_id must be present; null clears it.
type AssignPartnerRequest struct {
	PartnerID patch.Field[string] `json:"partner_id" swaggertype:"string" format:"uuid" extensions:"x-nullable"`
}

// ToPartnerID returns the partner to assign, or nil to clear. A missing key
// is an error so an empty body can never clear a partner by accident.
func (r AssignPartnerRequest) ToPartnerID() (*uuid.UUID, error) {
	if !r.PartnerID.Set {
		return nil, apperror.Field("partner_id", "required (use null to clear)")
	}
	if r.PartnerID.Null {
		return nil, nil
	}
	id, err := uuid.Parse(r.PartnerID.Value)
	if err != nil {
		return nil, apperror.Field("partner_id", "must be a valid UUID")
	}
	return &id, nil
}

// PartnerEventListQuery filters a partner's assigned events.
type PartnerEventListQuery struct {
	PageQuery
	PublishState string `form:"publish_state" binding:"omitempty,oneof=draft published" enums:"draft,published"`
	Status       string `form:"status" binding:"omitempty,oneof=scheduled cancelled postponed" enums:"scheduled,cancelled,postponed"`
}

func (q PartnerEventListQuery) ToFilter() repository.EventFilter {
	return repository.EventFilter{
		PageRequest:  q.ToDomain(),
		PublishState: optEnum[domain.PublishState](q.PublishState),
		Status:       optEnum[domain.EventStatus](q.Status),
	}
}

// PartnerEventResponse is the partner view of an assigned event. Staff-only
// fields (created_by, updated_by, version) are absent, and so is partner_id,
// which would always be the caller.
type PartnerEventResponse struct {
	ID               uuid.UUID             `json:"id"`
	VenueID          uuid.UUID             `json:"venue_id"`
	Venue            *VenueSummaryResponse `json:"venue"`
	Title            string                `json:"title"`
	Description      string                `json:"description"`
	DoorsOpenAt      *time.Time            `json:"doors_open_at"`
	ScheduledStartAt *time.Time            `json:"scheduled_start_at"`
	ExpectedEndAt    *time.Time            `json:"expected_end_at"`
	TicketURL        string                `json:"ticket_url"`
	PublishState     domain.PublishState   `json:"publish_state" enums:"draft,published"`
	Status           domain.EventStatus    `json:"status" enums:"scheduled,cancelled,postponed"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        time.Time             `json:"updated_at"`
}

type PartnerEventDetailResponse struct {
	PartnerEventResponse
	Lineup []PublicLineupEntryResponse `json:"lineup"`
}

func ToPartnerEvent(e *domain.Event) PartnerEventResponse {
	return PartnerEventResponse{
		ID: e.ID, VenueID: e.VenueID, Venue: toVenueSummary(e.Venue), Title: e.Title, Description: e.Description,
		DoorsOpenAt: utcPtr(e.DoorsOpenAt), ScheduledStartAt: utcPtr(e.ScheduledStartAt), ExpectedEndAt: utcPtr(e.ExpectedEndAt),
		TicketURL: e.TicketURL, PublishState: e.PublishState, Status: e.Status,
		CreatedAt: e.CreatedAt.UTC(), UpdatedAt: e.UpdatedAt.UTC(),
	}
}

func ToPartnerEventDetail(e *domain.Event) PartnerEventDetailResponse {
	return PartnerEventDetailResponse{PartnerEventResponse: ToPartnerEvent(e), Lineup: toPublicLineup(e.Lineup)}
}

func ToPartnerEventPage(p domain.PageResult[domain.Event]) response.Page[PartnerEventResponse] {
	return mapPage(p, ToPartnerEvent)
}
