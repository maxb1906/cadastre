package dupes

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name string, data []byte) string {
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func cands(t *testing.T, paths ...string) []Candidate {
	var out []Candidate
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, Candidate{Path: p, Size: uint64(st.Size())})
	}
	return out
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	big := bytes.Repeat([]byte("abcdefgh"), 40000) // 320 000 bytes, > 2 partial blocks
	// Same size, same ends, different middle: only the full hash separates it.
	mid := append([]byte(nil), big...)
	mid[160000] = 'Z'
	small := bytes.Repeat([]byte{1}, 2000)
	a := write(t, dir, "a/rapport.pdf", big)
	b := write(t, dir, "b/rapport (copie).pdf", big)
	c := write(t, dir, "c/rapport-final.pdf", big)
	d := write(t, dir, "d/autre.pdf", mid)
	e := write(t, dir, "e/petit1.bin", small)
	f := write(t, dir, "e/petit2.bin", small)
	g := write(t, dir, "e/seul.bin", bytes.Repeat([]byte{2}, 3000))
	res, err := Find(context.Background(), cands(t, a, b, c, d, e, f, g), Options{MinSize: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Groups) != 2 || res.Candidates != 6 || res.Errors != 0 || res.Truncated {
		t.Fatalf("%+v", res)
	}
	g0 := res.Groups[0]
	if len(g0.Files) != 3 || g0.Reclaim != 2*uint64(len(big)) || g0.Files[0].Path != a || len(g0.Hash) != 64 {
		t.Fatalf("group 0 %+v", g0)
	}
	if res.Groups[1].Size != 2000 || res.Reclaim != 2*uint64(len(big))+2000 {
		t.Fatalf("%+v", res)
	}
	// Minimum size: only the big files are candidates.
	res, _ = Find(context.Background(), cands(t, a, b, e, f), Options{})
	if len(res.Groups) != 0 || res.Candidates != 0 {
		t.Fatalf("default min size: %+v", res)
	}
}

func TestBudgetAndErrors(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("x"), 300000)
	a := write(t, dir, "a", data)
	b := write(t, dir, "b", data)
	cs := cands(t, a, b)
	res, err := Find(context.Background(), cs, Options{MinSize: 1, MaxRead: 1000})
	if err != nil || !res.Truncated || len(res.Groups) != 0 {
		t.Fatalf("budget: %+v %v", res, err)
	}
	cs = append(cs, Candidate{Path: filepath.Join(dir, "absent"), Size: 300000})
	res, err = Find(context.Background(), cs, Options{MinSize: 1})
	if err != nil || res.Errors != 1 || len(res.Groups) != 1 {
		t.Fatalf("errors: %+v %v", res, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Find(ctx, cs, Options{MinSize: 1}); err == nil {
		t.Fatal("canceled")
	}
}

func TestSelection(t *testing.T) {
	r := &Result{Groups: []Group{{Size: 10, Files: []Candidate{{Path: `D:\b\x.pdf`, Size: 10, MTime: 200}, {Path: `D:\a\x.pdf`, Size: 10, MTime: 100}, {Path: `D:\c\x.pdf`, Size: 10, MTime: 300}}}}}
	if Keep(r.Groups[0]) != 1 {
		t.Fatal("keep the oldest")
	}
	s := r.Selection("PC", "test", `D:\`)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(s.Items) != 2 || s.Items[0].Path != `D:\b\x.pdf` || s.Items[0].Risk != "orange" || s.Format != "cleanup-selection/1" {
		t.Fatalf("%+v", s)
	}
}
