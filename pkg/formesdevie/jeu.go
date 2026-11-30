package formesdevie

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Cibles liste les planètes connues du robot (sans appel au jeu). Les lunes n'ont pas de forme de vie.
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Etat lit l'état d'une planète (lecture seule : quelques pages du jeu).
func (j JeuOgame) Etat(c Cible) (Etat, error) {
	e := Etat{Batiments: map[ogame.ID]int64{}, Recherches: map[ogame.ID]int64{}, Techs: map[ogame.ID]int64{}}
	lfb, err := j.Bot.GetLfBuildings(c.ID)
	if err != nil {
		return e, err
	}
	e.Type = lfb.LifeformType
	if e.Type == ogame.NoneLfType {
		return e, nil
	}
	for i := 1; i <= NbBatiments; i++ {
		id := IDBatiment(e.Type, i)
		e.Batiments[id] = lfb.ByID(id)
	}
	det, err := j.Bot.GetLfResearchDetails(c.ID)
	if err != nil {
		return e, err
	}
	for _, s := range det.Slots {
		if s.TechID != 0 && !s.Locked && s.TechID.IsLfTech() {
			e.Techs[s.TechID] = s.Level
		}
	}
	res, err := j.Bot.GetResourcesDetails(c.ID)
	if err != nil {
		return e, err
	}
	e.Dispo = ogame.Resources{Metal: res.Metal.Available, Crystal: res.Crystal.Available, Deuterium: res.Deuterium.Available}
	e.Production = ogame.Resources{Metal: res.Metal.CurrentProduction, Crystal: res.Crystal.CurrentProduction, Deuterium: res.Deuterium.CurrentProduction}
	e.Population = res.Population.Available
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return e, err
	}
	e.BatimentLf = cons.LfBuilding.ID
	e.ResteBatimentLf = int64(cons.LfBuilding.Countdown / time.Second)
	e.Batiment = cons.Building.ID
	e.ResteBatiment = int64(cons.Building.Countdown / time.Second)
	e.RechercheLf = cons.LfResearch.ID
	e.ResteRechercheLf = int64(cons.LfResearch.Countdown / time.Second)
	return e, nil
}

// Cout lit dans le jeu le prix (avec la population) et la durée de la prochaine amélioration.
func (j JeuOgame) Cout(c Cible, id ogame.ID) (ogame.Resources, time.Duration, error) {
	d, err := j.Bot.TechnologyDetails(c.ID, id)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	return d.Price, d.ProductionDuration, nil
}

// Lancer demande l'amélioration d'un bâtiment ou d'une recherche de forme de vie : c'est le seul
// appel qui dépense des ressources.
func (j JeuOgame) Lancer(c Cible, id ogame.ID) error {
	return j.Bot.BuildCancelable(c.ID, id)
}
