package batiments

import (
	"errors"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// JeuOgame branche la tâche sur le robot connecté au jeu.
type JeuOgame struct {
	Limite *slots.Suivi
	Bot    *wrapper.OGame
}

// Cibles liste les planètes et lunes connues du robot (sans appel au jeu).
func (j JeuOgame) Cibles() ([]Cible, error) {
	out := []Cible{}
	for _, c := range j.Bot.GetCachedCelestials() {
		out = append(out, Cible{ID: c.GetID(), Nom: c.GetName(), Coord: c.GetCoordinate(), Lune: c.GetType() == ogame.MoonType})
	}
	return out, nil
}

// Etat lit l'état d'une planète ou lune (lecture seule : quelques pages du jeu).
func (j JeuOgame) Etat(c Cible) (Etat, error) {
	e := Etat{Niveaux: map[ogame.ID]int64{}, Recherches: map[ogame.ID]int64{}}
	cel, err := j.Bot.GetCelestial(c.ID)
	if err != nil {
		return e, err
	}
	if f := cel.GetFields(); f.Total > f.Built {
		e.ChampsLibres = f.Total - f.Built
	}
	var rb ogame.ResourcesBuildings
	if !c.Lune {
		if rb, err = j.Bot.GetResourcesBuildings(c.ID); err != nil {
			return e, err
		}
	}
	fac, err := j.Bot.GetFacilities(c.ID)
	if err != nil {
		return e, err
	}
	techs, err := j.Bot.GetResearch()
	if err != nil {
		return e, err
	}
	for _, n := range Niveaux {
		if n.ID.IsResourceBuilding() {
			e.Niveaux[n.ID] = rb.ByID(n.ID)
		} else {
			e.Niveaux[n.ID] = fac.ByID(n.ID)
		}
		if obj := ogame.Objs.ByID(n.ID); obj != nil {
			for rid := range obj.GetRequirements() {
				if rid.IsTech() {
					e.Recherches[rid] = techs.ByID(rid)
				}
			}
		}
	}
	res, err := j.Bot.GetResourcesDetails(c.ID)
	if err != nil {
		return e, err
	}
	e.Energie = res.Energy.Available
	e.Dispo = ogame.Resources{Metal: res.Metal.Available, Crystal: res.Crystal.Available, Deuterium: res.Deuterium.Available}
	e.Capacite = ogame.Resources{Metal: res.Metal.StorageCapacity, Crystal: res.Crystal.StorageCapacity, Deuterium: res.Deuterium.StorageCapacity}
	e.Production = ogame.Resources{Metal: res.Metal.CurrentProduction, Crystal: res.Crystal.CurrentProduction, Deuterium: res.Deuterium.CurrentProduction}
	cons, err := j.Bot.ConstructionsBeingBuilt(c.ID)
	if err != nil {
		return e, err
	}
	e.Construction = cons.Building.ID
	e.ResteConstruct = int64(cons.Building.Countdown / time.Second)
	e.RechercheEnCours = cons.Research.ID != 0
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

// Construire lance l'amélioration : c'est le seul appel qui dépense des ressources.
func (j JeuOgame) Construire(c Cible, id ogame.ID) error {
	return j.Bot.BuildBuilding(c.ID, id)
}

// Stock lit les ressources et les grands transporteurs à quai d'une planète (refuse toute lune).
func (j JeuOgame) Stock(c Cible) (ogame.Resources, int64, error) {
	if c.Lune || transport.EstLune(c.Coord) {
		return ogame.Resources{}, 0, errors.New("échange de ressources interdit sur une lune")
	}
	return transport.StockPlanete(j.Bot, c.ID)
}

// CapaciteGT donne la capacité d'un grand transporteur (même calcul que Construire et Banque).
func (j JeuOgame) CapaciteGT() int64 { return transport.CapaciteGT(j.Bot) }

// Carburant calcule le deutérium d'un vol de n grands transporteurs entre deux planètes.
func (j JeuOgame) Carburant(de, vers ogame.Coordinate, n int64) int64 {
	return transport.Carburant(j.Bot, de, vers, n)
}

// Duree calcule la durée d'un vol de grands transporteurs entre deux planètes.
func (j JeuOgame) Duree(de, vers ogame.Coordinate) time.Duration {
	return transport.Duree(j.Bot, de, vers)
}

// Attaques renvoie le nombre de flottes hostiles en route (lecture seule).
func (j JeuOgame) Attaques() (int, error) { return transport.Attaques(j.Bot) }

// EmplacementsLibres renvoie le nombre d'emplacements de flotte libres (lecture seule).
func (j JeuOgame) EmplacementsLibres() (int64, error) {
	return transport.EmplacementsLibres(j.Bot, j.Limite, 0)
}

// Transporter envoie n grands transporteurs en mission Transporter (100 %) entre deux planètes.
func (j JeuOgame) Transporter(de, vers Cible, n int64, charge ogame.Resources) error {
	if de.Lune || vers.Lune {
		return errors.New("échange de ressources interdit depuis ou vers une lune")
	}
	return transport.Transporter(j.Bot, j.Limite, versPlaneteTransport(de), versPlaneteTransport(vers), n, charge)
}
