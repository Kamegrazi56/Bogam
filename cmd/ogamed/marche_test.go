package main

import (
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"testing"
)

type marcheSimule struct {
	lectures, paiements int
	compte              string
	avant               func()
}

func (j *marcheSimule) AccountKey() string { return j.compte }
func (j *marcheSimule) RenvoyerMarchand(ok func(string) bool) (string, error) {
	j.lectures++
	if ok("cristal") {
		if j.avant != nil {
			j.avant()
		}
		if ok("cristal") {
			j.paiements++
		}
	}
	return "", nil
}
func TestMarcheReglages(t *testing.T) {
	r := reglage.New(t.TempDir())
	j := &marcheSimule{compte: "univers/1"}
	pause := false
	m := tacheMarche{r, func() bool { return pause }, func() jeuMarche { return j }}
	verifier := func(lectures, paiements int) {
		t.Helper()
		m.controler(new(passage.Suivi))
		if j.lectures != lectures || j.paiements != paiements {
			t.Fatalf("%d lectures %d paiements", j.lectures, j.paiements)
		}
	}
	regler := func(metal, cristal bool) {
		if err := r.Enregistrer(reglage.Valeurs{sectionMarche: {"actif": true, "metal": metal, "cristal": cristal}}); err != nil {
			t.Fatal(err)
		}
	}
	verifier(0, 0)
	regler(false, false)
	verifier(0, 0)
	regler(true, false)
	verifier(1, 0)
	regler(false, true)
	pause = true
	verifier(1, 0)
	pause = false
	j.avant = func() { pause = true }
	verifier(2, 0)
	pause = false
	j.avant = func() { j.compte = "univers/2" }
	verifier(3, 0)
	j.avant = func() { regler(false, false) }
	verifier(4, 0)
	regler(false, true)
	j.avant = nil
	verifier(5, 1)
}
