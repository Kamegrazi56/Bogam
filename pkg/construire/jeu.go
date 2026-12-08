package construire

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche le calcul sur le robot connecté au jeu. Il ne fait que des lectures.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes liste les planètes connues du robot (sans appel au jeu). Les lunes n'ont ni mines ni forme de vie.
func (j JeuOgame) Planetes() ([]Planete, error) {
	out := []Planete{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Planete{ID: c.GetID(), Nom: c.GetName(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Production lit le détail de la production par heure d'une planète.
func (j JeuOgame) Production(id ogame.CelestialID) (wrapper.ProductionPlanete, error) {
	return j.Bot.GetProductionPlanete(id)
}

// BonusTechs lit les technologies de forme de vie qui augmentent la production.
func (j JeuOgame) BonusTechs() ([]wrapper.BonusTech, error) {
	return j.Bot.GetBonusTechsRessources()
}

// Cout lit dans le jeu le prix de la prochaine amélioration (la population demandée n'est pas comptée).
func (j JeuOgame) Cout(planete ogame.CelestialID, id ogame.ID) (ogame.Resources, error) {
	d, err := j.Bot.TechnologyDetails(planete, id)
	if err != nil {
		return ogame.Resources{}, err
	}
	return d.Price, nil
}
