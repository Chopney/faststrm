package scrape

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/db"
	"github.com/wabisabi926/faststrm/internal/service/sse"
)

// Options Service 依赖。
type Options struct {
	Settings func() *model.Settings
	Repo     *db.ScrapeRepo
	Jobs     *db.ScrapeJobRepo
	Registry *Registry
	Refresh  func(ctx context.Context, path string) error
}

// Service 刮削编排。
type Service struct {
	opts    Options
	writer  *Writer
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

// New 创建 Service。
func New(opts Options) *Service {
	return &Service{opts: opts, writer: NewWriter(), cancels: make(map[string]context.CancelFunc)}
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
	Found    int `json:"found"`
	Added    int `json:"added"`
	Updated  int `json:"updated"`
	Skipped  int `json:"skipped"`
	Imported int `json:"imported"`
}

// SearchResult 搜索响应。
type SearchResult struct {
	Item       model.ScrapeItem `json:"item"`
	Candidates []Candidate      `json:"candidates"`
	Errors     []string         `json:"errors,omitempty"`
}

// ApplyRequest 应用候选请求。
type ApplyRequest struct {
	Provider     string            `json:"provider"`
	CandidateID  string            `json:"candidateId"`
	Overwrite    bool              `json:"overwrite"`
	WriteImages  bool              `json:"writeImages"`
	FieldSources map[string]string `json:"fieldSources,omitempty"`
}

// rawEntry 单个来源在 scrape_raw 中的结构：候选 + 可选的详情。
type rawEntry struct {
	Candidates []Candidate `json:"candidates"`
	Metadata   *Metadata   `json:"metadata,omitempty"`
	Error      string      `json:"error,omitempty"`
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

// LibraryItem 媒体库条目（含已保存的完整元数据）。
type LibraryItem struct {
	Item      model.ScrapeItem `json:"item"`
	Metadata  *Metadata        `json:"metadata,omitempty"`
	SourceURL string           `json:"sourceUrl,omitempty"`
	PosterURL string           `json:"posterUrl,omitempty"`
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
		imported := readExistingNFO(f.Path, mediaType)
		if existing != nil {
			if existing.Status == model.ScrapeStatusApplied {
				// 已标记刮削但早期版本没有保存元数据时，补导入一次，便于媒体库展示。
				if imported != nil {
					payload, _, _ := s.opts.Repo.GetMetadata(ctx, existing.ID)
					if len(payload) == 0 {
						applyImportedNFO(existing, imported)
						if err := s.saveMetadata(ctx, existing.ID, imported.Metadata); err != nil {
							return res, err
						}
						if err := s.opts.Repo.Update(ctx, existing); err != nil {
							return res, err
						}
						res.Imported++
					}
				}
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
			if imported != nil {
				applyImportedNFO(existing, imported)
				if err := s.saveMetadata(ctx, existing.ID, imported.Metadata); err != nil {
					return res, err
				}
				if err := s.opts.Repo.Update(ctx, existing); err != nil {
					return res, err
				}
				res.Imported++
				res.Updated++
				continue
			}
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
		if imported != nil {
			applyImportedNFO(item, imported)
		}
		if err := s.opts.Repo.Create(ctx, item); err != nil {
			return res, err
		}
		if imported != nil {
			if err := s.saveMetadata(ctx, item.ID, imported.Metadata); err != nil {
				return res, err
			}
			res.Imported++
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
		payload, _ := json.Marshal(rawEntry{
			Candidates: candidates,
			Error:      errorString(searchErr),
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

// Compare 拉取各来源最佳候选详情并生成字段级对比。
func (s *Service) Compare(ctx context.Context, id string) (CompareResult, error) {
	if s.opts.Repo == nil || s.opts.Registry == nil {
		return CompareResult{}, fmt.Errorf("刮削服务未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil {
		return CompareResult{}, err
	}
	if item == nil {
		return CompareResult{}, fmt.Errorf("条目不存在")
	}
	cfg := s.cfg()
	contentType := contentTypeFromMedia(item.MediaType)
	raw, err := s.opts.Repo.Raw(ctx, id)
	if err != nil {
		return CompareResult{}, err
	}

	type entry struct {
		id       string
		priority int
		raw      rawEntry
	}
	var entries []entry
	for _, d := range s.opts.Registry.Descriptors() {
		pc := cfg.Providers[d.ID]
		if !pc.Enabled || !supportsContent(d, contentType) {
			continue
		}
		payload, ok := raw[d.ID]
		if !ok {
			continue
		}
		var re rawEntry
		if err := json.Unmarshal(payload, &re); err != nil || len(re.Candidates) == 0 {
			continue
		}
		entries = append(entries, entry{id: d.ID, priority: pc.Priority, raw: re})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].priority == entries[j].priority {
			return entries[i].id < entries[j].id
		}
		return entries[i].priority < entries[j].priority
	})

	result := CompareResult{Item: *item, Sources: map[string]*Metadata{}}
	for _, e := range entries {
		candidate := e.raw.Candidates[0]
		if item.MatchProvider == e.id && item.MatchID != "" {
			for _, c := range e.raw.Candidates {
				if c.ID == item.MatchID {
					candidate = c
					break
				}
			}
		}
		provider, ok := s.opts.Registry.Build(e.id, cfg.Providers[e.id])
		if !ok {
			continue
		}
		meta, fetchErr := provider.Fetch(ctx, candidate)
		if fetchErr != nil {
			e.raw.Error = fetchErr.Error()
			payload, _ := json.Marshal(e.raw)
			_ = s.opts.Repo.SaveRaw(ctx, id, e.id, payload)
			result.Errors = append(result.Errors, e.id+": "+fetchErr.Error())
			continue
		}
		e.raw.Metadata = meta
		e.raw.Error = ""
		payload, _ := json.Marshal(e.raw)
		_ = s.opts.Repo.SaveRaw(ctx, id, e.id, payload)
		result.Sources[e.id] = meta
		result.Order = append(result.Order, e.id)
	}
	if len(result.Sources) == 0 {
		return result, fmt.Errorf("没有可对比的来源详情，请先搜索并检查来源配置")
	}
	result.Merged = MergeMetadata(result.Sources, result.Order)
	result.Fields = buildCompareFields(result.Sources, result.Order)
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
	if len(req.FieldSources) > 0 {
		if sources, order := s.loadSourceMetadata(ctx, id, cfg); len(sources) > 1 {
			merged := MergeMetadata(sources, order)
			meta = SelectMetadata(merged, sources, req.FieldSources)
		}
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
		_ = s.saveMetadata(ctx, item.ID, meta)
		if err := s.opts.Repo.Update(ctx, item); err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{Item: *item, Result: written}, nil
	}
	if err := s.saveMetadata(ctx, item.ID, meta); err != nil {
		return ApplyResult{}, err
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

// Library 媒体库列表：条目 + 已保存的完整元数据。
func (s *Service) Library(ctx context.Context, status, query, sortBy string, since int64, limit, offset int) ([]LibraryItem, int, error) {
	if s.opts.Repo == nil {
		return nil, 0, fmt.Errorf("刮削存储未初始化")
	}
	items, total, err := s.opts.Repo.ListLibrary(ctx, status, query, sortBy, since, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	records, err := s.opts.Repo.ListMetadata(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]LibraryItem, 0, len(items))
	for _, item := range items {
		entry := LibraryItem{Item: item}
		if rec, ok := records[item.ID]; ok && len(rec.Payload) > 0 {
			var meta Metadata
			if json.Unmarshal(rec.Payload, &meta) == nil {
				entry.Metadata = &meta
				entry.SourceURL = rec.SourceURL
				if item.PosterPath != "" || len(meta.PosterURLs) > 0 {
					entry.PosterURL = "/api/scrape/asset?id=" + item.ID
				}
			}
		}
		out = append(out, entry)
	}
	return out, total, nil
}

// GetLibraryItem 单个媒体库条目。
func (s *Service) GetLibraryItem(ctx context.Context, id string) (*LibraryItem, error) {
	if s.opts.Repo == nil {
		return nil, fmt.Errorf("刮削存储未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil || item == nil {
		return nil, err
	}
	out := &LibraryItem{Item: *item}
	if meta, sourceURL := s.loadMetadata(ctx, item.ID); meta != nil {
		out.Metadata = meta
		out.SourceURL = sourceURL
		if item.PosterPath != "" || len(meta.PosterURLs) > 0 {
			out.PosterURL = "/api/scrape/asset?id=" + item.ID
		}
	}
	return out, nil
}

// UpdateMetadata 保存手工编辑的元数据，并按需写 NFO/图片。
func (s *Service) UpdateMetadata(ctx context.Context, id string, meta *Metadata, writeNFO, writeImages, overwrite bool) (*LibraryItem, error) {
	if s.opts.Repo == nil {
		return nil, fmt.Errorf("刮削存储未初始化")
	}
	if meta == nil || strings.TrimSpace(meta.Title) == "" {
		return nil, fmt.Errorf("标题不能为空")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil || item == nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("条目不存在")
	}
	cfg := s.cfg()
	written := WriteResult{}
	if writeNFO {
		writePolicy := cfg.WritePolicy
		if overwrite || writePolicy == model.ScrapeWritePolicyPreviewOnly {
			writePolicy = model.ScrapeWritePolicyOverwrite
		}
		written, err = s.writer.Write(ctx, *item, meta, WriteOptions{
			WritePolicy:    writePolicy,
			Naming:         cfg.NFONaming,
			DownloadImages: cfg.DownloadImages && writeImages,
			ImageTypes:     cfg.ImageTypes,
		})
		if err != nil {
			return nil, err
		}
	}
	if err := s.saveMetadata(ctx, item.ID, meta); err != nil {
		return nil, err
	}
	item.Title = meta.Title
	item.Year = meta.Year
	item.Code = meta.Code
	item.MatchProvider = meta.Provider
	item.MatchID = meta.ProviderID
	item.Confidence = 1
	item.Error = ""
	if writeNFO {
		item.Status = model.ScrapeStatusApplied
		item.NFOPath = written.NFOPath
		if len(written.ImagePaths) > 0 {
			item.PosterPath = written.ImagePaths[0]
		}
	} else {
		item.Status = model.ScrapeStatusMatched
	}
	if err := s.opts.Repo.Update(ctx, item); err != nil {
		return nil, err
	}
	if writeNFO && cfg.RefreshEmby && s.opts.Refresh != nil && written.NFOPath != "" {
		_ = s.opts.Refresh(ctx, written.NFOPath)
	}
	return s.GetLibraryItem(ctx, id)
}

// RescrapeURL 用受支持的详情页 URL 重新刮削条目。
func (s *Service) RescrapeURL(ctx context.Context, id, rawURL string) (*LibraryItem, error) {
	if s.opts.Repo == nil || s.opts.Registry == nil {
		return nil, fmt.Errorf("刮削服务未初始化")
	}
	item, err := s.opts.Repo.Get(ctx, id)
	if err != nil || item == nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("条目不存在")
	}
	cfg := s.cfg()
	resolution, err := ResolveSourceURL(rawURL, cfg, s.opts.Registry)
	if err != nil {
		return nil, err
	}
	provider, ok := s.opts.Registry.Build(resolution.Provider, cfg.Providers[resolution.Provider])
	if !ok {
		return nil, fmt.Errorf("来源未注册: %s", resolution.Provider)
	}
	meta, err := provider.Fetch(ctx, resolution.Candidate)
	if err != nil {
		item.Status = model.ScrapeStatusFailed
		item.Error = err.Error()
		_ = s.opts.Repo.Update(ctx, item)
		return nil, err
	}
	if meta.SourceURL == "" {
		meta.SourceURL = strings.TrimSpace(rawURL)
	}
	if err := s.saveMetadata(ctx, item.ID, meta); err != nil {
		return nil, err
	}
	item.Status = model.ScrapeStatusMatched
	item.MatchProvider = resolution.Provider
	item.MatchID = resolution.Candidate.ID
	item.Title = meta.Title
	item.Year = meta.Year
	item.Code = meta.Code
	item.Confidence = 1
	item.Error = ""
	if err := s.opts.Repo.Update(ctx, item); err != nil {
		return nil, err
	}
	return s.GetLibraryItem(ctx, id)
}

func (s *Service) saveMetadata(ctx context.Context, itemID string, meta *Metadata) error {
	payload, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return s.opts.Repo.SaveMetadata(ctx, itemID, payload, meta.SourceURL)
}

func (s *Service) loadMetadata(ctx context.Context, itemID string) (*Metadata, string) {
	payload, sourceURL, err := s.opts.Repo.GetMetadata(ctx, itemID)
	if err != nil || len(payload) == 0 {
		return nil, ""
	}
	var meta Metadata
	if err := json.Unmarshal(payload, &meta); err != nil {
		return nil, ""
	}
	return &meta, sourceURL
}

func (s *Service) loadSourceMetadata(ctx context.Context, itemID string, cfg model.ScrapeSettings) (map[string]*Metadata, []string) {
	raw, err := s.opts.Repo.Raw(ctx, itemID)
	if err != nil {
		return nil, nil
	}
	sources := map[string]*Metadata{}
	priorities := map[string]int{}
	for pid, payload := range raw {
		var entry rawEntry
		if err := json.Unmarshal(payload, &entry); err != nil || entry.Metadata == nil {
			continue
		}
		sources[pid] = entry.Metadata
		priorities[pid] = cfg.Providers[pid].Priority
	}
	return sources, sortProviderOrder(priorities)
}

// PreviewCandidate 按需拉取单个候选的详情，用于候选卡片缩略图。
func (s *Service) PreviewCandidate(ctx context.Context, itemID, providerID, candidateID string) (Candidate, error) {
	if s.opts.Registry == nil {
		return Candidate{}, fmt.Errorf("刮削来源未初始化")
	}
	candidate, err := s.findCandidate(ctx, itemID, providerID, candidateID)
	if err != nil {
		return Candidate{}, err
	}
	cfg := s.cfg()
	provider, ok := s.opts.Registry.Build(providerID, cfg.Providers[providerID])
	if !ok {
		return Candidate{}, fmt.Errorf("来源未注册: %s", providerID)
	}
	meta, err := provider.Fetch(ctx, candidate)
	if err != nil {
		return Candidate{}, err
	}
	if candidate.Title == "" && meta.Title != "" {
		candidate.Title = meta.Title
	}
	if len(meta.PosterURLs) > 0 {
		candidate.PosterURL = "/api/scrape/image?url=" + url.QueryEscape(meta.PosterURLs[0])
	}
	return candidate, nil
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
	var data rawEntry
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

// BatchRequest 创建批量刮削任务的参数。
type BatchRequest struct {
	Mode        string `json:"mode"`
	Status      string `json:"status"`
	Limit       int    `json:"limit"`
	Overwrite   bool   `json:"overwrite"`
	WriteImages bool   `json:"writeImages"`
}

// StartBatch 创建并启动一个后台批量任务，立即返回任务快照。
func (s *Service) StartBatch(ctx context.Context, req BatchRequest) (*model.ScrapeJob, error) {
	if s.opts.Repo == nil || s.opts.Jobs == nil {
		return nil, fmt.Errorf("刮削存储未初始化")
	}
	cfg := s.cfg()
	if !cfg.Enabled {
		return nil, fmt.Errorf("刮削未启用")
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = model.ScrapeJobModeAuto
	}
	if mode != model.ScrapeJobModeAuto && mode != model.ScrapeJobModeSearch {
		return nil, fmt.Errorf("mode 必须是 auto 或 search")
	}
	req.Mode = mode
	limit := req.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 2000 {
		limit = 2000
	}
	items, err := s.opts.Repo.ListForBatch(ctx, strings.TrimSpace(req.Status), limit)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("没有待处理的刮削条目")
	}
	job := &model.ScrapeJob{
		ID:     uuid.NewString(),
		Mode:   mode,
		Status: model.ScrapeJobStatusQueued,
		Total:  len(items),
	}
	if err := s.opts.Jobs.Create(ctx, job); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancels[job.ID] = cancel
	s.mu.Unlock()
	snapshot := *job
	go s.runBatch(runCtx, job, items, req)
	return &snapshot, nil
}

// HasActiveBatch 是否有运行中的批量任务。
func (s *Service) HasActiveBatch() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.cancels) > 0
}

// CancelBatch 取消运行中的批量任务。
func (s *Service) CancelBatch(id string) error {
	s.mu.Lock()
	cancel := s.cancels[id]
	s.mu.Unlock()
	if cancel == nil {
		return fmt.Errorf("任务不在运行")
	}
	cancel()
	return nil
}

// GetBatch 读取任务。
func (s *Service) GetBatch(ctx context.Context, id string) (*model.ScrapeJob, error) {
	if s.opts.Jobs == nil {
		return nil, fmt.Errorf("刮削任务存储未初始化")
	}
	return s.opts.Jobs.Get(ctx, id)
}

// ListBatches 列出最近任务。
func (s *Service) ListBatches(ctx context.Context, limit int) ([]model.ScrapeJob, error) {
	if s.opts.Jobs == nil {
		return nil, fmt.Errorf("刮削任务存储未初始化")
	}
	return s.opts.Jobs.List(ctx, limit)
}

// RecoverBatches 服务启动时把中断任务标记失败。
func (s *Service) RecoverBatches(ctx context.Context) error {
	if s.opts.Jobs == nil {
		return nil
	}
	return s.opts.Jobs.FailRunning(ctx)
}

type batchOutcome int

const (
	batchSucceeded batchOutcome = iota
	batchFailed
	batchSkipped
)

func (s *Service) runBatch(ctx context.Context, job *model.ScrapeJob, items []model.ScrapeItem, req BatchRequest) {
	defer func() {
		s.mu.Lock()
		delete(s.cancels, job.ID)
		s.mu.Unlock()
	}()

	cfg := s.cfg()
	server := sse.GetServer()
	now := time.Now().UnixMilli()

	var jobMu sync.Mutex
	job.Status = model.ScrapeJobStatusRunning
	job.StartedAt = now
	job.UpdatedAt = now
	_ = s.opts.Jobs.Update(context.Background(), job)
	server.EmitLog(job.ID, "info", fmt.Sprintf("批量刮削开始：%d 条，模式 %s，并发 %d", job.Total, job.Mode, cfg.Concurrency))

	workers := cfg.Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > 8 {
		workers = 8
	}
	if workers > len(items) {
		workers = len(items)
	}

	ch := make(chan model.ScrapeItem)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range ch {
				if ctx.Err() != nil {
					return
				}
				outcome, err := s.processBatchItem(ctx, item, req, cfg)
				jobMu.Lock()
				job.Processed++
				job.Current = item.Title
				switch outcome {
				case batchSucceeded:
					job.Succeeded++
				case batchFailed:
					job.Failed++
					if err != nil {
						job.Error = err.Error()
					}
				case batchSkipped:
					job.Skipped++
				}
				processed := job.Processed
				total := job.Total
				succeeded := job.Succeeded
				failed := job.Failed
				skipped := job.Skipped
				current := job.Current
				job.UpdatedAt = time.Now().UnixMilli()
				_ = s.opts.Jobs.Update(context.Background(), job)
				jobMu.Unlock()

				pct := 0.0
				if total > 0 {
					pct = float64(processed) / float64(total) * 100
				}
				server.EmitProgress(sse.ProgressPayload{
					TaskID:         job.ID,
					OverallPercent: fmt.Sprintf("%.2f", pct),
					Stage:          "scraping",
					StageDetail:    fmt.Sprintf("已处理 %d/%d（成功 %d，失败 %d，跳过 %d）", processed, total, succeeded, failed, skipped),
				})
				if err != nil {
					server.EmitLog(job.ID, "warn", fmt.Sprintf("%s: %v", current, err))
				}
			}
		}()
	}

feed:
	for _, item := range items {
		select {
		case <-ctx.Done():
			break feed
		case ch <- item:
		}
	}
	close(ch)
	wg.Wait()

	jobMu.Lock()
	job.Current = ""
	job.EndedAt = time.Now().UnixMilli()
	job.UpdatedAt = job.EndedAt
	status := model.ScrapeJobStatusCompleted
	if ctx.Err() != nil {
		status = model.ScrapeJobStatusCancelled
	} else if job.Succeeded == 0 && job.Failed > 0 {
		status = model.ScrapeJobStatusFailed
	}
	job.Status = status
	_ = s.opts.Jobs.Update(context.Background(), job)
	final := *job
	jobMu.Unlock()

	server.EmitComplete(sse.CompletePayload{
		TaskID:     final.ID,
		Status:     final.Status,
		TotalFiles: final.Total,
		DurationMs: final.EndedAt - final.StartedAt,
		Error:      final.Error,
	})
}

func (s *Service) processBatchItem(ctx context.Context, item model.ScrapeItem, req BatchRequest, cfg model.ScrapeSettings) (batchOutcome, error) {
	res, err := s.Search(ctx, item.ID)
	if err != nil {
		return batchFailed, err
	}
	if len(res.Candidates) == 0 {
		return batchFailed, fmt.Errorf("未找到候选")
	}
	if req.Mode != model.ScrapeJobModeAuto {
		return batchSucceeded, nil
	}
	best := res.Candidates[0]
	if best.Score < cfg.AutoApplyThreshold {
		return batchSkipped, nil
	}
	_, err = s.Apply(ctx, item.ID, ApplyRequest{
		Provider:    best.Provider,
		CandidateID: best.ID,
		Overwrite:   req.Overwrite,
		WriteImages: req.WriteImages,
	})
	if err != nil {
		return batchFailed, err
	}
	return batchSucceeded, nil
}
