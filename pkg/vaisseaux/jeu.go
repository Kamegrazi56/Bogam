package vaisseaux

import (
	"errors"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Limite *slots.Suivi
	Bot    *wrapper.OGame
}

// Planetes liste les planètes connues du robot (sans appel au jeu). Les lunes n'y sont jamais.
func (j JeuOgame) Planetes() ([]Planete, error) {
	out := []Planete{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			co := c.GetCoordinate()
			co.Type = ogame.PlanetType
			out = append(out, Planete{ID: c.GetID(), Coord: co})
		}
	}
	return out, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	return Etat{
		Utilises:       slots.InUse,
		Total:          slots.Total,
		EnVol:          FlottesEnVol(fleets),
		PlacesFonction: func(n int64) int64 { return j.Limite.Places(n, fleets) },
	}, nil
}

// Vaisseaux lit les vaisseaux à quai sur une planète (lecture seule).
func (j JeuOgame) Vaisseaux(p Planete) (ogame.ShipsInfos, error) {
	return j.Bot.GetShips(p.ID)
}

// Production lit les vaisseaux en cours de construction au chantier spatial (lecture seule).
func (j JeuOgame) Production(p Planete) (ogame.ShipsInfos, error) {
	file, _, err := j.Bot.GetProduction(p.ID)
	if err != nil {
		return ogame.ShipsInfos{}, err
	}
	return EnConstruction(file), nil
}

// Deuterium lit le deutérium disponible sur une planète donneuse (lecture seule).
func (j JeuOgame) Deuterium(p Planete) (int64, error) {
	res, err := j.Bot.GetResources(p.ID)
	if err != nil {
		return 0, err
	}
	return res.Deuterium, nil
}

// Chantier lit les ressources, l'état du chantier (chantier/nanites en travaux) et les types de
// vaisseaux constructibles sur la planète selon ses installations, recherches et classe (lecture seule).
func (j JeuOgame) Chantier(p Planete) (Chantier, error) {
	var ch Chantier
	res, err := j.Bot.GetResources(p.ID)
	if err != nil {
		return ch, err
	}
	ch.Ressources = res
	cons, err := j.Bot.ConstructionsBeingBuilt(p.ID)
	if err != nil {
		return ch, err
	}
	ch.ChantierEnTravaux = cons.Building.ID == ogame.ShipyardID || cons.Building.ID == ogame.NaniteFactoryID
	if ch.ChantierEnTravaux {
		return ch, nil
	}
	fac, err := j.Bot.GetFacilities(p.ID)
	if err != nil {
		return ch, err
	}
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return ch, err
	}
	classe := j.Bot.CharacterClass()
	ch.Constructibles = map[ogame.ID]bool{}
	for _, v := range Vaisseaux {
		if ship := ogame.Objs.GetShip(v.ID); ship != nil {
			ch.Constructibles[v.ID] = ship.IsAvailable(
				ogame.PlanetType,
				ogame.ResourcesBuildings{},
				ogame.LfBuildings{},
				ogame.LfResearches{},
				fac,
				techs,
				0,
				classe,
			)
		}
	}
	return ch, nil
}

// Prix donne le prix unitaire d'un vaisseau (avec bonus de forme de vie éventuels).
func (j JeuOgame) Prix(id ogame.ID) (ogame.Resources, error) {
	ship := ogame.Objs.GetShip(id)
	if ship == nil {
		return ogame.Resources{}, errors.New("vaisseau inconnu")
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	return ship.GetPrice(1, bonuses), nil
}

// CarburantEtSoute calcule le carburant d'un vol Stationner et la capacité de soute de la flotte
// pour porter son propre carburant (pour les sondes, le réservoir de 5 par sonde est compté même si
// le pillage par sondes est désactivé sur l'univers).
func (j JeuOgame) CarburantEtSoute(origine, dest ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) (int64, int64, error) {
	_, fuel := j.Bot.FlightTime(origine, dest, vitesse, ships, ogame.Park, 0)
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return 0, 0, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	soute := ships.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, true)
	return fuel, soute, nil
}

// Distance : distance de vol entre deux planètes (sert à choisir le donneur le plus proche).
func (j JeuOgame) Distance(a, b ogame.Coordinate) int64 {
	sd := j.Bot.GetServerData()
	return wrapper.Distance(a, b, sd.Galaxies, sd.Systems, 0, sd.DonutGalaxy, sd.DonutSystem)
}

// Stationner envoie les vaisseaux de surplus en mission Stationner sans ressources : un des deux
// appels qui agissent dans le jeu. EnsureFleet refuse l'envoi si tous les vaisseaux ne sont pas là.
func (j JeuOgame) Stationner(de Planete, vers ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) error {
	return j.Limite.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return j.Bot.GetFleets() }, func() (ogame.Fleet, error) {
		return j.Bot.EnsureFleet(de.ID, ships, vitesse, vers, ogame.Park, ogame.Resources{}, 0, 0)
	})
}

// Construire met des vaisseaux en production au chantier spatial : l'autre appel qui agit dans le jeu.
func (j JeuOgame) Construire(sur Planete, id ogame.ID, n int64) error {
	return j.Bot.BuildShips(sur.ID, id, n)
}
