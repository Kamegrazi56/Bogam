package debris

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
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Booleen(section, cle string) bool
}

// Navires : recycleurs et éclaireurs présents sur un corps.
type Navires struct{ Recycleurs, Eclaireurs int64 }

// Etat : emplacements de flotte et récoltes déjà en route (vol aller).
type Etat struct {
	Utilises, Total int64
	SlotsOccupes    int // Inclut aussi les retours de RecycleDebrisField.
	Recoltes        []ogame.Coordinate
}

// Systeme : champs de débris d'un système. Champs est indexé par la position (1 à 15).
type Systeme struct {
	Champs  map[int64]Champ
	Profond Champ
}

// Jeu : ce que la tâche fait dans le jeu. Seul Envoyer agit (une flotte part).
type Jeu interface {
	Corps() ([]Corps, error)
	Etat() (Etat, error)
	Systeme(galaxie, systeme int64) (Systeme, error)
	Vaisseaux(c Corps) (Navires, error)
	Envoyer(c Corps, dest ogame.Coordinate, profond bool, n int64) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
)

// Tache envoie les récoltes. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /debris/api : protégé par mu (jamais tenu pendant un appel au jeu).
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
		log.Println("Récolte des champs de débris : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucune récolte pendant le sommeil.")
		return
	}
	if !t.param.Booleen(Section, ClePropres) && !t.param.Booleen(Section, CleEspaceProfond) {
		t.dire("Aucun type de champ choisi dans les réglages : rien n'est récolté.")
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
	attente, msg := t.passe(jeu)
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

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

// cible est un champ à récolter, avec les corps d'où l'on peut partir (dans l'ordre de préférence :
// lunes d'abord, comme TBot).
type cible struct {
	dest    ogame.Coordinate
	champ   Champ
	profond bool
	depart  []Corps
}

func (c cible) String() string {
	nom := "champ de débris"
	if c.profond {
		nom = "espace profond"
	}
	return fmt.Sprintf("%s [%d:%d:%d]", nom, c.dest.Galaxy, c.dest.System, c.dest.Position)
}

// enRoute dit si une récolte part déjà vers ces coordonnées.
func enRoute(vols []ogame.Coordinate, g, s, p int64) bool {
	for _, v := range vols {
		if v.Galaxy == g && v.System == s && v.Position == p {
			return true
		}
	}
	return false
}

// choisirDepart prend le corps qui part : d'abord celui qui a assez de vaisseaux, sinon le premier
// qui en a au moins un. Il renvoie le corps et le nombre de vaisseaux à envoyer (jamais plus que
// ce que le jeu annonce nécessaire).
func choisirDepart(c cible, dispo func(Corps) int64) (Corps, int64, bool) {
	for _, d := range c.depart {
		if n := dispo(d); n >= c.champ.Requis && n > 0 {
			return d, c.champ.Requis, true
		}
	}
	for _, d := range c.depart {
		if n := dispo(d); n > 0 {
			return d, n, true
		}
	}
	return Corps{}, 0, false
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu) (time.Duration, string) {
	corps, err := jeu.Corps()
	if err != nil {
		t.erreur("corps", "Récolte des champs de débris : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	e, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Récolte des champs de débris : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	places := e.Total - e.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))
	places = slots.Disponibles(places, t.param.Entier("slots", Section), e.SlotsOccupes)
	if places <= 0 {
		return t.intervalleAlea(), "Pas d'emplacement de flotte libre (en gardant ceux à laisser libres)."
	}
	cibles, err := t.reperer(jeu, corps, e)
	if err != nil {
		t.erreur("galaxie", "Récolte des champs de débris : "+err.Error()+".")
		return attenteErr, "Vue Galaxie illisible, nouvel essai dans quelques minutes."
	}
	if len(cibles) == 0 {
		return t.intervalleAlea(), "Aucun champ de débris à récolter (seuils non atteints ou déjà en cours de récolte)."
	}
	// Les plus gros d'abord : les emplacements sont limités.
	sort.SliceStable(cibles, func(i, j int) bool { return cibles[i].champ.Total() > cibles[j].champ.Total() })

	navires := map[[4]int64]*Navires{} // clé : coordonnées + lune (1) ou planète (0)
	lire := func(c Corps) (*Navires, error) {
		k := [4]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position, 0}
		if c.Lune {
			k[3] = 1
		}
		if n, ok := navires[k]; ok {
			return n, nil
		}
		n, err := jeu.Vaisseaux(c)
		if err != nil {
			return nil, err
		}
		navires[k] = &n
		return &n, nil
	}
	envoyes, refus, sans := 0, 0, 0
	var errLecture error
	for _, c := range cibles {
		if places <= 0 {
			break
		}
		if t.dort() || !t.param.Actif(Section) {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if c.champ.Requis <= 0 {
			t.erreur("requis"+c.String(), "Récolte des champs de débris : le jeu n'indique pas combien de vaisseaux il faut pour le "+c.String()+" : ignoré.")
			continue
		}
		dispo := func(d Corps) int64 {
			n, err := lire(d)
			if err != nil {
				errLecture = err
				return 0
			}
			if c.profond {
				return n.Eclaireurs
			}
			return n.Recycleurs
		}
		depart, n, ok := choisirDepart(c, dispo)
		if errLecture != nil {
			t.erreur("vaisseaux", "Récolte des champs de débris : vaisseaux illisibles ("+errLecture.Error()+").")
			return attenteErr, "Vaisseaux illisibles, nouvel essai dans quelques minutes."
		}
		if !ok {
			sans++
			t.erreur("sans"+c.String(), fmt.Sprintf("Récolte des champs de débris : %s ignoré, pas assez de %s sur les planètes et lunes de départ (le robot n'en construit pas).", c, nomVaisseau(c.profond)))
			continue
		}
		if envoyes+refus > 0 {
			t.pauseCourte()
		}
		if err := jeu.Envoyer(depart, c.dest, c.profond, n); err != nil {
			refus++
			t.erreur(fmt.Sprintf("envoi%v", c.dest), fmt.Sprintf("Récolte des champs de débris : envoi vers le %s refusé (%v).", c, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		envoyes++
		places--
		nv, _ := lire(depart)
		if c.profond {
			nv.Eclaireurs -= n
		} else {
			nv.Recycleurs -= n
		}
		log.Printf("Récolte des champs de débris : %d %s envoyé(s) vers le %s.", n, nomVaisseau(c.profond), c)
	}
	t.mu.Lock()
	t.envoyes += envoyes
	t.mu.Unlock()
	msg := fmt.Sprintf("%d récolte(s) envoyée(s) à ce passage.", envoyes)
	if sans > 0 {
		msg += fmt.Sprintf(" %d champ(s) sans vaisseau disponible.", sans)
	}
	if refus > 0 {
		msg += fmt.Sprintf(" %d refusée(s) par le jeu.", refus)
	}
	if refus >= maxRefus {
		msg += " Trop de refus, arrêt jusqu'au prochain contrôle."
	}
	return t.intervalleAlea(), msg
}

func nomVaisseau(profond bool) string {
	if profond {
		return "éclaireur(s)"
	}
	return "recycleur(s)"
}

// reperer lit la vue Galaxie des systèmes où le joueur a une planète et liste les champs à récolter.
func (t *Tache) reperer(jeu Jeu, corps []Corps, e Etat) ([]cible, error) {
	propres := t.param.Booleen(Section, ClePropres)
	profond := t.param.Booleen(Section, CleEspaceProfond)
	minPropres := int64(t.param.Entier(Section, CleMinPropres))
	minProfond := int64(t.param.Entier(Section, CleMinProfond))

	var systemes [][2]int64 // ordre stable : ordre des planètes
	vus := map[[2]int64]bool{}
	for _, c := range corps {
		k := [2]int64{c.Coord.Galaxy, c.Coord.System}
		if !c.Lune && !vus[k] {
			vus[k] = true
			systemes = append(systemes, k)
		}
	}
	out := []cible{}
	for i, k := range systemes {
		if t.dort() || !t.param.Actif(Section) {
			return out, nil
		}
		if i > 0 {
			t.pauseCourte()
		}
		sys, err := jeu.Systeme(k[0], k[1])
		if err != nil {
			return nil, fmt.Errorf("système %d:%d illisible (%w)", k[0], k[1], err)
		}
		// Corps du système, lunes d'abord.
		var dansSysteme []Corps
		for _, c := range corps {
			if c.Lune && c.Coord.Galaxy == k[0] && c.Coord.System == k[1] {
				dansSysteme = append(dansSysteme, c)
			}
		}
		for _, c := range corps {
			if !c.Lune && c.Coord.Galaxy == k[0] && c.Coord.System == k[1] {
				dansSysteme = append(dansSysteme, c)
			}
		}
		if propres {
			for _, c := range corps {
				if c.Lune || c.Coord.Galaxy != k[0] || c.Coord.System != k[1] {
					continue
				}
				ch, ok := sys.Champs[c.Coord.Position]
				if !ok || ch.Total() <= 0 || ch.Total() < minPropres || enRoute(e.Recoltes, k[0], k[1], c.Coord.Position) {
					continue
				}
				var depart []Corps
				for _, d := range dansSysteme {
					if d.Coord.Position == c.Coord.Position {
						depart = append(depart, d)
					}
				}
				out = append(out, cible{dest: ogame.Coordinate{Galaxy: k[0], System: k[1], Position: c.Coord.Position, Type: ogame.DebrisType}, champ: ch, depart: depart})
			}
		}
		if profond {
			ch := sys.Profond
			if ch.Total() > 0 && ch.Total() >= minProfond && !enRoute(e.Recoltes, k[0], k[1], PositionProfonde) {
				out = append(out, cible{dest: ogame.Coordinate{Galaxy: k[0], System: k[1], Position: PositionProfonde, Type: ogame.DebrisType}, champ: ch, profond: true, depart: dansSysteme})
			}
		}
	}
	return out, nil
}

type etat struct {
	Actif   bool   `json:"actif"`
	Message string `json:"message"`
	Envoyes int    `json:"envoyes"`
}

// Routes ajoute GET /debris/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/debris/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Envoyes: t.envoyes}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
