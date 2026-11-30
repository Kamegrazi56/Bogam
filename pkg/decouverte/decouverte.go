// Package decouverte : tâche « Découverte » de Bogam, sur le modèle de la section AutoDiscovery
// de TBot (version simplifiée).
//
// La mission « Rechercher des formes de vie » de la vue Galaxie envoie un seul vaisseau par
// position (le jeu ne laisse pas choisir le nombre) et fait gagner des artefacts. Après un envoi,
// le jeu bloque la même position pendant plusieurs jours : la tâche se fie à l'état du jeu (une
// position n'est proposée que si l'envoi est possible) plutôt que de compter les jours.
//
// La tâche parcourt la galaxie de la planète de départ, système par système, du plus proche au
// plus lointain, et envoie au plus « max_slots » découvertes à la fois. Elle est éteinte tant que
// l'interrupteur « Actif » de l'onglet Réglage n'est pas allumé, et n'a pas de planète de départ
// tant que l'utilisateur n'en a pas choisi une : sans elle, elle n'envoie rien.
package decouverte

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section          = "decouverte"
	CleOrigine       = "origine"
	CleMaxSlots      = "max_slots"
	CleMaxEchecs     = "max_echecs"
	CleSlotsLibres   = "slots_libres"
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
)

// ParserOrigine lit « 3:333:15 » : coordonnées de la planète de départ. Un texte vide donne ok=false
// sans erreur (rien n'est choisi).
func ParserOrigine(s string) (c ogame.Coordinate, ok bool, err error) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "[]"))
	if s == "" {
		return c, false, nil
	}
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return c, false, fmt.Errorf("planète de départ invalide : %q (attendu G:S:P, par exemple 3:333:15)", s)
	}
	var n [3]int64
	for i := range p {
		v, e := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
		if e != nil || v < 1 {
			return c, false, fmt.Errorf("planète de départ invalide : %q (attendu G:S:P, par exemple 3:333:15)", s)
		}
		n[i] = v
	}
	return ogame.Coordinate{Galaxy: n[0], System: n[1], Position: n[2], Type: ogame.PlanetType}, true, nil
}

// OrdreSystemes liste les systèmes 1..total du plus proche de `depart` au plus lointain
// (à égalité, le numéro le plus petit d'abord). Avec donut, la galaxie est circulaire.
func OrdreSystemes(depart, total int64, donut bool) []int64 {
	out := make([]int64, 0, total)
	for s := int64(1); s <= total; s++ {
		out = append(out, s)
	}
	dist := func(s int64) int64 {
		d := s - depart
		if d < 0 {
			d = -d
		}
		if donut && total-d < d {
			d = total - d
		}
		return d
	}
	sort.SliceStable(out, func(i, j int) bool { return dist(out[i]) < dist(out[j]) })
	return out
}
