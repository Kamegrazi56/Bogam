package cargos

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
	Booleen(section, cle string) bool
}

// Cible est une planète ou une lune du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
	Lune  bool
}

func (c Cible) String() string {
	if c.Lune {
		return fmt.Sprintf("Lune [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
	}
	return fmt.Sprintf("Planète [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

func (c Cible) cle() [3]int64 { return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position} }

// Inventaire est ce que le jeu dit d'une planète ou d'une lune à l'instant du contrôle.
type Inventaire struct {
	PetitsCargos      int64
	GrandsCargos      int64
	CapaciteFlotte    int64 // capacité de chargement de tous les vaisseaux présents
	Ressources        ogame.Resources
	ProductionEnCours bool // la file du chantier spatial n'est pas vide
	ChantierEnTravaux bool // chantier spatial ou usine de nanites en cours d'amélioration
}

// Etat : emplacements de flotte et transports chargés en route (vol aller) vers chaque destination.
type Etat struct {
	Utilises, Total int64
	Transports      []ogame.Coordinate
}

// Jeu : ce que la tâche fait dans le jeu. Seuls Construire et Envoyer agissent.
type Jeu interface {
	Cibles() ([]Cible, error)
	Etat() (Etat, error)
	Inventaire(c Cible) (Inventaire, error)
	// CapaciteCargo : capacité d'un cargo, avec les recherches et bonus du compte.
	CapaciteCargo(grands bool) (int64, error)
	// PrixCargo : prix d'un cargo.
	PrixCargo(grands bool) (ogame.Resources, error)
	// Carburant : deutérium consommé par un vol de n cargos à 100 % (aucune action dans le jeu).
	Carburant(origine, dest ogame.Coordinate, grands bool, n int64) int64
	Distance(a, b ogame.Coordinate) int64
	// Construire met n cargos en production : dépense de vraies ressources.
	Construire(c Cible, grands bool, n int64) error
	// Envoyer envoie n cargos chargés en transport vers dest.
	Envoyer(c Cible, dest ogame.Coordinate, grands bool, n int64, charge ogame.Resources) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
)

// Tache construit des cargos et rapatrie les ressources. Elle se lance avec Lancer.
type Tache struct {
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /cargos/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	message    string
	construits int64
	envois     int
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	t := &Tache{param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep}
	t.derniereErr = map[string]time.Time{}
	return t
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done <-chan struct{}) {
	tick := time.NewTicker(intervalle)
	defer tick.Stop()
	for {
		t.Controler()
		select {
		case <-done:
			return
		case <-tick.C:
		}
	}
}

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Tache) Controler() {
	if !t.param.Actif(Section) {
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Cargos : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucun cargo ni transport pendant le sommeil.")
		return
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Cargos : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	cible, okCible, err := ParserCible(t.param.Texte(Section, CleCible), t.param.Booleen(Section, CleCibleLune))
	if err != nil {
		t.erreur("cible", "Cargos : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	garder := int64(t.param.Entier(Section, CleGarder))
	if garder <= 0 && !okCible {
		t.dire("Rien à faire : choisir un nombre de cargos à avoir (construction) ou une cible (rapatriement) dans les réglages.")
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	if t.local().Before(t.prochaine) {
		return
	}
	attente, msg := t.passe(jeu, exclus, cible, okCible, garder)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

// intervalleAlea tire un délai entre les deux bornes réglées (en minutes).
func (t *Tache) intervalleAlea() time.Duration {
	mn, mx := t.param.Entier(Section, CleIntervalleMin), t.param.Entier(Section, CleIntervalleMax)
	if mn < 1 {
		mn = 1
	}
	if mx < mn {
		mx = mn
	}
	d := time.Duration(mn) * time.Minute
	if mx > mn {
		d += time.Duration(rand.Int63n(int64(mx-mn)*int64(time.Minute) + 1))
	}
	return d
}

func (t *Tache) pauseCourte() {
	if t.pause != nil {
		t.pause(time.Duration(1500+rand.Intn(2500)) * time.Millisecond)
	}
}

func (t *Tache) arret() bool { return t.dort() || !t.param.Actif(Section) }

func nbCargos(inv Inventaire, grands bool) int64 {
	if grands {
		return inv.GrandsCargos
	}
	return inv.PetitsCargos
}

func nomCargo(grands bool) string {
	if grands {
		return "grand(s) transporteur(s)"
	}
	return "petit(s) transporteur(s)"
}

// versCible dit si un transport chargé est déjà en route vers cette planète ou lune.
func versCible(e Etat, c Cible) bool {
	for _, d := range e.Transports {
		if d.Galaxy == c.Coord.Galaxy && d.System == c.Coord.System && d.Position == c.Coord.Position &&
			(d.Type == ogame.MoonType) == c.Lune {
			return true
		}
	}
	return false
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, exclus map[[3]int64]bool, cible ogame.Coordinate, okCible bool, garder int64) (time.Duration, string) {
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Cargos : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	if len(cibles) == 0 {
		return attenteErr, "Aucune planète connue pour l'instant."
	}
	etat, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Cargos : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	grands := t.param.Booleen(Section, CleGrands)
	var capUnit int64
	var prix ogame.Resources
	if garder > 0 || okCible {
		if capUnit, err = jeu.CapaciteCargo(grands); err != nil || capUnit <= 0 {
			t.erreur("capacite", fmt.Sprintf("Cargos : capacité d'un cargo illisible (%v).", err))
			return attenteErr, "Capacité d'un cargo illisible, nouvel essai dans quelques minutes."
		}
	}
	if garder > 0 {
		if prix, err = jeu.PrixCargo(grands); err != nil {
			t.erreur("prix", "Cargos : prix d'un cargo illisible ("+err.Error()+").")
			return attenteErr, "Prix d'un cargo illisible, nouvel essai dans quelques minutes."
		}
	}
	if t.param.Booleen(Section, CleHasard) {
		rand.Shuffle(len(cibles), func(i, j int) { cibles[i], cibles[j] = cibles[j], cibles[i] })
	} else if okCible {
		sort.SliceStable(cibles, func(i, j int) bool {
			return jeu.Distance(cibles[i].Coord, cible) < jeu.Distance(cibles[j].Coord, cible)
		})
	}
	places := etat.Total - etat.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))
	var (
		construits, envois, refus int64
		ressEnvoyees              ogame.Resources
		visitees                  int
		sansPlace                 bool
	)
	for _, c := range cibles {
		if exclus[c.cle()] {
			continue
		}
		estCible := okCible && c.cle() == [3]int64{cible.Galaxy, cible.System, cible.Position} && c.Lune == (cible.Type == ogame.MoonType)
		construire := garder > 0 && !(c.Lune && t.param.Booleen(Section, CleSansLunesBuild))
		rapatrier := okCible && !estCible && !(c.Lune && t.param.Booleen(Section, CleSansLunesRapatr))
		if !construire && !rapatrier {
			continue
		}
		if t.param.Booleen(Section, CleSauterSiTransport) && versCible(etat, c) {
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if visitees > 0 {
			t.pauseCourte()
		}
		visitees++
		inv, err := jeu.Inventaire(c)
		if err != nil {
			t.erreur("inventaire"+c.String(), "Cargos : "+c.String()+" illisible ("+err.Error()+").")
			continue
		}
		if construire && !inv.ProductionEnCours && !inv.ChantierEnTravaux {
			n := ACons(garder, nbCargos(inv, grands), inv.CapaciteFlotte, inv.Ressources.Total(), capUnit,
				t.param.Booleen(Section, CleLimiter), int64(t.param.Entier(Section, CleParPassage)), inv.Ressources.Div(prix))
			if n > 0 {
				if err := jeu.Construire(c, grands, n); err != nil {
					refus++
					t.erreur("construire"+c.String(), fmt.Sprintf("Cargos : construction de %d %s refusée sur %s (%v).", n, nomCargo(grands), c, err))
				} else {
					construits += n
					inv.Ressources = inv.Ressources.Sub(prix.Mul(n))
					log.Printf("Cargos : %d %s mis en production sur %s.", n, nomCargo(grands), c)
				}
			}
		}
		if refus >= maxRefus {
			break
		}
		if !rapatrier {
			continue
		}
		if places <= 0 {
			sansPlace = true
			continue
		}
		laisser := int64(t.param.Entier(Section, CleDeutLaisser))
		if t.param.Booleen(Section, CleDeutLunesSeules) && !c.Lune {
			laisser = 0
		}
		charge, ok, _ := Plan(inv.Ressources, laisser, int64(t.param.Entier(Section, CleRessourcesMin)), nbCargos(inv, grands), capUnit,
			func(n int64) int64 { return jeu.Carburant(c.Coord, cible, grands, n) })
		if !ok {
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if err := jeu.Envoyer(c, cible, grands, charge.Cargos, charge.Ressources); err != nil {
			refus++
			t.erreur("envoi"+c.String(), fmt.Sprintf("Cargos : envoi depuis %s vers [%d:%d:%d] refusé (%v).", c, cible.Galaxy, cible.System, cible.Position, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		places--
		envois++
		ressEnvoyees = ressEnvoyees.Add(charge.Ressources)
		log.Printf("Cargos : %d %s envoyé(s) de %s vers [%d:%d:%d] avec %s.", charge.Cargos, nomCargo(grands), c, cible.Galaxy, cible.System, cible.Position, charge.Ressources)
	}
	t.mu.Lock()
	t.construits += construits
	t.envois += int(envois)
	t.mu.Unlock()
	msg := fmt.Sprintf("%d cargo(s) mis en production, %d envoi(s) de ressources à ce passage (%d métal, %d cristal, %d deutérium).",
		construits, envois, ressEnvoyees.Metal, ressEnvoyees.Crystal, ressEnvoyees.Deuterium)
	if sansPlace {
		msg += " Plus d'emplacement de flotte libre pour le reste."
	}
	if refus > 0 {
		msg += fmt.Sprintf(" %d refus du jeu.", refus)
	}
	if refus >= maxRefus {
		msg += " Trop de refus, arrêt jusqu'au prochain contrôle."
	}
	return t.intervalleAlea(), msg
}

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

type etatJSON struct {
	Actif      bool   `json:"actif"`
	Message    string `json:"message"`
	Construits int64  `json:"construits"`
	Envois     int    `json:"envois"`
}

// Routes ajoute GET /cargos/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/cargos/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etatJSON{Actif: t.param.Actif(Section), Message: t.message, Construits: t.construits, Envois: t.envois}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
