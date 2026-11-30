package decouverte

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes liste les planètes connues du robot (sans appel au jeu). Les lunes ne partent pas en découverte.
func (j JeuOgame) Planetes() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Systemes donne le nombre de systèmes par galaxie et si la galaxie est circulaire (sans appel au jeu).
func (j JeuOgame) Systemes() (int64, bool) {
	sd := j.Bot.GetServerData()
	return sd.Systems, sd.DonutSystem
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total}
	for _, f := range fleets {
		if f.Mission == ogame.SearchForLifeforms {
			e.Retours = append(e.Retours, time.Duration(f.BackIn)*time.Second)
		}
	}
	return e, nil
}

// Positions lit dans la vue Galaxie les positions où l'envoi d'une découverte est possible depuis
// la planète de départ (lecture seule : le jeu applique lui-même ressources, emplacements et délai).
func (j JeuOgame) Positions(c Cible, system int64) ([]ogame.Coordinate, error) {
	return j.Bot.GetPositionsAvailableForDiscoveryFleet(c.Coord.Galaxy, system, wrapper.ChangePlanet(c.ID))
}

// Envoyer envoie une découverte : c'est le seul appel qui agit dans le jeu (un vaisseau part).
func (j JeuOgame) Envoyer(c Cible, dest ogame.Coordinate) error {
	return j.Bot.SendDiscoveryFleet(c.ID, dest)
}
