package clean

import "errors"

// Prepare checks every item of the plan against the disk (the mandatory
// dry-run): items that changed since the scan move to Skipped, and the file
// number of each remaining item is captured when the scan did not record
// it (walk engine, snapshot). This also is the rescan of the items required
// before cleaning from a reopened snapshot.
func Prepare(p *Plan, fs FS) {
	check := func(items []Item) []Item {
		kept := items[:0]
		for _, it := range items {
			info, err := fs.Stat(it.Path)
			if err == nil {
				err = Check(info, expectation(it))
			}
			if err != nil {
				p.Skipped = append(p.Skipped, Skip{Path: it.Path, Rule: it.Rule, Reason: reasonOf(err), Detail: detail(err), Alloc: it.Alloc})
				continue
			}
			if info.Cloud {
				p.Skipped = append(p.Skipped, Skip{Path: it.Path, Rule: it.Rule, Reason: ReasonCloud, Alloc: it.Alloc})
				continue
			}
			if it.FileID == 0 {
				it.FileID = info.FileID
			}
			kept = append(kept, it)
		}
		return kept
	}
	p.Items = check(p.Items)
	for k := range p.Official {
		p.Official[k].Items = check(p.Official[k].Items)
		p.Official[k].settle()
	}
	p.Files, p.Bytes = 0, 0
	for _, it := range p.Items {
		if !it.Dir {
			p.Files++
			p.Bytes += it.Alloc
		}
	}
	for k := range p.Official {
		p.Bytes += p.Official[k].freed()
	}
	p.Prepared = true
}

func expectation(it Item) Expectation {
	return Expectation{Size: it.Size, MTime: it.MTime, FileID: it.FileID, Dir: it.Dir, Reparse: it.Reparse}
}

func detail(err error) string {
	var known = []error{ErrGone, ErrChanged, ErrIDChanged, ErrTypeChanged, ErrLocked, ErrDenied, ErrNotEmpty}
	for _, k := range known {
		if errors.Is(err, k) {
			return ""
		}
	}
	if err == nil {
		return ""
	}
	return err.Error()
}
