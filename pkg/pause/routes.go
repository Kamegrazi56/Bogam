package pause

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

// etatJSON est ce que la barre du haut lit : en pause ou non, et la fin éventuelle.
type etatJSON struct {
	EnPause bool       `json:"enPause"`
	Fin     *time.Time `json:"fin,omitempty"` // seulement si la pause se termine toute seule
}

func (p *Pause) etatJSON() etatJSON {
	s := etatJSON{EnPause: p.EnPause()}
	if f := p.Fin(); !f.IsZero() {
		s.Fin = &f
	}
	return s
}

// Routes ajoute /pause/api : GET lit l'état, POST {"enPause":true|false} met le robot en pause (sans
// fin, jusqu'à la reprise) ou le relance. Le POST demande l'en-tête X-Bogam: 1, comme les autres pages.
// Le bouton On/Off de la barre du haut s'en sert.
func (p *Pause) Routes(e *echo.Echo) {
	e.GET("/pause/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, p.etatJSON())
	})
	e.POST("/pause/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		var in struct {
			EnPause *bool `json:"enPause"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 1<<10))
		if err := dec.Decode(&in); err != nil || in.EnPause == nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Données illisibles."})
		}
		changed, err := p.Mettre(*in.EnPause, "Bandeau", 0)
		if changed {
			if *in.EnPause {
				log.Println("Pause : le robot est mis sur Off depuis le bandeau.")
			} else {
				log.Println("Pause : le robot est remis sur On depuis le bandeau.")
			}
		}
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Changement appliqué, mais non enregistré : il sera perdu au redémarrage."})
		}
		return c.JSON(http.StatusOK, p.etatJSON())
	})
}
