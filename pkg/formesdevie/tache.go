package formesdevie

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"strings"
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

// Jeu : ce que la tâche fait dans le jeu. Seul Lancer dépense des ressources.
type Jeu interface {
	Cibles() ([]Cible, error)
	Etat(c Cible) (Etat, error)
	// Cout donne le prix (lu dans le jeu) et la durée de la prochaine amélioration de id.
	Cout(c Cible, id ogame.ID) (ogame.Resources, time.Duration, error)
	Lancer(c Cible, id ogame.ID) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	attenteMin   = time.Minute      // jamais de contrôle plus fréquent
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	margeFin     = 10 * time.Second // marge après la fin d'une construction ou d'une recherche
	pauseCibles  = 3 * time.Second  // pause entre deux planètes
	maxMessages  = 30
)

// Tache monte les bâtiments et lance les recherches de forme de vie. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaineB  map[ogame.CelestialID]time.Time // prochain contrôle des bâtiments, par planète
	prochaineR  map[ogame.CelestialID]time.Time // prochain contrôle des recherches, par planète
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lus aussi par la route /formesdevie/api : protégés par mu (jamais tenu pendant un appel au jeu).
	mu      sync.Mutex
	msgB    map[ogame.CelestialID]string
	msgR    map[ogame.CelestialID]string
	noms    map[ogame.CelestialID]string
	message string
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) ; il peut être nil.
func New(param Parametres, jeu func() Jeu, dort func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	return &Tache{
		param: param, jeu: jeu, dort: dort, local: time.Now, pause: time.Sleep,
		prochaineB: map[ogame.CelestialID]time.Time{}, prochaineR: map[ogame.CelestialID]time.Time{},
		msgB: map[ogame.CelestialID]string{}, msgR: map[ogame.CelestialID]string{},
		noms: map[ogame.CelestialID]string{}, derniereErr: map[string]time.Time{},
	}
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

// tousZero dit si tous les niveaux maximum choisis valent 0 (alors rien n'est à faire).
func (t *Tache) tousZero(cles []string) bool {
	for _, k := range cles {
		if t.param.Entier(Section, k) > 0 {
			return false
		}
	}
	return true
}

func clesBatiments() []string {
	out := []string{}
	for i := 1; i <= NbBatiments; i++ {
		out = append(out, CleBatiment(i))
	}
	return out
}

func clesRecherches() []string {
	out := []string{}
	for i := 1; i <= NbRecherches; i++ {
		out = append(out, CleRecherche(i))
	}
	return out
}

// Controler fait un tour : traite les planètes dont le prochain contrôle est arrivé.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var prochaine time.Time
	defer t.Suivi.Fin(&prochaine)
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaineB, t.prochaineR = map[ogame.CelestialID]time.Time{}, map[ogame.CelestialID]time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Formes de vie : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : rien n'est lancé pendant le sommeil.")
		return
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Formes de vie : "+err.Error()+". La tâche ne lance rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	actifB, actifR := !t.tousZero(clesBatiments()), !t.tousZero(clesRecherches())
	if !actifB && !actifR {
		t.Suivi.CiblesDepenses(nil)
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
		t.erreur("cibles", "Formes de vie : liste des planètes illisible ("+err.Error()+").")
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
	maxR := LireMaximaRecherches(t.param.Entier)
	premier := true
	for _, c := range cibles {
		if exclus[c.cle()] {
			t.direCible(c, "Exclue dans les réglages.", "")
			continue
		}
		now := t.local()
		dueB := actifB && (force || !now.Before(t.prochaineB[c.ID]))
		dueR := actifR && (force || !now.Before(t.prochaineR[c.ID]))
		if !dueB && !dueR {
			if actifB {
				passage.Retenir(&prochaine, t.prochaineB[c.ID])
			}
			if actifR {
				passage.Retenir(&prochaine, t.prochaineR[c.ID])
			}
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
		t.passe(jeu, c, dueB, dueR, maxR)
		if actifB {
			passage.Retenir(&prochaine, t.prochaineB[c.ID])
		}
		if actifR {
			passage.Retenir(&prochaine, t.prochaineR[c.ID])
		}
	}
}

func (t *Tache) direCible(c Cible, b, r string) {
	t.mu.Lock()
	t.noms[c.ID], t.msgB[c.ID], t.msgR[c.ID] = c.String(), b, r
	t.mu.Unlock()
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

// passe traite une planète : les bâtiments puis les recherches, chacun si son contrôle est arrivé.
func (t *Tache) passe(jeu Jeu, c Cible, dueB, dueR bool, maxR MaximaRecherches) {
	t.mu.Lock()
	b, r := t.msgB[c.ID], t.msgR[c.ID]
	t.mu.Unlock()
	defer func() { t.direCible(c, b, r) }()

	e, err := jeu.Etat(c)
	if err != nil {
		t.Suivi.Depense(int64(c.ID), passage.Inconnue)
		t.erreur("etat"+c.String(), fmt.Sprintf("Formes de vie : %s illisible (%v).", c, err))
		now := t.local().Add(attenteErr)
		if dueB {
			t.prochaineB[c.ID], b = now, "État illisible, nouvel essai dans quelques minutes."
		}
		if dueR {
			t.prochaineR[c.ID], r = now, "État illisible, nouvel essai dans quelques minutes."
		}
		return
	}
	if e.Type == ogame.NoneLfType {
		t.Suivi.Depense(int64(c.ID), passage.Aucune)
		now := t.local().Add(t.intervalleAlea())
		t.prochaineB[c.ID], t.prochaineR[c.ID] = now, now
		b, r = "Pas de forme de vie sur cette planète.", ""
		return
	}
	if dueB {
		var d time.Duration
		d, b = t.batiment(jeu, c, &e)
		t.prochaineB[c.ID] = t.local().Add(d)
	}
	if dueR {
		var d time.Duration
		d, r = t.recherche(jeu, c, &e, maxR)
		t.prochaineR[c.ID] = t.local().Add(d)
	}
	maxTech := Maxima{}
	for id := range e.Techs {
		maxTech[id] = maxR[indexRecherche(id)]
	}
	liste := passage.NiveauxRestants(c.ID, e.Batiments, LireMaximaBatiments(t.param.Entier, e.Type), e.BatimentLf, nom)
	liste = append(liste, passage.NiveauxRestants(c.ID, e.Techs, maxTech, e.RechercheLf, nom)...)
	for i, o := range liste {
		if e.refus[o.ID] {
			liste[i].Motif = "Lancement refusé"
		} else if prix, ok := e.coutsLus[o.ID]; ok && o.File == 0 {
			if prix.Population > e.Population {
				liste[i].Motif = "Population insuffisante"
			} else {
				liste[i].Financement(prix, e.Dispo)
			}
		}
	}
	t.Suivi.Objectifs(int64(c.ID), liste)
}

func delaiFin(reste int64) time.Duration { return time.Duration(reste)*time.Second + margeFin }

func (t *Tache) batiment(jeu Jeu, c Cible, e *Etat) (time.Duration, string) {
	if e.BatimentLf != 0 {
		return delaiFin(e.ResteBatimentLf), fmt.Sprintf("Construction en cours : %s.", nom(e.BatimentLf))
	}
	if e.Batiment == ogame.RoboticsFactoryID || e.Batiment == ogame.NaniteFactoryID {
		return delaiFin(e.ResteBatiment), "Attend la fin de l'usine de robots ou de nanites en construction."
	}
	max := LireMaximaBatiments(t.param.Entier, e.Type)
	id, ok := ProchainBatiment(*e, max)
	if !ok {
		return t.intervalleAlea(), "Rien à construire (niveaux maximum atteints ou à 0, prérequis manquants, population insuffisante)."
	}
	return t.essai(jeu, c, e, id, e.Batiments[id]+1, "Construction")
}

func (t *Tache) recherche(jeu Jeu, c Cible, e *Etat, max MaximaRecherches) (time.Duration, string) {
	if e.RechercheLf != 0 {
		return delaiFin(e.ResteRechercheLf), fmt.Sprintf("Recherche en cours : %s.", nom(e.RechercheLf))
	}
	id, ok := ProchaineRecherche(*e, max)
	if !ok {
		return t.intervalleAlea(), "Rien à rechercher (niveaux maximum atteints ou à 0, ou recherche absente des emplacements)."
	}
	return t.essai(jeu, c, e, id, e.Techs[id]+1, "Recherche")
}

// essai lit le prix dans le jeu et lance id s'il y a de quoi payer. Il renvoie le délai avant le
// prochain contrôle et un message.
func (t *Tache) essai(jeu Jeu, c Cible, e *Etat, id ogame.ID, niv int64, genre string) (time.Duration, string) {
	n := nom(id)
	cout, duree, err := jeu.Cout(c, id)
	if err != nil {
		t.erreur("cout"+c.String()+genre, fmt.Sprintf("Formes de vie : coût de %s illisible sur %s (%v).", n, c, err))
		return attenteErr, "Coût illisible, nouvel essai dans quelques minutes."
	}
	if e.coutsLus == nil {
		e.coutsLus = make(map[ogame.ID]ogame.Resources)
	}
	e.coutsLus[id] = cout
	if cout.Population > e.Population {
		return t.intervalleAlea(), fmt.Sprintf("Attend la population pour %s niveau %d.", n, niv)
	}
	if manque := manquant(cout, e.Dispo); manque != "" {
		return t.attenteRessources(cout, *e), fmt.Sprintf("Attend les ressources pour %s niveau %d (manque %s).", n, niv, manque)
	}
	if err := jeu.Lancer(c, id); err != nil {
		if e.refus == nil {
			e.refus = make(map[ogame.ID]bool)
		}
		e.refus[id] = true
		t.erreur("lancer"+c.String()+genre, fmt.Sprintf("Formes de vie : %s niveau %d refusé sur %s (%v).", n, niv, c, err))
		return t.intervalleAlea(), fmt.Sprintf("Le jeu a refusé %s niveau %d.", n, niv)
	}
	if id.IsLfBuilding() {
		e.BatimentLf = id
	} else {
		e.RechercheLf = id
	}
	log.Printf("Formes de vie : %s %s niveau %d lancée sur %s (métal %d, cristal %d, deutérium %d).",
		strings.ToLower(genre), n, niv, c, cout.Metal, cout.Crystal, cout.Deuterium)
	e.Dispo = e.Dispo.Sub(ogame.Resources{Metal: cout.Metal, Crystal: cout.Crystal, Deuterium: cout.Deuterium})
	if duree <= 0 {
		duree = attenteMin
	}
	return duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))), fmt.Sprintf("%s lancée : %s niveau %d.", genre, n, niv)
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
	Cible     string `json:"cible"`
	Batiment  string `json:"batiment"`
	Recherche string `json:"recherche"`
}

type etat struct {
	Actif   bool    `json:"actif"`
	Message string  `json:"message"`
	Cibles  []ligne `json:"cibles"`
}

// Routes ajoute GET /formesdevie/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/formesdevie/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Cibles: []ligne{}}
		ids := make([]ogame.CelestialID, 0, len(t.noms))
		for id := range t.noms {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if len(s.Cibles) >= maxMessages {
				break
			}
			s.Cibles = append(s.Cibles, ligne{Cible: t.noms[id], Batiment: t.msgB[id], Recherche: t.msgR[id]})
		}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
