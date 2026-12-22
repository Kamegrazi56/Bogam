package reglage

import (
	"net/http"

	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

// Rapatriement dispose de sa propre boucle dans la rubrique Banque.
const Rapatriement = "rapatriement"

// Brancher relie une action à une seule boucle, avant le démarrage du serveur.
func (r *Reglages) Brancher(action string) <-chan struct{} {
	if r.passages == nil {
		r.passages = make(map[string]chan struct{})
	}
	if r.passages[action] != nil {
		panic("Passage déjà branché : " + action)
	}
	ch := make(chan struct{})
	r.passages[action] = ch
	return ch
}

func (r *Reglages) RoutesPassages(e *echo.Echo, refus func(string) string) {
	e.POST("/reglage/passage/:action", func(c echo.Context) error {
		erreur := func(code int, msg string) error { return c.JSON(code, map[string]string{"error": msg}) }
		if c.Request().Header.Get("X-Bogam") != "1" {
			return erreur(http.StatusForbidden, "Action refusée.")
		}
		action := c.Param("action")
		ch := r.passages[action]
		if ch == nil {
			return erreur(http.StatusNotFound, "Tâche inconnue.")
		}
		section := action
		if action == Rapatriement {
			section = "banque"
			if !r.Booleen(section, "rapat_actif") {
				return erreur(http.StatusConflict, "Le rapatriement est désactivé.")
			}
		}
		if !r.Actif(section) {
			return erreur(http.StatusConflict, "La tâche est désactivée.")
		}
		if msg := refus(section); msg != "" {
			return erreur(http.StatusConflict, msg)
		}
		select {
		case ch <- struct{}{}:
			return c.NoContent(http.StatusAccepted)
		default:
			return erreur(http.StatusConflict, "Tâche déjà occupée. Réessayez dans quelques instants.")
		}
	})
}

// RouteHoraires lit les horaires sans solliciter le jeu.
func (r *Reglages) RouteHoraires(e *echo.Echo, refus func(string) string, suivis map[string]*passage.Suivi) {
	e.GET("/reglage/horaires", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		result := make(map[string]passage.Horaires)
		for cle, suivi := range suivis {
			section := cle
			if cle == Rapatriement {
				section = "banque"
				if !r.Booleen(section, "rapat_actif") {
					continue
				}
			}
			if !r.Actif(section) {
				continue
			}
			h := suivi.Horaires()
			if refus(section) != "" {
				h.Prochain = nil
			}
			result[cle] = h
		}
		return c.JSON(http.StatusOK, result)
	})
}
