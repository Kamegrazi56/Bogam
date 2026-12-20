package defense

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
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

func memeCible(a, b ogame.Coordinate) bool {
	return a.Galaxy == b.Galaxy && a.System == b.System && a.Position == b.Position && a.Type == b.Type
}

// Inventaire est ce que le jeu dit d'une planète ou d'une lune à l'instant du repli.
type Inventaire struct {
	Vaisseaux  ogame.ShipsInfos // vaisseaux qui peuvent voler (ni satellites ni collecteurs)
	Capacite   int64            // capacité de chargement de ces vaisseaux
	Ressources ogame.Resources
}

// Jeu : ce que la tâche fait dans le jeu. Seul Replier agit (une flotte part).
type Jeu interface {
	// Attaques lit la liste des événements : flottes hostiles en route (lecture seule).
	Attaques() ([]ogame.AttackEvent, error)
	// Cibles liste les planètes et lunes connues du robot (sans appel au jeu).
	Cibles() ([]Cible, error)
	// Inventaire lit les vaisseaux et ressources d'une planète ou lune (lecture seule).
	Inventaire(c Cible) (Inventaire, error)
	// Carburant : deutérium consommé par ce vol à 100 % (aucune action dans le jeu).
	Carburant(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos) int64
	// Emplacements : emplacements de flotte utilisés et total (lecture seule).
	Emplacements() (utilises, total int64, err error)
	// Replier envoie la flotte « Stationner » vers dest, avec la charge donnée.
	Replier(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos, charge ogame.Resources) error
}

const (
	intervalle    = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr    = time.Minute      // nouvel essai après une erreur (une attaque ne attend pas)
	delaiErreurs  = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxEssais     = 3                // essais de repli par attaque avant d'abandonner
	oubliApresFin = 10 * time.Minute // une attaque est oubliée ce délai après son arrivée
)

// action décidée pour une attaque la première fois qu'on la voit.
type action int

const (
	ignoree action = iota // liste blanche ou sondes : rien à faire
	alerte                // alerte seulement (espionnage, missiles)
	repli                 // alerte puis mise à l'abri de la flotte
)

type vue struct {
	action action
	oubli  time.Time // moment où l'on peut oublier cette attaque
	essais int
	fini   bool // repli fait, abandonné ou sans objet
}

// Tache surveille les attaques. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time

	// surAlerte (facultatif) reçoit le texte de chaque attaque ou espionnage non ignoré, au moment où
	// il est vu pour la première fois. À brancher avec SurAlerte avant Lancer.
	surAlerte func(string)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	vues        map[string]*vue
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /defense/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu       sync.Mutex
	message  string
	alerte   string
	attaques int
	replis   int
}

// SurAlerte branche une fonction appelée avec le texte de chaque alerte (attaque, espionnage ou
// missiles non ignorés). Elle doit rendre la main vite. À appeler avant Lancer.
func (t *Tache) SurAlerte(f func(string)) { t.surAlerte = f }

// Resume donne l'état de la tâche (lecture seule) : allumée ou non, dernier message, alerte en cours,
// nombre d'attaques vues et de replis faits depuis le démarrage.
func (t *Tache) Resume() (actif bool, message, alerte string, attaques, replis int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.param.Actif(Section), t.message, t.alerte, t.attaques, t.replis
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	t := &Tache{param: param, jeu: jeu, dort: dort, local: time.Now}
	t.remettreAZero()
	return t
}

func (t *Tache) remettreAZero() {
	t.prochaine = time.Time{}
	t.vues = map[string]*vue{}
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
		log.Println("Défense : tâche allumée.")
	}
	if t.dort() && !t.param.Booleen(Section, CleSommeil) {
		t.dire("Le robot dort : aucune surveillance pendant le sommeil (réglage).")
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

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

func cleAttaque(a ogame.AttackEvent) string {
	return fmt.Sprintf("%d/%d:%d:%d:%d/%d", a.ID, a.Destination.Galaxy, a.Destination.System, a.Destination.Position, a.Destination.Type, a.ArrivalTime.Unix())
}

func duree(secondes int64) string {
	if secondes < 0 {
		secondes = 0
	}
	return (time.Duration(secondes) * time.Second).String()
}

func attaquant(a ogame.AttackEvent) string {
	if a.AttackerName == "" {
		return fmt.Sprintf("joueur inconnu (n° %d)", a.AttackerID)
	}
	return fmt.Sprintf("%s (n° %d)", a.AttackerName, a.AttackerID)
}

func nomMission(a ogame.AttackEvent) string {
	switch a.MissionType {
	case ogame.Spy:
		return "espionnage"
	case ogame.MissileAttack:
		return "missiles interplanétaires"
	case ogame.Destroy:
		return "destruction de lune"
	case ogame.GroupedAttack:
		return "attaque groupée"
	}
	return "attaque"
}

// classer décide quoi faire d'une attaque vue pour la première fois.
func (t *Tache) classer(a ogame.AttackEvent, blanche map[int64]bool) (action, string) {
	if blanche[a.AttackerID] {
		return ignoree, "attaquant dans la liste blanche"
	}
	if t.param.Booleen(Section, CleSondes) && (a.MissionType == ogame.Spy || (a.MissionType != ogame.MissileAttack && QueDesSondes(a.Ships))) {
		return ignoree, "seulement des sondes d'espionnage"
	}
	if a.MissionType == ogame.Spy || a.MissionType == ogame.MissileAttack {
		return alerte, ""
	}
	return repli, ""
}

// annoncer écrit l'alerte (ou la note d'une attaque ignorée) dans le journal.
func (t *Tache) annoncer(a ogame.AttackEvent, act action, raison string) {
	cible := fmt.Sprintf("[%d:%d:%d]", a.Destination.Galaxy, a.Destination.System, a.Destination.Position)
	if a.Destination.Type == ogame.MoonType {
		cible = "lune " + cible
	}
	if act == ignoree {
		log.Printf("Défense : %s de %s vers %s ignoré (%s).", nomMission(a), attaquant(a), cible, raison)
		return
	}
	prefixe := "Défense : "
	if t.param.Booleen(Section, CleAlarme) {
		prefixe = "Défense : ALERTE !!! "
	}
	msg := fmt.Sprintf("%s%s de %s vers %s, arrivée dans %s.", prefixe, nomMission(a), attaquant(a), cible, duree(a.ArriveIn))
	if a.Ships != nil {
		msg += " Flotte : " + a.Ships.String()
	}
	log.Println(msg)
	if t.surAlerte != nil {
		t.surAlerte(fmt.Sprintf("%s de %s vers %s, arrivée dans %s.", nomMission(a), attaquant(a), cible, duree(a.ArriveIn)))
	}
	if t.param.Booleen(Section, CleAlarme) {
		t.mu.Lock()
		t.alerte = fmt.Sprintf("%s de %s vers %s, arrivée dans %s (vu à %s).", nomMission(a), attaquant(a), cible, duree(a.ArriveIn), t.local().Format("15:04:05"))
		t.mu.Unlock()
	}
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu) (time.Duration, string) {
	attaques, err := jeu.Attaques()
	if err != nil {
		t.erreur("attaques", "Défense : liste des attaques illisible ("+err.Error()+").")
		return attenteErr, "Liste des attaques illisible, nouvel essai dans une minute."
	}
	now := t.local()
	for k, v := range t.vues {
		if now.After(v.oubli) {
			delete(t.vues, k)
		}
	}
	blanche, ignores := ParserListeBlanche(t.param.Texte(Section, CleListeBlanche))
	for _, m := range ignores {
		t.erreur("blanche-"+m, fmt.Sprintf("Défense : %q n'est pas un numéro de joueur, écarté de la liste blanche.", m))
	}

	// 1. Classer les nouvelles attaques et les annoncer.
	enCours := []ogame.AttackEvent{} // attaques qui demandent une réaction
	for _, a := range attaques {
		k := cleAttaque(a)
		v, connue := t.vues[k]
		if !connue {
			act, raison := t.classer(a, blanche)
			v = &vue{action: act, oubli: now.Add(time.Duration(a.ArriveIn)*time.Second + oubliApresFin)}
			t.vues[k] = v
			t.annoncer(a, act, raison)
			if act != ignoree {
				t.mu.Lock()
				t.attaques++
				t.mu.Unlock()
			}
		}
		if v.action != ignoree {
			enCours = append(enCours, a)
		}
	}
	if len(enCours) == 0 {
		t.mu.Lock()
		t.alerte = ""
		t.mu.Unlock()
		return t.intervalleAlea(), "Aucune attaque en route : tout est calme."
	}

	// 2. Mettre à l'abri la flotte des planètes et lunes visées par une vraie attaque.
	reussis, echecs, reessai := t.replier(jeu, attaques, enCours)
	msg := fmt.Sprintf("%d attaque(s) en route.", len(enCours))
	if reussis > 0 {
		msg += fmt.Sprintf(" %d flotte(s) mise(s) à l'abri.", reussis)
	}
	if echecs > 0 {
		msg += fmt.Sprintf(" %d mise(s) à l'abri impossible(s), voir le journal.", echecs)
	}
	if reessai {
		return attenteErr, msg + " Nouvel essai dans une minute."
	}
	return t.intervalleAlea(), msg
}

// replier fait le repli des planètes et lunes visées. Elle renvoie le nombre de replis réussis, le
// nombre d'abandons et si un nouvel essai est à prévoir.
func (t *Tache) replier(jeu Jeu, toutes, enCours []ogame.AttackEvent) (reussis, echecs int, reessai bool) {
	dest, ok, err := ParserDestination(t.param.Texte(Section, CleDestination))
	if err != nil {
		t.erreur("destination", "Défense : "+err.Error()+". Aucune flotte ne sera mise à l'abri.")
		return
	}
	if !ok {
		return // pas de destination choisie : alerte seulement
	}
	// Une attaque par cible, la plus proche d'abord (elle arrive la première).
	type visee struct {
		coord   ogame.Coordinate
		attaque ogame.AttackEvent
		cles    []string
	}
	visees := []*visee{}
	for _, a := range enCours {
		k := cleAttaque(a)
		v := t.vues[k]
		if v == nil || v.action != repli || v.fini {
			continue
		}
		var cible *visee
		for _, x := range visees {
			if memeCible(x.coord, a.Destination) {
				cible = x
				break
			}
		}
		if cible == nil {
			cible = &visee{coord: a.Destination, attaque: a}
			visees = append(visees, cible)
		} else if a.ArriveIn < cible.attaque.ArriveIn {
			cible.attaque = a
		}
		cible.cles = append(cible.cles, k)
	}
	if len(visees) == 0 {
		return
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Défense : planètes illisibles ("+err.Error()+").")
		return 0, 0, true
	}
	var cibleDest *Cible
	for i := range cibles {
		if memeCible(cibles[i].Coord, dest) {
			cibleDest = &cibles[i]
		}
	}
	for _, x := range visees {
		fin := func(ok bool) {
			for _, k := range x.cles {
				t.vues[k].fini = true
			}
			if ok {
				reussis++
			} else {
				echecs++
			}
		}
		if t.dort() && !t.param.Booleen(Section, CleSommeil) {
			return
		}
		var c *Cible
		for i := range cibles {
			if memeCible(cibles[i].Coord, x.coord) {
				c = &cibles[i]
			}
		}
		if c == nil {
			t.erreur("inconnue"+fmt.Sprint(x.coord), fmt.Sprintf("Défense : la cible attaquée [%d:%d:%d] n'est pas une de vos planètes ou lunes connues : rien à mettre à l'abri.", x.coord.Galaxy, x.coord.System, x.coord.Position))
			fin(false)
			continue
		}
		if x.attaque.ArriveIn <= 0 {
			log.Printf("Défense : l'attaque sur %s est déjà arrivée : rien à mettre à l'abri.", c)
			fin(false)
			continue
		}
		if cibleDest == nil {
			t.erreur("destination-inconnue", fmt.Sprintf("Défense : la destination de repli [%d:%d:%d] n'est pas une de vos planètes ou lunes connues. Aucune flotte n'est envoyée.", dest.Galaxy, dest.System, dest.Position))
			fin(false)
			continue
		}
		if memeCible(c.Coord, dest) {
			t.erreur("destination-visee", fmt.Sprintf("Défense : %s est la destination de repli : on ne peut pas y mettre la flotte à l'abri.", c))
			fin(false)
			continue
		}
		destAttaquee := false
		for _, a := range toutes {
			if memeCible(a.Destination, dest) && t.vues[cleAttaque(a)] != nil && t.vues[cleAttaque(a)].action != ignoree {
				destAttaquee = true
			}
		}
		if destAttaquee {
			t.erreur("destination-attaquee", fmt.Sprintf("Défense : la destination de repli %s est aussi attaquée : la flotte de %s n'y est pas envoyée.", cibleDest, c))
			fin(false)
			continue
		}
		ok, retry := t.mettreALAbri(jeu, *c, dest)
		if ok {
			fin(true)
			continue
		}
		for _, k := range x.cles {
			t.vues[k].essais++
		}
		if retry && t.vues[x.cles[0]].essais < maxEssais {
			reessai = true
			continue
		}
		fin(false)
	}
	return
}

// mettreALAbri envoie la flotte de c vers dest. retry dit si un nouvel essai a un sens.
func (t *Tache) mettreALAbri(jeu Jeu, c Cible, dest ogame.Coordinate) (ok, retry bool) {
	inv, err := jeu.Inventaire(c)
	if err != nil {
		t.erreur("inventaire"+c.String(), "Défense : vaisseaux de "+c.String()+" illisibles ("+err.Error()+").")
		return false, true
	}
	if !inv.Vaisseaux.HasShips() {
		log.Printf("Défense : %s n'a aucun vaisseau capable de voler : rien à mettre à l'abri.", c)
		return true, false
	}
	utilises, total, err := jeu.Emplacements()
	if err != nil {
		t.erreur("emplacements", "Défense : emplacements de flotte illisibles ("+err.Error()+").")
		return false, true
	}
	if utilises >= total {
		t.erreur("emplacements-pleins", fmt.Sprintf("Défense : aucun emplacement de flotte libre (%d/%d) : la flotte de %s ne peut pas partir.", utilises, total, c))
		return false, true
	}
	carburant := jeu.Carburant(c, dest, inv.Vaisseaux)
	if inv.Ressources.Deuterium < carburant {
		t.erreur("carburant"+c.String(), fmt.Sprintf("Défense : pas assez de deutérium sur %s pour le vol de repli (%d nécessaires, %d présents).", c, carburant, inv.Ressources.Deuterium))
		return false, false
	}
	charge := ogame.Resources{}
	if t.param.Booleen(Section, CleRessources) {
		charge = chargement(inv, carburant)
	}
	err = jeu.Replier(c, dest, inv.Vaisseaux, charge)
	if err != nil && charge.Total() > 0 {
		// Les vaisseaux comptent plus que le chargement : nouvel essai sans ressources.
		log.Printf("Défense : repli de %s avec ressources refusé (%v), nouvel essai sans ressources.", c, err)
		charge = ogame.Resources{}
		err = jeu.Replier(c, dest, inv.Vaisseaux, charge)
	}
	if err != nil {
		t.erreur("repli"+c.String(), fmt.Sprintf("Défense : repli de %s vers [%d:%d:%d] refusé (%v).", c, dest.Galaxy, dest.System, dest.Position, err))
		return false, true
	}
	t.mu.Lock()
	t.replis++
	t.mu.Unlock()
	log.Printf("Défense : flotte de %s (%s) mise à l'abri vers [%d:%d:%d]%s.", c, inv.Vaisseaux.String(), dest.Galaxy, dest.System, dest.Position, texteCharge(charge))
	return true, false
}

func texteCharge(r ogame.Resources) string {
	if r.Total() == 0 {
		return ", sans ressources"
	}
	return fmt.Sprintf(", avec %d métal, %d cristal, %d deutérium", r.Metal, r.Crystal, r.Deuterium)
}

// chargement répartit la capacité de la flotte : le carburant est pris sur le deutérium, puis
// deutérium, cristal et métal dans cet ordre, sans dépasser la capacité ni ce qui est présent.
func chargement(inv Inventaire, carburant int64) ogame.Resources {
	place := inv.Capacite - carburant
	if place <= 0 {
		return ogame.Resources{}
	}
	prendre := func(dispo int64) int64 {
		if dispo < 0 {
			dispo = 0
		}
		if dispo > place {
			dispo = place
		}
		place -= dispo
		return dispo
	}
	var r ogame.Resources
	r.Deuterium = prendre(inv.Ressources.Deuterium - carburant)
	r.Crystal = prendre(inv.Ressources.Crystal)
	r.Metal = prendre(inv.Ressources.Metal)
	return r
}

type etat struct {
	Actif    bool   `json:"actif"`
	Message  string `json:"message"`
	Alerte   string `json:"alerte"`
	Attaques int    `json:"attaques"`
	Replis   int    `json:"replis"`
}

// Routes ajoute GET /defense/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/defense/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Alerte: t.alerte, Attaques: t.attaques, Replis: t.replis}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
