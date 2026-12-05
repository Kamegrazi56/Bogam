package banque

import (
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func lune(g, s, p int64) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.MoonType}
}

func TestParserLunes(t *testing.T) {
	l, err := ParserLunes("3:190:15 lune ; 3:281:14 lune ; 3:190:15 lune")
	if err != nil || len(l) != 2 || l[0] != lune(3, 190, 15) || l[1] != lune(3, 281, 14) {
		t.Fatalf("lunes = %v, err = %v", l, err)
	}
	if l, err := ParserLunes("  "); err != nil || len(l) != 0 {
		t.Errorf("texte vide : %v %v", l, err)
	}
	for _, mauvais := range []string{"3:190:15", "3:190:15 planète", "3:190 lune", "n'importe quoi", "3:190:15 lune ; 3:5:5"} {
		if _, err := ParserLunes(mauvais); err == nil {
			t.Errorf("%q aurait dû être refusé (une planète n'est jamais acceptée)", mauvais)
		}
	}
}

func TestTypesEtFlotte(t *testing.T) {
	coche := map[string]bool{CleVaisseau(ogame.LargeCargoID): true, CleVaisseau(ogame.DestroyerID): true}
	types := Types(func(cle string) bool { return coche[cle] })
	if len(types) != 2 || types[0] != ogame.LargeCargoID || types[1] != ogame.DestroyerID {
		t.Fatalf("types = %v", types)
	}
	var presents ogame.ShipsInfos
	presents.Set(ogame.LargeCargoID, 5_000_000)
	presents.Set(ogame.DestroyerID, 0)
	presents.Set(ogame.LightFighterID, 7) // type non coché : ne part jamais
	f := Flotte(presents, types)
	if f.ByID(ogame.LargeCargoID) != 5_000_000 || f.ByID(ogame.LightFighterID) != 0 || NombreVaisseaux(f) != 5_000_000 {
		t.Errorf("flotte = %+v", f)
	}
}

func TestChoisirDestination(t *testing.T) {
	a, b, c := lune(1, 1, 1), lune(1, 2, 1), lune(1, 3, 1)
	premier := func(int) int { return 0 }
	dernier := func(n int) int { return n - 1 }
	if d, ok := ChoisirDestination([]ogame.Coordinate{a, b, c}, a, nil, premier); !ok || d != b {
		t.Errorf("sans retour : %v %v", d, ok)
	}
	// Jamais la lune où la flotte est posée ; pas celle d'où elle vient s'il y a le choix.
	if d, _ := ChoisirDestination([]ogame.Coordinate{a, b, c}, a, &b, premier); d != c {
		t.Errorf("devait éviter la lune de départ : %v", d)
	}
	for _, tirage := range []func(int) int{premier, dernier} {
		if d, _ := ChoisirDestination([]ogame.Coordinate{a, b, c}, b, nil, tirage); MemeLune(d, b) {
			t.Error("la destination est la lune où la flotte est posée")
		}
	}
	// Deux lunes seulement : il faut bien repartir d'où l'on vient.
	if d, ok := ChoisirDestination([]ogame.Coordinate{a, b}, a, &b, premier); !ok || d != b {
		t.Errorf("deux lunes : %v %v", d, ok)
	}
	// Une seule lune, ou une lune hors liste : rien.
	if _, ok := ChoisirDestination([]ogame.Coordinate{a}, a, nil, premier); ok {
		t.Error("une seule lune : pas de destination")
	}
}

func TestChoisirVitesse(t *testing.T) {
	zero := func(int) int { return 0 }
	haut := func(n int) int { return n - 1 }
	if ChoisirVitesse(10, 100, zero) != ogame.TenPercent || ChoisirVitesse(10, 100, haut) != ogame.HundredPercent {
		t.Error("bornes 10 % et 100 % non respectées")
	}
	if ChoisirVitesse(40, 60, zero) != ogame.FourtyPercent || ChoisirVitesse(40, 60, haut) != ogame.SixtyPercent {
		t.Error("intervalle 40 à 60 non respecté")
	}
	if ChoisirVitesse(50, 50, haut) != ogame.FiftyPercent {
		t.Error("une seule vitesse")
	}
}

func TestCharge(t *testing.T) {
	res := ogame.Resources{Metal: 600, Crystal: 300, Deuterium: 200}
	// Tout tient : le carburant est pris sur le deutérium de la lune.
	c, ok, _ := Charge(res, 10_000, 50)
	if !ok || c != (ogame.Resources{Metal: 600, Crystal: 300, Deuterium: 150}) {
		t.Errorf("tout tient : %v %v", c, ok)
	}
	// Trop pour la soute : tout est réduit dans la même proportion, carburant compris dans la place.
	c, ok, _ = Charge(res, 550, 50) // place = 500 pour 1050 de ressources
	if !ok || c.Total() > 500 || c.Metal <= c.Crystal || c.Crystal <= 0 {
		t.Errorf("trop plein : %v %v", c, ok)
	}
	// Pas assez de deutérium pour le vol : rien ne part.
	if _, ok, raison := Charge(res, 10_000, 500); ok || raison == "" {
		t.Error("deutérium insuffisant : l'envoi aurait dû être refusé")
	}
	// Aucune place après le carburant : la flotte part seule.
	c, ok, _ = Charge(res, 40, 50)
	if !ok || c.Total() != 0 {
		t.Errorf("sans place : %v %v", c, ok)
	}
}

func TestAttente(t *testing.T) {
	if d := Attente(30, 90, func(n int) int { return n - 1 }); d != 90*time.Second {
		t.Errorf("max : %v", d)
	}
	if d := Attente(30, 90, func(int) int { return 0 }); d != 30*time.Second {
		t.Errorf("min : %v", d)
	}
	if d := Attente(0, 0, func(int) int { return 0 }); d != time.Second {
		t.Errorf("minimum 1 s : %v", d)
	}
}

// Les clés du code et celles du catalogue doivent être les mêmes.
func TestClesConcordentAvecLeCatalogue(t *testing.T) {
	var champs []string
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			for _, c := range s.Champs {
				champs = append(champs, c.Cle)
			}
		}
	}
	if len(champs) == 0 {
		t.Fatal("section banque absente du catalogue")
	}
	dansCatalogue := map[string]bool{}
	for _, c := range champs {
		dansCatalogue[c] = true
	}
	dansTache := map[string]bool{}
	for _, k := range Cles() {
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
