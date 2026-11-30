package expeditions

import (
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"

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
	Coord ogame.Coordinate // avec son type (planète ou lune)
}

func (c Cible) String() string {
	if c.Coord.Type == ogame.MoonType {
		return fmt.Sprintf("[%d:%d:%d lune]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
	}
	return fmt.Sprintf("[%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

// Etat : emplacements de flotte et d'expédition, et temps restant avant le retour de chaque expédition.
type Etat struct {
	Utilises, Total       int64
	ExpUtilises, ExpTotal int64
	Retours               []time.Duration
}

// Univers : ce que le jeu a déjà dit de l'univers et du compte.
type Univers struct {
	Systemes        int64
	Donut           bool
	TopScore        float64 // points du meilleur joueur
	Vitesse         int64   // vitesse de l'univers
	Decouvreur      bool    // classe Explorateur
	BonusExpedition float64 // bonus des formes de vie sur le butin (0,05 = 5 %)
}

// Jeu : ce que la tâche fait dans le jeu. Seul Envoyer agit (une expédition part).
type Jeu interface {
	Planetes() ([]Cible, error)
	Univers() Univers
	Etat() (Etat, error)
	Navires(c Cible) (ogame.ShipsInfos, error)
	Capacite(id ogame.ID) (int64, error)
	Envoyer(c Cible, navires ogame.ShipsInfos, dest ogame.Coordinate, carburant, heures int64) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	apresRien    = 5 * time.Minute  // nouveau contrôle quand des emplacements restent libres (TBot : environ 5 minutes)
	sansAstro    = 30 * time.Minute // pas d'emplacement d'expédition (Astrophysique) : TBot revient dans une demi-heure
	margeMin     = time.Minute      // délai minimum avant un prochain contrôle
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
)

// Tache envoie les expéditions. Elle se lance avec Lancer.
type Tache struct {
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)
	alea  func(n int) int // entier de 0 à n-1

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /expeditions/api : protégé par mu (jamais tenu pendant un appel au jeu).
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
	t := &Tache{param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep, alea: rand.Intn}
	t.remettreAZero()
	return t
}

func (t *Tache) remettreAZero() {
	t.prochaine = time.Time{}
	t.derniereErr = map[string]time.Time{}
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

// reglages : ce que la tâche lit une fois par passage. err est non nul si un réglage est invalide.
type reglages struct {
	origines   []ogame.Coordinate
	compo      Compo
	duree      int64
	carburant  int64
	libres     int64
	attenteMin int
	attenteMax int
	toutes     bool
	majorite   bool
	tourMin    int
	tourMax    int
	repartir   bool
	portee     int
	hasard     bool
}

func (t *Tache) lire() (r reglages, err error) {
	if r.origines, err = ParserOrigines(t.param.Texte(Section, CleOrigines)); err != nil {
		return r, err
	}
	if id, ok, e := ParserVaisseau(t.param.Texte(Section, ClePrincipal)); e != nil {
		return r, fmt.Errorf("vaisseau principal : %w", e)
	} else if ok {
		r.compo.Principal = id
	}
	if id, ok, e := ParserVaisseau(t.param.Texte(Section, CleSecondaire)); e != nil {
		return r, fmt.Errorf("vaisseau secondaire : %w", e)
	} else if ok {
		r.compo.Secondaire = id
	}
	r.compo.PrincipalMin = int64(t.param.Entier(Section, ClePrincipalMin))
	r.compo.SecondaireMin = int64(t.param.Entier(Section, CleSecondaireMin))
	r.compo.Ratio = int64(t.param.Entier(Section, CleRatio))
	r.duree = int64(t.param.Entier(Section, CleDuree))
	r.carburant = int64(t.param.Entier(Section, CleCarburant))
	r.libres = int64(t.param.Entier(Section, CleSlotsLibres))
	r.attenteMin, r.attenteMax = t.param.Entier(Section, CleAttenteMin), t.param.Entier(Section, CleAttenteMax)
	r.toutes, r.majorite = t.param.Booleen(Section, CleToutes), t.param.Booleen(Section, CleMajorite)
	r.tourMin, r.tourMax = t.param.Entier(Section, CleTourMin), t.param.Entier(Section, CleTourMax)
	r.repartir, r.portee = t.param.Booleen(Section, CleRepartir), t.param.Entier(Section, ClePortee)
	r.hasard = t.param.Booleen(Section, CleHasard)
	return r, nil
}

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Tache) Controler() {
	if !t.param.Actif(Section) {
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.remettreAZero()
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Expéditions : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucune expédition pendant le sommeil.")
		return
	}
	r, err := t.lire()
	if err != nil {
		t.erreur("reglage", "Expéditions : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if len(r.origines) == 0 {
		t.dire("Choisir les planètes ou lunes de départ dans les réglages : sans elles, rien n'est envoyé.")
		return
	}
	if r.compo.Principal == 0 {
		t.dire("Choisir le vaisseau principal dans les réglages : sans lui, rien n'est envoyé.")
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
	attente, msg := t.passe(jeu, r)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

// entre tire un délai entre deux bornes en secondes (bornes corrigées si besoin).
func (t *Tache) entre(mn, mx int) time.Duration {
	if mn < 0 {
		mn = 0
	}
	if mx < 1 {
		mx = 1
	}
	if mx < mn {
		mx = mn
	}
	ms := int64(mn) * 1000
	if mx > mn {
		ms += int64(t.alea(int(int64(mx-mn)*1000 + 1)))
	}
	return time.Duration(ms) * time.Millisecond
}

func (t *Tache) pauseCourte(r reglages) {
	if t.pause != nil {
		t.pause(t.entre(r.attenteMin, r.attenteMax))
	}
}

// aEnvoyer : nombre d'expéditions à envoyer maintenant (règles de TBot, avec les emplacements à laisser libres).
func aEnvoyer(e Etat, r reglages) (int, string) {
	libresExp := e.ExpTotal - e.ExpUtilises
	libres := e.Total - e.Utilises
	var n int64
	if r.toutes {
		if e.ExpUtilises == 0 {
			n = e.ExpTotal
		}
	} else {
		n = libresExp
		if libres < n {
			n = libres
		}
	}
	if r.majorite && float64(n) < float64(e.ExpTotal/2)+1 {
		return 0, "La majorité des expéditions est déjà en vol : attente."
	}
	if r.toutes && n == 0 {
		return 0, "Des expéditions sont encore en vol : attente de leur retour à toutes."
	}
	if marge := libres - r.libres; marge < n {
		n = marge
	}
	if n <= 0 {
		return 0, "Pas d'emplacement de flotte libre (en gardant ceux à laisser libres)."
	}
	return int(n), ""
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, r reglages) (time.Duration, string) {
	e, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Expéditions : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	if e.ExpTotal == 0 {
		return sansAstro, "Aucun emplacement d'expédition (Astrophysique pas encore recherchée)."
	}
	n, raison := aEnvoyer(e, r)
	if n == 0 {
		d, msg := t.attente(e, r)
		return d, raison + " " + msg
	}
	envoyes, msg := t.envoyer(jeu, r, n)
	t.mu.Lock()
	t.envoyes += envoyes
	t.mu.Unlock()
	if e2, err := jeu.Etat(); err == nil {
		e = e2
	}
	d, suite := t.attente(e, r)
	return d, fmt.Sprintf("%d expédition(s) envoyée(s) à ce passage. %s%s", envoyes, msg, suite)
}

// attente : délai avant le prochain passage, comme TBot. S'il reste des emplacements d'expédition
// libres (et qu'on n'attend pas les autres), on revient dans environ cinq minutes ; sinon on
// attend le retour de la première expédition (de la dernière si on les attend toutes), plus une marge.
func (t *Tache) attente(e Etat, r reglages) (time.Duration, string) {
	if len(e.Retours) == 0 || (e.ExpTotal-e.ExpUtilises > 0 && !r.toutes && !r.majorite) {
		d := apresRien - time.Minute + time.Duration(t.alea(int(2*time.Minute/time.Second)+1))*time.Second
		return d, "Nouveau contrôle dans quelques minutes."
	}
	ref := e.Retours[0]
	for _, x := range e.Retours {
		if (r.toutes && x > ref) || (!r.toutes && x < ref) {
			ref = x
		}
	}
	d := ref + t.entre(r.tourMin, r.tourMax)
	if d < margeMin {
		d = margeMin
	}
	return d, "Reprise au retour des expéditions."
}

// envoyer envoie jusqu'à n expéditions, réparties entre les départs choisis. Elle renvoie le nombre
// envoyé et un message sur ce qui n'a pas pu partir.
func (t *Tache) envoyer(jeu Jeu, r reglages, n int) (int, string) {
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Expéditions : liste des planètes illisible ("+err.Error()+").")
		return 0, "Liste des planètes illisible. "
	}
	var departs []Cible
	for _, o := range r.origines {
		var trouve *Cible
		for i := range planetes {
			c := planetes[i].Coord
			if c.Galaxy == o.Galaxy && c.System == o.System && c.Position == o.Position && c.Type == o.Type {
				trouve = &planetes[i]
				break
			}
		}
		if trouve == nil {
			t.erreur(fmt.Sprintf("inconnu%v", o), fmt.Sprintf("Expéditions : le départ [%d:%d:%d] (%s) n'est pas à vous. Il est ignoré.", o.Galaxy, o.System, o.Position, o.Type))
			continue
		}
		departs = append(departs, *trouve)
	}
	if len(departs) == 0 {
		return 0, "Aucun des départs choisis n'est à vous. "
	}
	if r.hasard {
		for i := len(departs) - 1; i > 0; i-- {
			j := t.alea(i + 1)
			departs[i], departs[j] = departs[j], departs[i]
		}
	}
	u := jeu.Univers()
	part := Repartition(n, len(departs))
	envoyes := 0
	refus := ""
	for i, d := range departs {
		if part[i] == 0 {
			continue
		}
		if t.dort() || !t.param.Actif(Section) {
			return envoyes, "Arrêt demandé pendant le passage. "
		}
		k, stop, raison := t.depuis(jeu, r, u, d, part[i])
		envoyes += k
		if raison != "" {
			refus += fmt.Sprintf("Depuis %s : %s. ", d, raison)
		}
		if stop {
			break
		}
	}
	return envoyes, refus
}

// depuis envoie k expéditions depuis un départ. stop est vrai si le jeu n'a plus d'emplacement libre.
func (t *Tache) depuis(jeu Jeu, r reglages, u Univers, d Cible, k int) (envoyes int, stop bool, raison string) {
	navires, err := jeu.Navires(d)
	if err != nil {
		t.erreur("navires"+d.String(), "Expéditions : vaisseaux de "+d.String()+" illisibles ("+err.Error()+").")
		return 0, false, "vaisseaux illisibles"
	}
	navires.SolarSatellite, navires.Crawler = 0, 0
	if g := int64(t.param.Entier(Section, ClePrincipalGarde)); g > 0 {
		p := navires.ByID(r.compo.Principal) - g
		if p < 0 {
			p = 0
		}
		navires.Set(r.compo.Principal, p)
	}
	capacite, err := jeu.Capacite(r.compo.Principal)
	if err != nil || capacite < 1 {
		t.erreur("capacite", "Expéditions : capacité de chargement illisible.")
		return 0, false, "capacité de chargement illisible"
	}
	ideal := NombreIdeal(PlafondButin(u.TopScore, u.Vitesse, u.Decouvreur, u.BonusExpedition), capacite)
	flotte, pourquoi := Flotte(navires, r.compo, ideal, int64(k))
	if pourquoi != "" {
		t.erreur("flotte"+d.String(), "Expéditions : rien ne part de "+d.String()+" : "+pourquoi+".")
		return 0, false, pourquoi
	}
	systemes := Systemes(d.Coord.System, k, r.repartir, r.portee, u.Systemes, u.Donut, t.alea)
	log.Printf("Expéditions : %d expédition(s) de %s (%d × %s par expédition) vont partir de %s.",
		k, d, flotte.ByID(r.compo.Principal), NomVaisseau(r.compo.Principal), d)
	for i := 0; i < k; i++ {
		if t.dort() || !t.param.Actif(Section) {
			return envoyes, true, "arrêt demandé"
		}
		// Un dernier regard sur les emplacements avant chaque départ, comme TBot.
		if e, err := jeu.Etat(); err != nil {
			t.erreur("etat", "Expéditions : flottes illisibles ("+err.Error()+").")
			return envoyes, true, "flottes illisibles"
		} else if e.ExpTotal-e.ExpUtilises < 1 || e.Total-e.Utilises < 1 {
			return envoyes, true, ""
		}
		if i > 0 {
			t.pauseCourte(r)
		}
		dest := ogame.Coordinate{Galaxy: d.Coord.Galaxy, System: systemes[i], Position: PositionExpedition, Type: ogame.PlanetType}
		if err := jeu.Envoyer(d, flotte, dest, r.carburant, r.duree); err != nil {
			if errors.Is(err, ogame.ErrAllSlotsInUse) {
				return envoyes, true, ""
			}
			t.erreur("envoi"+d.String(), fmt.Sprintf("Expéditions : envoi depuis %s vers [%d:%d:%d] refusé (%v).", d, dest.Galaxy, dest.System, dest.Position, err))
			return envoyes, false, "envoi refusé par le jeu (" + err.Error() + ")"
		}
		envoyes++
		log.Printf("Expéditions : flotte envoyée de %s vers [%d:%d:%d].", d, dest.Galaxy, dest.System, dest.Position)
	}
	return envoyes, false, ""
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

// Routes ajoute GET /expeditions/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/expeditions/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Envoyes: t.envoyes}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
