package batiments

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
	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Booleen(section, cle string) bool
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

// JeuTransport étend Jeu avec les lectures et envois de grands transporteurs partagés avec
// Construire (planètes uniquement, jamais les lunes). Implémenté par JeuOgame.
type JeuTransport interface {
	transport.Calculs
	Stock(c Cible) (ressources ogame.Resources, cargos int64, err error)
	CapaciteGT() int64
	Attaques() (int, error)
	EmplacementsLibres() (int64, error)
	Transporter(de, vers Cible, n int64, charge ogame.Resources) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	attenteMin   = time.Minute      // jamais de contrôle plus fréquent
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	margeFin     = 10 * time.Second // marge après la fin d'une construction
	pauseCibles  = 3 * time.Second  // pause entre deux planètes
	maxMessages  = 30
)

// Tache construit les bâtiments. Elle se lance avec Lancer.
type Tache struct {
	Suivi  passage.Suivi
	param  Parametres
	jeu    func() Jeu // nil tant que le jeu n'est pas connecté
	dort   func() bool
	local  func() time.Time
	pause  func(time.Duration)
	coord  *transport.Coordinateur
	reveil chan struct{}

	// Passage normal et financement à quai partagent le suivi des livraisons.
	tourMu      sync.Mutex
	prochaine   map[ogame.CelestialID]time.Time
	derniereErr map[string]time.Time
	livraisons  map[ogame.CelestialID]*livraison
	attentes    map[ogame.CelestialID]transport.Intention
	etaitActif  bool

	// Lus aussi par la route /batiments/api ou mis à jour sur réveil : protégés par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	reveilRecu bool
	etats      map[ogame.CelestialID]string
	noms       map[ogame.CelestialID]string
	message    string
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }
func (t *Tache) direCible(c Cible, msg string) {
	t.mu.Lock()
	t.noms[c.ID], t.etats[c.ID] = c.String(), msg
	t.mu.Unlock()
}

// New crée la tâche. dort dit si le robot dort ou est en pause ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	return &Tache{
		param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep,
		reveil:      make(chan struct{}, 1),
		prochaine:   map[ogame.CelestialID]time.Time{},
		livraisons:  map[ogame.CelestialID]*livraison{},
		attentes:    map[ogame.CelestialID]transport.Intention{},
		etats:       map[ogame.CelestialID]string{},
		noms:        map[ogame.CelestialID]string{},
		derniereErr: map[string]time.Time{},
	}
}

// Coordonner relie la tâche Bâtiments au coordinateur partagé avec Construire.
func (t *Tache) Coordonner(coord *transport.Coordinateur) {
	t.coord = coord
	if coord != nil {
		coord.EnregistrerReveil(transport.SourceBatiments, t.reveillerDepuisCoord)
	}
}

func (t *Tache) reveillerDepuisCoord() {
	t.mu.Lock()
	t.reveilRecu = true
	t.mu.Unlock()
	select {
	case t.reveil <- struct{}{}:
	default:
	}
}

func (t *Tache) prendreReveil() bool {
	t.mu.Lock()
	r := t.reveilRecu
	t.reveilRecu = false
	t.mu.Unlock()
	return r
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, t.reveil, intervalle, t.controlerPassage)
}

// Controler fait un tour : traite les planètes et lunes dont le prochain contrôle est arrivé.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var prochaine time.Time
	t.tourMu.Lock()
	defer t.tourMu.Unlock()
	defer t.Suivi.Fin(&prochaine)
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = map[ogame.CelestialID]time.Time{}
		t.livraisons = map[ogame.CelestialID]*livraison{}
		t.attentes = map[ogame.CelestialID]transport.Intention{}
		t.syncCoord()
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Bâtiments : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort ou est en pause : aucune construction ni aucun envoi.")
		return
	}
	exclus, err := ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Bâtiments : "+err.Error()+". La tâche ne construit rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.Suivi.Depense(0, passage.Inconnue)
		t.dire("En attente de la connexion au jeu.")
		return
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		t.Suivi.Depense(0, passage.Inconnue)
		t.erreur("cibles", "Bâtiments : liste des planètes illisible ("+err.Error()+").")
		t.dire("Liste des planètes illisible.")
		return
	}
	if len(cibles) == 0 {
		t.Suivi.Depense(0, passage.Inconnue)
		t.dire("Aucune planète connue pour l'instant.")
		return
	}
	var ids []int64
	for _, c := range cibles {
		if !exclus[c.cle()] {
			ids = append(ids, int64(c.ID))
		}
	}
	t.Suivi.CiblesDepenses(ids)
	t.dire("Active.")
	maxP := LireMaxima(t.param.Entier, false)
	maxL := LireMaxima(t.param.Entier, true)
	// Les deux modes peuvent modifier plusieurs échéances pendant le tour.
	// Une livraison remplace le contrôle local jusqu'à son arrivée.
	defer func() {
		for _, c := range cibles {
			if exclus[c.cle()] {
				continue
			}
			date := t.prochaine[c.ID]
			if liv := t.livraisons[c.ID]; liv != nil {
				date = liv.Arrivee.Add(margeArrivee)
			}
			passage.Retenir(&prochaine, date)
		}
	}()
	if t.param.Booleen(Section, CleEchangeRessources) {
		t.controlerAvecEchange(force, jeu, cibles, exclus, maxP, maxL)
		return
	}
	if len(t.livraisons) > 0 || len(t.attentes) > 0 {
		// Même sans échanges entre planètes, suivre les vols de la Banque.
		planeteParID := map[ogame.CelestialID]Cible{}
		for _, p := range cibles {
			if !p.Lune && !exclus[p.cle()] {
				planeteParID[p.ID] = p
			}
		}
		for id, liv := range t.livraisons {
			if !liv.Escale {
				delete(t.livraisons, id)
			}
		}
		t.attentes = map[ogame.CelestialID]transport.Intention{}
		if jt, ok := jeu.(JeuTransport); ok {
			t.traiterLivraisons(jeu, jt, planeteParID, maxP)
		}
		t.syncCoord()
	}
	premier := true
	for _, c := range cibles {
		if t.livraisons[c.ID] != nil {
			continue
		}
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
		t.Suivi.Debut()
		max := maxP
		if c.Lune {
			max = maxL
		}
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

// passe traite une planète ou lune. Elle renvoie le délai avant le prochain contrôle et un message.
func (t *Tache) passe(jeu Jeu, c Cible, max Maxima) (time.Duration, string) {
	e, err := jeu.Etat(c)
	if err != nil {
		t.Suivi.Depense(int64(c.ID), passage.Inconnue)
		t.erreur("etat"+c.String(), fmt.Sprintf("Bâtiments : %s illisible (%v).", c, err))
		return attenteErr, "État illisible, nouvel essai dans quelques minutes."
	}
	t.depenses(c, e, max, e.Construction)
	if e.Construction != 0 {
		d := time.Duration(e.ResteConstruct)*time.Second + margeFin
		return d, fmt.Sprintf("Construction en cours : %s.", Nom(e.Construction))
	}
	if !c.Lune && t.coord != nil {
		if src, ok := t.coord.BatimentReserve(c.ID, ""); ok {
			return attenteMin, fmt.Sprintf("Une livraison de %s est en route vers cette planète : attente.", transport.NomSource(src))
		}
	}
	id, ok := t.prochain(e, max, c.Lune)
	if !ok {
		if e.ChampsLibres <= 0 {
			return t.intervalleAlea(), "Plus de champs libres."
		}
		return t.intervalleAlea(), "Rien à construire (niveaux maximum atteints, à 0 ou prérequis manquants)."
	}
	if !c.Lune && id == ogame.ResearchLabID && t.coord != nil {
		if src, ok := t.coord.RechercheReservee(""); ok {
			return attenteMin, fmt.Sprintf("Une livraison de recherche (%s) est en route : amélioration du laboratoire différée.", transport.NomSource(src))
		}
	}
	niv := e.niveau(id) + 1
	cout, duree, err := jeu.Cout(c, id)
	if err != nil {
		t.erreur("cout"+c.String(), fmt.Sprintf("Bâtiments : coût de %s illisible sur %s (%v).", Nom(id), c, err))
		return attenteErr, "Coût illisible, nouvel essai dans quelques minutes."
	}
	dispo := e.Dispo
	if !c.Lune && t.coord != nil {
		dispo = transport.Deduit(dispo, t.coord.RessourcesReservees(c.ID, ""))
	}
	t.Suivi.Prix(int64(c.ID), id, cout, dispo)
	if manque := manquant(cout, dispo); manque != "" {
		eLibre := e
		eLibre.Dispo = dispo
		d := t.attenteRessources(cout, eLibre)
		return d, fmt.Sprintf("Attend les ressources pour %s niveau %d (manque %s).", Nom(id), niv, manque)
	}
	if err := jeu.Construire(c, id); err != nil {
		t.Suivi.Blocage(int64(c.ID), id, "Lancement refusé")
		t.erreur("construire"+c.String(), fmt.Sprintf("Bâtiments : %s niveau %d refusé sur %s (%v).", Nom(id), niv, c, err))
		return t.intervalleAlea(), fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(id), niv)
	}
	t.depenses(c, e, max, id)
	log.Printf("Bâtiments : %s niveau %d lancé sur %s (métal %d, cristal %d, deutérium %d).",
		Nom(id), niv, c, cout.Metal, cout.Crystal, cout.Deuterium)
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

// Routes ajoute GET /batiments/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/batiments/api", func(c echo.Context) error {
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

func (t *Tache) depenses(c Cible, e Etat, max Maxima, paye ogame.ID) {
	liste := passage.NiveauxRestants(c.ID, e.Niveaux, max, paye, Nom)
	for i, o := range liste {
		switch {
		case e.ChampsLibres <= 0:
			liste[i].Motif = "Plus de champs libres"
		case !e.requisOK(o.ID):
			liste[i].Motif = "Prérequis manquants"
		case o.ID == ogame.ResearchLabID && e.RechercheEnCours:
			liste[i].Motif = "Recherche en cours"
		}
	}
	t.Suivi.Objectifs(int64(c.ID), liste)
}
