package cargos

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func TestParserCible(t *testing.T) {
	c, ok, err := ParserCible(" [3:190:15] ", true)
	if err != nil || !ok || c.Galaxy != 3 || c.System != 190 || c.Position != 15 || c.Type != ogame.MoonType {
		t.Fatalf("lune : %+v %v %v", c, ok, err)
	}
	c, ok, err = ParserCible("3:190:15", false)
	if err != nil || !ok || c.Type != ogame.PlanetType {
		t.Fatalf("planète : %+v %v %v", c, ok, err)
	}
	if _, ok, err := ParserCible("  ", false); ok || err != nil {
		t.Fatalf("vide : ok=%v err=%v", ok, err)
	}
	for _, mauvais := range []string{"3:190", "a:b:c", "3:190:0", "3:190:17", "1:2:3:4"} {
		if _, _, err := ParserCible(mauvais, false); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestACons(t *testing.T) {
	// garder, deja, capacite, ressources, capUnitaire, limiter, parPassage, abordable
	cas := []struct {
		nom                          string
		garder, deja, cap, res, unit int64
		limiter                      bool
		passage, abordable           int64
		attendu                      int64
	}{
		{"rien à garder", 0, 0, 0, 1000, 100, true, 50, 99, 0},
		{"capacité suffisante, limiter", 50, 0, 2000, 1000, 100, true, 50, 99, 0},
		{"capacité manquante : arrondi vers le haut", 50, 0, 100, 1050, 100, true, 50, 99, 10},
		{"limité par le nombre à avoir", 5, 3, 0, 100000, 100, true, 50, 99, 2},
		{"limité par le passage", 100, 0, 0, 100000, 100, true, 7, 99, 7},
		{"limité par les ressources", 100, 0, 0, 100000, 100, true, 50, 4, 4},
		{"sans limiter : remplit", 10, 4, 99999999, 10, 100, false, 50, 99, 6},
		{"déjà assez de cargos", 10, 10, 0, 100000, 100, false, 50, 99, 0},
		{"plus que voulu", 10, 12, 0, 100000, 100, true, 50, 99, 0},
		{"capacité inconnue", 10, 0, 0, 100000, 0, true, 50, 99, 0},
	}
	for _, c := range cas {
		if got := ACons(c.garder, c.deja, c.cap, c.res, c.unit, c.limiter, c.passage, c.abordable); got != c.attendu {
			t.Errorf("%s : %d au lieu de %d", c.nom, got, c.attendu)
		}
	}
}

func sansCarburant(int64) int64 { return 0 }

func TestPlanSimple(t *testing.T) {
	res := ogame.Resources{Metal: 600, Crystal: 300, Deuterium: 100}
	ch, ok, why := Plan(res, 0, 500, 100, 100, sansCarburant)
	if !ok || ch.Cargos != 10 || ch.Ressources != res {
		t.Fatalf("%+v %v %q", ch, ok, why)
	}
}

func TestPlanSousLeMinimumEtSansCargo(t *testing.T) {
	res := ogame.Resources{Metal: 400}
	if _, ok, _ := Plan(res, 0, 500, 10, 100, sansCarburant); ok {
		t.Error("sous le minimum accepté")
	}
	if _, ok, _ := Plan(ogame.Resources{Metal: 900}, 0, 500, 0, 100, sansCarburant); ok {
		t.Error("sans cargo accepté")
	}
	if _, ok, _ := Plan(ogame.Resources{}, 0, 0, 10, 100, sansCarburant); ok {
		t.Error("planète vide acceptée")
	}
	// Le deutérium à laisser compte dans le minimum.
	if _, ok, _ := Plan(ogame.Resources{Metal: 100, Deuterium: 1000}, 900, 500, 10, 100, sansCarburant); ok {
		t.Error("deutérium laissé compté dans le minimum")
	}
}

func TestPlanLaisseLeDeuterium(t *testing.T) {
	res := ogame.Resources{Metal: 1000, Deuterium: 5000}
	ch, ok, _ := Plan(res, 2000, 0, 100, 100, sansCarburant)
	if !ok || ch.Ressources.Deuterium != 3000 || ch.Ressources.Metal != 1000 || ch.Cargos != 40 {
		t.Fatalf("%+v %v", ch, ok)
	}
}

func TestPlanPeuDeCargosReduitLaCharge(t *testing.T) {
	res := ogame.Resources{Metal: 1000, Crystal: 1000}
	ch, ok, _ := Plan(res, 0, 0, 5, 100, sansCarburant)
	if !ok || ch.Cargos != 5 || ch.Ressources.Total() > 500 || ch.Ressources.Total() < 499 {
		t.Fatalf("%+v %v", ch, ok)
	}
	if ch.Ressources.Metal != ch.Ressources.Crystal {
		t.Errorf("réduction non proportionnelle : %+v", ch.Ressources)
	}
}

func TestPlanReserveLeCarburant(t *testing.T) {
	// 1000 de métal, 200 de deutérium ; le vol coûte 100 par cargo, 10 % de la soute d'un cargo (capacité 1000).
	carb := func(n int64) int64 { return 100 * n }
	res := ogame.Resources{Metal: 1000, Deuterium: 200}
	ch, ok, why := Plan(res, 0, 0, 10, 1000, carb)
	if !ok {
		t.Fatal(why)
	}
	// 1200 + carburant doit tenir : 2 cargos (2000) pour 1200+200=1400, carburant 200.
	if ch.Cargos != 2 || ch.Carburant != 200 {
		t.Fatalf("%+v", ch)
	}
	if ch.Ressources.Deuterium != 0 {
		t.Errorf("le deutérium du carburant est chargé : %+v", ch.Ressources)
	}
	if ch.Ressources.Total()+ch.Carburant > ch.Cargos*1000 {
		t.Errorf("la soute déborde : %+v", ch)
	}
}

func TestPlanSansAssezDeDeuteriumPourLeVol(t *testing.T) {
	carb := func(n int64) int64 { return 500 }
	if _, ok, _ := Plan(ogame.Resources{Metal: 5000, Deuterium: 100}, 0, 0, 10, 1000, carb); ok {
		t.Error("vol sans carburant accepté")
	}
}

// Les clés de la tâche doivent être celles du catalogue de l'onglet Réglage, ni plus ni moins.
func TestClesConcordentAvecLeCatalogue(t *testing.T) {
	var champs []reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			if !s.Disponible {
				t.Error("la section cargos devrait être disponible")
			}
			champs = s.Champs
		}
	}
	if len(champs) == 0 {
		t.Fatal("section cargos absente du catalogue")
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
