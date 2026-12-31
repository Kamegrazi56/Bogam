package construire

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/labstack/echo/v4"
)

// pauseLecture : pause entre deux planètes pendant la lecture du plan.
var pauseLecture = time.Second

// Brancher donne à la page ce qu'il faut pour le bouton « Construire » : le jeu (lectures et actions)
// et l'état de repos du robot (pause On/Off ou sommeil). Sans Brancher, le bouton est refusé.
func (c *Construire) Brancher(action func() JeuAction, repos func() bool) {
	c.mu.Lock()
	c.action, c.repos = action, repos
	c.mu.Unlock()
}

// Coordonner relie Construire au coordinateur partagé avec les tâches Bâtiments et Recherches (priorité et réservations).
func (c *Construire) Coordonner(coord *transport.Coordinateur) {
	c.mu.Lock()
	c.coord = coord
	c.mu.Unlock()
	if coord != nil {
		coord.EnregistrerReveil(transport.SourceConstruire, c.reveillerDepuisCoord)
		c.synchroniserCoord()
	}
}

func (c *Construire) coordinateur() *transport.Coordinateur {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coord
}

func (c *Construire) reveillerDepuisCoord() {
	c.mu.Lock()
	if c.plan != nil && c.plan.Etape == EtapeEnCours {
		if now := time.Now(); !c.plan.ProchainEssai.IsZero() && c.plan.ProchainEssai.After(now) {
			c.plan.ProchainEssai = now
		}
		if c.reveil != nil {
			select {
			case c.reveil <- struct{}{}:
			default:
			}
		}
	}
	c.mu.Unlock()
}

// synchroniserCoord publie dans le coordinateur les intentions et réservations du plan en cours.
// Jamais appelée en tenant c.mu (évite toute inversion de verrou avec le coordinateur).
func (c *Construire) synchroniserCoord() {
	c.mu.Lock()
	coord := c.coord
	if coord == nil {
		c.mu.Unlock()
		return
	}
	var intentions []transport.Intention
	var reservations []transport.Reservation
	if c.plan != nil && c.plan.Etape == EtapeEnCours {
		now := time.Now()
		for _, ci := range c.plan.Cibles {
			// Une livraison engagée reste protégée pendant la relecture après redémarrage.
			if ci.Etat == CibleEnRoute || (ci.Etat == CibleAttente && !ci.Arrivee.IsZero()) {
				reservations = append(reservations, reservationCible(c.plan.Demande, ci))
			}
			if !c.plan.EnvoisArretes && (ci.Etat == CibleAttente || ci.Etat == CiblePrevue) && positif(ci.Cout) {
				p := versPlaneteTransport(ci.Planete)
				if p.ID == 0 {
					p.ID, p.Nom = ci.ID, ci.Nom
				}
				intentions = append(intentions, transport.Intention{
					ID:              resIDConstruire(ci.ID),
					Source:          transport.SourceConstruire,
					Planete:         p,
					Nom:             c.plan.Demande.Nom,
					Cout:            res3(ci.Cout),
					OccupeBatiment:  c.plan.Demande.Type == "mine",
					OccupeRecherche: c.plan.Demande.Recherche(),
					Maj:             now,
				})
			}
		}
	}
	c.mu.Unlock()
	coord.RemplacerReservations(transport.SourceConstruire, reservations)
	coord.DefinirIntentions(transport.SourceConstruire, intentions)
}

func (c *Construire) jeuAction() JeuAction {
	c.mu.Lock()
	f := c.action
	c.mu.Unlock()
	if f == nil {
		return nil
	}
	return f()
}

func (c *Construire) auRepos() bool {
	c.mu.Lock()
	f := c.repos
	c.mu.Unlock()
	return f != nil && f()
}

// planActif dit si un plan est en cours de calcul ou d'exécution (verrou tenu).
func (c *Construire) planActif() bool {
	return c.plan != nil && (c.plan.Etape == EtapeCalcul || c.plan.Etape == EtapeEnCours)
}

// copiePlan : copie profonde (l'exécution modifie sa copie sans tenir le verrou).
func copiePlan(p *Plan) *Plan {
	if p == nil {
		return nil
	}
	q := *p
	q.Cibles = make([]CiblePlan, len(p.Cibles))
	for i, ci := range p.Cibles {
		ci.Envois = append([]Envoi(nil), ci.Envois...)
		q.Cibles[i] = ci
	}
	return &q
}

// preparerPlan lit les planètes et calcule le plan en arrière-plan, puis le démarre tout de suite. Un plan
// annulé pendant la lecture ne démarre pas.
func (c *Construire) preparerPlan(d Demande) error {
	if err := d.Valider(); err != nil {
		return err
	}
	if utf8.RuneCountInString(d.Nom) > 80 {
		d.Nom = string([]rune(d.Nom)[:80])
	}
	if d.Nom == "" {
		d.Nom = fmt.Sprintf("identifiant %d", int64(d.ID))
	}
	jeu := c.jeuAction()
	if jeu == nil {
		return errors.New("le robot n'est pas connecté au jeu")
	}
	c.mu.Lock()
	if c.planActif() {
		c.mu.Unlock()
		return errors.New("un plan est déjà en cours : l'arrêter d'abord (un seul plan à la fois)")
	}
	if c.resultat != nil {
		disponible := false
		for _, g := range c.resultat.Groupes {
			if g.Type == d.Type && g.ID == d.ID && g.Niveau == d.Niveau {
				disponible = g.Lancable
				break
			}
		}
		if !disponible {
			c.mu.Unlock()
			return errors.New("cet objectif n’est plus disponible, recalculez le classement")
		}
	}
	calcul := &Plan{Demande: d, Date: time.Now(), Etape: EtapeCalcul, Message: "Lecture des planètes…", Cibles: []CiblePlan{}}
	c.plan = calcul
	c.mu.Unlock()
	go func() {
		log.Printf("Construire : préparation d'un plan pour %s niveau %d (lecture des planètes, puis envois et constructions si les ressources suffisent).", d.Nom, d.Cible())
		plan := c.calculerPlan(jeu, calcul)
		c.mu.Lock()
		if plan == nil || c.plan != calcul { // annulé (ou remplacé) pendant la lecture
			c.mu.Unlock()
			return
		}
		c.plan = plan
		c.demarrerPlan()
		c.actualiserObjectif()
		c.mu.Unlock()
		c.synchroniserCoord()
	}()
	return nil
}

// calculerPlan lit les planètes et prépare le plan ; nil si le calcul a été annulé entre-temps.
func (c *Construire) calculerPlan(jeu JeuAction, calcul *Plan) *Plan {
	d := calcul.Demande
	planetes, err := jeu.Planetes()
	if err == nil && len(planetes) == 0 {
		err = errors.New("aucune planète connue du robot")
	}
	if err != nil {
		return &Plan{Demande: d, Date: time.Now(), Etape: EtapeErreur, Message: "Plan impossible : " + err.Error(), Cibles: []CiblePlan{}}
	}
	lus := make([]Lu, 0, len(planetes))
	for i, p := range planetes {
		c.mu.Lock()
		annule := c.plan != calcul
		if !annule {
			calcul.Message = fmt.Sprintf("Lecture des planètes (%d/%d)…", i+1, len(planetes))
		}
		c.mu.Unlock()
		if annule {
			return nil
		}
		if i > 0 {
			time.Sleep(pauseLecture)
		}
		e, err := jeu.Lire(p, d)
		lus = append(lus, Lu{Planete: p, Etat: e, Err: err})
	}
	plan := PlanifierAvecCoord(d, lus, jeu, time.Now(), c.coordinateur())
	c.mu.Lock()
	plan.RepriseH = c.params.RepriseH
	c.mu.Unlock()
	if n := plan.compter(CibleAttente); n > 0 && plan.RepriseH > 0 {
		plan.Message += fmt.Sprintf(" %d planète(s) en attente de ressources : le robot réessaie toutes les %d h jusqu'à pouvoir les servir.", n, plan.RepriseH)
	} else if n > 0 {
		plan.changerAttentes(CibleEcartee, "")
	}
	return &plan
}

// demarrerPlan lance l'exécution du plan qui vient d'être calculé, sans confirmation (GRAZI-221) : le clic
// « Construire » suffit. Rien à servir ni à attendre : le plan se termine (verrou tenu).
func (c *Construire) demarrerPlan() {
	if c.plan.Etape != EtapePret {
		log.Printf("Construire (plan %s) : %s", c.plan.Demande.Nom, c.plan.Message)
		return
	}
	servies, attentes := c.plan.compter(CiblePrevue), c.plan.compter(CibleAttente)
	if servies+attentes == 0 {
		c.plan.Etape = EtapeFini
		c.plan.Message += " Rien n'a été envoyé ni lancé : voir les raisons par planète."
		log.Printf("Construire (plan %s) : %s", c.plan.Demande.Nom, c.plan.Message)
		return
	}
	log.Printf("Construire : plan démarré pour %s (%d planète(s) servie(s), %d en attente de ressources, %d grand(s) transporteur(s), carburant %s).",
		c.plan.Demande.Nom, servies, attentes, c.plan.Cargos, milliers(c.plan.Carburant))
	c.plan.Etape = EtapeEnCours
	c.reveil = make(chan struct{}, 1)
	c.garderPlan()
	go c.executer(c.reveil)
}

// arreter arrête le plan : plus rien n'est envoyé ni lancé. Les flottes parties arrivent quand même.
func (c *Construire) arreter() error {
	c.mu.Lock()
	if c.plan == nil {
		c.mu.Unlock()
		return errors.New("aucun plan")
	}
	switch c.plan.Etape {
	case EtapePret, EtapeCalcul, EtapeErreur:
		log.Printf("Construire : plan pour %s annulé avant tout envoi (rien n'a été envoyé).", c.plan.Demande.Nom)
		c.plan = nil
		c.mu.Unlock()
		c.synchroniserCoord()
		return nil
	case EtapeEnCours:
		c.plan.Etape = EtapeArrete
		c.plan.Message = "Plan arrêté : plus rien n'est envoyé ni lancé. Les flottes déjà parties arrivent quand même, leurs ressources restent sur la planète."
		c.plan.changerAttentes(CibleArretee, " ; plan arrêté, pas de nouvel essai")
		c.actualiserObjectif()
		c.garderPlan()
		log.Printf("Construire : plan pour %s arrêté à la demande.", c.plan.Demande.Nom)
		if c.reveil != nil {
			select {
			case c.reveil <- struct{}{}:
			default:
			}
		}
		c.mu.Unlock()
		c.synchroniserCoord()
		return nil
	}
	// Fini ou déjà arrêté : on l'efface de la page.
	c.plan = nil
	c.mu.Unlock()
	c.synchroniserCoord()
	return nil
}

// executer fait avancer le plan jusqu'à la fin ou l'arrêt.
func (c *Construire) executer(reveil chan struct{}) {
	for {
		c.tourMu.Lock()
		c.mu.Lock()
		if c.plan == nil || c.plan.Etape != EtapeEnCours {
			c.mu.Unlock()
			c.tourMu.Unlock()
			return
		}
		courant := c.plan
		copie := copiePlan(c.plan)
		c.mu.Unlock()

		attente := tourAttente
		if jeu := c.jeuAction(); jeu == nil {
			copie.Message = "En attente de la connexion au jeu."
		} else {
			maintenant := time.Now()
			if copie.ScanEnCours && maintenant.Before(copie.ProchainEssai) {
				copie.ProchainEssai = maintenant // scan manuel : l'essai est avancé
			}
			attente = AvancerAvecCoord(jeu, copie, maintenant, c.auRepos(), c.coordinateur())
			copie.ScanEnCours = false
		}

		c.mu.Lock()
		if c.plan != courant { // effacé entre-temps
			c.mu.Unlock()
			c.synchroniserCoord()
			c.tourMu.Unlock()
			return
		}
		if c.plan.Etape == EtapeArrete { // arrêté pendant le tour : on garde ce qui a été fait
			copie.Etape, copie.Message = EtapeArrete, c.plan.Message
			copie.changerAttentes(CibleArretee, " ; plan arrêté, pas de nouvel essai")
		}
		*c.plan = *copie
		c.actualiserObjectif()
		c.garderPlan()
		fin := c.plan.Etape != EtapeEnCours
		c.mu.Unlock()
		c.synchroniserCoord()
		c.tourMu.Unlock()
		if fin {
			return
		}
		select {
		case <-time.After(attente):
		case <-reveil:
		}
	}
}

func (c *Construire) routesPlan(e *echo.Echo) {
	garde := func(ctx echo.Context) bool {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		return ctx.Request().Header.Get("X-Bogam") == "1"
	}
	e.POST("/construire/api/plan", func(ctx echo.Context) error {
		if !garde(ctx) {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		var d Demande
		dec := json.NewDecoder(http.MaxBytesReader(ctx.Response(), ctx.Request().Body, 1<<10))
		if err := dec.Decode(&d); err != nil {
			return ctx.JSON(http.StatusBadRequest, map[string]string{"error": "Données illisibles."})
		}
		if err := c.preparerPlan(d); err != nil {
			return ctx.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
	e.POST("/construire/api/scanner", func(ctx echo.Context) error {
		if !garde(ctx) {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		if err := c.scanner(); err != nil {
			return ctx.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
	e.POST("/construire/api/arreter", func(ctx echo.Context) error {
		if !garde(ctx) {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		if err := c.arreter(); err != nil {
			return ctx.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return ctx.JSON(http.StatusOK, c.etatJSON())
	})
}

// PlanCourant donne à la vue Empire une copie indépendante du plan en cours.
func (c *Construire) PlanCourant() *Plan {
	c.mu.Lock()
	defer c.mu.Unlock()
	return copiePlan(c.plan)
}
