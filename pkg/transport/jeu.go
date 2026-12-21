package transport

import (
	"errors"
	"fmt"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

func coordVol(c ogame.Coordinate) ogame.Coordinate {
	if !EstLune(c) {
		c.Type = ogame.PlanetType
	}
	return c
}

// StockPlanete lit les ressources et les grands transporteurs à quai d'une planète (lecture seule).
func StockPlanete(bot *wrapper.OGame, id ogame.CelestialID) (ogame.Resources, int64, error) {
	ships, err := bot.GetShips(id)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	r, err := bot.GetResources(id)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	return r, ships.LargeCargo, nil
}

// CapaciteGT calcule la capacité d'un grand transporteur (même calcul que Construire et Banque).
func CapaciteGT(bot *wrapper.OGame) int64 {
	return CapaciteFlotte(bot, ogame.ShipsInfos{LargeCargo: 1})
}

// CapaciteFlotte calcule la capacité totale des vaisseaux sélectionnés.
func CapaciteFlotte(bot *wrapper.OGame, flotte ogame.ShipsInfos) int64 {
	techs, err := bot.GetResearch()
	if err != nil {
		return 0
	}
	bonuses, _ := bot.GetCachedLfBonuses()
	multiplier := float64(bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	return flotte.Cargo(techs, bonuses, bot.CharacterClass(), multiplier, probeRaids)
}

// Carburant calcule le deutérium d'un vol de n grands transporteurs à 100 % entre deux astres.
func Carburant(bot *wrapper.OGame, de, vers ogame.Coordinate, n int64) int64 {
	_, fuel := bot.FastFlightTime(coordVol(de), coordVol(vers), ogame.HundredPercent, ogame.ShipsInfos{LargeCargo: n}, ogame.Transport, 0)
	return fuel
}

// Duree calcule la durée d'un vol de grands transporteurs à 100 % entre deux astres.
func Duree(bot *wrapper.OGame, de, vers ogame.Coordinate) time.Duration {
	secs, _ := bot.FastFlightTime(coordVol(de), coordVol(vers), ogame.HundredPercent, ogame.ShipsInfos{LargeCargo: 1}, ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// Attaques renvoie le nombre de flottes hostiles en route (lecture seule).
func Attaques(bot *wrapper.OGame) (int, error) {
	a, err := bot.GetAttacks()
	return len(a), err
}

// EmplacementsLibres renvoie le nombre d'emplacements de flotte libres (lecture seule).
func EmplacementsLibres(bot *wrapper.OGame, limite *slots.Suivi, reserve int64) (int64, error) {
	vols, slots, err := bot.GetFleets()
	if err != nil {
		return 0, err
	}
	return limite.Places(max(0, slots.Total-slots.InUse-reserve), vols), nil
}

// Transporter envoie n grands transporteurs chargés en mission Transporter (100 %) entre deux planètes.
// Refuse toute lune et tout envoi sous MinCargos. EnsureFleet refuse si les cargos ne sont pas tous là.
func Transporter(bot *wrapper.OGame, limite *slots.Suivi, de, vers Planete, n int64, charge ogame.Resources) error {
	if EstLune(de.Coord) || EstLune(vers.Coord) {
		return errors.New("échange de ressources interdit depuis ou vers une lune")
	}
	return transporter(bot, limite, de, vers, n, charge)
}

// TransporterEscale n’autorise qu’un transport de la lune vers sa propre planète.
func TransporterEscale(bot *wrapper.OGame, limite *slots.Suivi, de, vers Planete, n int64, charge ogame.Resources) error {
	if !LuneLiee(de.Coord, vers.Coord) {
		return errors.New("la planète doit être liée à la lune de la banque")
	}
	return transporter(bot, limite, de, vers, n, charge)
}

func transporter(bot *wrapper.OGame, limite *slots.Suivi, de, vers Planete, n int64, charge ogame.Resources) error {
	if n < MinCargos {
		return fmt.Errorf("au moins %d grands transporteurs requis (%d demandé)", MinCargos, n)
	}
	return limite.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return bot.GetFleets() }, func() (ogame.Fleet, error) {
		return bot.EnsureFleet(de.ID, ogame.ShipsInfos{LargeCargo: n}, ogame.HundredPercent, coordVol(vers.Coord), ogame.Transport, charge, 0, 0)
	})
}
