package cargos

import (
	"errors"
	"time"

	"github.com/alaingilbert/ogame/pkg/banque"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Limite *slots.Suivi
	Bot    *wrapper.OGame
	Suivi  *banque.Suivi
	Param  banque.Parametres
}

func idCargo(grands bool) ogame.ID {
	if grands {
		return ogame.LargeCargoID
	}
	return ogame.SmallCargoID
}

func cargosInfos(grands bool, n int64) ogame.ShipsInfos {
	if grands {
		return ogame.ShipsInfos{LargeCargo: n}
	}
	return ogame.ShipsInfos{SmallCargo: n}
}

// Cibles liste les planètes et lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		out = append(out, Cible{ID: c.GetID(), Coord: c.GetCoordinate(), Lune: c.GetType() == ogame.MoonType})
	}
	return out, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total, PlacesFonction: func(n int64) int64 { return j.Limite.Places(n, fleets) }}
	for _, f := range fleets {
		if f.Mission == ogame.Transport && !f.ReturnFlight && f.Resources.Total() > 0 {
			e.Transports = append(e.Transports, f.Destination)
		}
	}
	if j.Param != nil && j.Param.Booleen(Section, CleSuivreBanque) {
		vols, err := j.Suivi.VolsBanque(fleets, j.Param)
		if err != nil {
			return Etat{}, err
		}
		for _, v := range vols {
			if pose, ok := v.Pose(); ok {
				e.Banques = append(e.Banques, VolBanque{ID: v.ID, Destination: pose, Dans: v.Dans, Manuel: v.Manuel})
			}
		}
	}
	return e, nil
}

// Inventaire lit les vaisseaux, les ressources, la file du chantier et les travaux d'une planète ou
// lune (lecture seule : quelques pages du jeu).
func (j JeuOgame) Inventaire(c Cible) (Inventaire, error) {
	var inv Inventaire
	ships, err := j.Bot.GetShips(c.ID)
	if err != nil {
		return inv, err
	}
	inv.PetitsCargos, inv.GrandsCargos = ships.SmallCargo, ships.LargeCargo
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return inv, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	inv.CapaciteFlotte = ships.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids)
	if inv.Ressources, err = j.Bot.GetResources(c.ID); err != nil {
		return inv, err
	}
	file, _, err := j.Bot.GetProduction(c.ID)
	if err != nil {
		return inv, err
	}
	inv.ProductionEnCours = len(file) > 0
	for _, q := range file {
		if q.ID == idCargo(true) || q.ID == idCargo(false) {
			inv.File.AddShips(q.ID, q.Nbr)
		}
	}
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return inv, err
	}
	inv.ChantierEnTravaux = cons.Building.ID == ogame.ShipyardID || cons.Building.ID == ogame.NaniteFactoryID
	return inv, nil
}

// CapaciteCargo donne la capacité de chargement d'un cargo avec les recherches et bonus du compte.
func (j JeuOgame) CapaciteCargo(grands bool) (int64, error) {
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return 0, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	return cargosInfos(grands, 1).Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids), nil
}

// PrixCargo donne le prix d'un cargo.
func (j JeuOgame) PrixCargo(grands bool) (ogame.Resources, error) {
	ship := ogame.Objs.GetShip(idCargo(grands))
	if ship == nil {
		return ogame.Resources{}, errors.New("cargo inconnu")
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	return ship.GetPrice(1, bonuses), nil
}

// Carburant calcule le deutérium d'un vol à cette vitesse (aucune action dans le jeu).
func (j JeuOgame) Carburant(origine, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) int64 {
	_, fuel := j.Bot.FlightTime(origine, dest, vitesse, cargosInfos(grands, n), ogame.Transport, 0)
	return fuel
}

// Duree calcule la durée d'un vol à cette vitesse sans interroger le jeu.
func (j JeuOgame) Duree(origine, dest ogame.Coordinate, grands bool, vitesse ogame.Speed) time.Duration {
	secs, _ := j.Bot.FastFlightTime(origine, dest, vitesse, cargosInfos(grands, 1), ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// DureeExacte calcule la durée comme le jeu (il saute les systèmes vides ou inactifs si le serveur le
// demande) : un appel au jeu, pour vérifier la vitesse choisie.
func (j JeuOgame) DureeExacte(origine, dest ogame.Coordinate, grands bool, vitesse ogame.Speed) time.Duration {
	secs, _ := j.Bot.FlightTime(origine, dest, vitesse, cargosInfos(grands, 1), ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// Distance : distance de vol entre deux positions (sert seulement à ordonner les planètes).
func (j JeuOgame) Distance(a, b ogame.Coordinate) int64 {
	sd := j.Bot.GetServerData()
	return wrapper.Distance(a, b, sd.Galaxies, sd.Systems, 0, sd.DonutGalaxy, sd.DonutSystem)
}

// Construire met des cargos en production : un des deux appels qui agissent dans le jeu.
func (j JeuOgame) Construire(c Cible, grands bool, n int64) error {
	return j.Bot.BuildShips(c.ID, idCargo(grands), n)
}

// Envoyer envoie des cargos chargés en transport : l'autre appel qui agit dans le jeu. EnsureFleet
// refuse l'envoi si les cargos ne sont pas tous là (il n'envoie jamais un autre vaisseau).
func (j JeuOgame) Envoyer(c Cible, dest ogame.Coordinate, grands bool, n int64, charge ogame.Resources, vitesse ogame.Speed) error {
	return j.Limite.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return j.Bot.GetFleets() }, func() (ogame.Fleet, error) {
		return j.Bot.EnsureFleet(c.ID, cargosInfos(grands, n), vitesse, dest, ogame.Transport, charge, 0, 0)
	})
}
