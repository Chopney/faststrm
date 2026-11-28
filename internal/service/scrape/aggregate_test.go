package scrape

import "testing"

func TestMergeAndSelectMetadata(t *testing.T) {
	sources := map[string]*Metadata{
		"a": {
			Provider: "a", ProviderID: "1", ContentType: ContentAdult,
			Title: "Title A", Year: 2020, Runtime: 100, Studio: "Studio A",
			Actors: []string{"Actor A"}, Tags: []string{"Tag A"},
			PosterURLs:  []string{"http://a/poster.jpg"},
			ExternalIDs: map[string]string{"a": "1", "shared": "a"},
		},
		"b": {
			Provider: "b", ProviderID: "2", ContentType: ContentAdult,
			Title: "Title B", Year: 2021, Runtime: 120, Studio: "Studio B",
			Actors: []string{"Actor A", "Actor B"}, Tags: []string{"Tag B"},
			PosterURLs:  []string{"http://b/poster.jpg"},
			FanartURLs:  []string{"http://b/fanart.jpg"},
			ExternalIDs: map[string]string{"b": "2", "shared": "b"},
		},
	}
	order := []string{"a", "b"}
	merged := MergeMetadata(sources, order)
	if merged.Title != "Title A" || merged.Year != 2020 {
		t.Fatalf("merged scalar = %+v", merged)
	}
	if len(merged.Actors) != 2 || len(merged.Tags) != 2 || len(merged.PosterURLs) != 2 {
		t.Fatalf("merged lists = %+v", merged)
	}
	if merged.ExternalIDs["b"] != "2" || merged.ExternalIDs["shared"] != "a" {
		t.Fatalf("external ids = %+v", merged.ExternalIDs)
	}

	selected := SelectMetadata(merged, sources, map[string]string{
		"title":  "b",
		"actors": "b",
		"poster": "b",
	})
	if selected.Title != "Title B" || selected.Actors[0] != "Actor A" || len(selected.Actors) != 2 {
		t.Fatalf("selected = %+v", selected)
	}
	if selected.PosterURLs[0] != "http://b/poster.jpg" {
		t.Fatalf("selected posters = %+v", selected.PosterURLs)
	}

	fields := buildCompareFields(sources, order)
	if fields["title"].Selected != "a" || fields["title"].Sources["b"] != "Title B" {
		t.Fatalf("title field = %+v", fields["title"])
	}
	if fields["actors"].Selected != "a" {
		t.Fatalf("actors field = %+v", fields["actors"])
	}
}
