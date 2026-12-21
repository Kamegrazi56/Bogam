package orion

import (
	"net/http"
	"sort"
	"strings"

	"github.com/labstack/echo/v4"
)

func nomMission(nom string) string { return strings.Join(strings.Fields(nom), " ") }

func (t *Tache) selectionActive() bool {
	return strings.Trim(t.param.Texte(Section, "missions"), " ;\t\r\n") != ""
}

// "*" preserves the behaviour of accounts created before the filter existed.
func (t *Tache) autorise(nom string) bool {
	if !t.peutAgir() {
		return false
	}
	choix := t.param.Texte(Section, "missions")
	if choix == "*" {
		return true
	}
	nom = nomMission(nom)
	if nom == "" {
		return false
	}
	for _, v := range strings.Split(choix, ";") {
		if strings.EqualFold(nomMission(v), nom) {
			return true
		}
	}
	return false
}

// Routes only reads already discovered deliveries. Never spend lithium for a preview.
func (t *Tache) Routes(e *echo.Echo) {
	e.POST("/reglage/orion/livraisons", func(c echo.Context) error {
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
		offres, err := jeu.GetOrionDeliveries(id)
		if err != nil {
			return c.String(502, "Lecture du scanner impossible.")
		}
		noms := []string{}
		vus := map[string]bool{}
		for _, o := range offres {
			nom := nomMission(o.Name)
			cle := strings.ToLower(nom)
			if nom != "" && nom != "*" && !strings.Contains(nom, ";") && !vus[cle] {
				noms = append(noms, nom)
				vus[cle] = true
			}
		}
		sort.Strings(noms)
		return c.JSON(200, noms)
	})
}
