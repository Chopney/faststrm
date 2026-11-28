// Package remote 通过 HTTP JSON 契约接入外部 sidecar 刮削来源。
//
// 契约（v1）：
//
//	POST {base}/v1/search  {"query": Query}        -> []Candidate
//	POST {base}/v1/fetch   {"candidate": Candidate} -> Metadata
//
// 这样复杂站点（Cookie/Cloudflare/HTML）可以用 Python/Node 等独立进程实现，
// 不需要把不可移植的动态插件加载进 FastStrm 主进程。
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

// Provider 外部 sidecar 来源。
type Provider struct {
	baseURL string
	token   string
	client  *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "remote",
		Name:         "外部刮削服务",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages},
		ContentTypes: []scrape.ContentType{
			scrape.ContentMovie, scrape.ContentTVShow, scrape.ContentEpisode, scrape.ContentAdult,
		},
		Fields: []string{
			"title", "originalTitle", "plot", "year", "release", "runtime", "rating",
			"genres", "tags", "studio", "series", "directors", "actors", "code",
			"externalIds", "images",
		},
		ConfigSchema: map[string]any{
			"baseUrl": map[string]any{"type": "string", "label": "Sidecar Base URL"},
			"token":   map[string]any{"type": "string", "label": "Bearer Token（可选）"},
		},
	}
}

// New 创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	return &Provider{
		baseURL: strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		token:   strings.TrimSpace(cfg.Token),
		client:  &http.Client{Timeout: 60 * time.Second},
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

// Search 调用 sidecar /v1/search。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	if p.baseURL == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	var out []scrape.Candidate
	if err := p.post(ctx, "/v1/search", map[string]any{"query": q}, &out); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Provider == "" {
			out[i].Provider = "remote"
		}
		if out[i].ContentType == "" {
			out[i].ContentType = q.ContentType
		}
	}
	return out, nil
}

// Fetch 调用 sidecar /v1/fetch。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	if p.baseURL == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	var out scrape.Metadata
	if err := p.post(ctx, "/v1/fetch", map[string]any{"candidate": c}, &out); err != nil {
		return nil, err
	}
	if out.Provider == "" {
		out.Provider = "remote"
	}
	if out.ProviderID == "" {
		out.ProviderID = c.ID
	}
	return &out, nil
}

func (p *Provider) post(ctx context.Context, path string, body any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	endpoint := p.baseURL + path
	if _, err := url.Parse(endpoint); err != nil {
		return fmt.Errorf("invalid remote provider url %q: %w", endpoint, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "FastStrm/1.0 (+scrape)")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("remote provider HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}
