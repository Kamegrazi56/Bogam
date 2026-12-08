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

// Expeditions lit les derniers résultats d'expédition (au plus 10 pages de 50 messages).
func (j JeuOgame) Expeditions() (wrapper.ResultatsExpedition, error) {
	return j.Bot.GetResultatsExpedition(10)
}
