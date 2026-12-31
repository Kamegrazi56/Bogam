package reglage

import "testing"

func TestArretQuaiReglage(t *testing.T) {
	r := New(t.TempDir())
	const date = "2026-12-07T10:00"
	for _, d := range []string{"2026-12-07T14:00", "2026-12-32T10:00", date} {
		err := r.Enregistrer(Valeurs{"banque": {"actif": true, "arret_quai": d, "semaine": `{"lun":[{"start":"09:00","end":"11:00"}]}`}})
		if (err == nil) != (d == date) {
			t.Fatalf("%s : %v", d, err)
		}
	}
	if ok, err := r.ArreterBanque("2026-12-07T09:00"); err != nil || ok || !r.Actif("banque") {
		t.Fatal("ancienne consigne appliquée")
	}
}
