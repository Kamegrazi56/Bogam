package banque

import (
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/semaine"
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

func TestArriveeAutorisee(t *testing.T) {
	sem, _ := semaine.Lire(`{"lun":[{"start":"12:00","end":"13:00"}]}`)
	lundi := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		h, m int
		ok   bool
	}{{11, 59, false}, {12, 0, true}, {12, 58, true}, {12, 59, false}, {13, 0, false}} {
		if got := ArriveeAutorisee(sem, lundi(c.h, c.m)); got != c.ok {
			t.Errorf("%02d:%02d : %v, attendu %v", c.h, c.m, got, c.ok)
		}
	}
}

func options(durees ...time.Duration) []Option {
	var out []Option
	for i, d := range durees {
		out = append(out, Option{Destination: lune(1, int64(i+1), 1), Vitesse: ogame.Speed(i + 1), Duree: d})
	}
	return out
}

func TestChoisirVol(t *testing.T) {
	sem, _ := semaine.Lire(`{"lun":[{"start":"12:00","end":"14:00"}]}`)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	premier := func(int) int { return 0 }
	dernier := func(n int) int { return n - 1 }
	// Durées 1 h (arrivée 11 h : non), 2 h (12 h : oui), 3 h (13 h : oui), 5 h (15 h : non).
	opts := options(time.Hour, 2*time.Hour, 3*time.Hour, 5*time.Hour)
	if o, ok := ChoisirVol(opts, now, sem, nil, premier); !ok || o.Duree != 2*time.Hour {
		t.Errorf("premier : %+v %v", o, ok)
	}
	if o, ok := ChoisirVol(opts, now, sem, nil, dernier); !ok || o.Duree != 3*time.Hour {
		t.Errorf("dernier : %+v %v", o, ok)
	}
	// Pas la lune d'où l'on vient quand il y a le choix ; sinon elle reste possible.
	venue := opts[1].Destination
	if o, _ := ChoisirVol(opts, now, sem, &venue, premier); o.Duree != 3*time.Hour {
		t.Errorf("devait éviter la lune d'origine : %+v", o)
	}
	seule := options(time.Hour, 2*time.Hour)
	venue = seule[1].Destination
	if o, ok := ChoisirVol(seule, now, sem, &venue, premier); !ok || o.Duree != 2*time.Hour {
		t.Errorf("seul choix : %+v %v", o, ok)
	}
	// Rien n'arrive dans la plage.
	if _, ok := ChoisirVol(options(time.Hour, 5*time.Hour), now, sem, nil, premier); ok {
		t.Error("aucune option ne convient")
	}
	if _, ok := ChoisirVol(nil, now, sem, nil, premier); ok {
		t.Error("aucune option")
	}
}

func TestProchainDepart(t *testing.T) {
	sem, _ := semaine.Lire(`{"lun":[{"start":"18:00","end":"20:00"}],"mar":[{"start":"06:00","end":"07:00"}]}`)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	// 2 h : arrivée possible à 18 h, départ à 16 h. 12 h : arrivée à 22 h, hors plage, le mardi à 06 h : départ à 18 h.
	d, o, a, ok := ProchainDepart(options(12*time.Hour, 2*time.Hour), now, sem)
	if !ok || o.Duree != 2*time.Hour || !d.Equal(now.Add(6*time.Hour)) || !a.Equal(now.Add(8*time.Hour)) {
		t.Errorf("départ %v, option %+v, arrivée %v, ok %v", d, o, a, ok)
	}
	// Une durée qui tombe déjà dans la plage : départ tout de suite.
	d, _, _, ok = ProchainDepart(options(9*time.Hour), now, sem)
	if !ok || !d.Equal(now) {
		t.Errorf("départ %v", d)
	}
	// Planning vide.
	if _, _, _, ok := ProchainDepart(options(time.Hour), now, semaine.Semaine{}); ok {
		t.Error("planning vide : aucun créneau")
	}
}

func TestVitesses(t *testing.T) {
	v := Vitesses()
	if len(v) != 10 || v[0] != ogame.TenPercent || v[9] != ogame.HundredPercent {
		t.Errorf("vitesses = %v", v)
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
	// Grands stocks en milliards : la réduction proportionnelle ne doit pas déborder en int64.
	gros := ogame.Resources{Metal: 10_000_000_000, Crystal: 5_000_000_000, Deuterium: 3_100_000_000}
	c, ok, _ = Charge(gros, 6_100_000_000, 100_000_000) // place = 6G pour 18G -> un tiers chacun
	if !ok || c.Metal != 3_333_333_333 || c.Crystal != 1_666_666_666 || c.Deuterium != 1_000_000_000 {
		t.Errorf("grands stocks : %+v %v", c, ok)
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
