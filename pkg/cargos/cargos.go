// Package cargos : tâche « Cargos et rapatriement des ressources » de Bogam, sur le modèle des
// sections AutoCargo et AutoRepatriate de TBot (version simplifiée, voir plus bas ce qui n'est pas
// repris).
//
// À chaque passage, pour chaque planète et lune du compte :
//   - elle construit des cargos si le réglage « cargos à avoir » est supérieur à 0 ;
//   - puis elle envoie les ressources vers la planète ou lune cible (mission Transporter) si une
//     cible est choisie.
//
// Elle est éteinte tant que l'interrupteur « Actif » de l'onglet Réglage n'est pas allumé. Avec les
// réglages par défaut, rien n'est construit (0 cargo à avoir) et rien n'est envoyé (pas de cible).
//
// Ce que cette version ne fait PAS (TBot le fait) :
//   - pas de section « Transports » de TBot (envoi de ressources vers une planète pour que les
//     tâches de construction aient de quoi payer) : seule la remontée vers la cible est reprise ;
//   - un seul rythme de contrôle pour la construction et le rapatriement (TBot en a deux) ;
//   - la vitesse est toujours 100 %, sauf en mode « suivre la banque » (voir plus bas) ;
//   - elle n'attend jamais dans un même passage (emplacements de flotte pleins) : elle reprend au
//     passage suivant ;
//   - la construction n'agit que si la file de production de la planète est vide et si le chantier
//     spatial et l'usine de nanites ne sont pas en travaux (comme TBot) ;
//   - avec « limiter à la capacité » allumé, les cargos ne sont construits que si la capacité de la
//     flotte de la planète est inférieure à ses ressources (TBot en construit aussi dans l'autre cas
//     jusqu'au nombre à garder : ici, ce nombre n'est atteint que si « limiter » est éteint) ;
//   - le carburant du vol est retiré du deutérium chargé, et sa place est réservée dans la soute.
package cargos

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section              = "cargos"
	CleGrands            = "grands_cargos"
	CleGarder            = "cargos_a_garder"
	CleParPassage        = "cargos_par_passage"
	CleLimiter           = "limiter_capacite"
	CleSansLunesBuild    = "sans_lunes_construction"
	CleCible             = "cible"
	CleCibleLune         = "cible_lune"
	CleRessourcesMin     = "ressources_min"
	CleDeutLaisser       = "deut_a_laisser"
	CleDeutLunesSeules   = "deut_lunes_seulement"
	CleSansLunesRapatr   = "sans_lunes_rapatriement"
	CleHasard            = "ordre_hasard"
	CleSauterSiTransport = "sauter_si_transport"
	CleExclure           = "exclure"
	CleSlotsLibres       = "slots_libres"
	CleIntervalleMin     = "intervalle_min"
	CleIntervalleMax     = "intervalle_max"
	CleSuivreBanque      = "suivre_banque"
	CleEcartBanque       = "ecart_banque"
)

// Cles liste toutes les clés de la section (hors « actif »).
var Cles = []string{
	CleGrands, CleGarder, CleParPassage, CleLimiter, CleSansLunesBuild, CleCible, CleCibleLune,
	CleRessourcesMin, CleDeutLaisser, CleDeutLunesSeules, CleSansLunesRapatr, CleHasard,
	CleSauterSiTransport, CleExclure, CleSlotsLibres, CleIntervalleMin, CleIntervalleMax,
	CleSuivreBanque, CleEcartBanque,
}

// ParserCible lit « 3:190:15 » : coordonnées de la cible du rapatriement. lune dit si la cible est la
// lune de ces coordonnées. Un texte vide donne ok=false sans erreur (rien n'est choisi).
func ParserCible(s string, lune bool) (c ogame.Coordinate, ok bool, err error) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "[]"))
	if s == "" {
		return c, false, nil
	}
	mauvais := fmt.Errorf("cible invalide : %q (attendu G:S:P, par exemple 3:190:15)", s)
	p := strings.Split(s, ":")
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
	if n[2] > 16 {
		return c, false, mauvais
	}
	t := ogame.PlanetType
	if lune {
		t = ogame.MoonType
	}
	return ogame.Coordinate{Galaxy: n[0], System: n[1], Position: n[2], Type: t}, true, nil
}

// divHaut : division entière arrondie vers le haut (a >= 0, b > 0).
func divHaut(a, b int64) int64 { return (a + b - 1) / b }

// ACons donne combien de cargos construire sur une planète.
//
//	garder       : nombre de cargos à avoir sur la planète (0 = ne rien construire)
//	deja         : cargos de ce type déjà sur la planète
//	capacite     : capacité de chargement de toute la flotte de la planète
//	ressources   : métal + cristal + deutérium de la planète
//	capUnitaire  : capacité d'un cargo
//	limiter      : ne construire que si la capacité est inférieure aux ressources
//	parPassage   : maximum à construire à ce passage
//	abordable    : nombre de cargos que les ressources permettent de payer
func ACons(garder, deja, capacite, ressources, capUnitaire int64, limiter bool, parPassage, abordable int64) int64 {
	if garder <= 0 || capUnitaire <= 0 || parPassage <= 0 {
		return 0
	}
	var besoin int64
	if limiter {
		if capacite > ressources {
			return 0
		}
		besoin = divHaut(ressources-capacite, capUnitaire)
	} else {
		besoin = garder - deja
	}
	for _, m := range []int64{garder - deja, parPassage, abordable} {
		if besoin > m {
			besoin = m
		}
	}
	if besoin < 0 {
		return 0
	}
	return besoin
}

// Charge est ce qu'un envoi emporte.
type Charge struct {
	Cargos     int64
	Ressources ogame.Resources
	Carburant  int64
}

// Plan calcule l'envoi d'une planète vers la cible. Il renvoie ok=false et la raison quand rien ne doit
// partir.
//
//	res          : ressources de la planète
//	laisser      : deutérium à laisser sur place (déjà mis à 0 pour une planète si « lunes seulement »)
//	minimum      : total minimum à envoyer
//	dispo        : cargos présents
//	capUnitaire  : capacité d'un cargo
//	carburant    : carburant du vol pour n cargos
func Plan(res ogame.Resources, laisser, minimum, dispo, capUnitaire int64, carburant func(n int64) int64) (Charge, bool, string) {
	if capUnitaire <= 0 {
		return Charge{}, false, "capacité d'un cargo inconnue"
	}
	envoi := res
	envoi.Deuterium -= laisser
	if envoi.Deuterium < 0 {
		envoi.Deuterium = 0
	}
	total := envoi.Metal + envoi.Crystal + envoi.Deuterium
	if total <= 0 || total < minimum {
		return Charge{}, false, "ressources sous le minimum"
	}
	if dispo <= 0 {
		return Charge{}, false, "aucun cargo sur place"
	}
	n := divHaut(total, capUnitaire)
	if n > dispo {
		n = dispo
	}
	// Le carburant dépend du nombre de cargos, et sa place est réservée dans la soute : on cherche le
	// nombre de cargos qui porte les ressources et le carburant (deux tours suffisent).
	var fuel int64
	for i := 0; i < 2; i++ {
		fuel = carburant(n)
		m := divHaut(total+fuel, capUnitaire)
		if m > dispo {
			m = dispo
		}
		if m == n {
			break
		}
		n = m
	}
	fuel = carburant(n)
	if res.Deuterium < fuel {
		return Charge{}, false, "pas assez de deutérium pour le vol"
	}
	if d := res.Deuterium - laisser - fuel; d < envoi.Deuterium {
		envoi.Deuterium = d
		if envoi.Deuterium < 0 {
			envoi.Deuterium = 0
		}
	}
	total = envoi.Metal + envoi.Crystal + envoi.Deuterium
	place := n*capUnitaire - fuel
	if place <= 0 {
		return Charge{}, false, "pas de place pour les ressources après le carburant"
	}
	if total > place {
		// Trop pour la soute : chaque ressource est réduite dans la même proportion.
		envoi = ogame.Resources{
			Metal:     envoi.Metal * place / total,
			Crystal:   envoi.Crystal * place / total,
			Deuterium: envoi.Deuterium * place / total,
		}
		total = envoi.Metal + envoi.Crystal + envoi.Deuterium
	}
	if total <= 0 {
		return Charge{}, false, "rien à charger après le carburant"
	}
	return Charge{Cargos: n, Ressources: envoi, Carburant: fuel}, true, ""
}

// MargeBanque : en mode « suivre la banque », les cargos doivent arriver au moins ce délai AVANT la
// banque. La banque repart dès qu'elle est posée (elle n'attend que les rapatriements déjà en route
// vers sa lune) : ce qui arrive après son départ attend la suivante.
const MargeBanque = 20 * time.Second

// VitesseBanque choisit la vitesse des cargos (10 % à 100 %) pour qu'ils arrivent le plus près possible
// de l'arrivée de la banque, mais avant elle.
//
//	restant  : temps qui reste avant l'arrivée de la banque
//	duree    : durée du vol des cargos à une vitesse donnée (1 = 10 % … 10 = 100 %)
//	ecartMax : écart maximum accepté entre l'arrivée des cargos et celle de la banque
//
// Il renvoie la vitesse, l'avance des cargos sur la banque, et ok=false si aucune vitesse ne convient
// (les cargos arriveraient trop tard même à 100 %, ou trop tôt même à 10 %).
func VitesseBanque(restant time.Duration, duree func(ogame.Speed) time.Duration, ecartMax time.Duration) (ogame.Speed, time.Duration, bool) {
	var (
		meilleure ogame.Speed
		avance    time.Duration
		trouve    bool
	)
	for v := ogame.TenPercent; v <= ogame.HundredPercent; v++ {
		a := restant - duree(v)
		if a < MargeBanque || a > ecartMax {
			continue
		}
		if !trouve || a < avance {
			meilleure, avance, trouve = v, a, true
		}
	}
	return meilleure, avance, trouve
}
