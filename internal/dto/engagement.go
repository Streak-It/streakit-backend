package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/niteshs1/streakit-api/internal/domain"
	"github.com/niteshs1/streakit-api/internal/response"
	"github.com/niteshs1/streakit-api/internal/service"
)

type CheckInResponse struct {
	EventID       uuid.UUID          `json:"event_id"`
	CheckedInAt   time.Time          `json:"checked_in_at"`
	Points        int                `json:"points" example:"10"`
	CurrentStreak int                `json:"current_streak" example:"1"`
	LongestStreak int                `json:"longest_streak" example:"1"`
	NewBadges     []domain.BadgeCode `json:"new_badges" example:"first_checkin"`
}

func ToCheckIn(r *domain.CheckInResult) CheckInResponse {
	return CheckInResponse{
		EventID: r.EventID, CheckedInAt: r.CheckedInAt.UTC(),
		Points: r.Points, CurrentStreak: r.CurrentStreak, LongestStreak: r.LongestStreak,
		NewBadges: r.NewBadges,
	}
}

type SubmitFeedbackRequest struct {
	Rating  int    `json:"rating" binding:"required,min=1,max=5" example:"5"`
	Comment string `json:"comment" binding:"max=1000" example:"Great sound, long queue."`
}

func (r SubmitFeedbackRequest) ToInput() service.FeedbackInput {
	return service.FeedbackInput{Rating: r.Rating, Comment: r.Comment}
}

// OwnFeedbackResponse is returned to the attendee who wrote it.
type OwnFeedbackResponse struct {
	EventID   uuid.UUID `json:"event_id"`
	Rating    int       `json:"rating" example:"5"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

func ToOwnFeedback(f *domain.Feedback) OwnFeedbackResponse {
	return OwnFeedbackResponse{EventID: f.EventID, Rating: f.Rating, Comment: f.Comment, CreatedAt: f.CreatedAt.UTC()}
}

// FeedbackResponse is the staff/partner view: no email, no attendee ID.
type FeedbackResponse struct {
	AttendeeName string    `json:"attendee_name" example:"Asha Rao"`
	Rating       int       `json:"rating" example:"5"`
	Comment      string    `json:"comment"`
	CreatedAt    time.Time `json:"created_at"`
}

func ToFeedbackPage(p domain.PageResult[domain.FeedbackView]) response.Page[FeedbackResponse] {
	return mapPage(p, func(f *domain.FeedbackView) FeedbackResponse {
		return FeedbackResponse{AttendeeName: f.AttendeeName, Rating: f.Rating, Comment: f.Comment, CreatedAt: f.CreatedAt.UTC()}
	})
}

type EventStatsResponse struct {
	AttendanceCount int `json:"attendance_count" example:"120"`
	FeedbackCount   int `json:"feedback_count" example:"45"`
	// AverageRating is null when there is no feedback.
	AverageRating *float64 `json:"average_rating" example:"4.35" extensions:"x-nullable"`
}

func ToEventStats(s *domain.EventStats) EventStatsResponse {
	return EventStatsResponse{AttendanceCount: s.AttendanceCount, FeedbackCount: s.FeedbackCount, AverageRating: s.AverageRating}
}

type HistoryItemResponse struct {
	EventID          uuid.UUID             `json:"event_id"`
	Title            string                `json:"title"`
	VenueID          uuid.UUID             `json:"venue_id"`
	Venue            *VenueSummaryResponse `json:"venue"`
	ScheduledStartAt *time.Time            `json:"scheduled_start_at"`
	Status           domain.EventStatus    `json:"status" enums:"scheduled,cancelled,postponed"`
	CheckedInAt      time.Time             `json:"checked_in_at"`
}

func ToHistoryPage(p domain.PageResult[domain.AttendanceHistoryItem]) response.Page[HistoryItemResponse] {
	return mapPage(p, func(h *domain.AttendanceHistoryItem) HistoryItemResponse {
		return HistoryItemResponse{
			EventID: h.EventID, Title: h.Title, VenueID: h.VenueID, Venue: toVenueSummary(h.Venue),
			ScheduledStartAt: utcPtr(h.ScheduledStartAt), Status: h.Status, CheckedInAt: h.CheckedInAt.UTC(),
		}
	})
}

type EarnedBadgeResponse struct {
	Code        domain.BadgeCode `json:"code" enums:"first_checkin,streak_3,streak_7,events_10,first_feedback"`
	Title       string           `json:"title" example:"First night out"`
	Description string           `json:"description" example:"Checked in to your first event."`
	AwardedAt   time.Time        `json:"awarded_at"`
}

type ProgressResponse struct {
	Points        int                   `json:"points" example:"10"`
	CurrentStreak int                   `json:"current_streak" example:"1"`
	LongestStreak int                   `json:"longest_streak" example:"1"`
	Badges        []EarnedBadgeResponse `json:"badges"`
}

func ToProgress(p *domain.Progress) ProgressResponse {
	badges := make([]EarnedBadgeResponse, len(p.Badges))
	for i, b := range p.Badges {
		badges[i] = EarnedBadgeResponse{Code: b.Code, Title: b.Title, Description: b.Description, AwardedAt: b.AwardedAt.UTC()}
	}
	return ProgressResponse{Points: p.Points, CurrentStreak: p.CurrentStreak, LongestStreak: p.LongestStreak, Badges: badges}
}

type BadgeShareResponse struct {
	Code        domain.BadgeCode `json:"code" enums:"first_checkin,streak_3,streak_7,events_10,first_feedback"`
	Title       string           `json:"title" example:"First night out"`
	Description string           `json:"description" example:"Checked in to your first event."`
	ShareText   string           `json:"share_text" example:"I earned First night out on StreakIt: Checked in to your first event."`
}

func ToBadgeShare(b *domain.BadgeShare) BadgeShareResponse {
	return BadgeShareResponse{Code: b.Code, Title: b.Title, Description: b.Description, ShareText: b.ShareText}
}
