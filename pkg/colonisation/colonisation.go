// Package colonisation : tâche « Colonisation » de Bogam, sur le modèle de la section AutoColonize
// de TBot (version simplifiée, voir plus bas ce qui n'est pas repris).
//
// Quand le compte peut avoir une planète de plus (selon le niveau d'Astrophysique), la tâche envoie
// un vaisseau de colonisation de la planète de départ vers une position libre choisie dans les
// zones de cibles réglées. Elle est éteinte tant que l'interrupteur « Actif » de l'onglet Réglage
// n'est pas allumé, et n'envoie rien tant que la planète de départ et les zones ne sont pas choisies.
//
// Ce que cette version ne fait PAS (TBot le fait) :
//   - elle n'abandonne jamais une planète (action destructive, irréversible) ;
//   - elle ne construit pas de vaisseaux de colonisation : elle utilise ceux déjà présents sur la
//     planète de départ et le dit quand il en manque ;
//   - pas de « recherche intensive » (plusieurs vaisseaux en parallèle au-delà du nécessaire).
package colonisation

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section           = "colonisation"
	CleOrigine        = "origine"
	CleCibles         = "cibles"
	ClePlanetesLibres = "planetes_libres"
	CleSlotsLibres    = "slots_libres"
	CleAleatoire      = "position_aleatoire"
	CleCasesMin       = "cases_min"
	CleTempMin        = "temp_min"
	CleTempMax        = "temp_max"
	CleIntervalleMin  = "intervalle_min"
	CleIntervalleMax  = "intervalle_max"
)

// Zone est une zone de cibles : positions G:S:P dans [SysDebut,SysFin] x [PosDebut,PosFin], avec au
// plus Max planètes à soi dans la zone (comme Targets de TBot).
type Zone struct {
	Galaxie, SysDebut, SysFin, PosDebut, PosFin, Max int64
}

// Contient dit si les coordonnées sont dans la zone.
func (z Zone) Contient(c ogame.Coordinate) bool {
	return c.Galaxy == z.Galaxie && c.System >= z.SysDebut && c.System <= z.SysFin &&
		c.Position >= z.PosDebut && c.Position <= z.PosFin
}

func (z Zone) String() string {
	return fmt.Sprintf("%d:%d-%d:%d-%d (max %d)", z.Galaxie, z.SysDebut, z.SysFin, z.PosDebut, z.PosFin, z.Max)
}

const exemple = "par exemple 3:150-350:15:2 (galaxie:systèmes:positions:nombre de planètes à avoir dans la zone)"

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

// plage lit « 12 » ou « 12-40 ».
func plage(s string) (a, b int64, err error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "-"); i > 0 {
		if a, err = strconv.ParseInt(strings.TrimSpace(s[:i]), 10, 64); err != nil {
			return
		}
		b, err = strconv.ParseInt(strings.TrimSpace(s[i+1:]), 10, 64)
	} else {
		if a, err = strconv.ParseInt(s, 10, 64); err != nil {
			return
		}
		b = a
	}
	if a < 1 || b < a {
		err = fmt.Errorf("plage invalide")
	}
	return
}

// ParserCibles lit les zones, séparées par « ; » ou des retours à la ligne. Chaque zone s'écrit
// « galaxie:systèmes:positions:max », systèmes et positions pouvant être un nombre (« 15 ») ou une
// plage (« 150-350 »). Un texte vide ne donne aucune zone.
func ParserCibles(s string) ([]Zone, error) {
	out := []Zone{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		mauvais := fmt.Errorf("zone invalide : %q (%s)", part, exemple)
		p := strings.Split(part, ":")
		if len(p) != 4 {
			return nil, mauvais
		}
		var z Zone
		var err error
		if z.Galaxie, err = strconv.ParseInt(strings.TrimSpace(p[0]), 10, 64); err != nil || z.Galaxie < 1 {
			return nil, mauvais
		}
		if z.SysDebut, z.SysFin, err = plage(p[1]); err != nil {
			return nil, mauvais
		}
		if z.PosDebut, z.PosFin, err = plage(p[2]); err != nil || z.PosFin > 15 {
			return nil, mauvais
		}
		if z.Max, err = strconv.ParseInt(strings.TrimSpace(p[3]), 10, 64); err != nil || z.Max < 1 {
			return nil, mauvais
		}
		out = append(out, z)
	}
	return out, nil
}

// MaxPlanetes : nombre de planètes qu'un compte peut avoir selon l'Astrophysique
// (même formule que TBot : (astrophysique + 3) / 2, division entière).
func MaxPlanetes(astrophysique int64) int64 {
	if astrophysique < 0 {
		astrophysique = 0
	}
	return (astrophysique + 3) / 2
}

// PositionPermise dit si l'Astrophysique permet de coloniser cette position (règle de TBot,
// CalcLimitAstro : 4 à 13 dès le niveau 4, 2 à 14 dès le niveau 6, 1 à 15 dès le niveau 8).
func PositionPermise(position, astrophysique int64) bool {
	return (position >= 4 && position <= 13 && astrophysique >= 4) ||
		(position >= 2 && position <= 14 && astrophysique >= 6) ||
		(position >= 1 && position <= 15 && astrophysique >= 8)
}
