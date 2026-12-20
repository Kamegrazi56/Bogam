package passage

import (
	"testing"
	"time"
)

func TestSuiviTableau(t *testing.T) {
	var s Suivi
	var date time.Time
	debut := time.Now()
	func() {
		defer s.Fin(&date)
		s.Debut()
		if actif, _ := s.Lire(); !actif {
			t.Fatal("contrôle absent")
		}
		Retenir(&date, debut.Add(time.Hour))
		Retenir(&date, debut)
		Retenir(&date, time.Time{})
		Retenir(&date, debut.Add(time.Minute))
	}()
	if actif, d := s.Lire(); actif || !d.Equal(debut) {
		t.Fatal(actif, d)
	}
}
