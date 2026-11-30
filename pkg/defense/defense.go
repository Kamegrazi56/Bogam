// Package defense : tâche « Défense contre les attaques » de Bogam, sur le modèle de la section
// Defender de TBot (version simplifiée, voir plus bas ce qui n'est pas repris).
//
// À intervalle aléatoire, la tâche lit la liste des événements du jeu (lecture seule) et repère
// les flottes hostiles qui arrivent. Pour chaque nouvelle attaque :
//   - elle l'ignore si l'attaquant est dans la liste blanche, ou si ce ne sont que des sondes
//     d'espionnage (si ce réglage est allumé) ;
//   - sinon elle écrit une alerte dans le journal ;
//   - si l'attaque est une vraie attaque (pas un espionnage ni un missile) et qu'une planète ou
//     lune de repli est choisie, elle met la flotte (et si voulu les ressources) de la planète ou
//     lune visée à l'abri en l'envoyant « Stationner » vers cette destination.
//
// Elle est éteinte tant que l'interrupteur « Actif » de l'onglet Réglage n'est pas allumé, et
// n'envoie rien tant que la destination de repli n'est pas choisie.
//
// Ce que cette version ne fait PAS (TBot le fait) :
//   - pas d'espionnage de l'attaquant en retour, pas de message à l'attaquant ;
//   - pas de construction de missiles d'interception contre les missiles interplanétaires ;
//   - pas d'ignorance des « attaques faibles » ni des cibles « pas assez riches » ;
//   - pas de son d'alarme (le robot n'a pas de haut-parleur) : l'alarme est une ligne « ALERTE »
//     dans le journal et dans l'état de la tâche ;
//   - la mise à l'abri est un repli simple vers une destination choisie : TBot calcule lui-même
//     une destination et une durée de vol.
package defense

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section          = "defense"
	CleSommeil       = "surveiller_sommeil"
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
	CleSondes        = "ignorer_sondes"
	CleListeBlanche  = "liste_blanche"
	CleAlarme        = "alarme"
	CleDestination   = "destination"
	CleRessources    = "ressources"
)

const exempleDestination = "par exemple 3:190:15 pour une planète, 3:190:15 lune pour une lune"

// ParserDestination lit « 3:190:15 » (planète) ou « 3:190:15 lune » (lune). Un texte vide donne
// ok=false sans erreur (rien n'est choisi).
func ParserDestination(s string) (c ogame.Coordinate, ok bool, err error) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "[]"))
	if s == "" {
		return c, false, nil
	}
	mauvais := fmt.Errorf("destination de repli invalide : %q (%s)", s, exempleDestination)
	typ := ogame.PlanetType
	bas := strings.ToLower(s)
	for _, suf := range []string{"lune", "moon"} {
		if strings.HasSuffix(bas, suf) {
			typ = ogame.MoonType
			s = strings.TrimSpace(s[:len(s)-len(suf)])
			break
		}
	}
	s = strings.TrimSpace(strings.Trim(s, "[]"))
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return c, false, mauvais
	}
	var n [3]int64
	for i := range p {
		v, e := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
		if e != nil || v < 1 {
			return c, false, mauvais
		}
		n[i] = v
	}
	return ogame.Coordinate{Galaxy: n[0], System: n[1], Position: n[2], Type: typ}, true, nil
}

// ParserListeBlanche lit des numéros de joueur séparés par des virgules, points-virgules, espaces ou
// retours à la ligne. Un élément qui n'est pas un numéro est écarté et renvoyé dans ignores (la
// surveillance continue : mieux vaut défendre à tort que de ne rien défendre).
func ParserListeBlanche(s string) (ids map[int64]bool, ignores []string) {
	ids = map[int64]bool{}
	for _, mot := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	}) {
		n, err := strconv.ParseInt(mot, 10, 64)
		if err != nil || n < 0 {
			ignores = append(ignores, mot)
			continue
		}
		ids[n] = true
	}
	return ids, ignores
}

// QueDesSondes dit si la flotte connue ne contient que des sondes d'espionnage. Une flotte dont la
// composition est inconnue (nil) ou dont un vaisseau a un nombre masqué (« ? ») n'est pas comptée
// comme « que des sondes » : dans le doute, la tâche réagit.
func QueDesSondes(s *ogame.ShipsInfos) bool {
	if s == nil {
		return false
	}
	sondes := false
	for _, ship := range ogame.Ships {
		id := ship.GetID()
		n := s.ByID(id)
		switch {
		case n < 0:
			return false
		case n == 0:
		case id == ogame.EspionageProbeID:
			sondes = true
		default:
			return false
		}
	}
	return sondes
}
