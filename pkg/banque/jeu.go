package banque

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Limite *slots.Suivi
	Bot    *wrapper.OGame
	Suivi  *Suivi
	Param  Parametres
}

// Lunes liste les lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Lunes() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.MoonType {
			co := c.GetCoordinate()
			co.Type = ogame.MoonType
			out = append(out, Cible{ID: c.GetID(), Coord: co})
		}
	}
	return out, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte). Une banque en vol
// est une flotte « Stationner », qui part d'une lune et arrive sur une lune.
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total, PlacesFonction: func(n int64) int64 { return j.Limite.Places(n, fleets) }}
	e.Vols, err = j.Suivi.VolsBanque(fleets, j.Param)
	if err != nil {
		return Etat{}, err
	}
	for _, f := range fleets {
		// Un rapatriement : transport (aller) chargé de ressources vers une lune.
		if f.Mission == ogame.Transport && !f.ReturnFlight && f.Resources.Total() > 0 && f.Destination.Type == ogame.MoonType {
			e.Rapatriements = append(e.Rapatriements, Vol{Origine: f.Origin, Destination: f.Destination, Dans: time.Duration(f.ArriveIn) * time.Second})
		}
		// Un transport chargé (aller) vers une planète : étape 1 du rapatriement de la banque.
		if f.Mission == ogame.Transport && !f.ReturnFlight && f.Resources.Total() > 0 && f.Destination.Type == ogame.PlanetType {
			e.TransportsPlanete = append(e.TransportsPlanete, Vol{Origine: f.Origin, Destination: f.Destination, Dans: time.Duration(f.ArriveIn) * time.Second})
		}
	}
	return e, nil
}

// Vaisseaux lit les vaisseaux des types cochés posés sur une lune (lecture seule, sans lire les
// ressources : elles sont lues en direct au moment de l'envoi après le choix de destination et vitesse).
func (j JeuOgame) Vaisseaux(c Cible, types []ogame.ID) (ogame.ShipsInfos, error) {
	ships, err := j.Bot.GetShips(c.ID)
	if err != nil {
		return ogame.ShipsInfos{}, err
	}
	return Flotte(ships, types), nil
}

// Vols calcule la durée et le carburant estimés pour toutes les vitesses vers une lune (au plus une
// vérification de cible par lune, aucune action dans le jeu).
func (j JeuOgame) Vols(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos) []Option {
	estimes := j.Bot.FlightTimeForSpeeds(c.Coord, dest, Vitesses(), ships, Mission, 0)
	out := make([]Option, 0, len(estimes))
	for _, e := range estimes {
		out = append(out, Option{
			Destination: dest,
			Vitesse:     e.Speed,
			Duree:       time.Duration(e.Secs) * time.Second,
			Carburant:   e.Fuel,
		})
	}
	return out
}

// EnvoyerTout envoie la flotte « Stationner » vers dest à la vitesse choisie, en lisant en direct
// les ressources et données exactes de la page Flotte d'OGame (« Tout emporter »). EnsureFleetAllResources refuse l'envoi si les vaisseaux ne sont pas
// tous là ou s'il manque du deutérium.
func (j JeuOgame) EnvoyerTout(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) (ogame.Fleet, error) {
	return j.Bot.EnsureFleetAllResources(c.ID, ships, vitesse, dest, Mission, 0, 0)
}

func (j JeuOgame) Rappeler(id ogame.FleetID) error { return j.Bot.CancelFleet(id) }

// HeureServeur donne l'heure du serveur de jeu (lecture seule) : le planning de la banque s'y règle.
func (j JeuOgame) HeureServeur() (time.Time, error) { return j.Bot.ServerTime() }

// --- Rapatriement des ressources vers la banque (grands transporteurs, mission Transporter) ---------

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

// Stock lit les grands transporteurs, leur capacité et les ressources d'une planète (lecture seule).
func (j JeuOgame) Stock(p Planete) (Stock, error) {
	var s Stock
	ships, err := j.Bot.GetShips(p.ID)
	if err != nil {
		return s, err
	}
	s.Cargos = ships.LargeCargo
	if s.Ressources, err = j.Bot.GetResources(p.ID); err != nil {
		return s, err
	}
	if s.Cargos == 0 {
		return s, nil
	}
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return s, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	s.Capacite = ogame.ShipsInfos{LargeCargo: 1}.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids)
	return s, nil
}

// Duree calcule la durée d'un vol de grands transporteurs sans interroger le jeu.
func (j JeuOgame) Duree(de, vers ogame.Coordinate, v ogame.Speed) time.Duration {
	secs, _ := j.Bot.FastFlightTime(de, vers, v, ogame.ShipsInfos{LargeCargo: 1}, ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// DureeExacte : comme Duree, avec les systèmes que le jeu saute (un appel au jeu : pour vérifier).
func (j JeuOgame) DureeExacte(de, vers ogame.Coordinate, v ogame.Speed) time.Duration {
	secs, _ := j.Bot.FlightTime(de, vers, v, ogame.ShipsInfos{LargeCargo: 1}, ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// Carburant : deutérium d'un vol de n grands transporteurs (aucune action dans le jeu).
func (j JeuOgame) Carburant(de, vers ogame.Coordinate, n int64, v ogame.Speed) int64 {
	_, fuel := j.Bot.FlightTime(de, vers, v, ogame.ShipsInfos{LargeCargo: n}, ogame.Transport, 0)
	return fuel
}

// Transporter envoie n grands transporteurs chargés en mission Transporter : le seul appel du
// rapatriement qui agit dans le jeu. EnsureFleet refuse l'envoi si les cargos ne sont pas tous là.
func (j JeuOgame) Transporter(p Planete, vers ogame.Coordinate, n int64, charge ogame.Resources, v ogame.Speed) error {
	return j.Limite.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return j.Bot.GetFleets() }, func() (ogame.Fleet, error) {
		return j.Bot.EnsureFleet(p.ID, ogame.ShipsInfos{LargeCargo: n}, v, vers, ogame.Transport, charge, 0, 0)
	})
}
