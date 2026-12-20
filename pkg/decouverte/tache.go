package decouverte

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
}

// Cible est une planète du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (c Cible) String() string {
	return fmt.Sprintf("[%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

// Etat : emplacements de flotte et retour des découvertes en vol.
type Etat struct {
	Utilises, Total int64
	Retours         []time.Duration // temps restant avant le retour de chaque découverte en vol
}

// Jeu : ce que la tâche fait dans le jeu. Seul Envoyer agit (un vaisseau part).
type Jeu interface {
	Planetes() ([]Cible, error)
	Systemes() (total int64, donut bool)
	Etat() (Etat, error)
	Positions(c Cible, system int64) ([]ogame.Coordinate, error)
	Envoyer(c Cible, dest ogame.Coordinate) error
}

const (
	intervalle    = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr    = 5 * time.Minute  // nouvel essai après une erreur
	attenteSuite  = 2 * time.Minute  // suite du parcours quand le budget de systèmes d'un passage est épuisé
	margeRetour   = 30 * time.Second // marge après le retour d'une flotte
	delaiErreurs  = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	budgetSysteme = 20               // systèmes lus au plus par passage
	videSysteme   = 6 * time.Hour    // un système sans position libre n'est pas relu avant ce délai
	apresEnvoi    = 7 * 24 * time.Hour
	apresEchec    = 24 * time.Hour
)

// Tache envoie les découvertes. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	interdites  map[[3]int64]time.Time // positions déjà visées ou refusées, jusqu'à…
	systemeVide map[int64]time.Time    // systèmes sans position libre, jusqu'à…
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /decouverte/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu      sync.Mutex
	message string
	envoyes int
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	t := &Tache{param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep}
	t.remettreAZero()
	return t
}

func (t *Tache) remettreAZero() {
	t.prochaine = time.Time{}
	t.interdites = map[[3]int64]time.Time{}
	t.systemeVide = map[int64]time.Time{}
	t.derniereErr = map[string]time.Time{}
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.param.Actif(Section) {
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.remettreAZero()
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Découverte : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucune découverte pendant le sommeil.")
		return
	}
	origine, ok, err := ParserOrigine(t.param.Texte(Section, CleOrigine))
	if err != nil {
		t.erreur("origine", "Découverte : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if !ok {
		t.dire("Choisir la planète de départ dans les réglages (G:S:P) : sans elle, rien n'est envoyé.")
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	echeance = &t.prochaine
	if !force && t.local().Before(t.prochaine) {
		return
	}
	t.Suivi.Debut()
	attente, msg := t.passe(jeu, origine)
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

// attenteRetour : délai avant le premier retour d'une découverte en vol (borné à une minute au moins).
func attenteRetour(retours []time.Duration) (time.Duration, bool) {
	if len(retours) == 0 {
		return 0, false
	}
	m := retours[0]
	for _, r := range retours {
		if r < m {
			m = r
		}
	}
	m += margeRetour
	if m < time.Minute {
		m = time.Minute
	}
	return m, true
}

func (t *Tache) pauseCourte() {
	if t.pause != nil {
		t.pause(time.Duration(1500+rand.Intn(2500)) * time.Millisecond)
	}
}

// places : nombre de découvertes qu'on peut envoyer maintenant.
func (t *Tache) places(e Etat) (n int, raison string) {
	enVol := len(e.Retours)
	reste := t.param.Entier(Section, CleMaxSlots) - enVol
	libres := int(e.Total-e.Utilises) - t.param.Entier(Section, CleSlotsLibres)
	if reste <= 0 {
		return 0, fmt.Sprintf("Déjà %d découverte(s) en vol (maximum réglé).", enVol)
	}
	if libres <= 0 {
		return 0, "Pas d'emplacement de flotte libre (en gardant ceux à laisser libres)."
	}
	if libres < reste {
		reste = libres
	}
	return reste, ""
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, origine ogame.Coordinate) (time.Duration, string) {
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Découverte : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	var dep *Cible
	for i := range planetes {
		c := planetes[i].Coord
		if c.Galaxy == origine.Galaxy && c.System == origine.System && c.Position == origine.Position {
			dep = &planetes[i]
			break
		}
	}
	if dep == nil {
		t.erreur("origine-inconnue", fmt.Sprintf("Découverte : la planète de départ [%d:%d:%d] n'est pas une de vos planètes. La tâche n'envoie rien.",
			origine.Galaxy, origine.System, origine.Position))
		return attenteErr, "La planète de départ n'est pas une de vos planètes."
	}
	e, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Découverte : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	n, raison := t.places(e)
	if n <= 0 {
		if d, ok := attenteRetour(e.Retours); ok {
			return d, raison + " Reprise au retour de la première."
		}
		return t.intervalleAlea(), raison
	}
	total, donut := jeu.Systemes()
	if total < 1 {
		t.erreur("systemes", "Découverte : nombre de systèmes inconnu.")
		return attenteErr, "Nombre de systèmes inconnu."
	}
	envoyes, echecs, lus := 0, 0, 0
	maxEchecs := t.param.Entier(Section, CleMaxEchecs)
	restants := 0
	for _, s := range OrdreSystemes(dep.Coord.System, total, donut) {
		if until, ok := t.systemeVide[s]; ok && t.local().Before(until) {
			continue
		}
		restants++
		if envoyes >= n || (maxEchecs > 0 && echecs >= maxEchecs) || lus >= budgetSysteme {
			break
		}
		if t.dort() || !t.param.Actif(Section) {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if lus > 0 {
			t.pauseCourte()
		}
		lus++
		restants--
		pos, err := jeu.Positions(*dep, s)
		if err != nil {
			t.erreur("positions", fmt.Sprintf("Découverte : système %d:%d illisible (%v).", dep.Coord.Galaxy, s, err))
			return attenteErr, "Vue Galaxie illisible, nouvel essai dans quelques minutes."
		}
		sort.Slice(pos, func(i, j int) bool { return pos[i].Position < pos[j].Position })
		libre := 0
		for _, p := range pos {
			cle := [3]int64{p.Galaxy, p.System, p.Position}
			if until, ok := t.interdites[cle]; ok {
				if t.local().Before(until) {
					continue
				}
				delete(t.interdites, cle)
			}
			libre++
			if envoyes >= n || (maxEchecs > 0 && echecs >= maxEchecs) {
				break
			}
			t.pauseCourte()
			if err := jeu.Envoyer(*dep, p); err != nil {
				echecs++
				t.interdites[cle] = t.local().Add(apresEchec)
				t.erreur(fmt.Sprintf("envoi%v", cle), fmt.Sprintf("Découverte : envoi vers [%d:%d:%d] refusé depuis %s (%v).", p.Galaxy, p.System, p.Position, dep, err))
				continue
			}
			envoyes++
			t.interdites[cle] = t.local().Add(apresEnvoi)
			log.Printf("Découverte : vaisseau envoyé vers [%d:%d:%d] depuis %s.", p.Galaxy, p.System, p.Position, dep)
		}
		if libre == 0 {
			t.systemeVide[s] = t.local().Add(videSysteme)
		}
	}
	t.mu.Lock()
	t.envoyes += envoyes
	t.mu.Unlock()
	return t.apres(jeu, envoyes, echecs, maxEchecs, restants)
}

// apres décide du délai avant le prochain passage et du message.
func (t *Tache) apres(jeu Jeu, envoyes, echecs, maxEchecs, restants int) (time.Duration, string) {
	msg := fmt.Sprintf("%d découverte(s) envoyée(s) à ce passage.", envoyes)
	if echecs > 0 {
		msg += fmt.Sprintf(" %d refusée(s) par le jeu.", echecs)
	}
	if maxEchecs > 0 && echecs >= maxEchecs {
		return t.intervalleAlea(), msg + " Nombre maximum d'échecs atteint, arrêt jusqu'au prochain contrôle."
	}
	if envoyes > 0 {
		if e, err := jeu.Etat(); err == nil {
			if n, _ := t.places(e); n <= 0 {
				if d, ok := attenteRetour(e.Retours); ok {
					return d, msg + " Emplacements pleins, reprise au retour de la première."
				}
			}
		}
		return t.intervalleAlea(), msg
	}
	if restants > 0 {
		return attenteSuite, msg + " Parcours de la galaxie en cours."
	}
	return t.intervalleAlea(), msg + " Aucune position disponible pour l'instant."
}

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

type etat struct {
	Actif   bool   `json:"actif"`
	Message string `json:"message"`
	Envoyes int    `json:"envoyes"`
}

// Routes ajoute GET /decouverte/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/decouverte/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Envoyes: t.envoyes}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
