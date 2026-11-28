package scrape

import (
	"testing"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
)

func TestShouldRunSchedule(t *testing.T) {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local) // Saturday
	if now.Weekday() != time.Saturday {
		t.Fatalf("test date is not Saturday: %v", now.Weekday())
	}

	tests := []struct {
		name string
		s    model.ScrapeSchedule
		want bool
	}{
		{
			name: "disabled",
			s:    model.ScrapeSchedule{Enabled: false, Mode: "daily", Time: "09:00"},
			want: false,
		},
		{
			name: "daily never ran",
			s:    model.ScrapeSchedule{Enabled: true, Mode: "daily", Time: "09:00"},
			want: true,
		},
		{
			name: "daily already ran today",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "daily", Time: "09:00",
				LastRunAt: time.Date(2026, 11, 28, 9, 5, 0, 0, time.Local).UnixMilli(),
			},
			want: false,
		},
		{
			name: "daily last ran yesterday",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "daily", Time: "09:00",
				LastRunAt: time.Date(2026, 11, 27, 9, 5, 0, 0, time.Local).UnixMilli(),
			},
			want: true,
		},
		{
			name: "daily before scheduled time",
			s:    model.ScrapeSchedule{Enabled: true, Mode: "daily", Time: "11:00"},
			want: false,
		},
		{
			name: "weekly matching weekday",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "weekly", Time: "09:00", Weekdays: []int{6},
			},
			want: true,
		},
		{
			name: "weekly non-matching weekday",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "weekly", Time: "09:00", Weekdays: []int{1},
			},
			want: false,
		},
		{
			name: "interval not due",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "interval", IntervalMinutes: 60,
				LastRunAt: now.Add(-30 * time.Minute).UnixMilli(),
			},
			want: false,
		},
		{
			name: "interval due",
			s: model.ScrapeSchedule{
				Enabled: true, Mode: "interval", IntervalMinutes: 60,
				LastRunAt: now.Add(-61 * time.Minute).UnixMilli(),
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldRunSchedule(tt.s, now); got != tt.want {
				t.Fatalf("ShouldRunSchedule = %v, want %v", got, tt.want)
			}
		})
	}
}
