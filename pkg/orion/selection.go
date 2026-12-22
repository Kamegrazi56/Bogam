package orion

import (
	"net/http"
	"sort"
	"strings"

	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

func nomMission(nom string) string { return strings.Join(strings.Fields(nom), " ") }

func (t *Tache) selectionActive() bool {
	return t.secteurActif(false) || t.secteurActif(true) || t.combatActif(false) || t.combatActif(true)
}

func (t *Tache) secteurActif(pvp bool) bool {
	return t.ressourcesAutorisees(pvp) != 0
}

func (t *Tache) ressourcesAutorisees(pvp bool) wrapper.OrionResources {
	cle := "livraisons_jce"
	if pvp {
		cle = "livraisons_jcj"
	}
	if !t.param.Booleen(Section, cle) {
		return 0
	}
	var choix wrapper.OrionResources
	if t.param.Booleen(Section, cle+"_metal") {
		choix |= wrapper.OrionMetal
	}
	if t.param.Booleen(Section, cle+"_cristal") {
		choix |= wrapper.OrionCrystal
	}
	if t.param.Booleen(Section, cle+"_deuterium") {
		choix |= wrapper.OrionDeuterium
	}
	return choix
}

// Routes only reads already discovered deliveries. Never spend lithium for a preview.
func (t *Tache) Routes(e *echo.Echo) {
	e.POST("/reglage/orion/livraisons", t.lectureScanner)
	e.POST("/reglage/orion/missions", t.lectureScanner)
}

func (t *Tache) lectureScanner(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if c.Request().Header.Get("X-Bogam") != "1" {
		return c.NoContent(http.StatusForbidden)
	}
	jeu := t.jeu()
	if jeu == nil || t.auRepos() {
		return c.String(409, "Jeu indisponible ou robot au repos.")
	}
	id := choisirPlanete(jeu, c.FormValue("origine"), 0)
	if id == 0 {
		return c.String(400, "Cochez une planète de départ accessible.")
	}
	if c.Path() == "/reglage/orion/missions" {
		offres, err := jeu.GetOrionOffers(id)
		if err != nil {
			return c.String(502, "Lecture du scanner impossible.")
		}
		return c.JSON(200, offres)
	}
	offres, err := jeu.GetOrionDeliveries(id)
	if err != nil {
		return c.String(502, "Lecture du scanner impossible.")
	}
	noms := []string{}
	vus := map[string]bool{}
	for _, o := range offres {
		if o.PvP {
			continue
		} // Ancienne route réservée au JcE.
		nom := nomMission(o.Name)
		cle := strings.ToLower(nom)
		if nom != "" && nom != "*" && !strings.Contains(nom, ";") && !vus[cle] {
			noms = append(noms, nom)
			vus[cle] = true
		}
	}
	sort.Strings(noms)
	return c.JSON(200, noms)
}
