package scrape

import (
	"strings"
	"testing"
)

func TestParseFilename(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantTitle  string
		wantYear   int
		wantSeason int
		wantEp     int
		wantCode   string
		wantType   ContentType
	}{
		{
			name:      "movie with year and release tags",
			path:      "/media/The.Matrix.1999.1080p.BluRay.x264-GROUP.strm",
			wantTitle: "The Matrix",
			wantYear:  1999,
			wantType:  ContentMovie,
		},
		{
			name:       "tv episode",
			path:       "/media/Show.Name.S02E03.1080p.WEB-DL.strm",
			wantTitle:  "Show Name",
			wantSeason: 2,
			wantEp:     3,
			wantType:   ContentEpisode,
		},
		{
			name:      "fc2 code",
			path:      "/media/FC2-3237415-cd3.mp4.strm",
			wantTitle: "FC2-3237415",
			wantCode:  "FC2-3237415",
			wantType:  ContentAdult,
		},
		{
			name:      "jav code",
			path:      "/media/ABP-123-C.mp4.strm",
			wantTitle: "ABP-123",
			wantCode:  "ABP-123",
			wantType:  ContentAdult,
		},
		{
			name:      "code-only file in parent folder",
			path:      "/media/Some Folder/BXA-004.strm",
			wantTitle: "BXA-004",
			wantCode:  "BXA-004",
			wantType:  ContentAdult,
		},
		{
			name:      "chinese title",
			path:      "/media/电影/流浪地球.2019.strm",
			wantTitle: "流浪地球",
			wantYear:  2019,
			wantType:  ContentMovie,
		},
		{
			name:       "season dir fallback",
			path:       "/media/Some Show/Season 01/Some Show S01E01.strm",
			wantTitle:  "Some Show",
			wantSeason: 1,
			wantEp:     1,
			wantType:   ContentEpisode,
		},
		{
			name:      "plain file",
			path:      "/media/Random.File.strm",
			wantTitle: "Random File",
			wantType:  ContentMovie,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := ParseFilename(tt.path)
			if tt.wantTitle != "" && !strings.Contains(strings.ToLower(q.Title), strings.ToLower(tt.wantTitle)) {
				t.Fatalf("title = %q, want contains %q", q.Title, tt.wantTitle)
			}
			if q.Year != tt.wantYear {
				t.Fatalf("year = %d, want %d", q.Year, tt.wantYear)
			}
			if q.Season != tt.wantSeason || q.Episode != tt.wantEp {
				t.Fatalf("season/episode = %d/%d, want %d/%d", q.Season, q.Episode, tt.wantSeason, tt.wantEp)
			}
			if q.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", q.Code, tt.wantCode)
			}
			if q.ContentType != tt.wantType {
				t.Fatalf("content type = %q, want %q", q.ContentType, tt.wantType)
			}
		})
	}
}
