// Package scanplanetes : scan des planètes et lunes du joueur. Le scan lit la liste de ses
// planètes et lunes dans le jeu (page Vue d'ensemble, lecture seule : rien n'est envoyé, rien
// n'est construit). Le résultat est gardé dans le dossier de données (scan-planetes.json) et sert
// de liste de choix dans les champs « position de planète » de l'onglet Réglage.
package scanplanetes

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

// Celeste est une planète ou une lune du joueur.
type Celeste struct {
	ID       int64  `json:"id"`
	Nom      string `json:"nom"`
	Galaxie  int64  `json:"galaxie"`
	Systeme  int64  `json:"systeme"`
	Position int64  `json:"position"`
	Lune     bool   `json:"lune"`
	Coord    string `json:"coord"` // « G:S:P », sans « lune » : c'est le champ Lune qui le dit
}

// NouvelleCeleste remplit Coord à partir des numéros.
func NouvelleCeleste(id int64, nom string, g, s, p int64, lune bool) Celeste {
	return Celeste{ID: id, Nom: nom, Galaxie: g, Systeme: s, Position: p, Lune: lune, Coord: fmt.Sprintf("%d:%d:%d", g, s, p)}
}

// Resultat est le dernier scan.
type Resultat struct {
	Date     time.Time `json:"date"`
	Celestes []Celeste `json:"celestes"`
}

// Jeu est ce dont le scan a besoin du robot.
type Jeu interface {
	Celestes() ([]Celeste, error)
}

// JeuOgame branche le scan sur le robot connecté au jeu.
type JeuOgame struct{ Bot *wrapper.OGame }

// Celestes lit la liste des planètes et lunes du joueur (page Vue d'ensemble, lecture seule).
func (j JeuOgame) Celestes() ([]Celeste, error) {
	liste, err := j.Bot.GetCelestials()
	if err != nil {
		return nil, err
	}
	out := make([]Celeste, 0, len(liste))
	for _, c := range liste {
		co := c.GetCoordinate()
		out = append(out, NouvelleCeleste(int64(c.GetID()), c.GetName(), co.Galaxy, co.System, co.Position, c.GetType() == ogame.MoonType))
	}
	return out, nil
}

// Scanner garde le dernier scan.
type Scanner struct {
	mu   sync.Mutex // un seul scan à la fois, et protège res
	jeu  func() Jeu
	path string
	res  Resultat
	fait bool
	now  func() time.Time
}

// New crée le scanner. dataDir est le dossier de données ; jeu renvoie nil tant que le robot n'est pas connecté.
func New(dataDir string, jeu func() Jeu) *Scanner {
	return &Scanner{jeu: jeu, path: filepath.Join(dataDir, "scan-planetes.json"), now: time.Now}
}

// Charger lit le dernier scan enregistré. Renvoie false s'il n'y en a pas encore.
func (s *Scanner) Charger() (bool, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var r Resultat
	if err := json.Unmarshal(b, &r); err != nil {
		return false, fmt.Errorf("scan-planetes.json illisible : %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.res, s.fait = r, true
	return true, nil
}

// Dernier renvoie le dernier scan (fait=false s'il n'y en a pas).
func (s *Scanner) Dernier() (r Resultat, fait bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r = s.res
	r.Celestes = append([]Celeste{}, s.res.Celestes...)
	return r, s.fait
}

// ErrPasConnecte : le robot n'est pas connecté au jeu.
var ErrPasConnecte = errors.New("le robot n'est pas connecté au jeu : rien n'a été scanné")

// Scanner lit les planètes et lunes dans le jeu, garde le résultat et l'enregistre. En cas d'erreur,
// le scan précédent est conservé. Les planètes sont triées par coordonnées, chaque lune après sa planète.
func (s *Scanner) Scanner() (Resultat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var j Jeu
	if s.jeu != nil {
		j = s.jeu()
	}
	if j == nil {
		return Resultat{}, ErrPasConnecte
	}
	liste, err := j.Celestes()
	if err != nil {
		return Resultat{}, fmt.Errorf("lecture des planètes impossible : %w", err)
	}
	liste = trier(liste)
	r := Resultat{Date: s.now().UTC(), Celestes: liste}
	if err := s.ecrire(r); err != nil {
		return Resultat{}, errors.New("enregistrement du scan impossible dans le dossier de données")
	}
	s.res, s.fait = r, true
	return r, nil
}

func trier(l []Celeste) []Celeste {
	out := make([]Celeste, 0, len(l))
	vu := map[[4]int64]bool{}
	for _, c := range l {
		t := int64(0)
		if c.Lune {
			t = 1
		}
		k := [4]int64{c.Galaxie, c.Systeme, c.Position, t}
		if c.Galaxie < 1 || c.Systeme < 1 || c.Position < 1 || vu[k] {
			continue
		}
		vu[k] = true
		if c.Coord == "" {
			c.Coord = fmt.Sprintf("%d:%d:%d", c.Galaxie, c.Systeme, c.Position)
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Galaxie != b.Galaxie {
			return a.Galaxie < b.Galaxie
		}
		if a.Systeme != b.Systeme {
			return a.Systeme < b.Systeme
		}
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		return !a.Lune && b.Lune
	})
	return out
}

func (s *Scanner) ecrire(r Resultat) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

type reponse struct {
	Fait     bool      `json:"fait"`
	Date     time.Time `json:"date"`
	Celestes []Celeste `json:"celestes"`
}

func versReponse(r Resultat, fait bool) reponse {
	if r.Celestes == nil {
		r.Celestes = []Celeste{}
	}
	return reponse{Fait: fait, Date: r.Date, Celestes: r.Celestes}
}

// Routes ajoute les routes : GET /reglage/scan (dernier scan) et POST /reglage/scan (lance un scan).
func (s *Scanner) Routes(e *echo.Echo) {
	e.GET("/reglage/scan", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		r, fait := s.Dernier()
		return c.JSON(http.StatusOK, versReponse(r, fait))
	})
	e.POST("/reglage/scan", func(c echo.Context) error {
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		c.Response().Header().Set("Cache-Control", "no-store")
		r, err := s.Scanner()
		if err != nil {
			code := http.StatusBadGateway
			if errors.Is(err, ErrPasConnecte) {
				code = http.StatusServiceUnavailable
			}
			return c.JSON(code, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, versReponse(r, true))
	})
}
