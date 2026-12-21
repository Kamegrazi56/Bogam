package farm

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	controle "github.com/alaingilbert/ogame/pkg/passage"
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

// Planete est une planète du joueur.
type Planete struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (p Planete) String() string {
	return fmt.Sprintf("[%d:%d:%d]", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)
}

// Vol est une flotte en vol de la tâche (espionnage aller ou attaque).
type Vol struct {
	Dest    ogame.Coordinate
	Arrivee time.Duration // temps restant avant l'arrivée
	Retour  bool          // vol de retour
}

// Etat : emplacements de flotte, espionnages en vol aller et attaques (aller et retour).
type Etat struct {
	Utilises, Total int64
	SlotsOccupes    int // Inclut aussi les retours de Spy.
	Espions         []Vol
	Attaques        []Vol
}

// Navires : ce que la planète de départ a de disponible.
type Navires struct{ Sondes, PetitsCargos, GrandsCargos int64 }

// Cible est un joueur inactif vu dans la vue Galaxie.
type Cible struct {
	Coord ogame.Coordinate
	Rang  int64
}

// RapportResume est une ligne de la boîte de messages (rapport d'espionnage d'une planète).
type RapportResume struct {
	ID    int64
	Coord ogame.Coordinate
}

// Rapport est ce que la tâche retient d'un rapport d'espionnage.
type Rapport struct {
	ID          int64
	Date        time.Time
	Butin       ogame.Resources // butin possible (déjà multiplié par le taux de pillage)
	InfoFlotte  bool            // assez de sondes pour voir la flotte
	InfoDefense bool            // assez de sondes pour voir les défenses
	SansDefense bool            // ni vaisseaux ni défenses capables de riposter
	Inactif     bool
}

func (r Rapport) total() int64 { return r.Butin.Metal + r.Butin.Crystal + r.Butin.Deuterium }

// Jeu : ce que la tâche fait dans le jeu. Seuls Espionner et Attaquer agissent (des vaisseaux
// partent) ; Supprimer retire un rapport que la tâche vient de lire.
type Jeu interface {
	Planetes() ([]Planete, error)
	Etat() (Etat, error)
	Navires(p Planete) (Navires, error)
	Deuterium(p Planete) (int64, error)
	// Univers : nombre de galaxies et de systèmes par galaxie (sans appel au jeu).
	Univers() (galaxies, systemes int64)
	// Inactifs lit la vue Galaxie : joueurs inactifs du système (lecture seule).
	Inactifs(galaxie, systeme int64) ([]Cible, error)
	Resumes() ([]RapportResume, error)
	Rapport(id int64) (Rapport, error)
	Supprimer(id int64) error
	// Capacite : capacité de chargement d'un cargo (grands transporteurs ou petits).
	Capacite(grands bool) (int64, error)
	// Vol : durée (secondes) et carburant d'une attaque avec n cargos (sans rien envoyer).
	Vol(origine, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) (secondes, carburant int64)
	Espionner(p Planete, dest ogame.Coordinate, sondes int64) error
	Attaquer(p Planete, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) error
}

const (
	intervalle     = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr     = 5 * time.Minute  // nouvel essai après une erreur
	attenteSuite   = 2 * time.Minute  // suite du parcours quand le budget de systèmes d'un passage est épuisé
	margeArrivee   = 20 * time.Second // marge après l'arrivée des sondes
	delaiErreurs   = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	budgetSysteme  = 10               // systèmes lus au plus par passage
	apresRefus     = time.Hour        // une cible refusée par le jeu n'est pas réessayée avant ce délai
	maxRefus       = 3                // refus du jeu avant d'arrêter le passage
	delaiRapport   = 10 * time.Minute // attente du rapport après l'arrivée des sondes, puis la cible est oubliée
	delaiArrivee   = 2 * time.Minute  // les sondes qui viennent de partir ne sont pas encore jugées arrivées
	maxMultiplicat = 9                // sondes ×1, ×3 puis ×9 quand le rapport est incomplet (comme TBot)
)

type etatCible int

const (
	sondesEnvoyees etatCible = iota + 1
	plusDeSondes             // rapport incomplet : refaire avec 3 fois plus de sondes
	echecSondes              // rapport encore incomplet : refaire avec 9 fois plus de sondes
	aAttaquer                // rapport lu : sans défense et assez de butin
	pasInteressant           // inutile de revenir avant la fin de la validité du rapport
)

// cible : ce que la tâche sait d'un joueur inactif (en mémoire seulement : perdu au redémarrage).
type cible struct {
	etat    etatCible
	mult    int64 // multiplicateur de sondes de l'envoi en cours
	envoye  time.Time
	absente time.Time // première fois où les sondes n'étaient plus en vol aller
	rapport Rapport
	jusqua  time.Time // aAttaquer et pasInteressant : oublié passé cette heure
}

func cle(c ogame.Coordinate) [3]int64 { return [3]int64{c.Galaxy, c.System, c.Position} }

// Tache espionne et attaque. Elle se lance avec Lancer.
type Tache struct {
	Suivi controle.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	cibles      map[[3]int64]*cible
	interdites  map[[3]int64]time.Time // cibles refusées par le jeu, jusqu'à…
	curseur     int64                  // position dans la portée (parcours des systèmes)
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /farm/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu       sync.Mutex
	message  string
	sondes   int
	attaques int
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
	t.cibles = map[[3]int64]*cible{}
	t.interdites = map[[3]int64]time.Time{}
	t.derniereErr = map[string]time.Time{}
	t.curseur = 0
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	controle.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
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
		log.Println("Farm : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucun espionnage ni attaque pendant le sommeil.")
		return
	}
	origine, ok, err := ParserOrigine(t.param.Texte(Section, CleOrigine))
	if err != nil {
		t.erreur("origine", "Farm : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if !ok {
		t.dire("Choisir la planète de départ dans les réglages (G:S:P) : sans elle, rien n'est envoyé.")
		return
	}
	portee, err := ParserPortee(t.param.Texte(Section, ClePortee))
	if err != nil {
		t.erreur("portee", "Farm : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if len(portee) == 0 {
		t.dire("Choisir la portée du scan dans les réglages (par exemple 2:360-420) : sans elle, rien n'est envoyé.")
		return
	}
	excl, err := ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Farm : "+err.Error()+". La tâche n'envoie rien.")
		t.dire("Réglage invalide : " + err.Error())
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
	attente, msg := t.passe(jeu, origine, portee, excl)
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

func (t *Tache) arret() bool { return t.dort() || !t.param.Actif(Section) }

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

func (t *Tache) interdite(c ogame.Coordinate) bool {
	k := cle(c)
	until, ok := t.interdites[k]
	if !ok {
		return false
	}
	if t.local().Before(until) {
		return true
	}
	delete(t.interdites, k)
	return false
}

func (t *Tache) garderRapport() time.Duration {
	m := t.param.Entier(Section, CleGarderRapport)
	if m < 1 {
		m = 1
	}
	return time.Duration(m) * time.Minute
}

// plusieurs sondes quand le rapport précédent était incomplet.
func (c *cible) multiplicateur() int64 {
	switch c.etat {
	case plusDeSondes:
		return 3
	case echecSondes:
		return maxMultiplicat
	}
	return 1
}

// lireRapports lit les rapports des cibles dont les sondes sont arrivées, met leur état à jour et
// supprime de la boîte de messages les rapports lus.
func (t *Tache) lireRapports(jeu Jeu, e Etat) (lus int) {
	now := t.local()
	enVol := map[[3]int64]bool{}
	for _, v := range e.Espions {
		enVol[cle(v.Dest)] = true
	}
	attendues := []ogame.Coordinate{}
	for k, c := range t.cibles {
		if c.etat != sondesEnvoyees {
			continue
		}
		if enVol[k] || now.Sub(c.envoye) < delaiArrivee {
			continue
		}
		if c.absente.IsZero() {
			c.absente = now
		}
		attendues = append(attendues, ogame.Coordinate{Galaxy: k[0], System: k[1], Position: k[2], Type: ogame.PlanetType})
	}
	if len(attendues) == 0 {
		return 0
	}
	resumes, err := jeu.Resumes()
	if err != nil {
		t.erreur("resumes", "Farm : liste des rapports illisible ("+err.Error()+").")
		return 0
	}
	for _, co := range attendues {
		k := cle(co)
		c := t.cibles[k]
		var id int64
		for _, r := range resumes {
			if cle(r.Coord) == k && r.ID > id {
				id = r.ID
			}
		}
		if id == 0 {
			if now.Sub(c.absente) > delaiRapport {
				delete(t.cibles, k)
			}
			continue
		}
		r, err := jeu.Rapport(id)
		if err != nil {
			t.erreur(fmt.Sprintf("rapport%v", k), fmt.Sprintf("Farm : rapport de [%d:%d:%d] illisible (%v).", co.Galaxy, co.System, co.Position, err))
			continue
		}
		if r.Date.Before(c.envoye.Add(-2 * time.Second)) {
			// Un rapport plus ancien que nos sondes : on attend le nouveau.
			if now.Sub(c.absente) > delaiRapport {
				delete(t.cibles, k)
			}
			continue
		}
		lus++
		if now.Sub(r.Date) > t.garderRapport() {
			delete(t.cibles, k)
		} else {
			t.classer(c, co, r)
		}
		if err := jeu.Supprimer(id); err != nil {
			t.erreur("suppr", "Farm : rapport non supprimé ("+err.Error()+").")
		}
	}
	return lus
}

// classer décide du sort d'une cible d'après son rapport (mêmes règles que TBot, plus : le rapport
// doit donner le joueur comme inactif).
func (t *Tache) classer(c *cible, co ogame.Coordinate, r Rapport) {
	c.rapport = r
	c.jusqua = r.Date.Add(t.garderRapport())
	min := int64(t.param.Entier(Section, CleRessourcesMin))
	nom := fmt.Sprintf("[%d:%d:%d]", co.Galaxy, co.System, co.Position)
	switch {
	case !r.Inactif:
		c.etat = pasInteressant
		log.Printf("Farm : %s n'est plus donné comme inactif, ignoré.", nom)
	case r.total() <= min:
		c.etat = pasInteressant
		log.Printf("Farm : %s ignoré, butin insuffisant (%d).", nom, r.total())
	case !r.InfoFlotte || !r.InfoDefense:
		switch c.mult {
		case 1:
			c.etat = plusDeSondes
		case 3:
			c.etat = echecSondes
		default:
			c.etat = pasInteressant
		}
		log.Printf("Farm : %s, rapport incomplet (butin %d) : il faut plus de sondes.", nom, r.total())
	case r.SansDefense:
		c.etat = aAttaquer
		log.Printf("Farm : %s à attaquer (butin %d).", nom, r.total())
	default:
		c.etat = pasInteressant
		log.Printf("Farm : %s ignoré, défenses présentes.", nom)
	}
}

// ceil : division entière par excès.
func ceil(a, b int64) int64 { return (a + b - 1) / b }

// contexte d'un passage : ce que les étapes se partagent.
type passage struct {
	jeu     Jeu
	dep     Planete
	e       Etat
	navires Navires
	libres  int64 // emplacements encore utilisables par cette tâche
	refus   int
}

// attaquer envoie les cargos vers les cibles à attaquer, les plus riches d'abord.
func (t *Tache) attaquer(p *passage) (envoyes int, msg string) {
	now := t.local()
	type item struct {
		k [3]int64
		c *cible
	}
	liste := []item{}
	for k, c := range t.cibles {
		if c.etat != aAttaquer {
			continue
		}
		if now.After(c.jusqua) {
			delete(t.cibles, k)
			continue
		}
		liste = append(liste, item{k, c})
	}
	if len(liste) == 0 {
		return 0, ""
	}
	sort.Slice(liste, func(i, j int) bool {
		a, b := liste[i].c.rapport.total(), liste[j].c.rapport.total()
		if a != b {
			return a > b
		}
		for n := 0; n < 3; n++ {
			if liste[i].k[n] != liste[j].k[n] {
				return liste[i].k[n] < liste[j].k[n]
			}
		}
		return false
	})
	grands := t.param.Booleen(Section, CleGrandsCargos)
	capa, err := p.jeu.Capacite(grands)
	if err != nil || capa <= 0 {
		t.erreur("capacite", fmt.Sprintf("Farm : capacité des cargos illisible (%v).", err))
		return 0, "Capacité des cargos illisible, nouvel essai plus tard."
	}
	dispoCargos := p.navires.PetitsCargos
	if grands {
		dispoCargos = p.navires.GrandsCargos
	}
	dispoCargos -= int64(t.param.Entier(Section, CleCargosGarder))
	deut, err := p.jeu.Deuterium(p.dep)
	if err != nil {
		t.erreur("deut", fmt.Sprintf("Farm : deutérium de %s illisible (%v).", p.dep, err))
		return 0, "Deutérium illisible, nouvel essai plus tard."
	}
	vitesse := ogame.Speed(t.param.Entier(Section, CleVitesse) / 10)
	if vitesse < 1 || vitesse > 10 {
		vitesse = ogame.HundredPercent
	}
	surplus := int64(t.param.Entier(Section, CleSurplus))
	cargosMin := int64(t.param.Entier(Section, CleCargosMin))
	dureeMax := time.Duration(t.param.Entier(Section, CleDureeVolMax)) * time.Minute
	maxSlots := int64(t.param.Entier(Section, CleMaxSlots))
	nbAttaques := int64(len(p.e.Attaques))
	enCours := map[[3]int64]bool{}
	for _, v := range p.e.Attaques {
		if !v.Retour {
			enCours[cle(v.Dest)] = true
		}
	}
	raisons := map[string]int{}
	for _, it := range liste {
		if t.arret() {
			return envoyes, "Arrêt demandé pendant le passage."
		}
		co := ogame.Coordinate{Galaxy: it.k[0], System: it.k[1], Position: it.k[2], Type: ogame.PlanetType}
		if enCours[it.k] {
			delete(t.cibles, it.k)
			continue
		}
		if t.interdite(co) {
			continue
		}
		if p.libres <= 0 || nbAttaques >= maxSlots {
			raisons["pas d'emplacement libre pour attaquer"]++
			break
		}
		besoin := ceil(it.c.rapport.total(), capa)
		besoin += ceil(besoin*surplus, 100)
		n := besoin
		if dispoCargos < besoin {
			if dispoCargos < cargosMin || dispoCargos < 1 {
				raisons["pas assez de cargos sur la planète de départ"]++
				continue
			}
			n = dispoCargos
		}
		secs, carburant := p.jeu.Vol(p.dep.Coord, co, grands, n, vitesse)
		if secs <= 0 {
			raisons["durée de vol illisible"]++
			continue
		}
		if dureeMax > 0 && time.Duration(secs)*time.Second > dureeMax {
			it.c.etat = pasInteressant
			raisons["trop loin (durée de vol maximum)"]++
			continue
		}
		if carburant > deut {
			raisons["pas assez de deutérium"]++
			continue
		}
		if envoyes+p.refus > 0 {
			t.pauseCourte()
		}
		if err := p.jeu.Attaquer(p.dep, co, grands, n, vitesse); err != nil {
			p.refus++
			t.interdites[it.k] = now.Add(apresRefus)
			t.erreur(fmt.Sprintf("attaque%v", it.k), fmt.Sprintf("Farm : attaque de [%d:%d:%d] refusée depuis %s (%v).", co.Galaxy, co.System, co.Position, p.dep, err))
			if p.refus >= maxRefus {
				break
			}
			continue
		}
		envoyes++
		p.libres--
		nbAttaques++
		dispoCargos -= n
		deut -= carburant
		delete(t.cibles, it.k)
		log.Printf("Farm : attaque de [%d:%d:%d] depuis %s avec %d cargos (butin attendu %d).", co.Galaxy, co.System, co.Position, p.dep, n, it.c.rapport.total())
	}
	for r, n := range raisons {
		msg += fmt.Sprintf(" %s (%d cible(s)).", r, n)
	}
	return envoyes, msg
}

// systemes liste (galaxie, système) de la portée, dans l'ordre, limités à l'univers.
func systemes(portee []Plage, galaxies, nbSys int64) [][2]int64 {
	out := [][2]int64{}
	vu := map[[2]int64]bool{}
	for _, pl := range portee {
		if galaxies > 0 && pl.Galaxie > galaxies {
			continue
		}
		fin := pl.SysFin
		if nbSys > 0 && fin > nbSys {
			fin = nbSys
		}
		for s := pl.SysDebut; s <= fin; s++ {
			k := [2]int64{pl.Galaxie, s}
			if !vu[k] {
				vu[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// espionner parcourt la portée et envoie des sondes aux joueurs inactifs pas encore connus.
// bloque dit que le parcours s'est arrêté faute de sondes, d'emplacement ou à cause du plafond de
// cibles par passage (il reprendra au même système), fini qu'un tour complet est terminé.
func (t *Tache) espionner(p *passage, liste [][2]int64, excl Exclusions) (envoyes int, bloque, fini bool, msg string) {
	now := t.local()
	base := int64(t.param.Entier(Section, CleSondes))
	if base < 1 {
		base = 1
	}
	plafond := t.param.Entier(Section, CleCiblesParPassage)
	rangMax := int64(t.param.Entier(Section, CleRangMax))
	enVol := map[[3]int64]bool{}
	for _, v := range p.e.Espions {
		enVol[cle(v.Dest)] = true
	}
	for _, v := range p.e.Attaques {
		if !v.Retour {
			enVol[cle(v.Dest)] = true
		}
	}
	sondes := p.navires.Sondes
	lus := 0
	for lus < budgetSysteme {
		if t.arret() {
			return envoyes, true, false, "Arrêt demandé pendant le passage."
		}
		if t.curseur >= int64(len(liste)) {
			t.curseur = 0
			return envoyes, false, true, msg
		}
		g, s := liste[t.curseur][0], liste[t.curseur][1]
		if excl.Systeme(g, s) {
			t.curseur++
			continue
		}
		if lus > 0 {
			t.pauseCourte()
		}
		trouves, err := p.jeu.Inactifs(g, s)
		if err != nil {
			t.erreur("galaxie", fmt.Sprintf("Farm : système %d:%d illisible (%v).", g, s, err))
			return envoyes, true, false, " Vue Galaxie illisible, nouvel essai plus tard."
		}
		lus++
		for _, c := range trouves {
			if excl.Planete(c.Coord) || (rangMax > 0 && c.Rang > rangMax) || enVol[cle(c.Coord)] || t.interdite(c.Coord) {
				continue
			}
			mult := int64(1)
			if k, ok := t.cibles[cle(c.Coord)]; ok {
				if (k.etat == aAttaquer || k.etat == pasInteressant) && now.After(k.jusqua) {
					delete(t.cibles, cle(c.Coord))
				} else if k.etat != plusDeSondes && k.etat != echecSondes {
					continue
				} else {
					mult = k.multiplicateur()
				}
			}
			if slots.Disponibles(p.libres, t.param.Entier("slots", "espionnage"), p.e.SlotsOccupes+envoyes) == 0 {
				return envoyes, true, false, " Plus d'emplacement de flotte libre pour espionner."
			}
			if plafond > 0 && envoyes >= plafond {
				return envoyes, true, false, " Plafond de cibles espionnées par passage atteint."
			}
			n := base * mult
			if sondes < n {
				t.erreur("sondes", fmt.Sprintf("Farm : %s n'a que %d sonde(s) pour %d demandées (le robot n'en construit pas).", p.dep, sondes, n))
				return envoyes, true, false, fmt.Sprintf(" Pas assez de sondes sur la planète de départ (%d sur %d).", sondes, n)
			}
			if envoyes+p.refus > 0 {
				t.pauseCourte()
			}
			if err := p.jeu.Espionner(p.dep, c.Coord, n); err != nil {
				p.refus++
				t.interdites[cle(c.Coord)] = now.Add(apresRefus)
				t.erreur(fmt.Sprintf("sonde%v", cle(c.Coord)), fmt.Sprintf("Farm : sondes vers [%d:%d:%d] refusées depuis %s (%v).", c.Coord.Galaxy, c.Coord.System, c.Coord.Position, p.dep, err))
				if p.refus >= maxRefus {
					return envoyes, true, false, " Trop de refus, arrêt jusqu'au prochain contrôle."
				}
				continue
			}
			envoyes++
			p.libres--
			sondes -= n
			enVol[cle(c.Coord)] = true
			t.cibles[cle(c.Coord)] = &cible{etat: sondesEnvoyees, mult: mult, envoye: now}
			log.Printf("Farm : %d sonde(s) envoyée(s) vers [%d:%d:%d] depuis %s.", n, c.Coord.Galaxy, c.Coord.System, c.Coord.Position, p.dep)
		}
		t.curseur++
	}
	return envoyes, false, false, msg
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, origine ogame.Coordinate, portee []Plage, excl Exclusions) (time.Duration, string) {
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Farm : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	var dep *Planete
	for i := range planetes {
		if cle(planetes[i].Coord) == cle(origine) {
			dep = &planetes[i]
			break
		}
	}
	if dep == nil {
		t.erreur("origine-inconnue", fmt.Sprintf("Farm : la planète de départ [%d:%d:%d] n'est pas une de vos planètes. La tâche n'envoie rien.",
			origine.Galaxy, origine.System, origine.Position))
		return attenteErr, "La planète de départ n'est pas une de vos planètes."
	}
	e, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Farm : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}
	navires, err := jeu.Navires(*dep)
	if err != nil {
		t.erreur("navires", "Farm : vaisseaux de "+dep.String()+" illisibles ("+err.Error()+").")
		return attenteErr, "Vaisseaux illisibles, nouvel essai dans quelques minutes."
	}
	p := &passage{jeu: jeu, dep: *dep, e: e, navires: navires,
		libres: e.Total - e.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))}

	t.lireRapports(jeu, e)
	att, msgAtt := t.attaquer(p)
	msg := fmt.Sprintf("%d attaque(s) envoyée(s)", att)
	var sond int
	bloque, fini := false, false
	if p.refus < maxRefus && !t.arret() {
		var msgSond string
		galaxies, nbSys := jeu.Univers()
		liste := systemes(portee, galaxies, nbSys)
		if len(liste) == 0 {
			msgSond = " La portée ne contient aucun système de l'univers."
			fini = true
		} else if p.libres <= 0 {
			msgSond = " Pas d'emplacement de flotte libre pour espionner (en gardant ceux à laisser libres)."
			bloque = true
		} else {
			sond, bloque, fini, msgSond = t.espionner(p, liste, excl)
		}
		msg += fmt.Sprintf(", %d espionnage(s) envoyé(s).", sond) + msgSond
	} else {
		msg += "."
	}
	msg += msgAtt
	t.mu.Lock()
	t.attaques += att
	t.sondes += sond
	t.mu.Unlock()
	if p.refus >= maxRefus {
		return t.intervalleAlea(), msg + " Trop de refus, arrêt jusqu'au prochain contrôle."
	}

	attente := t.intervalleAlea()
	if !fini && !bloque {
		attente = attenteSuite
	}
	if d, ok := t.attenteSondes(jeu); ok && d < attente {
		attente = d
		msg += " Reprise à l'arrivée des sondes."
	}
	return attente, msg
}

// attenteSondes : délai avant l'arrivée des sondes encore en vol (une minute au moins). Relit la
// page Flotte (lecture seule) seulement s'il y a des sondes à attendre.
func (t *Tache) attenteSondes(jeu Jeu) (time.Duration, bool) {
	attend := map[[3]int64]bool{}
	for k, c := range t.cibles {
		if c.etat == sondesEnvoyees {
			attend[k] = true
		}
	}
	if len(attend) == 0 {
		return 0, false
	}
	e, err := jeu.Etat()
	if err != nil {
		return 2 * time.Minute, true
	}
	var min time.Duration
	trouve := false
	for _, v := range e.Espions {
		if !attend[cle(v.Dest)] {
			continue
		}
		if !trouve || v.Arrivee < min {
			min, trouve = v.Arrivee, true
		}
	}
	if !trouve {
		return time.Minute, true
	}
	min += margeArrivee
	if min < time.Minute {
		min = time.Minute
	}
	return min, true
}

type etat struct {
	Actif    bool   `json:"actif"`
	Message  string `json:"message"`
	Sondes   int    `json:"sondes"`
	Attaques int    `json:"attaques"`
}

// Routes ajoute GET /farm/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/farm/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etat{Actif: t.param.Actif(Section), Message: t.message, Sondes: t.sondes, Attaques: t.attaques}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
