package passage

import (
	"sync"
	"time"
)

// Suivi publie une copie de l'échéance sans donner accès à l'état privé
// de la boucle, ni bloquer le tableau pendant un appel au jeu.
type Suivi struct {
	depenses map[int64]releveDepense
	mu       sync.RWMutex
	enCours  bool
	dernier  time.Time
	prochain time.Time
}

func (s *Suivi) Debut() {
	s.mu.Lock()
	// Plusieurs cibles peuvent être traitées pendant le même tour.
	if !s.enCours {
		s.dernier = time.Now()
	}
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

type Horaires struct {
	Dernier  *time.Time `json:"dernier,omitempty"`
	Prochain *time.Time `json:"prochain,omitempty"`
	EnCours  bool       `json:"enCours"`
}

func (s *Suivi) Horaires() Horaires {
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := Horaires{EnCours: s.enCours}
	dernier, prochain := s.dernier, s.prochain
	if !dernier.IsZero() {
		h.Dernier = &dernier
	}
	if !s.enCours && prochain.After(time.Now()) {
		h.Prochain = &prochain
	}
	return h
}

// Retenir garde la première échéance parmi les cibles admissibles.
func Retenir(premiere *time.Time, date time.Time) {
	if !date.IsZero() && (premiere.IsZero() || date.Before(*premiere)) {
		*premiere = date
	}
}
