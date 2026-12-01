// Package ferraillage : tâche « Ferraillage automatique » de Bogam. Le joueur choisit des planètes
// et, pour chaque type de vaisseau, le nombre à GARDER sur chaque planète ; à chaque passage le
// robot ferraille ce qui dépasse, chez le Ferrailleur des Marchands.
//
// Règles :
//   - la tâche est éteinte tant que l'interrupteur « Actif » n'est pas allumé ;
//   - rien n'est ferraillé tant qu'aucune planète n'est choisie ;
//   - un type de vaisseau dont la case « à garder » est VIDE n'est jamais touché (0 = tout ferrailler) ;
//   - seules les planètes choisies sont visitées (jamais leurs lunes) ; jamais de défenses ;
//   - le robot ne fait rien pendant son sommeil ;
//   - un ferraillage ne se rattrape pas : si le jeu en prend plus que prévu (il reste moins que le
//     nombre à garder), la tâche se SUSPEND jusqu'à ce que ses réglages changent ou que Bogam redémarre.
package ferraillage

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section          = "ferraillage"
	ClePlanetes      = "planetes"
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
	out := []string{ClePlanetes}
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

// ParserPlanetes lit « 3:333:15, 2:100:4 » : coordonnées des planètes choisies. Texte vide = aucune.
func ParserPlanetes(s string) (map[[3]int64]bool, error) {
	out := map[[3]int64]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		mauvais := fmt.Errorf("coordonnées de planète invalides : %q (attendu G:S:P, par exemple 3:333:15)", part)
		p := strings.Split(strings.Trim(part, "[]"), ":")
		if len(p) != 3 {
			return nil, mauvais
		}
		var c [3]int64
		for i := range p {
			n, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
			if err != nil || n < 1 {
				return nil, mauvais
			}
			c[i] = n
		}
		if c[2] > 16 {
			return nil, mauvais
		}
		out[c] = true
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
func TropPris(restants, garder map[ogame.ID]int64) []string {
	var out []string
	for _, v := range Vaisseaux {
		g, ok := garder[v.ID]
		if !ok {
			continue
		}
		if r, ok := restants[v.ID]; ok && r < g {
			out = append(out, v.Nom)
		}
	}
	return out
}
