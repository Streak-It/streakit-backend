package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/repository"
	"github.com/niteshs1/streakit-api/internal/response"
)

// AttendeeResponse is the staff view of an attendee. Never return it from
// partner routes: it contains the email.
type AttendeeResponse struct {
	ID            uuid.UUID         `json:"id"`
	Name          string            `json:"name" example:"Asha Rao"`
	Email         string            `json:"email" example:"asha@example.com"`
	Status        domain.UserStatus `json:"status" enums:"active,blocked"`
	Points        int               `json:"points" example:"30"`
	CurrentStreak int               `json:"current_streak" example:"3"`
	LongestStreak int               `json:"longest_streak" example:"5"`
	LastLoginAt   *time.Time        `json:"last_login_at"`
	CreatedAt     time.Time         `json:"created_at"`
}

func ToAttendee(u *domain.User) AttendeeResponse {
	return AttendeeResponse{
		ID: u.ID, Name: u.Name, Email: u.Email, Status: u.Status,
		Points: u.Points, CurrentStreak: u.CurrentStreak, LongestStreak: u.LongestStreak,
		LastLoginAt: utcPtr(u.LastLoginAt), CreatedAt: u.CreatedAt.UTC(),
	}
}

func ToAttendeePage(p domain.PageResult[domain.User]) response.Page[AttendeeResponse] {
	return mapPage(p, ToAttendee)
}

// PublicEventListQuery filters the attendee event list.
type PublicEventListQuery struct {
	PageQuery
	VenueID string `form:"venue_id" binding:"omitempty,uuid" format:"uuid"`
}

func (q PublicEventListQuery) ToFilter() repository.EventFilter {
	return repository.EventFilter{PageRequest: q.ToDomain(), VenueID: optUUID(q.VenueID)}
}

// PublicEventResponse is the attendee view of an event. Staff-only fields
// (created_by, updated_by, partner_id, publish_state, version) are absent.
type PublicEventResponse struct {
	ID               uuid.UUID          `json:"id"`
	VenueID          uuid.UUID          `json:"venue_id"`
	Title            string             `json:"title"`
	Description      string             `json:"description"`
	DoorsOpenAt      *time.Time         `json:"doors_open_at"`
	ScheduledStartAt *time.Time         `json:"scheduled_start_at"`
	ExpectedEndAt    *time.Time         `json:"expected_end_at"`
	TicketURL        string             `json:"ticket_url"`
	Status           domain.EventStatus `json:"status" enums:"scheduled,cancelled,postponed"`
}

type PublicLineupEntryResponse struct {
	ArtistID   uuid.UUID      `json:"artist_id"`
	ArtistName string         `json:"artist_name"`
	ArtistSlug string         `json:"artist_slug"`
	Billing    domain.Billing `json:"billing" enums:"headliner,support"`
	SortOrder  int            `json:"sort_order"`
}

type PublicEventDetailResponse struct {
	PublicEventResponse
	Lineup []PublicLineupEntryResponse `json:"lineup"`
}

func ToPublicEvent(e *domain.Event) PublicEventResponse {
	return PublicEventResponse{
		ID: e.ID, VenueID: e.VenueID, Title: e.Title, Description: e.Description,
		DoorsOpenAt: utcPtr(e.DoorsOpenAt), ScheduledStartAt: utcPtr(e.ScheduledStartAt), ExpectedEndAt: utcPtr(e.ExpectedEndAt),
		TicketURL: e.TicketURL, Status: e.Status,
	}
}

func ToPublicEventDetail(e *domain.Event) PublicEventDetailResponse {
	lineup := make([]PublicLineupEntryResponse, len(e.Lineup))
	for i, l := range e.Lineup {
		lineup[i] = PublicLineupEntryResponse{ArtistID: l.ArtistID, Billing: l.Billing, SortOrder: l.SortOrder}
		if l.Artist != nil {
			lineup[i].ArtistName = l.Artist.Name
			lineup[i].ArtistSlug = l.Artist.Slug
		}
	}
	return PublicEventDetailResponse{PublicEventResponse: ToPublicEvent(e), Lineup: lineup}
}

func ToPublicEventPage(p domain.PageResult[domain.Event]) response.Page[PublicEventResponse] {
	return mapPage(p, ToPublicEvent)
}
