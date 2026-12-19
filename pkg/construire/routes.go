package construire

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/labstack/echo/v4"
)

// Construire garde les réglages et le dernier classement, et sert la page /construire.
type Construire struct {
	mu       sync.Mutex
	tourMu   sync.Mutex
	path     string
	params   Parametres
	jeu      func() Jeu
	enCours  bool
	etape    string
	faites   int
	total    int
	resultat *Resultat
	erreur   string

	// Plan de construction (bouton « Construire », GRAZI-213) : un seul à la fois.
	action func() JeuAction
	repos  func() bool
	coord  *transport.Coordinateur
	plan   *Plan
	reveil chan struct{}
}

// New crée la page. dataDir est le dossier de données ; jeu rend le jeu connecté (nil si le robot
// n'est pas connecté).
func New(dataDir string, jeu func() Jeu) *Construire {
	return &Construire{path: filepath.Join(dataDir, "construire.json"), params: ParDefaut(), jeu: jeu}
}

// Charger relit les réglages enregistrés. Un fichier absent n'est pas une erreur.
func (c *Construire) Charger() error {
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	p := ParDefaut()
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if err := p.Valider(); err != nil {
		return err
	}
	c.mu.Lock()
	c.params = p
	c.mu.Unlock()
	return nil
}

func (c *Construire) enregistrer(p Parametres) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

type etatJSON struct {
	Parametres Parametres `json:"parametres"`
	Connecte   bool       `json:"connecte"`
	EnCours    bool       `json:"enCours"`
	Etape      string     `json:"etape"`
	Faites     int        `json:"faites"`
	Total      int        `json:"total"`
	Erreur     string     `json:"erreur,omitempty"`
	Resultat   *Resultat  `json:"resultat,omitempty"`
	Plan       *Plan      `json:"plan,omitempty"`
	// ActionPossible : le bouton « Construire » est branché (robot capable d'agir).
	ActionPossible bool `json:"actionPossible"`
}

func (c *Construire) etatJSON() etatJSON {
	c.mu.Lock()
	defer c.mu.Unlock()
	return etatJSON{
		Parametres: c.params, Connecte: c.jeu != nil && c.jeu() != nil,
		EnCours: c.enCours, Etape: c.etape, Faites: c.faites, Total: c.total,
		Erreur: c.erreur, Resultat: c.resultat, Plan: copiePlan(c.plan), ActionPossible: c.action != nil,
	}
}

// demarrer lance le calcul en arrière-plan ; refuse s'il y en a déjà un.
func (c *Construire) demarrer() error {
	var jeu Jeu
	if c.jeu != nil {
		jeu = c.jeu()
	}
	if jeu == nil {
		return errors.New("le robot n'est pas connecté au jeu")
	}
	c.mu.Lock()
	if c.enCours {
		c.mu.Unlock()
		return errors.New("un calcul est déjà en cours")
	}
	c.enCours, c.erreur, c.etape, c.faites, c.total = true, "", "Démarrage", 0, 0
	par := c.params
	c.mu.Unlock()
	go func() {
		log.Println("Construire : calcul du classement des améliorations (lecture seule).")
		res, err := Analyser(jeu, par, func(etape string, faites, total int) {
			c.mu.Lock()
			c.etape, c.faites, c.total = etape, faites, total
			c.mu.Unlock()
		})
		c.mu.Lock()
		c.enCours = false
		if err != nil {
			c.erreur = err.Error()
			log.Println("Construire : calcul impossible :", err)
		} else {
			c.resultat = &res
			if err := c.garderClassement(&res); err != nil {
				log.Println("Construire : classement non enregistré, il serait perdu au redémarrage :", err)
			}
			log.Printf("Construire : %d améliorations classées, %d non chiffrées (%d appels au jeu).", len(res.Groupes), len(res.NonClasses), res.Appels)
		}
		c.mu.Unlock()
	}()
	return nil
}

// Routes ajoute /construire (la page) et /construire/api (lecture), /construire/api/parametres et
// /construire/api/calculer (POST avec l'en-tête X-Bogam: 1, comme les autres pages).
func (c *Construire) Routes(e *echo.Echo) {
	c.routesPlan(e)
	e.GET("/construire", func(ctx echo.Context) error {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		return ctx.HTMLBlob(http.StatusOK, pageHTML)
	})
	e.GET("/construire/api", func(ctx echo.Context) error {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
	e.POST("/construire/api/parametres", func(ctx echo.Context) error {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		if ctx.Request().Header.Get("X-Bogam") != "1" {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		var p Parametres
		dec := json.NewDecoder(http.MaxBytesReader(ctx.Response(), ctx.Request().Body, 1<<10))
		if err := dec.Decode(&p); err != nil {
			return ctx.JSON(http.StatusBadRequest, map[string]string{"error": "Données illisibles."})
		}
		if err := p.Valider(); err != nil {
			return ctx.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		c.mu.Lock()
		c.params = p
		c.mu.Unlock()
		if err := c.enregistrer(p); err != nil {
			log.Println("Construire : réglages non enregistrés :", err)
			return ctx.JSON(http.StatusInternalServerError, map[string]string{"error": "Réglages appliqués, mais non enregistrés : ils seront perdus au redémarrage."})
		}
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
	e.POST("/construire/api/calculer", func(ctx echo.Context) error {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		if ctx.Request().Header.Get("X-Bogam") != "1" {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		if err := c.demarrer(); err != nil {
			return ctx.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
}
