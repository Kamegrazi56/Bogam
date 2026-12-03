package semaine

import (
	"strings"
	"testing"
	"time"
)

func TestLire(t *testing.T) {
	s, err := Lire(`{"lun":[{"start":"08:00","end":"12:30"},{"start":"22:00","end":"02:00"}],"dim":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s[0]) != 2 || s[0][0] != (Tranche{480, 750}) || s[0][1] != (Tranche{1320, 120}) || len(s[6]) != 0 {
		t.Errorf("lecture inattendue : %+v", s)
	}
	if s.Vide() {
		t.Error("lundi a des plages")
	}
	if v, err := Lire(""); err != nil || !v.Vide() {
		t.Errorf("texte vide = semaine vide : %v %v", v, err)
	}
}

func TestLireRefus(t *testing.T) {
	onze := strings.Repeat(`{"start":"01:00","end":"02:00"},`, 10) + `{"start":"03:00","end":"04:00"}`
	for _, c := range []string{
		`pas du json`,
		`{"xxx":[]}`,
		`{"lun":[{"start":"8h","end":"12:00"}]}`,
		`{"lun":[{"start":"24:00","end":"12:00"}]}`,
		`{"lun":[{"start":"07:00","end":"07:00"}]}`,
		`{"mar":[` + onze + `]}`,
	} {
		if _, err := Lire(c); err == nil {
			t.Errorf("%q devrait être refusé", c)
		}
	}
}

func TestContientEtProchainDebut(t *testing.T) {
	s, err := Lire(`{"lun":[{"start":"08:00","end":"12:30"}],"sam":[{"start":"22:00","end":"02:00"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	// 2026-11-30 est un lundi.
	h := func(j, hh, mm int) time.Time { return time.Date(2026, 11, j, hh, mm, 0, 0, time.UTC) }
	cas := []struct {
		t    time.Time
		want bool
		nom  string
	}{
		{h(30, 7, 59), false, "lundi juste avant"},
		{h(30, 8, 0), true, "lundi début compris"},
		{h(30, 12, 29), true, "lundi dernière minute"},
		{h(30, 12, 30), false, "lundi fin exclue"},
		{h(28, 21, 59), false, "samedi avant 22 h"},
		{h(28, 22, 0), true, "samedi 22 h"},
		{h(28, 23, 59), true, "samedi 23 h 59"},
		{h(29, 0, 0), true, "dimanche minuit : fin de la plage de samedi"},
		{h(29, 1, 59), true, "dimanche 1 h 59"},
		{h(29, 2, 0), false, "dimanche 2 h : fin exclue"},
		{h(25, 10, 0), false, "mercredi sans plage"},
	}
	for _, c := range cas {
		if got := s.Contient(c.t); got != c.want {
			t.Errorf("%s : %v, %v attendu", c.nom, got, c.want)
		}
	}
	if next, ok := s.ProchainDebut(h(30, 13, 0)); !ok || !next.Equal(time.Date(2026, 12, 5, 22, 0, 0, 0, time.UTC)) {
		t.Errorf("prochain début inattendu : %v %v", next, ok)
	}
	if _, ok := (Semaine{}).ProchainDebut(h(30, 13, 0)); ok {
		t.Error("semaine vide : pas de prochain début")
	}
}

func TestHorsDe(t *testing.T) {
	// Sommeil réglé comme par défaut : 07:05 -> 23:15 (la grille arrondit au quart d'heure : 07:00 -> 23:15).
	som, _ := Lire(`{"lun":[{"start":"07:05","end":"23:15"}],"mar":[{"start":"22:00","end":"02:00"}]}`)
	cas := []struct {
		nom, exp string
		hors     bool
		jour, mn int
	}{
		{"dans la plage", `{"lun":[{"start":"08:00","end":"10:00"}]}`, false, 0, 0},
		{"toute la plage arrondie", `{"lun":[{"start":"07:00","end":"23:15"}]}`, false, 0, 0},
		{"avant l'éveil", `{"lun":[{"start":"06:00","end":"08:00"}]}`, true, 0, 6 * 60},
		{"après l'éveil", `{"lun":[{"start":"23:00","end":"23:30"}]}`, true, 0, 23*60 + 15},
		{"jour sans éveil", `{"mer":[{"start":"08:00","end":"09:00"}]}`, true, 2, 8 * 60},
		{"plage après minuit", `{"mar":[{"start":"23:00","end":"01:00"}]}`, false, 0, 0},
		{"fin de plage après minuit", `{"mer":[{"start":"00:00","end":"02:00"}]}`, false, 0, 0},
		{"dépasse la fin après minuit", `{"mer":[{"start":"01:00","end":"03:00"}]}`, true, 2, 2 * 60},
		{"semaine vide", ``, false, 0, 0},
	}
	for _, c := range cas {
		exp, err := Lire(c.exp)
		if err != nil {
			t.Fatalf("%s : %v", c.nom, err)
		}
		j, m, hors := exp.HorsDe(som)
		if hors != c.hors || (hors && (j != c.jour || m != c.mn)) {
			t.Errorf("%s : hors=%v jour=%d minute=%d, attendu hors=%v jour=%d minute=%d", c.nom, hors, j, m, c.hors, c.jour, c.mn)
		}
	}
}
