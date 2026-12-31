package passage

import "testing"

func TestDepensesCibles(t *testing.T) {
	var s Suivi
	verifier := func(a, i bool) {
		t.Helper()
		if x, y := s.BilanDepenses(); x != a || y != i {
			t.Fatalf("attente=%v incomplet=%v", x, y)
		}
	}
	verifier(false, true)
	s.CiblesDepenses([]int64{1, 2})
	s.Depense(1, EnAttente)
	verifier(true, true)
	s.Depense(2, Aucune)
	s.CiblesDepenses([]int64{1, 2})
	verifier(true, false)
	s.CiblesDepenses([]int64{2})
	verifier(false, false)
	s.ReinitialiserDepenses()
	verifier(false, true)
}
