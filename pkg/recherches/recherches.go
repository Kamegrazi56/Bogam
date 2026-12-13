// Package recherches : tâche « Recherches » de Bogam, sur le modèle de la section
// Brain.AutoResearch de TBot (version simplifiée, voir Prochain).
//
// La tâche travaille sur une seule planète (celle choisie dans l'onglet Réglage, sinon celle qui a
// le plus gros laboratoire). Elle regarde les niveaux des recherches du joueur, choisit la
// prochaine à monter jusqu'au niveau maximum réglé et la lance quand les ressources sont là.
// Une seule recherche à la fois (le jeu n'en accepte pas deux).
//
// La tâche dépense de vraies ressources : elle est éteinte tant que l'interrupteur « Actif »
// de l'onglet Réglage n'est pas allumé, et tous les niveaux maximum valent 0 par défaut
// (0 = ne rien rechercher).
package recherches

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Clés de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section              = "recherches"
	ClePlanete           = "planete"
	CleIntervalleMin     = "intervalle_min"
	CleIntervalleMax     = "intervalle_max"
	CleEchangeRessources = "echange_ressources"
)

// Niveau décrit un réglage « niveau maximum » : sa clé dans Réglage et la recherche visée.
type Niveau struct {
	Cle string
	ID  ogame.ID
}

// Niveaux liste les recherches réglables : ce sont celles de la section Brain.AutoResearch de TBot.
var Niveaux = []Niveau{
	{"energie", ogame.EnergyTechnologyID},
	{"laser", ogame.LaserTechnologyID},
	{"ions", ogame.IonTechnologyID},
	{"hyperespace", ogame.HyperspaceTechnologyID},
	{"plasma", ogame.PlasmaTechnologyID},
	{"combustion", ogame.CombustionDriveID},
	{"impulsion", ogame.ImpulseDriveID},
	{"propulsion_hyperespace", ogame.HyperspaceDriveID},
	{"espionnage", ogame.EspionageTechnologyID},
	{"ordinateur", ogame.ComputerTechnologyID},
	{"astrophysique", ogame.AstrophysicsID},
	{"reseau_recherche", ogame.IntergalacticResearchNetworkID},
	{"armes", ogame.WeaponsTechnologyID},
	{"bouclier", ogame.ShieldingTechnologyID},
	{"protection", ogame.ArmourTechnologyID},
}

// Noms des recherches, pour le journal.
var noms = map[ogame.ID]string{
	ogame.EnergyTechnologyID: "technologie énergie", ogame.LaserTechnologyID: "technologie laser",
	ogame.IonTechnologyID: "technologie ions", ogame.HyperspaceTechnologyID: "technologie hyperespace",
	ogame.PlasmaTechnologyID: "technologie plasma", ogame.CombustionDriveID: "réacteur à combustion",
	ogame.ImpulseDriveID: "réacteur à impulsion", ogame.HyperspaceDriveID: "propulsion hyperespace",
	ogame.EspionageTechnologyID: "technologie espionnage", ogame.ComputerTechnologyID: "technologie ordinateur",
	ogame.AstrophysicsID: "astrophysique", ogame.IntergalacticResearchNetworkID: "réseau de recherche intergalactique",
	ogame.WeaponsTechnologyID: "technologie armes", ogame.ShieldingTechnologyID: "technologie bouclier",
	ogame.ArmourTechnologyID: "technologie protection des vaisseaux",
}

// Nom donne le nom français d'une recherche.
func Nom(id ogame.ID) string {
	if n, ok := noms[id]; ok {
		return n
	}
	return "recherche " + id.String()
}

// Cible est une planète du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Nom   string
	Coord ogame.Coordinate
}

func (c Cible) String() string {
	return fmt.Sprintf("Planète [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

// Etat est ce que le jeu dit de la planète et des recherches à l'instant du contrôle.
type Etat struct {
	Recherches     map[ogame.ID]int64 // niveaux des technologies du joueur
	Laboratoire    int64              // niveau du laboratoire de la planète
	Dispo          ogame.Resources    // ressources disponibles sur la planète
	Production     ogame.Resources    // production par heure
	Recherche      ogame.ID           // recherche déjà en cours (0 = aucune)
	ResteRecherche int64              // secondes avant la fin de cette recherche
	LaboEnHausse   bool               // le laboratoire est en construction (le jeu bloque alors les recherches)
	ResteLabo      int64              // secondes avant la fin de cette construction
}

// Maxima : niveau maximum voulu par recherche (absent = 0 = ne pas rechercher).
type Maxima map[ogame.ID]int64

// LireMaxima lit les niveaux maximum réglés.
func LireMaxima(entier func(section, cle string) int) Maxima {
	m := Maxima{}
	for _, n := range Niveaux {
		m[n.ID] = int64(entier(Section, n.Cle))
	}
	return m
}

// AucunMaximum dit si tous les niveaux maximum valent 0 (rien à faire, inutile de lire le jeu).
func (m Maxima) AucunMaximum() bool {
	for _, v := range m {
		if v > 0 {
			return false
		}
	}
	return true
}

// requisOK dit si les prérequis de la recherche (laboratoire et autres recherches) sont remplis.
func (e Etat) requisOK(id ogame.ID) bool {
	obj := ogame.Objs.ByID(id)
	if obj == nil {
		return false
	}
	for rid, lvl := range obj.GetRequirements() {
		switch {
		case rid == ogame.ResearchLabID:
			if e.Laboratoire < lvl {
				return false
			}
		case rid.IsTech():
			if e.Recherches[rid] < lvl {
				return false
			}
		default:
			return false // prérequis inconnu : on ne lance pas
		}
	}
	return true
}

// valeur ramène un coût à une seule unité (échange 2:1,5:1 → 1 deutérium vaut 2 métal).
func valeur(r ogame.Resources) float64 {
	return float64(r.Metal) + 4.0/3.0*float64(r.Crystal) + 2*float64(r.Deuterium)
}

func coutSuivant(id ogame.ID, niveau int64) float64 {
	obj := ogame.Objs.ByID(id)
	if obj == nil {
		return 0
	}
	return valeur(obj.GetPrice(niveau+1, ogame.LfBonuses{}))
}

// Prochain choisit la prochaine recherche à monter (une seule), ou false s'il n'y en a pas.
// Version simplifiée de TBot : parmi les recherches sous leur niveau maximum et dont les
// prérequis du jeu sont remplis, la moins chère est choisie. TBot y ajoute des priorités
// (astrophysique, plasma, énergie, réseau) calculées avec un retour sur investissement que
// Bogam n'a pas ; elles ne sont pas reprises.
// Le résultat ne dépend que de l'état et des niveaux maximum : on attend les ressources de la
// recherche choisie plutôt que de dépenser pour une autre.
func Prochain(e Etat, max Maxima) (ogame.ID, bool) {
	var meilleur ogame.ID
	var prix float64
	for _, n := range Niveaux {
		if e.Recherches[n.ID] >= max[n.ID] || !e.requisOK(n.ID) {
			continue
		}
		if p := coutSuivant(n.ID, e.Recherches[n.ID]); meilleur == 0 || p < prix {
			meilleur, prix = n.ID, p
		}
	}
	return meilleur, meilleur != 0
}

// ParserPlanete lit « 3:333:15 » : coordonnées de la planète qui lance les recherches.
// Un texte vide veut dire « la planète au plus gros laboratoire » (ok = false, sans erreur).
func ParserPlanete(s string) (coord [3]int64, ok bool, err error) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "[]"))
	if s == "" {
		return coord, false, nil
	}
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return coord, false, fmt.Errorf("planète invalide : %q (attendu G:S:P, par exemple 3:333:15)", s)
	}
	for i := range p {
		n, e := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
		if e != nil || n < 1 {
			return coord, false, fmt.Errorf("planète invalide : %q (attendu G:S:P, par exemple 3:333:15)", s)
		}
		coord[i] = n
	}
	return coord, true, nil
}

func (c Cible) cle() [3]int64 {
	return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position}
}
