package passage

import (
	"sync"
	"time"
)

// Suivi publie une copie de l'échéance sans donner accès à l'état privé
// de la boucle, ni bloquer le tableau pendant un appel au jeu.
type Suivi struct {
	mu       sync.RWMutex
	enCours  bool
	prochain time.Time
}

func (s *Suivi) Debut() {
	s.mu.Lock()
	s.enCours = true
	s.mu.Unlock()
}

// Fin est différée par la boucle propriétaire pour lire l'heure après le passage.
// Une échéance nil signale une tâche inéligible (désactivée, hors planning, etc.).
func (s *Suivi) Fin(prochain *time.Time) {
	var date time.Time
	if prochain != nil {
		date = *prochain
	}
	s.mu.Lock()
	s.enCours, s.prochain = false, date
	s.mu.Unlock()
}

func (s *Suivi) Lire() (bool, time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enCours, s.prochain
}

// Retenir garde la première échéance parmi les cibles admissibles.
func Retenir(premiere *time.Time, date time.Time) {
	if !date.IsZero() && (premiere.IsZero() || date.Before(*premiere)) {
		*premiere = date
	}
}
