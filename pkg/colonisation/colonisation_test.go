package colonisation

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func TestParserOrigine(t *testing.T) {
	c, ok, err := ParserOrigine(" [3:333:15] ")
	if err != nil || !ok || c.Galaxy != 3 || c.System != 333 || c.Position != 15 || c.Type != ogame.PlanetType {
		t.Fatalf("lecture : %+v %v %v", c, ok, err)
	}
	if _, ok, err := ParserOrigine("  "); ok || err != nil {
		t.Fatalf("vide : ok=%v err=%v", ok, err)
	}
	for _, mauvais := range []string{"3:333", "a:b:c", "3:333:0", "1:2:3:4"} {
		if _, _, err := ParserOrigine(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestParserCibles(t *testing.T) {
	z, err := ParserCibles("3:150-350:15:2 ; 1:123:7-9:1\n2:5-5:1-15:3")
	if err != nil || len(z) != 3 {
		t.Fatalf("zones : %+v %v", z, err)
	}
	if z[0] != (Zone{3, 150, 350, 15, 15, 2}) || z[1] != (Zone{1, 123, 123, 7, 9, 1}) || z[2] != (Zone{2, 5, 5, 1, 15, 3}) {
		t.Fatalf("zones lues de travers : %+v", z)
	}
	if z, err := ParserCibles(" ; \n"); err != nil || len(z) != 0 {
		t.Fatalf("vide : %+v %v", z, err)
	}
	for _, mauvais := range []string{"3:150-350:15", "3:350-150:15:2", "3:1:16:2", "3:1:0:2", "3:1:5:0", "x:1:5:1", "3:1:5-:1"} {
		if _, err := ParserCibles(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestZoneContient(t *testing.T) {
	z := Zone{Galaxie: 3, SysDebut: 10, SysFin: 20, PosDebut: 5, PosFin: 8, Max: 1}
	if !z.Contient(ogame.Coordinate{Galaxy: 3, System: 15, Position: 8}) {
		t.Error("devrait contenir")
	}
	for _, c := range []ogame.Coordinate{{Galaxy: 2, System: 15, Position: 6}, {Galaxy: 3, System: 21, Position: 6}, {Galaxy: 3, System: 15, Position: 9}} {
		if z.Contient(c) {
			t.Errorf("%v ne devrait pas être contenu", c)
		}
	}
}

func TestMaxPlanetesEtPositionPermise(t *testing.T) {
	for astro, want := range map[int64]int64{0: 1, 1: 2, 2: 2, 3: 3, 4: 3, 5: 4, 8: 5, 14: 8} {
		if got := MaxPlanetes(astro); got != want {
			t.Errorf("astrophysique %d : %d planètes, %d attendues", astro, got, want)
		}
	}
	cas := []struct {
		pos, astro int64
		ok         bool
	}{{8, 3, false}, {8, 4, true}, {3, 5, false}, {3, 6, true}, {1, 7, false}, {1, 8, true}, {15, 8, true}, {15, 7, false}, {14, 6, true}, {13, 4, true}, {14, 4, false}}
	for _, c := range cas {
		if got := PositionPermise(c.pos, c.astro); got != c.ok {
			t.Errorf("position %d astrophysique %d : %v, %v attendu", c.pos, c.astro, got, c.ok)
		}
	}
}

func TestClesDuCatalogue(t *testing.T) {
	r := reglage.New(t.TempDir())
	for _, s := range reglage.Catalogue() {
		if s.Cle != Section {
			continue
		}
		if !s.Disponible {
			t.Error("section non disponible")
		}
		have := map[string]bool{}
		for _, c := range s.Champs {
			have[c.Cle] = true
		}
		cles := []string{CleOrigine, CleCibles, ClePlanetesLibres, CleSlotsLibres, CleAleatoire, CleCasesMin, CleTempMin, CleTempMax, CleIntervalleMin, CleIntervalleMax}
		for _, k := range cles {
			if !have[k] {
				t.Errorf("clé %q absente du catalogue", k)
			}
		}
		if len(have) != len(cles) {
			t.Errorf("%d champs au catalogue, %d attendus", len(have), len(cles))
		}
		if r.Actif(Section) || r.Texte(Section, CleOrigine) != "" || r.Texte(Section, CleCibles) != "" {
			t.Error("active ou préremplie par défaut")
		}
		if !r.Booleen(Section, CleAleatoire) || r.Entier(Section, CleSlotsLibres) != 1 || r.Entier(Section, CleTempMin) != -130 || r.Entier(Section, CleTempMax) != 260 ||
			r.Entier(Section, CleIntervalleMin) != 30 || r.Entier(Section, CleIntervalleMax) != 60 {
			t.Errorf("valeurs par défaut inattendues : %+v", r.Valeurs()[Section])
		}
		if err := r.Enregistrer(reglage.Valeurs{Section: {"actif": true, "origine": "2:179:3", "cibles": "3:1-9:8:2", "temp_min": float64(-200)}}); err != nil {
			t.Fatal(err)
		}
		if _, err := ParserCibles(r.Texte(Section, CleCibles)); err != nil || r.Entier(Section, CleTempMin) != -200 {
			t.Errorf("valeurs non conservées : %+v", r.Valeurs()[Section])
		}
		return
	}
	t.Fatal("section absente du catalogue")
}
