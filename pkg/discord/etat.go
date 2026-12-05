package discord

import (
	"fmt"
	"strings"
	"time"
)

// Sources : ce que le texte d'état lit (tout en lecture seule). Un champ nil est ignoré.
type Sources struct {
	// Connecte dit si le robot est connecté au jeu.
	Connecte func() bool
	// Pause donne l'état de la pause. fin est zéro si la pause n'a pas de fin automatique.
	Pause func() (enPause bool, depuis, fin time.Time)
	// Sommeil donne l'état de la tâche Sommeil.
	Sommeil func() (actif, endormi bool, message string)
	// Defense donne l'état de la tâche Défense.
	Defense func() (actif bool, message, alerte string, attaques, replis int)
	// Journal donne les n dernières lignes du journal.
	Journal func(n int) []string
	// Maintenant : l'heure (time.Now si nil).
	Maintenant func() time.Time
}

const (
	lignesJournal = 5
	longLigne     = 200
	longMax       = 1800 // Discord refuse plus de 2000 caractères
)

// Texte construit la réponse de /etat.
func (s Sources) Texte() string {
	now := time.Now
	if s.Maintenant != nil {
		now = s.Maintenant
	}
	var b strings.Builder
	b.WriteString("**État de Bogam**\n")
	if s.Connecte != nil {
		if s.Connecte() {
			b.WriteString("Jeu : connecté\n")
		} else {
			b.WriteString("Jeu : pas connecté (en attente de connexion)\n")
		}
	}
	if s.Pause != nil {
		if en, depuis, fin := s.Pause(); en {
			b.WriteString("Pause : **OUI**")
			if !depuis.IsZero() {
				b.WriteString(" depuis " + duree(now().Sub(depuis)))
			}
			if fin.IsZero() {
				b.WriteString(", jusqu'à `/reprise`")
			} else {
				b.WriteString(", reprise automatique dans " + duree(fin.Sub(now())))
			}
			b.WriteString("\n")
		} else {
			b.WriteString("Pause : non\n")
		}
	}
	if s.Sommeil != nil {
		actif, endormi, msg := s.Sommeil()
		switch {
		case !actif:
			b.WriteString("Sommeil : tâche éteinte (le robot ne dort jamais)\n")
		case endormi:
			b.WriteString("Sommeil : **endormi** — " + nettoyer(msg, longLigne) + "\n")
		default:
			b.WriteString("Sommeil : éveillé — " + nettoyer(msg, longLigne) + "\n")
		}
	}
	if s.Defense != nil {
		actif, msg, alerte, attaques, replis := s.Defense()
		if !actif {
			b.WriteString("Défense : tâche éteinte (aucune alerte d'attaque ne sera envoyée)\n")
		} else {
			fmt.Fprintf(&b, "Défense : allumée — %s (%d attaque(s) vue(s), %d flotte(s) mise(s) à l'abri)\n", nettoyer(msg, longLigne), attaques, replis)
			if alerte != "" {
				b.WriteString("🚨 Alerte en cours : " + nettoyer(alerte, longLigne) + "\n")
			}
		}
	}
	if s.Journal != nil {
		if l := s.Journal(lignesJournal); len(l) > 0 {
			b.WriteString("Dernières lignes du journal :\n```\n")
			for _, x := range l {
				b.WriteString(strings.ReplaceAll(nettoyer(x, longLigne), "```", "'''") + "\n")
			}
			b.WriteString("```")
		}
	}
	return coupe(strings.TrimRight(b.String(), "\n"), longMax)
}

// nettoyer met un texte sur une ligne et le coupe à n caractères.
func nettoyer(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	return coupe(s, n)
}

func coupe(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func duree(d time.Duration) string {
	if d < time.Minute {
		return "moins d'une minute"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%d h %02d min", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d jours", int(d.Hours())/24)
}
