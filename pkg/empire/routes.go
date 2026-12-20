package empire

import (
	_ "embed"
	"fmt"
	"net/http"
	"strconv"

	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/habillage"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

//go:embed page.html
var page string

type entete struct {
	ID         int64
	Nom, Coord string
}

// Routes limite les lectures aux planètes connues du compte connecté.
func Routes(e *echo.Echo, bot func() *wrapper.OGame, r reglages, plan func() *construire.Plan) {
	html := habillage.Habiller(page, "/empire")
	e.GET("/empire", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTML(http.StatusOK, html)
	})
	e.GET("/empire/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.NoContent(http.StatusForbidden)
		}
		b := bot()
		if b == nil || !b.IsConnected() {
			return c.NoContent(http.StatusServiceUnavailable)
		}
		ps, err := (construire.JeuOgame{Bot: b}).Planetes()
		if err != nil {
			return c.NoContent(http.StatusBadGateway)
		}
		liste := make([]entete, 0, len(ps))
		cible := c.QueryParam("planete")
		for _, p := range ps {
			if cible == strconv.FormatInt(int64(p.ID), 10) {
				return c.JSON(http.StatusOK, lire(c.Request().Context(), b, p, r, plan()))
			}
			liste = append(liste, entete{int64(p.ID), p.Nom, fmt.Sprintf("%d:%d:%d", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)})
		}
		if cible != "" {
			return c.NoContent(http.StatusNotFound)
		}
		return c.JSON(http.StatusOK, liste)
	})
}
