package construire

// Exécution d'un plan (GRAZI-213). Chaque tour relit l'état réel du jeu avant d'agir :
//   - rien pendant la pause (On/Off), le sommeil ou une attaque en cours ;
//   - une planète déjà en construction, sans champ libre, ou dont le niveau a changé est écartée ;
//   - le prix est relu dans le jeu, les ressources des donneurs aussi : si la planète n'est plus
//     entièrement couverte, rien ne part vers elle et elle attend le prochain essai (voir reprise.go) ;
//   - pas assez de grands transporteurs à quai ou d'emplacements de flotte : attente (aucun envoi
//     partiel) ;
//   - la construction n'est lancée qu'une fois les ressources arrivées ; s'il en manque encore, arrêt
//     des envois et message.

import (
	"fmt"
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

// JeuAction est ce que le plan lit et fait dans le jeu. Seuls Transporter et Lancer agissent.
type JeuAction interface {
	Calculs
	Planetes() ([]Planete, error)
	// Lire lit l'état d'une planète pour l'amélioration demandée (niveau, file, champs, prix lu dans le
	// jeu, ressources, grands transporteurs).
	Lire(p Planete, d Demande) (EtatPlanete, error)
	// Stock lit seulement les ressources et les grands transporteurs à quai.
	Stock(p Planete) (ogame.Resources, int64, error)
	// Attaques donne le nombre de flottes hostiles en route.
	Attaques() (int, error)
	// EmplacementsLibres donne le nombre d'emplacements de flotte libres.
	EmplacementsLibres() (int64, error)
	Transporter(de Planete, vers Planete, n int64, charge ogame.Resources) error
	Lancer(p Planete, d Demande) error
}

const (
	tourNormal   = 20 * time.Second // entre deux actions
	tourAttente  = time.Minute      // pause, sommeil, attaque, cargos absents
	tourErreur   = 2 * time.Minute  // lecture refusée par le jeu
	margeArrivee = 30 * time.Second // après l'arrivée prévue
	graceArrivee = 5 * time.Minute  // au-delà, les ressources manquantes ne viendront plus
	graceFile    = 15 * time.Minute // file occupée à l'arrivée : attente au plus
)

// Avancer fait un tour du plan et renvoie le délai avant le suivant. repos dit si le robot est
// en pause ou dort. Le plan est modifié en place.
func Avancer(jeu JeuAction, plan *Plan, maintenant time.Time, repos bool) time.Duration {
	return AvancerAvecCoord(jeu, plan, maintenant, repos, nil)
}

// AvancerAvecCoord est identique à Avancer, relié au coordinateur partagé avec les tâches Bâtiments et Recherches.
func AvancerAvecCoord(jeu JeuAction, plan *Plan, maintenant time.Time, repos bool, coord *transport.Coordinateur) time.Duration {
	if plan.Etape != EtapeEnCours {
		return tourAttente
	}
	if repos {
		plan.Message = "Robot en pause ou endormi : rien n'est envoyé ni lancé pour le moment."
		return tourAttente
	}
	if maintenant.Before(plan.ProchainEssai) { // en attente de ressources : aucun appel au jeu
		plan.messageAttente()
		if d := plan.ProchainEssai.Sub(maintenant); d < tourVeille {
			return d
		}
		return tourVeille
	}
	n, err := jeu.Attaques()
	if err != nil {
		plan.Message = "Liste des événements illisible (" + err.Error() + ") : rien n'est fait, nouvel essai dans 2 minutes."
		return tourErreur
	}
	if n > 0 {
		plan.Message = fmt.Sprintf("%d flotte(s) hostile(s) en route : rien n'est envoyé ni lancé tant que l'attaque n'est pas passée.", n)
		return tourAttente
	}
	if !plan.ProchainEssai.IsZero() {
		return reessayer(jeu, plan, maintenant, coord)
	}
	// 1. Les planètes dont les ressources sont en route : lancement à l'arrivée.
	attente := tourAttente
	for i := range plan.Cibles {
		c := &plan.Cibles[i]
		if c.Etat != CibleEnRoute {
			continue
		}
		if d := arrivee(jeu, plan, c, maintenant, coord); d < attente {
			attente = d
		}
	}
	// 2. La première planète prévue (dans l'ordre du plan) : contrôles puis envois ou lancement. Une
	// seule par tour : les suivantes attendent leur tour, dans l'ordre où leurs ressources ont été promises.
	if !plan.EnvoisArretes {
		for i := range plan.Cibles {
			c := &plan.Cibles[i]
			if c.Etat != CiblePrevue {
				continue
			}
			if d := preparer(jeu, plan, c, maintenant, coord); d < attente {
				attente = d
			}
			break
		}
	} else {
		for i := range plan.Cibles {
			if c := &plan.Cibles[i]; c.Etat == CiblePrevue {
				c.Etat, c.Message = CibleArretee, "non servie : envois arrêtés"
			}
		}
	}
	if d := terminer(plan, maintenant); d > 0 {
		return d
	}
	return attente
}

// terminer, quand plus rien n'est prévu ni en route, programme le prochain essai s'il reste des planètes
// en attente de ressources (délai renvoyé), sinon passe le plan à « fini ».
func terminer(plan *Plan, maintenant time.Time) time.Duration {
	for _, c := range plan.Cibles {
		if c.Etat == CiblePrevue || c.Etat == CibleEnRoute {
			return 0
		}
	}
	switch {
	case plan.EnvoisArretes:
		plan.changerAttentes(CibleArretee, " ; envois arrêtés, pas de nouvel essai")
	case plan.RepriseH <= 0:
		plan.changerAttentes(CibleEcartee, "")
	case plan.compter(CibleAttente) > 0:
		plan.programmer(maintenant.Add(time.Duration(plan.RepriseH) * time.Hour))
		return tourVeille
	}
	lancees := plan.compter(CibleLancee)
	plan.Etape = EtapeFini
	plan.Message = fmt.Sprintf("Plan terminé : %d construction(s) lancée(s).", lancees)
	if plan.EnvoisArretes {
		plan.Message += " Des envois ont été arrêtés : voir les messages par planète."
	}
	log.Printf("Construire (plan %s) : %s", plan.Demande.Nom, plan.Message)
	return 0
}

func (plan *Plan) ecarter(c *CiblePlan, msg string) {
	c.Etat, c.Message = CibleEcartee, msg
	log.Printf("Construire (plan %s) : %s écartée, %s. Rien n'est parti vers elle.", plan.Demande.Nom, c.Nom, msg)
}

// controle relit la planète et vérifie qu'elle peut toujours monter d'un niveau. Message non vide :
// raison de l'écarter.
func controle(plan *Plan, c *CiblePlan, e EtatPlanete) string {
	switch {
	case !e.Concernee:
		return e.Raison
	case e.Niveau >= c.Vers:
		return fmt.Sprintf("a déjà le niveau %d", e.Niveau)
	case e.Niveau != c.De:
		return fmt.Sprintf("le niveau a changé depuis le plan (%d au lieu de %d)", e.Niveau, c.De)
	case e.Occupee != "":
		return "file occupée : " + e.Occupee
	case e.ChampsLibres == 0:
		return "plus de champ libre"
	case !positif(e.Cout):
		return "coût illisible dans le jeu"
	}
	return ""
}

func resIDConstruire(id ogame.CelestialID) string {
	return fmt.Sprintf("construire:%d", id)
}

func reservationCible(d Demande, c CiblePlan) transport.Reservation {
	return transport.Reservation{
		ID:              resIDConstruire(c.ID),
		Source:          transport.SourceConstruire,
		CibleID:         c.ID,
		OccupeBatiment:  d.Type == "mine",
		OccupeRecherche: d.Recherche(),
		Ressources:      map[ogame.CelestialID]ogame.Resources{c.ID: res3(c.Cout)},
	}
}

type jeuCapacite interface {
	CapaciteGT() int64
}

func lireDonneursPourArbitrage(jeu JeuAction, capHint int64) []transport.Donneur {
	planetes, err := jeu.Planetes()
	if err != nil {
		return nil
	}
	capGT := capHint
	if capGT <= 0 {
		if jc, ok := jeu.(jeuCapacite); ok {
			capGT = jc.CapaciteGT()
		}
	}
	out := make([]transport.Donneur, 0, len(planetes))
	for _, p := range planetes {
		if transport.EstLune(p.Coord) {
			continue
		}
		res, cargos, err := jeu.Stock(p)
		if err != nil {
			continue
		}
		out = append(out, transport.Donneur{
			Planete:    versPlaneteTransport(p),
			Ressources: res3(res),
			Cargos:     cargos,
			CapCargo:   capGT,
		})
	}
	return out
}

// preparer contrôle une planète prévue puis envoie ses ressources (ou lance la construction si elle est
// payée sur place).
func preparer(jeu JeuAction, plan *Plan, c *CiblePlan, maintenant time.Time, coord *transport.Coordinateur) time.Duration {
	return preparerEscale(jeu, plan, c, maintenant, coord, nil)
}

func preparerEscale(jeu JeuAction, plan *Plan, c *CiblePlan, maintenant time.Time, coord *transport.Coordinateur, escale *jeuEscale) time.Duration {
	if coord != nil {
		if !coord.AcquerirEnvoi(transport.SourceConstruire) {
			if src := coord.EnvoiEnCours(); src != "" {
				c.Message = "un transport de " + transport.NomSource(src) + " est en cours : attente"
			} else {
				c.Message = "un autre transport est en cours : attente"
			}
			return tourNormal
		}
		defer coord.LibererEnvoi(transport.SourceConstruire)
	}
	resID := resIDConstruire(c.ID)
	e, err := jeu.Lire(c.Planete, plan.Demande)
	if err != nil {
		c.Message = "lecture refusée par le jeu (" + err.Error() + "), nouvel essai dans 2 minutes"
		return tourErreur
	}
	c.noterNiveau(e, plan.Demande.Cible())
	if raison := controle(plan, c, e); raison != "" {
		plan.ecarter(c, raison)
		return tourNormal
	}
	if coord != nil && plan.Demande.Type == "mine" {
		if src, ok := coord.BatimentReserve(c.ID, resID); ok && src != transport.SourceConstruire {
			c.Message = "une livraison de " + transport.NomSource(src) + " est en route vers cette planète : attente"
			return tourAttente
		}
	}
	if coord != nil && plan.Demande.Recherche() {
		if src, ok := coord.RechercheReservee(resID); ok && src != transport.SourceConstruire {
			c.Message = "une livraison de recherche (" + transport.NomSource(src) + ") est en route : attente"
			return tourAttente
		}
		if src, ok := coord.LaboReserve(resID); ok && src != transport.SourceConstruire {
			c.Message = "une livraison de laboratoire (" + transport.NomSource(src) + ") est en route : attente"
			return tourAttente
		}
	}
	c.Cout = res3(e.Cout) // prix relu dans le jeu
	var lune ogame.CelestialID
	if escale != nil {
		lune = escale.lune.ID
		c.Envois = escale.envois(c.Planete, e, coord, resID)
		if len(c.Envois) == 0 {
			return tourNormal
		}
	}
	// Ce qui sera là à l'arrivée : ressources libres de la planète + charges prévues.
	dispo := res3(e.Ressources)
	if coord != nil {
		dispo = transport.Deduit(dispo, coord.RessourcesReservees(c.ID, resID))
	}
	for _, env := range c.Envois {
		dispo.Metal += env.Charge.Metal
		dispo.Crystal += env.Charge.Crystal
		dispo.Deuterium += env.Charge.Deuterium
	}
	if m := manque(c.Cout, dispo); positif(m) {
		plan.attendre(c, "prix relu ou ressources de la planète changés : il manquerait "+texteRes(m))
		return tourNormal
	}
	// Donneurs et emplacements de flotte : contrôles partagés avec la tâche Bâtiments.
	if len(c.Envois) > 0 {
		verif := transport.VerifierDonneursEscale(
			versEnvoisTransport(c.Envois),
			func(p transport.Planete) (ogame.Resources, int64, error) { return jeu.Stock(versPlaneteConstruire(p)) },
			jeu.EmplacementsLibres,
			coord,
			resID,
			lune,
		)
		switch verif.Etat {
		case transport.VerifErreur:
			c.Message = verif.Message
			return tourErreur
		case transport.VerifRessources:
			plan.attendre(c, verif.Message)
			return tourNormal
		case transport.VerifCargos, transport.VerifSlots:
			c.Message = verif.Message
			return tourAttente
		}
	}
	// Arbitrage de priorité avec Bâtiments et Recherches : si une autre tâche a aussi une
	// construction ou recherche payable plus coûteuse, elle passe devant et est réveillée aussitôt.
	if coord != nil && coord.AutrePlusCouteux(transport.SourceConstruire, c.Cout) {
		if donneurs := lireDonneursPourArbitrage(jeu, e.CapCargo); len(donneurs) > 0 {
			dec := coord.Arbitrer(transport.Candidat{
				Source:  transport.SourceConstruire,
				Planete: versPlaneteTransport(c.Planete),
				Nom:     plan.Demande.Nom,
				Cout:    c.Cout,
				Payable: true,
			}, donneurs, jeu, resID)
			if !dec.Autorise {
				c.Message = dec.Raison + " : nouvel essai dans 1 minute"
				return tourAttente
			}
		}
	}
	if len(c.Envois) == 0 {
		lancer(jeu, plan, c)
		return tourNormal
	}
	// Envois : tous les contrôles sont passés.
	for i := range c.Envois {
		env := &c.Envois[i]
		if err := jeu.Transporter(env.De, env.Vers, env.N, env.Charge); err != nil {
			env.Etat = EnvoiRefuse
			plan.EnvoisArretes = true
			msg := fmt.Sprintf("le jeu a refusé l'envoi depuis %s (%v) : envois du plan arrêtés", env.DeNom, err)
			log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, msg)
			if i == 0 {
				c.Etat, c.Message = CibleArretee, msg
				return tourNormal
			}
			// Une partie est déjà partie : on garde la planète en route, elle sera lancée si tout est là.
			c.Message = msg + " ; les ressources déjà parties arrivent quand même"
			break
		}
		env.Etat = EnvoiParti
		env.Arrivee = maintenant.Add(env.Duree)
		if env.Arrivee.After(c.Arrivee) {
			c.Arrivee = env.Arrivee
		}
		log.Printf("Construire (plan %s) : %d grand(s) transporteur(s) envoyé(s) de %s vers %s (Transporter, arrivée dans %s) avec %s ; carburant %s.",
			plan.Demande.Nom, env.N, env.DeNom, env.VersNom, env.Duree.Round(time.Second), texteRes(env.Charge), milliers(env.Carburant))
	}
	c.Etat = CibleEnRoute
	if coord != nil {
		coord.Reserver(reservationCible(plan.Demande, *c))
	}
	if !plan.EnvoisArretes {
		c.Message = "ressources en route, construction lancée à l'arrivée"
	}
	return tourNormal
}

// arrivee lance la construction d'une planète dont les ressources sont arrivées.
func arrivee(jeu JeuAction, plan *Plan, c *CiblePlan, maintenant time.Time, coord *transport.Coordinateur) time.Duration {
	if maintenant.Before(c.Arrivee.Add(margeArrivee)) {
		c.Message = "ressources en route, arrivée vers " + c.Arrivee.Local().Format("15:04:05")
		d := c.Arrivee.Add(margeArrivee).Sub(maintenant)
		if d < tourNormal {
			d = tourNormal
		}
		return d
	}
	resID := resIDConstruire(c.ID)
	e, err := jeu.Lire(c.Planete, plan.Demande)
	if err != nil {
		c.Message = "lecture refusée par le jeu (" + err.Error() + "), nouvel essai dans 2 minutes"
		return tourErreur
	}
	c.noterNiveau(e, plan.Demande.Cible())
	if e.Niveau >= c.Vers {
		c.Etat, c.Message = CibleLancee, fmt.Sprintf("a déjà le niveau %d (monté par ailleurs)", e.Niveau)
		coord.Liberer(resID)
		return tourNormal
	}
	if e.Occupee != "" {
		if maintenant.Before(c.Arrivee.Add(graceFile)) {
			c.Message = "ressources arrivées, file occupée (" + e.Occupee + ") : attente"
			return tourAttente
		}
		c.Etat, c.Message = CibleArretee, "file toujours occupée ("+e.Occupee+") : construction non lancée, les ressources restent sur la planète"
		plan.EnvoisArretes = true
		coord.Liberer(resID)
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return tourNormal
	}
	if raison := controle(plan, c, e); raison != "" {
		c.Etat, c.Message = CibleArretee, raison+" : construction non lancée, les ressources restent sur la planète"
		coord.Liberer(resID)
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return tourNormal
	}
	if m := manque(res3(e.Cout), res3(e.Ressources)); positif(m) {
		if maintenant.Before(c.Arrivee.Add(graceArrivee)) {
			c.Message = "ressources pas encore toutes là (manque " + texteRes(m) + "), nouvel essai"
			return tourNormal
		}
		c.Etat = CibleArretee
		c.Message = "il manque " + texteRes(m) + " après l'arrivée : construction non lancée, envois du plan arrêtés"
		plan.EnvoisArretes = true
		coord.Liberer(resID)
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return tourNormal
	}
	lancer(jeu, plan, c)
	coord.Liberer(resID)
	return tourNormal
}

func lancer(jeu JeuAction, plan *Plan, c *CiblePlan) {
	if err := jeu.Lancer(c.Planete, plan.Demande); err != nil {
		c.Etat, c.Message = CibleArretee, "le jeu a refusé le lancement ("+err.Error()+")"
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return
	}
	c.Etat = CibleLancee
	c.Message = fmt.Sprintf("lancée : niveau %d → %d", c.De, c.Vers)
	log.Printf("Construire (plan %s) : %s niveau %d lancé sur %s (%s).", plan.Demande.Nom, plan.Demande.Nom, c.Vers, c.Nom, texteRes(c.Cout))
}
