// Package formesdevie : tâche « Formes de vie » de Bogam, sur le modèle des sections
// Brain.LifeformAutoMine et Brain.LifeformAutoResearch de TBot (version simplifiée, voir
// ProchainBatiment et ProchaineRecherche).
//
// Pour chaque planète qui a une forme de vie, la tâche monte un bâtiment de forme de vie à la
// fois et lance une recherche de forme de vie à la fois, jusqu'aux niveaux maximum réglés dans
// l'onglet Réglage. Les lunes n'ont pas de forme de vie : elles ne sont jamais touchées.
//
// La tâche dépense de vraies ressources : elle est éteinte tant que l'interrupteur « Actif »
// de l'onglet Réglage n'est pas allumé, et tous les niveaux maximum valent 0 par défaut
// (0 = ne rien monter).
package formesdevie

import (
	"fmt"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section est la clé de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section          = "formes_de_vie"
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
	CleExclure       = "exclure"
)

// NbBatiments : chaque forme de vie a 12 bâtiments, numérotés de 1 à 12 comme dans le jeu
// (les deux derniers chiffres de leur identifiant, 11101 à 11112 pour les Humains, etc.).
// NbRecherches : 18 recherches par forme de vie (3 paliers de 6), numérotées de la même façon.
const (
	NbBatiments  = 12
	NbRecherches = 18
)

// CleBatiment donne la clé de réglage du bâtiment n° idx (1 à 12) : les cinq premiers ont un
// rôle (population, nourriture, technologie, palier 2, palier 3), les suivants sont numérotés.
func CleBatiment(idx int) string {
	switch idx {
	case 1:
		return "base_population"
	case 2:
		return "base_nourriture"
	case 3:
		return "base_techno"
	case 4:
		return "batiment_t2"
	case 5:
		return "batiment_t3"
	}
	return fmt.Sprintf("batiment_%d", idx)
}

// CleRecherche donne la clé de réglage de la recherche n° idx (1 à 18), au même format que
// TBot : tech_11 à tech_16 (palier 1), tech_21 à tech_26 (palier 2), tech_31 à tech_36 (palier 3).
func CleRecherche(idx int) string {
	return fmt.Sprintf("tech_%d%d", (idx-1)/6+1, (idx-1)%6+1)
}

// IDBatiment donne l'identifiant du bâtiment n° idx (1 à 12) de la forme de vie donnée.
func IDBatiment(t ogame.LifeformType, idx int) ogame.ID {
	if t < ogame.Humans || t > ogame.Kaelesh || idx < 1 || idx > NbBatiments {
		return 0
	}
	return ogame.ID(10000 + int64(t)*1000 + 100 + int64(idx))
}

// indexRecherche donne le numéro (1 à 18) d'une recherche de forme de vie, 0 si ce n'en est pas une.
func indexRecherche(id ogame.ID) int {
	if !id.IsLfTech() {
		return 0
	}
	return int(id % 100)
}

// Noms français : on garde le nom du jeu, qui est affiché tel quel (pas de traduction inventée).
func nom(id ogame.ID) string {
	if o := ogame.Objs.ByID(id); o != nil {
		return o.GetName()
	}
	return id.String()
}

// Cible est une planète du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
}

func (c Cible) String() string {
	return fmt.Sprintf("Planète [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

func (c Cible) cle() [3]int64 {
	return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position}
}

// Etat est ce que le jeu dit d'une planète à l'instant du contrôle.
type Etat struct {
	coutsLus   map[ogame.ID]ogame.Resources
	refus      map[ogame.ID]bool
	Type       ogame.LifeformType // forme de vie de la planète (NoneLfType = aucune)
	Batiments  map[ogame.ID]int64 // niveaux des bâtiments de forme de vie
	Recherches map[ogame.ID]int64 // niveaux des technologies du joueur (prérequis éventuels)
	// Techs : les recherches de forme de vie présentes dans les emplacements de la page, avec leur niveau.
	// Une recherche qui n'est dans aucun emplacement ne peut pas être lancée.
	Techs      map[ogame.ID]int64
	Dispo      ogame.Resources // métal, cristal, deutérium disponibles
	Production ogame.Resources // production par heure
	Population int64

	BatimentLf       ogame.ID // bâtiment de forme de vie déjà en construction (0 = aucun)
	ResteBatimentLf  int64    // secondes avant sa fin
	Batiment         ogame.ID // bâtiment ordinaire en construction (0 = aucun)
	ResteBatiment    int64
	RechercheLf      ogame.ID // recherche de forme de vie déjà en cours (0 = aucune)
	ResteRechercheLf int64
}

// Maxima : niveau maximum voulu par bâtiment ou recherche (absent = 0 = ne pas lancer).
type Maxima map[ogame.ID]int64

// LireMaximaBatiments lit les niveaux maximum des 12 bâtiments de la forme de vie.
func LireMaximaBatiments(entier func(section, cle string) int, t ogame.LifeformType) Maxima {
	m := Maxima{}
	for i := 1; i <= NbBatiments; i++ {
		if id := IDBatiment(t, i); id != 0 {
			m[id] = int64(entier(Section, CleBatiment(i)))
		}
	}
	return m
}

// MaximaRecherches : niveau maximum voulu par numéro de recherche (1 à 18). Une recherche porte le
// même numéro dans les quatre formes de vie, et les emplacements de la page peuvent contenir des
// recherches de n'importe quelle forme de vie : le réglage vaut donc pour le numéro.
type MaximaRecherches map[int]int64

// LireMaximaRecherches lit les niveaux maximum des 18 numéros de recherche.
func LireMaximaRecherches(entier func(section, cle string) int) MaximaRecherches {
	m := MaximaRecherches{}
	for i := 1; i <= NbRecherches; i++ {
		m[i] = int64(entier(Section, CleRecherche(i)))
	}
	return m
}

// requisOK dit si les prérequis du bâtiment (autres bâtiments de forme de vie et recherches) sont remplis.
func (e Etat) requisOK(id ogame.ID) bool {
	obj := ogame.Objs.ByID(id)
	if obj == nil {
		return false
	}
	for rid, lvl := range obj.GetRequirements() {
		if rid.IsTech() {
			if e.Recherches[rid] < lvl {
				return false
			}
		} else if e.Batiments[rid] < lvl {
			return false
		}
	}
	return true
}

// valeur ramène un coût à une seule unité (échange 2:1,5:1 → 1 deutérium vaut 2 métal).
func valeur(r ogame.Resources) float64 {
	return float64(r.Metal) + 4.0/3.0*float64(r.Crystal) + 2*float64(r.Deuterium)
}

func prix(id ogame.ID, niveau int64) ogame.Resources {
	obj := ogame.Objs.ByID(id)
	if obj == nil {
		return ogame.Resources{}
	}
	return obj.GetPrice(niveau, ogame.LfBonuses{})
}

// ProchainBatiment choisit le prochain bâtiment de forme de vie à monter, ou false s'il n'y en a pas.
// Version simplifiée de TBot (sans suivi de la faim ni de la population) : parmi les bâtiments
// sous leur niveau maximum, dont les prérequis sont remplis et dont le coût en population est
// couvert, le moins cher d'abord. Le bâtiment de technologie (n° 3) attend la fin d'une recherche
// de forme de vie (règle de TBot). Le résultat ne dépend que de l'état et des niveaux maximum :
// on attend les ressources du bâtiment choisi plutôt que de dépenser pour un autre.
func ProchainBatiment(e Etat, max Maxima) (ogame.ID, bool) {
	var meilleur ogame.ID
	var p float64
	for i := 1; i <= NbBatiments; i++ {
		id := IDBatiment(e.Type, i)
		if id == 0 {
			return 0, false
		}
		niv := e.Batiments[id]
		if niv >= max[id] || !e.requisOK(id) {
			continue
		}
		if i == 3 && e.RechercheLf != 0 {
			continue
		}
		cout := prix(id, niv+1)
		if cout.Population > e.Population {
			continue
		}
		if v := valeur(cout); meilleur == 0 || v < p {
			meilleur, p = id, v
		}
	}
	return meilleur, meilleur != 0
}

// ProchaineRecherche choisit la prochaine recherche de forme de vie à lancer, ou false s'il n'y en a pas.
// Seules les recherches déjà présentes dans un emplacement de la page sont possibles (choisir une
// nouvelle recherche pour un emplacement vide n'est pas fait). Parmi elles, celles sous leur
// niveau maximum, la moins chère d'abord.
func ProchaineRecherche(e Etat, max MaximaRecherches) (ogame.ID, bool) {
	var meilleur ogame.ID
	var p float64
	for id, niv := range e.Techs {
		if niv >= max[indexRecherche(id)] {
			continue
		}
		v := valeur(prix(id, niv+1))
		if meilleur == 0 || v < p || (v == p && id < meilleur) {
			meilleur, p = id, v
		}
	}
	return meilleur, meilleur != 0
}
