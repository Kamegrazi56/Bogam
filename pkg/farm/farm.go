// Package farm : tâche « Farm (attaques de ressources) » de Bogam, sur le modèle de la section
// AutoFarm de TBot (version simplifiée, voir plus bas ce qui n'est pas repris).
//
// La tâche parcourt les systèmes de la portée choisie, envoie des sondes d'espionnage aux joueurs
// inactifs, lit les rapports, puis attaque avec des cargos les cibles sans défense dont le butin
// dépasse le minimum réglé. Elle est éteinte tant que l'interrupteur « Actif » de l'onglet Réglage
// n'est pas allumé, et n'envoie rien tant que la planète de départ et la portée ne sont pas choisies.
//
// Ce que cette version ne fait PAS (TBot le fait) :
//   - elle ne construit ni sondes ni cargos : elle utilise ceux déjà présents sur la planète de
//     départ et le dit quand il en manque ;
//   - elle n'attaque que des planètes (jamais une lune) ;
//   - pas de vitesse optimale (rapport butin/carburant) : la vitesse réglée est toujours utilisée ;
//   - pas de choix de la ressource préférée (les cibles sont classées sur le butin total) ;
//   - elle n'attend jamais dans un même passage (emplacements, retour des sondes) : elle reprend au
//     passage suivant ;
//   - elle n'attaque que les joueurs que le rapport donne comme inactifs.
package farm

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section             = "farm"
	CleOrigine          = "origine"
	ClePortee           = "portee"
	CleExclure          = "exclure"
	CleSondes           = "sondes"
	CleCiblesParPassage = "cibles_par_passage"
	CleGarderRapport    = "garder_rapport"
	CleRessourcesMin    = "ressources_min"
	CleRangMax          = "rang_max"
	CleDureeVolMax      = "duree_vol_max"
	CleVitesse          = "vitesse"
	CleGrandsCargos     = "grands_cargos"
	CleCargosGarder     = "cargos_garder"
	CleCargosMin        = "cargos_min"
	CleSurplus          = "surplus"
	CleMaxSlots         = "max_slots"
	CleSlotsLibres      = "slots_libres"
	CleIntervalleMin    = "intervalle_min"
	CleIntervalleMax    = "intervalle_max"
)

// Cles : toutes les clés de la section (hors « actif »), dans l'ordre de la page Réglage.
var Cles = []string{
	CleOrigine, ClePortee, CleExclure, CleSondes, CleCiblesParPassage, CleGarderRapport, CleRessourcesMin,
	CleRangMax, CleDureeVolMax, CleVitesse, CleGrandsCargos, CleCargosGarder, CleCargosMin, CleSurplus,
	CleMaxSlots, CleSlotsLibres, CleIntervalleMin, CleIntervalleMax,
}

// Plage : les systèmes SysDebut à SysFin d'une galaxie (comme ScanRange de TBot).
type Plage struct {
	Galaxie, SysDebut, SysFin int64
}

func (p Plage) String() string {
	return fmt.Sprintf("%d:%d-%d", p.Galaxie, p.SysDebut, p.SysFin)
}

const exemplePortee = "par exemple 2:360-420 (galaxie:système de début-système de fin)"

// ParserOrigine lit « 3:333:15 » : coordonnées de la planète de départ. Un texte vide donne ok=false
// sans erreur (rien n'est choisi).
func ParserOrigine(s string) (c ogame.Coordinate, ok bool, err error) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "[]"))
	if s == "" {
		return c, false, nil
	}
	p := strings.Split(s, ":")
	mauvais := fmt.Errorf("planète de départ invalide : %q (attendu G:S:P, par exemple 3:333:15)", s)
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
	if n[2] > 15 {
		return c, false, mauvais
	}
	return ogame.Coordinate{Galaxy: n[0], System: n[1], Position: n[2], Type: ogame.PlanetType}, true, nil
}

// decouper coupe un texte sur « ; », « , » et les retours à la ligne, sans les éléments vides.
func decouper(s string) []string {
	out := []string{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == ',' || r == '\n' || r == '\r' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// ParserPortee lit les plages de systèmes à parcourir, séparées par « ; » : « galaxie:début-fin »
// ou « galaxie:système » pour un seul système. Un texte vide ne donne aucune plage.
func ParserPortee(s string) ([]Plage, error) {
	out := []Plage{}
	for _, part := range decouper(s) {
		mauvais := fmt.Errorf("portée invalide : %q (%s)", part, exemplePortee)
		p := strings.Split(part, ":")
		if len(p) != 2 {
			return nil, mauvais
		}
		var pl Plage
		var err error
		if pl.Galaxie, err = strconv.ParseInt(strings.TrimSpace(p[0]), 10, 64); err != nil || pl.Galaxie < 1 {
			return nil, mauvais
		}
		sys := strings.TrimSpace(p[1])
		if i := strings.Index(sys, "-"); i > 0 {
			if pl.SysDebut, err = strconv.ParseInt(strings.TrimSpace(sys[:i]), 10, 64); err != nil {
				return nil, mauvais
			}
			if pl.SysFin, err = strconv.ParseInt(strings.TrimSpace(sys[i+1:]), 10, 64); err != nil {
				return nil, mauvais
			}
		} else {
			if pl.SysDebut, err = strconv.ParseInt(sys, 10, 64); err != nil {
				return nil, mauvais
			}
			pl.SysFin = pl.SysDebut
		}
		if pl.SysDebut < 1 || pl.SysFin < pl.SysDebut {
			return nil, mauvais
		}
		out = append(out, pl)
	}
	return out, nil
}

// Exclusions : systèmes entiers et planètes précises à ne jamais viser (comme Exclude de TBot).
type Exclusions struct {
	systemes map[[2]int64]bool
	planetes map[[3]int64]bool
}

// Systeme dit si le système entier est exclu.
func (e Exclusions) Systeme(galaxie, systeme int64) bool {
	return e.systemes[[2]int64{galaxie, systeme}]
}

// Planete dit si la planète est exclue (elle-même, ou son système entier).
func (e Exclusions) Planete(c ogame.Coordinate) bool {
	return e.Systeme(c.Galaxy, c.System) || e.planetes[[3]int64{c.Galaxy, c.System, c.Position}]
}

// ParserExclusions lit « G:S » (un système entier) et « G:S:P » (une planète), séparés par des
// virgules, des « ; » ou des retours à la ligne.
func ParserExclusions(s string) (Exclusions, error) {
	e := Exclusions{systemes: map[[2]int64]bool{}, planetes: map[[3]int64]bool{}}
	for _, part := range decouper(s) {
		mauvais := fmt.Errorf("exclusion invalide : %q (attendu G:S pour un système ou G:S:P pour une planète, par exemple 3:3:3)", part)
		p := strings.Split(strings.Trim(part, "[]"), ":")
		if len(p) != 2 && len(p) != 3 {
			return e, mauvais
		}
		var n [3]int64
		for i := range p {
			v, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
			if err != nil || v < 1 {
				return e, mauvais
			}
			n[i] = v
		}
		if len(p) == 2 {
			e.systemes[[2]int64{n[0], n[1]}] = true
		} else {
			if n[2] > 15 {
				return e, mauvais
			}
			e.planetes[n] = true
		}
	}
	return e, nil
}
