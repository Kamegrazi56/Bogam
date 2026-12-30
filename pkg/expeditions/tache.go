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
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/semaine"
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
	ParDepart             map[ogame.Coordinate]int
}

// Univers : ce que le jeu a déjà dit de l'univers.
type Univers struct {
	Systemes int64
	Donut    bool
}

// Jeu : ce que la tâche fait dans le jeu. Seul Envoyer agit (une expédition part).
type Jeu interface {
	Planetes() ([]Cible, error)
	Univers() Univers
	Etat() (Etat, error)
	Navires(c Cible) (ogame.ShipsInfos, error)
	Envoyer(c Cible, navires ogame.ShipsInfos, dest ogame.Coordinate, carburant, heures int64) error
	HeureServeur() (time.Time, error)
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	apresRien    = 5 * time.Minute  // nouveau contrôle quand des emplacements restent libres (TBot : environ 5 minutes)
	sansAstro    = 30 * time.Minute // pas d'emplacement d'expédition (Astrophysique) : TBot revient dans une demi-heure
	margeMin     = time.Minute      // délai minimum avant un prochain contrôle
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	resynchro    = 30 * time.Minute // relecture de l'heure du serveur (planning des expéditions)
)

// Tache envoie les expéditions. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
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
	decalage    time.Duration // heure serveur - heure locale (planning des expéditions)
	lieu        *time.Location
	synchroLe   time.Time
	horsPlage   bool // dernier passage hors des plages du planning (pour ne journaliser que les changements)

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
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

// reglages : ce que la tâche lit une fois par passage. err est non nul si un réglage est invalide.
type reglages struct {
	origines     []ogame.Coordinate
	maxParDepart int
	flotte       ogame.ShipsInfos // vaisseaux voulus par expédition
	duree        int64
	carburant    int64
	libres       int64
	attenteMin   int
	attenteMax   int
	toutes       bool
	majorite     bool
	tourMin      int
	tourMax      int
	repartir     bool
	portee       int
	hasard       bool
	planning     bool            // le planning de la semaine limite les heures d'expédition
	semaine      semaine.Semaine // plages où les expéditions sont actives (lues seulement si planning)
}

func (t *Tache) lire() (r reglages, err error) {
	if r.origines, err = ParserOrigines(t.param.Texte(Section, CleOrigines)); err != nil {
		return r, err
	}
	if r.flotte, err = ParserFlotte(func(cle string) string { return t.param.Texte(Section, cle) }); err != nil {
		return r, err
	}
	r.maxParDepart = t.param.Entier(Section, CleMaxParDepart)
	r.duree = int64(t.param.Entier(Section, CleDuree))
	r.carburant = int64(t.param.Entier(Section, CleCarburant))
	r.libres = int64(t.param.Entier(Section, CleSlotsLibres))
	r.attenteMin, r.attenteMax = t.param.Entier(Section, CleAttenteMin), t.param.Entier(Section, CleAttenteMax)
	r.toutes, r.majorite = t.param.Booleen(Section, CleToutes), t.param.Booleen(Section, CleMajorite)
	r.tourMin, r.tourMax = t.param.Entier(Section, CleTourMin), t.param.Entier(Section, CleTourMax)
	r.repartir, r.portee = t.param.Booleen(Section, CleRepartir), t.param.Entier(Section, ClePortee)
	r.hasard = t.param.Booleen(Section, CleHasard)
	if r.planning = t.param.Booleen(Section, ClePlanning); r.planning {
		if r.semaine, err = semaine.Lire(t.param.Texte(Section, CleSemaine)); err != nil {
			return r, fmt.Errorf("planning des expéditions : %w", err)
		}
	}
	return r, nil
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
	if Total(r.flotte) == 0 {
		t.dire("Remplir au moins une case de vaisseau dans les réglages : sans vaisseau, rien n'est envoyé.")
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	if r.planning && !t.dansLePlanning(jeu, r.semaine) {
		return
	}
	echeance = &t.prochaine
	if !force && t.local().Before(t.prochaine) {
		return
	}
	t.Suivi.Debut()
	attente, msg := t.passe(jeu, r)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

// heureServeur donne l'heure du serveur, relue de temps en temps (une lecture = une page du jeu).
func (t *Tache) heureServeur(jeu Jeu) (time.Time, bool) {
	loc := t.local()
	if t.lieu == nil || loc.Sub(t.synchroLe) > resynchro {
		h, err := jeu.HeureServeur()
		if err != nil {
			t.erreur("heure", "Expéditions : heure du serveur illisible ("+err.Error()+"). Rien n'est envoyé.")
			t.dire("Heure du serveur illisible : rien n'est envoyé.")
			if t.lieu == nil {
				return time.Time{}, false
			}
			t.synchroLe = loc.Add(-resynchro + time.Minute) // nouvel essai dans une minute
		} else {
			t.decalage, t.lieu, t.synchroLe = h.Sub(loc), h.Location(), loc
		}
	}
	return loc.Add(t.decalage).In(t.lieu), true
}

// dansLePlanning dit si l'heure du serveur tombe dans une plage du planning des expéditions. Sinon,
// il écrit le message (avec la prochaine ouverture) et la tâche n'envoie rien. Une erreur de lecture
// de l'heure compte comme « hors plage » : dans le doute, rien ne part.
func (t *Tache) dansLePlanning(jeu Jeu, sem semaine.Semaine) bool {
	now, ok := t.heureServeur(jeu)
	if !ok {
		return false
	}
	if sem.Contient(now) {
		if t.horsPlage {
			t.horsPlage = false
			log.Printf("Expéditions : début d'une plage du planning (%s, heure du serveur).", now.Format("15:04"))
		}
		return true
	}
	msg := "Hors du planning des expéditions : aucune plage n'est réglée dans la semaine."
	if next, ok := sem.ProchainDebut(now); ok {
		msg = "Hors du planning des expéditions : reprise " + jourHeure(now, next) + " (heure du serveur)."
	}
	if !t.horsPlage {
		t.horsPlage = true
		log.Printf("Expéditions : fin des plages du planning (%s, heure du serveur) : aucune expédition ne part. %s", now.Format("15:04"), msg)
	}
	t.dire(msg)
	return false
}

// jourHeure écrit l'instant next par rapport à now : « à 08:00 », « demain à 08:00 » ou « lundi à 08:00 ».
func jourHeure(now, next time.Time) string {
	h := next.Format("15:04")
	y1, m1, d1 := now.Date()
	y2, m2, d2 := next.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "à " + h
	}
	if y3, m3, d3 := now.AddDate(0, 0, 1).Date(); y3 == y2 && m3 == m2 && d3 == d2 {
		return "demain à " + h
	}
	return semaine.Jours[(int(next.Weekday())+6)%7][1] + " à " + h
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

func (t *Tache) etatLimite(jeu Jeu) (Etat, error) {
	e, err := jeu.Etat()
	if plafond := t.param.Entier("slots", Section); plafond > 0 {
		e.ExpTotal = min(e.ExpTotal, int64(plafond))
	}
	return e, err
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, r reglages) (time.Duration, string) {
	e, err := t.etatLimite(jeu)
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
	envoyes, msg := t.envoyer(jeu, r, n, e)
	t.mu.Lock()
	t.envoyes += envoyes
	t.mu.Unlock()
	if e2, err := t.etatLimite(jeu); err == nil {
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

// Répartir un envoi à la fois permet de réattribuer les places des départs saturés.
func (e Etat) repartir(n int, departs []Cible, plafond int) ([]int, int) {
	if plafond <= 0 {
		return Repartition(n, len(departs)), 0
	}
	part := make([]int, len(departs))
	for n > 0 {
		avant := n
		for i, d := range departs {
			if e.ParDepart[d.Coord]+part[i] >= plafond {
				continue
			}
			part[i]++
			n--
			if n == 0 {
				break
			}
		}
		if n == avant {
			break
		}
	}
	return part, n
}

// envoyer envoie jusqu'à n expéditions, réparties entre les départs choisis. Elle renvoie le nombre
// envoyé et un message sur ce qui n'a pas pu partir.
func (t *Tache) envoyer(jeu Jeu, r reglages, n int, e Etat) (int, string) {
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
	part, reste := e.repartir(n, departs, r.maxParDepart)
	envoyes := 0
	refus := ""
	if reste > 0 {
		refus = fmt.Sprintf("Le plafond par planète ou lune limite les envois à %d pour ce passage. ", n-reste)
	}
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
	m, pourquoi := Possibles(navires, r.flotte, int64(k))
	if pourquoi != "" {
		t.erreur("flotte"+d.String(), "Expéditions : rien ne part de "+d.String()+" : "+pourquoi+".")
		return 0, false, pourquoi
	}
	if m < int64(k) {
		t.erreur("partiel"+d.String(), fmt.Sprintf("Expéditions : %s n'a de vaisseaux que pour %d expédition(s) sur %d.", d, m, k))
		raison = fmt.Sprintf("vaisseaux pour %d expédition(s) seulement sur %d", m, k)
		k = int(m)
	}
	flotte := r.flotte
	systemes := Systemes(d.Coord.System, k, r.repartir, r.portee, u.Systemes, u.Donut, t.alea)
	log.Printf("Expéditions : %d expédition(s) de %s (%d vaisseau(x) par expédition) vont partir de %s.",
		k, d, Total(flotte), d)
	for i := 0; i < k; i++ {
		if t.dort() || !t.param.Actif(Section) {
			return envoyes, true, "arrêt demandé"
		}
		if i > 0 {
			t.pauseCourte(r)
			if t.dort() || !t.param.Actif(Section) {
				return envoyes, true, "arrêt demandé"
			}
		}
		// Un dernier regard sur les emplacements avant chaque départ, comme TBot.
		if e, err := t.etatLimite(jeu); err != nil {
			t.erreur("etat", "Expéditions : flottes illisibles ("+err.Error()+").")
			return envoyes, true, "flottes illisibles"
		} else if e.ExpTotal-e.ExpUtilises < 1 || e.Total-e.Utilises <= r.libres {
			return envoyes, true, ""
		} else if r.maxParDepart > 0 && e.ParDepart[d.Coord] >= r.maxParDepart {
			return envoyes, false, "plafond atteint"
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
	return envoyes, false, raison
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
