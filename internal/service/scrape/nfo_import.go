package scrape

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wabisabi926/faststrm/internal/model"
)

// ImportedNFO 扫描时发现的既有刮削数据。
type ImportedNFO struct {
	Metadata   *Metadata
	NFOPath    string
	PosterPath string
}

type nfoDocument struct {
	XMLName       xml.Name
	Title         string   `xml:"title"`
	OriginalTitle string   `xml:"originaltitle"`
	Plot          string   `xml:"plot"`
	Year          string   `xml:"year"`
	Premiered     string   `xml:"premiered"`
	ReleaseDate   string   `xml:"releasedate"`
	Runtime       string   `xml:"runtime"`
	Rating        string   `xml:"rating"`
	Studio        string   `xml:"studio"`
	Maker         string   `xml:"maker"`
	Publisher     string   `xml:"publisher"`
	Label         string   `xml:"label"`
	Series        string   `xml:"series"`
	Num           string   `xml:"num"`
	Tag           []string `xml:"tag"`
	Genre         []string `xml:"genre"`
	Director      []string `xml:"director"`
	Poster        string   `xml:"poster"`
	Cover         string   `xml:"cover"`
	JavBusID      string   `xml:"javbusid"`
	Actors        []struct {
		Name string `xml:"name"`
	} `xml:"actor"`
	Fanart struct {
		Thumb []string `xml:"thumb"`
	} `xml:"fanart"`
	Thumbs []string `xml:"thumb"`
	Unique []struct {
		Type  string `xml:"type,attr"`
		Value string `xml:",chardata"`
	} `xml:"uniqueid"`
}

// readExistingNFO 查找 STRM 对应的既有 NFO，并转成项目内元数据。
//
// 媒体目录已经由其它工具/旧版 FastStrm 刮削过时，扫描不应再把它当成待匹配。
func readExistingNFO(strmPath, mediaType string) *ImportedNFO {
	dir := filepath.Dir(strmPath)
	base := strings.TrimSuffix(filepath.Base(strmPath), filepath.Ext(strmPath))
	var candidates []string
	candidates = append(candidates, filepath.Join(dir, base+".nfo"))
	candidates = append(candidates, filepath.Join(dir, "movie.nfo"))
	candidates = append(candidates, filepath.Join(dir, "tvshow.nfo"))
	var nfoPath string
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			nfoPath = candidate
			break
		}
	}
	if nfoPath == "" {
		return nil
	}
	data, err := os.ReadFile(nfoPath)
	if err != nil || len(data) == 0 || len(data) > 4<<20 {
		return nil
	}
	var doc nfoDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	switch strings.ToLower(doc.XMLName.Local) {
	case "movie", "episodedetails", "tvshow":
	default:
		return nil
	}
	title := strings.TrimSpace(doc.Title)
	if title == "" {
		return nil
	}
	code := firstNonEmpty(doc.Num, "")
	release := firstNonEmpty(doc.Premiered, doc.ReleaseDate)
	year := parseInt(doc.Year)
	if year == 0 && len(release) >= 4 {
		year = parseInt(release[:4])
	}
	meta := &Metadata{
		Provider:      "nfo",
		ProviderID:    code,
		ContentType:   contentTypeFromMedia(mediaType),
		Title:         title,
		OriginalTitle: strings.TrimSpace(doc.OriginalTitle),
		Plot:          strings.TrimSpace(doc.Plot),
		Year:          year,
		Release:       strings.TrimSpace(release),
		Runtime:       parseInt(doc.Runtime),
		Rating:        parseFloat(doc.Rating),
		Genres:        uniqueStrings(doc.Genre),
		Tags:          uniqueStrings(doc.Tag),
		Studio:        firstNonEmpty(doc.Studio, doc.Maker),
		Publisher:     firstNonEmpty(doc.Publisher, doc.Label),
		Series:        strings.TrimSpace(doc.Series),
		Directors:     uniqueStrings(doc.Director),
		Code:          code,
		SourceURL:     strings.TrimSpace(doc.JavBusID),
	}
	for _, actor := range doc.Actors {
		if name := strings.TrimSpace(actor.Name); name != "" {
			meta.Actors = append(meta.Actors, name)
		}
	}
	meta.Actors = uniqueStrings(meta.Actors)
	for _, uid := range doc.Unique {
		if uid.Type != "" && strings.TrimSpace(uid.Value) != "" {
			if meta.ExternalIDs == nil {
				meta.ExternalIDs = map[string]string{}
			}
			meta.ExternalIDs[uid.Type] = strings.TrimSpace(uid.Value)
		}
	}
	for _, raw := range []string{doc.Cover, doc.Poster} {
		if isHTTPURL(raw) {
			meta.PosterURLs = append(meta.PosterURLs, raw)
			meta.ThumbURLs = append(meta.ThumbURLs, raw)
		}
	}
	for _, raw := range append(doc.Fanart.Thumb, doc.Thumbs...) {
		if isHTTPURL(raw) {
			meta.FanartURLs = append(meta.FanartURLs, raw)
		}
	}
	meta.PosterURLs = uniqueStrings(meta.PosterURLs)
	meta.ThumbURLs = uniqueStrings(meta.ThumbURLs)
	meta.FanartURLs = uniqueStrings(meta.FanartURLs)

	return &ImportedNFO{
		Metadata:   meta,
		NFOPath:    nfoPath,
		PosterPath: findLocalPoster(dir, base),
	}
}

func findLocalPoster(dir, base string) string {
	for _, name := range []string{
		base + "-poster.jpg", "poster.jpg", base + "-poster.png", "poster.png",
	} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func applyImportedNFO(item *model.ScrapeItem, imp *ImportedNFO) {
	if item == nil || imp == nil || imp.Metadata == nil {
		return
	}
	meta := imp.Metadata
	item.Status = model.ScrapeStatusApplied
	item.Error = ""
	item.MatchProvider = "nfo"
	item.MatchID = meta.ProviderID
	item.Confidence = 1
	if meta.Title != "" {
		item.Title = meta.Title
	}
	if meta.Year > 0 {
		item.Year = meta.Year
	}
	if meta.Code != "" {
		item.Code = meta.Code
	}
	item.NFOPath = imp.NFOPath
	if imp.PosterPath != "" {
		item.PosterPath = imp.PosterPath
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func isHTTPURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	return strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func parseInt(raw string) int {
	raw = strings.TrimSpace(raw)
	n := 0
	started := false
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
			started = true
		} else if started {
			break
		}
	}
	return n
}

func parseFloat(raw string) float64 {
	raw = strings.TrimSpace(raw)
	f, _ := strconv.ParseFloat(raw, 64)
	return f
}
