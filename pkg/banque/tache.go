package banque

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/semaine"
	"github.com/labstack/echo/v4"
)

// Parametres : ce que la tâche lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
	Booleen(section, cle string) bool
}

// Cible est une lune du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (c Cible) String() string { return texteLune(c.Coord) }

// Inventaire est ce que le jeu dit d'une lune : les vaisseaux des types cochés qui y sont posés, leur
// capacité de chargement et les ressources de la lune.
type Inventaire struct {
	Vaisseaux  ogame.ShipsInfos
	Capacite   int64
	Ressources ogame.Resources
}

// Vol est une banque en vol (flotte « Stationner » de lune à lune).
type Vol struct {
	ID                     ogame.FleetID
	Depart                 time.Time
	Manuel, AttendreRetour bool
	Retour                 bool
	Origine, Destination   ogame.Coordinate
	Dans                   time.Duration // temps restant avant l'arrivée, au moment de la lecture
}

// Etat : emplacements de flotte, banques en vol et rapatriements de ressources en route.
type Etat struct {
	Utilises, Total int64
	PlacesFonction  func(int64) int64
	Vols            []Vol
	// Rapatriements : flottes de transport chargées de ressources (aller) vers une lune ; Destination est
	// la lune qui les attend, Dans le temps restant avant leur arrivée.
	Rapatriements []Vol
	// TransportsPlanete : flottes de transport chargées de ressources (aller) vers une planète ; sert au
	// rapatriement de la Banque (étape 1, vers la planète liée à la lune d'arrivée).
	TransportsPlanete []Vol
}

// Jeu : ce que la tâche fait dans le jeu. EnvoyerTout et Rappeler agissent dans le jeu.
type Jeu interface {
	Lunes() ([]Cible, error)
	Etat() (Etat, error)
	// Vaisseaux lit les vaisseaux des types cochés posés sur une lune (sans lire les ressources).
	Vaisseaux(c Cible, types []ogame.ID) (ogame.ShipsInfos, error)
	// HeureServeur donne l'heure du serveur de jeu (lecture seule) : le planning s'y règle.
	HeureServeur() (time.Time, error)
	// Vols : durée et carburant estimés pour toutes les vitesses vers une lune (aucune action dans le jeu).
	Vols(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos) []Option
	// EnvoyerTout envoie la flotte « Stationner » vers dest à la vitesse choisie, en lisant les
	// ressources de la lune au moment de l'envoi (« Tout emporter »), et renvoie la flotte envoyée.
	EnvoyerTout(c Cible, dest ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) (ogame.Fleet, error)
	Rappeler(id ogame.FleetID) error
}

const (
	intervalle   = 15 * time.Second // lecture des réglages (locale, sans appel au jeu)
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	attenteErr   = 30 * time.Second // nouvel essai après une erreur (une banque posée est visible : on ne traîne pas)
	controleMin  = 30               // secondes : délai entre deux regards sur les lunes quand rien n'est en vol
	controleMax  = 90
	resynchro    = 30 * time.Minute // relecture de l'heure du serveur
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
	margeArrivee = 3                // secondes d'attente de plus après l'arrivée prévue (plus un tirage jusqu'à 5 s)
	attenteMax   = 15 * time.Minute // on relit les flottes au moins aussi souvent
)

// Tache renvoie la banque de lune en lune. Elle se lance avec Lancer.
type Tache struct {
	Suivi    passage.Suivi
	param    Parametres
	jeu      func() Jeu // nil tant que le jeu n'est pas connecté
	dort     func() bool
	enPause  func() bool
	local    func() time.Time
	tirer    func(int) int
	financer func(ogame.CelestialID, ogame.Coordinate, int64, int64, ogame.ShipsInfos) bool

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine     time.Time
	derniereErr   map[string]time.Time
	venue         map[ogame.Coordinate]ogame.Coordinate // lune où la banque est posée -> lune d'où elle vient (mémoire)
	etaitActif    bool
	dateArret     string
	luneAttendue  *ogame.Coordinate
	arreterBanque func(string) (bool, error)
	notifier      func(string)
	decalage      time.Duration // heure serveur - heure locale
	lieu          *time.Location
	synchroLe     time.Time

	// Lu aussi par la route /banque/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu       sync.Mutex
	message  string
	envois   int
	expedies map[ogame.FleetID]planVol
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// Resume donne l'état de la tâche (lecture seule) : allumée ou non, dernier message, envois faits.
func (t *Tache) Resume() (actif bool, message string, envois int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.param.Actif(Section), t.message, t.envois
}

// New crée la tâche. dort dit si le robot dort (tâche Sommeil) et enPause s'il est en pause
// (commande /pause) ; l'un et l'autre peuvent être nil.
func New(param Parametres, jeu func() Jeu, dort, enPause func() bool) *Tache {
	if dort == nil {
		dort = func() bool { return false }
	}
	if enPause == nil {
		enPause = func() bool { return false }
	}
	return &Tache{param: param, jeu: jeu, dort: dort, enPause: enPause, local: time.Now, tirer: hasard,
		derniereErr: map[string]time.Time{}, venue: map[ogame.Coordinate]ogame.Coordinate{}, expedies: map[ogame.FleetID]planVol{}}
}

// FinancerConstruction branche le passage de Construire à quai. À appeler avant Lancer.
func (t *Tache) FinancerConstruction(f func(ogame.CelestialID, ogame.Coordinate, int64, int64, ogame.ShipsInfos) bool) {
	t.financer = f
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
		t.luneAttendue = nil
		t.prochaine = time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		t.prochaine = time.Time{}
		log.Println("Banque : tâche allumée.")
	}
	lunes, err := ParserLunes(t.param.Texte(Section, CleLunes))
	if err != nil {
		t.erreur("lunes", "Banque : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	types := Types(func(cle string) bool { return t.param.Booleen(Section, cle) })
	manuel := suiviManuel(t.param)
	if !manuel && (len(lunes) < MinLunes || len(types) == 0) {
		t.dire("Rien à faire : choisir au moins deux lunes et au moins un type de vaisseau (la flotte de la banque) dans les réglages.")
		return
	}
	sem, err := semaine.Lire(t.param.Texte(Section, CleSemaine))
	if err != nil {
		t.erreur("planning", "Banque : planning illisible ("+err.Error()+"). La tâche ne fait rien.")
		t.dire("Planning invalide : " + err.Error())
		return
	}
	if !manuel && sem.Vide() {
		t.dire("Rien à faire : aucune heure autorisée dans le planning (allumer les heures où la flotte peut être à quai).")
		return
	}
	if t.enPause() {
		t.dire("Le robot est en pause (commande /pause) : la banque ne bouge pas.")
		return
	}
	if t.dort() && !t.param.Booleen(Section, CleSommeil) {
		t.dire("Le robot dort : la banque ne bouge pas pendant le sommeil (réglage).")
		return
	}
	jeu := t.jeu()
	if jeu == nil {
		t.dire("En attente de la connexion au jeu.")
		return
	}
	if date := t.param.Texte(Section, CleArret); date != t.dateArret {
		t.dateArret = date
		force = true
	}
	echeance = &t.prochaine
	if !force && t.local().Before(t.prochaine) {
		return
	}
	t.Suivi.Debut()
	attente, msg := t.passe(jeu, lunes, types, sem)
	t.dire(msg)
	if t.dateArret != "" && t.lieu != nil {
		if cible, err := time.ParseInLocation(formatArret, t.dateArret, t.lieu); err == nil {
			if reste := cible.Sub(t.local().Add(t.decalage)); reste > 0 && attente > reste {
				attente = reste
			}
		}
	}
	t.prochaine = t.local().Add(attente)
}

func (t *Tache) controle() time.Duration { return Attente(controleMin, controleMax, t.tirer) }

// heureServeur donne l'heure du serveur, relue de temps en temps (une lecture = une page du jeu).
func (t *Tache) heureServeur(jeu Jeu) (time.Time, bool) {
	loc := t.local()
	if t.lieu == nil || loc.Sub(t.synchroLe) > resynchro {
		h, err := jeu.HeureServeur()
		if err != nil {
			t.erreur("heure", "Banque : heure du serveur illisible ("+err.Error()+"). Rien n'est envoyé.")
			if t.lieu == nil {
				return time.Time{}, false
			}
			t.synchroLe = loc.Add(-resynchro + time.Minute) // nouvel essai dans une minute
		} else {
			t.decalage, t.lieu, t.synchroLe = h.Sub(loc), h.Location(), loc
		}
	}
	return loc.Add(t.decalage).In(t.lieu), true
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, lunes []ogame.Coordinate, types []ogame.ID, sem semaine.Semaine) (time.Duration, string) {
	connues, err := jeu.Lunes()
	if err != nil {
		t.erreur("lunes-jeu", "Banque : liste des lunes illisible ("+err.Error()+").")
		return attenteErr, "Liste des lunes illisible, nouvel essai dans un instant."
	}
	var cibles []Cible // les lunes choisies que le robot connaît
	var coords []ogame.Coordinate
	for _, c := range connues {
		if DansListe(lunes, c.Coord) {
			cibles = append(cibles, c)
			coords = append(coords, c.Coord)
		}
	}
	etat, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Banque : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Lecture des flottes : " + err.Error()
	}
	lu := t.local()
	t.nettoyerRappels(etat.Vols)
	var cible, now time.Time
	if t.dateArret != "" {
		var ok bool
		now, ok = t.heureServeur(jeu)
		if !ok {
			return attenteErr, "Heure du serveur illisible."
		}
		cible, err = time.ParseInLocation(formatArret, t.dateArret, now.Location())
		if err != nil {
			return attenteErr, "Date d’arrêt illisible."
		}
	} else if t.lieu != nil {
		now = t.local().Add(t.decalage).In(t.lieu)
	}
	// Une banque en vol vers une des lunes choisies : on attend son arrivée, sans regarder les lunes.
	var restant time.Duration = -1
	var dernierePose time.Duration
	enVol := 0
	for _, v := range etat.Vols {
		if !v.Manuel && !DansListe(coords, v.Destination) && !(v.Retour && DansListe(coords, v.Origine)) {
			continue
		}
		if DansListe(coords, v.Origine) && DansListe(coords, v.Destination) && t.doitRappeler(v, now, cible, sem) {
			return t.controlerRappel(jeu, sem, v, lu, cible)
		}
		// En présence de cargos sur plusieurs lunes, confirmer la pose au bon endroit.
		pose := v.Destination
		if v.Retour || v.AttendreRetour {
			pose = v.Origine
		}
		if enVol == 0 || v.Dans > dernierePose {
			t.luneAttendue = &pose
			dernierePose = v.Dans
		}
		enVol++
		if r := v.Dans - t.local().Sub(lu); restant < 0 || r < restant {
			restant = r
		}
	}
	if enVol > 0 {
		if restant < 0 {
			restant = 0
		}
		attente := restant + time.Duration(margeArrivee+t.tirer(6))*time.Second
		if attente > attenteMax {
			attente = attenteMax
		}
		return attente, fmt.Sprintf("Banque en vol (%d flotte(s)), arrivée dans %s.", enVol, arrondi(restant))
	}
	if len(cibles) < MinLunes {
		t.erreur("inconnues", fmt.Sprintf("Banque : %d lune(s) choisie(s) sur %d connue(s) du robot ; il en faut au moins %d (relancer le scan des planètes ?).", len(cibles), len(lunes), MinLunes))
		return t.controle(), fmt.Sprintf("Seulement %d lune(s) choisie(s) connue(s) du robot : il en faut au moins %d.", len(cibles), MinLunes)
	}
	if len(types) == 0 || sem.Vide() {
		return t.controle(), "Suivi manuel actif. Départs automatiques non configurés."
	}
	// Aucune banque en vol : on cherche une flotte posée sur une des lunes.
	maintenant, ok := t.heureServeur(jeu)
	if !ok {
		return attenteErr, "Heure du serveur illisible : rien n'est envoyé."
	}
	places := etat.Total - etat.Utilises
	var envois, refus int
	var relectureRappel bool
	var vue int
	var prochain time.Duration // attente la plus courte avant un départ possible (planning ou rapatriement)
	var msgAttente string
	var enAttente bool
	attendre := func(d time.Duration, msg string) {
		if !enAttente || d < prochain {
			prochain, msgAttente, enAttente = d, msg, true
		}
	}
	for _, c := range cibles {
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		flotte, err := jeu.Vaisseaux(c, types)
		if err != nil {
			t.erreur("inventaire"+c.String(), "Banque : "+c.String()+" illisible ("+err.Error()+").")
			continue
		}
		if NombreVaisseaux(flotte) == 0 {
			continue
		}
		maintenant = t.local().Add(t.decalage).In(t.lieu)
		if !cible.IsZero() && !maintenant.Before(cible.Add(-margeArret)) {
			if t.luneAttendue != nil && !MemeLune(*t.luneAttendue, c.Coord) {
				continue
			}
			if envois > 0 {
				break
			}
			return t.arreterAQuai(t.dateArret, c, maintenant)
		}
		vue++
		if plafond := t.param.Entier("slots", Section); plafond > 0 && len(etat.Vols)+envois >= plafond {
			break
		}
		if places <= 0 {
			t.erreur("slots", "Banque : la flotte est posée sur "+c.String()+" mais aucun emplacement de flotte n'est libre.")
			continue
		}
		// Des cargos ont lancé un rapatriement vers cette lune : on attend que toutes les ressources soient là.
		if reste, n := rapatriement(etat, c.Coord); n > 0 {
			attendre(reste+time.Duration(margeArrivee+t.tirer(6))*time.Second,
				fmt.Sprintf("La banque attend %d rapatriement(s) de ressources vers %s (arrivée dans %s).", n, c, arrondi(reste)))
			continue
		}
		var venue *ogame.Coordinate
		if v, ok := t.venue[c.Coord]; ok {
			venue = &v
		}
		// Destination et vitesse d'abord : les ressources ne sont lues qu'ensuite, en direct au moment de l'envoi.
		options := t.options(jeu, c, coords, flotte)
		if len(options) == 0 {
			t.erreur("charge"+c.String(), "Banque : envoi depuis "+c.String()+" impossible : aucune autre lune dans le trajet.")
			continue
		}
		restantes := options
		var envoye bool
		var dernierErrDeut error
		for essai := 0; essai < maxRefus; essai++ {
			maintenant = t.local().Add(t.decalage).In(t.lieu)
			choix, retour, ok := volPourArret(restantes, maintenant, cible, sem)
			if !ok {
				choix, ok = ChoisirVol(restantes, maintenant, sem, venue, t.tirer)
			}
			if !ok {
				choix, retour, ok = choisirVolAvecRappel(restantes, maintenant, sem)
			}
			if !ok {
				if dernierErrDeut == nil {
					// Aucune durée ne tombe dans une heure autorisée : on cherche le prochain créneau.
					depart, o, arrivee, trouve := ProchainDepart(options, maintenant, sem)
					if !trouve {
						t.erreur("creneau"+c.String(), "Banque : aucun créneau du planning dans les 8 jours pour la flotte posée sur "+c.String()+".")
						break
					}
					if places > 1 && t.construireAEscale(c, flotte, o.Carburant) {
						return time.Second, "Livraison pour une construction lancée, relecture de la flotte de la Banque."
					}
					attente := depart.Sub(maintenant) + time.Duration(t.tirer(6))*time.Second
					msg := fmt.Sprintf("Aucun vol depuis %s n'arrive dans une heure autorisée maintenant : prochain départ possible à %s (vers %s, vitesse %d %%, arrivée à %s, heure du serveur).",
						c, depart.Format("15:04"), texteLune(o.Destination), int(o.Vitesse)*10, arrivee.Format("15:04"))
					t.erreur("creneau"+c.String(), "Banque : "+msg)
					attendre(attente, msg)
				}
				break
			}
			if essai == 0 && places > 1 && t.construireAEscale(c, flotte, choix.Carburant) {
				// Le prochain passage relit les vaisseaux et les emplacements avant de partir.
				return time.Second, "Livraison pour une construction lancée, relecture de la flotte de la Banque."
			}
			maintenant = t.local().Add(t.decalage).In(t.lieu)
			if retour.IsZero() && !ArriveeAutorisee(sem, maintenant.Add(choix.Duree)) {
				return time.Second, "Le créneau a changé pendant les vérifications, nouveau calcul du départ."
			}
			if !retour.IsZero() && !retour.Equal(cible) {
				_, retour, ok = choisirVolAvecRappel([]Option{choix}, maintenant, sem)
				if !ok {
					return time.Second, "Le créneau de rappel a changé pendant les vérifications, nouveau calcul du départ."
				}
			}
			if t.arret() || t.dateArret != t.param.Texte(Section, CleArret) || (!cible.IsZero() && !maintenant.Before(cible.Add(-margeArret))) {
				return attenteErr, "Arrêt demandé pendant le passage."
			}
			dest, vitesse, duree := choix.Destination, choix.Vitesse, choix.Duree
			vol, err := jeu.EnvoyerTout(c, dest, flotte, vitesse)
			if err != nil {
				if errors.Is(err, ogame.ErrNotEnoughDeuterium) {
					dernierErrDeut = err
					restantes = exclurePlusGourmands(restantes, choix)
					continue
				}
				refus++
				t.erreur("envoi"+c.String(), fmt.Sprintf("Banque : envoi depuis %s vers [%d:%d:%d] refusé (%v).", c, dest.Galaxy, dest.System, dest.Position, err))
				break
			}
			places--
			envois++
			envoye = true
			t.luneAttendue = &dest
			if vol.ID > 0 {
				t.mu.Lock()
				t.expedies[vol.ID] = planVol{Origine: c.Coord, Destination: dest, rappel: !retour.IsZero(), ponctuel: !retour.IsZero() && retour.Equal(cible)}
				t.mu.Unlock()
			}
			if !retour.IsZero() {
				relectureRappel = true
				if vol.ID > 0 {
					log.Printf("Banque : rappel prévu pour le vol %d, retour visé à %s (heure du serveur).", vol.ID, retour.Format("15:04"))
				} else {
					log.Println("Banque : identifiant du vol de rappel introuvable, le vol ne sera pas rappelé.")
				}
			} else {
				t.venue[dest] = c.Coord
			}
			log.Printf("Banque : %d vaisseau(x) envoyé(s) de %s vers %s (Stationner, vitesse %d %%, durée de l’aller %s, pose prévue à %s heure du serveur) avec %s.",
				NombreVaisseaux(flotte), c, texteLune(dest), int(vitesse)*10, arrondi(duree), maintenant.Add(duree).Format("15:04"), vol.Resources)
			break
		}
		if !envoye && dernierErrDeut != nil {
			t.erreur("charge"+c.String(), "Banque : envoi depuis "+c.String()+" impossible : "+dernierErrDeut.Error()+".")
		}
		if refus >= maxRefus {
			break
		}
	}
	t.mu.Lock()
	t.envois += envois
	t.mu.Unlock()
	if envois > 0 || refus > 0 {
		msg := fmt.Sprintf("%d envoi(s) de la banque à ce passage.", envois)
		if refus > 0 {
			msg += fmt.Sprintf(" %d refus du jeu.", refus)
			return attenteErr, msg
		}
		if relectureRappel {
			return intervalle, msg
		}
		return t.controle(), msg
	}
	if enAttente {
		if prochain > attenteMax {
			prochain = attenteMax
		}
		return prochain, msgAttente
	}
	if vue > 0 {
		return attenteErr, "La banque est posée sur une lune mais n'a pas pu repartir (voir le journal)."
	}
	return t.controle(), "Aucune banque en vol ni posée sur les lunes choisies."
}

// options calcule, pour chaque autre lune du trajet et chaque vitesse, la durée et le carburant
// estimés (aucune lecture de ressources ni action dans le jeu).
func (t *Tache) construireAEscale(c Cible, flotte ogame.ShipsInfos, carburant int64) bool {
	if t.financer == nil {
		return false
	}
	garderGT := int64(0)
	if NombreVaisseaux(flotte) == flotte.LargeCargo {
		garderGT = 1
	}
	return t.financer(c.ID, c.Coord, carburant, garderGT, flotte)
}

func (t *Tache) options(jeu Jeu, c Cible, coords []ogame.Coordinate, flotte ogame.ShipsInfos) []Option {
	var options []Option
	for _, dest := range coords {
		if MemeLune(dest, c.Coord) {
			continue
		}
		options = append(options, jeu.Vols(c, dest, flotte)...)
	}
	return options
}

// exclurePlusGourmands écarte le vol refusé par manque de deutérium ainsi que tout vol au moins aussi
// gourmand en carburant (ou plus rapide vers la même lune).
func exclurePlusGourmands(options []Option, refuse Option) []Option {
	var out []Option
	for _, o := range options {
		if MemeLune(o.Destination, refuse.Destination) && o.Vitesse >= refuse.Vitesse {
			continue
		}
		if refuse.Carburant > 0 && o.Carburant >= refuse.Carburant {
			continue
		}
		out = append(out, o)
	}
	return out
}

// rapatriement donne, parmi les transports de ressources en route vers la lune, le temps avant l'arrivée
// du dernier et leur nombre.
func rapatriement(etat Etat, lune ogame.Coordinate) (reste time.Duration, n int) {
	for _, v := range etat.Rapatriements {
		if !MemeLune(v.Destination, lune) {
			continue
		}
		n++
		if v.Dans > reste {
			reste = v.Dans
		}
	}
	return
}

func (t *Tache) arret() bool {
	return t.enPause() || !t.param.Actif(Section) || (t.dort() && !t.param.Booleen(Section, CleSommeil))
}

func (t *Tache) erreur(cle, msg string) {
	if d, ok := t.derniereErr[cle]; ok && t.local().Sub(d) < delaiErreurs {
		return
	}
	t.derniereErr[cle] = t.local()
	log.Println(msg)
}

// arrondi : durée lisible à la seconde (« 1h02m03s »).
func arrondi(d time.Duration) string { return d.Round(time.Second).String() }

type etatJSON struct {
	Actif   bool   `json:"actif"`
	Message string `json:"message"`
	Envois  int    `json:"envois"`
}

// Routes ajoute GET /banque/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/banque/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		actif, msg, envois := t.Resume()
		return c.JSON(http.StatusOK, etatJSON{Actif: actif, Message: msg, Envois: envois})
	})
}
