// Package batiments : tâche « Construction des bâtiments » de Bogam, sur le modèle de la
// section Brain.AutoMine de TBot (version simplifiée, voir Prochain).
//
// Pour chaque planète et chaque lune, la tâche regarde les niveaux des bâtiments, choisit le
// prochain à monter jusqu'au niveau maximum réglé dans l'onglet Réglage, et lance la
// construction quand les ressources sont là. Un seul bâtiment à la fois par planète ou lune.
//
// La tâche dépense de vraies ressources : elle est éteinte tant que l'interrupteur « Actif »
// de l'onglet Réglage n'est pas allumé, et tous les niveaux maximum valent 0 par défaut
// (0 = ne rien construire de ce bâtiment).
package batiments

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section est la clé de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section              = "batiments"
	CleIntervalleMin     = "intervalle_min"
	CleIntervalleMax     = "intervalle_max"
	CleExclure           = "exclure"
	CleEchangeRessources = "echange_ressources"
	ClePrioriteUsines    = "priorite_usines"
)

// Niveau décrit un réglage « niveau maximum » : sa clé dans Réglage, le bâtiment visé,
// et s'il s'applique à la lune (sinon à la planète).
type Niveau struct {
	Cle  string
	ID   ogame.ID
	Lune bool
}

// Niveaux liste tous les réglages de niveau maximum (planète puis lune).
var Niveaux = []Niveau{
	{"mine_metal", ogame.MetalMineID, false},
	{"mine_cristal", ogame.CrystalMineID, false},
	{"synthetiseur_deuterium", ogame.DeuteriumSynthesizerID, false},
	{"centrale_solaire", ogame.SolarPlantID, false},
	{"centrale_fusion", ogame.FusionReactorID, false},
	{"entrepot_metal", ogame.MetalStorageID, false},
	{"entrepot_cristal", ogame.CrystalStorageID, false},
	{"reservoir_deuterium", ogame.DeuteriumTankID, false},
	{"usine_robots", ogame.RoboticsFactoryID, false},
	{"chantier_spatial", ogame.ShipyardID, false},
	{"laboratoire", ogame.ResearchLabID, false},
	{"silo_missiles", ogame.MissileSiloID, false},
	{"usine_nanites", ogame.NaniteFactoryID, false},
	{"terraformeur", ogame.TerraformerID, false},
	{"dock_spatial", ogame.SpaceDockID, false},
	{"scanner_anomalies", ogame.InterstellarAnomalyScannerID, false},
	{"lune_base", ogame.LunarBaseID, true},
	{"lune_usine_robots", ogame.RoboticsFactoryID, true},
	{"lune_porte_saut", ogame.JumpGateID, true},
	{"lune_phalange", ogame.SensorPhalanxID, true},
	{"lune_chantier", ogame.ShipyardID, true},
}

// Noms des bâtiments, pour le journal.
var noms = map[ogame.ID]string{
	ogame.MetalMineID: "mine de métal", ogame.CrystalMineID: "mine de cristal",
	ogame.DeuteriumSynthesizerID: "synthétiseur de deutérium", ogame.SolarPlantID: "centrale solaire",
	ogame.FusionReactorID: "centrale à fusion", ogame.MetalStorageID: "hangar de métal",
	ogame.CrystalStorageID: "hangar de cristal", ogame.DeuteriumTankID: "réservoir de deutérium",
	ogame.RoboticsFactoryID: "usine de robots", ogame.ShipyardID: "chantier spatial",
	ogame.ResearchLabID: "laboratoire de recherche", ogame.MissileSiloID: "silo de missiles",
	ogame.NaniteFactoryID: "usine de nanites", ogame.TerraformerID: "terraformeur",
	ogame.SpaceDockID: "dock spatial", ogame.InterstellarAnomalyScannerID: "scanner d'anomalies interstellaire", ogame.LunarBaseID: "base lunaire",
	ogame.JumpGateID: "porte de saut spatial", ogame.SensorPhalanxID: "phalange de capteur",
}

// Nom donne le nom français d'un bâtiment.
func Nom(id ogame.ID) string {
	if n, ok := noms[id]; ok {
		return n
	}
	return "bâtiment " + id.String()
}

// Cible est une planète ou une lune du joueur.
type Cible struct {
	ID    ogame.CelestialID
	Nom   string
	Coord ogame.Coordinate
	Lune  bool
}

func (c Cible) String() string {
	if c.Lune {
		return fmt.Sprintf("Lune [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
	}
	return fmt.Sprintf("Planète [%d:%d:%d]", c.Coord.Galaxy, c.Coord.System, c.Coord.Position)
}

// Etat est ce que le jeu dit d'une planète ou d'une lune à l'instant du contrôle.
type Etat struct {
	Niveaux          map[ogame.ID]int64 // niveaux des bâtiments (ressources et installations)
	Recherches       map[ogame.ID]int64 // niveaux des technologies du joueur
	Energie          int64              // bilan d'énergie (négatif = manque)
	Dispo            ogame.Resources    // ressources disponibles (métal, cristal, deutérium)
	Capacite         ogame.Resources    // capacité des hangars
	Production       ogame.Resources    // production par heure
	ChampsLibres     int64
	Construction     ogame.ID // bâtiment déjà en construction (0 = aucun)
	ResteConstruct   int64    // secondes avant la fin de cette construction
	RechercheEnCours bool     // une recherche est en cours (le laboratoire ne peut pas monter)
}

// Maxima : niveau maximum voulu par bâtiment (absent = 0 = ne pas construire).
type Maxima map[ogame.ID]int64

// LireMaxima lit les niveaux maximum des planètes (lune = false) ou des lunes (lune = true).
func LireMaxima(entier func(section, cle string) int, lune bool) Maxima {
	m := Maxima{}
	for _, n := range Niveaux {
		if n.Lune == lune {
			m[n.ID] = int64(entier(Section, n.Cle))
		}
	}
	return m
}

func (e Etat) niveau(id ogame.ID) int64 { return e.Niveaux[id] }

// requisOK dit si les prérequis du bâtiment (autres bâtiments et recherches) sont remplis.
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
		} else if e.Niveaux[rid] < lvl {
			return false
		}
	}
	return true
}

// peutMonter : le bâtiment est sous son niveau maximum et ses prérequis sont remplis.
func (e Etat) peutMonter(id ogame.ID, max Maxima) bool {
	if e.niveau(id) >= max[id] {
		return false
	}
	if id == ogame.ResearchLabID && e.RechercheEnCours {
		return false
	}
	return e.requisOK(id)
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

// Ordre fixe des installations de la lune (comme TBot).
var ordreLune = []ogame.ID{ogame.LunarBaseID, ogame.RoboticsFactoryID, ogame.JumpGateID, ogame.SensorPhalanxID, ogame.ShipyardID}

// Bâtiments qui se choisissent au moins cher d'abord sur une planète.
var progression = []ogame.ID{
	ogame.MetalMineID, ogame.CrystalMineID, ogame.DeuteriumSynthesizerID,
	ogame.RoboticsFactoryID, ogame.ShipyardID, ogame.ResearchLabID, ogame.NaniteFactoryID,
	ogame.SpaceDockID, ogame.TerraformerID, ogame.MissileSiloID, ogame.InterstellarAnomalyScannerID,
}

// Prochain choisit le prochain bâtiment à monter (un seul), ou false s'il n'y en a pas.
// Version simplifiée de TBot (sans calcul de retour sur investissement) :
//  1. énergie négative : centrale solaire, sinon centrale à fusion ;
//  2. hangars sous le niveau demandé, quel que soit leur remplissage ;
//  3. sinon le moins cher parmi mines et installations qui ne sont pas au niveau maximum
//     (les prérequis du jeu sont respectés) ;
//  4. lune : base lunaire, usine de robots, porte de saut, phalange, chantier, dans cet ordre.
//
// Le résultat ne dépend que de l'état et des niveaux maximum : on attend les ressources du
// bâtiment choisi plutôt que de dépenser pour un autre.
func Prochain(e Etat, max Maxima, lune bool) (ogame.ID, bool) {
	return choisirProchain(e, max, lune, false)
}

func (t *Tache) prochain(e Etat, max Maxima, lune bool) (ogame.ID, bool) {
	return choisirProchain(e, max, lune, t.param.Booleen(Section, ClePrioriteUsines))
}

func choisirProchain(e Etat, max Maxima, lune, prioriteUsines bool) (ogame.ID, bool) {
	if e.ChampsLibres <= 0 {
		return 0, false
	}
	if lune {
		for _, id := range ordreLune {
			if e.peutMonter(id, max) {
				return id, true
			}
		}
		return 0, false
	}
	if e.Energie < 0 {
		for _, id := range []ogame.ID{ogame.SolarPlantID, ogame.FusionReactorID} {
			if e.peutMonter(id, max) {
				return id, true
			}
		}
	}
	for _, id := range []ogame.ID{ogame.DeuteriumTankID, ogame.CrystalStorageID, ogame.MetalStorageID} {
		if e.peutMonter(id, max) {
			return id, true
		}
	}
	if prioriteUsines {
		if id, ok := moinsCher(e, max, []ogame.ID{ogame.RoboticsFactoryID, ogame.NaniteFactoryID}); ok {
			return id, true
		}
	}
	return moinsCher(e, max, progression)
}

func moinsCher(e Etat, max Maxima, candidats []ogame.ID) (ogame.ID, bool) {
	var meilleur ogame.ID
	var prix float64
	for _, id := range candidats {
		if !e.peutMonter(id, max) {
			continue
		}
		if p := coutSuivant(id, e.niveau(id)); meilleur == 0 || p < prix {
			meilleur, prix = id, p
		}
	}
	return meilleur, meilleur != 0
}

// ParserExclusions lit « 3:333:15, 2:100:4 » : coordonnées des planètes (et de leur lune)
// que la tâche ne doit pas toucher. Un texte vide ne donne aucune exclusion.
func ParserExclusions(s string) (map[[3]int64]bool, error) {
	out := map[[3]int64]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		p := strings.Split(strings.Trim(part, "[]"), ":")
		if len(p) != 3 {
			return nil, fmt.Errorf("coordonnées à exclure invalides : %q (attendu G:S:P, par exemple 3:333:15)", part)
		}
		var c [3]int64
		for i := range p {
			n, err := strconv.ParseInt(strings.TrimSpace(p[i]), 10, 64)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("coordonnées à exclure invalides : %q (attendu G:S:P, par exemple 3:333:15)", part)
			}
			c[i] = n
		}
		out[c] = true
	}
	return out, nil
}

func (c Cible) cle() [3]int64 {
	return [3]int64{c.Coord.Galaxy, c.Coord.System, c.Coord.Position}
}
