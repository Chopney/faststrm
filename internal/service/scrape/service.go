package scrape

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/db"
)

// Options Service 依赖。
type Options struct {
	Settings func() *model.Settings
	Repo     *db.ScrapeRepo
	Registry *Registry
	Refresh  func(ctx context.Context, path string) error
}

// Service 刮削编排。
type Service struct {
	opts   Options
	writer *Writer
}

// New 创建 Service。
func New(opts Options) *Service {
	return &Service{opts: opts, writer: NewWriter()}
}

// SourceInfo UI 用的来源状态。
type SourceInfo struct {
	Descriptor
	Enabled       bool   `json:"enabled"`
	Priority      int    `json:"priority"`
	Language      string `json:"language,omitempty"`
	BaseURL       string `json:"baseUrl,omitempty"`
	APIKeySet     bool   `json:"apiKeySet"`
	TokenSet      bool   `json:"tokenSet"`
	MissingConfig bool   `json:"missingConfig"`
}

// ScanResult 扫描结果。
type ScanResult struct {
	Found   int `json:"found"`
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// SearchResult 搜索响应。
type SearchResult struct {
	Item       model.ScrapeItem `json:"item"`
	Candidates []Candidate      `json:"candidates"`
	Errors     []string         `json:"errors,omitempty"`
}

// ApplyRequest 应用候选请求。
type ApplyRequest struct {
	Provider    string `json:"provider"`
	CandidateID string `json:"candidateId"`
	Overwrite   bool   `json:"overwrite"`
	WriteImages bool   `json:"writeImages"`
}

// ApplyResult 应用结果。
type ApplyResult struct {
	Item   model.ScrapeItem `json:"item"`
	Result WriteResult      `json:"result"`
}

// Detail 条目详情（含原始来源数据）。
type Detail struct {
	Item model.ScrapeItem           `json:"item"`
	Raw  map[string]json.RawMessage `json:"raw,omitempty"`
}

func (s *Service) cfg() model.ScrapeSettings {
	if s.opts.Settings == nil {
		return model.DefaultScrapeSettings()
	}
	st := s.opts.Settings()
	if st == nil {
		return model.DefaultScrapeSettings()
	}
	c := st.Scrape.Clone()
	c.Normalize()
	return c
}

// Sources 返回来源列表与配置状态。
func (s *Service) Sources() []SourceInfo {
	cfg := s.cfg()
	if s.opts.Registry == nil {
		return nil
	}
	descs := s.opts.Registry.Descriptors()
	out := make([]SourceInfo, 0, len(descs))
	for _, d := range descs {
		pc := cfg.Providers[d.ID]
		info := SourceInfo{
			Descriptor: d,
			Enabled:    pc.Enabled,
			Priority:   pc.Priority,
			Language:   pc.Language,
			BaseURL:    pc.BaseURL,
			APIKeySet:  pc.APIKey != "",
			TokenSet:   pc.Token != "",
		}
		switch d.ID {
		case "tmdb":
			info.MissingConfig = pc.APIKey == "" && pc.Token == ""
		case "remote":
			info.MissingConfig = pc.BaseURL == ""
		}
		out = append(out, info)
	}
	return out
}

// Scan 扫描配置的根目录，生成/更新待刮削条目。
func (s *Service) Scan(ctx context.Context) (ScanResult, error) {
	cfg := s.cfg()
	if !cfg.Enabled {
		return ScanResult{}, fmt.Errorf("刮削未启用，请先在刮削设置中开启")
	}
	if s.opts.Repo == nil {
		return ScanResult{}, fmt.Errorf("刮削存储未初始化")
	}
	roots := cfg.EffectiveRoots()
	if len(roots) == 0 {
		return ScanResult{}, fmt.Errorf("未配置刮削根目录")
	}
	found, err := Scan(ctx, roots)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{Found: len(found)}
	for _, f := range found {
		existing, gerr := s.opts.Repo.GetByPath(ctx, f.Path)
		if gerr != nil {
			return res, gerr
		}
		mediaType := mediaTypeFromContent(f.Query.ContentType)
		if existing != nil {
			if existing.Status == model.ScrapeStatusApplied {
				res.Skipped++
				continue
			}
			existing.Root = f.Root
			existing.MediaType = mediaType
			existing.Title = f.Query.Title
			existing.Year = f.Query.Year
			existing.Season = f.Query.Season
			existing.Episode = f.Query.Episode
			existing.Code = f.Query.Code
			if existing.Status == model.ScrapeStatusFailed {
				existing.Status = model.ScrapeStatusPending
				existing.Error = ""
			}
			if err := s.opts.Repo.Update(ctx, existing); err != nil {
				return res, err
			}
			res.Updated++
			continue
		}
		item := &model.ScrapeItem{
			ID:        uuid.NewString(),
			Root:      f.Root,
			StrmPath:  f.Path,
			MediaType: mediaType,
			Title:     f.Query.Title,
			Year:      f.Query.Year,
			Season:    f.Query.Season,
			Episode:   f.Query.Episode,
			Code:      f.Query.Code,
			Status:    model.ScrapeStatusPending,
		}
		if err := s.opts.Repo.Create(ctx, item); err != nil {
			return res, err
		}
		res.Added++
	}
	return res, nil
}

// List 分页查询条目。
func (s *Service) List(ctx context.Context, status, query string, limit, offset int) ([]model.ScrapeItem, int, error) {
	if s.opts.Repo == nil {
		return nil, 0, fmt.Errorf("刮削存储未初始化")
	}
	return s.opts.Repo.List(ctx, status, query, limit, offset)
}

// Get 读取条目详情。
func (s *Service) Get(ctx context.Context, id string) (*Detail, error) {
	if s.opts.Repo == nil {
		return nil, fmt.Errorf("刮削存储未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, nil
	}
	raw, _ := s.opts.Repo.Raw(ctx, id)
	return &Detail{Item: *item, Raw: raw}, nil
}

// Search 对条目执行多来源搜索并保存候选。
func (s *Service) Search(ctx context.Context, id string) (SearchResult, error) {
	if s.opts.Repo == nil {
		return SearchResult{}, fmt.Errorf("刮削存储未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil {
		return SearchResult{}, err
	}
	if item == nil {
		return SearchResult{}, fmt.Errorf("条目不存在")
	}
	cfg := s.cfg()
	q := Query{
		Title:       item.Title,
		Year:        item.Year,
		Season:      item.Season,
		Episode:     item.Episode,
		Code:        item.Code,
		ContentType: contentTypeFromMedia(item.MediaType),
	}

	type providerEntry struct {
		id       string
		priority int
	}
	var entries []providerEntry
	for _, d := range s.opts.Registry.Descriptors() {
		pc := cfg.Providers[d.ID]
		if !pc.Enabled {
			continue
		}
		if !supportsContent(d, q.ContentType) {
			continue
		}
		entries = append(entries, providerEntry{id: d.ID, priority: pc.Priority})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].priority < entries[j].priority })

	result := SearchResult{Item: *item}
	if s.opts.Registry == nil {
		return result, fmt.Errorf("刮削来源未初始化")
	}
	for _, e := range entries {
		provider, ok := s.opts.Registry.Build(e.id, cfg.Providers[e.id])
		if !ok {
			continue
		}
		candidates, searchErr := provider.Search(ctx, q)
		payload, _ := json.Marshal(map[string]any{
			"candidates": candidates,
			"error":      errorString(searchErr),
		})
		_ = s.opts.Repo.SaveRaw(ctx, item.ID, e.id, payload)
		if searchErr != nil {
			result.Errors = append(result.Errors, e.id+": "+searchErr.Error())
			continue
		}
		for i := range candidates {
			if candidates[i].Provider == "" {
				candidates[i].Provider = e.id
			}
		}
		result.Candidates = append(result.Candidates, candidates...)
	}

	sort.Slice(result.Candidates, func(i, j int) bool {
		return result.Candidates[i].Score > result.Candidates[j].Score
	})
	item.Error = ""
	if len(result.Candidates) > 0 {
		best := result.Candidates[0]
		item.Status = model.ScrapeStatusMatched
		item.MatchProvider = best.Provider
		item.MatchID = best.ID
		item.Confidence = best.Score
	} else {
		item.Status = model.ScrapeStatusFailed
		if len(result.Errors) > 0 {
			item.Error = strings.Join(result.Errors, "; ")
		} else {
			item.Error = "未找到候选"
		}
	}
	if err := s.opts.Repo.Update(ctx, item); err != nil {
		return result, err
	}
	result.Item = *item
	return result, nil
}

// Apply 拉取候选详情并写出 NFO/图片。
func (s *Service) Apply(ctx context.Context, id string, req ApplyRequest) (ApplyResult, error) {
	if s.opts.Repo == nil {
		return ApplyResult{}, fmt.Errorf("刮削存储未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil {
		return ApplyResult{}, err
	}
	if item == nil {
		return ApplyResult{}, fmt.Errorf("条目不存在")
	}
	providerID := strings.TrimSpace(req.Provider)
	if providerID == "" {
		providerID = item.MatchProvider
	}
	candidateID := strings.TrimSpace(req.CandidateID)
	if candidateID == "" {
		candidateID = item.MatchID
	}
	if providerID == "" || candidateID == "" {
		return ApplyResult{}, fmt.Errorf("缺少 provider/candidateId")
	}
	if s.opts.Registry == nil {
		return ApplyResult{}, fmt.Errorf("刮削来源未初始化")
	}
	candidate, err := s.findCandidate(ctx, id, providerID, candidateID)
	if err != nil {
		return ApplyResult{}, err
	}
	cfg := s.cfg()
	provider, ok := s.opts.Registry.Build(providerID, cfg.Providers[providerID])
	if !ok {
		return ApplyResult{}, fmt.Errorf("未知来源: %s", providerID)
	}
	meta, err := provider.Fetch(ctx, candidate)
	if err != nil {
		item.Status = model.ScrapeStatusFailed
		item.Error = err.Error()
		_ = s.opts.Repo.Update(ctx, item)
		return ApplyResult{}, err
	}
	writePolicy := cfg.WritePolicy
	if req.Overwrite {
		writePolicy = model.ScrapeWritePolicyOverwrite
	}
	written, err := s.writer.Write(ctx, *item, meta, WriteOptions{
		WritePolicy:    writePolicy,
		Naming:         cfg.NFONaming,
		DownloadImages: cfg.DownloadImages && req.WriteImages,
		ImageTypes:     cfg.ImageTypes,
	})
	if err != nil {
		item.Status = model.ScrapeStatusFailed
		item.Error = err.Error()
		_ = s.opts.Repo.Update(ctx, item)
		return ApplyResult{}, err
	}
	if writePolicy == model.ScrapeWritePolicyPreviewOnly {
		item.Status = model.ScrapeStatusMatched
		item.Error = "仅预览：未写入文件"
		item.NFOPath = ""
		if err := s.opts.Repo.Update(ctx, item); err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{Item: *item, Result: written}, nil
	}
	item.Status = model.ScrapeStatusApplied
	item.MatchProvider = providerID
	item.MatchID = candidateID
	item.Confidence = candidate.Score
	item.NFOPath = written.NFOPath
	if len(written.ImagePaths) > 0 {
		item.PosterPath = written.ImagePaths[0]
	}
	item.Error = ""
	if err := s.opts.Repo.Update(ctx, item); err != nil {
		return ApplyResult{}, err
	}
	if cfg.RefreshEmby && s.opts.Refresh != nil && written.NFOPath != "" {
		_ = s.opts.Refresh(ctx, written.NFOPath)
	}
	return ApplyResult{Item: *item, Result: written}, nil
}

// Skip 跳过条目。
func (s *Service) Skip(ctx context.Context, id string) error {
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if item == nil {
		return fmt.Errorf("条目不存在")
	}
	item.Status = model.ScrapeStatusSkipped
	item.Error = ""
	return s.opts.Repo.Update(ctx, item)
}

// Stats 队列统计。
func (s *Service) Stats(ctx context.Context) (model.ScrapeStats, error) {
	if s.opts.Repo == nil {
		return model.ScrapeStats{}, fmt.Errorf("刮削存储未初始化")
	}
	return s.opts.Repo.Stats(ctx)
}

func (s *Service) findCandidate(ctx context.Context, itemID, providerID, candidateID string) (Candidate, error) {
	raw, err := s.opts.Repo.Raw(ctx, itemID)
	if err != nil {
		return Candidate{}, err
	}
	payload, ok := raw[providerID]
	if !ok {
		return Candidate{}, fmt.Errorf("来源 %s 没有搜索结果，请重新搜索", providerID)
	}
	var data struct {
		Candidates []Candidate `json:"candidates"`
	}
	if err := json.Unmarshal(payload, &data); err != nil {
		return Candidate{}, fmt.Errorf("解析来源结果失败: %w", err)
	}
	for _, c := range data.Candidates {
		if c.ID == candidateID {
			if c.Provider == "" {
				c.Provider = providerID
			}
			return c, nil
		}
	}
	return Candidate{}, fmt.Errorf("候选不存在，请重新搜索")
}

func mediaTypeFromContent(ct ContentType) string {
	switch ct {
	case ContentAdult:
		return model.ScrapeMediaTypeAdult
	case ContentTVShow:
		return model.ScrapeMediaTypeTVShow
	case ContentEpisode:
		return model.ScrapeMediaTypeEpisode
	default:
		return model.ScrapeMediaTypeMovie
	}
}

func contentTypeFromMedia(mt string) ContentType {
	switch mt {
	case model.ScrapeMediaTypeAdult:
		return ContentAdult
	case model.ScrapeMediaTypeTVShow:
		return ContentTVShow
	case model.ScrapeMediaTypeEpisode:
		return ContentEpisode
	default:
		return ContentMovie
	}
}

func supportsContent(d Descriptor, ct ContentType) bool {
	for _, c := range d.ContentTypes {
		if c == ct {
			return true
		}
	}
	return false
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
