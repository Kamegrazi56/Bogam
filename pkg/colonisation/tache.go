package colonisation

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
	Texte(section, cle string) string
	Booleen(section, cle string) bool
}

// Planete est une planète du joueur. Cases vaut 0 quand le nombre de cases n'a pas pu être lu.
type Planete struct {
	ID      ogame.CelestialID
	Coord   ogame.Coordinate
	Cases   int64
	TempMax int64
}

func (p Planete) String() string {
	return fmt.Sprintf("[%d:%d:%d]", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)
}

// Vol est une colonisation en cours (vol aller).
type Vol struct {
	Dest    ogame.Coordinate
	Arrivee time.Duration // temps restant avant l'arrivée
}

// Etat : emplacements de flotte et colonisations en vol.
type Etat struct {
	Utilises, Total int64
	SlotsOccupes    int // Inclut aussi les retours de Colonize.
	Colonisations   []Vol
}

// Jeu : ce que la tâche fait dans le jeu. Seul Envoyer agit (un vaisseau part).
type Jeu interface {
	Planetes() ([]Planete, error)
	Astrophysique() (int64, error)
	Etat() (Etat, error)
	// Vaisseaux : nombre de vaisseaux de colonisation sur la planète.
	Vaisseaux(p Planete) (int64, error)
	// Univers : nombre de galaxies et de systèmes par galaxie (sans appel au jeu).
	Univers() (galaxies, systemes int64)
	// Occupees lit la vue Galaxie : positions déjà prises dans le système (lecture seule).
	Occupees(galaxie, systeme int64) (map[int64]bool, error)
	Distance(a, b ogame.Coordinate) int64
	Envoyer(p Planete, dest ogame.Coordinate) error
}

const (
	intervalle    = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr    = 5 * time.Minute  // nouvel essai après une erreur
	attenteSuite  = 2 * time.Minute  // suite de la recherche quand le budget de systèmes d'un passage est épuisé
	margeArrivee  = 30 * time.Second // marge après l'arrivée d'une colonisation
	delaiErreurs  = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	budgetSysteme = 10               // systèmes lus au plus par passage
	apresOccupee  = 12 * time.Hour   // une position vue occupée n'est pas relue avant ce délai
	apresRefus    = time.Hour        // une position refusée par le jeu n'est pas réessayée avant ce délai
	maxRefus      = 3                // refus du jeu avant d'arrêter le passage
)

// Tache envoie les colonisations. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	interdites  map[[3]int64]time.Time // positions vues occupées ou refusées, jusqu'à…
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /colonisation/api : protégé par mu (jamais tenu pendant un appel au jeu).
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
		log.Println("Colonisation : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucune colonisation pendant le sommeil.")
		return
	}
	origine, ok, err := ParserOrigine(t.param.Texte(Section, CleOrigine))
	if err != nil {
		t.erreur("origine", "Colonisation : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if !ok {
		t.dire("Choisir la planète de départ dans les réglages (G:S:P) : sans elle, rien n'est envoyé.")
		return
	}
	zones, err := ParserCibles(t.param.Texte(Section, CleCibles))
	if err != nil {
		t.erreur("cibles", "Colonisation : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if len(zones) == 0 {
		t.dire("Choisir au moins une zone de cibles dans les réglages : sans elle, rien n'est envoyé.")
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
	attente, msg := t.passe(jeu, origine, zones)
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

// attenteArrivee : délai avant la première arrivée d'une colonisation en vol (une minute au moins).
func attenteArrivee(vols []Vol) (time.Duration, bool) {
	if len(vols) == 0 {
		return 0, false
	}
	m := vols[0].Arrivee
	for _, v := range vols {
		if v.Arrivee < m {
			m = v.Arrivee
		}
	}
	m += margeArrivee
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

// convient dit si une planète compte dans le maximum d'une zone : assez de cases et température
// acceptable (comme CountPlanetsInRange de TBot). Une planète dont les cases n'ont pas pu être
// lues est comptée (mieux vaut ne pas envoyer que coloniser en trop).
func (t *Tache) convient(p Planete) bool {
	if p.Cases <= 0 {
		return true
	}
	return p.Cases >= int64(t.param.Entier(Section, CleCasesMin)) &&
		p.TempMax >= int64(t.param.Entier(Section, CleTempMin)) &&
		p.TempMax <= int64(t.param.Entier(Section, CleTempMax))
}

type candidat struct {
	coord ogame.Coordinate
	zone  int
}

func (c candidat) cle() [3]int64 { return [3]int64{c.coord.Galaxy, c.coord.System, c.coord.Position} }

// quotas donne, pour chaque zone, combien de planètes il reste à y avoir (0 = zone pleine).
func (t *Tache) quotas(zones []Zone, planetes []Planete, vols []Vol) []int64 {
	q := make([]int64, len(zones))
	for i, z := range zones {
		n := int64(0)
		for _, p := range planetes {
			if z.Contient(p.Coord) && t.convient(p) {
				n++
			}
		}
		for _, v := range vols {
			if z.Contient(v.Dest) {
				n++
			}
		}
		if n < z.Max {
			q[i] = z.Max - n
		}
	}
	return q
}

// candidats liste les positions des zones que l'Astrophysique permet, hors planètes déjà à soi,
// colonisations en vol et positions mémorisées occupées ou refusées. Ordre : au hasard si
// « position aléatoire », sinon du plus proche au plus lointain de la planète de départ.
func (t *Tache) candidats(jeu Jeu, dep Planete, zones []Zone, quotas []int64, planetes []Planete, vols []Vol, astro int64) []candidat {
	galaxies, systemes := jeu.Univers()
	deja := map[[3]int64]bool{}
	for _, p := range planetes {
		deja[[3]int64{p.Coord.Galaxy, p.Coord.System, p.Coord.Position}] = true
	}
	for _, v := range vols {
		deja[[3]int64{v.Dest.Galaxy, v.Dest.System, v.Dest.Position}] = true
	}
	out := []candidat{}
	vu := map[[3]int64]bool{}
	for i, z := range zones {
		if quotas[i] <= 0 || (galaxies > 0 && z.Galaxie > galaxies) {
			continue
		}
		fin := z.SysFin
		if systemes > 0 && fin > systemes {
			fin = systemes
		}
		for s := z.SysDebut; s <= fin; s++ {
			for p := z.PosDebut; p <= z.PosFin; p++ {
				c := candidat{coord: ogame.Coordinate{Galaxy: z.Galaxie, System: s, Position: p, Type: ogame.PlanetType}, zone: i}
				cle := c.cle()
				if vu[cle] || deja[cle] || !PositionPermise(p, astro) {
					continue
				}
				if until, ok := t.interdites[cle]; ok {
					if t.local().Before(until) {
						continue
					}
					delete(t.interdites, cle)
				}
				vu[cle] = true
				out = append(out, c)
			}
		}
	}
	if t.param.Booleen(Section, CleAleatoire) {
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}
	dist := make(map[[3]int64]int64, len(out))
	for _, c := range out {
		dist[c.cle()] = jeu.Distance(dep.Coord, c.coord)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].cle(), out[j].cle()
		if dist[a] != dist[b] {
			return dist[a] < dist[b]
		}
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	})
	return out
}

// choisir lit la vue Galaxie (dans la limite du budget) et garde au plus n positions libres,
// sans dépasser le quota de chaque zone. reste dit s'il reste des systèmes à lire.
func (t *Tache) choisir(jeu Jeu, cands []candidat, quotas []int64, n int) (choisis []candidat, reste bool, err error) {
	lus := map[[2]int64]map[int64]bool{}
	for _, c := range cands {
		if len(choisis) >= n {
			break
		}
		if quotas[c.zone] <= 0 {
			continue
		}
		k := [2]int64{c.coord.Galaxy, c.coord.System}
		occ, connu := lus[k]
		if !connu {
			if len(lus) >= budgetSysteme {
				reste = true
				continue
			}
			if t.dort() || !t.param.Actif(Section) {
				return choisis, true, nil
			}
			if len(lus) > 0 {
				t.pauseCourte()
			}
			occ, err = jeu.Occupees(c.coord.Galaxy, c.coord.System)
			if err != nil {
				return choisis, reste, fmt.Errorf("système %d:%d illisible (%w)", c.coord.Galaxy, c.coord.System, err)
			}
			lus[k] = occ
		}
		if occ[c.coord.Position] {
			t.interdites[c.cle()] = t.local().Add(apresOccupee)
			continue
		}
		quotas[c.zone]--
		choisis = append(choisis, c)
	}
	return choisis, reste, nil
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, origine ogame.Coordinate, zones []Zone) (time.Duration, string) {
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Colonisation : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	var dep *Planete
	for i := range planetes {
		c := planetes[i].Coord
		if c.Galaxy == origine.Galaxy && c.System == origine.System && c.Position == origine.Position {
			dep = &planetes[i]
			break
		}
	}
	if dep == nil {
		t.erreur("origine-inconnue", fmt.Sprintf("Colonisation : la planète de départ [%d:%d:%d] n'est pas une de vos planètes. La tâche n'envoie rien.",
			origine.Galaxy, origine.System, origine.Position))
		return attenteErr, "La planète de départ n'est pas une de vos planètes."
	}
	astro, err := jeu.Astrophysique()
	if err != nil {
		t.erreur("astro", "Colonisation : niveau d'Astrophysique illisible ("+err.Error()+").")
		return attenteErr, "Astrophysique illisible, nouvel essai dans quelques minutes."
	}
	e, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Colonisation : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	max, actuelles, libres := MaxPlanetes(astro), int64(len(planetes)), int64(t.param.Entier(Section, ClePlanetesLibres))
	enVol := int64(len(e.Colonisations))
	besoin := max - actuelles - libres - enVol
	if besoin <= 0 {
		if enVol > 0 {
			if d, ok := attenteArrivee(e.Colonisations); ok {
				return d, fmt.Sprintf("%d colonisation(s) en vol (planètes %d/%d) : reprise à la première arrivée.", enVol, actuelles, max)
			}
		}
		return t.intervalleAlea(), fmt.Sprintf("Aucune nouvelle planète nécessaire (planètes %d/%d, %d à laisser libre).", actuelles, max, libres)
	}
	places := e.Total - e.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))
	places = slots.Disponibles(places, t.param.Entier("slots", Section), e.SlotsOccupes)
	if places <= 0 {
		return t.intervalleAlea(), "Pas d'emplacement de flotte libre (en gardant ceux à laisser libres)."
	}
	navires, err := jeu.Vaisseaux(*dep)
	if err != nil {
		t.erreur("vaisseaux", "Colonisation : vaisseaux de "+dep.String()+" illisibles ("+err.Error()+").")
		return attenteErr, "Vaisseaux illisibles, nouvel essai dans quelques minutes."
	}
	if navires <= 0 {
		t.erreur("sans-vaisseau", fmt.Sprintf("Colonisation : une planète de plus est possible mais %s n'a aucun vaisseau de colonisation (le robot n'en construit pas).", dep))
		return t.intervalleAlea(), "Une planète de plus est possible, mais la planète de départ n'a aucun vaisseau de colonisation (le robot n'en construit pas)."
	}
	n := besoin
	if navires < n {
		n = navires
	}
	if places < n {
		n = places
	}
	quotas := t.quotas(zones, planetes, e.Colonisations)
	cands := t.candidats(jeu, *dep, zones, quotas, planetes, e.Colonisations, astro)
	if len(cands) == 0 {
		return t.intervalleAlea(), "Aucune position à viser : zones pleines, positions interdites par l'Astrophysique, déjà prises ou déjà visées."
	}
	choisis, reste, err := t.choisir(jeu, cands, quotas, int(n))
	if err != nil {
		t.erreur("galaxie", "Colonisation : "+err.Error()+".")
		return attenteErr, "Vue Galaxie illisible, nouvel essai dans quelques minutes."
	}
	envoyes, refus := 0, 0
	for _, c := range choisis {
		if t.dort() || !t.param.Actif(Section) {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if envoyes+refus > 0 {
			t.pauseCourte()
		}
		if err := jeu.Envoyer(*dep, c.coord); err != nil {
			refus++
			t.interdites[c.cle()] = t.local().Add(apresRefus)
			t.erreur(fmt.Sprintf("envoi%v", c.cle()), fmt.Sprintf("Colonisation : envoi vers [%d:%d:%d] refusé depuis %s (%v).",
				c.coord.Galaxy, c.coord.System, c.coord.Position, dep, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		envoyes++
		t.interdites[c.cle()] = t.local().Add(apresOccupee)
		log.Printf("Colonisation : vaisseau de colonisation envoyé vers [%d:%d:%d] depuis %s.", c.coord.Galaxy, c.coord.System, c.coord.Position, dep)
	}
	t.mu.Lock()
	t.envoyes += envoyes
	t.mu.Unlock()
	msg := fmt.Sprintf("%d colonisation(s) envoyée(s) à ce passage.", envoyes)
	if refus > 0 {
		msg += fmt.Sprintf(" %d refusée(s) par le jeu.", refus)
	}
	if refus >= maxRefus {
		return t.intervalleAlea(), msg + " Trop de refus, arrêt jusqu'au prochain contrôle."
	}
	if envoyes > 0 {
		if e2, err := jeu.Etat(); err == nil {
			if d, ok := attenteArrivee(e2.Colonisations); ok {
				return d, msg + " Reprise à la première arrivée."
			}
		}
		return t.intervalleAlea(), msg
	}
	if reste {
		return attenteSuite, msg + " Recherche d'une position libre en cours."
	}
	return t.intervalleAlea(), msg + " Aucune position libre pour l'instant."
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

// Routes ajoute GET /colonisation/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/colonisation/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Envoyes: t.envoyes}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
