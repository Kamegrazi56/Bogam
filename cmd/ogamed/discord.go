package main

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/alaingilbert/ogame/pkg/compte"
	"github.com/alaingilbert/ogame/pkg/defense"
	bogamdiscord "github.com/alaingilbert/ogame/pkg/discord"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/sommeil"
)

// robotDiscord donne au module Discord la pause et l'état du robot.
type robotDiscord struct {
	pause   *pause.Pause
	sources bogamdiscord.Sources
}

func (r robotDiscord) Etat() string { return r.sources.Texte() }

func (r robotDiscord) MettreEnPause(en bool, duree time.Duration) (bool, error) {
	changed, err := r.pause.Mettre(en, "Discord", duree)
	if changed {
		if en && duree > 0 {
			log.Printf("Pause : le robot est mis en pause pour %s depuis Discord.", duree)
		} else if en {
			log.Println("Pause : le robot est mis en pause depuis Discord.")
		} else {
			log.Println("Pause : le robot est relancé depuis Discord.")
		}
	}
	return changed, err
}

// Brancher les alertes avant le lancement de la tâche Défense.
func demarrerDiscord(ctx context.Context, e *echo.Echo, jrn *journal.Journal, comptes *compte.Manager, p *pause.Pause,
	gardien *sommeil.Gardien, def *defense.Tache) func(string) {
	robot := robotDiscord{pause: p, sources: bogamdiscord.Sources{
		Connecte: comptes.Connecte,
		Pause: func() (bool, time.Time, time.Time) {
			en, depuis, _ := p.Etat()
			return en, depuis, p.Fin()
		},
		Sommeil: gardien.Resume,
		Defense: def.Resume,
		Journal: func(n int) []string {
			l := jrn.Depuis(0)
			if len(l) > n {
				l = l[len(l)-n:]
			}
			out := make([]string, 0, len(l))
			for _, x := range l {
				out = append(out, x.Heure.Format("15:04:05")+" "+x.Texte)
			}
			return out
		},
	}}
	var actif atomic.Pointer[bogamdiscord.Bot]
	def.SurAlerte(func(texte string) {
		if bot := actif.Load(); bot != nil {
			bot.Alerter(texte)
		}
	})
	var annuler context.CancelFunc
	bogamdiscord.Reglages(e, compte.DossierDonnees(), func(cfg bogamdiscord.Config) func() string {
		comptes.SurPanne(nil)
		actif.Store(nil)
		if annuler != nil {
			annuler()
		}
		if !cfg.Actif {
			return nil
		}
		jrn.MasquerValeur(cfg.Token)
		session, cancel := context.WithCancel(ctx)
		annuler = cancel
		bot := bogamdiscord.Demarrer(session, cfg, robot)
		actif.Store(bot)
		go surveillerCombats(session, comptes.Bot, p.OuDort(gardien.Dort), bot.SignalerCombat)
		comptes.SurPanne(bot.AlerterConnexion)
		return bot.EtatConnexion
	})
	return func(texte string) {
		if bot := actif.Load(); bot != nil {
			bot.AlerterBanque(texte)
		} else {
			log.Println("Banque : Discord désactivé, alerte non envoyée.")
		}
	}
}
