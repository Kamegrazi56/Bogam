package main

import (
	"net/http"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/labstack/echo/v4"
)

type controlePrevu struct {
	Nom  string    `json:"nom"`
	Date time.Time `json:"date"`
}
type bilan struct {
	Actives  int             `json:"actives"`
	Total    int             `json:"total"`
	Pause    bool            `json:"pause"`
	Dort     bool            `json:"dort"`
	Sommeil  string          `json:"sommeil"`
	EnCours  []string        `json:"enCours"`
	Suite    []controlePrevu `json:"suite"`
	Activite []journal.Ligne `json:"activite"`
}

// Le tableau ne fait aucune lecture du jeu et n'avance aucun contrôle.
func tableau(e *echo.Echo, r *reglage.Reglages, j *journal.Journal, g *sommeil.Gardien, p *pause.Pause, refus func(string) string, suivis map[string]*passage.Suivi) {
	catalogue := reglage.Catalogue()
	e.GET("/compte/tableau", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		actif, dort, msg := g.Resume()
		if !actif {
			msg = "Désactivé"
		} else if msg == "" {
			msg = "En attente du premier contrôle"
		}
		b := bilan{Pause: p.EnPause(), Dort: dort, Sommeil: msg, Activite: j.Dernieres(30)}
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
			if refus(section.Cle) != "" {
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
