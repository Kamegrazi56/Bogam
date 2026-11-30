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

// Univers donne ce que le jeu a déjà dit de l'univers et du compte (sans appel au jeu).
func (j JeuOgame) Univers() Univers {
	sd := j.Bot.GetServerData()
	u := Univers{Systemes: sd.Systems, Donut: sd.DonutSystem, TopScore: sd.TopScore, Vitesse: sd.Speed,
		Decouvreur: j.Bot.CharacterClass().IsDiscoverer()}
	if b, err := j.Bot.GetCachedLfBonuses(); err == nil {
		u.BonusExpedition = b.LfResourceBonuses.ResourcesExpedition
	}
	return u
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total, ExpUtilises: slots.ExpInUse, ExpTotal: slots.ExpTotal}
	for _, f := range fleets {
		if f.Mission == ogame.Expedition {
			e.Retours = append(e.Retours, time.Duration(f.BackIn)*time.Second)
		}
	}
	return e, nil
}

// Navires lit les vaisseaux d'une planète ou lune (lecture seule).
func (j JeuOgame) Navires(c Cible) (ogame.ShipsInfos, error) { return j.Bot.GetShips(c.ID) }

// Capacite donne la capacité de chargement d'un vaisseau avec les recherches et bonus du compte.
func (j JeuOgame) Capacite(id ogame.ID) (int64, error) {
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return 0, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	var s ogame.ShipsInfos
	s.Set(id, 1)
	return s.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids), nil
}

// Envoyer envoie une expédition : c'est le seul appel qui agit dans le jeu (une flotte part, et son
// carburant est pris sur la planète). EnsureFleet refuse l'envoi si les vaisseaux ne sont pas tous là.
func (j JeuOgame) Envoyer(c Cible, navires ogame.ShipsInfos, dest ogame.Coordinate, carburant, heures int64) error {
	_, err := j.Bot.EnsureFleet(c.ID, navires, ogame.HundredPercent, dest, ogame.Expedition,
		ogame.Resources{Deuterium: carburant}, heures, 0)
	return err
}
