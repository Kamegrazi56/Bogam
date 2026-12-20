package empire

import (
	_ "embed"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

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

type releve struct {
	colonne
	Date time.Time
}

// Une seule session du robot à la fois. Les colonnes publiées sont immuables.
type memoire struct {
	mu       sync.Mutex
	session  *wrapper.OGame
	planetes map[int64]releve
}

func (m *memoire) noter(b *wrapper.OGame, id int64, v releve) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session != b || m.planetes == nil {
		m.session, m.planetes = b, make(map[int64]releve)
	}
	m.planetes[id] = v
}

func (m *memoire) derniers(b *wrapper.OGame, liste []entete) map[int64]releve {
	m.mu.Lock()
	defer m.mu.Unlock()
	resultat := make(map[int64]releve)
	if m.session == b {
		for _, p := range liste {
			if v, ok := m.planetes[p.ID]; ok {
				resultat[p.ID] = v
			}
		}
	}
	return resultat
}

// Routes limite les lectures aux planètes connues du compte connecté.
func Routes(e *echo.Echo, bot func() *wrapper.OGame, r reglages, plan func() *construire.Plan) {
	html := habillage.Habiller(page, "/empire")
	var cache memoire
	e.GET("/empire", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTML(http.StatusOK, html)
	})
	consulter := func(c echo.Context) error {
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
			if c.Path() == "/empire/api" && cible == strconv.FormatInt(int64(p.ID), 10) {
				ctx := c.Request().Context()
				v := releve{colonne: lire(ctx, b, p, r, plan()), Date: time.Now()}
				if ctx.Err() == nil && len(v.Niveaux) > 0 && bot() == b {
					cache.noter(b, int64(p.ID), v)
				}
				return c.JSON(http.StatusOK, v)
			}
			liste = append(liste, entete{int64(p.ID), p.Nom, fmt.Sprintf("%d:%d:%d", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)})
		}
		if cible != "" {
			return c.NoContent(http.StatusNotFound)
		}
		if c.Path() == "/empire/dernier" {
			return c.JSON(http.StatusOK, struct {
				Planetes []entete
				Releves  map[int64]releve
			}{liste, cache.derniers(b, liste)})
		}
		return c.JSON(http.StatusOK, liste)
	}
	e.GET("/empire/api", consulter)
	e.GET("/empire/dernier", consulter)
}
