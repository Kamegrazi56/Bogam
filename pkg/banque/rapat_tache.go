package banque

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
	coordination "github.com/alaingilbert/ogame/pkg/transport" // alias : « transport » est déjà un type des tests du paquet
	"github.com/labstack/echo/v4"
)

// Planete est une planète du joueur (jamais une lune).
type Planete struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (p Planete) String() string {
	return fmt.Sprintf("Planète [%d:%d:%d]", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)
}

// Stock est ce que le jeu dit d'une planète : grands transporteurs, capacité d'un cargo, ressources.
type Stock struct {
	Cargos     int64
	Capacite   int64
	Ressources ogame.Resources
}

// JeuRapat : ce que la tâche de rapatriement fait dans le jeu. Seul Transporter agit (une flotte part).
type JeuRapat interface {
	Planetes() ([]Planete, error)
	Etat() (Etat, error)
	Stock(p Planete) (Stock, error)
	// Duree : durée d'un vol de grands transporteurs (calcul local) ; DureeExacte : avec les systèmes
	// que le jeu saute (un appel au jeu : à n'utiliser que pour vérifier).
	Duree(de, vers ogame.Coordinate, v ogame.Speed) time.Duration
	DureeExacte(de, vers ogame.Coordinate, v ogame.Speed) time.Duration
	// Carburant : deutérium d'un vol de n grands transporteurs (aucune action dans le jeu).
	Carburant(de, vers ogame.Coordinate, n int64, v ogame.Speed) int64
	// Transporter envoie n grands transporteurs chargés en mission Transporter.
	Transporter(p Planete, vers ogame.Coordinate, n int64, charge ogame.Resources, v ogame.Speed) error
}

const (
	controleRapatMin = 45 // secondes : délai entre deux regards quand aucune banque n'est en vol
	controleRapatMax = 90
	attenteRapatMax  = 10 * time.Minute // on relit les flottes au moins aussi souvent
	reveilRapat      = 3 * time.Second  // on se réveille un peu après un retour de cargos
	attentePlein     = 20 * time.Second // attente quand rien ne peut partir tout de suite
	attenteGardee    = time.Minute      // attente d'une planète dont les ressources sont gardées pour une construction
)

// cycleRapat : ce qui est fait pour UNE banque en vol (reconnue par sa lune d'arrivée et son heure de
// pose). Il est en mémoire : un redémarrage du programme le perd, ce qui ne fait pas repartir une
// planète déjà envoyée (ses cargos en vol vers la planète liée sont relus dans les flottes).
type cycleRapat struct {
	manuel    bool
	id        ogame.FleetID
	actif     bool
	dest      ogame.Coordinate
	dock      time.Time
	etape1    map[Pos3]bool // planètes dont les cargos sont partis (un seul envoi par banque)
	verifie   map[Pos3]bool // planètes regardées dans leur fenêtre et sous leur seuil
	declenche bool          // des ressources sont (ou vont être) sur la planète liée
	pVerifiee bool          // la planète liée a été comparée à son propre seuil
	fini      bool          // plus aucun aller vers la lune pour cette banque
	retour    time.Time     // les cargos de la planète liée sont de retour à cette heure
	refus     int
	trajets   int
	envoyees  int
	tropTard  int
}

// Rapatriement rapatrie les ressources des planètes vers la banque. Il se lance avec Lancer.
type Rapatriement struct {
	Suivi       passage.Suivi
	rappelPrevu func(ogame.FleetID) bool
	param       Parametres
	jeu         func() JeuRapat // nil tant que le jeu n'est pas connecté
	dort        func() bool
	enPause     func() bool
	local       func() time.Time
	tirer       func(int) int
	pause       func(time.Duration)
	// coord : coordinateur partagé avec Construire, Bâtiments et Recherches (nil : aucune protection).
	coord *coordination.Coordinateur

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool
	cycle       cycleRapat

	// Lu aussi par la route /banque/rapatriement/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu      sync.Mutex
	message string
	envois  int
}

// Coordonner branche le rapatriement sur le coordinateur partagé (GRAZI-274) : il ne prélève plus les
// ressources que Construire, Bâtiments ou Recherches attendent sur une planète (livraison en route ou
// arrivée mais construction pas encore lancée, ou construction en attente de ressources), et il prend le
// verrou d'envoi le temps de lire une planète et d'y faire partir ses cargos.
func (t *Rapatriement) Coordonner(coord *coordination.Coordinateur) { t.coord = coord }

// SuivreBanque exclut les vols destinés à être rappelés.
func (t *Rapatriement) SuivreBanque(b *Tache) { t.rappelPrevu = b.rappelPrevu }

// protege donne les ressources d'une planète à ne pas rapatrier. À lire AVANT le stock de la planète :
// si la construction se lance entre les deux, on garde trop un instant plutôt que pas assez.
func (t *Rapatriement) protege(p Planete) ogame.Resources {
	return t.coord.RessourcesProtegees(p.ID)
}

// libres retire du stock lu les ressources gardées pour une construction (jamais sous zéro).
func libres(st ogame.Resources, protege ogame.Resources) ogame.Resources {
	out := coordination.Deduit(st, protege)
	out.Energy, out.Darkmatter, out.Food, out.Population = st.Energy, st.Darkmatter, st.Food, st.Population
	return out
}

func (t *Rapatriement) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// Resume donne l'état de la tâche (lecture seule) : allumée ou non, dernier message, envois faits.
func (t *Rapatriement) Resume() (actif bool, message string, envois int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.param.Actif(Section) && t.param.Booleen(Section, CleRapatActif), t.message, t.envois
}

// NewRapatriement crée la tâche. dort dit si le robot dort (tâche Sommeil) et enPause s'il est en
// pause (commande /pause) ; l'un et l'autre peuvent être nil.
func NewRapatriement(param Parametres, jeu func() JeuRapat, dort, enPause func() bool) *Rapatriement {
	if dort == nil {
		dort = func() bool { return false }
	}
	if enPause == nil {
		enPause = func() bool { return false }
	}
	return &Rapatriement{param: param, jeu: jeu, dort: dort, enPause: enPause, local: time.Now, tirer: hasard,
		pause: time.Sleep, derniereErr: map[string]time.Time{}}
}

// Lancer surveille jusqu'à l'arrêt de done.
func (t *Rapatriement) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, intervalle, t.controlerPassage)
}

func (t *Rapatriement) allume() bool {
	return t.param.Actif(Section) && t.param.Booleen(Section, CleRapatActif)
}

// arret : la tâche doit s'arrêter (éteinte, pause, ou sommeil si la banque n'agit pas la nuit).
func (t *Rapatriement) arret() bool {
	return t.enPause() || !t.allume() || (t.dort() && !t.param.Booleen(Section, CleSommeil))
}

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Rapatriement) Controler() { t.controlerPassage(false) }

func (t *Rapatriement) controlerPassage(force bool) {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.allume() {
		t.dire("Rapatriement éteint (il faut l'interrupteur « Actif » de la Banque ET celui du rapatriement).")
		t.etaitActif = false
		t.prochaine = time.Time{}
		t.cycle = cycleRapat{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		t.prochaine = time.Time{}
		log.Println("Banque : rapatriement allumé.")
	}
	lunes, err := ParserLunes(t.param.Texte(Section, CleLunes))
	if err != nil {
		t.erreur("lunes", "Banque (rapatriement) : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if len(lunes) == 0 && !suiviManuel(t.param) {
		t.dire("Rien à faire : choisir les lunes du trajet de la banque (le rapatriement suit la banque).")
		return
	}
	seuils := t.seuils()
	if seuils.Vide() {
		t.dire("Rien à faire : écrire un seuil (métal, cristal ou deutérium) dans les réglages.")
		return
	}
	if t.enPause() {
		t.dire("Le robot est en pause (commande /pause) : aucun rapatriement.")
		return
	}
	if t.dort() && !t.param.Booleen(Section, CleSommeil) {
		t.dire("Le robot dort : aucun rapatriement pendant le sommeil (réglage « Continuer pendant le sommeil » de la banque).")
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
	attente, msg := t.passe(jeu, lunes, seuils)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

// seuils lit les trois seuils des réglages : les mêmes pour toutes les planètes (0 = cette ressource
// ne déclenche rien).
func (t *Rapatriement) seuils() Seuils {
	return Seuils{
		Metal:     int64(t.param.Entier(Section, CleRapatSeuilMetal)),
		Crystal:   int64(t.param.Entier(Section, CleRapatSeuilCristal)),
		Deuterium: int64(t.param.Entier(Section, CleRapatSeuilDeuterium)),
	}
}

// planetesTriees : les planètes dans l'ordre (galaxie, système, position), pour un parcours stable.
func planetesTriees(l []Planete) []Planete {
	out := append([]Planete{}, l...)
	sort.Slice(out, func(i, j int) bool {
		a, b := Position(out[i].Coord), Position(out[j].Coord)
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	})
	return out
}

func (t *Rapatriement) controle() time.Duration {
	return Attente(controleRapatMin, controleRapatMax, t.tirer)
}

func (t *Rapatriement) pauseCourte() {
	if t.pause != nil {
		t.pause(time.Duration(1500+rand.Intn(2500)) * time.Millisecond)
	}
}

func (t *Rapatriement) minutes(cle string) time.Duration {
	return time.Duration(t.param.Entier(Section, cle)) * time.Minute
}
func (t *Rapatriement) secondes(cle string) time.Duration {
	return time.Duration(t.param.Entier(Section, cle)) * time.Second
}

func absDuree(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// Une lecture juste avant l'envoi évite de suivre l'ancien trajet après un rappel manuel.
func (t *Rapatriement) poseConfirmee(jeu JeuRapat, c *cycleRapat) bool {
	if !c.manuel {
		return true
	}
	etat, err := jeu.Etat()
	if err != nil || len(etat.Vols) != 1 {
		return false
	}
	v := etat.Vols[0]
	pose, ok := v.Pose()
	return ok && v.ID == c.id && pose == c.dest && absDuree(t.local().Add(v.Dans).Sub(c.dock)) < 5*time.Second
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Rapatriement) passe(jeu JeuRapat, lunes []ogame.Coordinate, seuils Seuils) (time.Duration, string) {
	etat, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Banque (rapatriement) : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Lecture des flottes : " + err.Error()
	}
	lu := t.local()
	// La banque qui arrive la première sur une des lunes choisies.
	var vol *Vol
	for i := range etat.Vols {
		pose, ok := etat.Vols[i].Pose()
		if !ok || (!etat.Vols[i].Retour && t.rappelPrevu != nil && t.rappelPrevu(etat.Vols[i].ID)) {
			continue
		}
		if (etat.Vols[i].Manuel || DansListe(lunes, pose)) && (vol == nil || etat.Vols[i].Dans < vol.Dans) {
			v := etat.Vols[i]
			v.Destination = pose
			vol = &v
		}
	}
	if vol == nil {
		t.cycle = cycleRapat{}
		return t.controle(), "Aucune banque en vol vers les lunes du trajet : rien à rapatrier."
	}
	dock := lu.Add(vol.Dans)
	c := &t.cycle
	if !c.actif || c.dest != vol.Destination || c.id != vol.ID || absDuree(dock.Sub(c.dock)) > 2*time.Minute {
		*c = cycleRapat{manuel: vol.Manuel, id: vol.ID, actif: true, dest: vol.Destination, etape1: map[Pos3]bool{}, verifie: map[Pos3]bool{}}
	}
	c.dock = dock
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Banque (rapatriement) : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans un instant."
	}
	var liee *Planete
	connue := map[Pos3]Planete{}
	for _, p := range planetes {
		connue[Position(p.Coord)] = p
	}
	if p, ok := connue[Position(vol.Destination)]; ok {
		liee = &p
	}
	if liee == nil {
		t.erreur("liee", fmt.Sprintf("Banque (rapatriement) : la lune %s n'a pas de planète connue du robot (relancer le scan des planètes ?).", vol.Destination.String()))
		return attenteRapatMax, fmt.Sprintf("Aucune planète connue pour %s : rien n'est rapatrié.", vol.Destination.String())
	}
	posLiee := Position(liee.Coord)
	fenetre := t.minutes(CleRapatFenetre)
	debut := dock.Add(-fenetre) // début de l'étape 2 : les cargos de la planète liée partent vers la lune
	if vol.Destination.Type == ogame.PlanetType {
		debut = dock // arrivée directe, aucun transfert de la planète vers sa lune
	}
	places := etat.Total - etat.Utilises - int64(t.param.Entier(Section, CleRapatSlots))
	if etat.PlacesFonction != nil {
		places = etat.PlacesFonction(places)
	}

	var wake time.Duration = -1 // attente la plus courte avant qu'il y ait quelque chose à faire
	attendre := func(d time.Duration) {
		if d < 0 {
			d = 0
		}
		if wake < 0 || d < wake {
			wake = d
		}
	}
	// Étape 1 déjà en route (relue dans les flottes) : cargos en vol vers la planète liée.
	enVol := map[Pos3]bool{}
	var derniereArrivee time.Time
	for _, v := range etat.TransportsPlanete {
		if Position(v.Destination) != posLiee {
			continue
		}
		enVol[Position(v.Origine)] = true
		if a := lu.Add(v.Dans); a.After(derniereArrivee) {
			derniereArrivee = a
		}
	}

	// --- Étape 1 : chaque planète au-dessus d'un seuil envoie tout vers la planète liée ---------------
	var tropTot, sansPlace, refus, lues int
	for _, x := range planetesTriees(planetes) {
		pos := Position(x.Coord)
		if pos == posLiee || c.etape1[pos] || c.verifie[pos] || enVol[pos] {
			continue
		}
		restant := debut.Sub(t.local())
		duree := func(s ogame.Speed) time.Duration { return jeu.Duree(x.Coord, liee.Coord, s) }
		v, _, w, raison := VitesseEtape1(restant, duree, t.secondes(CleRapatMarge), t.minutes(CleRapatAvanceMax))
		if raison == CalageTropTard {
			c.tropTard++
			continue
		}
		if raison == CalageTropTot {
			tropTot++
			attendre(w)
			continue
		}
		// Vérification avec la durée exacte du jeu, à la vitesse choisie.
		if e := restant - jeu.DureeExacte(x.Coord, liee.Coord, v); e < t.secondes(CleRapatMarge) || e > t.minutes(CleRapatAvanceMax) {
			tropTot++
			attendre(30 * time.Second)
			continue
		}
		if places <= 0 {
			sansPlace++
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if lues > 0 {
			t.pauseCourte() // un peu de temps entre deux planètes lues
		}
		lues++
		// Verrou d'envoi partagé avec Construire, Bâtiments et Recherches : pendant qu'une de ces tâches
		// lit les stocks et envoie ses cargos, le rapatriement ne touche à aucune planète (GRAZI-274).
		if t.coord != nil && !t.coord.AcquerirEnvoi(coordination.SourceBanque) {
			lues--
			attendre(attentePlein)
			continue
		}
		liberer := func() { t.coord.LibererEnvoi(coordination.SourceBanque) } // sans effet si coord est nil
		garde := t.protege(x)                                                 // lu AVANT le stock
		st, err := jeu.Stock(x)
		if err != nil {
			liberer()
			t.erreur("stock"+pos.String(), "Banque (rapatriement) : "+x.String()+" illisible ("+err.Error()+").")
			continue
		}
		dispo := libres(st.Ressources, garde)
		if !seuils.Depasse(dispo) {
			liberer()
			if seuils.Depasse(st.Ressources) {
				// Seul ce qui est gardé pour une construction fait dépasser le seuil : on ne touche à rien
				// et on regardera de nouveau plus tard (la construction peut être lancée entre-temps).
				t.erreur("garde"+pos.String(), fmt.Sprintf("Banque (rapatriement) : %s dépasse un seuil, mais ses ressources sont gardées pour une construction (%s) : rien n'est envoyé.", x, garde))
				attendre(attenteGardee)
				continue
			}
			c.verifie[pos] = true
			continue
		}
		n, charge, ok, raisonPlan := PlanCargos(dispo, st.Cargos, st.Capacite,
			func(n int64) int64 { return jeu.Carburant(x.Coord, liee.Coord, n, v) })
		if !ok {
			liberer()
			c.verifie[pos] = true
			t.erreur("plan"+pos.String(), "Banque (rapatriement) : envoi depuis "+x.String()+" impossible : "+raisonPlan+".")
			continue
		}
		if !t.poseConfirmee(jeu, c) {
			liberer()
			return attenteErr, "Le vol de la banque a changé. Recalcul des rapatriements."
		}
		err = jeu.Transporter(x, liee.Coord, n, charge, v)
		liberer()
		if err != nil {
			refus++
			c.refus++
			t.erreur("envoi"+pos.String(), fmt.Sprintf("Banque (rapatriement) : envoi depuis %s vers %s refusé (%v).", x, liee, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		places--
		c.etape1[pos] = true
		c.declenche = true
		c.envoyees++
		t.mu.Lock()
		t.envois++
		t.mu.Unlock()
		log.Printf("Banque (rapatriement) : %d grand(s) transporteur(s) envoyé(s) de %s vers %s (vitesse %d %%, arrivée avant la pose de la banque sur %s) avec %s.",
			n, x, liee, int(v)*10, vol.Destination.String(), charge)
	}

	// --- Étape 2 : à partir du début de la fenêtre, la planète liée envoie ses ressources vers la lune ---
	maintenant := t.local()
	pret := c.declenche || len(enVol) > 0
	var msgTransfert string
	switch {
	case vol.Destination.Type == ogame.PlanetType:
		msgTransfert = "Les ressources arrivent directement sur la planète de pose."
	case c.fini:
	case maintenant.Before(debut):
		if pret || !c.pVerifiee {
			attendre(debut.Sub(maintenant))
		}
	default:
		if !pret && !c.pVerifiee {
			garde := t.protege(*liee) // lu AVANT le stock
			st, err := jeu.Stock(*liee)
			if err != nil {
				t.erreur("stock"+posLiee.String(), "Banque (rapatriement) : "+liee.String()+" illisible ("+err.Error()+").")
				attendre(attentePlein)
			} else {
				c.pVerifiee = true
				if seuils.Depasse(libres(st.Ressources, garde)) {
					c.declenche, pret = true, true
				}
			}
		}
		if pret {
			var d time.Duration
			d, msgTransfert = t.transfert(jeu, c, *liee, vol.Destination, derniereArrivee, &places)
			if d >= 0 {
				attendre(d)
			}
		}
	}

	// --- Bilan et prochaine attente -----------------------------------------------------------------
	if wake < 0 {
		wake = dock.Sub(t.local()) + time.Duration(margeArrivee+t.tirer(6))*time.Second // rien à faire avant la pose
	}
	if wake > attenteRapatMax {
		wake = attenteRapatMax
	}
	if wake < 2*time.Second {
		wake = 2 * time.Second
	}
	wake += time.Duration(t.tirer(3)) * time.Second
	msg := fmt.Sprintf("Banque en vol vers %s, pose dans %s. Étape 1 : %d planète(s) envoyée(s)", vol.Destination.String(), arrondi(dock.Sub(t.local())), c.envoyees)
	if tropTot > 0 {
		msg += fmt.Sprintf(", %d en attente du bon moment", tropTot)
	}
	if c.tropTard > 0 {
		msg += fmt.Sprintf(", %d trop tard (prochaine banque)", c.tropTard)
	}
	if sansPlace > 0 {
		msg += fmt.Sprintf(", %d sans emplacement de flotte libre", sansPlace)
	}
	msg += "."
	if msgTransfert != "" {
		msg += " " + msgTransfert
	}
	if refus >= maxRefus {
		msg += " Trop de refus, arrêt jusqu'au prochain contrôle."
		return attenteErr, msg
	}
	return wake, msg
}

// transfert fait, si c'est le moment, un aller des grands transporteurs de la planète liée vers la lune
// (étape 2). Il renvoie le délai avant d'y revenir (négatif : rien à attendre) et un message.
func (t *Rapatriement) transfert(jeu JeuRapat, c *cycleRapat, liee Planete, lune ogame.Coordinate, derniereArrivee time.Time, places *int64) (time.Duration, string) {
	maintenant := t.local()
	laisser := int64(t.param.Entier(Section, CleRapatLaisser))
	margePose := t.secondes(CleRapatMargePose)
	if maintenant.Before(c.retour) {
		return c.retour.Sub(maintenant) + reveilRapat, fmt.Sprintf("Étape 2 : %d aller(s) vers la lune, cargos de retour dans %s.", c.trajets, arrondi(c.retour.Sub(maintenant)))
	}
	d := jeu.DureeExacte(liee.Coord, lune, ogame.HundredPercent)
	if !maintenant.Add(d).Add(margePose).Before(c.dock) {
		c.fini = true
		return -1, fmt.Sprintf("Étape 2 terminée : plus assez de temps pour un aller de plus avant la pose (%d aller(s) faits).", c.trajets)
	}
	// Des cargos de l'étape 1 arrivent encore sur la planète liée : on attend leur arrivée si elle laisse
	// le temps d'un aller.
	if derniereArrivee.After(maintenant) && derniereArrivee.Add(reveilRapat).Add(d).Add(margePose).Before(c.dock) {
		return derniereArrivee.Sub(maintenant) + reveilRapat, "Étape 2 : en attente de l'arrivée des ressources sur la planète liée."
	}
	if t.arret() {
		return -1, "Arrêt demandé."
	}
	if t.coord != nil {
		if !t.coord.AcquerirEnvoi(coordination.SourceBanque) {
			return attentePlein, "Étape 2 : un envoi d'une autre tâche est en cours, nouvel essai dans un instant."
		}
		defer t.coord.LibererEnvoi(coordination.SourceBanque)
	}
	garde := t.protege(liee) // lu AVANT le stock
	st, err := jeu.Stock(liee)
	if err != nil {
		t.erreur("stock"+liee.String(), "Banque (rapatriement) : "+liee.String()+" illisible ("+err.Error()+").")
		return attentePlein, "Étape 2 : planète liée illisible, nouvel essai dans un instant."
	}
	st.Ressources = libres(st.Ressources, garde) // ce qui est gardé pour une construction ne part pas
	if !ResteAEnvoyer(st.Ressources, laisser) {
		c.fini = true
		return -1, fmt.Sprintf("Étape 2 terminée : moins de %d de chaque ressource sur la planète liée (%d aller(s) faits).", laisser, c.trajets)
	}
	if st.Cargos == 0 {
		return attentePlein, "Étape 2 : aucun grand transporteur sur la planète liée pour le moment (de retour ?)."
	}
	if *places <= 0 {
		return attentePlein, "Étape 2 : aucun emplacement de flotte libre pour le moment."
	}
	n, charge, ok, raison := PlanCargos(st.Ressources, st.Cargos, st.Capacite,
		func(n int64) int64 { return jeu.Carburant(liee.Coord, lune, n, ogame.HundredPercent) })
	if !ok {
		c.fini = true
		t.erreur("plan2"+liee.String(), "Banque (rapatriement) : aller vers la lune depuis "+liee.String()+" impossible : "+raison+".")
		return -1, "Étape 2 arrêtée : " + raison + "."
	}
	if !t.poseConfirmee(jeu, c) {
		return attenteErr, "Le vol de la banque a changé. Recalcul du transfert."
	}
	if err := jeu.Transporter(liee, lune, n, charge, ogame.HundredPercent); err != nil {
		c.refus++
		t.erreur("envoi2"+liee.String(), fmt.Sprintf("Banque (rapatriement) : aller de %s vers %s refusé (%v).", liee, texteLune(lune), err))
		if c.refus >= maxRefus {
			c.fini = true
		}
		return attenteErr, "Étape 2 : aller refusé par le jeu."
	}
	*places--
	c.trajets++
	c.retour = maintenant.Add(2 * d)
	t.mu.Lock()
	t.envois++
	t.mu.Unlock()
	log.Printf("Banque (rapatriement) : %d grand(s) transporteur(s) envoyé(s) de %s vers %s (Transporter, durée %s) avec %s.", n, liee, texteLune(lune), arrondi(d), charge)
	return 2*d + reveilRapat, fmt.Sprintf("Étape 2 : aller n° %d vers la lune (%s).", c.trajets, charge)
}

func (t *Rapatriement) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

// Routes ajoute GET /banque/rapatriement/api : l'état de la tâche (lecture seule).
func (t *Rapatriement) Routes(e *echo.Echo) {
	e.GET("/banque/rapatriement/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		actif, msg, envois := t.Resume()
		return c.JSON(http.StatusOK, etatJSON{Actif: actif, Message: msg, Envois: envois})
	})
}
