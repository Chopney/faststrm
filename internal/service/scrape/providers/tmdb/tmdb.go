// Package tmdb 内置 TMDB 刮削来源（电影/剧集）。
package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
)

const (
	defaultBaseURL = "https://api.themoviedb.org/3"
	imageBaseURL   = "https://image.tmdb.org/t/p/original"
)

// Provider TMDB 来源。
type Provider struct {
	apiKey   string
	token    string
	baseURL  string
	language string
	client   *http.Client
}

// Descriptor 返回来源描述。
func Descriptor() scrape.Descriptor {
	return scrape.Descriptor{
		ID:           "tmdb",
		Name:         "TMDB",
		Version:      "1",
		Capabilities: []string{scrape.CapabilityMetadata, scrape.CapabilityImages, scrape.CapabilityTV},
		ContentTypes: []scrape.ContentType{scrape.ContentMovie, scrape.ContentTVShow, scrape.ContentEpisode},
		Fields: []string{
			"title", "originalTitle", "plot", "year", "release", "runtime", "rating",
			"genres", "studio", "directors", "actors", "externalIds", "images",
		},
		RateLimit: 30,
		ConfigSchema: map[string]any{
			"apiKey":  map[string]any{"type": "string", "label": "API Key（v3）"},
			"token":   map[string]any{"type": "string", "label": "Read Access Token（v4，可选）"},
			"baseUrl": map[string]any{"type": "string", "label": "API Base URL"},
			"language": map[string]any{
				"type": "string", "label": "语言", "default": "zh-CN",
			},
		},
	}
}

// New 按配置创建 Provider。
func New(cfg model.ScrapeProviderConfig) *Provider {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	lang := strings.TrimSpace(cfg.Language)
	if lang == "" {
		lang = "zh-CN"
	}
	return &Provider{
		apiKey:   strings.TrimSpace(cfg.APIKey),
		token:    strings.TrimSpace(cfg.Token),
		baseURL:  base,
		language: lang,
		client:   &http.Client{Timeout: 25 * time.Second},
	}
}

// Descriptor 实现 Provider。
func (p *Provider) Descriptor() scrape.Descriptor { return Descriptor() }

type searchResponse struct {
	Results []struct {
		ID            int     `json:"id"`
		Title         string  `json:"title"`
		OriginalTitle string  `json:"original_title"`
		Name          string  `json:"name"`
		OriginalName  string  `json:"original_name"`
		Overview      string  `json:"overview"`
		ReleaseDate   string  `json:"release_date"`
		FirstAirDate  string  `json:"first_air_date"`
		PosterPath    string  `json:"poster_path"`
		VoteAverage   float64 `json:"vote_average"`
	} `json:"results"`
}

// Search 搜索电影/剧集。
func (p *Provider) Search(ctx context.Context, q scrape.Query) ([]scrape.Candidate, error) {
	if p.apiKey == "" && p.token == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	endpoint := "/search/movie"
	params := url.Values{}
	switch q.ContentType {
	case scrape.ContentTVShow, scrape.ContentEpisode:
		endpoint = "/search/tv"
		if q.Year > 0 {
			params.Set("first_air_date_year", strconv.Itoa(q.Year))
		}
	default:
		if q.Year > 0 {
			params.Set("year", strconv.Itoa(q.Year))
		}
	}
	query := strings.TrimSpace(q.Title)
	if query == "" {
		query = q.Code
	}
	if query == "" {
		return nil, nil
	}
	params.Set("query", query)
	params.Set("language", p.language)
	params.Set("include_adult", "false")

	var resp searchResponse
	if err := p.getJSON(ctx, endpoint, params, &resp); err != nil {
		return nil, err
	}
	out := make([]scrape.Candidate, 0, len(resp.Results))
	for _, r := range resp.Results {
		title := r.Title
		original := r.OriginalTitle
		date := r.ReleaseDate
		if endpoint == "/search/tv" {
			title = r.Name
			original = r.OriginalName
			date = r.FirstAirDate
		}
		if title == "" {
			continue
		}
		c := scrape.Candidate{
			Provider:      "tmdb",
			ID:            strconv.Itoa(r.ID),
			Title:         title,
			OriginalTitle: original,
			ContentType:   contentTypeForEndpoint(endpoint),
			Year:          yearFromDate(date),
			Overview:      r.Overview,
			Score:         clamp01(r.VoteAverage / 10.0),
		}
		if r.PosterPath != "" {
			c.PosterURL = imageBaseURL + r.PosterPath
		}
		out = append(out, c)
	}
	return out, nil
}

type detailResponse struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	Name          string  `json:"name"`
	OriginalName  string  `json:"original_name"`
	Overview      string  `json:"overview"`
	ReleaseDate   string  `json:"release_date"`
	FirstAirDate  string  `json:"first_air_date"`
	Runtime       int     `json:"runtime"`
	EpisodeRun    []int   `json:"episode_run_time"`
	VoteAverage   float64 `json:"vote_average"`
	PosterPath    string  `json:"poster_path"`
	BackdropPath  string  `json:"backdrop_path"`
	Genres        []struct {
		Name string `json:"name"`
	} `json:"genres"`
	ProductionCompanies []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	Networks []struct {
		Name string `json:"name"`
	} `json:"networks"`
	Credits struct {
		Cast []struct {
			Name string `json:"name"`
		} `json:"cast"`
		Crew []struct {
			Name string `json:"name"`
			Job  string `json:"job"`
		} `json:"crew"`
	} `json:"credits"`
	ExternalIDs struct {
		IMDB string `json:"imdb_id"`
		TVDB int    `json:"tvdb_id"`
	} `json:"external_ids"`
}

// Fetch 拉取详情并归一化为通用 Metadata。
func (p *Provider) Fetch(ctx context.Context, c scrape.Candidate) (*scrape.Metadata, error) {
	if p.apiKey == "" && p.token == "" {
		return nil, scrape.ErrProviderNotConfigured
	}
	id, err := strconv.Atoi(strings.TrimSpace(c.ID))
	if err != nil || id <= 0 {
		return nil, fmt.Errorf("tmdb candidate id 非法: %q", c.ID)
	}
	endpoint := "/movie/" + strconv.Itoa(id)
	params := url.Values{}
	params.Set("language", p.language)
	params.Set("append_to_response", "credits,external_ids")

	methods := []string{"movie", "tv"}
	switch c.ContentType {
	case scrape.ContentTVShow, scrape.ContentEpisode:
		methods = []string{"tv"}
	case scrape.ContentMovie:
		methods = []string{"movie"}
	}

	var (
		chosen      detailResponse
		contentType scrape.ContentType
		lastErr     error
	)
	for _, method := range methods {
		var d detailResponse
		ep := "/" + method + "/" + strconv.Itoa(id)
		if err := p.getJSON(ctx, ep, params, &d); err != nil {
			lastErr = err
			continue
		}
		if method == "movie" && d.Title == "" {
			lastErr = fmt.Errorf("tmdb movie %d 无标题", id)
			continue
		}
		if method == "tv" && d.Name == "" {
			lastErr = fmt.Errorf("tmdb tv %d 无标题", id)
			continue
		}
		endpoint = ep
		chosen = d
		if method == "tv" {
			contentType = scrape.ContentTVShow
		} else {
			contentType = scrape.ContentMovie
		}
		break
	}
	if chosen.ID == 0 || contentType == "" {
		if lastErr == nil {
			lastErr = fmt.Errorf("tmdb 未命中")
		}
		return nil, lastErr
	}
	d := chosen

	meta := &scrape.Metadata{
		Provider:      "tmdb",
		ProviderID:    strconv.Itoa(id),
		ContentType:   contentType,
		Title:         d.Title,
		OriginalTitle: d.OriginalTitle,
		Plot:          d.Overview,
		Release:       d.ReleaseDate,
		Runtime:       d.Runtime,
		Rating:        d.VoteAverage,
	}
	if contentType == scrape.ContentTVShow {
		meta.Title = d.Name
		meta.OriginalTitle = d.OriginalName
		meta.Release = d.FirstAirDate
		meta.Runtime = 0
		if len(d.EpisodeRun) > 0 {
			meta.Runtime = d.EpisodeRun[0]
		}
	}
	meta.Year = yearFromDate(meta.Release)
	for _, g := range d.Genres {
		if g.Name != "" {
			meta.Genres = append(meta.Genres, g.Name)
		}
	}
	if len(d.ProductionCompanies) > 0 {
		meta.Studio = d.ProductionCompanies[0].Name
	}
	if meta.Studio == "" && len(d.Networks) > 0 {
		meta.Studio = d.Networks[0].Name
	}
	for _, a := range d.Credits.Cast {
		if len(meta.Actors) >= 20 {
			break
		}
		if a.Name != "" {
			meta.Actors = append(meta.Actors, a.Name)
		}
	}
	for _, crew := range d.Credits.Crew {
		if strings.EqualFold(crew.Job, "Director") && crew.Name != "" {
			meta.Directors = append(meta.Directors, crew.Name)
		}
	}
	meta.ExternalIDs = map[string]string{"tmdb": strconv.Itoa(d.ID)}
	if d.ExternalIDs.IMDB != "" {
		meta.ExternalIDs["imdb"] = d.ExternalIDs.IMDB
	}
	if d.ExternalIDs.TVDB > 0 {
		meta.ExternalIDs["tvdb"] = strconv.Itoa(d.ExternalIDs.TVDB)
	}
	if d.PosterPath != "" {
		meta.PosterURLs = append(meta.PosterURLs, imageBaseURL+d.PosterPath)
	}
	if d.BackdropPath != "" {
		meta.FanartURLs = append(meta.FanartURLs, imageBaseURL+d.BackdropPath)
	}
	if contentType == scrape.ContentTVShow {
		meta.Series = meta.Title
	}
	meta.SourceURL = "https://www.themoviedb.org/" + strings.TrimPrefix(endpoint, "/")
	return meta, nil
}

func (p *Provider) getJSON(ctx context.Context, endpoint string, params url.Values, out any) error {
	if p.apiKey != "" {
		params.Set("api_key", p.apiKey)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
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
		return fmt.Errorf("tmdb HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func contentTypeForEndpoint(endpoint string) scrape.ContentType {
	if strings.Contains(endpoint, "tv") {
		return scrape.ContentTVShow
	}
	return scrape.ContentMovie
}

func yearFromDate(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0
	}
	return y
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
