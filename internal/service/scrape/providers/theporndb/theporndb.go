// Package theporndb 内置 ThePornDB（Stash-box GraphQL）刮削来源。
//
// 需要 API Token；搜索 term 通常传番号，命中后按 code 精确匹配。
package theporndb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const defaultBaseURL = "https://theporndb.net/graphql"

const sceneFields = `
  id title code date duration director details
  studio { name }
  tags { name }
  performers { as performer { name } }
  images { url }
`

// Provider ThePornDB 来源。
type Provider struct {
	baseURL string
	token   string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "theporndb",
		Name:         "ThePornDB",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{scrape.ContentAdult},
		Fields: []string{
			"title", "plot", "year", "release", "runtime", "studio",
			"directors", "actors", "tags", "images", "externalIds",
		},
		RateLimit: 2,
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "GraphQL URL"},
			"token":   map[string]any{"type": "string", "label": "API Token"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = defaultBaseURL
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		token = strings.TrimSpace(cfg.APIKey)
	}
	return &Provider{
		baseURL: base,
		token:   token,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

type scene struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Code       string  `json:"code"`
	Date       string  `json:"date"`
	Duration   int     `json:"duration"`
	Director   string  `json:"director"`
	Details    string  `json:"details"`
	Studio     *named  `json:"studio"`
	Tags       []named `json:"tags"`
	Performers []struct {
		As        string `json:"as"`
		Performer named  `json:"performer"`
	} `json:"performers"`
	Images []struct {
		URL string `json:"url"`
	} `json:"images"`
}

type named struct {
	Name string `json:"name"`
}

// Search 通过 searchScene 按番号检索。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	if p.token == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	term := strings.TrimSpace(q.Code)
	if term == "" {
		term = strings.TrimSpace(q.Title)
	}
	if term == "" {
		return nil, nil
	}
	query := fmt.Sprintf(`query Search($term: String!) { searchScene(term: $term) {%s} }`, sceneFields)
	var data struct {
		SearchScene []scene `json:"searchScene"`
	}
	if err := p.gql(ctx, query, map[string]any{"term": term}, &data); err != nil {
		return nil, err
	}
	for _, s := range data.SearchScene {
		if !strings.EqualFold(strings.TrimSpace(s.Code), term) {
			continue
		}
		return []scrape.Candidate{{
			Provider:    "theporndb",
			ID:          s.ID,
			Title:       s.Title,
			ContentType: scrape.ContentAdult,
			Code:        s.Code,
			Score:       0.9,
		}}, nil
	}
	return nil, nil
}

// Fetch 按 scene id 拉取详情。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	if p.token == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	query := fmt.Sprintf(`query FindByID($id: ID!) { findScene(id: $id) {%s} }`, sceneFields)
	var data struct {
		FindScene *scene `json:"findScene"`
	}
	if err := p.gql(ctx, query, map[string]any{"id": c.ID}, &data); err != nil {
		return nil, err
	}
	s := data.FindScene
	if s == nil {
		return nil, fmt.Errorf("theporndb scene 不存在: %s", c.ID)
	}
	meta := &scrape.Metadata{
		Provider:    "theporndb",
		ProviderID:  s.ID,
		ContentType: scrape.ContentAdult,
		Title:       s.Title,
		Code:        s.Code,
		Plot:        s.Details,
		Release:     s.Date,
		Runtime:     s.Duration / 60,
		SourceURL:   "https://theporndb.net/scenes/" + s.ID,
		ExternalIDs: map[string]string{"theporndb": s.ID},
	}
	if len(s.Date) >= 4 {
		meta.Year = atoi(s.Date[:4])
	}
	if s.Studio != nil {
		meta.Studio = s.Studio.Name
	}
	if s.Director != "" {
		meta.Directors = append(meta.Directors, s.Director)
	}
	for _, t := range s.Tags {
		if t.Name != "" {
			meta.Tags = append(meta.Tags, t.Name)
		}
	}
	for _, pa := range s.Performers {
		name := strings.TrimSpace(pa.Performer.Name)
		if name == "" {
			name = strings.TrimSpace(pa.As)
		}
		if name != "" {
			meta.Actors = append(meta.Actors, name)
		}
	}
	for _, img := range s.Images {
		if strings.TrimSpace(img.URL) != "" {
			meta.FanartURLs = append(meta.FanartURLs, img.URL)
		}
	}
	if len(meta.FanartURLs) > 0 {
		meta.PosterURLs = append(meta.PosterURLs, meta.FanartURLs[0])
		meta.ThumbURLs = append(meta.ThumbURLs, meta.FanartURLs[0])
	}
	return meta, nil
}

func (p *Provider) gql(ctx context.Context, query string, variables map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("User-Agent", "FastStrm/1.0 (+scrape)")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("theporndb HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if len(envelope.Errors) > 0 {
		return fmt.Errorf("theporndb graphql: %s", envelope.Errors[0].Message)
	}
	return json.Unmarshal(envelope.Data, out)
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
