package farm

import (
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes lit les planètes du compte.
func (j JeuOgame) Planetes() ([]Planete, error) {
	ps, err := j.Bot.GetPlanets()
	if err != nil {
		return nil, err
	}
	out := make([]Planete, 0, len(ps))
	for _, p := range ps {
		out = append(out, Planete{ID: p.GetID(), Coord: p.Coordinate})
	}
	return out, nil
}

// Etat lit les flottes en vol et les emplacements (lecture seule : la page Flotte).
func (j JeuOgame) Etat() (Etat, error) {
	fleets, slots, err := j.Bot.GetFleets()
	if err != nil {
		return Etat{}, err
	}
	e := Etat{Utilises: slots.InUse, Total: slots.Total}
	for _, f := range fleets {
		if f.Mission == ogame.Spy {
			e.SlotsOccupes++
		}
		v := Vol{Dest: f.Destination, Arrivee: time.Duration(f.ArriveIn) * time.Second, Retour: f.ReturnFlight}
		switch {
		case f.Mission == ogame.Spy && !f.ReturnFlight:
			e.Espions = append(e.Espions, v)
		case f.Mission == ogame.Attack:
			e.Attaques = append(e.Attaques, v)
		}
	}
	return e, nil
}

// Navires compte les sondes et les cargos de la planète (lecture seule).
func (j JeuOgame) Navires(p Planete) (Navires, error) {
	s, err := j.Bot.GetShips(p.ID)
	if err != nil {
		return Navires{}, err
	}
	return Navires{Sondes: s.EspionageProbe, PetitsCargos: s.SmallCargo, GrandsCargos: s.LargeCargo}, nil
}

// Deuterium lit le deutérium de la planète (lecture seule).
func (j JeuOgame) Deuterium(p Planete) (int64, error) {
	r, err := j.Bot.GetResources(p.ID)
	if err != nil {
		return 0, err
	}
	return r.Deuterium, nil
}

// Univers donne le nombre de galaxies et de systèmes (sans appel au jeu).
func (j JeuOgame) Univers() (int64, int64) {
	sd := j.Bot.GetServerData()
	return sd.Galaxies, sd.Systems
}

// Inactifs lit la vue Galaxie (lecture seule) : planètes de joueurs inactifs, ni administrateur,
// ni bannis, ni en vacances (mêmes filtres que TBot).
func (j JeuOgame) Inactifs(galaxie, systeme int64) ([]Cible, error) {
	si, err := j.Bot.GalaxyInfos(galaxie, systeme)
	if err != nil {
		return nil, err
	}
	out := []Cible{}
	for p := int64(1); p <= 15; p++ {
		pi := si.Position(p)
		if pi == nil || !pi.Inactive || pi.Administrator || pi.Banned || pi.Vacation || pi.Destroyed {
			continue
		}
		out = append(out, Cible{Coord: ogame.Coordinate{Galaxy: galaxie, System: systeme, Position: p, Type: ogame.PlanetType}, Rang: pi.Player.Rank})
	}
	return out, nil
}

// Resumes lit la liste des rapports d'espionnage de la boîte de messages (lecture seule). Les
// messages d'espionnage subi (type Action) et ceux d'une lune sont ignorés.
func (j JeuOgame) Resumes() ([]RapportResume, error) {
	msgs, err := j.Bot.GetEspionageReportMessages(1)
	if err != nil {
		return nil, err
	}
	out := []RapportResume{}
	for _, m := range msgs {
		if m.Type != ogame.Report || m.Target.Type == ogame.MoonType {
			continue
		}
		out = append(out, RapportResume{ID: m.ID, Coord: m.Target})
	}
	return out, nil
}

// Rapport lit un rapport d'espionnage détaillé (lecture seule).
func (j JeuOgame) Rapport(id int64) (Rapport, error) {
	r, err := j.Bot.GetEspionageReport(id)
	if err != nil {
		return Rapport{}, err
	}
	return Rapport{
		ID: id, Date: r.Date, Butin: r.Loot(j.Bot.CharacterClass()),
		InfoFlotte: r.HasFleetInformation, InfoDefense: r.HasDefensesInformation,
		SansDefense: r.IsDefenceless(), Inactif: r.IsInactive,
	}, nil
}

// Supprimer supprime un rapport de la boîte de messages (seulement ceux que la tâche a lus).
func (j JeuOgame) Supprimer(id int64) error { return j.Bot.DeleteMessage(id) }

// Capacite donne la capacité de chargement d'un cargo avec les recherches et bonus du compte.
func (j JeuOgame) Capacite(grands bool) (int64, error) {
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return 0, err
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	return cargos(grands, 1).Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids), nil
}

func cargos(grands bool, n int64) ogame.ShipsInfos {
	if grands {
		return ogame.ShipsInfos{LargeCargo: n}
	}
	return ogame.ShipsInfos{SmallCargo: n}
}

// Vol calcule la durée (secondes) et le carburant d'une attaque (aucune action dans le jeu).
func (j JeuOgame) Vol(origine, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) (int64, int64) {
	return j.Bot.FlightTime(origine, dest, vitesse, cargos(grands, n), ogame.Attack, 0)
}

// Espionner envoie des sondes : un des deux appels qui agissent dans le jeu. EnsureFleet refuse
// l'envoi si les sondes ne sont pas toutes là.
func (j JeuOgame) Espionner(p Planete, dest ogame.Coordinate, sondes int64) error {
	_, err := j.Bot.EnsureFleet(p.ID, ogame.ShipsInfos{EspionageProbe: sondes}, ogame.HundredPercent, dest, ogame.Spy, ogame.Resources{}, 0, 0)
	return err
}

// Attaquer envoie les cargos en attaque : l'autre appel qui agit dans le jeu.
func (j JeuOgame) Attaquer(p Planete, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) error {
	_, err := j.Bot.EnsureFleet(p.ID, cargos(grands, n), vitesse, dest, ogame.Attack, ogame.Resources{}, 0, 0)
	return err
}
