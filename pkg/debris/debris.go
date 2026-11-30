// Package debris : tâche « Récolte des champs de débris » de Bogam, sur le modèle de la section
// AutoHarvest de TBot (version simplifiée, voir plus bas ce qui change).
//
// À chaque passage, la tâche lit la vue Galaxie des systèmes où le joueur a une planète. Elle y
// repère les champs de débris des planètes du joueur (position de la planète) et le champ de débris
// de l'espace profond (position 16, laissé par les expéditions), puis envoie des recycleurs (champs
// de débris) ou des éclaireurs (espace profond) sur ceux qui dépassent les seuils réglés. Elle est
// éteinte tant que l'interrupteur « Actif » de l'onglet Réglage n'est pas allumé.
//
// Ce qui diffère de TBot :
//   - le nombre de vaisseaux envoyés est celui que le jeu annonce comme nécessaire (« vaisseaux
//     requis » de la vue Galaxie), limité à ceux qui sont présents ;
//   - la tâche ne lit que le système de chaque planète pour l'espace profond (pas d'option pour
//     répartir sur plusieurs systèmes autour : elle dépend de la tâche Expéditions) ;
//   - entre deux passages, elle attend le délai réglé (TBot attend le retour de la première flotte) :
//     un champ déjà visé par une flotte en route n'est jamais visé une seconde fois.
package debris

import "github.com/alaingilbert/ogame/pkg/ogame"

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section          = "debris"
	ClePropres       = "champs_propres"
	CleEspaceProfond = "espace_profond"
	CleMinPropres    = "min_propres"
	CleMinProfond    = "min_espace_profond"
	CleSlotsLibres   = "slots_libres"
	CleIntervalleMin = "intervalle_min"
	CleIntervalleMax = "intervalle_max"
)

// PositionProfonde : position de l'espace profond dans un système (champ de débris des expéditions).
const PositionProfonde = 16

// Champ est un champ de débris lu dans la vue Galaxie. Requis est le nombre de vaisseaux (recycleurs
// ou éclaireurs) que le jeu annonce pour tout récolter.
type Champ struct {
	Metal, Cristal, Deuterium int64
	Requis                    int64
}

// Total : métal + cristal + deutérium.
func (c Champ) Total() int64 { return c.Metal + c.Cristal + c.Deuterium }

// Corps est une planète ou une lune du joueur d'où peut partir une récolte.
type Corps struct {
	ID    ogame.CelestialID
	Coord ogame.Coordinate
	Lune  bool
}

func (c Corps) cle() [3]int64 { return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position} }
