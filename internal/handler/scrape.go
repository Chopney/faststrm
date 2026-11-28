package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest/httpx"

	"github.com/wabisabi926/faststrm/internal/model"
	"github.com/wabisabi926/faststrm/internal/service/scrape"
	"github.com/wabisabi926/faststrm/internal/service/store"
)

// ScrapeDeps 刮削 handler 依赖。
type ScrapeDeps struct {
	SettingsStore   *store.SettingsStore
	Settings        func() *model.Settings
	Service         *scrape.Service
	OnSettingsSaved func(*model.Settings)
}

// MaskScrapeSettings 返回脱敏副本（Provider APIKey/Token 不回明文）。
func MaskScrapeSettings(s model.ScrapeSettings) model.ScrapeSettings {
	out := s.Clone()
	if out.Providers == nil {
		return out
	}
	for id, p := range out.Providers {
		p.APIKey = maskAPIKey(p.APIKey)
		p.Token = maskAPIKey(p.Token)
		out.Providers[id] = p
	}
	return out
}

// HandleScrapeSourcesGET GET /api/scrape/sources
func HandleScrapeSourcesGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusOK, map[string]any{"sources": []any{}})
			return
		}
		httpx.WriteJson(w, http.StatusOK, map[string]any{"sources": deps.Service.Sources()})
	}
}

// HandleScrapeSettingsGET GET /api/scrape/settings
func HandleScrapeSettingsGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.SettingsStore == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "配置存储未初始化"})
			return
		}
		settings, err := deps.SettingsStore.ReadSettings()
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "读取配置失败"})
			return
		}
		sc := settings.Scrape.Clone()
		sc.Normalize()
		writeScrapeSettingsResponse(w, deps, sc)
	}
}

func writeScrapeSettingsResponse(w http.ResponseWriter, deps ScrapeDeps, sc model.ScrapeSettings) {
	var sources any = []any{}
	if deps.Service != nil {
		sources = deps.Service.Sources()
	}
	httpx.WriteJson(w, http.StatusOK, map[string]any{
		"settings": MaskScrapeSettings(sc),
		"sources":  sources,
	})
}

type scrapeProviderPatch struct {
	Enabled  *bool              `json:"enabled"`
	Priority *int               `json:"priority"`
	Language *string            `json:"language"`
	APIKey   *string            `json:"apiKey"`
	Token    *string            `json:"token"`
	BaseURL  *string            `json:"baseUrl"`
	Options  *map[string]string `json:"options"`
}

type scrapeSettingsPatch struct {
	Enabled            *bool                           `json:"enabled"`
	Roots              *[]string                       `json:"roots"`
	WritePolicy        *string                         `json:"writePolicy"`
	NFONaming          *string                         `json:"nfoNaming"`
	DownloadImages     *bool                           `json:"downloadImages"`
	ImageTypes         *[]string                       `json:"imageTypes"`
	AutoSearch         *bool                           `json:"autoSearch"`
	AutoApply          *bool                           `json:"autoApply"`
	AutoApplyThreshold *float64                        `json:"autoApplyThreshold"`
	Concurrency        *int                            `json:"concurrency"`
	RefreshEmby        *bool                           `json:"refreshEmby"`
	Schedule           *model.ScrapeSchedule           `json:"schedule"`
	Providers          map[string]*scrapeProviderPatch `json:"providers"`
}

// HandleScrapeSettingsPOST POST /api/scrape/settings
func HandleScrapeSettingsPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.SettingsStore == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "配置存储未初始化"})
			return
		}
		var body scrapeSettingsPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
			return
		}
		if msg := validateScrapePatch(&body); msg != "" {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": msg})
			return
		}
		saved, err := deps.SettingsStore.Update(func(settings *model.Settings) error {
			sc := &settings.Scrape
			if body.Enabled != nil {
				sc.Enabled = *body.Enabled
			}
			if body.Roots != nil {
				sc.Roots = normalizeRoots(*body.Roots)
			}
			if body.WritePolicy != nil {
				sc.WritePolicy = strings.TrimSpace(*body.WritePolicy)
			}
			if body.NFONaming != nil {
				sc.NFONaming = strings.TrimSpace(*body.NFONaming)
			}
			if body.DownloadImages != nil {
				sc.DownloadImages = *body.DownloadImages
			}
			if body.ImageTypes != nil {
				sc.ImageTypes = append([]string(nil), (*body.ImageTypes)...)
			}
			if body.AutoSearch != nil {
				sc.AutoSearch = *body.AutoSearch
			}
			if body.AutoApply != nil {
				sc.AutoApply = *body.AutoApply
			}
			if body.AutoApplyThreshold != nil {
				sc.AutoApplyThreshold = *body.AutoApplyThreshold
			}
			if body.Concurrency != nil {
				sc.Concurrency = *body.Concurrency
			}
			if body.RefreshEmby != nil {
				sc.RefreshEmby = *body.RefreshEmby
			}
			if body.Schedule != nil {
				lastRunAt := sc.Schedule.LastRunAt
				sc.Schedule = *body.Schedule
				sc.Schedule.Weekdays = append([]int{}, body.Schedule.Weekdays...)
				sc.Schedule.LastRunAt = lastRunAt
			}
			if sc.Providers == nil {
				sc.Providers = map[string]model.ScrapeProviderConfig{}
			}
			for id, patch := range body.Providers {
				if patch == nil {
					continue
				}
				cur := sc.Providers[id]
				if patch.Enabled != nil {
					cur.Enabled = *patch.Enabled
				}
				if patch.Priority != nil {
					cur.Priority = *patch.Priority
				}
				if patch.Language != nil {
					cur.Language = strings.TrimSpace(*patch.Language)
				}
				if patch.BaseURL != nil {
					cur.BaseURL = strings.TrimSpace(*patch.BaseURL)
				}
				if patch.APIKey != nil {
					cur.APIKey = mergeSecret(cur.APIKey, *patch.APIKey)
				}
				if patch.Token != nil {
					cur.Token = mergeSecret(cur.Token, *patch.Token)
				}
				if patch.Options != nil {
					cur.Options = *patch.Options
				}
				sc.Providers[id] = cur
			}
			sc.Configured = true
			sc.Normalize()
			return nil
		})
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "保存配置失败: " + err.Error()})
			return
		}
		if deps.OnSettingsSaved != nil {
			deps.OnSettingsSaved(saved)
		}
		writeScrapeSettingsResponse(w, deps, saved.Scrape)
	}
}

func validateScrapePatch(p *scrapeSettingsPatch) string {
	if p == nil {
		return ""
	}
	if p.WritePolicy != nil {
		switch strings.TrimSpace(*p.WritePolicy) {
		case model.ScrapeWritePolicyFillMissing, model.ScrapeWritePolicyOverwrite, model.ScrapeWritePolicyPreviewOnly:
		default:
			return "writePolicy 必须是 fill_missing / overwrite / preview_only"
		}
	}
	if p.NFONaming != nil {
		switch strings.TrimSpace(*p.NFONaming) {
		case model.ScrapeNamingAuto, model.ScrapeNamingFolder, model.ScrapeNamingPerFile:
		default:
			return "nfoNaming 必须是 auto / folder / per_file"
		}
	}
	if p.Concurrency != nil && (*p.Concurrency < 1 || *p.Concurrency > 8) {
		return "concurrency 必须在 1-8 之间"
	}
	if p.AutoApplyThreshold != nil && (*p.AutoApplyThreshold < 0 || *p.AutoApplyThreshold > 1) {
		return "autoApplyThreshold 必须在 0-1 之间"
	}
	if p.Roots != nil {
		for _, root := range *p.Roots {
			root = strings.TrimSpace(root)
			if root == "" {
				continue
			}
			if !filepath.IsAbs(root) {
				return "刮削根目录必须是绝对路径: " + root
			}
		}
	}
	if p.Schedule != nil {
		switch p.Schedule.Mode {
		case "interval", "daily", "weekly":
		default:
			return "schedule.mode 必须是 interval/daily/weekly"
		}
		if p.Schedule.Mode == "interval" && p.Schedule.IntervalMinutes < 5 {
			return "schedule.intervalMinutes 不能小于 5"
		}
		if p.Schedule.Mode != "interval" {
			if _, err := time.Parse("15:04", p.Schedule.Time); err != nil {
				return "schedule.time 必须是 HH:MM"
			}
		}
		for _, d := range p.Schedule.Weekdays {
			if d < 0 || d > 6 {
				return "schedule.weekdays 必须是 0-6"
			}
		}
	}
	return ""
}

func normalizeRoots(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, root := range in {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		root = filepath.Clean(root)
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		out = append(out, root)
	}
	return out
}

func mergeSecret(current, submitted string) string {
	submitted = strings.TrimSpace(submitted)
	if strings.Contains(submitted, "*") {
		return current // 前端回传的掩码值，保持原密钥
	}
	return submitted
}

// HandleScrapeScanPOST POST /api/scrape/scan
func HandleScrapeScanPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		res, err := deps.Service.Scan(r.Context())
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, res)
	}
}

// HandleScrapeItemsGET GET /api/scrape/items?status=&q=&limit=&offset=
func HandleScrapeItemsGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusOK, map[string]any{"items": []any{}, "total": 0})
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		items, total, err := deps.Service.List(r.Context(), q.Get("status"), q.Get("q"), limit, offset)
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if items == nil {
			items = []model.ScrapeItem{}
		}
		httpx.WriteJson(w, http.StatusOK, map[string]any{"items": items, "total": total})
	}
}

// HandleScrapeItemGET GET /api/scrape/item?id=
func HandleScrapeItemGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		detail, err := deps.Service.Get(r.Context(), id)
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if detail == nil {
			httpx.WriteJson(w, http.StatusNotFound, map[string]string{"error": "条目不存在"})
			return
		}
		httpx.WriteJson(w, http.StatusOK, detail)
	}
}

type scrapeIDBody struct {
	ID string `json:"id"`
}

// HandleScrapeSearchPOST POST /api/scrape/search {id}
func HandleScrapeSearchPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeIDBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		res, err := deps.Service.Search(r.Context(), strings.TrimSpace(body.ID))
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, res)
	}
}

type scrapeApplyBody struct {
	ID           string            `json:"id"`
	Provider     string            `json:"provider"`
	CandidateID  string            `json:"candidateId"`
	Overwrite    bool              `json:"overwrite"`
	WriteImages  *bool             `json:"writeImages"`
	FieldSources map[string]string `json:"fieldSources"`
}

// HandleScrapeApplyPOST POST /api/scrape/apply
func HandleScrapeApplyPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeApplyBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		writeImages := true
		if body.WriteImages != nil {
			writeImages = *body.WriteImages
		}
		res, err := deps.Service.Apply(r.Context(), strings.TrimSpace(body.ID), scrape.ApplyRequest{
			Provider:     body.Provider,
			CandidateID:  body.CandidateID,
			Overwrite:    body.Overwrite,
			WriteImages:  writeImages,
			FieldSources: body.FieldSources,
		})
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, res)
	}
}

// HandleScrapeComparePOST POST /api/scrape/compare {id}
func HandleScrapeComparePOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeIDBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		res, err := deps.Service.Compare(r.Context(), strings.TrimSpace(body.ID))
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, res)
	}
}

// HandleScrapeLibraryGET GET /api/scrape/library?status=&q=&limit=&offset=
func HandleScrapeLibraryGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusOK, map[string]any{"items": []any{}, "total": 0})
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		since, _ := strconv.ParseInt(q.Get("since"), 10, 64)
		items, total, err := deps.Service.Library(r.Context(), q.Get("status"), q.Get("q"), q.Get("sort"), since, limit, offset)
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if items == nil {
			items = []scrape.LibraryItem{}
		}
		httpx.WriteJson(w, http.StatusOK, map[string]any{"items": items, "total": total})
	}
}

// HandleScrapeLibraryItemGET GET /api/scrape/library/item?id=
func HandleScrapeLibraryItemGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		item, err := deps.Service.GetLibraryItem(r.Context(), strings.TrimSpace(r.URL.Query().Get("id")))
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if item == nil {
			httpx.WriteJson(w, http.StatusNotFound, map[string]string{"error": "条目不存在"})
			return
		}
		httpx.WriteJson(w, http.StatusOK, item)
	}
}

type scrapeMetadataBody struct {
	ID          string           `json:"id"`
	Metadata    *scrape.Metadata `json:"metadata"`
	WriteNFO    *bool            `json:"writeNfo"`
	WriteImages *bool            `json:"writeImages"`
	Overwrite   bool             `json:"overwrite"`
}

// HandleScrapeMetadataPUT PUT /api/scrape/item/metadata
func HandleScrapeMetadataPUT(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeMetadataBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		writeNFO := true
		if body.WriteNFO != nil {
			writeNFO = *body.WriteNFO
		}
		writeImages := true
		if body.WriteImages != nil {
			writeImages = *body.WriteImages
		}
		item, err := deps.Service.UpdateMetadata(r.Context(), strings.TrimSpace(body.ID), body.Metadata, writeNFO, writeImages, body.Overwrite)
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, item)
	}
}

type scrapeRescrapeBody struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// HandleScrapeRescrapePOST POST /api/scrape/item/rescrape
func HandleScrapeRescrapePOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeRescrapeBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		item, err := deps.Service.RescrapeURL(r.Context(), strings.TrimSpace(body.ID), body.URL)
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, item)
	}
}

// HandleScrapeAssetGET GET /api/scrape/asset?id=
//
// 公开图片端点：只按条目 ID 读取已保存的本地海报或代理元数据海报，不接受任意路径。
func HandleScrapeAssetGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			http.NotFound(w, r)
			return
		}
		kind := strings.TrimSpace(r.URL.Query().Get("type"))
		if kind == "" {
			kind = "poster"
		}
		index, _ := strconv.Atoi(r.URL.Query().Get("index"))
		asset, err := deps.Service.OpenAsset(r.Context(), strings.TrimSpace(r.URL.Query().Get("id")), kind, index)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer asset.Reader.Close()
		w.Header().Set("Content-Type", asset.ContentType)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = io.Copy(w, asset.Reader)
	}
}

// HandleScrapeImageGET GET /api/scrape/image?url=
//
// 公开图片代理：仅允许刮削来源/图片 CDN 域名，供候选缩略图与远程海报使用。
func HandleScrapeImageGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			http.NotFound(w, r)
			return
		}
		asset, err := deps.Service.ProxyImage(r.Context(), r.URL.Query().Get("url"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer asset.Reader.Close()
		w.Header().Set("Content-Type", asset.ContentType)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = io.Copy(w, asset.Reader)
	}
}

type scrapeCandidatePreviewBody struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	CandidateID string `json:"candidateId"`
}

// HandleScrapeCandidatePreviewPOST POST /api/scrape/candidate/preview
func HandleScrapeCandidatePreviewPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeCandidatePreviewBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		candidate, err := deps.Service.PreviewCandidate(r.Context(), strings.TrimSpace(body.ID), strings.TrimSpace(body.Provider), strings.TrimSpace(body.CandidateID))
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, candidate)
	}
}

// HandleScrapeSkipPOST POST /api/scrape/skip {id}
func HandleScrapeSkipPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeIDBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		if err := deps.Service.Skip(r.Context(), strings.TrimSpace(body.ID)); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// HandleScrapeStatsGET GET /api/scrape/stats
func HandleScrapeStatsGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusOK, model.ScrapeStats{})
			return
		}
		stats, err := deps.Service.Stats(r.Context())
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, stats)
	}
}

type scrapeBatchBody struct {
	Mode        string `json:"mode"`
	Status      string `json:"status"`
	Limit       int    `json:"limit"`
	Overwrite   bool   `json:"overwrite"`
	WriteImages *bool  `json:"writeImages"`
}

// HandleScrapeBatchStartPOST POST /api/scrape/jobs
func HandleScrapeBatchStartPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeBatchBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		mode := strings.TrimSpace(body.Mode)
		if mode == "" {
			mode = model.ScrapeJobModeAuto
		}
		status := strings.TrimSpace(body.Status)
		if status == "all" {
			status = ""
		}
		writeImages := true
		if body.WriteImages != nil {
			writeImages = *body.WriteImages
		}
		job, err := deps.Service.StartBatch(r.Context(), scrape.BatchRequest{
			Mode:        mode,
			Status:      status,
			Limit:       body.Limit,
			Overwrite:   body.Overwrite,
			WriteImages: writeImages,
		})
		if err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, job)
	}
}

// HandleScrapeJobsGET GET /api/scrape/jobs?limit=
func HandleScrapeJobsGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusOK, map[string]any{"jobs": []any{}})
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		jobs, err := deps.Service.ListBatches(r.Context(), limit)
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if jobs == nil {
			jobs = []model.ScrapeJob{}
		}
		httpx.WriteJson(w, http.StatusOK, map[string]any{"jobs": jobs})
	}
}

// HandleScrapeJobGET GET /api/scrape/job?id=
func HandleScrapeJobGET(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		job, err := deps.Service.GetBatch(r.Context(), id)
		if err != nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if job == nil {
			httpx.WriteJson(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
			return
		}
		httpx.WriteJson(w, http.StatusOK, job)
	}
}

// HandleScrapeJobCancelPOST POST /api/scrape/job/cancel {id}
func HandleScrapeJobCancelPOST(deps ScrapeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Service == nil {
			httpx.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "刮削服务未初始化"})
			return
		}
		var body scrapeIDBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		if err := deps.Service.CancelBatch(strings.TrimSpace(body.ID)); err != nil {
			httpx.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		httpx.WriteJson(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
