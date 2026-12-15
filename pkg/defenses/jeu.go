package defenses

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

type JeuOgame struct{ Bot *wrapper.OGame }

func (j JeuOgame) Astres() []Astre {
	var out []Astre
	for _, a := range j.Bot.GetCachedCelestials() {
		if a.GetType() != ogame.PlanetType && a.GetType() != ogame.MoonType {
			continue
		}
		co := a.GetCoordinate()
		co.Type = a.GetType()
		out = append(out, Astre{a.GetID(), co})
	}
	return out
}
func (j JeuOgame) Etat(a Astre) (e Etat, err error) {
	e.File, _, err = j.Bot.GetProduction(a.ID)
	if err != nil {
		return
	}
	e.Defenses, err = j.Bot.GetDefense(a.ID)
	if err != nil {
		return
	}
	e.Ressources, err = j.Bot.GetResources(a.ID)
	if err != nil {
		return
	}
	cons, err := j.Bot.ConstructionsBeingBuilt(a.ID)
	if err != nil {
		return e, err
	}
	e.Travaux = cons.Building.ID == ogame.ShipyardID || cons.Building.ID == ogame.NaniteFactoryID
	if e.Travaux {
		return e, nil
	}
	fac, err := j.Bot.GetFacilities(a.ID)
	if err != nil {
		return e, err
	}
	tech, err := j.Bot.GetResearch()
	if err != nil {
		return e, err
	}
	e.Silo = fac.ByID(ogame.MissileSiloID)
	e.Constructibles = map[ogame.ID]bool{}
	e.Prix = map[ogame.ID]ogame.Resources{}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	for _, d := range ogame.Defenses {
		id := d.GetID()
		e.Constructibles[id] = d.IsAvailable(a.Coord.Type, ogame.ResourcesBuildings{}, ogame.LfBuildings{}, ogame.LfResearches{}, fac, tech, 0, j.Bot.CharacterClass())
		e.Prix[id] = d.GetPrice(1, bonuses)
	}
	return e, nil
}
func (j JeuOgame) Construire(a Astre, id ogame.ID, n int64) error {
	return j.Bot.BuildDefense(a.ID, id, n)
}
