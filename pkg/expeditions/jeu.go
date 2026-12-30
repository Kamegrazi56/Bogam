package expeditions

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes liste les planètes et lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Planetes() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		co := c.GetCoordinate()
		co.Type = c.GetType() // planète ou lune : sert à reconnaître le départ choisi
		out = append(out, Cible{ID: c.GetID(), Coord: co})
	}
	return out, nil
}

// Univers donne ce que le jeu a déjà dit de l'univers (sans appel au jeu).
func (j JeuOgame) Univers() Univers {
	sd := j.Bot.GetServerData()
	return Univers{Systemes: sd.Systems, Donut: sd.DonutSystem}
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	return etatFlottes(fleets, slots), nil
}

func etatFlottes(fleets []ogame.Fleet, slots ogame.Slots) Etat {
	e := Etat{Utilises: slots.InUse, Total: slots.Total, ExpUtilises: slots.ExpInUse, ExpTotal: slots.ExpTotal}
	e.ParDepart = make(map[ogame.Coordinate]int)
	for _, f := range fleets {
		if f.Mission == ogame.Expedition {
			e.ParDepart[f.Origin]++
			e.Retours = append(e.Retours, time.Duration(f.BackIn)*time.Second)
		}
	}
	return e
}

// Navires lit les vaisseaux d'une planète ou lune (lecture seule).
func (j JeuOgame) Navires(c Cible) (ogame.ShipsInfos, error) { return j.Bot.GetShips(c.ID) }

// Envoyer envoie une expédition : c'est le seul appel qui agit dans le jeu (une flotte part, et son
// carburant est pris sur la planète). EnsureFleet refuse l'envoi si les vaisseaux ne sont pas tous là.
func (j JeuOgame) Envoyer(c Cible, navires ogame.ShipsInfos, dest ogame.Coordinate, carburant, heures int64) error {
	_, err := j.Bot.EnsureFleet(c.ID, navires, ogame.HundredPercent, dest, ogame.Expedition,
		ogame.Resources{Deuterium: carburant}, heures, 0)
	return err
}

// HeureServeur donne l'heure du serveur de jeu (lecture seule) : le planning des expéditions s'y règle.
func (j JeuOgame) HeureServeur() (time.Time, error) { return j.Bot.ServerTime() }
