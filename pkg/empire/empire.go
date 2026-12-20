// Package empire rassemble les niveaux d'une planète sans lancer d'action dans le jeu.
package empire

import (
	"context"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/centrecontrole"
	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/formesdevie"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

type reglages interface {
	Entier(string, string) int
	Texte(string, string) string
	Actif(string) bool
}

type lecture interface {
	GetResourcesBuildings(ogame.CelestialID, ...wrapper.Option) (ogame.ResourcesBuildings, error)
	GetFacilities(ogame.CelestialID, ...wrapper.Option) (ogame.Facilities, error)
	GetControlCenter(ogame.CelestialID) (wrapper.ControlCenter, error)
	NiveauxVie(ogame.CelestialID, bool) ([]wrapper.NiveauVie, error)
	ConstructionsBeingBuilt(ogame.CelestialID) (ogame.Constructions, error)
	GetResourcesDetails(ogame.CelestialID) (ogame.ResourcesDetails, error)
	TechnologyDetails(ogame.CelestialID, ogame.ID) (ogame.TechnologyDetails, error)
}

type niveau struct {
	ID            ogame.ID
	Nom           string
	Groupe        int
	Valeur, Cible int64
	Etat, Source  string
}

type colonne struct {
	Niveaux       []niveau
	Indisponibles []string
}

func ciblePlan(plan *construire.Plan, id ogame.CelestialID) (ogame.ID, construire.CiblePlan) {
	if plan != nil && (plan.Etape == construire.EtapeEnCours || plan.Etape == construire.EtapePret) {
		for _, c := range plan.Cibles {
			if c.ID == id && (c.Etat == construire.CibleAttente || c.Etat == construire.CiblePrevue || c.Etat == construire.CibleEnRoute) {
				return plan.Demande.ID, c
			}
		}
	}
	return 0, construire.CiblePlan{}
}

func lire(ctx context.Context, jeu lecture, p construire.Planete, r reglages, plan *construire.Plan) colonne {
	var col colonne
	manque := func(s string) { col.Indisponibles = append(col.Indisponibles, s) }
	coord := [3]int64{p.Coord.Galaxy, p.Coord.System, p.Coord.Position}
	objectif := func(section string) func(string, string) int {
		exclus, err := batiments.ParserExclusions(r.Texte(section, "exclure"))
		if err != nil {
			manque("exclusions " + section)
		}
		if err != nil || exclus[coord] {
			return func(string, string) int { return 0 }
		}
		return r.Entier
	}
	ajouter := func(g int, id ogame.ID, nom string, val, max int64, section string) {
		n := niveau{ID: id, Nom: nom, Groupe: g, Valeur: val}
		if max > val {
			n.Cible = max
			n.Source = "Réglages"
			if !r.Actif(section) {
				n.Source = "Réglages · inactif"
			}
			n.Etat = "objectif"
		}
		col.Niveaux = append(col.Niveaux, n)
	}
	id := p.ID
	rb, er := jeu.GetResourcesBuildings(id)
	if er != nil {
		manque("ressources")
	}
	fac, ef := jeu.GetFacilities(id)
	if ef != nil {
		manque("installations")
	}
	maxB := batiments.LireMaxima(objectif(batiments.Section), false)
	for _, b := range batiments.Niveaux {
		if b.Lune {
			continue
		}
		if b.ID.IsResourceBuilding() {
			if er == nil {
				ajouter(0, b.ID, batiments.Nom(b.ID), rb.ByID(b.ID), maxB[b.ID], batiments.Section)
			}
		} else if ef == nil {
			ajouter(1, b.ID, batiments.Nom(b.ID), fac.ByID(b.ID), maxB[b.ID], batiments.Section)
		}
	}
	if ef == nil {
		ajouter(1, ogame.AllianceDepotID, "Dépôt de ravitaillement", fac.AllianceDepot, 0, "")
	}
	if ctx.Err() != nil {
		return col
	}
	cc, err := jeu.GetControlCenter(id)
	if err != nil || len(cc.Buildings) < len(centrecontrole.Batiments) {
		manque("centre de contrôle")
	}
	maxC := centrecontrole.LireMaxima(objectif(centrecontrole.Section))
	for _, b := range centrecontrole.Batiments {
		if v, ok := cc.Buildings[b.ID]; ok && err == nil {
			ajouter(2, b.ID, b.Nom, v.Level, maxC[b.ID], centrecontrole.Section)
		}
	}
	lf, err := jeu.NiveauxVie(id, false)
	if err != nil {
		manque("formes de vie")
	} else if len(lf) > 0 {
		if len(lf) != formesdevie.NbBatiments {
			manque("certains bâtiments de formes de vie")
		}
		lireMax := objectif(formesdevie.Section)
		for _, b := range lf {
			cle := formesdevie.CleBatiment(int(b.ID % 100))
			ajouter(3, b.ID, b.Nom, b.Niveau, int64(lireMax(formesdevie.Section, cle)), formesdevie.Section)
		}
		techs, err := jeu.NiveauxVie(id, true)
		if err != nil {
			manque("recherches de formes de vie")
		} else {
			for _, s := range techs {
				ajouter(4, s.ID, s.Nom, s.Niveau, 0, "")
			}
		}
	}
	if ctx.Err() != nil {
		return col
	}
	cons, err := jeu.ConstructionsBeingBuilt(id)
	if err != nil {
		manque("chantiers")
		cons = ogame.Constructions{}
	}
	pid, c := ciblePlan(plan, id)
	var stock ogame.ResourcesDetails
	var stockErr error
	lu, prixInconnu := false, false
	for i := range col.Niveaux {
		n := &col.Niveaux[i]
		if n.ID == cons.Building.ID || n.ID == cons.LfBuilding.ID || n.ID == cons.LfResearch.ID {
			n.Etat = "cours"
			n.Cible = n.Valeur + 1
			n.Source = ""
			continue
		}
		if n.ID == pid && c.Vers > n.Valeur {
			n.Source = "Construire"
			n.Cible = c.Vers
			n.Etat = c.Etat
			if c.Etat != construire.CiblePrevue {
				continue
			}
		}
		if n.Cible == 0 || ctx.Err() != nil {
			continue
		}
		if !lu {
			stock, stockErr = jeu.GetResourcesDetails(id)
			lu = true
			if stockErr != nil {
				manque("stocks")
			}
		}
		if stockErr != nil {
			continue
		}
		d, err := jeu.TechnologyDetails(id, n.ID)
		if err != nil || d.Price.Total() == 0 {
			prixInconnu = true
			continue
		}
		if !stock.Available().CanAfford2(d.Price, true) || (d.Price.Energy > 0 && stock.Energy.Available < d.Price.Energy) {
			n.Etat = construire.CibleAttente
		}
	}
	if prixInconnu {
		manque("certains coûts")
	}
	return col
}
