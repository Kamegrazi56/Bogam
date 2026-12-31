package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/gains"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/alaingilbert/ogame/pkg/vaisseaux"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

type controlePrevu struct {
	Nom  string    `json:"nom"`
	Date time.Time `json:"date"`
}
type planeteDepenses struct {
	ID        ogame.PlanetID     `json:"id"`
	Nom       string             `json:"nom"`
	Coord     string             `json:"coord"`
	Objectifs []passage.Objectif `json:"objectifs"`
}

type depenses struct {
	Planetes  []planeteDepenses `json:"planetes"`
	parAstre  map[ogame.CelestialID][]passage.Objectif
	Attente   []string `json:"attente"`
	Incomplet []string `json:"incomplet"`
	Marchand  string   `json:"marchand,omitempty"`
	Banque    bool     `json:"banque"`
}

func bilanDepenses(r *reglage.Reglages, suivis map[string]*passage.Suivi, plan *construire.Plan) depenses {
	d := depenses{parAstre: make(map[ogame.CelestialID][]passage.Objectif), Banque: r.Actif("banque")}
	if r.Actif(sectionMarchand) {
		d.Marchand = "à vérifier"
		if suivi := suivis[sectionMarchand]; suivi != nil {
			attente, incomplet := suivi.BilanDepenses()
			if attente {
				d.Marchand = "en attente de ressources"
			} else if !incomplet {
				d.Marchand = "aucun achat en attente"
			}
		}
	}
	for _, section := range []struct{ cle, nom string }{
		{"batiments", "Bâtiments"}, {"recherches", "Recherches"}, {"vaisseaux", "Vaisseaux"}, {"construction_defenses", "Défenses"},
		{"cargos", "Cargos"}, {"formes_de_vie", "Formes de vie"}, {"centre_controle", "Centre de contrôle"},
	} {
		if !r.Actif(section.cle) {
			continue
		}
		attente, incomplet := false, true
		if suivi := suivis[section.cle]; suivi != nil {
			var liste []passage.Objectif
			attente, incomplet, liste = suivi.DetailDepenses()
			for _, o := range liste {
				o.Source = section.nom
				d.ajouter(o)
			}
		}
		if attente {
			d.Attente = append(d.Attente, section.nom)
		}
		if incomplet {
			d.Incomplet = append(d.Incomplet, section.nom)
		}
	}
	if plan != nil {
		switch plan.Etape {
		case construire.EtapeCalcul:
			d.Incomplet = append(d.Incomplet, "Plan de construction")
		case construire.EtapeEnCours:
			planAjoute := false
			for _, c := range plan.Cibles {
				if c.Etat == construire.CibleEnRoute || (!plan.EnvoisArretes && (c.Etat == construire.CiblePrevue || c.Etat == construire.CibleAttente)) {
					if !planAjoute {
						d.Attente = append(d.Attente, "Plan de construction")
						planAjoute = true
					}
					motif := "En attente de ressources"
					if c.Etat == construire.CibleEnRoute {
						motif = "Livraison en route"
					} else if c.Etat == construire.CiblePrevue {
						motif = "Prévu dans le plan"
					}
					d.ajouter(passage.Objectif{Astre: c.ID, ID: plan.Demande.ID, Nom: plan.Demande.Nom, Source: "Plan de construction", Niveau: true, Acquis: c.De, Cible: c.Vers, Motif: motif})
				}
			}
		}
	}
	return d
}

// Un plan et une automatisation peuvent viser le même niveau. De même,
// les transporteurs peuvent figurer dans deux listes de vaisseaux.
func (d *depenses) ajouter(o passage.Objectif) {
	if o.Cible <= o.Acquis {
		return
	}
	liste := d.parAstre[o.Astre]
	for i, autre := range liste {
		if autre.ID != o.ID {
			continue
		}
		source := autre.Source + " · " + o.Source
		if autre.Cible >= o.Cible {
			o = autre
		}
		o.Source = source
		liste[i] = o
		return
	}
	d.parAstre[o.Astre] = append(liste, o)
}

func (d *depenses) regrouper(planetes []wrapper.Planet) {
	for _, p := range planetes {
		c := p.Coordinate
		vue := planeteDepenses{ID: p.ID, Nom: p.Name, Coord: fmt.Sprintf("[%d:%d:%d]", c.Galaxy, c.System, c.Position), Objectifs: d.parAstre[p.GetID()]}
		if p.Moon != nil {
			for _, o := range d.parAstre[p.Moon.GetID()] {
				o.Lune = true
				vue.Objectifs = append(vue.Objectifs, o)
			}
		}
		d.Planetes = append(d.Planetes, vue)
	}
}

type bilan struct {
	Depenses depenses             `json:"depenses"`
	Modeles  []vaisseaux.Vaisseau `json:"modeles"`
	Gains    *gains.Vue           `json:"gains"`
	Actives  int                  `json:"actives"`
	Total    int                  `json:"total"`
	Pause    bool                 `json:"pause"`
	Dort     bool                 `json:"dort"`
	Sommeil  string               `json:"sommeil"`
	EnCours  []string             `json:"enCours"`
	Suite    []controlePrevu      `json:"suite"`
	Activite []journal.Ligne      `json:"activite"`
}

// Le tableau ne fait aucune lecture du jeu et n'avance aucun contrôle.
func tableau(e *echo.Echo, r *reglage.Reglages, j *journal.Journal, g *sommeil.Gardien, p *pause.Pause, refus func(string) string, suivis map[string]*passage.Suivi, bot func() *wrapper.OGame, plan func() *construire.Plan) {
	catalogue := reglage.Catalogue()
	e.GET("/compte/tableau", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		actif, dort, msg := g.Resume()
		if !actif {
			msg = "Désactivé"
		} else if msg == "" {
			msg = "En attente du premier contrôle"
		}
		b := bilan{Modeles: vaisseaux.Vaisseaux, Pause: p.EnPause(), Dort: dort, Sommeil: msg, Activite: j.Dernieres(30)}
		b.Depenses = bilanDepenses(r, suivis, plan())
		if bot != nil {
			if jeu := bot(); jeu != nil {
				b.Depenses.regrouper(jeu.GetCachedPlanets())
				b.Gains, _ = jeu.VueGains()
			}
		}
		maintenant := time.Now()
		ajouter := func(cle, nom string) {
			s := suivis[cle]
			if s == nil {
				return
			}
			cours, date := s.Lire()
			if cours {
				b.EnCours = append(b.EnCours, nom)
			} else if date.After(maintenant) {
				b.Suite = append(b.Suite, controlePrevu{nom, date})
			}
		}
		for _, section := range catalogue {
			if !section.Disponible {
				continue
			}
			b.Total++
			if !r.Actif(section.Cle) {
				continue
			}
			b.Actives++
			if section.Cle == sectionMarchand || refus(section.Cle) != "" {
				continue
			}
			ajouter(section.Cle, section.Titre)
			if section.Cle == "banque" && r.Booleen("banque", "rapat_actif") {
				ajouter(reglage.Rapatriement, "Rapatriement")
			}
		}
		sort.SliceStable(b.Suite, func(i, k int) bool { return b.Suite[i].Date.Before(b.Suite[k].Date) })
		if len(b.Suite) > 3 {
			b.Suite = b.Suite[:3]
		}
		return c.JSON(http.StatusOK, b)
	})
}

func collecterGains(ctx context.Context, bot func() *wrapper.OGame, repos func() bool) {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			delai := time.Minute
			if jeu := bot(); jeu != nil && jeu.IsLoggedIn() && !repos() {
				delai = 10 * time.Minute
				if err := jeu.ActualiserGains(); err != nil {
					log.Printf("Gains des expéditions : lecture impossible : %v", err)
				}
			}
			timer.Reset(delai)
		}
	}
}
