package scrape

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanFindsStrmAndSkipsNoise(t *testing.T) {
	root := t.TempDir()
	writeTestStrm(t, filepath.Join(root, "A.strm"))
	writeTestStrm(t, filepath.Join(root, "sub", "B.strm"))
	writeTestStrm(t, filepath.Join(root, "sub", "C.strm.tmp"))
	writeTestStrm(t, filepath.Join(root, ".hidden", "D.strm"))
	writeTestStrm(t, filepath.Join(root, "@eaDir", "E.strm"))
	if err := os.WriteFile(filepath.Join(root, "A.nfo"), []byte("nfo"), 0o644); err != nil {
		t.Fatal(err)
	}

	found, err := Scan(context.Background(), []string{root})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("found %d, want 2: %+v", len(found), found)
	}
	if found[0].Query.Title == "" || found[1].Query.Title == "" {
		t.Fatalf("expected parsed titles: %+v", found)
	}
}

func TestScanRejectsMissingRoot(t *testing.T) {
	if _, err := Scan(context.Background(), []string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("expected error")
	}
}
