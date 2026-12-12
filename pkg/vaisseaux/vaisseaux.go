// Package vaisseaux : tâche « Vaisseaux par planète » de Bogam. Pour chaque type de vaisseau, le
// joueur écrit le nombre à AVOIR sur une planète ; à chaque passage le robot compare avec le total
// de la planète (à quai + flottes en vol rattachées à la planète + chantier spatial en cours) :
//   - s'il manque des vaisseaux, il envoie d'abord en mission Stationner les surplus d'une autre
//     planète réglée (la plus proche d'abord), en regroupant les types sur un même vol ;
//   - s'il en manque encore après les transferts (ou pour les vaisseaux non volables : satellites
//     solaires, foreuses), il lance la construction au chantier spatial de la planète.
//
// Deux manières de régler (comme la tâche Ferraillage) :
//   - « toutes les planètes » : les mêmes cases valent pour toutes les planètes (hors exclusions) ;
//   - « planète par planète » : le joueur choisit ses planètes et remplit les cases de chacune.
//
// Règles :
//   - la tâche est éteinte tant que l'interrupteur « Actif » n'est pas allumé ;
//   - rien n'est envoyé ni construit tant qu'aucune planète n'est concernée ;
//   - une case VIDE signifie que ce type de vaisseau n'est jamais touché (ni envoyé, ni reçu, ni
//     construit) ; 0 signifie qu'aucun n'est souhaité (ses vaisseaux à quai sont du surplus pouvant
//     partir en Stationner vers une planète qui en manque) ;
//   - seules les planètes sont gérées (jamais les lunes) ;
//   - le robot ne fait rien pendant son sommeil ou la pause.
package vaisseaux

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
	Section          = "vaisseaux"
	CleToutes        = "toutes_planetes"         // oui : les cases communes valent pour toutes les planètes
	CleParPlanete    = "par_planete"             // non : cases de chaque planète choisie (texte JSON)
	CleTransferer    = "transferer_stationnaire" // oui : envoyer les surplus entre planètes en Stationner
	CleConstruire    = "construire_manquants"    // oui : construire au chantier ce qui manque encore
	CleVitesse       = "vitesse"                 // vitesse des vols Stationner (10 à 100 %)
	CleDeutLaisser   = "deut_a_laisser"          // deutérium à garder sur la planète donneuse après carburant
	CleMaxConstruire = "max_construire"          // plafond construit par type et par passage (0 = sans limite)
	CleExclure       = "exclure"                 // planètes ignorées
	CleSlotsLibres   = "slots_libres"            // emplacements de flotte laissés libres
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
	// Chaque type de vaisseau a une clé « cible_<identifiant> ».
	prefixeCible = "cible_"
	// QuantiteMax : plus grand nombre accepté dans une case « à avoir ».
	QuantiteMax = 999999999
	// MaxCommande : plafond d'une commande unique du chantier spatial dans le jeu.
	MaxCommande = 99999
)

// Vaisseau décrit un type de vaisseau OGame géré par la tâche.
type Vaisseau struct {
	ID  ogame.ID
	Nom string
}

// Vaisseaux liste les 17 types de vaisseaux du jeu, dans l'ordre d'affichage.
var Vaisseaux = []Vaisseau{
	{202, "Petit transporteur"}, {203, "Grand transporteur"}, {204, "Chasseur léger"}, {205, "Chasseur lourd"},
	{206, "Croiseur"}, {207, "Vaisseau de bataille"}, {208, "Vaisseau de colonisation"}, {209, "Recycleur"},
	{210, "Sonde d'espionnage"}, {211, "Bombardier"}, {212, "Satellite solaire"}, {213, "Destructeur"},
	{214, "Étoile de la mort"}, {215, "Traqueur"}, {217, "Foreuse"}, {218, "Faucheur"}, {219, "Éclaireur"},
}

// CleCible donne la clé du réglage « à avoir » d'un type de vaisseau.
func CleCible(id ogame.ID) string { return prefixeCible + strconv.FormatInt(int64(id), 10) }

// Cles liste toutes les clés de la section (hors « actif »).
func Cles() []string {
	out := []string{CleToutes}
	for _, v := range Vaisseaux {
		out = append(out, CleCible(v.ID))
	}
	return append(out,
		CleParPlanete, CleTransferer, CleConstruire, CleVitesse, CleDeutLaisser,
		CleMaxConstruire, CleExclure, CleSlotsLibres, CleIntervalleMin, CleIntervalleMax,
	)
}

func nomVaisseau(id ogame.ID) string {
	for _, v := range Vaisseaux {
		if v.ID == id {
			return strings.ToLower(v.Nom)
		}
	}
	return id.String()
}

// ParserCibles lit les cases « à avoir » : type de vaisseau -> nombre voulu. Une case vide n'est pas
// dans le résultat (type jamais touché). Les espaces et points de séparation sont ignorés.
func ParserCibles(texte func(cle string) string) (map[ogame.ID]int64, error) {
	out := map[ogame.ID]int64{}
	for _, v := range Vaisseaux {
		s := strings.NewReplacer(" ", "", ".", "", "\u00a0", "").Replace(texte(CleCible(v.ID)))
		if s == "" {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || n > QuantiteMax || strings.HasPrefix(s, "+") {
			return nil, fmt.Errorf("%s : nombre à avoir invalide (%q), un nombre entier de 0 à %d ou la case vide", v.Nom, s, QuantiteMax)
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

func nombreCible(nom string, v any) (n int64, vide bool, err error) {
	mauvais := fmt.Errorf("%s : nombre à avoir invalide (%v), un nombre entier de 0 à %d ou la case vide", nom, v, QuantiteMax)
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
// {"2:98:15": {"203": "5000", "210": 100}, "3:399:15": {}} donnant, pour chaque planète choisie, le
// nombre à avoir de chaque type de vaisseau. Une case vide (ou absente) n'est pas dans le résultat :
// ce type n'est jamais touché. Un texte vide ne choisit aucune planète.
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
			n, vide, err := nombreCible(fmt.Sprintf("planète %s, %s", coord, v.Nom), val)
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

// FlottesEnVol additionne, pour chaque planète (jamais une lune), les vaisseaux des flottes en vol
// qui lui appartiennent ou vont s'y poser définitivement :
//   - mission Stationner (Park) à l'aller (!ReturnFlight) : comptée pour la planète de destination ;
//   - mission Stationner rappelée (ReturnFlight) et toutes les autres missions (aller ou retour :
//     expédition, transport, attaque, espionnage, recyclage, colonisation…) : comptées pour la
//     planète d'origine.
func FlottesEnVol(flottes []ogame.Fleet) map[[3]int64]ogame.ShipsInfos {
	out := map[[3]int64]ogame.ShipsInfos{}
	for _, f := range flottes {
		c := f.Origin
		if f.Mission == ogame.Park && !f.ReturnFlight {
			c = f.Destination
		}
		if c.Type != ogame.PlanetType {
			continue
		}
		cle := [3]int64{c.Galaxy, c.System, c.Position}
		s := out[cle]
		for id, nb := range f.Ships.Iter() {
			s.AddShips(id, nb)
		}
		out[cle] = s
	}
	return out
}

// EnConstruction additionne les vaisseaux actuellement dans la file du chantier spatial.
func EnConstruction(file []ogame.Quantifiable) ogame.ShipsInfos {
	var s ogame.ShipsInfos
	for _, q := range file {
		if q.ID.IsShip() && q.Nbr > 0 {
			s.AddShips(q.ID, q.Nbr)
		}
	}
	return s
}

// CalculerBilan calcule, pour une planète, ce qui manque et ce qui est disponible en surplus :
//   - manque : cible - (à quai + en vol + en construction), seulement si positif ;
//   - surplus : uniquement pour les vaisseaux volables, (à quai + en vol) - cible, plafonné aux
//     vaisseaux physiquement à quai (on ne compte pas le chantier en cours comme surplus à donner).
func CalculerBilan(cibles map[ogame.ID]int64, quai, enVol, enChantier ogame.ShipsInfos) (manques, surplus map[ogame.ID]int64) {
	manques = map[ogame.ID]int64{}
	surplus = map[ogame.ID]int64{}
	for id, cible := range cibles {
		q := quai.ByID(id)
		v := enVol.ByID(id)
		c := enChantier.ByID(id)
		if total := q + v + c; total < cible {
			manques[id] = cible - total
			continue
		}
		if !id.IsFlyableShip() {
			continue
		}
		exc := q + v - cible
		if exc > q {
			exc = q
		}
		if exc > 0 {
			surplus[id] = exc
		}
	}
	return manques, surplus
}

// AConstruire donne combien de vaisseaux mettre en production pour un type donné.
// maxParPassage == 0 signifie sans limite (toujours plafonné à MaxCommande par commande du jeu).
func AConstruire(manque, maxParPassage, abordable int64) int64 {
	if manque <= 0 || abordable <= 0 {
		return 0
	}
	n := manque
	if maxParPassage > 0 && n > maxParPassage {
		n = maxParPassage
	}
	if n > MaxCommande {
		n = MaxCommande
	}
	if n > abordable {
		n = abordable
	}
	if n < 0 {
		return 0
	}
	return n
}

// FormatFlotte résume une flotte en français (« 5000 grand transporteur, 1 éclaireur »).
func FormatFlotte(s ogame.ShipsInfos) string {
	var parts []string
	for _, v := range Vaisseaux {
		if n := s.ByID(v.ID); n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToLower(v.Nom)))
		}
	}
	return strings.Join(parts, ", ")
}
