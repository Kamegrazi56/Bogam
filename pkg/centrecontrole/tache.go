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

// Jeu : ce que la tâche fait dans le jeu. Les échanges passent par jeuTransport.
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
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	coord      *transport.Coordinateur
	tourMu     sync.Mutex
	livraisons map[ogame.CelestialID]livraison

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
		livraisons: map[ogame.CelestialID]livraison{},
		prochaine:  map[ogame.CelestialID]time.Time{},
		etats:      map[ogame.CelestialID]string{},
		noms:       map[ogame.CelestialID]string{}, derniereErr: map[string]time.Time{},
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
	var prochaine time.Time
	defer t.Suivi.Fin(&prochaine)
	t.tourMu.Lock()
	defer t.tourMu.Unlock()
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.libererArrivees()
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
		t.Suivi.CiblesDepenses(nil)
		t.libererArrivees()
		t.dire("Tous les niveaux maximum sont à 0 : rien à lancer.")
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
		t.erreur("cibles", "Centre de contrôle : liste des planètes illisible ("+err.Error()+").")
		t.dire("Liste des planètes illisible.")
		return
	}
	if len(cibles) == 0 {
		t.Suivi.Depense(0, passage.Inconnue)
		t.dire("Aucune planète connue pour l'instant.")
		return
	}
	for id := range t.livraisons {
		presente := false
		for _, p := range cibles {
			if p.ID == id {
				presente = true
				break
			}
		}
		if !presente {
			t.liberer(id)
		}
	}
	var ids []int64
	for _, c := range cibles {
		if !exclus[c.cle()] {
			ids = append(ids, int64(c.ID))
		}
	}
	t.Suivi.CiblesDepenses(ids)
	t.dire("Active.")
	max := LireMaxima(t.param.Entier)
	tour := &tourEchange{cibles: cibles, exclus: exclus}
	premier := true
	for _, c := range cibles {
		if exclus[c.cle()] {
			t.liberer(c.ID)
			t.direCible(c, "Exclue dans les réglages.")
			continue
		}
		if liv, ok := t.livraisons[c.ID]; ok && t.local().Before(liv.arrivee) {
			passage.Retenir(&prochaine, liv.arrivee)
			continue
		}
		if now := t.local(); !force && now.Before(t.prochaine[c.ID]) {
			passage.Retenir(&prochaine, t.prochaine[c.ID])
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
		attente, msg := t.passe(jeu, c, max, tour)
		t.direCible(c, msg)
		t.prochaine[c.ID] = t.local().Add(attente)
		passage.Retenir(&prochaine, t.prochaine[c.ID])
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
func (t *Tache) passe(jeu Jeu, c Cible, max Maxima, tour *tourEchange) (time.Duration, string) {
	if src, ok := t.coord.BatimentReserve(c.ID, resID(c.ID)); ok {
		return attenteMin, "Chantier réservé par " + transport.NomSource(src) + "."
	}
	e, err := jeu.Etat(c)
	if err != nil {
		t.Suivi.Depense(int64(c.ID), passage.Inconnue)
		t.erreur("etat"+c.String(), fmt.Sprintf("Centre de contrôle : %s illisible (%v).", c, err))
		return attenteErr, "État illisible, nouvel essai dans quelques minutes."
	}
	t.depenses(c, e, max, 0)
	id, cout, duree, err := choix(jeu, c, e, max)
	if err != nil {
		t.erreur("cout"+c.String(), fmt.Sprintf("Centre de contrôle : coût illisible sur %s (%v).", c, err))
		return attenteErr, "Coût illisible, nouvel essai dans quelques minutes."
	}
	if liv, ok := t.livraisons[c.ID]; ok {
		if liv.interplanetaire {
			if jt, ok := jeu.(jeuTransport); ok {
				if n, err := jt.Flotte().Attaques(); err != nil || n > 0 {
					return attenteMin, "Arrivée : contrôle des attaques défavorable, lancement différé."
				}
			}
		}
		if liv.id != id || liv.niveau != e.Niveaux[id]+1 || t.local().After(liv.arrivee.Add(5*time.Minute)) {
			t.liberer(c.ID)
		} else if !e.Autorise[id] || manquant(cout, e.Dispo) != "" {
			return attenteMin, "Livraison attendue ou construction indisponible."
		}
	}
	if id == 0 {
		return t.intervalleAlea(), "Rien à construire (niveaux maximum atteints ou à 0)."
	}
	niv := e.Niveaux[id] + 1
	e.Dispo = transport.Deduit(e.Dispo, t.coord.RessourcesReservees(c.ID, resID(c.ID)))
	t.Suivi.Prix(int64(c.ID), id, cout, e.Dispo)
	if manque := manquant(cout, e.Dispo); manque != "" {
		if jt, ok := jeu.(jeuTransport); ok && t.echanges() {
			return t.approvisionner(jt, tour, c, id, niv, cout)
		}
		return t.attenteRessources(cout, e), fmt.Sprintf("Attend les ressources pour %s niveau %d (manque %s).", Nom(id), niv, manque)
	}
	if !e.Autorise[id] {
		t.Suivi.Blocage(int64(c.ID), id, "Construction indisponible")
		return attenteOccup, fmt.Sprintf("Le jeu ne laisse pas développer %s niveau %d pour l'instant (construction en cours ?).", Nom(id), niv)
	}
	if !t.coord.AcquerirEnvoi(transport.SourceCentre) {
		return attenteMin, "Un autre transport est en préparation."
	}
	defer t.coord.LibererEnvoi(transport.SourceCentre)
	if _, ok := t.coord.BatimentReserve(c.ID, resID(c.ID)); ok {
		return attenteMin, "Chantier déjà réservé."
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil || exclus[c.cle()] || t.dort() || !t.param.Actif(Section) || LireMaxima(t.param.Entier)[id] < niv {
		return attenteMin, "Lancement suspendu."
	}
	if _, livree := t.livraisons[c.ID]; livree {
		defer t.liberer(c.ID)
	}
	if err := jeu.Construire(c, id); err != nil {
		t.Suivi.Blocage(int64(c.ID), id, "Lancement refusé")
		t.erreur("construire"+c.String(), fmt.Sprintf("Centre de contrôle : %s niveau %d refusé sur %s (%v).", Nom(id), niv, c, err))
		return t.intervalleAlea(), fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(id), niv)
	}
	t.depenses(c, e, max, id)
	log.Printf("Centre de contrôle : %s niveau %d lancé sur %s (métal %d, cristal %d, deutérium %d).",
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

type livraison struct {
	id              ogame.ID
	niveau          int64
	arrivee         time.Time
	interplanetaire bool
}

func (t *Tache) Coordonner(coord *transport.Coordinateur) { t.coord = coord }

func resID(id ogame.CelestialID) string { return fmt.Sprintf("centre_controle:%d", id) }

func (t *Tache) liberer(id ogame.CelestialID) {
	// Un changement de réglage ne rappelle pas les transporteurs déjà partis.
	// La réservation bloque aussi un second financement par la Banque.
	if liv, ok := t.livraisons[id]; ok && t.local().Before(liv.arrivee) {
		return
	}
	delete(t.livraisons, id)
	t.coord.Liberer(resID(id))
}

func (t *Tache) libererArrivees() {
	for id := range t.livraisons {
		t.liberer(id)
	}
}

func choix(jeu Jeu, c Cible, e Etat, max Maxima) (ogame.ID, ogame.Resources, time.Duration, error) {
	cands := Candidats(e, max)
	couts := map[ogame.ID]ogame.Resources{}
	durees := map[ogame.ID]time.Duration{}
	for _, id := range cands {
		cout, duree, err := jeu.Cout(c, id)
		if err != nil {
			return 0, ogame.Resources{}, 0, err
		}
		couts[id], durees[id] = cout, duree
	}
	id, _ := MoinsCher(cands, couts)
	return id, couts[id], durees[id], nil
}

// FinancerEscale suit le même choix que le passage normal. Le jeu peut désactiver
// le bouton tant que les ressources manquent. L'autorisation est relue à l'arrivée.
func (t *Tache) FinancerEscale(lune ogame.Coordinate, apporter transport.ApportEscale) bool {
	if !t.param.Actif(Section) || t.dort() || t.tousZero() || !t.tourMu.TryLock() {
		return false
	}
	defer t.tourMu.Unlock()
	jeu := t.jeu()
	if jeu == nil {
		return false
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		return false
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		return false
	}
	for _, p := range cibles {
		if !transport.LuneLiee(lune, p.Coord) || exclus[p.cle()] {
			continue
		}
		if _, ok := t.livraisons[p.ID]; ok {
			return false
		}
		if _, ok := t.coord.BatimentReserve(p.ID, ""); ok {
			return false
		}
		e, err := jeu.Etat(p)
		if err != nil {
			return false
		}
		id, cout, _, err := choix(jeu, p, e, LireMaxima(t.param.Entier))
		if err != nil || id == 0 || !transport.Positif(transport.Manque(cout, e.Dispo)) || t.dort() || !t.param.Actif(Section) {
			return false
		}
		vol, parti := apporter(transport.Planete{ID: p.ID, Coord: p.Coord}, cout)
		if !parti {
			return false
		}
		arrivee := t.local().Add(vol + 10*time.Second)
		niv := e.Niveaux[id] + 1
		t.depenses(p, e, LireMaxima(t.param.Entier), 0)
		t.Suivi.Blocage(int64(p.ID), id, "Livraison en route")
		t.livraisons[p.ID] = livraison{id: id, niveau: niv, arrivee: arrivee}
		t.prochaine[p.ID] = arrivee
		t.coord.Reserver(transport.Reservation{ID: resID(p.ID), Source: transport.SourceCentre, CibleID: p.ID, OccupeBatiment: true, Ressources: map[ogame.CelestialID]ogame.Resources{p.ID: transport.Res3(cout)}})
		t.direCible(p, "Apport de la Banque en route pour "+Nom(id)+".")
		log.Printf("Centre de contrôle : apport de la Banque pour %s niveau %d sur %s.", Nom(id), niv, p)
		return true
	}
	return false
}

func (t *Tache) depenses(c Cible, e Etat, max Maxima, paye ogame.ID) {
	connus := Maxima{}
	for _, id := range Candidats(e, max) {
		connus[id] = max[id]
	}
	t.Suivi.Objectifs(int64(c.ID), passage.NiveauxRestants(c.ID, e.Niveaux, connus, paye, Nom))
}
