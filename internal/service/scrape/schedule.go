package scrape

import (
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
)

// ShouldRunSchedule 判断自动刮削计划当前是否到期。
//
// 全部使用服务器本地时区；LastRunAt 为毫秒时间戳，0 表示从未运行。
func ShouldRunSchedule(s model.ScrapeSchedule, now time.Time) bool {
	if !s.Enabled {
		return false
	}
	last := time.Time{}
	if s.LastRunAt > 0 {
		last = time.UnixMilli(s.LastRunAt).In(now.Location())
	}

	switch s.Mode {
	case "interval":
		if s.IntervalMinutes <= 0 {
			return false
		}
		if last.IsZero() {
			return true
		}
		return now.Sub(last) >= time.Duration(s.IntervalMinutes)*time.Minute
	case "weekly":
		matched := false
		for _, d := range s.Weekdays {
			if d == int(now.Weekday()) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
		return dailyDue(s, now, last)
	case "daily":
		return dailyDue(s, now, last)
	default:
		return false
	}
}

func dailyDue(s model.ScrapeSchedule, now, last time.Time) bool {
	parsed, err := time.ParseInLocation("15:04", s.Time, now.Location())
	if err != nil {
		return false
	}
	scheduled := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, now.Location())
	if now.Before(scheduled) {
		return false
	}
	return last.IsZero() || last.Before(scheduled)
}
