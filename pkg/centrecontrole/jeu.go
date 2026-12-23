package centrecontrole

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Bot    *wrapper.OGame
	Limite *slots.Suivi
}

func (j JeuOgame) Flotte() batiments.JeuTransport {
	return batiments.JeuOgame{Bot: j.Bot, Limite: j.Limite}
}

// Le bouton du Centre peut être grisé par le seul manque de ressources.
func (j JeuOgame) ChantierLibre(c Cible) (bool, error) {
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return false, err
	}
	return cons.Building.ID == 0, nil
}

// Cibles liste les planètes connues du robot (sans appel au jeu).
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Etat lit l'état d'une planète (lecture seule : deux pages du jeu).
func (j JeuOgame) Etat(c Cible) (Etat, error) {
	e := Etat{Niveaux: map[ogame.ID]int64{}, Autorise: map[ogame.ID]bool{}}
	cc, err := j.Bot.GetControlCenter(c.ID)
	if err != nil {
		return e, err
	}
	for _, b := range Batiments {
		if v, ok := cc.Buildings[b.ID]; ok {
			e.Niveaux[b.ID], e.Autorise[b.ID] = v.Level, v.Enabled
		}
	}
	res, err := j.Bot.GetResourcesDetails(c.ID)
	if err != nil {
		return e, err
	}
	e.Dispo = ogame.Resources{Metal: res.Metal.Available, Crystal: res.Crystal.Available, Deuterium: res.Deuterium.Available}
	e.Production = ogame.Resources{Metal: res.Metal.CurrentProduction, Crystal: res.Crystal.CurrentProduction, Deuterium: res.Deuterium.CurrentProduction}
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

// Construire lance l'amélioration.
func (j JeuOgame) Construire(c Cible, id ogame.ID) error {
	return j.Bot.BuildControlCenter(c.ID, id)
}
