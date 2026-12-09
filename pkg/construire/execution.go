package construire

// Exécution d'un plan confirmé (GRAZI-213). Chaque tour relit l'état réel du jeu avant d'agir :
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

// Avancer fait un tour du plan confirmé et renvoie le délai avant le suivant. repos dit si le robot est
// en pause ou dort. Le plan est modifié en place.
func Avancer(jeu JeuAction, plan *Plan, maintenant time.Time, repos bool) time.Duration {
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
		return reessayer(jeu, plan, maintenant)
	}
	// 1. Les planètes dont les ressources sont en route : lancement à l'arrivée.
	attente := tourAttente
	for i := range plan.Cibles {
		c := &plan.Cibles[i]
		if c.Etat != CibleEnRoute {
			continue
		}
		if d := arrivee(jeu, plan, c, maintenant); d < attente {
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
			if d := preparer(jeu, plan, c, maintenant); d < attente {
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

// preparer contrôle une planète prévue puis envoie ses ressources (ou lance la construction si elle est
// payée sur place).
func preparer(jeu JeuAction, plan *Plan, c *CiblePlan, maintenant time.Time) time.Duration {
	e, err := jeu.Lire(c.Planete, plan.Demande)
	if err != nil {
		c.Message = "lecture refusée par le jeu (" + err.Error() + "), nouvel essai dans 2 minutes"
		return tourErreur
	}
	if raison := controle(plan, c, e); raison != "" {
		plan.ecarter(c, raison)
		return tourNormal
	}
	c.Cout = res3(e.Cout) // prix relu dans le jeu
	// Ce qui sera là à l'arrivée : ressources de la planète + charges prévues.
	dispo := res3(e.Ressources)
	for _, env := range c.Envois {
		dispo.Metal += env.Charge.Metal
		dispo.Crystal += env.Charge.Crystal
		dispo.Deuterium += env.Charge.Deuterium
	}
	if m := manque(c.Cout, dispo); positif(m) {
		plan.attendre(c, "prix relu ou ressources de la planète changés : il manquerait "+texteRes(m))
		return tourNormal
	}
	// Donneurs : ressources (charge + carburant) et grands transporteurs, relus juste avant.
	parDonneur := map[ogame.CelestialID]ogame.Resources{}
	cargosDonneur := map[ogame.CelestialID]int64{}
	for _, env := range c.Envois {
		r := parDonneur[env.De.ID]
		r.Metal += env.Charge.Metal
		r.Crystal += env.Charge.Crystal
		r.Deuterium += env.Charge.Deuterium + env.Carburant
		parDonneur[env.De.ID] = r
		cargosDonneur[env.De.ID] += env.N
	}
	for _, env := range c.Envois {
		besoin, ok := parDonneur[env.De.ID]
		if !ok {
			continue // déjà contrôlé (plusieurs envois du même donneur)
		}
		delete(parDonneur, env.De.ID)
		stock, cargos, err := jeu.Stock(env.De)
		if err != nil {
			c.Message = env.DeNom + " illisible (" + err.Error() + "), nouvel essai dans 2 minutes"
			return tourErreur
		}
		if m := manque(besoin, res3(stock)); positif(m) {
			plan.attendre(c, env.DeNom+" n'a plus assez de ressources depuis le plan (manque "+texteRes(m)+")")
			return tourNormal
		}
		if cargos < cargosDonneur[env.De.ID] {
			c.Message = fmt.Sprintf("attend %d grands transporteurs à quai sur %s (%d présents) : aucun envoi partiel", cargosDonneur[env.De.ID], env.DeNom, cargos)
			return tourAttente
		}
	}
	if len(c.Envois) > 0 {
		libres, err := jeu.EmplacementsLibres()
		if err != nil {
			c.Message = "emplacements de flotte illisibles (" + err.Error() + "), nouvel essai dans 2 minutes"
			return tourErreur
		}
		if libres < int64(len(c.Envois)) {
			c.Message = fmt.Sprintf("attend %d emplacement(s) de flotte libre(s) (%d libre(s))", len(c.Envois), libres)
			return tourAttente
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
	if !plan.EnvoisArretes {
		c.Message = "ressources en route, construction lancée à l'arrivée"
	}
	return tourNormal
}

// arrivee lance la construction d'une planète dont les ressources sont arrivées.
func arrivee(jeu JeuAction, plan *Plan, c *CiblePlan, maintenant time.Time) time.Duration {
	if maintenant.Before(c.Arrivee.Add(margeArrivee)) {
		c.Message = "ressources en route, arrivée vers " + c.Arrivee.Local().Format("15:04:05")
		d := c.Arrivee.Add(margeArrivee).Sub(maintenant)
		if d < tourNormal {
			d = tourNormal
		}
		return d
	}
	e, err := jeu.Lire(c.Planete, plan.Demande)
	if err != nil {
		c.Message = "lecture refusée par le jeu (" + err.Error() + "), nouvel essai dans 2 minutes"
		return tourErreur
	}
	if e.Niveau >= c.Vers {
		c.Etat, c.Message = CibleLancee, fmt.Sprintf("a déjà le niveau %d (monté par ailleurs)", e.Niveau)
		return tourNormal
	}
	if e.Occupee != "" {
		if maintenant.Before(c.Arrivee.Add(graceFile)) {
			c.Message = "ressources arrivées, file occupée (" + e.Occupee + ") : attente"
			return tourAttente
		}
		c.Etat, c.Message = CibleArretee, "file toujours occupée ("+e.Occupee+") : construction non lancée, les ressources restent sur la planète"
		plan.EnvoisArretes = true
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return tourNormal
	}
	if raison := controle(plan, c, e); raison != "" {
		c.Etat, c.Message = CibleArretee, raison+" : construction non lancée, les ressources restent sur la planète"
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
		log.Printf("Construire (plan %s) : %s, %s.", plan.Demande.Nom, c.Nom, c.Message)
		return tourNormal
	}
	lancer(jeu, plan, c)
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
