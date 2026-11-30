package farm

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
	for _, mauvais := range []string{"3:333", "a:b:c", "3:333:0", "3:333:16", "1:2:3:4"} {
		if _, _, err := ParserOrigine(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestParserPortee(t *testing.T) {
	p, err := ParserPortee("2:360-420 ; 3:100\n1:5-5")
	if err != nil || len(p) != 3 {
		t.Fatalf("plages : %+v %v", p, err)
	}
	if p[0] != (Plage{2, 360, 420}) || p[1] != (Plage{3, 100, 100}) || p[2] != (Plage{1, 5, 5}) {
		t.Fatalf("plages lues de travers : %+v", p)
	}
	if p, err := ParserPortee(" ; \n"); err != nil || len(p) != 0 {
		t.Fatalf("vide : %+v %v", p, err)
	}
	for _, mauvais := range []string{"2", "2:420-360", "2:0-5", "x:1-5", "2:1-", "2:1:5", "0:1-5"} {
		if _, err := ParserPortee(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestParserExclusions(t *testing.T) {
	e, err := ParserExclusions("3:3, 4:10:5 ; [5:6:7]")
	if err != nil {
		t.Fatal(err)
	}
	if !e.Systeme(3, 3) || e.Systeme(4, 10) {
		t.Error("systèmes exclus de travers")
	}
	if !e.Planete(co(3, 3, 9)) {
		t.Error("une planète d'un système exclu doit l'être aussi")
	}
	if !e.Planete(co(4, 10, 5)) || e.Planete(co(4, 10, 6)) || !e.Planete(co(5, 6, 7)) {
		t.Error("planètes exclues de travers")
	}
	if e, err := ParserExclusions(""); err != nil || e.Planete(co(1, 1, 1)) {
		t.Errorf("vide : %v", err)
	}
	for _, mauvais := range []string{"3", "3:3:16", "a:b", "1:2:3:4", "0:1"} {
		if _, err := ParserExclusions(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

// Les clés de la tâche doivent être celles du catalogue de l'onglet Réglage, ni plus ni moins.
func TestClesConcordentAvecLeCatalogue(t *testing.T) {
	var champs []reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			if !s.Disponible {
				t.Error("la section farm devrait être disponible")
			}
			champs = s.Champs
		}
	}
	if len(champs) == 0 {
		t.Fatal("section farm absente du catalogue")
	}
	dansCatalogue := map[string]bool{}
	for _, c := range champs {
		dansCatalogue[c.Cle] = true
	}
	dansTache := map[string]bool{}
	for _, k := range Cles {
		dansTache[k] = true
		if !dansCatalogue[k] {
			t.Errorf("clé %q absente du catalogue", k)
		}
	}
	for k := range dansCatalogue {
		if !dansTache[k] {
			t.Errorf("clé %q du catalogue inconnue de la tâche", k)
		}
	}
}
