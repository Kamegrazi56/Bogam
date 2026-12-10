package construire

import (
	"fmt"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche le calcul sur le robot connecté au jeu. Il ne fait que des lectures.
type JeuOgame struct{ Bot *wrapper.OGame }

// Planetes liste les planètes connues du robot (sans appel au jeu). Les lunes n'ont ni mines ni forme de vie.
func (j JeuOgame) Planetes() ([]Planete, error) {
	out := []Planete{}
	for _, c := range j.Bot.GetCachedCelestials() {
		if c.GetType() == ogame.PlanetType {
			out = append(out, Planete{ID: c.GetID(), Nom: c.GetName(), Coord: c.GetCoordinate()})
		}
	}
	return out, nil
}

// Production lit le détail de la production par heure d'une planète.
func (j JeuOgame) Production(id ogame.CelestialID) (wrapper.ProductionPlanete, error) {
	return j.Bot.GetProductionPlanete(id)
}

// BonusTechs lit les technologies de forme de vie qui augmentent la production.
func (j JeuOgame) BonusTechs() ([]wrapper.BonusTech, error) {
	return j.Bot.GetBonusTechsRessources()
}

// Expeditions lit les derniers résultats d'expédition (au plus 10 pages de 50 messages).
func (j JeuOgame) Expeditions() (wrapper.ResultatsExpedition, error) {
	return j.Bot.GetResultatsExpedition(10)
}

// EnConstruction lit ce qui est en cours sur une planète (page Vue d'ensemble, lecture seule).
func (j JeuOgame) EnConstruction(id ogame.CelestialID) ([]ogame.ID, error) {
	cons, err := j.Bot.ConstructionsBeingBuilt(id)
	if err != nil {
		return nil, err
	}
	var ids []ogame.ID
	for _, c := range []ogame.Construction{cons.Building, cons.Research, cons.LfBuilding, cons.LfResearch} {
		if c.ID != 0 {
			ids = append(ids, c.ID)
		}
	}
	return ids, nil
}

// --- Plan de construction (GRAZI-213) : lectures, puis les deux seuls appels qui agissent ------------

// Lire lit l'état d'une planète pour l'amélioration demandée : niveau, file de construction, champs
// libres (mines), prix du niveau suivant lu dans le jeu, ressources et grands transporteurs.
func (j JeuOgame) Lire(p Planete, d Demande) (EtatPlanete, error) {
	e := EtatPlanete{Concernee: true, ChampsLibres: -1}
	cons, err := j.Bot.ConstructionsBeingBuilt(p.ID)
	if err != nil {
		return e, err
	}
	nomEnCours := func(id ogame.ID) string {
		if o := ogame.Objs.ByID(id); o != nil {
			return o.GetName()
		}
		return fmt.Sprintf("identifiant %d", int64(id))
	}
	switch d.Type {
	case "mine":
		rb, err := j.Bot.GetResourcesBuildings(p.ID)
		if err != nil {
			return e, err
		}
		e.Niveau = rb.ByID(d.ID)
		cel, err := j.Bot.GetCelestial(p.ID)
		if err != nil {
			return e, err
		}
		e.ChampsLibres = 0
		if f := cel.GetFields(); f.Total > f.Built {
			e.ChampsLibres = f.Total - f.Built
		}
		if cons.Building.ID != 0 {
			e.Occupee = "bâtiment en construction (" + nomEnCours(cons.Building.ID) + ")"
		}
	case "batiment_lf":
		lfb, err := j.Bot.GetLfBuildings(p.ID)
		if err != nil {
			return e, err
		}
		if want := ogame.LifeformType((int64(d.ID) - 10000) / 1000); lfb.LifeformType != want {
			e.Concernee, e.Raison = false, "autre forme de vie : ce bâtiment n'existe pas sur cette planète"
		}
		e.Niveau = lfb.ByID(d.ID)
		if cons.LfBuilding.ID != 0 {
			e.Occupee = "bâtiment de forme de vie en construction (" + nomEnCours(cons.LfBuilding.ID) + ")"
		}
	case "tech_lf":
		det, err := j.Bot.GetLfResearchDetails(p.ID)
		if err != nil {
			return e, err
		}
		trouve := false
		for _, s := range det.Slots {
			if s.TechID == d.ID && !s.Locked {
				trouve, e.Niveau = true, s.Level
				break
			}
		}
		if !trouve {
			e.Concernee, e.Raison = false, "cette recherche n'est pas posée (ou est verrouillée) sur cette planète"
		}
		if cons.LfResearch.ID != 0 {
			e.Occupee = "recherche de forme de vie en cours (" + nomEnCours(cons.LfResearch.ID) + ")"
		}
	case "plasma":
		fac, err := j.Bot.GetFacilities(p.ID)
		if err != nil {
			return e, err
		}
		if fac.ResearchLab <= 0 {
			e.Concernee, e.Raison = false, "pas de laboratoire de recherche"
		}
		techs, err := j.Bot.GetResearch()
		if err != nil {
			return e, err
		}
		e.Niveau = techs.ByID(d.ID)
		switch {
		case cons.Research.ID != 0:
			e.Occupee = "recherche en cours (" + nomEnCours(cons.Research.ID) + ")"
		case cons.Building.ID == ogame.ResearchLabID:
			e.Occupee = "laboratoire en amélioration"
		}
	default:
		return e, fmt.Errorf("type inconnu %q", d.Type)
	}
	if e.Concernee {
		td, err := j.Bot.TechnologyDetails(p.ID, d.ID)
		if err != nil {
			return e, err
		}
		e.Cout = td.Price
	}
	e.Ressources, e.Cargos, err = j.Stock(p)
	if err != nil {
		return e, err
	}
	if e.Cargos > 0 {
		e.CapCargo = j.capaciteGT()
	}
	return e, nil
}

// Stock lit les ressources et les grands transporteurs à quai d'une planète (lecture seule).
func (j JeuOgame) Stock(p Planete) (ogame.Resources, int64, error) {
	ships, err := j.Bot.GetShips(p.ID)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	r, err := j.Bot.GetResources(p.ID)
	if err != nil {
		return ogame.Resources{}, 0, err
	}
	return r, ships.LargeCargo, nil
}

// capaciteGT : capacité d'un grand transporteur (même calcul que la Banque), 0 si illisible.
func (j JeuOgame) capaciteGT() int64 {
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return 0
	}
	bonuses, _ := j.Bot.GetCachedLfBonuses()
	multiplier := float64(j.Bot.GetServerData().CargoHyperspaceTechMultiplier) / 100
	probeRaids := j.Bot.GetServer().OGameSettings().ProbeRaidsEnabled()
	return ogame.ShipsInfos{LargeCargo: 1}.Cargo(techs, bonuses, j.Bot.CharacterClass(), multiplier, probeRaids)
}

func planeteCoord(c ogame.Coordinate) ogame.Coordinate {
	c.Type = ogame.PlanetType
	return c
}

// Carburant : deutérium d'un vol de n grands transporteurs à 100 % (calcul local, sans appel au jeu ;
// il compte les systèmes vides, donc jamais moins que le vrai vol).
func (j JeuOgame) Carburant(de, vers ogame.Coordinate, n int64) int64 {
	_, fuel := j.Bot.FastFlightTime(planeteCoord(de), planeteCoord(vers), ogame.HundredPercent, ogame.ShipsInfos{LargeCargo: n}, ogame.Transport, 0)
	return fuel
}

// Duree : durée d'un vol de grands transporteurs à 100 % (calcul local, jamais plus court que le vrai vol).
func (j JeuOgame) Duree(de, vers ogame.Coordinate) time.Duration {
	secs, _ := j.Bot.FastFlightTime(planeteCoord(de), planeteCoord(vers), ogame.HundredPercent, ogame.ShipsInfos{LargeCargo: 1}, ogame.Transport, 0)
	return time.Duration(secs) * time.Second
}

// Attaques : nombre de flottes hostiles en route (liste des événements, lecture seule).
func (j JeuOgame) Attaques() (int, error) {
	a, err := j.Bot.GetAttacks()
	return len(a), err
}

// EmplacementsLibres : emplacements de flotte libres (page Flotte, lecture seule).
func (j JeuOgame) EmplacementsLibres() (int64, error) {
	_, slots, err := j.Bot.GetFleets()
	if err != nil {
		return 0, err
	}
	return slots.Total - slots.InUse, nil
}

// Transporter envoie n grands transporteurs chargés en mission Transporter, à 100 %. EnsureFleet refuse
// l'envoi si les cargos ne sont pas tous là. Agit dans le jeu.
func (j JeuOgame) Transporter(de Planete, vers Planete, n int64, charge ogame.Resources) error {
	_, err := j.Bot.EnsureFleet(de.ID, ogame.ShipsInfos{LargeCargo: n}, ogame.HundredPercent, planeteCoord(vers.Coord), ogame.Transport, charge, 0, 0)
	return err
}

// Lancer lance l'amélioration avec les mêmes appels que les tâches Bâtiments, Formes de vie et
// Recherches. Agit dans le jeu (dépense les ressources).
func (j JeuOgame) Lancer(p Planete, d Demande) error {
	switch d.Type {
	case "mine":
		return j.Bot.BuildBuilding(p.ID, d.ID)
	case "batiment_lf", "tech_lf":
		return j.Bot.BuildCancelable(p.ID, d.ID)
	case "plasma":
		return j.Bot.BuildTechnology(p.ID, d.ID)
	}
	return fmt.Errorf("type inconnu %q", d.Type)
}
