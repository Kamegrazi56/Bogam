// Package expeditions : tâche « Expéditions » de Bogam, sur le modèle de la section Expeditions de
// TBot (ExpeditionsWorker). Le robot envoie des expéditions vers la position 16 (espace lointain)
// du système de chaque planète de départ choisie, avec un vaisseau principal (celui qui porte le
// butin), un vaisseau secondaire facultatif, et quelques vaisseaux en plus comme TBot (une sonde,
// un vaisseau militaire, un éclaireur).
//
// Différences voulues avec TBot : la tâche n'envoie rien tant qu'aucune planète de départ n'est
// choisie (TBot prend alors la planète qui porte le plus), elle s'arrête pendant le sommeil du robot
// (pas de réglage pour l'ignorer), il n'y a pas de liste manuelle de vaisseaux, et les emplacements
// sont partagés avec les autres tâches seulement par « emplacements à laisser libres ».
package expeditions

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section           = "expeditions"
	CleOrigines       = "origines"
	CleDuree          = "duree"
	ClePrincipal      = "vaisseau_principal"
	ClePrincipalMin   = "principal_min"
	ClePrincipalGarde = "principal_garder"
	CleSecondaire     = "vaisseau_secondaire"
	CleSecondaireMin  = "secondaire_min"
	CleRatio          = "secondaire_ratio"
	CleAttenteMin     = "attente_flotte_min"
	CleAttenteMax     = "attente_flotte_max"
	CleToutes         = "attendre_toutes"
	CleMajorite       = "attendre_majorite"
	CleTourMin        = "attente_tour_min"
	CleTourMax        = "attente_tour_max"
	CleRepartir       = "repartir"
	ClePortee         = "repartir_portee"
	CleHasard         = "ordre_aleatoire"
	CleCarburant      = "carburant"
	CleSlotsLibres    = "slots_libres"
)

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

// ParserVaisseau lit le nom d'un vaisseau (français ou anglais, comme dans le jeu). Un texte vide
// donne ok=false sans erreur (aucun). Seuls les vaisseaux qui peuvent partir en expédition sont acceptés.
func ParserVaisseau(s string) (id ogame.ID, ok bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, nil
	}
	id = ogame.ShipName2ID(s)
	if id == 0 || !id.IsFlyableShip() {
		return 0, false, fmt.Errorf("vaisseau inconnu : %q (écrire le nom du jeu, par exemple Grand transporteur)", s)
	}
	return id, true, nil
}

// PlafondButin : plus grand butin en ressources que TBot prévoit de rapporter d'une expédition,
// selon les points du meilleur joueur (barème de TBot, CalcIdealExpeditionShips).
func PlafondButin(topScore float64, vitesse int64, decouvreur bool, bonus float64) int64 {
	var cap int64
	switch {
	case topScore < 10000:
		cap = 40000
	case topScore < 100000:
		cap = 500000
	case topScore < 1000000:
		cap = 1200000
	case topScore < 5000000:
		cap = 1800000
	case topScore < 25000000:
		cap = 2400000
	case topScore < 50000000:
		cap = 3000000
	case topScore < 75000000:
		cap = 3600000
	case topScore < 100000000:
		cap = 4200000
	default:
		cap = 5000000
	}
	if decouvreur {
		if vitesse < 1 {
			vitesse = 1
		}
		cap = cap * vitesse * 3
	} else {
		cap *= 2
	}
	if bonus > 0 {
		cap += int64(math.Ceil(float64(cap) * bonus))
	}
	return cap
}

// NombreIdeal : nombre de vaisseaux principaux pour porter le plafond de butin (arrondi au-dessus).
func NombreIdeal(plafond, capacite int64) int64 {
	if capacite < 1 {
		return 0
	}
	return (plafond + capacite - 1) / capacite
}

// Militaires : vaisseaux de combat qu'une expédition emporte en plus, du préféré au moins bon (ordre de TBot).
var militaires = []ogame.ID{
	ogame.ReaperID, ogame.DestroyerID, ogame.BomberID, ogame.BattlecruiserID, ogame.BattleshipID,
	ogame.PathfinderID, ogame.CruiserID, ogame.HeavyFighterID, ogame.LightFighterID,
}

// NomVaisseau : nom français du jeu, pour les messages.
func NomVaisseau(id ogame.ID) string {
	switch id {
	case ogame.LightFighterID:
		return "Chasseur léger"
	case ogame.HeavyFighterID:
		return "Chasseur lourd"
	case ogame.CruiserID:
		return "Croiseur"
	case ogame.BattleshipID:
		return "Vaisseau de bataille"
	case ogame.BattlecruiserID:
		return "Traqueur"
	case ogame.BomberID:
		return "Bombardier"
	case ogame.DestroyerID:
		return "Destructeur"
	case ogame.DeathstarID:
		return "Étoile de la mort"
	case ogame.SmallCargoID:
		return "Petit transporteur"
	case ogame.LargeCargoID:
		return "Grand transporteur"
	case ogame.ColonyShipID:
		return "Vaisseau de colonisation"
	case ogame.RecyclerID:
		return "Recycleur"
	case ogame.EspionageProbeID:
		return "Sonde d'espionnage"
	case ogame.ReaperID:
		return "Faucheur"
	case ogame.PathfinderID:
		return "Éclaireur"
	}
	return ogame.Objs.ByID(id).GetName()
}

// Compo : réglage des vaisseaux d'une expédition.
type Compo struct {
	Principal, Secondaire ogame.ID // 0 = aucun
	PrincipalMin          int64    // vaisseaux principaux au moins par expédition
	SecondaireMin         int64
	Ratio                 int64 // vaisseaux secondaires au plus par vaisseau principal
}

// Flotte compose la flotte d'une expédition quand `n` expéditions partent du même endroit avec les
// vaisseaux `dispo` (déjà amputés des vaisseaux à garder). `ideal` est le nombre de vaisseaux
// principaux voulu par expédition. Elle renvoie la flotte d'une expédition, ou la raison du refus.
func Flotte(dispo ogame.ShipsInfos, c Compo, ideal, n int64) (ogame.ShipsInfos, string) {
	var f ogame.ShipsInfos
	if n < 1 {
		return f, "aucune expédition à envoyer"
	}
	if c.Principal == 0 {
		return f, "aucun vaisseau principal choisi"
	}
	nom := NomVaisseau
	dispoP := dispo.ByID(c.Principal)
	if dispoP < 1 {
		return f, fmt.Sprintf("plus aucun %s disponible", nom(c.Principal))
	}
	p := ideal
	if dispoP < ideal*n {
		p = dispoP / n // pas plus que ce qu'on a, partagé entre les expéditions
	}
	minP := c.PrincipalMin
	if minP < 1 {
		minP = 1
	}
	if p < minP {
		return f, fmt.Sprintf("%s disponibles : %d, il en faut au moins %d par expédition (%d expédition(s))", nom(c.Principal), dispoP, minP, n)
	}
	f.Set(c.Principal, p)
	if c.Secondaire != 0 && c.Secondaire != c.Principal {
		s := dispo.ByID(c.Secondaire) / n
		if m := p * c.Ratio; s > m {
			s = m
		}
		if s < c.SecondaireMin {
			return f, fmt.Sprintf("%s disponibles : trop peu (il en faut au moins %d par expédition)", nom(c.Secondaire), c.SecondaireMin)
		}
		if s > 0 {
			f.Set(c.Secondaire, s)
		}
	}
	libre := func(id ogame.ID) bool { return id != c.Principal && id != c.Secondaire && dispo.ByID(id) >= n }
	if libre(ogame.EspionageProbeID) {
		f.Set(ogame.EspionageProbeID, 1)
	}
	for _, id := range militaires {
		if libre(id) {
			f.Set(id, f.ByID(id)+1)
			break
		}
	}
	if libre(ogame.PathfinderID) && f.ByID(ogame.PathfinderID) == 0 {
		f.Set(ogame.PathfinderID, 1)
	}
	for _, sh := range ogame.Ships {
		id := sh.GetID()
		if f.ByID(id)*n > dispo.ByID(id) {
			return ogame.ShipsInfos{}, "pas assez de vaisseaux"
		}
	}
	return f, ""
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
