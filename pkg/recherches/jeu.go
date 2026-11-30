package recherches

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Cibles liste les planètes connues du robot (sans appel au jeu). Les lunes n'ont pas de laboratoire utile.
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Laboratoire lit le niveau du laboratoire d'une planète (une seule page du jeu).
func (j JeuOgame) Laboratoire(c Cible) (int64, error) {
	fac, err := j.Bot.GetFacilities(c.ID)
	if err != nil {
		return 0, err
	}
	return fac.ResearchLab, nil
}

// Etat lit l'état de la planète et des recherches (lecture seule : quelques pages du jeu).
func (j JeuOgame) Etat(c Cible) (Etat, error) {
	e := Etat{Recherches: map[ogame.ID]int64{}}
	fac, err := j.Bot.GetFacilities(c.ID)
	if err != nil {
		return e, err
	}
	e.Laboratoire = fac.ResearchLab
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return e, err
	}
	for _, n := range Niveaux {
		e.Recherches[n.ID] = techs.ByID(n.ID)
	}
	res, err := j.Bot.GetResourcesDetails(c.ID)
	if err != nil {
		return e, err
	}
	e.Dispo = ogame.Resources{Metal: res.Metal.Available, Crystal: res.Crystal.Available, Deuterium: res.Deuterium.Available}
	e.Production = ogame.Resources{Metal: res.Metal.CurrentProduction, Crystal: res.Crystal.CurrentProduction, Deuterium: res.Deuterium.CurrentProduction}
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return e, err
	}
	e.Recherche = cons.Research.ID
	e.ResteRecherche = int64(cons.Research.Countdown / time.Second)
	e.LaboEnHausse = cons.Building.ID == ogame.ResearchLabID
	e.ResteLabo = int64(cons.Building.Countdown / time.Second)
	return e, nil
}

// Cout lit dans le jeu le prix et la durée de la prochaine amélioration.
func (j JeuOgame) Cout(c Cible, id ogame.ID) (ogame.Resources, time.Duration, error) {
	d, err := j.Bot.TechnologyDetails(c.ID, id)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	return d.Price, d.ProductionDuration, nil
}

// Lancer demande la recherche : c'est le seul appel qui dépense des ressources.
func (j JeuOgame) Lancer(c Cible, id ogame.ID) error {
	return j.Bot.BuildTechnology(c.ID, id)
}
