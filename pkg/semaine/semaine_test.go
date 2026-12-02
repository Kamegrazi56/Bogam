package semaine

import (
	"strings"
	"testing"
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
