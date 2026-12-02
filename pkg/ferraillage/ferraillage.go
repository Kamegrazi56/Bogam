// Package ferraillage : tâche « Ferraillage automatique » de Bogam. Pour chaque type de vaisseau, le
// joueur écrit le nombre à GARDER sur une planète ; à chaque passage le robot ferraille ce qui
// dépasse, chez le Ferrailleur des Marchands. Deux manières de régler :
//   - « toutes les planètes » : l'interrupteur est allumé et les mêmes cases (les cases communes)
//     s'appliquent à toutes les planètes du compte ;
//   - « planète par planète » : l'interrupteur est éteint ; le joueur choisit ses planètes et remplit
//     les cases de chacune (réglage « par_planete », voir ParserParPlanete).
//
// Règles :
//   - la tâche est éteinte tant que l'interrupteur « Actif » n'est pas allumé ;
//   - rien n'est ferraillé tant qu'aucune planète n'est concernée ;
//   - un type de vaisseau dont la case « à garder » est VIDE n'est jamais touché (0 = tout ferrailler) ;
//   - seules les planètes choisies sont visitées (jamais leurs lunes) ; jamais de défenses ;
//   - le robot ne fait rien pendant son sommeil ;
//   - un ferraillage ne se rattrape pas : si le jeu en prend plus que prévu (il reste moins que le
//     nombre à garder), la tâche se SUSPEND jusqu'à ce que ses réglages changent ou que Bogam redémarre.
package ferraillage

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section          = "ferraillage"
	CleToutes        = "toutes_planetes" // oui : les cases communes valent pour toutes les planètes
	CleParPlanete    = "par_planete"     // non : cases de chaque planète choisie (texte JSON)
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
	// Chaque type de vaisseau a une clé « garder_<identifiant> ».
	prefixeGarder = "garder_"
	// QuantiteMax : plus grand nombre accepté dans une case « à garder ».
	QuantiteMax = 999999999
)

// Vaisseau : un type de vaisseau proposé par le Ferrailleur (liste observée dans le jeu le 01/12/2026).
type Vaisseau struct {
	ID  ogame.ID
	Nom string
}

// Vaisseaux : les types de vaisseaux du Ferrailleur, dans l'ordre d'affichage.
var Vaisseaux = []Vaisseau{
	{202, "Petit transporteur"}, {203, "Grand transporteur"}, {204, "Chasseur léger"}, {205, "Chasseur lourd"},
	{206, "Croiseur"}, {207, "Vaisseau de bataille"}, {208, "Vaisseau de colonisation"}, {209, "Recycleur"},
	{210, "Sonde d'espionnage"}, {211, "Bombardier"}, {212, "Satellite solaire"}, {213, "Destructeur"},
	{214, "Étoile de la mort"}, {215, "Traqueur"}, {217, "Foreuse"}, {218, "Faucheur"}, {219, "Éclaireur"},
}

// CleGarder donne la clé du réglage « à garder » d'un type de vaisseau.
func CleGarder(id ogame.ID) string { return prefixeGarder + strconv.FormatInt(int64(id), 10) }

// Cles liste toutes les clés de la section (hors « actif »).
func Cles() []string {
	out := []string{CleToutes, CleParPlanete}
	for _, v := range Vaisseaux {
		out = append(out, CleGarder(v.ID))
	}
	return append(out, CleIntervalleMin, CleIntervalleMax)
}

func nomVaisseau(id ogame.ID) string {
	for _, v := range Vaisseaux {
		if v.ID == id {
			return strings.ToLower(v.Nom)
		}
	}
	return id.String()
}

// ParserGarder lit les cases « à garder » : type de vaisseau -> nombre à garder. Une case vide n'est
// pas dans le résultat (type jamais touché). Les espaces et points de séparation sont ignorés.
func ParserGarder(texte func(cle string) string) (map[ogame.ID]int64, error) {
	out := map[ogame.ID]int64{}
	for _, v := range Vaisseaux {
		s := strings.NewReplacer(" ", "", ".", "", " ", "").Replace(texte(CleGarder(v.ID)))
		if s == "" {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || n > QuantiteMax || strings.HasPrefix(s, "+") {
			return nil, fmt.Errorf("%s : nombre à garder invalide (%q), un nombre entier de 0 à %d ou la case vide", v.Nom, s, QuantiteMax)
		}
		out[v.ID] = n
	}
	return out, nil
}

// coordonnees lit « 3:333:15 » (ou « [3:333:15] ») : galaxie, système, position d'une planète.
func coordonnees(s string) ([3]int64, bool) {
	var c [3]int64
	p := strings.Split(strings.Trim(strings.TrimSpace(s), "[]"), ":")
	if len(p) != 3 {
		return c, false
	}
	for i := range p {
		n, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
		if err != nil || n < 1 {
			return c, false
		}
		c[i] = n
	}
	return c, c[2] <= 16
}

func nombreAGarder(nom string, v any) (n int64, vide bool, err error) {
	mauvais := fmt.Errorf("%s : nombre à garder invalide (%v), un nombre entier de 0 à %d ou la case vide", nom, v, QuantiteMax)
	switch x := v.(type) {
	case nil:
		return 0, true, nil
	case float64:
		if x != float64(int64(x)) || x < 0 || x > QuantiteMax {
			return 0, false, mauvais
		}
		return int64(x), false, nil
	case string:
		s := strings.NewReplacer(" ", "", ".", "", "\u00a0", "").Replace(x)
		if s == "" {
			return 0, true, nil
		}
		n, e := strconv.ParseInt(s, 10, 64)
		if e != nil || n < 0 || n > QuantiteMax || strings.HasPrefix(s, "+") {
			return 0, false, mauvais
		}
		return n, false, nil
	}
	return 0, false, mauvais
}

// ParserParPlanete lit le réglage « planète par planète » : un texte JSON
// {"2:98:15": {"203": "1000", "210": 0}, "3:399:15": {}} qui donne, pour chaque planète choisie, le
// nombre à garder de chaque type de vaisseau (identifiant en clé). Une case vide (ou absente) n'est
// pas dans le résultat : ce type n'est jamais touché. Une planète sans aucune case est choisie mais
// ne donne rien à ferrailler. Un texte vide ne choisit aucune planète.
func ParserParPlanete(texte string) (map[[3]int64]map[ogame.ID]int64, error) {
	out := map[[3]int64]map[ogame.ID]int64{}
	if strings.TrimSpace(texte) == "" {
		return out, nil
	}
	var brut map[string]map[string]any
	if err := json.Unmarshal([]byte(texte), &brut); err != nil {
		return nil, errors.New("réglage « planète par planète » illisible")
	}
	noms := map[string]Vaisseau{}
	for _, v := range Vaisseaux {
		noms[strconv.FormatInt(int64(v.ID), 10)] = v
	}
	for coord, cases := range brut {
		c, ok := coordonnees(coord)
		if !ok {
			return nil, fmt.Errorf("coordonnées de planète invalides : %q (attendu G:S:P, par exemple 3:333:15)", coord)
		}
		regles := map[ogame.ID]int64{}
		for id, val := range cases {
			v, ok := noms[id]
			if !ok {
				return nil, fmt.Errorf("planète %s : type de vaisseau inconnu (%q)", coord, id)
			}
			n, vide, err := nombreAGarder(fmt.Sprintf("planète %s, %s", coord, v.Nom), val)
			if err != nil {
				return nil, err
			}
			if !vide {
				regles[v.ID] = n
			}
		}
		out[c] = regles
	}
	return out, nil
}

// APlan donne ce qu'il faut ferrailler : pour chaque type réglé, présents - à garder (rien si ce n'est
// pas positif). Un type qui n'est pas dans garder n'est jamais touché.
func APlan(presents, garder map[ogame.ID]int64) map[ogame.ID]int64 {
	plan := map[ogame.ID]int64{}
	for id, g := range garder {
		if p, ok := presents[id]; ok && p > g {
			plan[id] = p - g
		}
	}
	return plan
}

// TropPris liste les types dont il reste MOINS que le nombre à garder après le ferraillage.
// Seuls les types réellement ferraillés (présents dans plan) sont contrôlés : une planète qui a
// déjà moins que le nombre à garder, sans que le robot y ait touché, n'est pas une anomalie.
func TropPris(restants, garder, plan map[ogame.ID]int64) []string {
	var out []string
	for _, v := range Vaisseaux {
		g, ok := garder[v.ID]
		if !ok {
			continue
		}
		if _, ferraille := plan[v.ID]; !ferraille {
			continue
		}
		if r, ok := restants[v.ID]; ok && r < g {
			out = append(out, v.Nom)
		}
	}
	return out
}
