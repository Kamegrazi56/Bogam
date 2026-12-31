package construire

// Nouveaux essais d'un plan (GRAZI-221) : une planète dont le coût n'est pas couvert reste
// « en attente de ressources ». Quand plus rien n'est en route, le robot relit toutes les planètes
// toutes les RepriseH heures et sert celles qui peuvent l'être, avec les mêmes contrôles et les mêmes
// règles que le premier passage. L'attente est enregistrée : elle reprend après un redémarrage.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

const (
	tourVeille       = 10 * time.Minute // réveil au plus tard pendant l'attente (sans appel au jeu)
	repriseIllisible = 10 * time.Minute // aucune planète lisible : nouvel essai plus tôt
	repriseDemarre   = 2 * time.Minute  // après un redémarrage, le temps de se connecter au jeu
)

// attendre met une planète en attente de ressources, ou l'écarte si les nouveaux essais sont coupés.
func (plan *Plan) attendre(c *CiblePlan, msg string) {
	if plan.RepriseH <= 0 {
		plan.ecarter(c, msg)
		return
	}
	c.Etat, c.Message, c.Envois = CibleAttente, msg, nil
	log.Printf("Construire (plan %s) : %s en attente, %s. Rien n'est parti vers elle.", plan.Demande.Nom, c.Nom, msg)
}

func (plan *Plan) compter(etat string) int {
	n := 0
	for _, c := range plan.Cibles {
		if c.Etat == etat {
			n++
		}
	}
	return n
}

// changerAttentes fait passer les planètes en attente à un autre état (message complété).
func (plan *Plan) changerAttentes(etat, suite string) {
	for i := range plan.Cibles {
		if c := &plan.Cibles[i]; c.Etat == CibleAttente {
			c.Etat = etat
			c.Message += suite
		}
	}
}

// programmer fixe le prochain essai.
func (plan *Plan) programmer(quand time.Time) {
	plan.ProchainEssai = quand
	plan.messageAttente()
	log.Printf("Construire (plan %s) : %s", plan.Demande.Nom, plan.Message)
}

func (plan *Plan) messageAttente() {
	plan.Message = fmt.Sprintf("%d planète(s) en attente de ressources : prochain essai le %s, puis toutes les %d h. %d construction(s) lancée(s) jusqu'ici.",
		plan.compter(CibleAttente), plan.ProchainEssai.Local().Format("02/01 à 15:04"), plan.RepriseH, plan.compter(CibleLancee))
}

// reessayer relit toutes les planètes (lecture seule) et recalcule les envois des planètes en attente.
// Rien n'est envoyé ici : les planètes devenues « prévues » passent par les contrôles habituels.
func reessayer(jeu JeuAction, plan *Plan, maintenant time.Time, coord *transport.Coordinateur) time.Duration {
	planetes, err := jeu.Planetes()
	if err == nil && len(planetes) == 0 {
		err = errors.New("aucune planète connue du robot")
	}
	if err != nil {
		plan.Message = "Nouvel essai impossible (" + err.Error() + "), prochain dans 2 minutes."
		return tourErreur
	}
	lus := make([]Lu, 0, len(planetes))
	lisibles := 0
	for i, p := range planetes {
		if i > 0 {
			time.Sleep(pauseLecture)
		}
		e, err := jeu.Lire(p, plan.Demande)
		if err == nil {
			lisibles++
		}
		lus = append(lus, Lu{Planete: p, Etat: e, Err: err})
	}
	if lisibles == 0 {
		plan.programmer(maintenant.Add(repriseIllisible))
		plan.Message = "Aucune planète lisible. " + plan.Message
		return repriseIllisible
	}
	plan.noterStock(lus, maintenant)
	ReplanifierAvecCoord(plan, lus, jeu, coord)
	plan.ProchainEssai = time.Time{}
	if n := plan.compter(CiblePrevue); n > 0 {
		plan.Message = fmt.Sprintf("Nouvel essai : %d planète(s) peuvent maintenant être servies.", n)
		log.Printf("Construire (plan %s) : %s", plan.Demande.Nom, plan.Message)
		return tourNormal
	}
	return terminer(plan, maintenant)
}

// Replanifier recalcule les planètes en attente à partir d'une nouvelle lecture. Les autres planètes du
// plan ne changent pas ; toutes les planètes lues peuvent donner.
func Replanifier(plan *Plan, lus []Lu, calc Calculs) {
	ReplanifierAvecCoord(plan, lus, calc, nil)
}

// ReplanifierAvecCoord recalcule les planètes en attente en soustrayant les réservations actives du
// coordinateur partagé avec Bâtiments.
func ReplanifierAvecCoord(plan *Plan, lus []Lu, calc Calculs, coord *transport.Coordinateur) {
	libres := map[ogame.CelestialID]ogame.Resources{}
	anciennesLivraisons := map[ogame.CelestialID]string{}
	for _, c := range plan.Cibles {
		if c.Etat == CibleAttente && !c.Arrivee.IsZero() {
			anciennesLivraisons[c.ID] = resIDConstruire(c.ID)
		}
	}
	cargos := map[ogame.CelestialID]int64{}
	parID := map[ogame.CelestialID]Lu{}
	var donneurs []Lu
	for _, l := range lus {
		parID[l.Planete.ID] = l
		if l.Err == nil && !transport.EstLune(l.Planete.Coord) {
			resLibres := res3(l.Etat.Ressources)
			cargosLibres := l.Etat.Cargos
			if coord != nil {
				resLibres = transport.Deduit(resLibres, coord.RessourcesReservees(l.Planete.ID, anciennesLivraisons[l.Planete.ID]))
				cargosLibres -= coord.CargosReserves(l.Planete.ID, "")
				if cargosLibres < 0 {
					cargosLibres = 0
				}
			}
			libres[l.Planete.ID], cargos[l.Planete.ID] = resLibres, cargosLibres
			donneurs = append(donneurs, l)
		}
	}
	var ordre []int
	for i := range plan.Cibles {
		c := &plan.Cibles[i]
		if c.Etat != CibleAttente {
			continue
		}
		l, ok := parID[c.ID]
		if ok && l.Err == nil {
			c.noterNiveau(l.Etat, plan.Demande.Cible())
		}
		switch {
		case !ok:
			c.Message = "planète absente de la liste du robot, nouvel essai plus tard"
		case l.Err != nil:
			c.Message = "planète illisible (" + l.Err.Error() + "), nouvel essai plus tard"
		case !l.Etat.Concernee:
			plan.ecarter(c, l.Etat.Raison)
		case l.Etat.Niveau >= c.Vers:
			plan.ecarter(c, fmt.Sprintf("a déjà le niveau %d (monté par ailleurs)", l.Etat.Niveau))
		case l.Etat.Niveau != c.De:
			plan.ecarter(c, fmt.Sprintf("le niveau a changé depuis le plan (%d au lieu de %d)", l.Etat.Niveau, c.De))
		case l.Etat.Occupee != "":
			c.Message = "file occupée : " + l.Etat.Occupee + ", nouvel essai plus tard"
		case l.Etat.ChampsLibres == 0:
			plan.ecarter(c, "plus de champ libre")
		case !positif(l.Etat.Cout):
			c.Message = "coût illisible dans le jeu, nouvel essai plus tard"
		default:
			ordre = append(ordre, i)
		}
	}
	// Les moins chères d'abord, comme au premier passage.
	sort.SliceStable(ordre, func(a, b int) bool {
		return total3(parID[plan.Cibles[ordre[a]].ID].Etat.Cout) < total3(parID[plan.Cibles[ordre[b]].ID].Etat.Cout)
	})
	for _, i := range ordre {
		plan.Cibles[i] = servir(parID[plan.Cibles[i].ID], donneurs, libres, cargos, calc)
	}
	plan.totaux()
}

// scanner relit tout de suite les ressources (bouton « Scanner les ressources »). Le prochain essai du plan
// en attente est avancé à maintenant : les planètes devenues payables sont servies comme à un essai automatique. Après
// une erreur de lecture, le plan est refait.
func (c *Construire) scanner() error {
	if c.jeuAction() == nil {
		return errors.New("le robot n'est pas connecté au jeu")
	}
	repos := c.auRepos()
	c.mu.Lock()
	if c.plan == nil {
		c.mu.Unlock()
		return errors.New("aucun plan à scanner : cliquer d'abord « Construire » sur une ligne")
	}
	if c.plan.Etape == EtapeErreur {
		d := c.plan.Demande
		c.mu.Unlock()
		return c.preparerPlan(d)
	}
	defer c.mu.Unlock()
	switch {
	case c.plan.Etape != EtapeEnCours:
		return errors.New("ce plan n'attend pas de ressources")
	case c.plan.ScanEnCours:
		return errors.New("un scan est déjà en cours")
	case c.plan.ProchainEssai.IsZero():
		return errors.New("le plan avance déjà (envois ou constructions en cours) : scan possible quand il attendra des ressources")
	case repos:
		return errors.New("robot en pause ou endormi : scan impossible pour le moment")
	}
	c.plan.ScanEnCours, c.plan.Message = true, "Scan des ressources en cours…"
	log.Printf("Construire (plan %s) : scan manuel des ressources demandé.", c.plan.Demande.Nom)
	select {
	case c.reveil <- struct{}{}:
	default:
	}
	return nil
}

// --- Enregistrement -------------------------------------------------------------------------------

func (c *Construire) cheminPlan() string {
	return filepath.Join(filepath.Dir(c.path), "construire-plan.json")
}

// garderPlan enregistre le plan en cours, ou efface le fichier s'il n'y a plus de plan en cours
// (verrou tenu).
func (c *Construire) garderPlan() {
	chemin := c.cheminPlan()
	if c.plan == nil || c.plan.Etape != EtapeEnCours {
		if err := os.Remove(chemin); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Println("Construire : plan enregistré non effacé :", err)
		}
		return
	}
	b, err := json.MarshalIndent(c.plan, "", "  ")
	if err == nil {
		if err = os.WriteFile(chemin+".tmp", b, 0o600); err == nil {
			err = os.Rename(chemin+".tmp", chemin)
		}
	}
	if err != nil {
		log.Println("Construire : plan non enregistré, il serait perdu au redémarrage :", err)
	}
}

// Reprendre relance le plan qui était en cours avant un redémarrage. Les planètes prévues ou
// en route repassent en attente : elles sont relues après l'arrivée des flottes déjà parties, donc rien
// n'est envoyé deux fois. À appeler après Brancher.
func (c *Construire) Reprendre() error {
	b, err := os.ReadFile(c.cheminPlan())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var plan Plan
	if err := json.Unmarshal(b, &plan); err != nil {
		return err
	}
	if err := plan.Demande.Valider(); err != nil {
		return err
	}
	c.mu.Lock()
	if plan.Etape != EtapeEnCours || plan.EnvoisArretes || plan.RepriseH <= 0 {
		log.Printf("Construire : le plan pour %s n'est pas repris après le redémarrage.", plan.Demande.Nom)
		c.garderPlan()
		c.mu.Unlock()
		c.synchroniserCoord()
		return nil
	}
	quand := time.Now().Add(repriseDemarre)
	if plan.ProchainEssai.After(quand) {
		quand = plan.ProchainEssai
	}
	for i := range plan.Cibles {
		ci := &plan.Cibles[i]
		if ci.Etat != CiblePrevue && ci.Etat != CibleEnRoute {
			continue
		}
		// Même délai de grâce qu'à une arrivée normale : relire trop tôt ferait renvoyer des ressources
		// qui sont en train d'arriver (vu en réel le 10/12/2026).
		if a := ci.Arrivee.Add(graceArrivee); a.After(quand) {
			quand = a
		}
		ci.Etat, ci.Envois = CibleAttente, nil
		ci.Message = "robot redémarré : planète relue au prochain essai"
	}
	if plan.compter(CibleAttente) == 0 {
		c.garderPlan()
		c.mu.Unlock()
		c.synchroniserCoord()
		return nil
	}
	plan.programmer(quand)
	c.plan = &plan
	c.reveil = make(chan struct{}, 1)
	c.garderPlan()
	reveil := c.reveil
	c.mu.Unlock()
	c.synchroniserCoord()
	go c.executer(reveil)
	return nil
}
