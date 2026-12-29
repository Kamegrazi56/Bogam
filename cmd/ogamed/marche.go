package main

import (
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

const sectionMarche = "marche"
const intervalleMarche = 15 * time.Minute

type jeuMarche interface {
	AccountKey() string
	RenvoyerMarchand(func(string) bool) (string, error)
}
type tacheMarche struct {
	reglages *reglage.Reglages
	repos    func() bool
	jeu      func() jeuMarche
}

func (m tacheMarche) controler(s *passage.Suivi) {
	r := m.reglages
	coche := func(c string) bool { return r.Booleen(sectionMarche, c) }
	if !r.Actif(sectionMarche) || m.repos() || !(coche("metal") || coche("cristal") || coche("deuterium")) {
		s.Fin(nil)
		return
	}
	j := m.jeu()
	if j == nil {
		s.Fin(nil)
		return
	}
	compte := j.AccountKey()
	if compte == "" {
		s.Fin(nil)
		return
	}
	s.Debut()
	prochain := time.Now().Add(intervalleMarche)
	defer s.Fin(&prochain)
	msg, err := j.RenvoyerMarchand(func(cle string) bool {
		return r.Actif(sectionMarche) && coche(cle) && !m.repos() && m.jeu() == j && j.AccountKey() == compte
	})
	if err != nil {
		log.Printf("Marché aux ressources — %v", err)
	} else if msg != "" {
		log.Printf("Marché aux ressources — %s", msg)
	}
}
