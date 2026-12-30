package ferraillage

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"strconv"
	"strings"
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
	Booleen(section, cle string) bool
}

// Planete est une planète du joueur.
type Planete struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (p Planete) String() string {
	return fmt.Sprintf("Planète [%d:%d:%d]", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)
}

func (p Planete) cle() [3]int64 { return [3]int64{p.Coord.Galaxy, p.Coord.System, p.Coord.Position} }

// Jeu : ce que la tâche fait dans le jeu. Seul Ferrailler agit.
type Jeu interface {
	Planetes() ([]Planete, error)
	// Vaisseaux : vaisseaux présents sur la planète (lecture seule).
	Vaisseaux(p Planete) (map[ogame.ID]int64, error)
	// Ferrailler met le plan à la ferraille (définitif) et renvoie les quantités restantes.
	Ferrailler(p Planete, plan map[ogame.ID]int64) (map[ogame.ID]int64, error)
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
)

// Tache ferraille les vaisseaux en trop. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Un seul passage à la fois, y compris au moment du coucher.
	passageMu   sync.Mutex
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool
	suspendu    string // raison de la suspension ; vide = pas suspendu
	signature   string // réglages au moment de la suspension : la tâche reprend quand ils changent

	// Lu aussi par la route /ferraillage/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	message    string
	ferrailles int64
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
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

// signatureReglages résume les réglages qui décident de ce qui est ferraillé.
func (t *Tache) signatureReglages() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%v|%s", t.param.Booleen(Section, CleToutes), t.param.Texte(Section, CleParPlanete))
	for _, v := range Vaisseaux {
		b.WriteString("|" + t.param.Texte(Section, CleGarder(v.ID)))
	}
	return b.String()
}

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Tache) Controler() { t.controlerPassage(false) }

// AvantSommeil avance le contrôle sans contourner la pause ni les règles de sécurité.
func (t *Tache) AvantSommeil() { t.controlerPassage(true) }

func (t *Tache) controlerPassage(force bool) {
	t.passageMu.Lock()
	defer t.passageMu.Unlock()

	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.param.Actif(Section) {
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Ferraillage : tâche allumée.")
	}
	if t.suspendu != "" {
		if t.signatureReglages() == t.signature {
			t.dire("SUSPENDU : " + t.suspendu + " Rien n'est plus ferraillé tant que les réglages ne changent pas.")
			return
		}
		log.Println("Ferraillage : réglages changés, la tâche reprend.")
		t.suspendu, t.signature = "", ""
		t.prochaine = time.Time{}
	}
	if t.dort() {
		t.dire("Le robot dort : rien n'est ferraillé pendant le sommeil.")
		return
	}
	regles, err := t.regles()
	if err != nil {
		t.erreur("reglages", "Ferraillage : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if !regles.aQuelqueChose() {
		if regles.Toutes {
			t.dire("Rien à faire : mode « toutes les planètes » sans aucun nombre à garder dans les cases communes.")
		} else {
			t.dire("Rien à faire : choisir au moins une planète et un nombre de vaisseaux à garder dans les réglages.")
		}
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
	attente, msg := t.passe(jeu, regles)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

// Regles dit ce qui doit rester sur chaque planète.
type Regles struct {
	Toutes     bool                            // oui : Commun vaut pour toutes les planètes du compte
	Commun     map[ogame.ID]int64              // cases communes (mode « toutes les planètes »)
	ParPlanete map[[3]int64]map[ogame.ID]int64 // cases de chaque planète choisie (mode « planète par planète »)
}

// pour donne les nombres à garder sur une planète ; ok=false si la planète n'est pas concernée.
func (r Regles) pour(p Planete) (map[ogame.ID]int64, bool) {
	if r.Toutes {
		return r.Commun, true
	}
	g, ok := r.ParPlanete[p.cle()]
	return g, ok
}

func (r Regles) aQuelqueChose() bool {
	if r.Toutes {
		return len(r.Commun) > 0
	}
	for _, g := range r.ParPlanete {
		if len(g) > 0 {
			return true
		}
	}
	return false
}

func (t *Tache) regles() (Regles, error) {
	r := Regles{Toutes: t.param.Booleen(Section, CleToutes)}
	var err error
	if r.Toutes {
		r.Commun, err = ParserGarder(func(cle string) string { return t.param.Texte(Section, cle) })
	} else {
		r.ParPlanete, err = ParserParPlanete(t.param.Texte(Section, CleParPlanete))
	}
	return r, err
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

func (t *Tache) suspendre(raison string) {
	t.suspendu, t.signature = raison, t.signatureReglages()
	log.Printf("Ferraillage : SUSPENDU : %s Rien ne sera plus ferraillé tant que les réglages ne changent pas.", raison)
}

func detail(plan map[ogame.ID]int64) string {
	ids := make([]ogame.ID, 0, len(plan))
	for id := range plan {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(plan[id], 10)+" "+nomVaisseau(id))
	}
	return strings.Join(parts, ", ")
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, regles Regles) (time.Duration, string) {
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes-jeu", "Ferraillage : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	connues := map[[3]int64]bool{}
	for _, p := range planetes {
		connues[p.cle()] = true
	}
	for c := range regles.ParPlanete {
		if !connues[c] {
			t.erreur(fmt.Sprintf("inconnue%v", c), fmt.Sprintf("Ferraillage : [%d:%d:%d] n'est pas une planète du compte : ignorée.", c[0], c[1], c[2]))
		}
	}
	var (
		total, refus int64
		visitees     int
		lignes       []string
	)
	for _, p := range planetes {
		garder, concernee := regles.pour(p)
		if !concernee || len(garder) == 0 {
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if visitees > 0 {
			t.pauseCourte()
		}
		visitees++
		presents, err := jeu.Vaisseaux(p)
		if err != nil {
			t.erreur("lecture"+p.String(), "Ferraillage : "+p.String()+" illisible ("+err.Error()+").")
			continue
		}
		plan := APlan(presents, garder)
		if len(plan) == 0 {
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		restants, err := jeu.Ferrailler(p, plan)
		if err != nil {
			refus++
			t.erreur("ferrailler"+p.String(), fmt.Sprintf("Ferraillage : %s : rien n'a été ferraillé ou résultat inconnu (%v).", p, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		var n int64
		for _, v := range plan {
			n += v
		}
		total += n
		log.Printf("Ferraillage : %s : %d vaisseau(x) ferraillé(s) (%s).", p, n, detail(plan))
		lignes = append(lignes, fmt.Sprintf("%s : %s", p, detail(plan)))
		if trop := TropPris(restants, garder, plan); len(trop) > 0 {
			t.suspendre(fmt.Sprintf("%s : il reste moins que le nombre à garder pour %s.", p, strings.Join(trop, ", ")))
			break
		}
	}
	t.mu.Lock()
	t.ferrailles += total
	t.mu.Unlock()
	if t.suspendu != "" {
		return attenteErr, "SUSPENDU : " + t.suspendu
	}
	msg := fmt.Sprintf("%d vaisseau(x) ferraillé(s) à ce passage.", total)
	if len(lignes) > 0 {
		msg += " " + strings.Join(lignes, " ; ") + "."
	}
	if refus > 0 {
		msg += fmt.Sprintf(" %d échec(s) : voir le journal.", refus)
	}
	if refus >= maxRefus {
		msg += " Trop d'échecs, arrêt jusqu'au prochain contrôle."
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
	Ferrailles int64  `json:"ferrailles"`
}

// Routes ajoute GET /ferraillage/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/ferraillage/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etatJSON{Actif: t.param.Actif(Section), Message: t.message, Ferrailles: t.ferrailles}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
