package construire

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
)

// DureeValiditePlan : au-delà, un plan affiché doit être recalculé avant d'être confirmé.
const DureeValiditePlan = 10 * time.Minute

// pauseLecture : pause entre deux planètes pendant la lecture du plan.
var pauseLecture = time.Second

// Brancher donne à la page ce qu'il faut pour le bouton « Construire » : le jeu (lectures et actions)
// et l'état de repos du robot (pause On/Off ou sommeil). Sans Brancher, le bouton est refusé.
func (c *Construire) Brancher(action func() JeuAction, repos func() bool) {
	c.mu.Lock()
	c.action, c.repos = action, repos
	c.mu.Unlock()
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

// preparerPlan lit les planètes et calcule le plan en arrière-plan. Rien n'est envoyé.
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
	c.plan = &Plan{Demande: d, Date: time.Now(), Etape: EtapeCalcul, Message: "Lecture des planètes…", Cibles: []CiblePlan{}}
	c.mu.Unlock()
	go func() {
		log.Printf("Construire : préparation d'un plan pour %s niveau %d (lecture seule, rien n'est envoyé).", d.Nom, d.Cible())
		plan := c.calculerPlan(jeu, d)
		msg := plan.Message
		c.mu.Lock()
		garde := c.plan != nil && c.plan.Etape == EtapeCalcul
		if garde {
			c.plan = plan
		}
		c.mu.Unlock()
		if garde {
			log.Printf("Construire : plan prêt pour %s : %s En attente de confirmation.", d.Nom, msg)
		}
	}()
	return nil
}

func (c *Construire) calculerPlan(jeu JeuAction, d Demande) *Plan {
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
		if c.plan != nil {
			c.plan.Message = fmt.Sprintf("Lecture des planètes (%d/%d)…", i+1, len(planetes))
		}
		c.mu.Unlock()
		if i > 0 {
			time.Sleep(pauseLecture)
		}
		e, err := jeu.Lire(p, d)
		lus = append(lus, Lu{Planete: p, Etat: e, Err: err})
	}
	plan := Planifier(d, lus, jeu, time.Now())
	c.mu.Lock()
	plan.RepriseH = c.params.RepriseH
	c.mu.Unlock()
	if n := plan.compter(CibleAttente); n > 0 && plan.RepriseH > 0 {
		plan.Message += fmt.Sprintf(" %d planète(s) en attente de ressources : après « Confirmer », le robot réessaie toutes les %d h jusqu'à pouvoir les servir.", n, plan.RepriseH)
	} else if n > 0 {
		plan.changerAttentes(CibleEcartee, "")
	}
	return &plan
}

// confirmer démarre l'exécution du plan affiché.
func (c *Construire) confirmer() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plan == nil || c.plan.Etape != EtapePret {
		return errors.New("aucun plan prêt à confirmer")
	}
	if time.Since(c.plan.Date) > DureeValiditePlan {
		return fmt.Errorf("plan trop ancien (plus de %d minutes) : le recalculer avant de confirmer", int(DureeValiditePlan/time.Minute))
	}
	servies, attentes := c.plan.compter(CiblePrevue), c.plan.compter(CibleAttente)
	if servies+attentes == 0 {
		return errors.New("ce plan ne sert aucune planète : rien à confirmer")
	}
	c.plan.Etape, c.plan.Message = EtapeEnCours, "Plan confirmé : le robot avance."
	c.reveil = make(chan struct{}, 1)
	log.Printf("Construire : plan confirmé pour %s (%d planète(s) servie(s), %d en attente de ressources, %d grand(s) transporteur(s), carburant %s).",
		c.plan.Demande.Nom, servies, attentes, c.plan.Cargos, milliers(c.plan.Carburant))
	c.garderPlan()
	go c.executer(c.reveil)
	return nil
}

// arreter arrête le plan : plus rien n'est envoyé ni lancé. Les flottes parties arrivent quand même.
func (c *Construire) arreter() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plan == nil {
		return errors.New("aucun plan")
	}
	switch c.plan.Etape {
	case EtapePret, EtapeCalcul, EtapeErreur:
		log.Printf("Construire : plan pour %s abandonné avant confirmation (rien n'a été envoyé).", c.plan.Demande.Nom)
		c.plan = nil
		return nil
	case EtapeEnCours:
		c.plan.Etape = EtapeArrete
		c.plan.Message = "Plan arrêté : plus rien n'est envoyé ni lancé. Les flottes déjà parties arrivent quand même, leurs ressources restent sur la planète."
		c.plan.changerAttentes(CibleArretee, " ; plan arrêté, pas de nouvel essai")
		c.garderPlan()
		log.Printf("Construire : plan pour %s arrêté à la demande.", c.plan.Demande.Nom)
		if c.reveil != nil {
			select {
			case c.reveil <- struct{}{}:
			default:
			}
		}
		return nil
	}
	// Fini ou déjà arrêté : on l'efface de la page.
	c.plan = nil
	return nil
}

// executer fait avancer le plan jusqu'à la fin ou l'arrêt.
func (c *Construire) executer(reveil chan struct{}) {
	for {
		c.mu.Lock()
		if c.plan == nil || c.plan.Etape != EtapeEnCours {
			c.mu.Unlock()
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
			attente = Avancer(jeu, copie, maintenant, c.auRepos())
			copie.ScanEnCours = false
		}

		c.mu.Lock()
		if c.plan != courant { // effacé entre-temps
			c.mu.Unlock()
			return
		}
		if c.plan.Etape == EtapeArrete { // arrêté pendant le tour : on garde ce qui a été fait
			copie.Etape, copie.Message = EtapeArrete, c.plan.Message
			copie.changerAttentes(CibleArretee, " ; plan arrêté, pas de nouvel essai")
		}
		*c.plan = *copie
		c.garderPlan()
		fin := c.plan.Etape != EtapeEnCours
		c.mu.Unlock()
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
	e.POST("/construire/api/confirmer", func(ctx echo.Context) error {
		if !garde(ctx) {
			return ctx.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		if err := c.confirmer(); err != nil {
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
