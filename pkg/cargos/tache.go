package cargos

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/banque"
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

func (c Cible) cle() [3]int64 { return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position} }

// Inventaire est ce que le jeu dit d'une planète ou d'une lune à l'instant du contrôle.
type Inventaire struct {
	File              ogame.ShipsInfos
	PetitsCargos      int64
	GrandsCargos      int64
	CapaciteFlotte    int64 // capacité de chargement de tous les vaisseaux présents
	Ressources        ogame.Resources
	ProductionEnCours bool // la file du chantier spatial n'est pas vide
	ChantierEnTravaux bool // chantier spatial ou usine de nanites en cours d'amélioration
}

// VolBanque est une banque en vol (flotte « Stationner » de lune à lune) : la lune où elle arrive et le
// temps qui restait avant son arrivée au moment de la lecture.
type VolBanque struct {
	ID          ogame.FleetID
	Manuel      bool
	Destination ogame.Coordinate
	Dans        time.Duration
}

// Etat : emplacements de flotte, transports chargés en route (vol aller) vers chaque destination et
// banques en vol.
type Etat struct {
	Utilises, Total int64
	PlacesFonction  func(int64) int64
	Transports      []ogame.Coordinate
	Banques         []VolBanque
}

// Jeu : ce que la tâche fait dans le jeu. Seuls Construire et Envoyer agissent.
type Jeu interface {
	Cibles() ([]Cible, error)
	Etat() (Etat, error)
	Inventaire(c Cible) (Inventaire, error)
	// CapaciteCargo : capacité d'un cargo, avec les recherches et bonus du compte.
	CapaciteCargo(grands bool) (int64, error)
	// PrixCargo : prix d'un cargo.
	PrixCargo(grands bool) (ogame.Resources, error)
	// Carburant : deutérium consommé par un vol de n cargos à cette vitesse (aucune action dans le jeu).
	Carburant(origine, dest ogame.Coordinate, grands bool, n int64, vitesse ogame.Speed) int64
	// Duree : durée du vol des cargos à cette vitesse (calcul local, sans appel au jeu).
	Duree(origine, dest ogame.Coordinate, grands bool, vitesse ogame.Speed) time.Duration
	// DureeExacte : comme Duree, avec les systèmes que le jeu saute (un appel au jeu : à n'utiliser que pour vérifier).
	DureeExacte(origine, dest ogame.Coordinate, grands bool, vitesse ogame.Speed) time.Duration
	Distance(a, b ogame.Coordinate) int64
	// Construire met n cargos en production : dépense de vraies ressources.
	Construire(c Cible, grands bool, n int64) error
	// Envoyer envoie n cargos chargés en transport vers dest, à cette vitesse.
	Envoyer(c Cible, dest ogame.Coordinate, grands bool, n int64, charge ogame.Resources, vitesse ogame.Speed) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
)

// Tache construit des cargos et rapatrie les ressources. Elle se lance avec Lancer.
type Tache struct {
	Suivi passage.Suivi
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	dort  func() bool
	local func() time.Time
	pause func(time.Duration)

	// Utilisés seulement par la goroutine de Controler (pas de verrou) :
	prochaine   time.Time
	derniereErr map[string]time.Time
	etaitActif  bool

	// Lu aussi par la route /cargos/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	message    string
	construits int64
	envois     int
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

// Controler fait un tour : un passage si l'heure du prochain contrôle est arrivée.
func (t *Tache) Controler() { t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.param.Actif(Section) {
		t.Suivi.ReinitialiserDepenses()
		t.dire("Tâche éteinte.")
		t.etaitActif = false
		t.prochaine = time.Time{}
		return
	}
	if !t.etaitActif {
		t.etaitActif = true
		log.Println("Cargos : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort : aucun cargo ni transport pendant le sommeil.")
		return
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Cargos : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	cible, okCible, err := ParserCible(t.param.Texte(Section, CleCible), t.param.Booleen(Section, CleCibleLune))
	if err != nil {
		t.erreur("cible", "Cargos : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	garder := int64(t.param.Entier(Section, CleGarder))
	if garder <= 0 {
		t.Suivi.Depense(0, passage.Aucune)
	}
	suivre := t.param.Booleen(Section, CleSuivreBanque)
	if suivre {
		okCible = false // la cible est la lune où arrive la banque : le réglage « cible » ne sert pas
	}
	if garder <= 0 && !okCible && !suivre {
		t.dire("Rien à faire : choisir un nombre de cargos à avoir (construction) ou une cible (rapatriement) dans les réglages.")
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
	attente, msg := t.passe(jeu, exclus, cible, okCible, garder, suivre)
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

func nbCargos(inv Inventaire, grands bool) int64 {
	if grands {
		return inv.GrandsCargos
	}
	return inv.PetitsCargos
}

func nomCargo(grands bool) string {
	if grands {
		return "grand(s) transporteur(s)"
	}
	return "petit(s) transporteur(s)"
}

// versCible dit si un transport chargé est déjà en route vers cette planète ou lune.
func versCible(e Etat, c Cible) bool {
	for _, d := range e.Transports {
		if d.Galaxy == c.Coord.Galaxy && d.System == c.Coord.System && d.Position == c.Coord.Position &&
			(d.Type == ogame.MoonType) == c.Lune {
			return true
		}
	}
	return false
}

// passe fait un passage. Elle renvoie le délai avant le prochain et un message.
func (t *Tache) passe(jeu Jeu, exclus map[[3]int64]bool, cible ogame.Coordinate, okCible bool, garder int64, suivre bool) (time.Duration, string) {
	if garder > 0 {
		t.Suivi.Depense(0, passage.Inconnue)
	}
	var liste []passage.Objectif
	incomplet := false
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Cargos : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	if len(cibles) == 0 {
		return attenteErr, "Aucune planète connue pour l'instant."
	}
	etat, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Cargos : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Lecture des flottes : " + err.Error()
	}
	grands := t.param.Booleen(Section, CleGrands)
	var capUnit int64
	var prix ogame.Resources
	lu := t.local() // moment où les flottes ont été lues : les « Dans » des banques partent de là
	vols := t.volsBanque(etat, suivre)
	if garder > 0 || okCible || len(vols) > 0 {
		if capUnit, err = jeu.CapaciteCargo(grands); err != nil || capUnit <= 0 {
			t.erreur("capacite", fmt.Sprintf("Cargos : capacité d'un cargo illisible (%v).", err))
			return attenteErr, "Capacité d'un cargo illisible, nouvel essai dans quelques minutes."
		}
	}
	if garder > 0 {
		if prix, err = jeu.PrixCargo(grands); err != nil {
			t.erreur("prix", "Cargos : prix d'un cargo illisible ("+err.Error()+").")
			return attenteErr, "Prix d'un cargo illisible, nouvel essai dans quelques minutes."
		}
	}
	if t.param.Booleen(Section, CleHasard) {
		rand.Shuffle(len(cibles), func(i, j int) { cibles[i], cibles[j] = cibles[j], cibles[i] })
	} else if okCible && !suivre {
		sort.SliceStable(cibles, func(i, j int) bool {
			return jeu.Distance(cibles[i].Coord, cible) < jeu.Distance(cibles[j].Coord, cible)
		})
	}
	places := etat.Total - etat.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))
	if etat.PlacesFonction != nil {
		places = etat.PlacesFonction(places)
	}
	var (
		construits, envois, refus int64
		ressEnvoyees              ogame.Resources
		visitees                  int
		sansPlace                 bool
		tropTot, tropTard         int
	)
	for _, c := range cibles {
		if exclus[c.cle()] {
			continue
		}
		estCible := okCible && c.cle() == [3]int64{cible.Galaxy, cible.System, cible.Position} && c.Lune == (cible.Type == ogame.MoonType)
		construire := garder > 0 && !(c.Lune && t.param.Booleen(Section, CleSansLunesBuild))
		rapatrier := (okCible && !estCible || len(vols) > 0) && !(c.Lune && t.param.Booleen(Section, CleSansLunesRapatr))
		if !construire && !rapatrier {
			continue
		}
		if t.param.Booleen(Section, CleSauterSiTransport) && versCible(etat, c) {
			incomplet = incomplet || construire
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if visitees > 0 {
			t.pauseCourte()
		}
		visitees++
		inv, err := jeu.Inventaire(c)
		if err != nil {
			incomplet = incomplet || construire
			t.erreur("inventaire"+c.String(), "Cargos : "+c.String()+" illisible ("+err.Error()+").")
			continue
		}
		var commandes int64
		refuse := false
		if construire && !inv.ProductionEnCours && !inv.ChantierEnTravaux {
			n := ACons(garder, nbCargos(inv, grands), inv.CapaciteFlotte, inv.Ressources.Total(), capUnit,
				t.param.Booleen(Section, CleLimiter), int64(t.param.Entier(Section, CleParPassage)), inv.Ressources.Div(prix))
			if n > 0 {
				if err := jeu.Construire(c, grands, n); err != nil {
					refuse = true
					refus++
					t.erreur("construire"+c.String(), fmt.Sprintf("Cargos : construction de %d %s refusée sur %s (%v).", n, nomCargo(grands), c, err))
				} else {
					construits += n
					commandes = n
					inv.Ressources = inv.Ressources.Sub(prix.Mul(n))
					log.Printf("Cargos : %d %s mis en production sur %s.", n, nomCargo(grands), c)
				}
			}
		}
		if construire {
			enFile := commandes + inv.File.ByID(idCargo(grands))
			deja := nbCargos(inv, grands) + enFile
			reste := ACons(garder, deja, inv.CapaciteFlotte+enFile*capUnit, inv.Ressources.Total(), capUnit, t.param.Booleen(Section, CleLimiter), garder, garder)
			if reste > 0 && t.param.Entier(Section, CleParPassage) > 0 {
				nom := "Petit transporteur"
				if grands {
					nom = "Grand transporteur"
				}
				o := passage.Objectif{Astre: c.ID, ID: idCargo(grands), Nom: nom, Acquis: deja, File: enFile, Cible: deja + reste}
				if refuse {
					o.Motif = "Lancement refusé"
				} else if inv.ChantierEnTravaux || inv.ProductionEnCours || commandes > 0 {
					o.Motif = "Chantier occupé"
				} else {
					o.Financement(prix, inv.Ressources)
				}
				liste = append(liste, o)
			}
		}
		if refus >= maxRefus {
			break
		}
		if !rapatrier {
			continue
		}
		if places <= 0 {
			sansPlace = true
			continue
		}
		laisser := int64(t.param.Entier(Section, CleDeutLaisser))
		if t.param.Booleen(Section, CleDeutLunesSeules) && !c.Lune {
			laisser = 0
		}
		dest, vitesse := cible, ogame.HundredPercent
		var charge Charge
		var ok bool
		if len(vols) > 0 {
			// Mode « suivre la banque » : la cible est la lune où la banque arrive, à une vitesse qui fait
			// arriver les cargos juste avant elle. Le calage dépend de la durée, pas du nombre de cargos.
			var raison int
			dest, vitesse, raison = t.calerSurBanque(jeu, c, grands, vols, lu)
			if raison != calageOK {
				if raison == calageTropTot {
					tropTot++
				} else {
					tropTard++
				}
				continue
			}
		}
		charge, ok, _ = Plan(inv.Ressources, laisser, int64(t.param.Entier(Section, CleRessourcesMin)), nbCargos(inv, grands), capUnit,
			func(n int64) int64 { return jeu.Carburant(c.Coord, dest, grands, n, vitesse) })
		if !ok {
			continue
		}
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if len(vols) == 1 && vols[0].Manuel {
			actualise, err := jeu.Etat()
			if err != nil || len(actualise.Banques) != 1 || actualise.Banques[0].ID != vols[0].ID {
				return attenteErr, "La banque doit être identifiée à nouveau avant le rapatriement."
			}
			nouvelleDest, nouvelleVitesse, raison := t.calerSurBanque(jeu, c, grands, actualise.Banques, t.local())
			if raison != calageOK || nouvelleDest != dest || nouvelleVitesse != vitesse {
				return attenteErr, "Le vol de la banque a changé. Recalcul du rapatriement."
			}
		}
		if err := jeu.Envoyer(c, dest, grands, charge.Cargos, charge.Ressources, vitesse); err != nil {
			refus++
			t.erreur("envoi"+c.String(), fmt.Sprintf("Cargos : envoi depuis %s vers [%d:%d:%d] refusé (%v).", c, dest.Galaxy, dest.System, dest.Position, err))
			if refus >= maxRefus {
				break
			}
			continue
		}
		places--
		envois++
		ressEnvoyees = ressEnvoyees.Add(charge.Ressources)
		log.Printf("Cargos : %d %s envoyé(s) de %s vers [%d:%d:%d] (vitesse %d %%) avec %s.", charge.Cargos, nomCargo(grands), c, dest.Galaxy, dest.System, dest.Position, int(vitesse)*10, charge.Ressources)
	}
	if incomplet {
		t.Suivi.Depense(0, passage.Inconnue, liste...)
	} else {
		t.Suivi.Objectifs(0, liste)
	}
	t.mu.Lock()
	t.construits += construits
	t.envois += int(envois)
	t.mu.Unlock()
	msg := fmt.Sprintf("%d cargo(s) mis en production, %d envoi(s) de ressources à ce passage (%d métal, %d cristal, %d deutérium).",
		construits, envois, ressEnvoyees.Metal, ressEnvoyees.Crystal, ressEnvoyees.Deuterium)
	if sansPlace {
		msg += " Plus d'emplacement de flotte libre pour le reste."
	}
	if suivre && len(vols) == 0 {
		msg += " Mode banque : aucune banque en vol vers les lunes de la tâche Banque, aucun rapatriement."
	}
	if tropTot > 0 {
		msg += fmt.Sprintf(" Banque : %d planète(s) ou lune(s) attendent (cargos trop en avance, même à 10 %%).", tropTot)
	}
	if tropTard > 0 {
		msg += fmt.Sprintf(" Banque : %d planète(s) ou lune(s) ne peuvent pas arriver avant la banque.", tropTard)
	}
	if refus > 0 {
		msg += fmt.Sprintf(" %d refus du jeu.", refus)
	}
	if refus >= maxRefus {
		msg += " Trop de refus, arrêt jusqu'au prochain contrôle."
	}
	return t.intervalleAlea(), msg
}

// Raisons d'un calage sur la banque.
const (
	calageOK = iota
	calageTropTot
	calageTropTard
)

// volsBanque donne les banques en vol vers une lune de la tâche Banque (liste vide si le mode « suivre
// la banque » est éteint ou si la liste des lunes est illisible).
func (t *Tache) volsBanque(etat Etat, suivre bool) []VolBanque {
	if !suivre {
		return nil
	}
	lunes, err := banque.ParserLunes(t.param.Texte(banque.Section, banque.CleLunes))
	if err != nil {
		t.erreur("banque-lunes", "Cargos : lunes de la banque illisibles ("+err.Error()+"), aucun rapatriement vers la banque.")
		return nil
	}
	var out []VolBanque
	for _, v := range etat.Banques {
		if v.Manuel || banque.DansListe(lunes, v.Destination) {
			out = append(out, v)
		}
	}
	return out
}

// calerSurBanque choisit, parmi les banques en vol, celle dont les cargos de c peuvent arriver le plus
// près de l'arrivée (mais avant), avec la vitesse qui convient. Il renvoie la lune d'arrivée de cette
// banque, la vitesse, et calageOK ; sinon calageTropTot (il faudra attendre) ou calageTropTard.
func (t *Tache) calerSurBanque(jeu Jeu, c Cible, grands bool, vols []VolBanque, lu time.Time) (ogame.Coordinate, ogame.Speed, int) {
	ecartMax := time.Duration(t.param.Entier(Section, CleEcartBanque)) * time.Minute
	var (
		dest   ogame.Coordinate
		vit    ogame.Speed
		avance time.Duration
		trouve bool
		raison = calageTropTard
	)
	for _, v := range vols {
		if c.Coord.Type == v.Destination.Type && c.cle() == [3]int64{v.Destination.Galaxy, v.Destination.System, v.Destination.Position} {
			continue // la banque arrive ici : rien à faire venir de cette lune
		}
		restant := v.Dans - t.local().Sub(lu)
		duree := func(s ogame.Speed) time.Duration { return jeu.Duree(c.Coord, v.Destination, grands, s) }
		vitesse, a, ok := VitesseBanque(restant, duree, ecartMax)
		if !ok {
			// Trop tôt = les cargos arriveraient avant, même à 10 % : on attendra un prochain passage.
			if restant-duree(ogame.TenPercent) > ecartMax {
				raison = calageTropTot
			}
			continue
		}
		// Vérification avec la durée exacte du jeu, à la vitesse choisie.
		if e := restant - jeu.DureeExacte(c.Coord, v.Destination, grands, vitesse); e < MargeBanque || e > ecartMax {
			continue
		}
		if !trouve || a < avance {
			dest, vit, avance, trouve = v.Destination, vitesse, a, true
		}
	}
	if !trouve {
		return ogame.Coordinate{}, 0, raison
	}
	return dest, vit, calageOK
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
	Construits int64  `json:"construits"`
	Envois     int    `json:"envois"`
}

// Routes ajoute GET /cargos/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/cargos/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etatJSON{Actif: t.param.Actif(Section), Message: t.message, Construits: t.construits, Envois: t.envois}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
