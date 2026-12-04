package dupes

import (
	"sort"
	"time"

	"github.com/maxb1906/socle/v2/cleanup"
)

// Keep returns the copy to keep in a group: the oldest one (the original),
// then the shortest path.
func Keep(g Group) int {
	k := 0
	for i, f := range g.Files {
		o := g.Files[k]
		if f.MTime < o.MTime || (f.MTime == o.MTime && len(f.Path) < len(o.Path)) {
			k = i
		}
	}
	return k
}

// Selection exports the extra copies as a cleanup-selection/1 for Purge
// (orange risk: deleting a duplicate is the user's decision; Purge
// simulates, asks and moves to the recycle bin). Nothing is deleted here.
func (r *Result) Selection(host, version, volume string) *cleanup.Selection {
	s := &cleanup.Selection{Format: cleanup.Format, Tool: "cadastre", Version: version, Host: host, Created: time.Now().UTC(),
		Volume: volume, Mode: "recycle", Orange: true, Items: []cleanup.Item{}}
	for _, g := range r.Groups {
		k := Keep(g)
		for i, f := range g.Files {
			if i == k {
				continue
			}
			s.Items = append(s.Items, cleanup.Item{Path: f.Path, Risk: cleanup.RiskOrange, Size: f.Size, Alloc: f.Alloc, MTime: int64(f.MTime)})
		}
	}
	sort.Slice(s.Items, func(i, j int) bool { return s.Items[i].Path < s.Items[j].Path })
	return s
}
