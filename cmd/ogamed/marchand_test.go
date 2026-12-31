package main

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

type marchandSimule struct {
	date                time.Time
	compte              string
	prix                int64
	lectures, paiements int
	erreur              error
	avant               func()
}

func (j *marchandSimule) AccountKey() string             { return j.compte }
func (j *marchandSimule) ServerTime() (time.Time, error) { j.lectures++; return j.date, nil }
func (j *marchandSimule) BuyOfferIf(autoriser func(int64) error) error {
	if j.avant != nil {
		j.avant()
	}
	if err := autoriser(j.prix); err != nil {
		return err
	}
	j.paiements++
	return j.erreur
}

func TestMarchandQuotidien(t *testing.T) {
	dir := t.TempDir()
	j := &marchandSimule{date: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC), compte: "univers/1", prix: 500}
	repos := false
	m := tacheMarchand{reglage.New(dir), dir, func() bool { return repos }, func() jeuMarchand { return j }}
	verifier := func(achats int, echec bool) {
		t.Helper()
		_, err := m.passage(new(passage.Suivi))
		if (err != nil) != echec || j.paiements != achats {
			t.Fatalf("%d achats, erreur %v", j.paiements, err)
		}
	}
	verifier(0, false)
	if err := m.reglages.Enregistrer(reglage.Valeurs{sectionMarchand: {"actif": true, "prix_max": float64(500)}}); err != nil {
		t.Fatal(err)
	}
	repos = true
	verifier(0, false)
	if j.lectures != 0 {
		t.Fatal("accès au jeu pendant le repos ou sans activation")
	}
	repos = false
	j.prix = 501
	verifier(0, true)
	j.prix = 500
	j.avant = func() { repos = true }
	verifier(0, true)
	j.avant = nil
	repos = false
	j.erreur = errors.New("récupération non confirmée")
	verifier(1, true)
	m.reglages = reglage.New(dir)
	if _, err := m.reglages.Charger(); err != nil {
		t.Fatal(err)
	}
	j.erreur = nil
	verifier(1, false)
	j.date = j.date.AddDate(0, 0, 1)
	verifier(2, false)
	verifier(2, false)
	j.compte = "univers/2"
	verifier(3, false)
	j.compte = "univers/1"
	verifier(3, false)
	j.date = j.date.AddDate(0, 0, 1)
	m.dossier = dir + "/reglage.json"
	verifier(3, true)
}

func TestHorairesMarchand(t *testing.T) {
	dir := t.TempDir()
	r := reglage.New(dir)
	if err := r.Enregistrer(reglage.Valeurs{sectionMarchand: {"actif": true}}); err != nil {
		t.Fatal(err)
	}
	fin := make(chan struct{})
	j := &marchandSimule{
		date:   time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
		compte: "univers/1", prix: 500, avant: func() { close(fin) },
	}
	m := tacheMarchand{r, dir, func() bool { return false }, func() jeuMarchand { return j }}
	var suivi passage.Suivi
	debut := time.Now()
	m.lancer(fin, nil, &suivi)
	h := suivi.Horaires()
	// À 10 h serveur, il reste 14 h 01 avant l'offre du lendemain.
	delai := 14*time.Hour + time.Minute
	if h.EnCours || h.Dernier == nil || h.Prochain == nil || h.Dernier.Before(debut) ||
		h.Prochain.Before(debut.Add(delai)) || h.Prochain.After(time.Now().Add(delai)) {
		t.Fatalf("horaires du marchand : %+v", h)
	}
}

type offreSansRessources struct{ *marchandSimule }

func (j *offreSansRessources) BuyOfferIf(func(int64) error) error {
	return &wrapper.OffreNonFinancable{Prix: j.prix}
}

func TestDepensesMarchand(t *testing.T) {
	dir := t.TempDir()
	j := &offreSansRessources{&marchandSimule{date: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC), compte: "test"}}
	m := tacheMarchand{reglage.New(dir), dir, func() bool { return false }, func() jeuMarchand { return j }}
	if err := m.reglages.Enregistrer(reglage.Valeurs{sectionMarchand: {"actif": true, "prix_max": 500}}); err != nil {
		t.Fatal(err)
	}
	var s passage.Suivi
	for _, prix := range []int64{500, 501} {
		j.prix = prix
		m.passage(&s)
		s.Fin(nil)
		if a, i := s.BilanDepenses(); a != (prix == 500) || i {
			t.Fatal(prix, a, i)
		}
	}
}
