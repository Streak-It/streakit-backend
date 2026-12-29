package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// CheckIn records that an attendee was at an event.
type CheckIn struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	EventID     uuid.UUID
	CheckedInAt time.Time
	// Event is populated by list reads (with venue, without lineup), nil
	// otherwise.
	Event *Event
}

// CheckInResult is what an attendee gets back after checking in.
type CheckInResult struct {
	EventID       uuid.UUID
	CheckedInAt   time.Time
	Points        int
	CurrentStreak int
	LongestStreak int
	NewBadges     []BadgeCode
}

// AttendanceHistoryItem is one row of an attendee's history.
type AttendanceHistoryItem struct {
	EventID          uuid.UUID
	Title            string
	VenueID          uuid.UUID
	Venue            *VenueSummary
	ScheduledStartAt *time.Time
	Status           EventStatus
	CheckedInAt      time.Time
}

const (
	MinRating          = 1
	MaxRating          = 5
	MaxFeedbackComment = 1000 // characters
)

// Feedback is an attendee's rating of an event.
type Feedback struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	EventID   uuid.UUID
	Rating    int
	Comment   string
	CreatedAt time.Time
	// AttendeeName is populated by list reads, empty otherwise.
	AttendeeName string
}

// FeedbackView is what staff and partners see. It has no attendee ID or
// email by design, so neither can leak through a new endpoint.
type FeedbackView struct {
	AttendeeName string
	Rating       int
	Comment      string
	CreatedAt    time.Time
}

// EventStats summarises engagement for one event.
type EventStats struct {
	AttendanceCount int
	FeedbackCount   int
	// AverageRating is nil when there is no feedback.
	AverageRating *float64
}

// ---- Badges ----

type BadgeCode string

const (
	BadgeFirstCheckin  BadgeCode = "first_checkin"
	BadgeStreak3       BadgeCode = "streak_3"
	BadgeStreak7       BadgeCode = "streak_7"
	BadgeEvents10      BadgeCode = "events_10"
	BadgeFirstFeedback BadgeCode = "first_feedback"
)

func (c BadgeCode) Valid() bool {
	_, ok := BadgeCatalog[c]
	return ok
}

// Badge is a catalog entry.
type Badge struct {
	Code        BadgeCode
	Title       string
	Description string
}

// BadgeCatalog is the full list of badges. It is code, not a table.
var BadgeCatalog = map[BadgeCode]Badge{
	BadgeFirstCheckin:  {Code: BadgeFirstCheckin, Title: "First night out", Description: "Checked in to your first event."},
	BadgeStreak3:       {Code: BadgeStreak3, Title: "On a streak", Description: "Checked in on 3 streak days."},
	BadgeStreak7:       {Code: BadgeStreak7, Title: "Week of shows", Description: "Checked in on 7 streak days."},
	BadgeEvents10:      {Code: BadgeEvents10, Title: "Regular", Description: "Checked in to 10 events."},
	BadgeFirstFeedback: {Code: BadgeFirstFeedback, Title: "Heard", Description: "Left your first event rating."},
}

// UserBadge is a badge held by a user.
type UserBadge struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Code      BadgeCode
	AwardedAt time.Time
}

// EarnedBadge is a catalog entry plus when the user earned it.
type EarnedBadge struct {
	Badge
	AwardedAt time.Time
}

// Progress is an attendee's own points, streaks and badges.
type Progress struct {
	Points        int
	CurrentStreak int
	LongestStreak int
	Badges        []EarnedBadge
}

// BadgeShare is ready-to-post text for a badge.
type BadgeShare struct {
	Badge
	ShareText string
}

// Share builds the share text for a badge.
func (b Badge) Share() BadgeShare {
	return BadgeShare{Badge: b, ShareText: fmt.Sprintf("I earned %s on StreakIt: %s", b.Title, b.Description)}
}
