package slots

import (
	"errors"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type limites map[string]int

func (l limites) Entier(_, k string) int { return l[k] }

func TestSlotsPartages(t *testing.T) {
	dir := t.TempDir()
	p := limites{"cargos": 0, "rapatriement": 1}
	vols := []ogame.Fleet{{ID: 1, Mission: ogame.Transport}}
	lire := func() ([]ogame.Fleet, ogame.Slots, error) {
		return vols, ogame.Slots{InUse: int64(len(vols)), Total: 10}, nil
	}
	envoyer := func() (ogame.Fleet, error) {
		f := ogame.Fleet{ID: ogame.FleetID(len(vols) + 1), Mission: ogame.Transport}
		vols = append(vols, f)
		return f, nil
	}
	if err := New(dir, p, "cargos").Envoyer(lire, envoyer); err != nil {
		t.Fatal(err)
	}
	p["cargos"] = 1
	vols[1].ReturnFlight = true
	cargos := New(dir, p, "cargos")
	rapat := New(dir, p, "rapatriement")
	if cargos.Places(8, vols) != 0 || rapat.Places(8, vols) != 1 {
		t.Fatal("mauvaise attribution après redémarrage")
	}
	if err := cargos.Envoyer(lire, envoyer); !errors.Is(err, ogame.ErrAllSlotsInUse) {
		t.Fatal(err)
	}
	if err := rapat.Envoyer(lire, envoyer); err != nil {
		t.Fatal(err)
	}
	if len(vols) != 3 {
		t.Fatal(vols)
	}
	vols = vols[2:]
	if cargos.Places(5, vols) != 1 || rapat.Places(5, vols) != 0 {
		t.Fatal("place non libérée")
	}
}
func TestSlotsLectureIncomplete(t *testing.T) {
	s := New(t.TempDir(), limites{"defense": 1}, "defense")
	err := s.Envoyer(func() ([]ogame.Fleet, ogame.Slots, error) { return nil, ogame.Slots{InUse: 1, Total: 10}, nil }, func() (ogame.Fleet, error) { t.Fatal("départ imprévu"); return ogame.Fleet{}, nil })
	if err == nil {
		t.Fatal("liste incomplète acceptée")
	}
}
func TestSlotsDisponibles(t *testing.T) {
	for _, c := range []struct {
		libres       int64
		max, occupes int
		attendu      int64
	}{{3, 0, 9, 3}, {3, 8, 2, 3}, {3, 3, 2, 1}, {3, 1, 2, 0}, {-1, 4, 0, 0}} {
		if n := Disponibles(c.libres, c.max, c.occupes); n != c.attendu {
			t.Errorf("%+v => %d", c, n)
		}
	}
}

func TestSlotsEscale(t *testing.T) {
	s := New(t.TempDir(), limites{"construire": 1}, "construire")
	// Deux places libres, dont une à garder pour le départ de la banque.
	if s.Places(2-1, nil) != 1 || s.Places(1-1, nil) != 0 {
		t.Fatal("réserve et plafond cumulés à tort")
	}
}
