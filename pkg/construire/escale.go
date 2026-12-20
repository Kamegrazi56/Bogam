package construire

import (
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

type transportEscale interface {
	TransporterEscale(de, vers Planete, n int64, charge ogame.Resources) error
}

type jeuEscale struct {
	JeuAction
	transportEscale
	lune      Planete
	carburant int64
	garderGT  int64
	flotte    ogame.ShipsInfos
}

// FinancerEscale donne à Construire un passage pendant que la Banque est à quai, en laissant les
// vaisseaux, le carburant et l'emplacement nécessaires à son départ.
func (c *Construire) FinancerEscale(id ogame.CelestialID, coord ogame.Coordinate, carburant, garderGT int64, flotte ogame.ShipsInfos) bool {
	if !c.tourMu.TryLock() {
		return false
	}
	defer c.tourMu.Unlock()

	c.mu.Lock()
	courant := c.plan
	if courant == nil || courant.Etape != EtapeEnCours || courant.EnvoisArretes {
		c.mu.Unlock()
		return false
	}
	copie := copiePlan(courant)
	c.mu.Unlock()

	jeu := c.jeuAction()
	envoi, ok := jeu.(transportEscale)
	if !ok || c.auRepos() {
		return false
	}
	cible := cibleEscale(copie, jeu, coord)
	if cible == nil {
		return false
	}
	if n, err := jeu.Attaques(); err != nil || n > 0 {
		return false
	}
	escale := &jeuEscale{JeuAction: jeu, transportEscale: envoi,
		lune: Planete{ID: id, Coord: coord, Nom: "Lune de la Banque"}, carburant: carburant, garderGT: garderGT, flotte: flotte}
	preparerEscale(escale, copie, cible, time.Now(), c.coordinateur(), escale)
	parti := cible.Etat == CibleEnRoute
	if !parti && !copie.EnvoisArretes {
		return false // ne pas conserver un trajet depuis une lune que la Banque va quitter
	}
	copie.ProchainEssai = time.Time{}
	copie.totaux()
	c.mu.Lock()
	if c.plan != courant {
		c.mu.Unlock()
		c.synchroniserCoord()
		return parti
	}
	if courant.Etape == EtapeArrete {
		copie.Etape, copie.Message = EtapeArrete, courant.Message
		copie.changerAttentes(CibleArretee, " ; plan arrêté, pas de nouvel essai")
	}
	*courant = *copie
	c.garderPlan()
	select {
	case c.reveil <- struct{}{}:
	default:
	}
	c.mu.Unlock()
	c.synchroniserCoord()
	return parti
}

func cibleEscale(plan *Plan, jeu JeuAction, coord ogame.Coordinate) *CiblePlan {
	var astres map[ogame.CelestialID]Planete
	for i := range plan.Cibles {
		c := &plan.Cibles[i]
		if (c.Etat != CibleAttente && c.Etat != CiblePrevue) || !c.Arrivee.IsZero() {
			continue
		}
		if c.Planete.ID == 0 { // les anciens plans sauvegardés ne contiennent que l’identifiant
			if astres == nil {
				astres = make(map[ogame.CelestialID]Planete)
				planetes, _ := jeu.Planetes()
				for _, p := range planetes {
					astres[p.ID] = p
				}
			}
			c.Planete = astres[c.ID]
		}
		if transport.LuneLiee(coord, c.Planete.Coord) {
			return c
		}
	}
	return nil
}

func (j *jeuEscale) Stock(p Planete) (ogame.Resources, int64, error) {
	r, n, err := j.JeuAction.Stock(p)
	if p.ID == j.lune.ID {
		r = transport.Deduit(r, ogame.Resources{Deuterium: j.carburant})
		n = max(0, n-j.garderGT)
	}
	return r, n, err
}

func (j *jeuEscale) EmplacementsLibres() (int64, error) {
	n, err := j.JeuAction.EmplacementsLibres()
	return max(0, n-1), err
}

func (j *jeuEscale) Transporter(de, vers Planete, n int64, charge ogame.Resources) error {
	if de.ID == j.lune.ID {
		return j.TransporterEscale(de, vers, n, charge)
	}
	return j.JeuAction.Transporter(de, vers, n, charge)
}

func (j *jeuEscale) envois(cible Planete, e EtatPlanete, coord *transport.Coordinateur, resID string) []Envoi {
	jc, ok := j.JeuAction.(jeuCapacite)
	if !ok {
		return nil
	}
	capGT := jc.CapaciteGT()
	if capGT <= 0 {
		return nil
	}
	res, cargos, err := j.Stock(j.lune)
	if err != nil || cargos < MinCargos || !positif(res) {
		return nil
	}
	planete := versPlaneteTransport(cible)
	donneurs := []transport.Donneur{
		{Planete: planete, Ressources: e.Ressources},
	}
	calculer := func() transport.Resultat {
		libres := coord.AppliquerReservations(resID, donneurs)
		libres = append(libres, transport.Donneur{
			Planete: versPlaneteTransport(j.lune), CapCargo: capGT,
			Ressources: transport.Deduit(res, coord.RessourcesReservees(j.lune.ID, resID)),
			Cargos:     max(0, cargos-coord.CargosReserves(j.lune.ID, resID)),
		})
		return transport.CalculerEnvoisEscale(planete, e.Cout, libres, j, j.lune.ID)
	}
	resultat := calculer()
	// Les tâches automatiques ne sollicitent que la lune liée.
	if !resultat.Couvert && resID != "" {
		planetes, err := j.Planetes()
		if err != nil {
			return nil
		}
		for _, p := range planetes {
			if p.ID == cible.ID || transport.EstLune(p.Coord) {
				continue
			}
			r, n, err := j.Stock(p)
			if err == nil && n >= MinCargos {
				donneurs = append(donneurs, transport.Donneur{Planete: versPlaneteTransport(p), Ressources: r, Cargos: n, CapCargo: capGT})
			}
		}
		resultat = calculer()
	}
	if !resultat.Couvert {
		return nil
	}
	var envois []Envoi
	avecBanque := false
	for _, env := range resultat.Envois {
		if env.De.ID == j.lune.ID {
			if !j.gardeCapaciteBanque(env, res, capGT) {
				return nil
			}
			avecBanque = true
		}
		envois = append(envois, depuisTransport(env))
	}
	if !avecBanque {
		return nil
	}
	return envois
}

// gardeCapaciteBanque refuse un apport qui laisserait plus de ressources à quai après le départ
// de la Banque, si cet apport utilise les grands transporteurs de sa flotte.
func (j *jeuEscale) gardeCapaciteBanque(env transport.Envoi, res ogame.Resources, capGT int64) bool {
	retire := min(env.N, j.flotte.LargeCargo)
	if retire == 0 {
		return true
	}
	calcul, ok := j.JeuAction.(interface{ CapaciteFlotte(ogame.ShipsInfos) int64 })
	if !ok {
		return false
	}
	dispo := calcul.CapaciteFlotte(j.flotte) - j.carburant
	if dispo <= 0 {
		return false
	}
	total := transport.Total(res) // le carburant de la Banque est déjà déduit du stock
	avant := max(0, total-dispo)
	apres := max(0, total-transport.Total(env.Charge)-env.Carburant-(dispo-retire*capGT))
	return apres <= avant
}

// AvecTaches donne la priorité au plan explicite puis consulte les tâches automatiques.
// Un seul envoi à la fois, avant la relecture des vaisseaux de la Banque.
func (c *Construire) AvecTaches(taches ...transport.TacheEscale) func(ogame.CelestialID, ogame.Coordinate, int64, int64, ogame.ShipsInfos) bool {
	return func(id ogame.CelestialID, lune ogame.Coordinate, carburant, garderGT int64, flotte ogame.ShipsInfos) bool {
		if c.FinancerEscale(id, lune, carburant, garderGT, flotte) {
			return true
		}
		jeu := c.jeuAction()
		envoi, ok := jeu.(transportEscale)
		coord := c.coordinateur()
		if !ok || coord == nil || c.auRepos() || !coord.AcquerirEnvoi(transport.SourceEscale) {
			return false
		}
		defer coord.LibererEnvoi(transport.SourceEscale)
		j := &jeuEscale{
			JeuAction: jeu, transportEscale: envoi,
			lune:      Planete{ID: id, Coord: lune, Nom: "Lune de la Banque"},
			carburant: carburant, garderGT: garderGT, flotte: flotte,
		}
		apporter := func(p transport.Planete, cout ogame.Resources) (time.Duration, bool) {
			return j.completer(p, cout, coord, c.auRepos)
		}
		for _, tache := range taches {
			if tache(lune, apporter) {
				return true
			}
		}
		return false
	}
}

func (j *jeuEscale) completer(p transport.Planete, cout ogame.Resources, coord *transport.Coordinateur, repos func() bool) (time.Duration, bool) {
	id, lune := j.lune.ID, j.lune.Coord

	if repos() || !transport.LuneLiee(lune, p.Coord) || !transport.Positif(cout) || transport.Positif(coord.RessourcesReservees(p.ID, "")) {
		return 0, false
	}
	if n, err := j.Attaques(); err != nil || n > 0 {
		return 0, false
	}
	cible := versPlaneteConstruire(p)
	stock, _, err := j.Stock(cible)
	if err != nil || !positif(manque(cout, stock)) {
		return 0, false
	}
	envois := j.envois(cible, EtatPlanete{Cout: cout, Ressources: stock}, coord, "")
	if len(envois) != 1 || envois[0].De.ID != id {
		return 0, false
	}
	lireStock := func(p transport.Planete) (ogame.Resources, int64, error) {
		return j.Stock(versPlaneteConstruire(p))
	}
	verif := transport.VerifierDonneursEscale(versEnvoisTransport(envois), lireStock, j.EmplacementsLibres, coord, "", id)
	if verif.Etat != transport.VerifOK || repos() {
		return 0, false
	}
	env := envois[0]
	if err := j.Transporter(env.De, env.Vers, env.N, env.Charge); err != nil {
		log.Printf("Banque : apport vers %s refusé (%v).", env.VersNom, err)
		return 0, false
	}
	log.Printf("Banque : complément envoyé de %s vers %s avec %s.", env.DeNom, env.VersNom, texteRes(env.Charge))
	return env.Duree, true
}
