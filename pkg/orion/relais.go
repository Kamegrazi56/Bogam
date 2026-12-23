package orion

import (
	"errors"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

func finVagues(m wrapper.OrionMission) time.Time {
	if m.LastWaveIn <= 0 {
		return time.Time{}
	}
	return time.Now().Add(time.Duration(m.LastWaveIn) * time.Second)
}

// Les anciens suivis n’ont pas d’horaire de dernière vague.
func (s suiviRetour) expire(now time.Time) bool {
	return !s.FinVagues.IsZero() && !now.Before(s.FinVagues.Add(time.Hour))
}

func (t *Tache) suivreVolManuel(jeu Jeu, s suiviRetour, now time.Time) error {
	if s.Retire || s.RetraitTente || s.expire(now) {
		return t.controlerRetour(jeu, s, now)
	}
	if choisirPlanete(jeu, t.param.Texte(Section, "origine"), s.Depart) != s.Depart {
		return nil
	}
	missions, err := jeu.GetOrionMissions(s.Depart)
	if err != nil {
		return err
	}
	for _, m := range missions {
		if m.ID == s.Mission && m.PvP == s.PvP && m.LastWaveIn > 0 {
			// Éviter une écriture à chaque passage pour de simples écarts
			// d'arrondi ou de temps de réponse du jeu.
			fin := finVagues(m)
			if fin.Sub(s.FinVagues).Abs() > 5*time.Second {
				s.FinVagues = fin
				if err := t.enregistrerRetour(s); err != nil {
					return err
				}
			}
			return t.relayer(jeu, s, m)
		}
	}
	return t.controlerRetour(jeu, s, now)
}

func (t *Tache) relayer(jeu Jeu, s suiviRetour, m wrapper.OrionMission) error {
	if m.Defense || s.Defense || !m.CanSend || m.LastWaveIn <= 0 || s.RelaisIncertain || t.param.Entier("slots", Section) <= 0 || !t.peutAgir() || !t.autorise(m.PvP, false, m.Resources) {
		return nil
	}
	s.FinVagues = finVagues(m)
	return t.envoyer(jeu, m, s)
}

func (t *Tache) envoyer(jeu Jeu, m wrapper.OrionMission, s suiviRetour) error {
	return t.avecDepart(jeu, m.Target, func(depart ogame.CelestialID) error {
		ships := t.flotte(m.Defense, m.PvP)
		autorise := t.autorisationDepart(jeu, depart, m.PvP, m.Defense, m.Resources, ships)
		if s.Depart == 0 { // Un relais a déjà une planète de départ enregistrée.
			autorise = t.nouveauDepart(autorise)
		}
		t.actionSuivi = true
		flotte, err := jeu.SendOrionMission(depart, m, ships, autorise)
		if err != nil {
			if (s.Depart != 0 || m.Defense) && errors.Is(err, wrapper.ErrOrionDispatchUnconfirmed) {
				if m.Defense {
					s.Depart = depart
				}
				// Une réponse perdue ne doit pas provoquer un deuxième relais.
				s.RelaisIncertain = true
				return errors.Join(err, t.enregistrerRetour(s))
			}
			return err
		}
		// Pour un relais, la récompense reste liée à la planète initiale.
		if s.Depart == 0 {
			s.Depart = depart
		}
		if m.Defense {
			s.Cible = m.Target
			s.Vagues = m.WaveTimes
		}
		s.Flotte = flotte.ID
		s.Prevu = heureRetour(flotte, time.Now())
		return t.enregistrerRetour(s)
	})
}
