package expeditions

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

func TestParserOrigines(t *testing.T) {
	o, err := ParserOrigines(" 5:63:8 lune ; [5:64:8] ; 5:63:8 lune ;; 2:1:3 L")
	if err != nil || len(o) != 3 {
		t.Fatalf("%v %v", o, err)
	}
	if o[0] != (ogame.Coordinate{Galaxy: 5, System: 63, Position: 8, Type: ogame.MoonType}) ||
		o[1] != (ogame.Coordinate{Galaxy: 5, System: 64, Position: 8, Type: ogame.PlanetType}) ||
		o[2].Type != ogame.MoonType {
		t.Fatalf("%v", o)
	}
	if o, err := ParserOrigines("  "); err != nil || len(o) != 0 {
		t.Fatalf("vide : %v %v", o, err)
	}
	for _, mauvais := range []string{"5:63", "a:b:c", "5:63:0", "5:63:8 étoile", "5:63:8:1", "5:63:8 lune lune"} {
		if _, err := ParserOrigines(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

// Le texte écrit par les cases à cocher de la page (planète et lune d'un même endroit, puis une autre planète).
func TestParserOriginesDesCases(t *testing.T) {
	o, err := ParserOrigines("5:63:8 ; 5:63:8 lune ; 5:64:8")
	if err != nil || len(o) != 3 || o[0].Type != ogame.PlanetType || o[1].Type != ogame.MoonType || o[0].System != 63 || o[1].System != 63 || o[2].System != 64 {
		t.Fatalf("%v %v", o, err)
	}
}

func TestParserFlotte(t *testing.T) {
	cases := map[string]string{
		CleVaisseau(ogame.LargeCargoID):     " 1 200 ",
		CleVaisseau(ogame.LightFighterID):   "0",
		CleVaisseau(ogame.EspionageProbeID): "1",
		CleVaisseau(ogame.PathfinderID):     "",
	}
	f, err := ParserFlotte(func(cle string) string { return cases[cle] })
	if err != nil || f.LargeCargo != 1200 || f.LightFighter != 0 || f.EspionageProbe != 1 || f.Pathfinder != 0 {
		t.Fatalf("%+v %v", f, err)
	}
	if Total(f) != 1201 {
		t.Errorf("total %d", Total(f))
	}
	// Tout vide = 0 partout, sans erreur.
	if f, err := ParserFlotte(func(string) string { return "" }); err != nil || Total(f) != 0 {
		t.Fatalf("vide : %+v %v", f, err)
	}
	for _, mauvais := range []string{"abc", "-1", "+5", "1,5", "1000000000", "2x"} {
		if _, err := ParserFlotte(func(cle string) string {
			if cle == CleVaisseau(ogame.LargeCargoID) {
				return mauvais
			}
			return ""
		}); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

// Une case par vaisseau qui vole, et aucune pour le satellite solaire ni la foreuse.
func TestVaisseauxProposes(t *testing.T) {
	vu := map[ogame.ID]bool{}
	for _, v := range Vaisseaux {
		if !v.ID.IsFlyableShip() || vu[v.ID] {
			t.Errorf("%s : pas un vaisseau qui vole, ou en double", v.Nom)
		}
		vu[v.ID] = true
	}
	for _, sh := range ogame.Ships {
		if sh.GetID().IsFlyableShip() && !vu[sh.GetID()] {
			t.Errorf("%s : vaisseau qui vole sans case", sh.GetName())
		}
	}
}

func ships(kv ...int64) ogame.ShipsInfos {
	var s ogame.ShipsInfos
	for i := 0; i < len(kv); i += 2 {
		s.Set(ogame.ID(kv[i]), kv[i+1])
	}
	return s
}

func TestPossibles(t *testing.T) {
	gt := int64(ogame.LargeCargoID)
	cl := int64(ogame.LightFighterID)
	sonde := int64(ogame.EspionageProbeID)

	// Assez de tout pour toutes les expéditions.
	voulu := ships(gt, 100, sonde, 1)
	if m, why := Possibles(ships(gt, 1000, sonde, 5, cl, 50), voulu, 4); m != 4 || why != "" {
		t.Fatalf("%d %q", m, why)
	}
	// Le vaisseau le plus rare limite le nombre d'expéditions.
	if m, why := Possibles(ships(gt, 1000, sonde, 2), voulu, 4); m != 2 || why != "" {
		t.Fatalf("limité par les sondes : %d %q", m, why)
	}
	if m, why := Possibles(ships(gt, 250, sonde, 9), voulu, 4); m != 2 || why != "" {
		t.Fatalf("limité par les grands transporteurs : %d %q", m, why)
	}
	// Pas assez pour une seule expédition.
	if m, why := Possibles(ships(gt, 99, sonde, 9), voulu, 2); m != 0 || why == "" {
		t.Errorf("manque de grands transporteurs : %d %q", m, why)
	}
	if m, why := Possibles(ships(gt, 500), voulu, 2); m != 0 || why == "" {
		t.Errorf("aucune sonde : %d %q", m, why)
	}
	// Aucune case remplie, ou aucune expédition à envoyer.
	if m, why := Possibles(ships(gt, 10), ships(), 1); m != 0 || why == "" {
		t.Errorf("flotte vide acceptée : %d %q", m, why)
	}
	if m, why := Possibles(ships(gt, 10), ships(gt, 1), 0); m != 0 || why == "" {
		t.Errorf("zéro expédition acceptée : %d %q", m, why)
	}
	// Un type à 0 dans la flotte voulue n'est pas exigé.
	if m, why := Possibles(ships(gt, 10), ships(gt, 5, cl, 0), 3); m != 2 || why != "" {
		t.Errorf("type à 0 : %d %q", m, why)
	}
}

func TestRepartition(t *testing.T) {
	if got := Repartition(7, 3); got[0] != 3 || got[1] != 2 || got[2] != 2 {
		t.Errorf("%v", got)
	}
	if got := Repartition(2, 4); got[0] != 1 || got[1] != 1 || got[2] != 0 || got[3] != 0 {
		t.Errorf("%v", got)
	}
	if Repartition(3, 0) != nil {
		t.Error("sans départ")
	}
}

func TestSystemes(t *testing.T) {
	alea := func(m int) int { return 0 }
	// Sans répartition : tous dans le système du départ.
	for _, s := range Systemes(63, 4, false, 3, 499, true, alea) {
		if s != 63 {
			t.Fatalf("système %d", s)
		}
	}
	// Avec répartition : dans la portée, tous différents quand c'est possible.
	vus := map[int64]bool{}
	for _, s := range Systemes(63, 3, true, 1, 499, true, alea) {
		if s < 62 || s > 64 || vus[s] {
			t.Fatalf("système %d (%v)", s, vus)
		}
		vus[s] = true
	}
	// Portée agrandie quand il y a trop d'expéditions pour elle.
	out := Systemes(63, 7, true, 1, 499, true, alea)
	vus = map[int64]bool{}
	for _, s := range out {
		if s < 60 || s > 66 || vus[s] {
			t.Fatalf("portée non agrandie : %v", out)
		}
		vus[s] = true
	}
	// Autour du bord : le système 1 voisine le dernier (galaxie ronde), pas en galaxie non ronde.
	for _, s := range Systemes(1, 2, true, 1, 499, true, alea) {
		if s != 1 && s != 2 && s != 499 {
			t.Fatalf("ronde : %d", s)
		}
	}
	for _, s := range Systemes(1, 2, true, 1, 499, false, alea) {
		if s != 1 && s != 2 {
			t.Fatalf("non ronde : %d", s)
		}
	}
	// Peu de systèmes possibles : on en réutilise, mais jamais hors de l'univers.
	for _, s := range Systemes(1, 5, true, 1, 2, false, alea) {
		if s < 1 || s > 2 {
			t.Fatalf("hors univers : %d", s)
		}
	}
	if len(Systemes(5, 0, true, 1, 499, true, alea)) != 0 {
		t.Error("zéro expédition")
	}
}
