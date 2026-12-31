package vaisseaux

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
	return fmt.Sprintf("Planète [%d:%d:%d]", p.Coord.Galaxy, p.Coord.System, p.Coord.Position)
}

func (p Planete) cle() [3]int64 { return [3]int64{p.Coord.Galaxy, p.Coord.System, p.Coord.Position} }

// Etat : emplacements de flotte et vaisseaux en vol rattachés à chaque planète.
type Etat struct {
	Utilises, Total int64
	PlacesFonction  func(int64) int64
	EnVol           map[[3]int64]ogame.ShipsInfos
}

// Chantier : ressources, travaux en cours et prérequis de construction sur une planète.
type Chantier struct {
	Ressources        ogame.Resources
	ChantierEnTravaux bool
	Constructibles    map[ogame.ID]bool
}

// Jeu : ce que la tâche fait dans le jeu. Seuls Stationner et Construire agissent.
type Jeu interface {
	Planetes() ([]Planete, error)
	Etat() (Etat, error)
	Vaisseaux(p Planete) (ogame.ShipsInfos, error)
	Production(p Planete) (ogame.ShipsInfos, error)
	Deuterium(p Planete) (int64, error)
	Chantier(p Planete) (Chantier, error)
	Prix(id ogame.ID) (ogame.Resources, error)
	CarburantEtSoute(origine, dest ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) (carburant, soute int64, err error)
	Distance(a, b ogame.Coordinate) int64
	// Stationner envoie des vaisseaux en mission Stationner d'une planète à une autre.
	Stationner(de Planete, vers ogame.Coordinate, ships ogame.ShipsInfos, vitesse ogame.Speed) error
	// Construire met n vaisseaux en production au chantier spatial.
	Construire(sur Planete, id ogame.ID, n int64) error
}

const (
	intervalle   = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	attenteErr   = 5 * time.Minute  // nouvel essai après une erreur
	delaiErreurs = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	maxRefus     = 3                // refus du jeu avant d'arrêter le passage
)

// Tache maintient les nombres cibles de vaisseaux sur les planètes. Elle se lance avec Lancer.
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

	// Lu aussi par la route /vaisseaux/api : protégé par mu (jamais tenu pendant un appel au jeu).
	mu         sync.Mutex
	message    string
	transferes int64
	envois     int
	construits int64
}

func (t *Tache) dire(msg string) { t.mu.Lock(); t.message = msg; t.mu.Unlock() }

// New crée la tâche. dort dit si le robot dort ou est en pause ; il peut être nil.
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

// Regles dit combien de vaisseaux chaque planète doit avoir.
type Regles struct {
	Toutes     bool                            // oui : Commun vaut pour toutes les planètes (hors exclusions)
	Commun     map[ogame.ID]int64              // cases communes (mode « toutes les planètes »)
	ParPlanete map[[3]int64]map[ogame.ID]int64 // cases de chaque planète choisie (mode « planète par planète »)
}

func (r Regles) pour(p Planete) (map[ogame.ID]int64, bool) {
	if r.Toutes {
		return r.Commun, true
	}
	c, ok := r.ParPlanete[p.cle()]
	return c, ok
}

func (r Regles) aQuelqueChose() bool {
	if r.Toutes {
		return len(r.Commun) > 0
	}
	for _, c := range r.ParPlanete {
		if len(c) > 0 {
			return true
		}
	}
	return false
}

func (t *Tache) regles() (Regles, error) {
	r := Regles{Toutes: t.param.Booleen(Section, CleToutes)}
	var err error
	if r.Toutes {
		r.Commun, err = ParserCibles(func(cle string) string { return t.param.Texte(Section, cle) })
	} else {
		r.ParPlanete, err = ParserParPlanete(t.param.Texte(Section, CleParPlanete))
	}
	return r, err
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
		log.Println("Vaisseaux : tâche allumée.")
	}
	if t.dort() {
		t.dire("Le robot dort ou est en pause : aucun transfert ni construction.")
		return
	}
	exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		t.erreur("exclure", "Vaisseaux : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	regles, err := t.regles()
	if err != nil {
		t.erreur("reglages", "Vaisseaux : "+err.Error()+". La tâche ne fait rien.")
		t.dire("Réglage invalide : " + err.Error())
		return
	}
	if !regles.aQuelqueChose() {
		t.Suivi.Depense(0, passage.Aucune)
		if regles.Toutes {
			t.dire("Rien à faire : mode « toutes les planètes » sans aucun nombre à avoir dans les cases communes.")
		} else {
			t.dire("Rien à faire : choisir au moins une planète et un nombre de vaisseaux à avoir dans les réglages.")
		}
		return
	}
	transferer := t.param.Booleen(Section, CleTransferer)
	construire := t.param.Booleen(Section, CleConstruire)
	if !construire {
		t.Suivi.Depense(0, passage.Aucune)
	}
	if !transferer && !construire {
		t.dire("Rien à faire : les transferts en Stationner et la construction sont tous les deux éteints.")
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
	attente, msg := t.passe(jeu, regles, exclus, transferer, construire)
	t.dire(msg)
	t.prochaine = t.local().Add(attente)
}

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

func (t *Tache) vitesse() ogame.Speed {
	v := ogame.Speed(t.param.Entier(Section, CleVitesse) / 10)
	if v < ogame.TenPercent || v > ogame.HundredPercent {
		return ogame.HundredPercent
	}
	return v
}

func (t *Tache) pauseCourte() {
	if t.pause != nil {
		t.pause(time.Duration(1500+rand.Intn(2500)) * time.Millisecond)
	}
}

func (t *Tache) arret() bool { return t.dort() || !t.param.Actif(Section) }

func ordreCoord(a, b [3]int64) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func aManque(m map[ogame.ID]int64) bool {
	for _, n := range m {
		if n > 0 {
			return true
		}
	}
	return false
}

func aManqueVolable(m map[ogame.ID]int64) bool {
	for id, n := range m {
		if n > 0 && id.IsFlyableShip() {
			return true
		}
	}
	return false
}

func lotCommun(manques, surplus map[ogame.ID]int64) ogame.ShipsInfos {
	var lot ogame.ShipsInfos
	for _, v := range Vaisseaux {
		if !v.ID.IsFlyableShip() {
			continue
		}
		m := manques[v.ID]
		s := surplus[v.ID]
		if m > 0 && s > 0 {
			n := m
			if s < n {
				n = s
			}
			lot.Set(v.ID, n)
		}
	}
	return lot
}

// passe fait un passage complet : lecture des flottes et planètes, transferts en Stationner des
// surplus, puis construction au chantier de ce qui manque encore.
func (t *Tache) passe(jeu Jeu, regles Regles, exclus map[[3]int64]bool, transferer, construire bool) (time.Duration, string) {
	if construire {
		t.Suivi.Depense(0, passage.Inconnue)
	}
	incomplet := false
	planetes, err := jeu.Planetes()
	if err != nil {
		t.erreur("planetes", "Vaisseaux : liste des planètes illisible ("+err.Error()+").")
		return attenteErr, "Liste des planètes illisible, nouvel essai dans quelques minutes."
	}
	if len(planetes) == 0 {
		return attenteErr, "Aucune planète connue pour l'instant."
	}
	sort.Slice(planetes, func(i, j int) bool { return ordreCoord(planetes[i].cle(), planetes[j].cle()) })
	connues := map[[3]int64]bool{}
	for _, p := range planetes {
		connues[p.cle()] = true
	}
	for c := range regles.ParPlanete {
		if !connues[c] {
			t.erreur(fmt.Sprintf("inconnue%v", c), fmt.Sprintf("Vaisseaux : [%d:%d:%d] n'est pas une planète du compte : ignorée.", c[0], c[1], c[2]))
		}
	}
	var concernees []Planete
	ciblesParPlanete := map[[3]int64]map[ogame.ID]int64{}
	for _, p := range planetes {
		if exclus[p.cle()] {
			continue
		}
		cibles, ok := regles.pour(p)
		if !ok || len(cibles) == 0 {
			continue
		}
		concernees = append(concernees, p)
		ciblesParPlanete[p.cle()] = cibles
	}
	if len(concernees) == 0 {
		t.Suivi.Depense(0, passage.Aucune)
		return t.intervalleAlea(), "Aucune planète concernée à ce passage."
	}

	etat, err := jeu.Etat()
	if err != nil {
		t.erreur("etat", "Vaisseaux : flottes illisibles ("+err.Error()+").")
		return attenteErr, "Flottes illisibles, nouvel essai dans quelques minutes."
	}

	// Étape 1 : lire les vaisseaux à quai (et la file du chantier seulement si la planète semble en manque).
	manques := map[[3]int64]map[ogame.ID]int64{}
	files := map[ogame.CelestialID]ogame.ShipsInfos{}
	surplus := map[[3]int64]map[ogame.ID]int64{}
	visitees := 0
	for _, p := range concernees {
		if t.arret() {
			return attenteErr, "Arrêt demandé pendant le passage."
		}
		if visitees > 0 {
			t.pauseCourte()
		}
		visitees++
		quai, err := jeu.Vaisseaux(p)
		if err != nil {
			incomplet = true
			t.erreur("vaisseaux"+p.String(), "Vaisseaux : "+p.String()+" illisible ("+err.Error()+").")
			continue
		}
		enVol := etat.EnVol[p.cle()]
		cibles := ciblesParPlanete[p.cle()]
		var enChantier ogame.ShipsInfos
		besoinProd := false
		for id, cible := range cibles {
			if quai.ByID(id)+enVol.ByID(id) < cible {
				besoinProd = true
				break
			}
		}
		if besoinProd {
			enChantier, err = jeu.Production(p)
			if err != nil {
				incomplet = true
				t.erreur("prod"+p.String(), "Vaisseaux : file du chantier de "+p.String()+" illisible ("+err.Error()+").")
				continue
			}
		}
		m, s := CalculerBilan(cibles, quai, enVol, enChantier)
		if len(m) > 0 {
			manques[p.cle()] = m
			files[p.ID] = enChantier
		}
		if len(s) > 0 {
			surplus[p.cle()] = s
		}
	}

	var (
		transferes, construits int64
		envois, refus          int
		sansPlace              bool
		sansDeut               int
		chantiersEnTravaux     int
		sansRessources         int
	)

	// Étape 2 : transferts en Stationner depuis les planètes en surplus (la plus proche d'abord).
	if transferer {
		places := etat.Total - etat.Utilises - int64(t.param.Entier(Section, CleSlotsLibres))
		if etat.PlacesFonction != nil {
			places = etat.PlacesFonction(places)
		}
		vitesse := t.vitesse()
		deutLaisser := int64(t.param.Entier(Section, CleDeutLaisser))
		deutDispo := map[[3]int64]int64{}
		deutLu := map[[3]int64]bool{}
		deutErr := map[[3]int64]bool{}

		for _, dest := range concernees {
			if refus >= maxRefus {
				break
			}
			mDest := manques[dest.cle()]
			if !aManqueVolable(mDest) {
				continue
			}
			var donneurs []Planete
			for _, src := range concernees {
				if src.cle() == dest.cle() {
					continue
				}
				if lotCommun(mDest, surplus[src.cle()]).HasFlyableShips() {
					donneurs = append(donneurs, src)
				}
			}
			sort.Slice(donneurs, func(i, j int) bool {
				di, dj := jeu.Distance(donneurs[i].Coord, dest.Coord), jeu.Distance(donneurs[j].Coord, dest.Coord)
				if di != dj {
					return di < dj
				}
				return ordreCoord(donneurs[i].cle(), donneurs[j].cle())
			})
			for _, src := range donneurs {
				if refus >= maxRefus {
					break
				}
				lot := lotCommun(mDest, surplus[src.cle()])
				if !lot.HasFlyableShips() {
					continue
				}
				fuel, soute, err := jeu.CarburantEtSoute(src.Coord, dest.Coord, lot, vitesse)
				if err != nil {
					t.erreur("carburant"+src.String(), "Vaisseaux : carburant illisible depuis "+src.String()+" ("+err.Error()+").")
					continue
				}
				if soute < fuel {
					// Ex. sonde seule trop loin pour son réservoir : on laisse un donneur plus proche ou la construction prendre le relais.
					continue
				}
				if !deutLu[src.cle()] {
					if t.arret() {
						return attenteErr, "Arrêt demandé pendant le passage."
					}
					t.pauseCourte()
					d, err := jeu.Deuterium(src)
					deutLu[src.cle()] = true
					if err != nil {
						deutErr[src.cle()] = true
						t.erreur("deut"+src.String(), "Vaisseaux : deutérium de "+src.String()+" illisible ("+err.Error()+").")
					} else {
						deutDispo[src.cle()] = d
					}
				}
				if deutErr[src.cle()] {
					continue
				}
				if deutDispo[src.cle()] < fuel+deutLaisser {
					sansDeut++
					t.erreur("manquedeut"+src.String()+dest.String(), fmt.Sprintf("Vaisseaux : pas assez de deutérium sur %s pour envoyer en Stationner vers %s (besoin %d, réserve %d).", src, dest, fuel, deutLaisser))
					continue
				}
				if places <= 0 {
					// Surplus disponible mais plus d'emplacement de flotte libre : on réserve ce lot
					// pour ne pas construire inutilement des vaisseaux qui attendent seulement une place.
					sansPlace = true
					for id, nb := range lot.Iter() {
						mDest[id] -= nb
						surplus[src.cle()][id] -= nb
					}
					continue
				}
				if t.arret() {
					return attenteErr, "Arrêt demandé pendant le passage."
				}
				if err := jeu.Stationner(src, dest.Coord, lot, vitesse); err != nil {
					refus++
					t.erreur("stationner"+src.String()+dest.String(), fmt.Sprintf("Vaisseaux : Stationner de %s vers %s refusé (%v).", src, dest, err))
					continue
				}
				places--
				envois++
				transferes += lot.CountShips()
				deutDispo[src.cle()] -= fuel
				for id, nb := range lot.Iter() {
					mDest[id] -= nb
					surplus[src.cle()][id] -= nb
				}
				log.Printf("Vaisseaux : %s envoyé(s) en Stationner de %s vers %s (vitesse %d %%, carburant %d).", FormatFlotte(lot), src, dest, int(vitesse)*10, fuel)
			}
		}
	}

	// Étape 3 : construction au chantier spatial pour ce qui manque encore.
	prixCache := map[ogame.ID]ogame.Resources{}
	chantiers := map[ogame.CelestialID]Chantier{}
	type commande struct {
		astre ogame.CelestialID
		id    ogame.ID
	}
	refusees := map[commande]bool{}
	if construire && refus < maxRefus {
		maxCons := int64(t.param.Entier(Section, CleMaxConstruire))

		for _, dest := range concernees {
			if refus >= maxRefus {
				break
			}
			mDest := manques[dest.cle()]
			if !aManque(mDest) {
				continue
			}
			if t.arret() {
				return attenteErr, "Arrêt demandé pendant le passage."
			}
			t.pauseCourte()
			ch, err := jeu.Chantier(dest)
			if err != nil {
				t.erreur("chantier"+dest.String(), "Vaisseaux : chantier de "+dest.String()+" illisible ("+err.Error()+").")
				continue
			}
			chantiers[dest.ID] = ch
			if ch.ChantierEnTravaux {
				chantiersEnTravaux++
				continue
			}
			res := ch.Ressources
			for _, v := range Vaisseaux {
				if refus >= maxRefus {
					break
				}
				besoin := mDest[v.ID]
				if besoin <= 0 {
					continue
				}
				if !ch.Constructibles[v.ID] {
					t.erreur(fmt.Sprintf("prerequis-%d-%v", v.ID, dest.cle()), fmt.Sprintf("Vaisseaux : %s non constructible sur %s (prérequis ou classe non remplis).", nomVaisseau(v.ID), dest))
					continue
				}
				prix, ok := prixCache[v.ID]
				if !ok {
					p, err := jeu.Prix(v.ID)
					if err != nil {
						t.erreur(fmt.Sprintf("prix-%d", v.ID), fmt.Sprintf("Vaisseaux : prix de %s illisible (%v).", nomVaisseau(v.ID), err))
						continue
					}
					prix = p
					prixCache[v.ID] = prix
				}
				if prix.Total() <= 0 {
					continue
				}
				n := AConstruire(besoin, maxCons, res.Div(prix))
				if n <= 0 {
					sansRessources++
					continue
				}
				if t.arret() {
					return attenteErr, "Arrêt demandé pendant le passage."
				}
				if err := jeu.Construire(dest, v.ID, n); err != nil {
					refusees[commande{dest.ID, v.ID}] = true
					refus++
					t.erreur(fmt.Sprintf("construire-%d-%v", v.ID, dest.cle()), fmt.Sprintf("Vaisseaux : construction de %d %s refusée sur %s (%v).", n, nomVaisseau(v.ID), dest, err))
					continue
				}
				construits += n
				res = res.Sub(prix.Mul(n))
				mDest[v.ID] -= n
				file := files[dest.ID]
				file.AddShips(v.ID, n)
				files[dest.ID] = file
				log.Printf("Vaisseaux : %d %s mis en production sur %s.", n, nomVaisseau(v.ID), dest)
			}
			ch.Ressources = res
			chantiers[dest.ID] = ch
		}
	}
	if construire {
		var liste []passage.Objectif
		for _, p := range concernees {
			ch, lu := chantiers[p.ID]
			file := files[p.ID]
			for _, v := range Vaisseaux {
				manque := manques[p.cle()][v.ID]
				if manque <= 0 {
					continue
				}
				cible := ciblesParPlanete[p.cle()][v.ID]
				o := passage.Objectif{Astre: p.ID, ID: v.ID, Nom: v.Nom, Acquis: cible - manque, File: file.ByID(v.ID), Cible: cible}
				switch {
				case refusees[commande{p.ID, v.ID}]:
					o.Motif = "Lancement refusé"
				case !lu:
					o.Motif = "Chantier à vérifier"
				case ch.ChantierEnTravaux:
					o.Motif = "Chantier occupé"
				case !ch.Constructibles[v.ID]:
					o.Motif = "Prérequis ou classe manquants"
				default:
					o.Financement(prixCache[v.ID], ch.Ressources)
				}
				liste = append(liste, o)
			}
		}
		if incomplet {
			t.Suivi.Depense(0, passage.Inconnue, liste...)
		} else {
			t.Suivi.Objectifs(0, liste)
		}
	}
	t.mu.Lock()
	t.transferes += transferes
	t.envois += envois
	t.construits += construits
	t.mu.Unlock()

	msg := fmt.Sprintf("%d vaisseau(x) envoyé(s) en Stationner (%d vol(s)), %d vaisseau(x) mis en production à ce passage.", transferes, envois, construits)
	if sansPlace {
		msg += " Plus d'emplacement de flotte libre pour certains transferts."
	}
	if sansDeut > 0 {
		msg += fmt.Sprintf(" %d transfert(s) impossible(s) faute de deutérium.", sansDeut)
	}
	if chantiersEnTravaux > 0 {
		msg += fmt.Sprintf(" %d planète(s) avec chantier ou nanites en travaux.", chantiersEnTravaux)
	}
	if sansRessources > 0 {
		msg += " Ressources insuffisantes sur place pour certains vaisseaux."
	}
	if refus > 0 {
		msg += fmt.Sprintf(" %d refus du jeu.", refus)
	}
	if refus >= maxRefus {
		msg += " Trop de refus, arrêt jusqu'au prochain contrôle."
	}
	return t.intervalleAlea(), msg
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
	Transferes int64  `json:"transferes"`
	Envois     int    `json:"envois"`
	Construits int64  `json:"construits"`
}

// Routes ajoute GET /vaisseaux/api : l'état de la tâche (lecture seule).
func (t *Tache) Routes(e *echo.Echo) {
	e.GET("/vaisseaux/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		t.mu.Lock()
		s := etatJSON{
			Actif:      t.param.Actif(Section),
			Message:    t.message,
			Transferes: t.transferes,
			Envois:     t.envois,
			Construits: t.construits,
		}
		t.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
