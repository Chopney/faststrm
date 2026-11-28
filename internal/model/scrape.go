package model

import (
	"strings"
	"time"
)

// 刮削写入策略。
const (
	ScrapeWritePolicyFillMissing = "fill_missing"
	ScrapeWritePolicyOverwrite   = "overwrite"
	ScrapeWritePolicyPreviewOnly = "preview_only"
)

// NFO 命名策略。
const (
	ScrapeNamingAuto    = "auto"
	ScrapeNamingFolder  = "folder"
	ScrapeNamingPerFile = "per_file"
)

// 刮削条目状态。
const (
	ScrapeStatusPending = "pending"
	ScrapeStatusMatched = "matched"
	ScrapeStatusApplied = "applied"
	ScrapeStatusFailed  = "failed"
	ScrapeStatusSkipped = "skipped"
)

// 媒体类型。
const (
	ScrapeMediaTypeMovie   = "movie"
	ScrapeMediaTypeTVShow  = "tvshow"
	ScrapeMediaTypeEpisode = "episode"
	ScrapeMediaTypeAdult   = "adult"
)

// 图片类型。
const (
	ScrapeImagePoster = "poster"
	ScrapeImageFanart = "fanart"
	ScrapeImageThumb  = "thumb"
)

// ScrapeProviderConfig 单个刮削来源的配置。
//
// APIKey/Token 只落盘在受 JWT 保护的 settings.json 中，HTTP 返回时统一掩码。
type ScrapeProviderConfig struct {
	Enabled  bool              `json:"enabled"`
	Priority int               `json:"priority"`
	Language string            `json:"language,omitempty"`
	APIKey   string            `json:"apiKey,omitempty"`
	Token    string            `json:"token,omitempty"`
	BaseURL  string            `json:"baseUrl,omitempty"`
	Options  map[string]string `json:"options,omitempty"`
}

// ScrapeSchedule 自动刮削调度（P1）。
type ScrapeSchedule struct {
	Enabled         bool   `json:"enabled"`
	Mode            string `json:"mode"` // interval/daily/weekly
	IntervalMinutes int    `json:"intervalMinutes,omitempty"`
	Time            string `json:"time,omitempty"` // daily/weekly: HH:MM
	Weekdays        []int  `json:"weekdays,omitempty"`
	LastRunAt       int64  `json:"lastRunAt,omitempty"`
}

// ScrapeSettings 刮削配置（settings.json 的 scrape 段）。
type ScrapeSettings struct {
	// Configured 用于把「旧配置缺 scrape 段」与「用户显式关闭」区分开。
	Configured         bool                            `json:"configured"`
	Enabled            bool                            `json:"enabled"`
	Roots              []string                        `json:"roots"`
	WritePolicy        string                          `json:"writePolicy"`
	NFONaming          string                          `json:"nfoNaming"`
	DownloadImages     bool                            `json:"downloadImages"`
	ImageTypes         []string                        `json:"imageTypes"`
	AutoSearch         bool                            `json:"autoSearch"`
	AutoApply          bool                            `json:"autoApply"`
	AutoApplyThreshold float64                         `json:"autoApplyThreshold"`
	Concurrency        int                             `json:"concurrency"`
	RefreshEmby        bool                            `json:"refreshEmby"`
	Schedule           ScrapeSchedule                  `json:"schedule"`
	Providers          map[string]ScrapeProviderConfig `json:"providers,omitempty"`
}

// DefaultScrapeSettings 新装默认值：关闭状态，仅内置来源声明，不影响现有播放链路。
func DefaultScrapeSettings() ScrapeSettings {
	return ScrapeSettings{
		Configured:         true,
		Enabled:            false,
		Roots:              []string{},
		WritePolicy:        ScrapeWritePolicyFillMissing,
		NFONaming:          ScrapeNamingAuto,
		DownloadImages:     true,
		ImageTypes:         []string{ScrapeImagePoster, ScrapeImageFanart},
		AutoSearch:         true,
		AutoApply:          false,
		AutoApplyThreshold: 0.9,
		Concurrency:        2,
		RefreshEmby:        true,
		Schedule: ScrapeSchedule{
			Enabled:         false,
			Mode:            "daily",
			IntervalMinutes: 1440,
			Time:            "03:00",
			Weekdays:        []int{1, 2, 3, 4, 5},
		},
		Providers: map[string]ScrapeProviderConfig{
			"tmdb": {
				Enabled:  true,
				Priority: 10,
				Language: "zh-CN",
				BaseURL:  "https://api.themoviedb.org/3",
			},
			"dmm": {
				Enabled:  false,
				Priority: 15,
				BaseURL:  "https://api.video.dmm.co.jp/graphql",
			},
			"remote": {
				Enabled:  false,
				Priority: 100,
			},
			"fc2": {
				Enabled:  false,
				Priority: 20,
				BaseURL:  "https://adult.contents.fc2.com",
			},
			"fc2ppvdb": {
				Enabled:  false,
				Priority: 25,
				BaseURL:  "https://fc2ppvdb.com",
			},
			"javbus": {
				Enabled:  false,
				Priority: 30,
				BaseURL:  "https://www.javbus.com",
			},
			"javdb": {
				Enabled:  false,
				Priority: 40,
				BaseURL:  "https://javdb.com",
			},
			"avsox": {
				Enabled:  false,
				Priority: 35,
				BaseURL:  "https://avsox.click",
			},
			"jav321": {
				Enabled:  false,
				Priority: 45,
				BaseURL:  "https://www.jav321.com",
			},
			"theporndb": {
				Enabled:  false,
				Priority: 50,
				BaseURL:  "https://theporndb.net/graphql",
			},
			"javlibrary": {
				Enabled:  false,
				Priority: 55,
				BaseURL:  "https://www.javlibrary.com",
			},
			"avbase": {
				Enabled:  false,
				Priority: 60,
				BaseURL:  "https://www.avbase.net",
			},
			"airav": {
				Enabled:  false,
				Priority: 65,
				BaseURL:  "https://airav.io",
			},
		},
	}
}

// Normalize 补齐空值/非法枚举，保持旧配置可运行。
func (s *ScrapeSettings) Normalize() {
	if s == nil {
		return
	}
	if s.WritePolicy == "" {
		s.WritePolicy = ScrapeWritePolicyFillMissing
	}
	switch s.WritePolicy {
	case ScrapeWritePolicyFillMissing, ScrapeWritePolicyOverwrite, ScrapeWritePolicyPreviewOnly:
	default:
		s.WritePolicy = ScrapeWritePolicyFillMissing
	}
	if s.NFONaming == "" {
		s.NFONaming = ScrapeNamingAuto
	}
	switch s.NFONaming {
	case ScrapeNamingAuto, ScrapeNamingFolder, ScrapeNamingPerFile:
	default:
		s.NFONaming = ScrapeNamingAuto
	}
	if len(s.ImageTypes) == 0 {
		s.ImageTypes = []string{ScrapeImagePoster, ScrapeImageFanart}
	}
	if s.Roots == nil {
		s.Roots = []string{}
	}
	switch s.Schedule.Mode {
	case "interval", "daily", "weekly":
	default:
		s.Schedule.Mode = "daily"
	}
	if s.Schedule.IntervalMinutes <= 0 {
		s.Schedule.IntervalMinutes = 1440
	}
	if s.Schedule.IntervalMinutes < 5 {
		s.Schedule.IntervalMinutes = 5
	}
	if _, err := time.Parse("15:04", s.Schedule.Time); err != nil {
		s.Schedule.Time = "03:00"
	}
	if s.Schedule.Weekdays == nil {
		s.Schedule.Weekdays = []int{1, 2, 3, 4, 5}
	}
	seenDays := make(map[int]struct{}, len(s.Schedule.Weekdays))
	days := make([]int, 0, len(s.Schedule.Weekdays))
	for _, d := range s.Schedule.Weekdays {
		if d < 0 || d > 6 {
			continue
		}
		if _, ok := seenDays[d]; ok {
			continue
		}
		seenDays[d] = struct{}{}
		days = append(days, d)
	}
	s.Schedule.Weekdays = days
	if s.Concurrency <= 0 {
		s.Concurrency = 2
	}
	if s.Concurrency > 8 {
		s.Concurrency = 8
	}
	if s.AutoApplyThreshold <= 0 {
		s.AutoApplyThreshold = 0.9
	}
	if s.AutoApplyThreshold > 1 {
		s.AutoApplyThreshold = 1
	}
	if s.Providers == nil {
		s.Providers = map[string]ScrapeProviderConfig{}
	}
	defaults := DefaultScrapeSettings().Providers
	for id, def := range defaults {
		cur, ok := s.Providers[id]
		if !ok {
			s.Providers[id] = def
			continue
		}
		if cur.Priority == 0 {
			cur.Priority = def.Priority
		}
		if cur.Language == "" {
			cur.Language = def.Language
		}
		if cur.BaseURL == "" {
			cur.BaseURL = def.BaseURL
		}
		s.Providers[id] = cur
	}
}

// Clone 深拷贝，供设置快照/HTTP 返回使用。
func (s ScrapeSettings) Clone() ScrapeSettings {
	out := s
	out.Roots = append([]string{}, s.Roots...)
	out.ImageTypes = append([]string{}, s.ImageTypes...)
	out.Schedule.Weekdays = append([]int{}, s.Schedule.Weekdays...)
	if s.Providers != nil {
		out.Providers = make(map[string]ScrapeProviderConfig, len(s.Providers))
		for id, p := range s.Providers {
			cp := p
			if p.Options != nil {
				cp.Options = make(map[string]string, len(p.Options))
				for k, v := range p.Options {
					cp.Options[k] = v
				}
			}
			out.Providers[id] = cp
		}
	}
	return out
}

// EffectiveRoots 返回去空白、去重后的扫描根目录。
func (s ScrapeSettings) EffectiveRoots() []string {
	seen := make(map[string]struct{}, len(s.Roots))
	out := make([]string, 0, len(s.Roots))
	for _, root := range s.Roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		out = append(out, root)
	}
	return out
}

// ScrapeItem 单个待刮削/已刮削的 STRM 条目（持久化在 SQLite）。
type ScrapeItem struct {
	ID            string  `json:"id"`
	Root          string  `json:"root"`
	StrmPath      string  `json:"strmPath"`
	MediaType     string  `json:"mediaType"`
	Title         string  `json:"title,omitempty"`
	Year          int     `json:"year,omitempty"`
	Season        int     `json:"season,omitempty"`
	Episode       int     `json:"episode,omitempty"`
	Code          string  `json:"code,omitempty"`
	Status        string  `json:"status"`
	MatchProvider string  `json:"matchProvider,omitempty"`
	MatchID       string  `json:"matchId,omitempty"`
	Confidence    float64 `json:"confidence,omitempty"`
	NFOPath       string  `json:"nfoPath,omitempty"`
	PosterPath    string  `json:"posterPath,omitempty"`
	Error         string  `json:"error,omitempty"`
	CreatedAt     int64   `json:"createdAt,omitempty"`
	UpdatedAt     int64   `json:"updatedAt,omitempty"`
}

// 刮削任务状态/模式（P1 批量任务）。
const (
	ScrapeJobStatusQueued    = "queued"
	ScrapeJobStatusRunning   = "running"
	ScrapeJobStatusCompleted = "completed"
	ScrapeJobStatusFailed    = "failed"
	ScrapeJobStatusCancelled = "cancelled"

	ScrapeJobModeSearch = "search" // 只搜索并保存候选
	ScrapeJobModeAuto   = "auto"   // 搜索 + 达到阈值自动应用
)

// ScrapeJob 批量刮削任务（持久化在 SQLite）。
type ScrapeJob struct {
	ID        string `json:"id"`
	Mode      string `json:"mode"`
	Status    string `json:"status"`
	Total     int    `json:"total"`
	Processed int    `json:"processed"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
	Skipped   int    `json:"skipped"`
	Current   string `json:"current,omitempty"`
	Error     string `json:"error,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	StartedAt int64  `json:"startedAt,omitempty"`
	EndedAt   int64  `json:"endedAt,omitempty"`
}

// ScrapeStats 刮削队列统计。
type ScrapeStats struct {
	Total   int `json:"total"`
	Pending int `json:"pending"`
	Matched int `json:"matched"`
	Applied int `json:"applied"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}
