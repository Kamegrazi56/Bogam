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

func TestParserVaisseau(t *testing.T) {
	for nom, id := range map[string]ogame.ID{
		"Grand transporteur": ogame.LargeCargoID, "grand transporteur": ogame.LargeCargoID, "LargeCargo": ogame.LargeCargoID,
		"Chasseur léger": ogame.LightFighterID, "Éclaireur": ogame.PathfinderID, "Faucheur": ogame.ReaperID,
	} {
		got, ok, err := ParserVaisseau(nom)
		if err != nil || !ok || got != id {
			t.Errorf("%q : %v %v %v", nom, got, ok, err)
		}
	}
	if _, ok, err := ParserVaisseau(""); ok || err != nil {
		t.Error("vide doit donner aucun, sans erreur")
	}
	for _, mauvais := range []string{"Banane", "Satellite solaire", "Solar Satellite", "Foreuse", "Lanceur de missiles"} {
		if _, _, err := ParserVaisseau(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestPlafondEtNombreIdeal(t *testing.T) {
	// Barème de TBot : 6 niveaux de points, doublé hors Explorateur.
	if got := PlafondButin(5000, 1, false, 0); got != 80000 {
		t.Errorf("petit univers : %d", got)
	}
	if got := PlafondButin(60259362, 6, false, 0); got != 7200000 {
		t.Errorf("60 M de points : %d", got)
	}
	if got := PlafondButin(200000000, 6, false, 0); got != 10000000 {
		t.Errorf("plafond : %d", got)
	}
	if got := PlafondButin(60259362, 6, true, 0); got != 3600000*6*3 {
		t.Errorf("explorateur : %d", got)
	}
	if got := PlafondButin(60259362, 6, false, 0.05); got != 7560000 {
		t.Errorf("bonus 5 %% : %d", got)
	}
	if NombreIdeal(7200000, 25000) != 288 || NombreIdeal(7200001, 25000) != 289 || NombreIdeal(10, 0) != 0 {
		t.Error("nombre idéal")
	}
}

func ships(kv ...int64) ogame.ShipsInfos {
	var s ogame.ShipsInfos
	for i := 0; i < len(kv); i += 2 {
		s.Set(ogame.ID(kv[i]), kv[i+1])
	}
	return s
}

func TestFlotte(t *testing.T) {
	gt := int64(ogame.LargeCargoID)
	cl := int64(ogame.LightFighterID)
	sonde := int64(ogame.EspionageProbeID)
	faucheur := int64(ogame.ReaperID)
	eclaireur := int64(ogame.PathfinderID)

	// Assez de tout : le nombre voulu, plus sonde, un militaire et un éclaireur.
	f, why := Flotte(ships(gt, 1000, sonde, 5, faucheur, 5, eclaireur, 5), Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1}, 288, 2)
	if why != "" || f.LargeCargo != 288 || f.EspionageProbe != 1 || f.Reaper != 1 || f.Pathfinder != 1 {
		t.Fatalf("%+v %q", f, why)
	}
	// Pas assez pour le voulu : on partage ce qu'on a (arrondi vers le bas).
	f, why = Flotte(ships(gt, 501), Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1}, 288, 2)
	if why != "" || f.LargeCargo != 250 || f.EspionageProbe != 0 || f.Reaper != 0 {
		t.Fatalf("%+v %q", f, why)
	}
	// Minimum non atteint.
	if _, why = Flotte(ships(gt, 100), Compo{Principal: ogame.LargeCargoID, PrincipalMin: 60}, 288, 2); why == "" {
		t.Error("minimum principal ignoré")
	}
	// Aucun vaisseau principal.
	if _, why = Flotte(ships(cl, 10), Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1}, 288, 1); why == "" {
		t.Error("principal absent accepté")
	}
	if _, why = Flotte(ships(gt, 10), Compo{}, 288, 1); why == "" {
		t.Error("sans principal accepté")
	}
	// Secondaire : au plus ratio × principal, partagé entre les expéditions, minimum respecté.
	c := Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1, Secondaire: ogame.LightFighterID, Ratio: 2}
	f, why = Flotte(ships(gt, 1000, cl, 5000), c, 100, 2)
	if why != "" || f.LargeCargo != 100 || f.LightFighter != 200 {
		t.Fatalf("ratio : %+v %q", f, why)
	}
	f, why = Flotte(ships(gt, 1000, cl, 30), c, 100, 2)
	if why != "" || f.LightFighter != 15 {
		t.Fatalf("partage : %+v %q", f, why)
	}
	c.SecondaireMin = 20
	if _, why = Flotte(ships(gt, 1000, cl, 30), c, 100, 2); why == "" {
		t.Error("minimum secondaire ignoré")
	}
	// Le principal et le secondaire ne sont jamais ajoutés en supplément (militaire, éclaireur, sonde).
	f, why = Flotte(ships(gt, 100, cl, 100, eclaireur, 100), Compo{Principal: ogame.PathfinderID, Secondaire: ogame.LightFighterID, PrincipalMin: 1, Ratio: 1}, 10, 1)
	if why != "" || f.Pathfinder != 10 || f.LightFighter != 10 || f.LargeCargo != 0 {
		t.Fatalf("supplément : %+v %q", f, why)
	}
	// Une sonde seulement s'il y en a au moins une par expédition.
	f, _ = Flotte(ships(gt, 100, sonde, 1), Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1}, 10, 2)
	if f.EspionageProbe != 0 {
		t.Errorf("sonde partagée : %+v", f)
	}
	// Jamais plus que ce qu'on a, quoi qu'il arrive.
	for n := int64(1); n <= 6; n++ {
		dispo := ships(gt, 37, cl, 11, sonde, 3, faucheur, 4, eclaireur, 2)
		f, why := Flotte(dispo, Compo{Principal: ogame.LargeCargoID, PrincipalMin: 1, Secondaire: ogame.LightFighterID, Ratio: 3}, 50, n)
		if why != "" {
			continue
		}
		for _, s := range ogame.Ships {
			if f.ByID(s.GetID())*n > dispo.ByID(s.GetID()) {
				t.Fatalf("n=%d : %v en trop (%+v pour %+v)", n, s.GetID(), f, dispo)
			}
		}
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
