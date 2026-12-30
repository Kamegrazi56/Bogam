// Package expeditions : tâche « Expéditions » de Bogam, sur le modèle de la section Expeditions de
// TBot (ExpeditionsWorker). Le robot envoie des expéditions vers la position 16 (espace lointain)
// du système de chaque planète de départ choisie. La flotte de chaque expédition est celle que
// l'utilisateur écrit : une case par type de vaisseau, le nombre voulu par expédition (case vide = 0).
//
// Différences voulues avec TBot : la tâche n'envoie rien tant qu'aucune planète de départ n'est
// choisie (TBot prend alors la planète qui porte le plus), elle s'arrête pendant le sommeil du robot
// (pas de réglage pour l'ignorer), elle peut suivre un planning de la semaine propre aux expéditions
// (interrupteur éteint par défaut : pas de limite), la flotte n'est jamais calculée ni complétée par le robot (pas de
// plafond de butin, pas de vaisseaux ajoutés), et les emplacements sont partagés avec les autres
// tâches seulement par « emplacements à laisser libres ».
package expeditions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section         = "expeditions"
	CleMaxParDepart = "max_par_depart"
	CleOrigines     = "origines"
	CleDuree        = "duree"
	CleAttenteMin   = "attente_flotte_min"
	CleAttenteMax   = "attente_flotte_max"
	CleToutes       = "attendre_toutes"
	CleMajorite     = "attendre_majorite"
	CleTourMin      = "attente_tour_min"
	CleTourMax      = "attente_tour_max"
	CleRepartir     = "repartir"
	ClePortee       = "repartir_portee"
	CleHasard       = "ordre_aleatoire"
	CleCarburant    = "carburant"
	CleSlotsLibres  = "slots_libres"
	ClePlanning     = "planning_actif" // interrupteur : le planning de la semaine limite les heures d'expédition
	CleSemaine      = "semaine"        // planning de la semaine : plages où les expéditions sont actives (voir pkg/semaine)
)

// prefixeVaisseau : chaque type de vaisseau a une clé « vaisseau_<identifiant> » (nombre par expédition).
const prefixeVaisseau = "vaisseau_"

// QuantiteMax : plus grand nombre accepté dans une case de vaisseau.
const QuantiteMax = 999999999

// PositionExpedition : l'expédition part toujours vers la position 16 du système.
const PositionExpedition = 16

const messageOrigines = "attendu : G:S:P pour une planète, G:S:P lune pour une lune, séparées par « ; » (par exemple 5:63:8 lune ; 5:64:8 lune)"

// ParserOrigines lit la liste des planètes ou lunes de départ. Un texte vide donne une liste vide
// sans erreur (rien n'est choisi). Un même endroit écrit deux fois n'est gardé qu'une fois.
func ParserOrigines(s string) ([]ogame.Coordinate, error) {
	out := []ogame.Coordinate{}
	vu := map[ogame.Coordinate]bool{}
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		typ := ogame.PlanetType
		coord := part
		if i := strings.IndexAny(part, " \t"); i >= 0 {
			suffixe := strings.ToLower(strings.TrimSpace(part[i:]))
			coord = part[:i]
			switch suffixe {
			case "lune", "l":
				typ = ogame.MoonType
			case "planete", "planète", "p":
			default:
				return nil, fmt.Errorf("départ invalide : %q (%s)", part, messageOrigines)
			}
		}
		p := strings.Split(strings.Trim(coord, "[]"), ":")
		if len(p) != 3 {
			return nil, fmt.Errorf("départ invalide : %q (%s)", part, messageOrigines)
		}
		var n [3]int64
		for i := range p {
			v, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
			if err != nil || v < 1 {
				return nil, fmt.Errorf("départ invalide : %q (%s)", part, messageOrigines)
			}
			n[i] = v
		}
		c := ogame.Coordinate{Galaxy: n[0], System: n[1], Position: n[2], Type: typ}
		if !vu[c] {
			vu[c] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// Vaisseau : un type de vaisseau qui peut partir en expédition.
type Vaisseau struct {
	ID  ogame.ID
	Nom string
}

// Vaisseaux : les types de vaisseaux proposés (tous ceux qui volent), dans l'ordre d'affichage.
var Vaisseaux = []Vaisseau{
	{ogame.SmallCargoID, "Petit transporteur"}, {ogame.LargeCargoID, "Grand transporteur"},
	{ogame.LightFighterID, "Chasseur léger"}, {ogame.HeavyFighterID, "Chasseur lourd"},
	{ogame.CruiserID, "Croiseur"}, {ogame.BattleshipID, "Vaisseau de bataille"},
	{ogame.ColonyShipID, "Vaisseau de colonisation"}, {ogame.RecyclerID, "Recycleur"},
	{ogame.EspionageProbeID, "Sonde d'espionnage"}, {ogame.BomberID, "Bombardier"},
	{ogame.DestroyerID, "Destructeur"}, {ogame.DeathstarID, "Étoile de la mort"},
	{ogame.BattlecruiserID, "Traqueur"}, {ogame.ReaperID, "Faucheur"}, {ogame.PathfinderID, "Éclaireur"},
}

// CleVaisseau donne la clé du réglage « nombre par expédition » d'un type de vaisseau.
func CleVaisseau(id ogame.ID) string { return prefixeVaisseau + strconv.FormatInt(int64(id), 10) }

// Cles liste toutes les clés de la section (hors « actif »).
func Cles() []string {
	out := []string{CleOrigines, CleMaxParDepart, CleDuree}
	for _, v := range Vaisseaux {
		out = append(out, CleVaisseau(v.ID))
	}
	return append(out, CleAttenteMin, CleAttenteMax, CleToutes, CleMajorite, CleTourMin, CleTourMax,
		CleRepartir, ClePortee, CleHasard, CleCarburant, CleSlotsLibres, ClePlanning, CleSemaine)
}

// ParserFlotte lit les cases de vaisseaux : le nombre voulu de chaque type, par expédition. Une case
// vide vaut 0 (le type n'est pas dans le résultat). Les espaces et points de séparation sont ignorés.
func ParserFlotte(texte func(cle string) string) (ogame.ShipsInfos, error) {
	var f ogame.ShipsInfos
	for _, v := range Vaisseaux {
		s := strings.NewReplacer(" ", "", ".", "", " ", "").Replace(texte(CleVaisseau(v.ID)))
		if s == "" {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || n > QuantiteMax || strings.HasPrefix(s, "+") {
			return ogame.ShipsInfos{}, fmt.Errorf("%s : nombre invalide (%q), un nombre entier de 0 à %d ou la case vide", v.Nom, s, QuantiteMax)
		}
		if n > 0 {
			f.Set(v.ID, n)
		}
	}
	return f, nil
}

// Total : nombre de vaisseaux de la flotte.
func Total(f ogame.ShipsInfos) int64 {
	var t int64
	for _, v := range Vaisseaux {
		t += f.ByID(v.ID)
	}
	return t
}

// Possibles : nombre d'expéditions (au plus n) qu'on peut envoyer avec les vaisseaux `dispo` quand
// chacune emporte la flotte `voulu`. Il renvoie 0 et la raison du refus s'il manque des vaisseaux
// pour une seule expédition, ou si `voulu` est vide.
func Possibles(dispo, voulu ogame.ShipsInfos, n int64) (int64, string) {
	if n < 1 {
		return 0, "aucune expédition à envoyer"
	}
	if Total(voulu) < 1 {
		return 0, "aucun vaisseau demandé"
	}
	m := n
	for _, v := range Vaisseaux {
		w := voulu.ByID(v.ID)
		if w < 1 {
			continue
		}
		d := dispo.ByID(v.ID)
		if d < w {
			return 0, fmt.Sprintf("%s disponibles : %d, il en faut %d par expédition", v.Nom, d, w)
		}
		if k := d / w; k < m {
			m = k
		}
	}
	return m, ""
}

// Repartition : nombre d'expéditions pour chaque départ (n expéditions, k départs) : n/k pour tous,
// et une de plus pour les premiers.
func Repartition(n, k int) []int {
	if k < 1 {
		return nil
	}
	out := make([]int, k)
	for i := range out {
		out[i] = n / k
	}
	for i := 0; i < n%k; i++ {
		out[i]++
	}
	return out
}

// Systemes choisit les systèmes visés par `n` expéditions parties du système `depart` : tous le même
// quand repartir est faux ; sinon des systèmes différents dans la portée (agrandie si besoin pour
// qu'il y en ait assez), de part et d'autre du départ. `alea(m)` tire un entier de 0 à m-1.
func Systemes(depart int64, n int, repartir bool, portee int, total int64, donut bool, alea func(int) int) []int64 {
	out := make([]int64, 0, n)
	if n < 1 {
		return out
	}
	if !repartir || total < 1 {
		for i := 0; i < n; i++ {
			out = append(out, depart)
		}
		return out
	}
	if portee < 1 {
		portee = 1
	}
	for n > portee*2 {
		portee++
	}
	cand := []int64{}
	for s := depart - int64(portee); s <= depart+int64(portee); s++ {
		v := s
		if donut {
			for v < 1 {
				v += total
			}
			for v > total {
				v -= total
			}
		} else if v < 1 || v > total {
			continue
		}
		dup := false
		for _, c := range cand {
			if c == v {
				dup = true
				break
			}
		}
		if !dup {
			cand = append(cand, v)
		}
	}
	for i := len(cand) - 1; i > 0; i-- { // mélange
		j := alea(i + 1)
		cand[i], cand[j] = cand[j], cand[i]
	}
	for i := 0; i < n; i++ {
		out = append(out, cand[i%len(cand)])
	}
	return out
}
