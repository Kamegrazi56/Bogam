package recherches

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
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

// Jeu : ce que la tâche fait dans le jeu. Seul Lancer dépense des ressources.
type Jeu interface {
	Cibles() ([]Cible, error)
	Laboratoire(c Cible) (int64, error)
	Etat(c Cible) (Etat, error)
	// Cout donne le prix (lu dans le jeu) et la durée de la prochaine amélioration de id.
	Cout(c Cible, id ogame.ID) (ogame.Resources, time.Duration, error)
	Lancer(c Cible, id ogame.ID) error
}

// JeuTransport étend Jeu avec les lectures et envois de grands transporteurs partagés avec
// Construire et Bâtiments (planètes uniquement, jamais les lunes). Implémenté par JeuOgame.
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
	margeFin     = 10 * time.Second // marge après la fin d'une recherche
	pauseCibles  = 3 * time.Second  // pause entre deux lectures de laboratoire
)

// Tache lance les recherches. Elle se lance avec Lancer.
type Tache struct {
	Suivi  passage.Suivi
	param  Parametres
	jeu    func() Jeu // nil tant que le jeu n'est pas connecté
	dort   func() bool
	local  func() time.Time
	pause  func(time.Duration)
	coord  *transport.Coordinateur
	reveil chan struct{}

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	livraison   *livraison
	intention   *transport.Intention
	etaitActif  bool

	// Lus aussi par la route /recherches/api ou mis à jour sur réveil : protégés par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	reveilRecu bool
	cible      string
	message    string
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }
func (t *Tache) direCible(c Cible, msg string) {
	t.mu.Lock()
	t.cible, t.message = c.String(), msg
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
		derniereErr: map[string]time.Time{},
	}
}

// Coordonner relie la tâche Recherches au coordinateur partagé avec Construire et Bâtiments.
func (t *Tache) Coordonner(coord *transport.Coordinateur) {
	t.coord = coord
	if coord != nil {
		coord.EnregistrerReveil(transport.SourceRecherches, t.reveillerDepuisCoord)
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

// Controler fait un tour : si le prochain contrôle est arrivé, lit l'état et lance au plus une recherche.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = time.Time{}
		t.livraison = nil
		t.intention = nil
		t.syncCoord()
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Recherches : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort ou est en pause : aucune recherche ni aucun envoi.")
		return
	}
	max := LireMaxima(t.param.Entier)
	if max.AucunMaximum() {
		t.Suivi.Depense(0, passage.Aucune)
		t.dire("Aucun niveau maximum choisi : rien à rechercher.")
		if t.livraison != nil || t.intention != nil {
			t.livraison = nil
			t.intention = nil
			t.syncCoord()
		}
		return
	}
	coord, choisie, err := ParserPlanete(t.param.Texte(Section, ClePlanete))
	if err != nil {
		t.erreur("planete", "Recherches : "+err.Error()+". La tâche ne lance rien.")
		t.dire("Réglage invalide : " + err.Error())
		if t.livraison != nil || t.intention != nil {
			t.livraison = nil
			t.intention = nil
			t.syncCoord()
		}
		return
	}
	echange := t.param.Booleen(Section, CleEchangeRessources)
	if !echange && (t.livraison != nil || t.intention != nil) {
		t.livraison = nil
		t.intention = nil
		t.syncCoord()
	}
	if t.prendreReveil() && echange && t.intention != nil {
		// Un réveil du coordinateur (priorité gagnée face à Construire ou Bâtiments) réévalue aussitôt.
		t.prochaine = time.Time{}
	}
	if echange && t.livraison != nil {
		jeu := t.jeu()
		if jeu == nil {
			t.dire("En attente de la connexion au jeu.")
			return
		}
		if jt, ok := jeu.(JeuTransport); ok {
			t.traiterLivraison(jeu, jt, max)
			return
		}
		t.livraison = nil
		t.syncCoord()
	}
	echeance = &t.prochaine
	if now := t.local(); !force && now.Before(t.prochaine) {
		return
	}
	t.Suivi.Debut()
	t.Suivi.Depense(0, passage.Inconnue)
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Recherches : liste des planètes illisible ("+err.Error()+").")
		t.dire("Liste des planètes illisible.")
		return
	}
	planetes := make([]Cible, 0, len(cibles))
	for _, c := range cibles {
		if !transport.EstLune(c.Coord) {
			planetes = append(planetes, c)
		}
	}
	if len(planetes) == 0 {
		if t.intention != nil {
			t.intention = nil
			t.syncCoord()
		}
		t.dire("Aucune planète connue pour l'instant.")
		return
	}
	c, ok, msg := t.choisir(jeu, planetes, coord, choisie)
	if !ok {
		if t.intention != nil {
			t.intention = nil
			t.syncCoord()
		}
		t.dire(msg)
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}
	if t.dort() || !t.param.Actif(Section) {
		return
	}
	if echange {
		if jt, ok := jeu.(JeuTransport); ok {
			t.passeAvecEchange(jeu, jt, c, planetes, max)
			return
		}
	}
	attente, msg := t.passe(jeu, c, max)
	t.direCible(c, msg)
	t.prochaine = t.local().Add(attente)
}

// choisir trouve la planète de travail : celle des réglages, sinon celle au plus gros laboratoire.
func (t *Tache) choisir(jeu Jeu, cibles []Cible, coord [3]int64, choisie bool) (Cible, bool, string) {
	if choisie {
		for _, c := range cibles {
			if c.cle() == coord {
				return c, true, ""
			}
		}
		t.erreur("introuvable", fmt.Sprintf("Recherches : la planète %d:%d:%d des réglages n'est pas dans votre compte.", coord[0], coord[1], coord[2]))
		return Cible{}, false, "La planète choisie n'est pas dans votre compte."
	}
	var meilleure Cible
	var niveau int64
	for i, c := range cibles {
		if i > 0 && t.pause != nil {
			t.pause(pauseCibles)
		}
		n, err := jeu.Laboratoire(c)
		if err != nil {
			t.erreur("labo"+c.String(), fmt.Sprintf("Recherches : laboratoire de %s illisible (%v).", c, err))
			return Cible{}, false, "Laboratoire illisible, nouvel essai plus tard."
		}
		if n > niveau {
			meilleure, niveau = c, n
		}
	}
	if niveau == 0 {
		return Cible{}, false, "Aucune planète n'a de laboratoire de recherche."
	}
	return meilleure, true, ""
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

// passe traite la planète de travail. Elle renvoie le délai avant le prochain contrôle et un message.
func (t *Tache) passe(jeu Jeu, c Cible, max Maxima) (time.Duration, string) {
	e, err := jeu.Etat(c)
	if err != nil {
		t.Suivi.Depense(0, passage.Inconnue)
		t.erreur("etat"+c.String(), fmt.Sprintf("Recherches : %s illisible (%v).", c, err))
		return attenteErr, "État illisible, nouvel essai dans quelques minutes."
	}
	t.depenses(c, e, max, e.Recherche)
	if e.Laboratoire == 0 {
		return t.intervalleAlea(), "Pas de laboratoire de recherche sur cette planète."
	}
	if e.Recherche != 0 {
		d := time.Duration(e.ResteRecherche)*time.Second + margeFin
		return d, fmt.Sprintf("Recherche en cours : %s.", Nom(e.Recherche))
	}
	if e.LaboEnHausse {
		d := time.Duration(e.ResteLabo)*time.Second + margeFin
		return d, "Le laboratoire est en construction : les recherches attendent."
	}
	if t.coord != nil {
		if src, ok := t.coord.RechercheReservee(""); ok {
			return attenteMin, fmt.Sprintf("Une livraison de recherche (%s) est en route : attente.", transport.NomSource(src))
		}
		if src, ok := t.coord.LaboReserve(""); ok {
			return attenteMin, fmt.Sprintf("Une livraison de laboratoire (%s) est en route : attente.", transport.NomSource(src))
		}
	}
	id, ok := Prochain(e, max)
	if !ok {
		return t.intervalleAlea(), "Rien à rechercher (niveaux maximum atteints, à 0 ou prérequis manquants)."
	}
	niv := e.Recherches[id] + 1
	cout, duree, err := jeu.Cout(c, id)
	if err != nil {
		t.erreur("cout"+c.String(), fmt.Sprintf("Recherches : coût de %s illisible (%v).", Nom(id), err))
		return attenteErr, "Coût illisible, nouvel essai dans quelques minutes."
	}
	dispo := e.Dispo
	if t.coord != nil {
		dispo = transport.Deduit(dispo, t.coord.RessourcesReservees(c.ID, ""))
	}
	t.Suivi.Prix(0, id, cout, dispo)
	if manque := manquant(cout, dispo); manque != "" {
		eLibre := e
		eLibre.Dispo = dispo
		d := t.attenteRessources(cout, eLibre)
		return d, fmt.Sprintf("Attend les ressources pour %s niveau %d (manque %s).", Nom(id), niv, manque)
	}
	if err := jeu.Lancer(c, id); err != nil {
		t.Suivi.Blocage(0, id, "Lancement refusé")
		t.erreur("lancer"+c.String(), fmt.Sprintf("Recherches : %s niveau %d refusée sur %s (%v).", Nom(id), niv, c, err))
		return t.intervalleAlea(), fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(id), niv)
	}
	t.depenses(c, e, max, id)
	log.Printf("Recherches : %s niveau %d lancée sur %s (métal %d, cristal %d, deutérium %d).",
		Nom(id), niv, c, cout.Metal, cout.Crystal, cout.Deuterium)
	if duree <= 0 {
		duree = attenteMin
	}
	return duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))), fmt.Sprintf("Recherche lancée : %s niveau %d.", Nom(id), niv)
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
// jamais moins d'une minute, jamais plus que l'intervalle réglé ; sans production, l'intervalle réglé.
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

type etat struct {
	Actif   bool   `json:"actif"`
	Message string `json:"message"`
	Cible   string `json:"cible"`
}

// Routes ajoute GET /recherches/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/recherches/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Cible: t.cible}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}

func (t *Tache) depenses(c Cible, e Etat, max Maxima, paye ogame.ID) {
	liste := passage.NiveauxRestants(c.ID, e.Recherches, max, paye, Nom)
	for i, o := range liste {
		if e.LaboEnHausse {
			liste[i].Motif = "Laboratoire en construction"
		} else if !e.requisOK(o.ID) {
			liste[i].Motif = "Prérequis manquants"
		}
	}
	t.Suivi.Objectifs(0, liste)
}
