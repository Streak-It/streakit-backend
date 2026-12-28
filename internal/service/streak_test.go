package service

import (
	"testing"
	"time"

	"github.com/niteshs1/streakit-api/internal/domain"
)

func TestNextStreak(t *testing.T) {
	last := time.Date(2027, 1, 1, 23, 30, 0, 0, time.UTC)
	ist := time.FixedZone("IST", 5*3600+1800)
	tests := []struct {
		name    string
		current int
		last    *time.Time
		now     time.Time
		want    int
	}{
		{"first ever", 0, nil, last, 1},
		{"same UTC day", 4, &last, last.Add(10 * time.Minute), 4},
		{"next UTC day, only an hour later", 4, &last, last.Add(time.Hour), 5},
		{"30 days later", 4, &last, last.AddDate(0, 0, 30), 5},
		{"31 days later resets", 4, &last, last.AddDate(0, 0, 31), 1},
		{"calendar day is UTC, not local", 4, &last, time.Date(2027, 1, 2, 5, 15, 0, 0, ist), 4},
		{"clock went backwards", 4, &last, last.AddDate(0, 0, -2), 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextStreak(tt.current, tt.last, tt.now); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCheckInWindow(t *testing.T) {
	start := time.Date(2027, 1, 1, 20, 0, 0, 0, time.UTC)
	doors, end := start.Add(-time.Hour), start.Add(3*time.Hour)

	opens, closes := checkInWindow(&domain.Event{}, start)
	if !opens.Equal(start.Add(-2*time.Hour)) || !closes.Equal(start.Add(8*time.Hour)) {
		t.Fatalf("defaults: %s - %s", opens, closes)
	}
	opens, closes = checkInWindow(&domain.Event{DoorsOpenAt: &doors, ExpectedEndAt: &end}, start)
	if !opens.Equal(doors) || !closes.Equal(end) {
		t.Fatalf("explicit times: %s - %s", opens, closes)
	}
}
