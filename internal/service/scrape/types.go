// Package scrape 媒体刮削：Provider 框架、扫描/解析、字段聚合与 NFO/图片写出。
//
// P0 只实现「单文件 → Provider 搜索 → 人工确认 → 写 NFO/图片」的竖切；
// 批量 job、调度、SSE、字段级多源优先级是后续阶段。
package scrape

import (
	"context"
	"errors"

	"github.com/wabisabi926/faststrm/internal/model"
)

// ErrProviderNotConfigured 来源缺少必要配置（API Key/BaseURL 等）。
var ErrProviderNotConfigured = errors.New("provider not configured")

// ContentType 媒体类型（与 model.ScrapeMediaType* 对齐）。
type ContentType string

const (
	ContentMovie   ContentType = "movie"
	ContentTVShow  ContentType = "tvshow"
	ContentEpisode ContentType = "episode"
	ContentAdult   ContentType = "adult"
)

// Capability 来源能力。
const (
	CapabilityMetadata = "metadata"
	CapabilityImages   = "images"
	CapabilityTV       = "tv"
)

// Descriptor 来源的稳定描述，供 UI/配置/调度读取。
type Descriptor struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Version      string        `json:"version"`
	Capabilities []string      `json:"capabilities"`
	ContentTypes []ContentType `json:"contentTypes"`
	Fields       []string      `json:"fields"`
	RateLimit    float64       `json:"rateLimit,omitempty"`
	// ConfigSchema 为保留字段：后续用于前端动态表单；P0 直接用固定字段。
	ConfigSchema map[string]any `json:"configSchema,omitempty"`
}

// Query 一次搜索的输入（由文件名解析或人工修正得到）。
type Query struct {
	Title        string      `json:"title"`
	Year         int         `json:"year,omitempty"`
	Season       int         `json:"season,omitempty"`
	Episode      int         `json:"episode,omitempty"`
	Code         string      `json:"code,omitempty"`
	ContentType  ContentType `json:"contentType"`
	Language     string      `json:"language,omitempty"`
	OriginalName string      `json:"originalName,omitempty"`
}

// Candidate 搜索结果候选。
type Candidate struct {
	Provider      string      `json:"provider"`
	ID            string      `json:"id"`
	Title         string      `json:"title"`
	OriginalTitle string      `json:"originalTitle,omitempty"`
	ContentType   ContentType `json:"contentType,omitempty"`
	Year          int         `json:"year,omitempty"`
	Code          string      `json:"code,omitempty"`
	Overview      string      `json:"overview,omitempty"`
	PosterURL     string      `json:"posterUrl,omitempty"`
	Score         float64     `json:"score,omitempty"`
}

// Metadata 来源详情（已归一化为本项目通用字段）。
type Metadata struct {
	Provider      string            `json:"provider"`
	ProviderID    string            `json:"providerId"`
	ContentType   ContentType       `json:"contentType"`
	Title         string            `json:"title"`
	OriginalTitle string            `json:"originalTitle,omitempty"`
	Plot          string            `json:"plot,omitempty"`
	Year          int               `json:"year,omitempty"`
	Release       string            `json:"release,omitempty"`
	Runtime       int               `json:"runtime,omitempty"` // 分钟
	Rating        float64           `json:"rating,omitempty"`
	Genres        []string          `json:"genres,omitempty"`
	Tags          []string          `json:"tags,omitempty"`
	Studio        string            `json:"studio,omitempty"`
	Publisher     string            `json:"publisher,omitempty"`
	Series        string            `json:"series,omitempty"`
	Directors     []string          `json:"directors,omitempty"`
	Actors        []string          `json:"actors,omitempty"`
	Season        int               `json:"season,omitempty"`
	Episode       int               `json:"episode,omitempty"`
	Code          string            `json:"code,omitempty"`
	ExternalIDs   map[string]string `json:"externalIds,omitempty"`
	PosterURLs    []string          `json:"posterUrls,omitempty"`
	FanartURLs    []string          `json:"fanartUrls,omitempty"`
	ThumbURLs     []string          `json:"thumbUrls,omitempty"`
	SourceURL     string            `json:"sourceUrl,omitempty"`
}

// Provider 刮削来源。
//
// P0 的实现都是无状态的：配置在每次调用时由 Service 从 settings 注入。
type Provider interface {
	Descriptor() Descriptor
	Search(ctx context.Context, q Query) ([]Candidate, error)
	Fetch(ctx context.Context, c Candidate) (*Metadata, error)
}

// Factory 来源工厂：Descriptor 静态可读，New 按当前配置创建 Provider。
type Factory struct {
	Descriptor Descriptor
	New        func(cfg model.ScrapeProviderConfig) Provider
}
