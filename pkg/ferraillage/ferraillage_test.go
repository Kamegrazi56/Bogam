package ferraillage

import (
	"reflect"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func textes(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestParserGarderCaseVideJamaisTouchee(t *testing.T) {
	g, err := ParserGarder(textes(map[string]string{"garder_203": "1 000", "garder_210": "0", "garder_219": " "}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[ogame.ID]int64{203: 1000, 210: 0}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("%v au lieu de %v", g, want)
	}
}

func TestParserGarderRefuseLesMauvaisesValeurs(t *testing.T) {
	for _, mauvais := range []string{"abc", "-1", "1,5", "+3", "1000000000", "10x", "0x10"} {
		if _, err := ParserGarder(textes(map[string]string{"garder_203": mauvais})); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestParserParPlanete(t *testing.T) {
	p, err := ParserParPlanete(`{"3:333:15":{"203":"1 000","210":0,"219":""},"2:100:4":{}, "[1:1:1]":{"204":12}}`)
	if err != nil || len(p) != 3 {
		t.Fatalf("%v %v", p, err)
	}
	a := p[[3]int64{3, 333, 15}]
	if len(a) != 2 || a[203] != 1000 || a[210] != 0 {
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

func TestAPlan(t *testing.T) {
	presents := map[ogame.ID]int64{203: 12845, 204: 45, 210: 2050, 218: 2}
	garder := map[ogame.ID]int64{203: 10000, 204: 45, 210: 0, 212: 5} // 212 absent de la planète
	plan := APlan(presents, garder)
	want := map[ogame.ID]int64{203: 2845, 210: 2050}
	if !reflect.DeepEqual(plan, want) {
		t.Errorf("%v au lieu de %v", plan, want)
	}
	if _, ok := plan[218]; ok {
		t.Error("un type sans nombre à garder a été touché")
	}
}

func TestTropPris(t *testing.T) {
	garder := map[ogame.ID]int64{203: 100, 210: 0}
	plan := map[ogame.ID]int64{203: 50}
	if trop := TropPris(map[ogame.ID]int64{203: 100, 210: 0}, garder, plan); len(trop) != 0 {
		t.Errorf("%v", trop)
	}
	if trop := TropPris(map[ogame.ID]int64{203: 99}, garder, plan); len(trop) != 1 || trop[0] != "Grand transporteur" {
		t.Errorf("%v", trop)
	}
	// Un type non ferraillé qui est déjà sous le nombre à garder n'est pas une anomalie.
	if trop := TropPris(map[ogame.ID]int64{203: 100, 210: 0, 218: 2}, map[ogame.ID]int64{203: 100, 218: 5}, plan); len(trop) != 0 {
		t.Errorf("type non touché signalé : %v", trop)
	}
}

// Les clés de la tâche doivent être celles du catalogue de l'onglet Réglage, ni plus ni moins, et
// la liste des vaisseaux celle du catalogue.
func TestClesConcordentAvecLeCatalogue(t *testing.T) {
	var champs []reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			if !s.Disponible {
				t.Error("la section ferraillage devrait être disponible")
			}
			champs = s.Champs
		}
	}
	if len(champs) == 0 {
		t.Fatal("section ferraillage absente du catalogue")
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
		c := dansCatalogue[CleGarder(v.ID)]
		if !strings.HasPrefix(c.Libelle, v.Nom+" à garder") {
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

// Avec les réglages du catalogue tels quels, rien n'est actif ni choisi : la tâche ne peut rien ferrailler.
func TestReglagesParDefautNeFerraillentRien(t *testing.T) {
	r := reglage.New(t.TempDir())
	if r.Actif(Section) {
		t.Error("tâche active par défaut")
	}
	g, err := ParserGarder(func(k string) string { return r.Texte(Section, k) })
	if err != nil || len(g) != 0 {
		t.Errorf("%v %v", g, err)
	}
	if r.Booleen(Section, CleToutes) {
		t.Error("mode « toutes les planètes » allumé par défaut")
	}
	if p, err := ParserParPlanete(r.Texte(Section, CleParPlanete)); err != nil || len(p) != 0 {
		t.Errorf("%v %v", p, err)
	}
}
