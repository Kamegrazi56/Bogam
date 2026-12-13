package transport

import (
	"fmt"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Source identifie la tâche qui demande un transport ou une construction.
type Source string

const (
	SourceConstruire Source = "construire"
	SourceBatiments  Source = "batiments"
)

// NomSource renvoie le nom lisible de la source pour les messages et journaux.
func NomSource(s Source) string {
	switch s {
	case SourceConstruire:
		return "Construire"
	case SourceBatiments:
		return "Bâtiments"
	default:
		return string(s)
	}
}

// Intention déclare une construction en attente ou prête sur une planète (jamais une lune),
// utilisée pour arbitrer la priorité entre Construire et Bâtiments.
type Intention struct {
	ID                string
	Source            Source
	Planete           Planete
	Nom               string
	Cout              ogame.Resources
	OccupeBatiment    bool // vrai si la construction utilise la file des bâtiments ordinaires
	SurPlaceSeulement bool // vrai si cette intention n'utilise pas de transport entre planètes
	Maj               time.Time
}

// Reservation protège les ressources, cargos ou la file de bâtiment engagés par un transport en route.
type Reservation struct {
	ID             string
	Source         Source
	CibleID        ogame.CelestialID
	OccupeBatiment bool
	Ressources     map[ogame.CelestialID]ogame.Resources
	Cargos         map[ogame.CelestialID]int64
}

// Candidat décrit une construction évaluée par la règle de priorité.
type Candidat struct {
	Source  Source
	Planete Planete
	Nom     string
	Cout    ogame.Resources
	Payable bool
}

// Decision est le résultat de l'arbitrage de priorité entre Construire et Bâtiments.
type Decision struct {
	Autorise bool
	Gagnant  Candidat
	Raison   string
}

// ChoisirPrioritaire applique la règle de priorité décidée avec l'utilisateur :
//  1. La première construction payable (ressources + transport disponibles) part ; une construction
//     non payable ne bloque jamais l'autre.
//  2. En cas d'égalité (plusieurs constructions payables en même temps), celle qui consomme le plus
//     de ressources (total métal + cristal + deutérium) passe devant.
//  3. En cas de coût total strictement identique, Construire passe devant Bâtiments.
func ChoisirPrioritaire(candidats []Candidat) (Candidat, bool) {
	var best Candidat
	trouve := false
	for _, c := range candidats {
		if !c.Payable || EstLune(c.Planete.Coord) || !Positif(c.Cout) {
			continue
		}
		if !trouve {
			best, trouve = c, true
			continue
		}
		ct, bt := Total(c.Cout), Total(best.Cout)
		if ct > bt || (ct == bt && c.Source == SourceConstruire && best.Source != SourceConstruire) {
			best = c
		}
	}
	return best, trouve
}

// Coordinateur coordonne Construire et Bâtiments :
//   - sérialisation des envois (jamais deux envois concurrents sur les mêmes ressources/cargos) ;
//   - réservations des livraisons en vol (ressources attendues sur la cible et file bâtiment) ;
//   - arbitrage de priorité (premier payable, puis le plus coûteux en métal + cristal + deutérium).
type Coordinateur struct {
	mu           sync.Mutex
	envoiActif   Source
	reservations map[string]Reservation
	intentions   map[Source][]Intention
	reveils      map[Source]func()
}

// NewCoordinateur crée un coordinateur vide partagé entre Construire et Bâtiments.
func NewCoordinateur() *Coordinateur {
	return &Coordinateur{
		reservations: map[string]Reservation{},
		intentions:   map[Source][]Intention{},
		reveils:      map[Source]func(){},
	}
}

// AcquerirEnvoi prend le verrou d'envoi sans bloquer. Renvoie faux si l'autre tâche est déjà en
// train de vérifier les stocks et d'envoyer des cargos.
func (c *Coordinateur) AcquerirEnvoi(src Source) bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.envoiActif != "" && c.envoiActif != src {
		return false
	}
	c.envoiActif = src
	return true
}

// LibererEnvoi relâche le verrou d'envoi pris par src.
func (c *Coordinateur) LibererEnvoi(src Source) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.envoiActif == src {
		c.envoiActif = ""
	}
	c.mu.Unlock()
}

// EnvoiEnCours renvoie la source qui tient actuellement le verrou d'envoi (vide si libre).
func (c *Coordinateur) EnvoiEnCours() Source {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.envoiActif
}

// Reserver enregistre ou met à jour une réservation active (ex. livraison en route vers une planète).
func (c *Coordinateur) Reserver(r Reservation) {
	if c == nil || r.ID == "" {
		return
	}
	c.mu.Lock()
	c.reservations[r.ID] = cloneReservation(r)
	c.mu.Unlock()
}

// Liberer supprime une réservation par son identifiant.
func (c *Coordinateur) Liberer(id string) {
	if c == nil || id == "" {
		return
	}
	c.mu.Lock()
	delete(c.reservations, id)
	c.mu.Unlock()
}

// RemplacerReservations remplace toutes les réservations de src par liste (évite toute fuite).
func (c *Coordinateur) RemplacerReservations(src Source, liste []Reservation) {
	if c == nil {
		return
	}
	c.mu.Lock()
	for id, r := range c.reservations {
		if r.Source == src {
			delete(c.reservations, id)
		}
	}
	for _, r := range liste {
		if r.ID == "" {
			continue
		}
		r.Source = src
		c.reservations[r.ID] = cloneReservation(r)
	}
	c.mu.Unlock()
}

func cloneReservation(r Reservation) Reservation {
	cp := r
	if len(r.Ressources) > 0 {
		cp.Ressources = make(map[ogame.CelestialID]ogame.Resources, len(r.Ressources))
		for k, v := range r.Ressources {
			cp.Ressources[k] = Res3(v)
		}
	}
	if len(r.Cargos) > 0 {
		cp.Cargos = make(map[ogame.CelestialID]int64, len(r.Cargos))
		for k, v := range r.Cargos {
			cp.Cargos[k] = v
		}
	}
	return cp
}

// RessourcesReservees additionne les ressources réservées sur planeteID (hors exclureID).
func (c *Coordinateur) RessourcesReservees(planeteID ogame.CelestialID, exclureID string) ogame.Resources {
	if c == nil {
		return ogame.Resources{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ressourcesReserveesVerrou(planeteID, exclureID)
}

func (c *Coordinateur) ressourcesReserveesVerrou(planeteID ogame.CelestialID, exclureID string) ogame.Resources {
	var sum ogame.Resources
	for id, r := range c.reservations {
		if id == exclureID {
			continue
		}
		if res, ok := r.Ressources[planeteID]; ok {
			sum.Metal += res.Metal
			sum.Crystal += res.Crystal
			sum.Deuterium += res.Deuterium
		}
	}
	return sum
}

// CargosReserves additionne les grands transporteurs réservés sur planeteID (hors exclureID).
func (c *Coordinateur) CargosReserves(planeteID ogame.CelestialID, exclureID string) int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cargosReservesVerrou(planeteID, exclureID)
}

func (c *Coordinateur) cargosReservesVerrou(planeteID ogame.CelestialID, exclureID string) int64 {
	var sum int64
	for id, r := range c.reservations {
		if id == exclureID {
			continue
		}
		sum += r.Cargos[planeteID]
	}
	return sum
}

// BatimentReserve dit si la file des bâtiments de planeteID est déjà réservée par une livraison en vol.
func (c *Coordinateur) BatimentReserve(planeteID ogame.CelestialID, exclureID string) (Source, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.batimentReserveVerrou(planeteID, exclureID)
}

func (c *Coordinateur) batimentReserveVerrou(planeteID ogame.CelestialID, exclureID string) (Source, bool) {
	for id, r := range c.reservations {
		if id == exclureID {
			continue
		}
		if r.OccupeBatiment && r.CibleID == planeteID {
			return r.Source, true
		}
	}
	return "", false
}

// AppliquerReservations renvoie une copie de donneurs dont les ressources et grands transporteurs
// déjà réservés (hors exclureID) ont été soustraits. Les lunes sont toujours écartées.
func (c *Coordinateur) AppliquerReservations(exclureID string, donneurs []Donneur) []Donneur {
	if c == nil {
		out := make([]Donneur, 0, len(donneurs))
		for _, d := range donneurs {
			if !EstLune(d.Planete.Coord) {
				out = append(out, d)
			}
		}
		return out
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.appliquerReservationsVerrou(exclureID, donneurs)
}

func (c *Coordinateur) appliquerReservationsVerrou(exclureID string, donneurs []Donneur) []Donneur {
	out := make([]Donneur, 0, len(donneurs))
	for _, d := range donneurs {
		if EstLune(d.Planete.Coord) {
			continue
		}
		cp := d
		cp.Ressources = Deduit(d.Ressources, c.ressourcesReserveesVerrou(d.Planete.ID, exclureID))
		cp.Cargos = d.Cargos - c.cargosReservesVerrou(d.Planete.ID, exclureID)
		if cp.Cargos < 0 {
			cp.Cargos = 0
		}
		out = append(out, cp)
	}
	return out
}

// DefinirIntentions remplace les intentions en attente déclarées par src. Les lunes sont ignorées.
func (c *Coordinateur) DefinirIntentions(src Source, liste []Intention) {
	if c == nil {
		return
	}
	propre := make([]Intention, 0, len(liste))
	for _, it := range liste {
		if EstLune(it.Planete.Coord) || !Positif(it.Cout) {
			continue
		}
		it.Source = src
		it.Cout = Res3(it.Cout)
		propre = append(propre, it)
	}
	c.mu.Lock()
	if len(propre) == 0 {
		delete(c.intentions, src)
	} else {
		c.intentions[src] = propre
	}
	c.mu.Unlock()
}

// EnregistrerReveil associe à src une fonction appelée sans blocage quand src gagne l'arbitrage
// contre l'autre tâche, afin qu'elle réagisse aussitôt.
func (c *Coordinateur) EnregistrerReveil(src Source, fn func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if fn == nil {
		delete(c.reveils, src)
	} else {
		c.reveils[src] = fn
	}
	c.mu.Unlock()
}

func autreSource(src Source) Source {
	if src == SourceConstruire {
		return SourceBatiments
	}
	return SourceConstruire
}

func peutBattre(autre Intention, demSource Source, demCout ogame.Resources) bool {
	at, dt := Total(autre.Cout), Total(demCout)
	if at > dt {
		return true
	}
	return at == dt && autre.Source == SourceConstruire && demSource != SourceConstruire
}

// AutrePlusCouteux indique si l'autre tâche a déclaré au moins une intention susceptible de passer
// devant (src, cout) en cas d'égalité de solvabilité. Permet d'éviter toute lecture réseau inutile
// dans le cas courant.
func (c *Coordinateur) AutrePlusCouteux(src Source, cout ogame.Resources) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, it := range c.intentions[autreSource(src)] {
		if peutBattre(it, src, cout) {
			return true
		}
	}
	return false
}

// Arbitrer compare le candidat demandeur aux intentions déclarées par l'autre tâche avec le même
// cliché de stocks planétaires (après soustraction des réservations actives).
//
// Si l'autre tâche dispose d'une construction actuellement payable qui consomme davantage de
// ressources (ou autant pour Construire face à Bâtiments), Arbitrer renvoie Autorise=false et
// réveille l'autre tâche. Si l'autre tâche n'est pas payable, le demandeur passe aussitôt.
func (c *Coordinateur) Arbitrer(dem Candidat, donneurs []Donneur, calc Calculs, exclureResID string) Decision {
	if EstLune(dem.Planete.Coord) {
		return Decision{Autorise: false, Raison: "les échanges de ressources ne s'appliquent pas aux lunes"}
	}
	if !dem.Payable {
		return Decision{Autorise: false, Raison: "construction non payable"}
	}
	if c == nil {
		return Decision{Autorise: true, Gagnant: dem}
	}

	c.mu.Lock()
	donneursLibres := c.appliquerReservationsVerrou(exclureResID, donneurs)
	autres := append([]Intention(nil), c.intentions[autreSource(dem.Source)]...)
	batimentsRes := map[ogame.CelestialID]bool{}
	for id, r := range c.reservations {
		if id != exclureResID && r.OccupeBatiment {
			batimentsRes[r.CibleID] = true
		}
	}
	reveils := map[Source]func(){}
	for k, v := range c.reveils {
		reveils[k] = v
	}
	c.mu.Unlock()

	parID := make(map[ogame.CelestialID]Donneur, len(donneursLibres))
	for _, d := range donneursLibres {
		parID[d.Planete.ID] = d
	}

	candidats := []Candidat{dem}
	for _, it := range autres {
		if !peutBattre(it, dem.Source, dem.Cout) {
			continue
		}
		if it.OccupeBatiment && batimentsRes[it.Planete.ID] {
			continue
		}
		// Résoudre la planète complète depuis donneursLibres (utile notamment après un redémarrage
		// où le plan Construire rechargé depuis disque n'a pas encore les coordonnées en mémoire).
		dCible, ok := parID[it.Planete.ID]
		if !ok {
			continue
		}
		planete := it.Planete
		if planete.Coord.Galaxy == 0 {
			planete = dCible.Planete
		}
		if EstLune(planete.Coord) {
			continue
		}
		payable := false
		if it.SurPlaceSeulement {
			payable = !Positif(Manque(it.Cout, dCible.Ressources))
		} else {
			payable = SimulerEnvois(planete, it.Cout, donneursLibres, calc).Couvert
		}
		if payable {
			candidats = append(candidats, Candidat{
				Source:  it.Source,
				Planete: planete,
				Nom:     it.Nom,
				Cout:    it.Cout,
				Payable: true,
			})
		}
	}

	gagnant, ok := ChoisirPrioritaire(candidats)
	if !ok || gagnant.Source == dem.Source {
		return Decision{Autorise: true, Gagnant: dem}
	}
	if fn := reveils[gagnant.Source]; fn != nil {
		fn()
	}
	return Decision{
		Autorise: false,
		Gagnant:  gagnant,
		Raison: fmt.Sprintf("priorité à %s (%s sur %s, %s ressources)",
			NomSource(gagnant.Source), gagnant.Nom, NomCoord(gagnant.Planete), Milliers(Total(gagnant.Cout))),
	}
}
