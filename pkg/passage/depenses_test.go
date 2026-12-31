package passage

import (
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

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

func TestDepensesLotPartiel(t *testing.T) {
	var s Suivi
	o := Objectif{Astre: 12, ID: 401, Acquis: 8000, File: 1000, Cible: 10000}
	s.Objectifs(12, []Objectif{o})
	s.Prix(12, 401, ogame.Resources{Metal: 2000}, ogame.Resources{Metal: 2800000})
	_, _, liste := s.DetailDepenses()
	if len(liste) != 1 || !liste[0].Financable || !strings.Contains(liste[0].Motif, "1400 finançables") || !strings.Contains(liste[0].Motif, "1200000") {
		t.Fatal(liste)
	}
	s.Blocage(12, 401, "Chantier occupé")
	_, _, suite := s.DetailDepenses()
	if !liste[0].Financable || suite[0].Financable || suite[0].Motif != "Chantier occupé" {
		t.Fatal(liste, suite)
	}
	s.CiblesDepenses([]int64{34})
	if _, incomplet, restants := s.DetailDepenses(); !incomplet || len(restants) != 0 {
		t.Fatal(restants)
	}
}

func TestDepensesPrixDuSeulNiveauSuivant(t *testing.T) {
	o := Objectif{Niveau: true, Acquis: 32, Cible: 35}
	o.Financement(ogame.Resources{Metal: 400}, ogame.Resources{Metal: 400})
	if !o.Financable || o.Motif != "" {
		t.Fatal(o)
	}
}
