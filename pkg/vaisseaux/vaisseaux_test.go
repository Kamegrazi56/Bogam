package vaisseaux

import (
	"reflect"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func textes(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestParserCiblesCaseVideJamaisTouchee(t *testing.T) {
	c, err := ParserCibles(textes(map[string]string{"cible_203": "5 000", "cible_210": "0", "cible_219": " ", "cible_218": "10"}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[ogame.ID]int64{203: 5000, 210: 0, 218: 10}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("%v au lieu de %v", c, want)
	}
}

func TestParserCiblesRefuseLesMauvaisesValeurs(t *testing.T) {
	for _, mauvais := range []string{"abc", "-1", "1,5", "+3", "1000000000", "10x", "0x10"} {
		if _, err := ParserCibles(textes(map[string]string{"cible_203": mauvais})); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestParserParPlanete(t *testing.T) {
	p, err := ParserParPlanete(`{"3:333:15":{"203":"5 000","210":0,"219":""},"2:100:4":{}, "[1:1:1]":{"204":12}}`)
	if err != nil || len(p) != 3 {
		t.Fatalf("%v %v", p, err)
	}
	a := p[[3]int64{3, 333, 15}]
	if len(a) != 2 || a[203] != 5000 || a[210] != 0 {
		t.Errorf("%v", a)
	}
	if v, ok := p[[3]int64{2, 100, 4}]; !ok || len(v) != 0 {
		t.Errorf("planète sans case : %v %v", v, ok)
	}
	if p[[3]int64{1, 1, 1}][204] != 12 {
		t.Error("nombre non lu")
	}
	if p, err := ParserParPlanete("  "); err != nil || len(p) != 0 {
		t.Errorf("texte vide : %v %v", p, err)
	}
}

func TestParserParPlaneteRefuseLesMauvaisesValeurs(t *testing.T) {
	for _, mauvais := range []string{
		`pas du json`, `[]`, `{"3:333":{}}`, `{"3:333:17":{}}`, `{"a:b:c":{}}`, `{"0:1:1":{}}`,
		`{"1:1:1":{"999":"1"}}`, `{"1:1:1":{"203":"abc"}}`, `{"1:1:1":{"203":"-1"}}`, `{"1:1:1":{"203":1.5}}`,
		`{"1:1:1":{"203":1000000000}}`, `{"1:1:1":{"203":true}}`, `{"1:1:1":"x"}`,
	} {
		if _, err := ParserParPlanete(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestFlottesEnVol(t *testing.T) {
	p1 := ogame.Coordinate{Galaxy: 1, System: 1, Position: 1, Type: ogame.PlanetType}
	p2 := ogame.Coordinate{Galaxy: 1, System: 2, Position: 2, Type: ogame.PlanetType}
	p3 := ogame.Coordinate{Galaxy: 1, System: 3, Position: 3, Type: ogame.PlanetType}
	m1 := ogame.Coordinate{Galaxy: 1, System: 1, Position: 1, Type: ogame.MoonType}
	m2 := ogame.Coordinate{Galaxy: 1, System: 2, Position: 2, Type: ogame.MoonType}
	exp := ogame.Coordinate{Galaxy: 1, System: 1, Position: 16, Type: ogame.PlanetType}

	flottes := []ogame.Fleet{
		// Expédition aller depuis p1 -> comptée pour p1.
		{Mission: ogame.Expedition, ReturnFlight: false, Origin: p1, Destination: exp, Ships: ogame.ShipsInfos{LargeCargo: 5000, Pathfinder: 1}},
		// Transport retour vers p1 -> compté pour p1.
		{Mission: ogame.Transport, ReturnFlight: true, Origin: p1, Destination: p2, Ships: ogame.ShipsInfos{LargeCargo: 400}},
		// Stationner aller de p2 vers p1 -> compté pour p1 (destination), PAS pour p2 !
		{Mission: ogame.Park, ReturnFlight: false, Origin: p2, Destination: p1, Ships: ogame.ShipsInfos{LargeCargo: 100, Reaper: 2}},
		// Stationner rappelé de p3 vers p2 -> compté pour p3 (origine) !
		{Mission: ogame.Park, ReturnFlight: true, Origin: p3, Destination: p2, Ships: ogame.ShipsInfos{SmallCargo: 50}},
		// Banque lune -> lune (aller et retour) : jamais comptée pour une planète.
		{Mission: ogame.Park, ReturnFlight: false, Origin: m1, Destination: m2, Ships: ogame.ShipsInfos{LargeCargo: 99999}},
		{Mission: ogame.Park, ReturnFlight: true, Origin: m2, Destination: m1, Ships: ogame.ShipsInfos{LargeCargo: 88888}},
		// Stationner planète -> lune : quitte définitivement la planète p2, ne compte plus pour p2.
		{Mission: ogame.Park, ReturnFlight: false, Origin: p2, Destination: m2, Ships: ogame.ShipsInfos{EspionageProbe: 77}},
		// Stationner lune -> planète : arrive définitivement sur p3, compte pour p3.
		{Mission: ogame.Park, ReturnFlight: false, Origin: m1, Destination: p3, Ships: ogame.ShipsInfos{EspionageProbe: 15}},
	}

	got := FlottesEnVol(flottes)

	c1 := got[[3]int64{1, 1, 1}]
	if c1.LargeCargo != 5500 || c1.Pathfinder != 1 || c1.Reaper != 2 {
		t.Errorf("p1 : %+v", c1)
	}
	c2 := got[[3]int64{1, 2, 2}]
	if c2.CountShips() != 0 {
		t.Errorf("p2 devrait être à 0 : %+v", c2)
	}
	c3 := got[[3]int64{1, 3, 3}]
	if c3.SmallCargo != 50 || c3.EspionageProbe != 15 {
		t.Errorf("p3 : %+v", c3)
	}
}

func TestEnConstruction(t *testing.T) {
	file := []ogame.Quantifiable{
		{ID: ogame.LargeCargoID, Nbr: 200},
		{ID: ogame.RocketLauncherID, Nbr: 500}, // défense ignorée
		{ID: ogame.LargeCargoID, Nbr: 50},
		{ID: ogame.PathfinderID, Nbr: 3},
	}
	got := EnConstruction(file)
	if got.LargeCargo != 250 || got.Pathfinder != 3 || got.CountShips() != 253 {
		t.Errorf("%+v", got)
	}
}

func TestCalculerBilan(t *testing.T) {
	cibles := map[ogame.ID]int64{
		ogame.LargeCargoID:     5000, // 4000 quai + 500 vol + 300 chantier = 4800 -> manque 200
		ogame.EspionageProbeID: 100,  // 150 quai + 0 vol = 150 -> surplus 50
		ogame.PathfinderID:     10,   // 3 quai + 12 vol = 15 -> excédent 5 mais seulement 3 à quai -> surplus 3
		ogame.ReaperID:         10,   // 8 quai + 0 vol + 5 chantier = 13 -> ni manque ni surplus (chantier non donnable)
		ogame.SolarSatelliteID: 50,   // 70 quai -> non volable : jamais de surplus
		ogame.CrawlerID:        100,  // 60 quai -> non volable : manque 40 (à construire)
		ogame.SmallCargoID:     0,    // cible 0, 25 quai -> surplus 25
	}
	quai := ogame.ShipsInfos{
		LargeCargo:     4000,
		EspionageProbe: 150,
		Pathfinder:     3,
		Reaper:         8,
		SolarSatellite: 70,
		Crawler:        60,
		SmallCargo:     25,
		LightFighter:   999, // pas dans cibles -> jamais touché
	}
	enVol := ogame.ShipsInfos{LargeCargo: 500, Pathfinder: 12}
	enChantier := ogame.ShipsInfos{LargeCargo: 300, Reaper: 5}

	manques, surplus := CalculerBilan(cibles, quai, enVol, enChantier)
	wantManques := map[ogame.ID]int64{
		ogame.LargeCargoID: 200,
		ogame.CrawlerID:    40,
	}
	wantSurplus := map[ogame.ID]int64{
		ogame.EspionageProbeID: 50,
		ogame.PathfinderID:     3,
		ogame.SmallCargoID:     25,
	}
	if !reflect.DeepEqual(manques, wantManques) {
		t.Errorf("manques %v au lieu de %v", manques, wantManques)
	}
	if !reflect.DeepEqual(surplus, wantSurplus) {
		t.Errorf("surplus %v au lieu de %v", surplus, wantSurplus)
	}
}

func TestAConstruire(t *testing.T) {
	if n := AConstruire(500, 0, 1000); n != 500 {
		t.Errorf("sans limite : %d", n)
	}
	if n := AConstruire(500, 100, 1000); n != 100 {
		t.Errorf("plafond passage : %d", n)
	}
	if n := AConstruire(500, 0, 120); n != 120 {
		t.Errorf("ressources : %d", n)
	}
	if n := AConstruire(200000, 0, 500000); n != MaxCommande {
		t.Errorf("plafond commande : %d", n)
	}
	if n := AConstruire(0, 0, 1000); n != 0 {
		t.Errorf("manque 0 : %d", n)
	}
}

// Les clés de la tâche doivent être celles du catalogue de l'onglet Réglage, ni plus ni moins, et
// la liste des vaisseaux celle du catalogue.
func TestClesConcordentAvecLeCatalogue(t *testing.T) {
	var champs []reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			if !s.Disponible {
				t.Error("la section vaisseaux devrait être disponible")
			}
			champs = s.Champs
		}
	}
	if len(champs) == 0 {
		t.Fatal("section vaisseaux absente du catalogue")
	}
	dansCatalogue := map[string]reglage.Champ{}
	for _, c := range champs {
		dansCatalogue[c.Cle] = c
	}
	dansTache := map[string]bool{}
	for _, k := range Cles() {
		dansTache[k] = true
		if _, ok := dansCatalogue[k]; !ok {
			t.Errorf("clé %q absente du catalogue", k)
		}
	}
	for k := range dansCatalogue {
		if !dansTache[k] {
			t.Errorf("clé %q du catalogue inconnue de la tâche", k)
		}
	}
	for _, v := range Vaisseaux {
		c := dansCatalogue[CleCible(v.ID)]
		if c.Libelle != v.Nom+" à avoir" {
			t.Errorf("%s : libellé %q inattendu (la page en tire le nom du vaisseau)", v.Nom, c.Libelle)
		}
		if c.Type != reglage.Texte || c.Defaut != "" {
			t.Errorf("%s : doit être un texte vide par défaut (case vide = jamais touché)", v.Nom)
		}
		if !v.ID.IsShip() {
			t.Errorf("%s : pas un vaisseau", v.Nom)
		}
	}
}

// Avec les réglages du catalogue tels quels, rien n'est actif ni choisi : la tâche ne fait rien.
func TestReglagesParDefautNeFontRien(t *testing.T) {
	r := reglage.New(t.TempDir())
	if r.Actif(Section) {
		t.Error("tâche active par défaut")
	}
	c, err := ParserCibles(func(k string) string { return r.Texte(Section, k) })
	if err != nil || len(c) != 0 {
		t.Errorf("%v %v", c, err)
	}
	if r.Booleen(Section, CleToutes) {
		t.Error("mode « toutes les planètes » allumé par défaut")
	}
	if !r.Booleen(Section, CleTransferer) || !r.Booleen(Section, CleConstruire) {
		t.Error("transfert et construction devraient être allumés par défaut")
	}
	if r.Entier(Section, CleVitesse) != 100 || r.Entier(Section, CleSlotsLibres) != 1 || r.Entier(Section, CleMaxConstruire) != 0 {
		t.Errorf("valeurs par défaut inattendues : %+v", r.Valeurs()[Section])
	}
	if p, err := ParserParPlanete(r.Texte(Section, CleParPlanete)); err != nil || len(p) != 0 {
		t.Errorf("%v %v", p, err)
	}
}
