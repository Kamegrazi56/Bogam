// Package centrecontrole : tâche « Centre de contrôle » de Bogam. Le centre de contrôle est un
// onglet de la page Scanner d'IA (Orion) du jeu : il contient 7 bâtiments qui se développent
// chacun planète par planète (identifiants 4001 à 4007).
//
// Pour chaque planète, la tâche regarde les niveaux, choisit le bâtiment le moins cher parmi
// ceux qui n'ont pas atteint leur niveau maximum réglé dans l'onglet Réglage, et lance
// l'amélioration quand les ressources sont là. Un seul lancement à la fois par planète.
//
// La tâche dépense de vraies ressources : elle est éteinte tant que l'interrupteur « Actif »
// de l'onglet Réglage n'est pas allumé, et tous les niveaux maximum valent 0 par défaut
// (0 = ne rien construire de ce bâtiment).
package centrecontrole

import (
	"fmt"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section est la clé de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section          = "centre_controle"
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
	CleExclure       = "exclure"
)

// Batiment est un bâtiment du centre de contrôle : son identifiant dans le jeu, sa clé de
// réglage (niveau maximum voulu) et son nom, tel que le jeu l'affiche.
type Batiment struct {
	ID  ogame.ID
	Cle string
	Nom string
}

// Batiments liste les 7 bâtiments dans l'ordre de la page du jeu.
var Batiments = []Batiment{
	{4001, "collecte", "Centre de collecte intergalactique"},
	{4002, "lithium", "Laboratoire d'électrolyse à lithium"},
	{4003, "recyclage_metal", "Station de recyclage du métal"},
	{4004, "cristaux", "Traitement de cristaux"},
	{4005, "analyse", "Centre d'analyse des anomalies"},
	{4006, "reservoir_deuterium", "Réservoir à deutérium haute pression"},
	{4007, "catalyseur", "Catalyseur de conversion"},
}

// Nom donne le nom d'un bâtiment du centre de contrôle.
func Nom(id ogame.ID) string {
	for _, b := range Batiments {
		if b.ID == id {
			return b.Nom
		}
	}
	return "bâtiment " + id.String()
}

// Cible est une planète du joueur (les lunes n'ont pas de centre de contrôle dans la liste du jeu).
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
	Niveaux    map[ogame.ID]int64 // niveaux des 7 bâtiments
	Autorise   map[ogame.ID]bool  // le jeu laisse développer ce bâtiment maintenant
	Dispo      ogame.Resources    // métal, cristal, deutérium disponibles
	Production ogame.Resources    // production par heure
}

// Maxima : niveau maximum voulu par bâtiment (absent = 0 = ne pas construire).
type Maxima map[ogame.ID]int64

// LireMaxima lit les niveaux maximum des 7 bâtiments.
func LireMaxima(entier func(section, cle string) int) Maxima {
	m := Maxima{}
	for _, b := range Batiments {
		m[b.ID] = int64(entier(Section, b.Cle))
	}
	return m
}

// Candidats donne les bâtiments sous leur niveau maximum, dans l'ordre de la page du jeu.
func Candidats(e Etat, max Maxima) []ogame.ID {
	out := []ogame.ID{}
	for _, b := range Batiments {
		if _, ok := e.Niveaux[b.ID]; ok && e.Niveaux[b.ID] < max[b.ID] {
			out = append(out, b.ID)
		}
	}
	return out
}

// valeur ramène un coût à une seule unité (échange 2:1,5:1 → 1 deutérium vaut 2 métal).
func valeur(r ogame.Resources) float64 {
	return float64(r.Metal) + 4.0/3.0*float64(r.Crystal) + 2*float64(r.Deuterium)
}

// MoinsCher choisit le bâtiment le moins cher parmi les candidats (à égalité, le premier de la
// page). Le coût de chaque candidat est lu dans le jeu : couts[id]. Un candidat sans coût connu
// est ignoré. Le résultat ne dépend que de l'état : on attend les ressources du bâtiment choisi
// plutôt que de dépenser pour un autre.
func MoinsCher(candidats []ogame.ID, couts map[ogame.ID]ogame.Resources) (ogame.ID, bool) {
	var meilleur ogame.ID
	var p float64
	for _, id := range candidats {
		c, ok := couts[id]
		if !ok {
			continue
		}
		if v := valeur(c); meilleur == 0 || v < p {
			meilleur, p = id, v
		}
	}
	return meilleur, meilleur != 0
}
