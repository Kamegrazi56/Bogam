package banque

// Rapatriement des ressources vers la banque (GRAZI-185).
//
// Fonctionnement décidé avec le joueur (voir l'issue GRAZI-185) :
//
//   - Le joueur écrit un seuil de métal, de cristal et de deutérium, IDENTIQUES pour toutes les planètes
//     (0 = cette ressource ne déclenche rien). Si au moins une ressource d'une planète dépasse son seuil,
//     la planète envoie ses ressources vers la banque.
//   - Étape 1 : la planète envoie tout ce qui tient dans ses grands transporteurs (mission Transporter,
//     les cargos rentrent chez eux) vers la PLANÈTE liée à la lune où la banque arrive, à la vitesse qui
//     les fait arriver au plus près du début de l'étape 2, mais avant. Un seul envoi par planète et par
//     banque : si les cargos ne peuvent pas arriver à temps, la planète attend la banque suivante.
//   - Étape 2 : quelques minutes avant la pose de la banque, les grands transporteurs de la planète
//     liée portent les ressources vers la lune (mission Transporter), autant d'allers-retours que
//     nécessaire, jusqu'à ce qu'il reste moins d'un seuil (1 million par défaut) de chaque ressource sur la
//     planète. Un aller n'est lancé que si les cargos arrivent avant la pose de la banque.
//   - Les lunes n'envoient jamais rien. Cette fonction est indépendante de « Rapatrier vers la banque »
//     de la tâche Cargos.

import (
	"fmt"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Clés des réglages du rapatriement (section « banque », voir pkg/reglage/catalogue.go).
const (
	CleRapatActif          = "rapat_actif"
	CleRapatSeuilMetal     = "rapat_seuil_metal"
	CleRapatSeuilCristal   = "rapat_seuil_cristal"
	CleRapatSeuilDeuterium = "rapat_seuil_deuterium"
	CleRapatFenetre        = "rapat_fenetre_min"
	CleRapatMarge          = "rapat_arrivee_marge_s"
	CleRapatAvanceMax      = "rapat_avance_max_min"
	CleRapatMargePose      = "rapat_pose_marge_s"
	CleRapatLaisser        = "rapat_laisser"
	CleRapatSlots          = "rapat_slots_libres"
)

// ClesRapat liste les clés du rapatriement.
func ClesRapat() []string {
	return []string{CleRapatActif, CleRapatSeuilMetal, CleRapatSeuilCristal, CleRapatSeuilDeuterium, CleRapatFenetre, CleRapatMarge, CleRapatAvanceMax, CleRapatMargePose, CleRapatLaisser, CleRapatSlots}
}

// Seuils : les mêmes pour toutes les planètes ; au-delà d'un seuil, la planète rapatrie ses ressources.
// 0 = cette ressource ne déclenche rien.
type Seuils struct{ Metal, Crystal, Deuterium int64 }

// Depasse dit si au moins une ressource est strictement au-dessus de son seuil.
func (s Seuils) Depasse(r ogame.Resources) bool {
	return (s.Metal > 0 && r.Metal > s.Metal) ||
		(s.Crystal > 0 && r.Crystal > s.Crystal) ||
		(s.Deuterium > 0 && r.Deuterium > s.Deuterium)
}

// Vide dit si aucun seuil n'est réglé.
func (s Seuils) Vide() bool { return s.Metal <= 0 && s.Crystal <= 0 && s.Deuterium <= 0 }

// Pos3 est une position G:S:P (sans type : une planète et sa lune ont la même).
type Pos3 [3]int64

// Position donne la position G:S:P d'une coordonnée.
func Position(c ogame.Coordinate) Pos3 { return Pos3{c.Galaxy, c.System, c.Position} }

func (p Pos3) String() string { return fmt.Sprintf("%d:%d:%d", p[0], p[1], p[2]) }

// Raisons d'un calage de l'étape 1 sur la banque.
const (
	CalageOK = iota
	CalageTropTot
	CalageTropTard
)

// VitesseMinEtape1 : vitesse minimale des cargos de l'étape 1 (demande du joueur, GRAZI-199). Le
// rapatriement ne vole jamais plus lentement : si, à cette vitesse, les cargos arriveraient trop tôt, la
// planète attend un départ plus proche au lieu de ralentir.
const VitesseMinEtape1 = ogame.EightyPercent

// VitesseEtape1 choisit la vitesse (80 % à 100 %, voir VitesseMinEtape1) des cargos de l'étape 1.
//
//	restant   : temps qui reste avant le début de l'étape 2 (le transfert vers la lune)
//	duree     : durée du vol à une vitesse donnée
//	marge     : les cargos doivent arriver au moins ce délai AVANT le début de l'étape 2
//	avanceMax : ... et au plus ce délai avant
//
// Il renvoie la vitesse qui fait arriver les cargos au plus près du début de l'étape 2 (la moins
// d'avance) et cette avance. Sinon CalageTropTard (même à 100 %, trop tard : la planète attend la banque
// suivante) ou CalageTropTot (trop tôt : réessayer plus tard) avec, dans ce cas, le temps d'attente
// avant qu'une vitesse (d'au moins 80 %) puisse convenir ; la tâche la mémorise et revient à ce moment.
func VitesseEtape1(restant time.Duration, duree func(ogame.Speed) time.Duration, marge, avanceMax time.Duration) (v ogame.Speed, avance, attente time.Duration, raison int) {
	trouve := false
	attente = -1
	for s := VitesseMinEtape1; s <= ogame.HundredPercent; s++ {
		a := restant - duree(s)
		if a >= marge && a <= avanceMax {
			if !trouve || a < avance {
				v, avance, trouve = s, a, true
			}
		} else if a > avanceMax {
			if w := a - avanceMax; attente < 0 || w < attente {
				attente = w
			}
		}
	}
	if trouve {
		return v, avance, 0, CalageOK
	}
	if restant-duree(ogame.HundredPercent) < marge {
		return 0, 0, 0, CalageTropTard
	}
	if attente < 0 {
		attente = time.Minute
	}
	return 0, 0, attente, CalageTropTot
}

// MinCargos : nombre minimum de grands transporteurs d'un envoi. Observé dans le jeu (GRAZI-185) : avec 1
// seul grand transporteur la mission Transporter n'est pas proposée (seulement Stationner) ; dès 2, elle
// l'est, y compris d'une planète vers sa propre lune.
const MinCargos = 2

// PlanCargos calcule un envoi de grands transporteurs : le nombre de cargos et ce qu'ils portent. Le
// robot envoie TOUT ce qui tient, dans l'ordre deutérium, cristal, métal. Le carburant est retiré du
// deutérium et occupe de la place dans la soute (même règle que la banque et les cargos).
//
//	res       : ressources de la planète
//	dispo     : cargos présents
//	capUnit   : capacité d'un cargo
//	carburant : carburant du vol pour n cargos
func PlanCargos(res ogame.Resources, dispo, capUnit int64, carburant func(n int64) int64) (n int64, charge ogame.Resources, ok bool, raison string) {
	if capUnit <= 0 {
		return 0, ogame.Resources{}, false, "capacité d'un cargo inconnue"
	}
	if dispo <= 0 {
		return 0, ogame.Resources{}, false, "aucun grand transporteur sur place"
	}
	total := res.Metal + res.Crystal + res.Deuterium
	if total <= 0 {
		return 0, ogame.Resources{}, false, "aucune ressource"
	}
	n = (total + capUnit - 1) / capUnit
	if n < MinCargos {
		n = MinCargos // observé : avec un seul grand transporteur, le jeu ne propose pas la mission Transporter
	}
	if n > dispo {
		n = dispo
	}
	if n < MinCargos {
		return 0, ogame.Resources{}, false, fmt.Sprintf("il faut au moins %d grands transporteurs pour la mission Transporter (observé dans le jeu), %d sur place", MinCargos, dispo)
	}
	fuel := carburant(n)
	if res.Deuterium < fuel {
		return 0, ogame.Resources{}, false, fmt.Sprintf("pas assez de deutérium pour le vol (%d nécessaire, %d disponible)", fuel, res.Deuterium)
	}
	place := n*capUnit - fuel
	if place <= 0 {
		return 0, ogame.Resources{}, false, "pas de place pour les ressources après le carburant"
	}
	remplir := func(dispo, place int64) (pris, reste int64) {
		if dispo > place {
			return place, 0
		}
		return dispo, place - dispo
	}
	charge.Deuterium, place = remplir(res.Deuterium-fuel, place)
	charge.Crystal, place = remplir(res.Crystal, place)
	charge.Metal, _ = remplir(res.Metal, place)
	if charge.Metal+charge.Crystal+charge.Deuterium <= 0 {
		return 0, ogame.Resources{}, false, "rien à charger après le carburant"
	}
	return n, charge, true, ""
}

// ResteAEnvoyer dit s'il faut encore un aller vers la lune : au moins une ressource de la planète est
// encore au niveau du seuil « à laisser » ou au-dessus (et non nulle).
func ResteAEnvoyer(res ogame.Resources, laisser int64) bool {
	return (res.Metal > 0 && res.Metal >= laisser) ||
		(res.Crystal > 0 && res.Crystal >= laisser) ||
		(res.Deuterium > 0 && res.Deuterium >= laisser)
}
