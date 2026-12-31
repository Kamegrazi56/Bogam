// Package defenses maintient des objectifs durables de défenses sur les planètes et lunes.
package defenses

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

const Section = "construction_defenses"
const Maximum = 999999999

type Type struct {
	ID  ogame.ID
	Nom string
}

var Types = []Type{
	{401, "Lanceur de missiles"}, {402, "Artillerie laser légère"}, {403, "Artillerie laser lourde"},
	{404, "Canon de Gauss"}, {405, "Artillerie à ions"}, {406, "Lanceur de plasma"},
	{407, "Petit bouclier"}, {408, "Grand bouclier"}, {502, "Missile d’interception"}, {503, "Missile interplanétaire"},
}

func Cle(lune bool, id ogame.ID) string {
	prefixe := "planetes_"
	if lune {
		prefixe = "lunes_"
	}
	return fmt.Sprintf("%s%d", prefixe, id)
}

type Parametres interface {
	Actif(string) bool
	Entier(string, string) int
}
type Astre struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}
type Etat struct {
	Defenses       ogame.DefensesInfos
	File           []ogame.Quantifiable
	Ressources     ogame.Resources
	Constructibles map[ogame.ID]bool
	Prix           map[ogame.ID]ogame.Resources
	Silo           int64
	Travaux        bool
}
type Jeu interface {
	Astres() []Astre
	Etat(Astre) (Etat, error)
	Construire(Astre, ogame.ID, int64) error
}
type Tache struct {
	Suivi     passage.Suivi
	param     Parametres
	jeu       func() Jeu
	repos     func() bool
	prochaine time.Time
	mu        sync.Mutex
	message   string
}

func New(p Parametres, jeu func() Jeu, repos func() bool) *Tache {
	if repos == nil {
		repos = func() bool { return false }
	}
	return &Tache{param: p, jeu: jeu, repos: repos}
}
func (t *Tache) dire(s string) { t.mu.Lock(); t.message = s; t.mu.Unlock() }
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, 30*time.Second, t.controlerPassage)
}
func (t *Tache) arret() bool { return !t.param.Actif(Section) || t.repos() }
func (t *Tache) Controler()  { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.prochaine = time.Time{}
		t.dire("Tâche éteinte.")
		return
	}
	if t.repos() {
		t.dire("Le robot dort ou est en pause.")
		return
	}
	echeance = &t.prochaine
	if !force && time.Now().Before(t.prochaine) {
		return
	}
	t.Suivi.Debut()
	t.Suivi.Depense(0, passage.Inconnue)
	besoin := false
	j := t.jeu()
	if j == nil {
		t.dire("En attente de connexion au jeu.")
		return
	}
	delai := t.param.Entier(Section, "intervalle")
	if delai < 1 {
		delai = 5
	}
	t.prochaine = time.Now().Add(time.Duration(delai) * time.Minute)
	var construits int64
	attentes, erreurs := 0, 0
	astres := j.Astres()
	for _, a := range astres {
		if t.arret() {
			t.dire("Arrêt demandé pendant le passage.")
			return
		}
		lune := a.Coord.Type == ogame.MoonType
		if !lune && a.Coord.Type != ogame.PlanetType {
			continue
		}
		cibles := map[ogame.ID]int64{}
		for _, d := range Types {
			n := int64(t.param.Entier(Section, Cle(lune, d.ID)))
			if n > 0 && n <= Maximum {
				cibles[d.ID] = n
			}
		}
		if len(cibles) == 0 {
			continue
		}
		e, err := j.Etat(a)
		if err != nil {
			erreurs++
			log.Printf("Construction défenses %v : %v", a.Coord, err)
			continue
		}
		if e.Travaux {
			besoin = besoin || resteAConstruire(cibles, e, lune)
			attentes++
			continue
		}
		for _, d := range Types {
			n := Quantite(d.ID, cibles[d.ID], e, lune)
			if n <= 0 {
				if cibles[d.ID] > e.Defenses.ByID(d.ID) {
					attentes++
				}
				continue
			}
			if t.arret() {
				t.dire("Arrêt demandé pendant le passage.")
				return
			}
			if err := j.Construire(a, d.ID, n); err != nil {
				erreurs++
				log.Printf("Construction défenses %v, %s : %v", a.Coord, d.Nom, err)
				break
			}
			e.File = append(e.File, ogame.Quantifiable{ID: d.ID, Nbr: n})
			e.Ressources = e.Ressources.Sub(e.Prix[d.ID].Mul(n))
			construits += n
			log.Printf("Construction défenses %v : %d %s mis en production.", a.Coord, n, d.Nom)
		}
		besoin = besoin || resteAConstruire(cibles, e, lune)
	}
	if besoin || (len(astres) > 0 && erreurs == 0) {
		t.Suivi.Depense(0, passage.Besoin(besoin))
	}
	t.dire(fmt.Sprintf("%d défense(s) mise(s) en production ; %d attente(s) (ressources, prérequis, chantier ou file) ; %d erreur(s).", construits, attentes, erreurs))
}

// Quantite tient compte des unités présentes, de la file, des ressources et des limites du jeu.
func Quantite(id ogame.ID, cible int64, e Etat, lune bool) int64 {
	if cible <= 0 || cible > Maximum || e.Travaux || !e.Constructibles[id] {
		return 0
	}
	missile := id == 502 || id == 503
	if lune && missile {
		return 0
	}
	presents := e.Defenses.ByID(id)
	occupation := e.Defenses.AntiBallisticMissiles + 2*e.Defenses.InterplanetaryMissiles
	for _, q := range e.File {
		if q.Nbr <= 0 {
			continue
		}
		if q.ID == id {
			presents += q.Nbr
		}
		if q.ID == 502 {
			occupation += q.Nbr
		}
		if q.ID == 503 {
			occupation += 2 * q.Nbr
		}
	}
	if id == 407 || id == 408 {
		if cible > 1 {
			cible = 1
		}
	}
	n := cible - presents
	prix := e.Prix[id]
	if prix.Total() <= 0 {
		return 0
	}
	if v := e.Ressources.Div(prix); n > v {
		n = v
	}
	if n > 99999 {
		n = 99999
	}
	if missile {
		libre := 10*e.Silo - occupation
		if id == 503 {
			libre /= 2
		}
		if n > libre {
			n = libre
		}
	}
	if n < 0 {
		return 0
	}
	return n
}
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/construction_defenses/api", func(c echo.Context) error {
		t.mu.Lock()
		msg := t.message
		t.mu.Unlock()
		return c.JSON(200, map[string]any{"actif": t.param.Actif(Section), "message": msg})
	})
}

func resteAConstruire(cibles map[ogame.ID]int64, e Etat, lune bool) bool {
	for id, cible := range cibles {
		if lune && (id == 502 || id == 503) {
			continue
		}
		if id == 407 || id == 408 {
			cible = min(cible, 1)
		}
		manque := cible - e.Defenses.ByID(id)
		for _, q := range e.File {
			if q.ID == id && q.Nbr > 0 {
				manque -= q.Nbr
			}
		}
		if manque > 0 {
			return true
		}
	}
	return false
}
