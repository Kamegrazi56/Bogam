package debris

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Corps lit les planètes et les lunes du compte.
func (j JeuOgame) Corps() ([]Corps, error) {
	ps, err := j.Bot.GetPlanets()
	if err != nil {
		return nil, err
	}
	ms, err := j.Bot.GetMoons()
	if err != nil {
		return nil, err
	}
	out := make([]Corps, 0, len(ps)+len(ms))
	for _, p := range ps {
		out = append(out, Corps{ID: p.GetID(), Coord: p.Coordinate})
	}
	for _, m := range ms {
		out = append(out, Corps{ID: m.GetID(), Coord: m.Coordinate, Lune: true})
	}
	return out, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total}
	for _, f := range fleets {
		if f.Mission == ogame.RecycleDebrisField {
			e.SlotsOccupes++
		}
		if f.Mission == ogame.RecycleDebrisField && !f.ReturnFlight {
			e.Recoltes = append(e.Recoltes, f.Destination)
		}
	}
	return e, nil
}

// Systeme lit la vue Galaxie d'un système (lecture seule) : le champ de débris de chaque position
// (clé = position) et celui de l'espace profond. Une position sans débris n'a pas d'entrée.
func (j JeuOgame) Systeme(galaxie, systeme int64) (Systeme, error) {
	si, err := j.Bot.GalaxyInfos(galaxie, systeme)
	if err != nil {
		return Systeme{}, err
	}
	out := Systeme{Champs: map[int64]Champ{}}
	for p := int64(1); p <= 15; p++ {
		pi := si.Position(p)
		if pi == nil {
			continue
		}
		c := Champ{Metal: pi.Debris.Metal, Cristal: pi.Debris.Crystal, Deuterium: pi.Debris.Deuterium, Requis: pi.Debris.RecyclersNeeded}
		if c.Total() > 0 {
			out.Champs[p] = c
		}
	}
	d := si.ExpeditionDebris
	out.Profond = Champ{Metal: d.Metal, Cristal: d.Crystal, Deuterium: d.Deuterium, Requis: d.PathfindersNeeded}
	return out, nil
}

// Vaisseaux compte les recycleurs et les éclaireurs du corps (lecture seule).
func (j JeuOgame) Vaisseaux(c Corps) (Navires, error) {
	s, err := j.Bot.GetShips(c.ID)
	if err != nil {
		return Navires{}, err
	}
	return Navires{Recycleurs: s.Recycler, Eclaireurs: s.Pathfinder}, nil
}

// Envoyer envoie la récolte : c'est le seul appel qui agit dans le jeu. EnsureFleet refuse l'envoi
// si les vaisseaux ne sont pas tous là.
func (j JeuOgame) Envoyer(c Corps, dest ogame.Coordinate, profond bool, n int64) error {
	s := ogame.ShipsInfos{Recycler: n}
	if profond {
		s = ogame.ShipsInfos{Pathfinder: n}
	}
	_, err := j.Bot.EnsureFleet(c.ID, s, ogame.HundredPercent, dest, ogame.RecycleDebrisField, ogame.Resources{}, 0, 0)
	return err
}
