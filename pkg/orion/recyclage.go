package orion

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/slots"
)

// Les vagues échues sont regroupées en une seule lecture du champ réel.
// Pas d'envoi pour une livraison, un vol incertain ou une ancienne mission.
func (t *Tache) recycler(jeu Jeu, s *suiviRetour, now time.Time) (bool, error) {
	if !s.Defense || s.RelaisIncertain || s.Cible.Type != ogame.AnomalyType || s.expire(now) || !t.peutAgir() || !t.param.Booleen(Section, "recyclage") {
		return false, nil
	}
	n := 0
	for n < len(s.Vagues) && !now.Before(s.Vagues[n].Add(5*time.Second)) {
		n++
	}
	if n == 0 {
		return false, nil
	}
	target := s.Cible.Debris()
	system, err := jeu.GalaxyInfos(target.Galaxy, target.System)
	if err != nil {
		return false, err
	}
	if system.Galaxy() != target.Galaxy || system.System() != target.System {
		return false, errors.New("mauvais système pour la récolte Orion")
	}
	mark := func() error {
		s.Vagues = s.Vagues[n:]
		return t.enregistrerRetour(*s)
	}
	pos := system.Position(target.Position)
	if pos == nil || (pos.Debris.Metal <= 0 && pos.Debris.Crystal <= 0 && pos.Debris.Deuterium <= 0) {
		return false, mark()
	}
	needed := pos.Debris.RecyclersNeeded
	if needed <= 0 {
		return false, errors.New("nombre de recycleurs Orion inconnu")
	}
	flights, capacity, err := jeu.GetFleets()
	if err != nil {
		return false, err
	}
	used := 0
	for _, f := range flights {
		if f.Mission != ogame.RecycleDebrisField {
			continue
		}
		used++
		if !f.ReturnFlight && f.Destination.Debris() == target {
			return false, nil
		}
	}
	free := capacity.Total - capacity.InUse - int64(t.param.Entier("debris", "slots_libres"))
	if slots.Disponibles(free, t.param.Entier("slots", "debris"), used) == 0 {
		return false, nil
	}
	for _, p := range t.departsProches(jeu, target) {
		ships, err := jeu.GetShips(p.id)
		if err != nil {
			return false, err
		}
		count := min(needed, ships.Recycler)
		if count <= 0 {
			continue
		}
		attempted := false
		err = jeu.SendOrionRecyclers(p.id, target, count, func() error {
			if !t.peutAgir() || !t.param.Booleen(Section, "recyclage") || choisirPlanete(jeu, t.param.Texte(Section, "origine"), p.id) != p.id {
				return errors.New("récolte Orion désactivée")
			}
			// Une réponse perdue ne doit pas déclencher un second ordre.
			if err := mark(); err != nil {
				return err
			}
			attempted = true
			return nil
		})
		if err != nil {
			return attempted, fmt.Errorf("récolte Orion %s : %w", target, err)
		}
		log.Printf("Orion : %d recycleurs envoyés en %s", count, target)
		return true, nil
	}
	return false, nil
}
