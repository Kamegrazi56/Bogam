package ferraillage

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes liste les planètes connues du robot, lunes exclues (sans appel au jeu).
func (j JeuOgame) Planetes() ([]Planete, error) {
	out := []Planete{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Planete{ID: c.GetID(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Vaisseaux lit les vaisseaux présents sur la planète, comme le Ferrailleur les propose (lecture seule).
func (j JeuOgame) Vaisseaux(p Planete) (map[ogame.ID]int64, error) {
	return j.Bot.GetScrapShips(p.ID)
}

// Ferrailler met le plan à la ferraille : action définitive, le seul appel qui agit dans le jeu.
func (j JeuOgame) Ferrailler(p Planete, plan map[ogame.ID]int64) (map[ogame.ID]int64, error) {
	return j.Bot.ScrapShips(p.ID, plan)
}
