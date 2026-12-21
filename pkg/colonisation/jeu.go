package colonisation

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes lit les planètes du compte (page Vue d'ensemble : cases et température comprises).
func (j JeuOgame) Planetes() ([]Planete, error) {
	ps, err := j.Bot.GetPlanets()
	if err != nil {
		return nil, err
	}
	out := make([]Planete, 0, len(ps))
	for _, p := range ps {
		out = append(out, Planete{ID: p.GetID(), Coord: p.Coordinate, Cases: p.Fields.Total, TempMax: p.Temperature.Max})
	}
	return out, nil
}

// Astrophysique lit le niveau de la recherche Astrophysique.
func (j JeuOgame) Astrophysique() (int64, error) {
	r, err := j.Bot.GetResearch()
	if err != nil {
		return 0, err
	}
	return r.Astrophysics, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total}
	for _, f := range fleets {
		if f.Mission == ogame.Colonize {
			e.SlotsOccupes++
		}
		if f.Mission == ogame.Colonize && !f.ReturnFlight {
			e.Colonisations = append(e.Colonisations, Vol{Dest: f.Destination, Arrivee: time.Duration(f.ArriveIn) * time.Second})
		}
	}
	return e, nil
}

// Vaisseaux compte les vaisseaux de colonisation de la planète (lecture seule).
func (j JeuOgame) Vaisseaux(p Planete) (int64, error) {
	s, err := j.Bot.GetShips(p.ID)
	if err != nil {
		return 0, err
	}
	return s.ColonyShip, nil
}

// Univers donne le nombre de galaxies et de systèmes (sans appel au jeu).
func (j JeuOgame) Univers() (int64, int64) {
	sd := j.Bot.GetServerData()
	return sd.Galaxies, sd.Systems
}

// Occupees lit la vue Galaxie : positions déjà prises dans le système (lecture seule).
func (j JeuOgame) Occupees(galaxie, systeme int64) (map[int64]bool, error) {
	si, err := j.Bot.GalaxyInfos(galaxie, systeme)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for p := int64(1); p <= 15; p++ {
		if si.Position(p) != nil {
			out[p] = true
		}
	}
	return out, nil
}

// Distance : distance de vol entre deux positions (sert seulement à ordonner les cibles).
func (j JeuOgame) Distance(a, b ogame.Coordinate) int64 {
	sd := j.Bot.GetServerData()
	return wrapper.Distance(a, b, sd.Galaxies, sd.Systems, 0, sd.DonutGalaxy, sd.DonutSystem)
}

// Envoyer envoie un vaisseau de colonisation : c'est le seul appel qui agit dans le jeu. EnsureFleet
// refuse l'envoi si le vaisseau n'est pas là (il ne part jamais un autre vaisseau à sa place).
func (j JeuOgame) Envoyer(p Planete, dest ogame.Coordinate) error {
	_, err := j.Bot.EnsureFleet(p.ID, ogame.ShipsInfos{ColonyShip: 1}, ogame.HundredPercent, dest, ogame.Colonize, ogame.Resources{}, 0, 0)
	return err
}
