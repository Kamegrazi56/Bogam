package defense

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Limite *slots.Suivi
	Bot    *wrapper.OGame
}

// Attaques lit la liste des événements du jeu : flottes hostiles en route (lecture seule).
func (j JeuOgame) Attaques() ([]ogame.AttackEvent, error) {
	return j.Bot.GetAttacks()
}

// Cibles liste les planètes et lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate(), Lune: c.GetType() == ogame.MoonType})
	}
	return out, nil
}

// Inventaire lit les vaisseaux et les ressources d'une planète ou lune (lecture seule). Seuls les
// vaisseaux qui peuvent voler sont gardés (ni satellites solaires ni collecteurs).
func (j JeuOgame) Inventaire(c Cible) (Inventaire, error) {
	var inv Inventaire
	ships, err := j.Bot.GetShips(c.ID)
	if err != nil {
		return inv, err
	}
	for id, nb := range ships.IterFlyable() {
		inv.Vaisseaux.Set(id, nb)
	}
	if inv.Ressources, err = j.Bot.GetResources(c.ID); err != nil {
		return inv, err
	}
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return inv, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	inv.Capacite = inv.Vaisseaux.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids)
	return inv, nil
}

// Carburant calcule le deutérium d'un vol à 100 % (aucune action dans le jeu).
func (j JeuOgame) Carburant(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos) int64 {
	_, fuel := j.Bot.FlightTime(c.Coord, dest, ogame.HundredPercent, ships, ogame.Park, 0)
	return fuel
}

// Emplacements lit les emplacements de flotte (lecture seule : la page Flotte).
func (j JeuOgame) Emplacements() (int64, int64, error) {
	vols, slots, err := j.Bot.GetFleets()
	if err != nil {
		return 0, 0, err
	}
	return slots.InUse, slots.InUse + j.Limite.Places(slots.Total-slots.InUse, vols), nil
}

// Replier envoie la flotte « Stationner » vers dest : c'est le seul appel qui agit dans le jeu.
// EnsureFleet refuse l'envoi si les vaisseaux ne sont pas tous là.
func (j JeuOgame) Replier(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos, charge ogame.Resources) error {
	return j.Limite.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return j.Bot.GetFleets() }, func() (ogame.Fleet, error) {
		return j.Bot.EnsureFleet(c.ID, ships, ogame.HundredPercent, dest, ogame.Park, charge, 0, 0)
	})
}
