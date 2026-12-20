package centrecontrole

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
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
}

// Jeu : ce que la tâche fait dans le jeu. Seul Construire dépense des ressources.
type Jeu interface {
	Cibles() ([]Cible, error)
	Etat(c Cible) (Etat, error)
	// Cout donne le prix (lu dans le jeu) et la durée de la prochaine amélioration de id.
	Cout(c Cible, id ogame.ID) (ogame.Resources, time.Duration, error)
	Construire(c Cible, id ogame.ID) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	attenteOccup = 5 * time.Minute  // le jeu ne laisse pas développer alors qu'il y a de quoi payer
	attenteMin   = time.Minute      // jamais de contrôle plus fréquent
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	margeFin     = 10 * time.Second // marge après la fin d'une construction
	pauseCibles  = 3 * time.Second  // pause entre deux planètes
	maxMessages  = 30
)

// Tache développe le centre de contrôle. Elle se lance avec Lancer.
type Tache struct {
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   map[ogame.CelestialID]time.Time
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lus aussi par la route /centrecontrole/api : protégés par mu (jamais tenu pendant un appel au jeu).
	mu      sync.Mutex
	etats   map[ogame.CelestialID]string
	noms    map[ogame.CelestialID]string
	message string
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }
func (t *Tache) direCible(c Cible, msg string) {
	t.mu.Lock()
	t.noms[c.ID], t.etats[c.ID] = c.String(), msg
	t.mu.Unlock()
}

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	return &Tache{
		param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep,
		prochaine: map[ogame.CelestialID]time.Time{}, etats: map[ogame.CelestialID]string{},
		noms: map[ogame.CelestialID]string{}, derniereErr: map[string]time.Time{},
	}
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

// tousZero dit si tous les niveaux maximum choisis valent 0 (alors rien n'est à faire).
func (t *Tache) tousZero() bool {
	for _, b := range Batiments {
		if t.param.Entier(Section, b.Cle) > 0 {
			return false
		}
	}
	return true
}

// Controler fait un tour : traite les planètes dont le prochain contrôle est arrivé.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	if !t.param.Actif(Section) {
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = map[ogame.CelestialID]time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Centre de contrôle : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : rien n'est lancé pendant le sommeil.")
		return
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Centre de contrôle : "+err.Error()+". La tâche ne lance rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if t.tousZero() {
		t.dire("Tous les niveaux maximum sont à 0 : rien à lancer.")
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Centre de contrôle : liste des planètes illisible ("+err.Error()+").")
		t.dire("Liste des planètes illisible.")
		return
	}
	if len(cibles) == 0 {
		t.dire("Aucune planète connue pour l'instant.")
		return
	}
	t.dire("Active.")
	max := LireMaxima(t.param.Entier)
	premier := true
	for _, c := range cibles {
		if exclus[c.cle()] {
			t.direCible(c, "Exclue dans les réglages.")
			continue
		}
		if now := t.local(); !force && now.Before(t.prochaine[c.ID]) {
			continue
		}
		if t.dort() || !t.param.Actif(Section) {
			return
		}
		if !premier && t.pause != nil {
			t.pause(pauseCibles)
		}
		premier = false
		attente, msg := t.passe(jeu, c, max)
		t.direCible(c, msg)
		t.prochaine[c.ID] = t.local().Add(attente)
	}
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

// passe traite une planète. Elle renvoie le délai avant le prochain contrôle et un message.
func (t *Tache) passe(jeu Jeu, c Cible, max Maxima) (time.Duration, string) {
	e, err := jeu.Etat(c)
	if err != nil {
		t.erreur("etat"+c.String(), fmt.Sprintf("Centre de contrôle : %s illisible (%v).", c, err))
		return attenteErr, "État illisible, nouvel essai dans quelques minutes."
	}
	cands := Candidats(e, max)
	if len(cands) == 0 {
		return t.intervalleAlea(), "Rien à construire (niveaux maximum atteints ou à 0)."
	}
	couts := map[ogame.ID]ogame.Resources{}
	durees := map[ogame.ID]time.Duration{}
	for _, id := range cands {
		cout, duree, err := jeu.Cout(c, id)
		if err != nil {
			t.erreur("cout"+c.String(), fmt.Sprintf("Centre de contrôle : coût de %s illisible sur %s (%v).", Nom(id), c, err))
			return attenteErr, "Coût illisible, nouvel essai dans quelques minutes."
		}
		couts[id], durees[id] = cout, duree
	}
	id, ok := MoinsCher(cands, couts)
	if !ok {
		return t.intervalleAlea(), "Rien à construire."
	}
	niv := e.Niveaux[id] + 1
	cout := couts[id]
	if manque := manquant(cout, e.Dispo); manque != "" {
		return t.attenteRessources(cout, e), fmt.Sprintf("Attend les ressources pour %s niveau %d (manque %s).", Nom(id), niv, manque)
	}
	if !e.Autorise[id] {
		return attenteOccup, fmt.Sprintf("Le jeu ne laisse pas développer %s niveau %d pour l'instant (construction en cours ?).", Nom(id), niv)
	}
	if err := jeu.Construire(c, id); err != nil {
		t.erreur("construire"+c.String(), fmt.Sprintf("Centre de contrôle : %s niveau %d refusé sur %s (%v).", Nom(id), niv, c, err))
		return t.intervalleAlea(), fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(id), niv)
	}
	log.Printf("Centre de contrôle : %s niveau %d lancé sur %s (métal %d, cristal %d, deutérium %d).",
		Nom(id), niv, c, cout.Metal, cout.Crystal, cout.Deuterium)
	duree := durees[id]
	if duree <= 0 {
		duree = attenteMin
	}
	return duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))), fmt.Sprintf("Construction lancée : %s niveau %d.", Nom(id), niv)
}

// manquant décrit ce qui manque (texte vide si tout est là).
func manquant(cout, dispo ogame.Resources) string {
	s := ""
	add := func(nom string, besoin, a int64) {
		if besoin > a {
			if s != "" {
				s += ", "
			}
			s += fmt.Sprintf("%s %d", nom, besoin-a)
		}
	}
	add("métal", cout.Metal, dispo.Metal)
	add("cristal", cout.Crystal, dispo.Crystal)
	add("deutérium", cout.Deuterium, dispo.Deuterium)
	return s
}

// attenteRessources estime le délai avant d'avoir les ressources, borné par les réglages :
// jamais moins d'une minute, jamais plus que l'intervalle maximum ; sans production, l'intervalle réglé.
func (t *Tache) attenteRessources(cout ogame.Resources, e Etat) time.Duration {
	var heures float64
	connu := true
	check := func(besoin, a, prod int64) {
		if besoin <= a {
			return
		}
		if prod <= 0 {
			connu = false
			return
		}
		if h := float64(besoin-a) / float64(prod); h > heures {
			heures = h
		}
	}
	check(cout.Metal, e.Dispo.Metal, e.Production.Metal)
	check(cout.Crystal, e.Dispo.Crystal, e.Production.Crystal)
	check(cout.Deuterium, e.Dispo.Deuterium, e.Production.Deuterium)
	hasard := t.intervalleAlea()
	if !connu {
		return hasard
	}
	d := time.Duration(heures*float64(time.Hour)) + 30*time.Second
	if d < attenteMin {
		d = attenteMin
	}
	if d > hasard {
		d = hasard
	}
	return d
}

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

type ligne struct {
	Cible   string `json:"cible"`
	Message string `json:"message"`
}

type etat struct {
	Actif   bool    `json:"actif"`
	Message string  `json:"message"`
	Cibles  []ligne `json:"cibles"`
}

// Routes ajoute GET /centrecontrole/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/centrecontrole/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Cibles: []ligne{}}
		ids := make([]ogame.CelestialID, 0, len(t.etats))
		for id := range t.etats {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if len(s.Cibles) >= maxMessages {
				break
			}
			s.Cibles = append(s.Cibles, ligne{Cible: t.noms[id], Message: t.etats[id]})
		}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
