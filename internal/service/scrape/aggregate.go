package scrape

import (
	"sort"
	"strconv"
	"strings"

	"github.com/wabisabi926/faststrm/internal/model"
)

// CompareResult 多源详情对比结果。
type CompareResult struct {
	Item    model.ScrapeItem       `json:"item"`
	Order   []string               `json:"order"`
	Sources map[string]*Metadata   `json:"sources"`
	Fields  map[string]FieldChoice `json:"fields"`
	Merged  *Metadata              `json:"merged"`
	Errors  []string               `json:"errors,omitempty"`
}

// FieldChoice 单个字段的候选值与被选来源。
type FieldChoice struct {
	Selected string            `json:"selected"`
	Sources  map[string]string `json:"sources"`
}

var compareFieldOrder = []string{
	"title", "originalTitle", "plot", "year", "release", "runtime", "rating",
	"studio", "publisher", "series", "code",
	"directors", "actors", "tags", "genres",
	"poster", "fanart", "thumb",
}

// MergeMetadata 按来源顺序合并多个来源：标量取第一个非空，列表/图片去重拼接。
func MergeMetadata(sources map[string]*Metadata, order []string) *Metadata {
	out := &Metadata{ExternalIDs: map[string]string{}}
	seenLists := map[string]map[string]struct{}{}
	addList := func(field string, values []string, target *[]string) {
		if len(values) == 0 {
			return
		}
		if seenLists[field] == nil {
			seenLists[field] = map[string]struct{}{}
		}
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			if _, ok := seenLists[field][v]; ok {
				continue
			}
			seenLists[field][v] = struct{}{}
			*target = append(*target, v)
		}
	}

	for _, pid := range order {
		m := sources[pid]
		if m == nil {
			continue
		}
		if out.Provider == "" {
			out.Provider = m.Provider
			out.ProviderID = m.ProviderID
			out.ContentType = m.ContentType
		}
		if out.Title == "" {
			out.Title = m.Title
		}
		if out.OriginalTitle == "" {
			out.OriginalTitle = m.OriginalTitle
		}
		if out.Plot == "" {
			out.Plot = m.Plot
		}
		if out.Year == 0 {
			out.Year = m.Year
		}
		if out.Release == "" {
			out.Release = m.Release
		}
		if out.Runtime == 0 {
			out.Runtime = m.Runtime
		}
		if out.Rating == 0 {
			out.Rating = m.Rating
		}
		if out.Studio == "" {
			out.Studio = m.Studio
		}
		if out.Publisher == "" {
			out.Publisher = m.Publisher
		}
		if out.Series == "" {
			out.Series = m.Series
		}
		if out.Code == "" {
			out.Code = m.Code
		}
		addList("directors", m.Directors, &out.Directors)
		addList("actors", m.Actors, &out.Actors)
		addList("tags", m.Tags, &out.Tags)
		addList("genres", m.Genres, &out.Genres)
		addList("poster", m.PosterURLs, &out.PosterURLs)
		addList("fanart", m.FanartURLs, &out.FanartURLs)
		addList("thumb", m.ThumbURLs, &out.ThumbURLs)
		for k, v := range m.ExternalIDs {
			if _, ok := out.ExternalIDs[k]; !ok && v != "" {
				out.ExternalIDs[k] = v
			}
		}
		if out.SourceURL == "" {
			out.SourceURL = m.SourceURL
		}
	}
	return out
}

// SelectMetadata 以合并结果为底，按 fieldSources 覆盖各字段。
func SelectMetadata(base *Metadata, sources map[string]*Metadata, fieldSources map[string]string) *Metadata {
	out := cloneMetadata(base)
	for field, pid := range fieldSources {
		src := sources[pid]
		if src == nil {
			continue
		}
		switch field {
		case "title":
			if src.Title != "" {
				out.Title = src.Title
			}
		case "originalTitle":
			if src.OriginalTitle != "" {
				out.OriginalTitle = src.OriginalTitle
			}
		case "plot":
			if src.Plot != "" {
				out.Plot = src.Plot
			}
		case "year":
			if src.Year > 0 {
				out.Year = src.Year
			}
		case "release":
			if src.Release != "" {
				out.Release = src.Release
			}
		case "runtime":
			if src.Runtime > 0 {
				out.Runtime = src.Runtime
			}
		case "rating":
			if src.Rating > 0 {
				out.Rating = src.Rating
			}
		case "studio":
			if src.Studio != "" {
				out.Studio = src.Studio
			}
		case "publisher":
			if src.Publisher != "" {
				out.Publisher = src.Publisher
			}
		case "series":
			if src.Series != "" {
				out.Series = src.Series
			}
		case "code":
			if src.Code != "" {
				out.Code = src.Code
			}
		case "directors":
			if len(src.Directors) > 0 {
				out.Directors = append([]string{}, src.Directors...)
			}
		case "actors":
			if len(src.Actors) > 0 {
				out.Actors = append([]string{}, src.Actors...)
			}
		case "tags":
			if len(src.Tags) > 0 {
				out.Tags = append([]string{}, src.Tags...)
			}
		case "genres":
			if len(src.Genres) > 0 {
				out.Genres = append([]string{}, src.Genres...)
			}
		case "poster":
			if len(src.PosterURLs) > 0 {
				out.PosterURLs = append([]string{}, src.PosterURLs...)
			}
		case "fanart":
			if len(src.FanartURLs) > 0 {
				out.FanartURLs = append([]string{}, src.FanartURLs...)
			}
		case "thumb":
			if len(src.ThumbURLs) > 0 {
				out.ThumbURLs = append([]string{}, src.ThumbURLs...)
			}
		}
	}
	return out
}

func buildCompareFields(sources map[string]*Metadata, order []string) map[string]FieldChoice {
	fields := make(map[string]FieldChoice)
	for _, field := range compareFieldOrder {
		values := make(map[string]string)
		selected := ""
		for _, pid := range order {
			v := fieldDisplay(sources[pid], field)
			if v == "" {
				continue
			}
			values[pid] = v
			if selected == "" {
				selected = pid
			}
		}
		if len(values) > 0 {
			fields[field] = FieldChoice{Selected: selected, Sources: values}
		}
	}
	return fields
}

func fieldDisplay(m *Metadata, field string) string {
	if m == nil {
		return ""
	}
	switch field {
	case "title":
		return m.Title
	case "originalTitle":
		return m.OriginalTitle
	case "plot":
		return m.Plot
	case "year":
		if m.Year > 0 {
			return strconv.Itoa(m.Year)
		}
	case "release":
		return m.Release
	case "runtime":
		if m.Runtime > 0 {
			return strconv.Itoa(m.Runtime)
		}
	case "rating":
		if m.Rating > 0 {
			return strconv.FormatFloat(m.Rating, 'f', 1, 64)
		}
	case "studio":
		return m.Studio
	case "publisher":
		return m.Publisher
	case "series":
		return m.Series
	case "code":
		return m.Code
	case "directors":
		return strings.Join(m.Directors, " / ")
	case "actors":
		return strings.Join(m.Actors, " / ")
	case "tags":
		return strings.Join(m.Tags, " / ")
	case "genres":
		return strings.Join(m.Genres, " / ")
	case "poster":
		return firstURL(m.PosterURLs)
	case "fanart":
		return firstURL(m.FanartURLs)
	case "thumb":
		return firstURL(m.ThumbURLs)
	}
	return ""
}

func firstURL(urls []string) string {
	for _, u := range urls {
		if strings.TrimSpace(u) != "" {
			return u
		}
	}
	return ""
}

func cloneMetadata(m *Metadata) *Metadata {
	if m == nil {
		return &Metadata{}
	}
	out := *m
	out.Directors = append([]string{}, m.Directors...)
	out.Actors = append([]string{}, m.Actors...)
	out.Tags = append([]string{}, m.Tags...)
	out.Genres = append([]string{}, m.Genres...)
	out.PosterURLs = append([]string{}, m.PosterURLs...)
	out.FanartURLs = append([]string{}, m.FanartURLs...)
	out.ThumbURLs = append([]string{}, m.ThumbURLs...)
	if m.ExternalIDs != nil {
		out.ExternalIDs = make(map[string]string, len(m.ExternalIDs))
		for k, v := range m.ExternalIDs {
			out.ExternalIDs[k] = v
		}
	}
	return &out
}

func sortProviderOrder(priorities map[string]int) []string {
	out := make([]string, 0, len(priorities))
	for id := range priorities {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		if priorities[out[i]] == priorities[out[j]] {
			return out[i] < out[j]
		}
		return priorities[out[i]] < priorities[out[j]]
	})
	return out
}
