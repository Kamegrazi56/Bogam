// Package transport partage le moteur de transport de ressources entre planètes (grands
// transporteurs uniquement, mission Transporter) et la coordination entre l'onglet Construire
// et les tâches automatiques Bâtiments et Recherches.
//
// Règles partagées :
//   - planètes uniquement, sauf le transport de la Banque vers sa planète liée pendant une escale ;
//   - grands transporteurs uniquement, au moins MinCargos (2) par envoi ;
//   - aucun envoi si l'ensemble des planètes ne couvre pas le coût complet (carburant compris) ;
//   - coordination et arbitrage de priorité entre Construire, Bâtiments et Recherches : la première
//     construction ou recherche payable part, et si plusieurs sont payables ensemble, celle qui
//     consomme le plus de ressources (total métal + cristal + deutérium) passe devant.
package transport

import (
	"fmt"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

const (
	// MinCargos : nombre minimum de grands transporteurs par envoi (observé dans le jeu : avec 1 seul
	// grand transporteur, la mission Transporter n'est pas proposée). Identique à banque.MinCargos.
	MinCargos     = 2
	maxIterations = 6
)

// Planete représente une planète du joueur (jamais une lune).
type Planete struct {
	ID    ogame.CelestialID
	Nom   string
	Coord ogame.Coordinate
}

// EstLune dit si une coordonnée désigne une lune.
func EstLune(c ogame.Coordinate) bool {
	return c.Type == ogame.MoonType
}

// LuneLiee vérifie qu'un transport va d'une lune à sa propre planète.
func LuneLiee(lune, planete ogame.Coordinate) bool {
	return lune.Type == ogame.MoonType && planete.Type == ogame.PlanetType &&
		lune.Galaxy > 0 && lune.System > 0 && lune.Position > 0 &&
		lune.Galaxy == planete.Galaxy && lune.System == planete.System && lune.Position == planete.Position
}

func donneurAutorise(de, vers Planete, banque ogame.CelestialID) bool {
	return !EstLune(de.Coord) && !EstLune(vers.Coord) ||
		banque != 0 && de.ID == banque && LuneLiee(de.Coord, vers.Coord)
}

// Donneur décrit le stock disponible sur une planète (ressources et grands transporteurs à quai).
type Donneur struct {
	Planete    Planete
	Ressources ogame.Resources
	Cargos     int64 // grands transporteurs à quai
	CapCargo   int64 // capacité d'un grand transporteur
}

// Calculs : calculs locaux de carburant et de durée de vol de grands transporteurs à 100 %.
type Calculs interface {
	Carburant(de, vers ogame.Coordinate, n int64) int64
	Duree(de, vers ogame.Coordinate) time.Duration
}

// Envoi est un vol planifié de grands transporteurs d'une planète vers une autre.
type Envoi struct {
	De        Planete
	Vers      Planete
	DeNom     string
	VersNom   string
	N         int64
	Charge    ogame.Resources
	Carburant int64
	Duree     time.Duration
}

// Resultat donne le résultat d'un calcul de couverture d'un coût sur une planète cible.
type Resultat struct {
	Couvert bool
	Propre  ogame.Resources // ressources utilisées sur place sur la planète cible
	Envois  []Envoi         // vide si le coût est entièrement couvert sur place
	Raison  string          // explication si Couvert est faux
}

// Res3 ne conserve que métal, cristal et deutérium.
func Res3(r ogame.Resources) ogame.Resources {
	return ogame.Resources{Metal: r.Metal, Crystal: r.Crystal, Deuterium: r.Deuterium}
}

// Positif dit si au moins une ressource (métal, cristal ou deutérium) est strictement positive.
func Positif(r ogame.Resources) bool {
	return r.Metal > 0 || r.Crystal > 0 || r.Deuterium > 0
}

// Total donne la somme métal + cristal + deutérium.
func Total(r ogame.Resources) int64 {
	return r.Metal + r.Crystal + r.Deuterium
}

// Min64 renvoie le plus petit de deux entiers.
func Min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// Manque donne ce qui manque à dispo pour couvrir besoin (zéro partout si tout est couvert).
func Manque(besoin, dispo ogame.Resources) ogame.Resources {
	var m ogame.Resources
	if besoin.Metal > dispo.Metal {
		m.Metal = besoin.Metal - dispo.Metal
	}
	if besoin.Crystal > dispo.Crystal {
		m.Crystal = besoin.Crystal - dispo.Crystal
	}
	if besoin.Deuterium > dispo.Deuterium {
		m.Deuterium = besoin.Deuterium - dispo.Deuterium
	}
	return m
}

// Deduit soustrait reserve de stock sans jamais descendre sous zéro.
func Deduit(stock, reserve ogame.Resources) ogame.Resources {
	out := Res3(stock)
	out.Metal -= reserve.Metal
	if out.Metal < 0 {
		out.Metal = 0
	}
	out.Crystal -= reserve.Crystal
	if out.Crystal < 0 {
		out.Crystal = 0
	}
	out.Deuterium -= reserve.Deuterium
	if out.Deuterium < 0 {
		out.Deuterium = 0
	}
	return out
}

// CoordTexte écrit les coordonnées au format [galaxie:système:position].
func CoordTexte(c ogame.Coordinate) string {
	if c.Galaxy == 0 && c.System == 0 && c.Position == 0 {
		return ""
	}
	return fmt.Sprintf("[%d:%d:%d]", c.Galaxy, c.System, c.Position)
}

// NomPlanete donne le nom de la planète, ou ses coordonnées s'il est vide.
func NomPlanete(p Planete) string {
	if p.Nom != "" {
		return p.Nom
	}
	return CoordTexte(p.Coord)
}

// NomCoord associe le nom et les coordonnées de la planète pour l'affichage et les journaux.
func NomCoord(p Planete) string {
	n := NomPlanete(p)
	if c := CoordTexte(p.Coord); c != "" && c != n {
		n += " " + c
	}
	return n
}

// Milliers formate un entier avec des espaces comme séparateurs de milliers.
func Milliers(v int64) string {
	s := fmt.Sprintf("%d", v)
	neg := false
	if v < 0 {
		neg, s = true, s[1:]
	}
	out := ""
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += " "
		}
		out += string(ch)
	}
	if neg {
		out = "-" + out
	}
	return out
}

// TexteRes écrit les ressources non nulles pour un message lisible.
func TexteRes(r ogame.Resources) string {
	s := ""
	add := func(nom string, v int64) {
		if v <= 0 {
			return
		}
		if s != "" {
			s += ", "
		}
		s += fmt.Sprintf("%s %s", nom, Milliers(v))
	}
	add("métal", r.Metal)
	add("cristal", r.Crystal)
	add("deutérium", r.Deuterium)
	if s == "" {
		return "rien"
	}
	return s
}

// CalculerEnvois tente de couvrir cout sur cible : d'abord avec les ressources locales de cible,
// puis avec des envois de grands transporteurs depuis les autres planètes de donneurs.
//
// Les lunes (en cible ou parmi les donneurs) sont toujours ignorées/refusées.
// Si tout le coût (carburant compris) est couvert, libres et cargos sont mis à jour sur place
// pour réserver ce qui est engagé ; sinon rien n'est modifié.
func CalculerEnvois(
	cible Planete,
	cout ogame.Resources,
	donneurs []Donneur,
	libres map[ogame.CelestialID]ogame.Resources,
	cargos map[ogame.CelestialID]int64,
	calc Calculs,
) Resultat {
	return calculerEnvois(cible, cout, donneurs, libres, cargos, calc, 0)
}

// CalculerEnvoisEscale autorise le don de cette seule lune vers sa planète liée.
func CalculerEnvoisEscale(cible Planete, cout ogame.Resources, donneurs []Donneur, calc Calculs, banque ogame.CelestialID) Resultat {
	libres := make(map[ogame.CelestialID]ogame.Resources, len(donneurs))
	cargos := make(map[ogame.CelestialID]int64, len(donneurs))
	for _, d := range donneurs {
		libres[d.Planete.ID] = Res3(d.Ressources)
		cargos[d.Planete.ID] = d.Cargos
	}
	return calculerEnvois(cible, cout, donneurs, libres, cargos, calc, banque)
}

func calculerEnvois(cible Planete, cout ogame.Resources, donneurs []Donneur, libres map[ogame.CelestialID]ogame.Resources, cargos map[ogame.CelestialID]int64, calc Calculs, banque ogame.CelestialID) Resultat {
	if EstLune(cible.Coord) {
		return Resultat{Raison: "les échanges de ressources ne s'appliquent pas aux lunes"}
	}
	cout = Res3(cout)
	if !Positif(cout) {
		return Resultat{Raison: "coût illisible dans le jeu"}
	}
	// Les donneurs exclus ne comptent pas dans le stock disponible.
	planetes := make([]Donneur, 0, len(donneurs))
	cibleDansDonneurs := false
	for _, d := range donneurs {
		if !donneurAutorise(d.Planete, cible, banque) {
			continue
		}
		if d.Planete.ID == cible.ID {
			cibleDansDonneurs = true
		}
		planetes = append(planetes, d)
	}

	ici := Res3(libres[cible.ID])
	propre := ogame.Resources{
		Metal:     Min64(ici.Metal, cout.Metal),
		Crystal:   Min64(ici.Crystal, cout.Crystal),
		Deuterium: Min64(ici.Deuterium, cout.Deuterium),
	}
	besoin := Manque(cout, propre)
	if !Positif(besoin) {
		if libres != nil {
			libres[cible.ID] = ogame.Resources{
				Metal:     ici.Metal - propre.Metal,
				Crystal:   ici.Crystal - propre.Crystal,
				Deuterium: ici.Deuterium - propre.Deuterium,
			}
		}
		return Resultat{Couvert: true, Propre: propre}
	}

	// Contrôle global d'abord : les ressources libres de toutes les planètes couvrent-elles le coût ?
	var somme ogame.Resources
	if !cibleDansDonneurs {
		somme = ici
	}
	for _, d := range planetes {
		r := Res3(libres[d.Planete.ID])
		somme.Metal += r.Metal
		somme.Crystal += r.Crystal
		somme.Deuterium += r.Deuterium
	}
	if m := Manque(cout, somme); Positif(m) {
		return Resultat{
			Raison: "les ressources encore libres de toutes les planètes ne suffisent pas (manque " + TexteRes(m) + ")",
		}
	}

	// Copies : rien n'est réservé tant que la planète cible n'est pas entièrement couverte.
	lib := map[ogame.CelestialID]ogame.Resources{}
	for k, v := range libres {
		lib[k] = Res3(v)
	}
	car := map[ogame.CelestialID]int64{}
	for k, v := range cargos {
		car[k] = v
	}
	lib[cible.ID] = ogame.Resources{
		Metal:     ici.Metal - propre.Metal,
		Crystal:   ici.Crystal - propre.Crystal,
		Deuterium: ici.Deuterium - propre.Deuterium,
	}

	var envois []Envoi
	raisons := map[string]bool{}
	for Positif(besoin) {
		// Le donneur qui apporte le plus de ce qui manque (moins de vols).
		best, bestApport := -1, int64(0)
		for i, d := range planetes {
			if d.Planete.ID == cible.ID {
				continue
			}
			r := lib[d.Planete.ID]
			a := Min64(r.Metal, besoin.Metal) + Min64(r.Crystal, besoin.Crystal) + Min64(r.Deuterium, besoin.Deuterium)
			if a > bestApport {
				best, bestApport = i, a
			}
		}
		if best < 0 {
			break
		}
		d := planetes[best]
		env, raison := envoiDepuis(d, cible, lib[d.Planete.ID], car[d.Planete.ID], besoin, calc)
		if raison != "" {
			raisons[NomCoord(d.Planete)+" : "+raison] = true
			// Ce donneur ne peut rien apporter : on le retire pour cette planète.
			lib[d.Planete.ID] = ogame.Resources{}
			continue
		}
		r := lib[d.Planete.ID]
		lib[d.Planete.ID] = ogame.Resources{
			Metal:     r.Metal - env.Charge.Metal,
			Crystal:   r.Crystal - env.Charge.Crystal,
			Deuterium: r.Deuterium - env.Charge.Deuterium - env.Carburant,
		}
		car[d.Planete.ID] -= env.N
		besoin = Manque(besoin, env.Charge)
		envois = append(envois, env)
		if EstLune(d.Planete.Coord) {
			lib[d.Planete.ID] = ogame.Resources{} // un seul vol depuis la lune pendant l’escale
		}
	}

	if Positif(besoin) {
		msg := "les ressources existent mais ne peuvent pas toutes être transportées (manque " + TexteRes(besoin) + ")"
		cles := make([]string, 0, len(raisons))
		for r := range raisons {
			cles = append(cles, r)
		}
		sort.Strings(cles)
		for _, r := range cles {
			msg += " ; " + r
		}
		return Resultat{Raison: msg}
	}

	// Couverte : on réserve pour de bon. Les ressources des donneurs retirés pour cette planète
	// leur sont rendues (seuls les envois retenus comptent).
	if libres != nil {
		libres[cible.ID] = lib[cible.ID]
	}
	for _, env := range envois {
		id := env.De.ID
		if libres != nil {
			r := libres[id]
			r.Metal -= env.Charge.Metal
			r.Crystal -= env.Charge.Crystal
			r.Deuterium -= env.Charge.Deuterium + env.Carburant
			libres[id] = r
		}
		if cargos != nil {
			cargos[id] -= env.N
		}
	}
	return Resultat{Couvert: true, Propre: propre, Envois: envois}
}

// SimulerEnvois évalue si cout peut être couvert sur cible avec donneurs, sans modifier donneurs.
func SimulerEnvois(cible Planete, cout ogame.Resources, donneurs []Donneur, calc Calculs) Resultat {
	libres := make(map[ogame.CelestialID]ogame.Resources, len(donneurs))
	cargos := make(map[ogame.CelestialID]int64, len(donneurs))
	for _, d := range donneurs {
		if EstLune(d.Planete.Coord) {
			continue
		}
		libres[d.Planete.ID] = Res3(d.Ressources)
		cargos[d.Planete.ID] = d.Cargos
	}
	return CalculerEnvois(cible, cout, donneurs, libres, cargos, calc)
}

// envoiDepuis calcule un vol du donneur vers cible : charge (au plus ce qui manque), nombre de
// grands transporteurs (au moins MinCargos) et carburant pris sur le deutérium du donneur (qui
// occupe aussi de la place en soute). Renvoie une raison non vide si le donneur ne peut rien envoyer.
func envoiDepuis(d Donneur, vers Planete, libre ogame.Resources, cargos int64, besoin ogame.Resources, calc Calculs) (Envoi, string) {
	if calc == nil {
		return Envoi{}, "calcul de vol indisponible"
	}
	capU := d.CapCargo
	if capU <= 0 {
		return Envoi{}, "capacité d'un grand transporteur inconnue"
	}
	if cargos < MinCargos {
		return Envoi{}, fmt.Sprintf("moins de %d grands transporteurs libres", MinCargos)
	}
	prendre := ogame.Resources{
		Metal:     Min64(libre.Metal, besoin.Metal),
		Crystal:   Min64(libre.Crystal, besoin.Crystal),
		Deuterium: Min64(libre.Deuterium, besoin.Deuterium),
	}
	var n, fuel int64
	for i := 0; i < maxIterations; i++ {
		besoinN := (Total(prendre) + fuel + capU - 1) / capU
		if besoinN < MinCargos {
			besoinN = MinCargos
		}
		if besoinN > cargos {
			besoinN = cargos
		}
		n = besoinN
		fuel = calc.Carburant(d.Planete.Coord, vers.Coord, n)
		if libre.Deuterium < fuel {
			return Envoi{}, fmt.Sprintf("pas assez de deutérium pour le vol (%s nécessaire)", Milliers(fuel))
		}
		if prendre.Deuterium > libre.Deuterium-fuel {
			prendre.Deuterium = libre.Deuterium - fuel
		}
		place := n*capU - fuel
		if place <= 0 {
			return Envoi{}, "pas de place dans la soute après le carburant"
		}
		if Total(prendre) > place && n < cargos {
			continue
		}
		break
	}
	// Dernier contrôle : jamais plus que la soute (deutérium, puis cristal, puis métal).
	if place := n*capU - fuel; Total(prendre) > place {
		if place < 0 {
			place = 0
		}
		reste := place
		pr := ogame.Resources{}
		pr.Deuterium = Min64(prendre.Deuterium, reste)
		reste -= pr.Deuterium
		pr.Crystal = Min64(prendre.Crystal, reste)
		reste -= pr.Crystal
		pr.Metal = Min64(prendre.Metal, reste)
		prendre = pr
	}
	if !Positif(prendre) {
		return Envoi{}, "rien à charger après le carburant"
	}
	duree := calc.Duree(d.Planete.Coord, vers.Coord)
	return Envoi{
		De:        d.Planete,
		Vers:      vers,
		DeNom:     NomCoord(d.Planete),
		VersNom:   NomCoord(vers),
		N:         n,
		Charge:    prendre,
		Carburant: fuel,
		Duree:     duree,
	}, ""
}

// EtatVerif indique le résultat du contrôle préalable des donneurs et des emplacements de flotte.
type EtatVerif int

const (
	VerifOK EtatVerif = iota
	VerifErreur
	VerifRessources
	VerifCargos
	VerifSlots
)

// ResultatVerif détaille le contrôle préalable avant l'envoi de transports.
type ResultatVerif struct {
	Etat    EtatVerif
	Message string
}

// VerifierDonneursEtSlots relit le stock réel de chaque planète donneuse (en soustrayant les
// réservations actives éventuelles du coordinateur) et le nombre d'emplacements de flotte libres.
// Aucun envoi n'est effectué ici.
func VerifierDonneursEtSlots(
	envois []Envoi,
	lireStock func(Planete) (ogame.Resources, int64, error),
	lireSlots func() (int64, error),
	coord *Coordinateur,
	exclureResID string,
) ResultatVerif {
	return VerifierDonneursEscale(envois, lireStock, lireSlots, coord, exclureResID, 0)
}

// VerifierDonneursEscale vérifie aussi le transport de la lune de la banque vers sa planète liée.
func VerifierDonneursEscale(envois []Envoi, lireStock func(Planete) (ogame.Resources, int64, error), lireSlots func() (int64, error), coord *Coordinateur, exclureResID string, banque ogame.CelestialID) ResultatVerif {
	if len(envois) == 0 {
		return ResultatVerif{Etat: VerifOK}
	}
	parDonneur := map[ogame.CelestialID]ogame.Resources{}
	cargosDonneur := map[ogame.CelestialID]int64{}
	for _, env := range envois {
		if !donneurAutorise(env.De, env.Vers, banque) {
			return ResultatVerif{Etat: VerifErreur, Message: "échange de ressources interdit depuis ou vers une lune"}
		}
		r := parDonneur[env.De.ID]
		r.Metal += env.Charge.Metal
		r.Crystal += env.Charge.Crystal
		r.Deuterium += env.Charge.Deuterium + env.Carburant
		parDonneur[env.De.ID] = r
		cargosDonneur[env.De.ID] += env.N
	}
	for _, env := range envois {
		besoin, ok := parDonneur[env.De.ID]
		if !ok {
			continue
		}
		delete(parDonneur, env.De.ID)
		stock, cargos, err := lireStock(env.De)
		if err != nil {
			return ResultatVerif{Etat: VerifErreur, Message: env.DeNom + " illisible (" + err.Error() + "), nouvel essai dans 2 minutes"}
		}
		stockLibre := Res3(stock)
		cargosLibres := cargos
		if coord != nil {
			stockLibre = Deduit(stockLibre, coord.RessourcesReservees(env.De.ID, exclureResID))
			cargosLibres -= coord.CargosReserves(env.De.ID, exclureResID)
			if cargosLibres < 0 {
				cargosLibres = 0
			}
		}
		if m := Manque(besoin, stockLibre); Positif(m) {
			return ResultatVerif{Etat: VerifRessources, Message: env.DeNom + " n'a plus assez de ressources depuis le plan (manque " + TexteRes(m) + ")"}
		}
		if cargosLibres < cargosDonneur[env.De.ID] {
			return ResultatVerif{
				Etat:    VerifCargos,
				Message: fmt.Sprintf("attend %d grands transporteurs à quai sur %s (%d présents) : aucun envoi partiel", cargosDonneur[env.De.ID], env.DeNom, cargosLibres),
			}
		}
	}
	libres, err := lireSlots()
	if err != nil {
		return ResultatVerif{Etat: VerifErreur, Message: "emplacements de flotte illisibles (" + err.Error() + "), nouvel essai dans 2 minutes"}
	}
	if libres < int64(len(envois)) {
		return ResultatVerif{
			Etat:    VerifSlots,
			Message: fmt.Sprintf("attend %d emplacement(s) de flotte libre(s) (%d libre(s))", len(envois), libres),
		}
	}
	return ResultatVerif{Etat: VerifOK}
}
