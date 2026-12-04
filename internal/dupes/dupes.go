// Package dupes finds duplicate files: candidates are grouped by size, then
// by a partial hash (first and last 64 KiB), then by a full SHA-256 of the
// remaining candidates only. Read-only: files are opened for reading, never
// modified; deleting is Purge's business (cleanup-selection/1 export).
package dupes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"sort"

	"github.com/maxb1906/cadastre/internal/index"
)

// PartialBlock is the size read at each end of a file for the partial hash.
const PartialBlock = 64 << 10

// DefaultMinSize ignores files smaller than 1 MiB by default.
const DefaultMinSize = 1 << 20

// Candidate is a file that may have duplicates.
type Candidate struct {
	Path  string
	Size  uint64
	Alloc uint64
	MTime uint32
}

// Group is a set of identical files.
type Group struct {
	Size  uint64      `json:"size"`
	Hash  string      `json:"sha256"`
	Files []Candidate `json:"files"`
	// Reclaim is the space freed by keeping one copy.
	Reclaim uint64 `json:"reclaim"`
}

// File is what Find reads.
type File interface {
	io.ReaderAt
	io.Reader
	io.Closer
}

// Options tunes Find.
type Options struct {
	MinSize uint64
	// MaxRead caps the bytes read for hashing (0: no cap). When reached,
	// the search stops and Result.Truncated is set.
	MaxRead uint64
	Open    func(path string) (File, error)
}

// Result is the outcome of a search.
type Result struct {
	Groups     []Group `json:"groups"`
	Reclaim    uint64  `json:"reclaim"`
	Candidates int     `json:"candidates"` // files sharing their size with another one
	Read       uint64  `json:"bytes_read"`
	Errors     int     `json:"errors"`
	Truncated  bool    `json:"truncated"`
}

// FromIndex lists the regular files of an index at least minSize long.
// Directories, links, cloud placeholders, offline files, metafiles and
// removed entries are skipped; a hard-linked file appears once.
func FromIndex(ix *index.Index, minSize uint64) []Candidate {
	if minSize == 0 {
		minSize = DefaultMinSize
	}
	skip := index.FlagDir | index.FlagCloud | index.FlagMeta | index.FlagRemoved | index.FlagVirtual | index.FlagFolded
	var out []Candidate
	for i := 0; i < ix.Len(); i++ {
		id := uint32(i)
		if !ix.Valid(id) || ix.Attr[id]&skip != 0 || ix.Attr[id]&(index.AttrReparsePoint|index.AttrOffline) != 0 || ix.Size[id] < minSize {
			continue
		}
		out = append(out, Candidate{Path: ix.Path(id), Size: ix.Size[id], Alloc: ix.Alloc[id], MTime: ix.MTime[id]})
	}
	return out
}

func osOpen(p string) (File, error) { return os.Open(p) }

var errBudget = errors.New("read budget reached")

type hasher struct {
	ctx  context.Context
	opt  Options
	res  *Result
	read uint64
}

func (h *hasher) charge(n uint64) error {
	if err := h.ctx.Err(); err != nil {
		return err
	}
	if h.opt.MaxRead > 0 && h.read+n > h.opt.MaxRead {
		return errBudget
	}
	h.read += n
	return nil
}

func (h *hasher) partial(c Candidate) (string, error) {
	n := uint64(PartialBlock)
	if c.Size <= 2*PartialBlock {
		n = c.Size
	}
	if err := h.charge(min(2*n, c.Size)); err != nil {
		return "", err
	}
	f, err := h.opt.Open(c.Path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, 0); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	sum.Write(buf)
	if c.Size > 2*PartialBlock {
		if _, err := f.ReadAt(buf, int64(c.Size)-int64(n)); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		sum.Write(buf)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func (h *hasher) full(c Candidate) (string, error) {
	if c.Size <= 2*PartialBlock {
		return h.partial(c) // already the whole content
	}
	if err := h.charge(c.Size); err != nil {
		return "", err
	}
	f, err := h.opt.Open(c.Path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	if err != nil {
		return "", err
	}
	if uint64(n) != c.Size {
		return "", errors.New("size changed during the scan")
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

type keyed struct {
	key   string
	files []Candidate
}

// bucket splits candidates by key and keeps the groups of two or more;
// candidates whose key fails are dropped (counted in Result.Errors).
func (h *hasher) bucket(cs []Candidate, key func(Candidate) (string, error)) ([]keyed, error) {
	m := map[string][]Candidate{}
	var order []string
	for _, c := range cs {
		k, err := key(c)
		if err != nil {
			if errors.Is(err, errBudget) || h.ctx.Err() != nil {
				return nil, err
			}
			h.res.Errors++
			continue
		}
		if _, ok := m[k]; !ok {
			order = append(order, k)
		}
		m[k] = append(m[k], c)
	}
	var out []keyed
	for _, k := range order {
		if len(m[k]) > 1 {
			out = append(out, keyed{k, m[k]})
		}
	}
	return out, nil
}

// Find groups identical files. Biggest sizes are processed first, so a
// read budget keeps the most rewarding groups.
func Find(ctx context.Context, cs []Candidate, opt Options) (*Result, error) {
	if opt.MinSize == 0 {
		opt.MinSize = DefaultMinSize
	}
	if opt.Open == nil {
		opt.Open = osOpen
	}
	res := &Result{Groups: []Group{}}
	bySize := map[uint64][]Candidate{}
	for _, c := range cs {
		if c.Size >= opt.MinSize {
			bySize[c.Size] = append(bySize[c.Size], c)
		}
	}
	var sizes []uint64
	for s, l := range bySize {
		if len(l) > 1 {
			sizes = append(sizes, s)
			res.Candidates += len(l)
		}
	}
	sort.Slice(sizes, func(i, j int) bool { return sizes[i] > sizes[j] })
	h := &hasher{ctx: ctx, opt: opt, res: res}
	for _, s := range sizes {
		parts, err := h.bucket(bySize[s], h.partial)
		if err == nil {
			for _, p := range parts {
				var fulls []keyed
				fulls, err = h.bucket(p.files, h.full)
				if err != nil {
					break
				}
				for _, g := range fulls {
					sort.Slice(g.files, func(i, j int) bool { return g.files[i].Path < g.files[j].Path })
					res.Groups = append(res.Groups, Group{Size: s, Hash: g.key, Files: g.files, Reclaim: s * uint64(len(g.files)-1)})
				}
			}
		}
		if err != nil {
			res.Read = h.read
			if errors.Is(err, errBudget) {
				res.Truncated = true
				break
			}
			return res, err
		}
	}
	res.Read = h.read
	sort.SliceStable(res.Groups, func(i, j int) bool { return res.Groups[i].Reclaim > res.Groups[j].Reclaim })
	for _, g := range res.Groups {
		res.Reclaim += g.Reclaim
	}
	return res, nil
}
