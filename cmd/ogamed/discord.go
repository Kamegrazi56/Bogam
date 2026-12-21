package main

import (
	"context"
	"log"
	"time"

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

// demarrerDiscord lance le pilotage par Discord si BOGAM_DISCORD_TOKEN est renseigné. Sans salon ni
// propriétaire, il ne démarre pas. À appeler avant de lancer la tâche Défense (il branche ses alertes).
// Une panne de Discord ne gêne jamais le robot.
func demarrerDiscord(ctx context.Context, jrn *journal.Journal, comptes *compte.Manager, p *pause.Pause,
	gardien *sommeil.Gardien, def *defense.Tache) {
	cfg := bogamdiscord.ConfigDepuisEnv()
	if !cfg.Voulu() {
		return
	}
	jrn.MasquerValeur(cfg.Token)
	if err := cfg.Valider(); err != nil {
		log.Println("Discord : pilotage non démarré,", err)
		return
	}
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
	bot := bogamdiscord.Demarrer(ctx, cfg, robot)
	comptes.SurPanne(bot.AlerterConnexion)
	def.SurAlerte(bot.Alerter)
}
