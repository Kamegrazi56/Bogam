package batiments

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Cibles liste les planètes et lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate(), Lune: c.GetType() == ogame.MoonType})
	}
	return out, nil
}

// Etat lit l'état d'une planète ou lune (lecture seule : quelques pages du jeu).
func (j JeuOgame) Etat(c Cible) (Etat, error) {
	e := Etat{Niveaux: map[ogame.ID]int64{}, Recherches: map[ogame.ID]int64{}}
	cel, err := j.Bot.GetCelestial(c.ID)
	if err != nil {
		return e, err
	}
	if f := cel.GetFields(); f.Total > f.Built {
		e.ChampsLibres = f.Total - f.Built
	}
	var rb ogame.ResourcesBuildings
	if !c.Lune {
		if rb, err = j.Bot.GetResourcesBuildings(c.ID); err != nil {
			return e, err
		}
	}
	fac, err := j.Bot.GetFacilities(c.ID)
	if err != nil {
		return e, err
	}
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return e, err
	}
	for _, n := range Niveaux {
		if n.ID.IsResourceBuilding() {
			e.Niveaux[n.ID] = rb.ByID(n.ID)
		} else {
			e.Niveaux[n.ID] = fac.ByID(n.ID)
		}
		if obj := ogame.Objs.ByID(n.ID); obj != nil {
			for rid := range obj.GetRequirements() {
				if rid.IsTech() {
					e.Recherches[rid] = techs.ByID(rid)
				}
			}
		}
	}
	res, err := j.Bot.GetResourcesDetails(c.ID)
	if err != nil {
		return e, err
	}
	e.Energie = res.Energy.Available
	e.Dispo = ogame.Resources{Metal: res.Metal.Available, Crystal: res.Crystal.Available, Deuterium: res.Deuterium.Available}
	e.Capacite = ogame.Resources{Metal: res.Metal.StorageCapacity, Crystal: res.Crystal.StorageCapacity, Deuterium: res.Deuterium.StorageCapacity}
	e.Production = ogame.Resources{Metal: res.Metal.CurrentProduction, Crystal: res.Crystal.CurrentProduction, Deuterium: res.Deuterium.CurrentProduction}
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return e, err
	}
	e.Construction = cons.Building.ID
	e.ResteConstruct = int64(cons.Building.Countdown / time.Second)
	e.RechercheEnCours = cons.Research.ID != 0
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

// Construire lance l'amélioration : c'est le seul appel qui dépense des ressources.
func (j JeuOgame) Construire(c Cible, id ogame.ID) error {
	return j.Bot.BuildBuilding(c.ID, id)
}
