package clean

import (
	"time"

	"github.com/maxb1906/socle/v2/cleanup"
	"github.com/maxb1906/socle/v2/suite"
)

// ToSelection rend un plan préparé (revérifié sur le disque) en sélection de
// nettoyage pour Purge (socle/cleanup). Cadastre ne supprime jamais rien :
// le nettoyage, ses garde-fous et son journal sont ceux de Purge. Les
// éléments « avec précaution » ne sont exportés qu'avec la confirmation
// explicite (confirmOrange) ; les éléments d'une règle rouge ne sont jamais
// exportés, seule son action officielle l'est (avec la confirmation).
func ToSelection(p *Plan, host, version string, confirmOrange bool) *cleanup.Selection {
	s := &cleanup.Selection{Format: cleanup.Format, Tool: "cadastre", Version: version, Host: host,
		Created: time.Now().UTC(), Volume: p.Root, Mode: p.Mode, Orange: confirmOrange, Items: []cleanup.Item{}}
	keep := func(risk string) bool {
		return risk == cleanup.RiskGreen || risk == cleanup.RiskOrange && confirmOrange
	}
	conv := func(it Item) cleanup.Item {
		return cleanup.Item{Path: it.Path, Rule: it.Rule, Risk: it.Risk, Dir: it.Dir, Reparse: it.Reparse, Size: it.Size,
			Alloc: it.Alloc, MTime: int64(it.MTime), FileID: it.FileID, Permanent: it.Permanent, System: it.System,
			CloseFirst: it.CloseFirst}
	}
	for _, it := range p.Items {
		if keep(it.Risk) && !cleanup.Forbidden(it.Path) {
			s.Items = append(s.Items, conv(it))
		}
	}
	for _, o := range p.Official {
		// Action officielle : seule voie pour une règle rouge ; exportée avec
		// la confirmation explicite, comme un élément orange.
		if o.Risk != cleanup.RiskGreen && !confirmOrange {
			continue
		}
		so := cleanup.Official{Rule: o.Rule, Title: suite.T3(o.Title.FR, o.Title.NL, o.Title.EN), Risk: o.Risk,
			Commands: o.Commands, RestorePoint: o.RestorePoint, Targets: o.Targets, Alloc: o.freed(), System: o.System}
		s.Official = append(s.Official, so)
		for _, it := range o.Items {
			if keep(it.Risk) && !cleanup.Forbidden(it.Path) {
				s.Items = append(s.Items, conv(it))
			}
		}
	}
	return s
}
