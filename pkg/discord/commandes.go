// Package discord : pilotage de Bogam depuis un salon Discord (bot « Bogam »).
//
// Trois commandes « / », réservées au propriétaire et au salon prévu :
//   - /etat    : état du robot (jeu, pause, sommeil, défense, dernières lignes du journal) ;
//   - /pause   : met le robot en pause (les tâches ne lancent plus rien de nouveau) jusqu'à /reprise ;
//     « /pause 5 » : pause de 5 minutes, puis le robot repart tout seul ;
//   - /reprise : sort le robot de la pause.
//
// Le robot écrit aussi un message dans le salon quand la tâche Défense voit une attaque
// (voir pkg/defense : SurAlerte). Cette alerte n'existe donc que si la tâche Défense est allumée
// dans l'onglet Réglage.
//
// Le module est éteint tant que BOGAM_DISCORD_TOKEN est vide. Le jeton ne se lit que dans
// l'environnement : il n'est écrit ni dans le dépôt ni dans le dossier de données.
package discord

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Durée d'une pause demandée avec « /pause <minutes> ».
const (
	MinutesMin = 1
	MinutesMax = 1440 // 24 h
)

// Noms des commandes « / ».
const (
	CmdEtat    = "etat"
	CmdPause   = "pause"
	CmdReprise = "reprise"
)

// Config : ce que le module lit dans l'environnement.
type Config struct {
	Token          string // BOGAM_DISCORD_TOKEN
	SalonID        string // BOGAM_DISCORD_CHANNEL_ID : le seul salon où les commandes marchent
	ProprietaireID string // BOGAM_DISCORD_OWNER_ID : le seul membre qui peut commander
}

// ConfigDepuisEnv lit la configuration dans les variables d'environnement.
func ConfigDepuisEnv() Config {
	return Config{
		Token:          strings.TrimSpace(os.Getenv("BOGAM_DISCORD_TOKEN")),
		SalonID:        strings.TrimSpace(os.Getenv("BOGAM_DISCORD_CHANNEL_ID")),
		ProprietaireID: strings.TrimSpace(os.Getenv("BOGAM_DISCORD_OWNER_ID")),
	}
}

// Voulu dit si le module est demandé (un jeton est donné).
func (c Config) Voulu() bool { return c.Token != "" }

// Valider refuse une configuration incomplète : sans salon ni propriétaire, le module ne démarre
// pas (mieux vaut aucun pilotage qu'un pilotage ouvert à tous).
func (c Config) Valider() error {
	var manque []string
	if c.SalonID == "" {
		manque = append(manque, "BOGAM_DISCORD_CHANNEL_ID")
	}
	if c.ProprietaireID == "" {
		manque = append(manque, "BOGAM_DISCORD_OWNER_ID")
	}
	if len(manque) > 0 {
		return errors.New("variable(s) manquante(s) : " + strings.Join(manque, ", "))
	}
	return nil
}

// Robot : ce que les commandes demandent au robot.
type Robot interface {
	// Etat donne le texte de la commande /etat.
	Etat() string
	// MettreEnPause allume (true) ou éteint (false) la pause. duree > 0 : la pause se termine toute
	// seule ; 0 : jusqu'à la reprise. Une nouvelle pause remplace celle en cours. changed est faux si
	// l'état était déjà celui demandé. Une erreur d'enregistrement n'annule pas le changement.
	MettreEnPause(pause bool, duree time.Duration) (changed bool, err error)
}

// Repondre applique une commande et renvoie la réponse. prive = visible seulement par celui qui a
// écrit la commande (refus). Aucune commande n'agit sans que le membre et le salon soient les bons.
// minutes est la durée donnée à /pause (nil : pas de durée).
func Repondre(cfg Config, robot Robot, membreID, salonID, commande string, minutes *int) (texte string, prive bool) {
	if membreID == "" || membreID != cfg.ProprietaireID {
		return "Cette commande est réservée au propriétaire du robot.", true
	}
	if salonID != cfg.SalonID {
		return "Cette commande ne marche que dans le salon prévu pour Bogam.", true
	}
	switch commande {
	case CmdEtat:
		return robot.Etat(), false
	case CmdPause, CmdReprise:
		pause := commande == CmdPause
		var duree time.Duration
		if pause && minutes != nil {
			if *minutes < MinutesMin || *minutes > MinutesMax {
				return fmt.Sprintf("La durée doit être un nombre de minutes entre %d et %d. Sans durée, `/pause` dure jusqu'à `/reprise`.", MinutesMin, MinutesMax), true
			}
			duree = time.Duration(*minutes) * time.Minute
		}
		changed, err := robot.MettreEnPause(pause, duree)
		var s string
		switch {
		case pause && changed && duree > 0:
			s = fmt.Sprintf("⏸️ Robot en pause pendant %d min, puis il repart tout seul. La surveillance des attaques continue. `/reprise` pour relancer avant.", *minutes)
		case pause && changed:
			s = "⏸️ Robot en pause. Les tâches ne lancent plus rien de nouveau ; la surveillance des attaques continue. `/reprise` pour relancer."
		case pause:
			s = "Le robot est déjà en pause."
		case changed:
			s = "▶️ Robot relancé : les tâches reprennent."
		default:
			s = "Le robot n'est pas en pause."
		}
		if err != nil {
			s += "\n⚠️ Le changement n'a pas pu être enregistré : il sera perdu si le conteneur redémarre."
		}
		return s, false
	}
	return "Commande inconnue.", true
}
