package reglage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/semaine"
	"github.com/labstack/echo/v4"
)

func ptr(n int) *int { return &n }

func catalogueTest() []Section {
	return []Section{
		{Cle: "a", Titre: "Tâche A", Disponible: true, Champs: []Champ{
			{Cle: "niveau", Libelle: "Niveau", Type: Entier, Defaut: 5, Min: ptr(1), Max: ptr(10)},
			{Cle: "nom", Libelle: "Nom", Type: Texte, Defaut: "x", LongMax: 5},
			{Cle: "quand", Libelle: "Heure", Type: Heure, Defaut: "23:15"},
		}},
		{Cle: "b", Titre: "Tâche B"},
	}
}

func TestToutesLesTachesDuCatalogueSontDesactiveesParDefaut(t *testing.T) {
	r := New(t.TempDir())
	if len(r.catalogue) != 20 {
		t.Fatalf("%d sections", len(r.catalogue))
	}
	for _, s := range Catalogue() {
		if r.Actif(s.Cle) {
			t.Errorf("%s actif par défaut", s.Cle)
		}
		if s.Disponible && s.Cle != "sommeil" && s.Cle != "batiments" && s.Cle != "centre_controle" && s.Cle != "orion" && s.Cle != "recherches" && s.Cle != "formes_de_vie" && s.Cle != "decouverte" && s.Cle != "colonisation" && s.Cle != "farm" && s.Cle != "debris" && s.Cle != "cargos" && s.Cle != "vaisseaux" && s.Cle != "construction_defenses" && s.Cle != "marche" && s.Cle != "import_export" && s.Cle != "ferraillage" && s.Cle != "expeditions" && s.Cle != "defense" && s.Cle != "banque" {
			t.Errorf("%s annoncée disponible alors que rien n'est branché", s.Cle)
		}
	}
	if r.Actif("inconnue") {
		t.Error("section inconnue active")
	}
}

func TestEnregistrerPuisRecharger(t *testing.T) {
	dir := t.TempDir()
	r := NewAvec(dir, catalogueTest())
	if ok, err := r.Charger(); ok || err != nil {
		t.Fatalf("premier chargement : %v %v", ok, err)
	}
	err := r.Enregistrer(Valeurs{"a": {"actif": true, "niveau": float64(7), "nom": "abc"}})
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "reglage.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("fichier : %v %v", err, st)
	}
	r2 := NewAvec(dir, catalogueTest())
	if ok, err := r2.Charger(); !ok || err != nil {
		t.Fatalf("rechargement : %v %v", ok, err)
	}
	if !r2.Actif("a") || r2.Entier("a", "niveau") != 7 || r2.Texte("a", "nom") != "abc" || r2.Actif("b") {
		t.Fatalf("valeurs rechargées : %+v", r2.Valeurs())
	}
}

func TestValidationToutOuRien(t *testing.T) {
	r := NewAvec(t.TempDir(), catalogueTest())
	mauvais := []Valeurs{
		{"zzz": {"actif": true}},
		{"a": {"inconnu": true}},
		{"a": {"actif": "oui"}},
		{"a": {"niveau": float64(11)}},
		{"a": {"niveau": float64(0)}},
		{"a": {"niveau": 2.5}},
		{"a": {"niveau": "3"}},
		{"a": {"nom": "trop long"}},
		{"a": {"nom": float64(3)}},
		{"a": {"quand": "24:00"}},
		{"a": {"quand": "7:05"}},
		{"a": {"quand": "07:60"}},
		{"a": {"quand": ""}},
		{"a": {"quand": float64(7)}},
		{"a": {"actif": true, "niveau": float64(99)}}, // un bon + un mauvais : rien ne doit changer
	}
	for i, v := range mauvais {
		if err := r.Enregistrer(v); err == nil {
			t.Errorf("cas %d accepté : %v", i, v)
		}
	}
	if r.Actif("a") || r.Entier("a", "niveau") != 5 {
		t.Fatalf("des valeurs ont changé : %+v", r.Valeurs())
	}
	if _, err := os.Stat(r.path); err == nil {
		t.Fatal("fichier écrit malgré les erreurs")
	}
}

func TestFichierAbimeOuAncien(t *testing.T) {
	dir := t.TempDir()
	r := NewAvec(dir, catalogueTest())
	if err := os.WriteFile(r.path, []byte("pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.Charger(); ok || err == nil {
		t.Fatalf("fichier abîmé accepté : %v %v", ok, err)
	}
	if r.Actif("a") {
		t.Fatal("valeurs non par défaut après erreur")
	}
	// Section disparue, champ disparu, valeur invalide : ignorés, le reste est gardé.
	vieux := `{"disparue":{"actif":true},"a":{"actif":true,"niveau":999,"vieux":1,"nom":"ok"}}`
	if err := os.WriteFile(r.path, []byte(vieux), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.Charger(); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if !r.Actif("a") || r.Entier("a", "niveau") != 5 || r.Texte("a", "nom") != "ok" {
		t.Fatalf("%+v", r.Valeurs())
	}
}

func TestRoutes(t *testing.T) {
	dir := t.TempDir()
	r := NewAvec(dir, catalogueTest())
	e := echo.New()
	r.Routes(e)
	do := func(m, u, corps string, h map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(m, u, strings.NewReader(corps))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range h {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		return w
	}
	ok := map[string]string{"X-Bogam": "1"}
	if w := do("GET", "/reglage", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Réglage") {
		t.Fatalf("page : %d", w.Code)
	}
	var rep reponse
	w := do("GET", "/reglage/api", "", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil || len(rep.Sections) != 2 || rep.Sections[0].Champs[0].Cle != "actif" {
		t.Fatalf("api : %s", w.Body.String())
	}
	if w := do("POST", "/reglage/api", `{"valeurs":{"a":{"actif":true}}}`, nil); w.Code != http.StatusForbidden || r.Actif("a") {
		t.Fatalf("sans en-tête : %d", w.Code)
	}
	if w := do("POST", "/reglage/api", `{"valeurs":{"a":{"niveau":50}}}`, ok); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "au plus 10") {
		t.Fatalf("valeur invalide : %d %s", w.Code, w.Body.String())
	}
	if w := do("POST", "/reglage/api", `n'importe quoi`, ok); w.Code != http.StatusBadRequest {
		t.Fatalf("json illisible : %d", w.Code)
	}
	w = do("POST", "/reglage/api", `{"valeurs":{"a":{"actif":true,"niveau":3}}}`, ok)
	if w.Code != 200 || !r.Actif("a") || r.Entier("a", "niveau") != 3 {
		t.Fatalf("enregistrement : %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "reglage.json")); err != nil {
		t.Fatal("fichier non écrit")
	}
}

func TestDossierNonEcrivable(t *testing.T) {
	f := filepath.Join(t.TempDir(), "fichier")
	_ = os.WriteFile(f, nil, 0o600)
	r := NewAvec(filepath.Join(f, "sous"), catalogueTest()) // un fichier tient lieu de dossier
	if err := r.Enregistrer(Valeurs{"a": {"actif": true}}); err == nil || r.Actif("a") {
		t.Fatalf("erreur attendue sans changement : %v", err)
	}
}

func TestSommeilDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("sommeil") {
		t.Fatal("sommeil actif par défaut")
	}
	if !r.Booleen("sommeil", "pas_si_flottes") || r.Entier("sommeil", "variation_max") != 0 {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["sommeil"])
	}
	// Par défaut : éveillé de 07:05 à 23:15 tous les jours, comme l'ancien réglage « coucher / réveil ».
	sem, err := semaine.Lire(r.Texte("sommeil", "semaine"))
	if err != nil {
		t.Fatal(err)
	}
	for n, j := range sem {
		if len(j) != 1 || j[0] != (semaine.Tranche{Debut: 7*60 + 5, Fin: 23*60 + 15}) {
			t.Errorf("jour %d : %+v", n, j)
		}
	}
	if err := r.Enregistrer(Valeurs{"sommeil": {"actif": true, "pas_si_flottes": false}}); err != nil {
		t.Fatal(err)
	}
	r2 := New(filepath.Dir(r.path))
	if _, err := r2.Charger(); err != nil {
		t.Fatal(err)
	}
	if !r2.Actif("sommeil") || r2.Booleen("sommeil", "pas_si_flottes") {
		t.Fatalf("valeurs non conservées : %+v", r2.Valeurs()["sommeil"])
	}
	// Les anciens réglages (coucher, reveil, par_jour) n'existent plus : refusés à l'enregistrement.
	for _, ancien := range []string{"coucher", "reveil", "par_jour"} {
		if err := r.Enregistrer(Valeurs{"sommeil": {ancien: "22:30"}}); err == nil {
			t.Errorf("l'ancien réglage %q est accepté", ancien)
		}
	}
}

// Un reglage.json écrit avant la suppression de « coucher », « reveil » et « par_jour » doit se charger
// sans erreur : ces champs sont ignorés et la grille garde sa valeur par défaut.
func TestAncienFichierSommeilSeCharge(t *testing.T) {
	dir := t.TempDir()
	ancien := `{"sommeil":{"actif":true,"coucher":"22:30","reveil":"06:45","par_jour":false,"pas_si_flottes":false}}`
	if err := os.WriteFile(filepath.Join(dir, "reglage.json"), []byte(ancien), 0o600); err != nil {
		t.Fatal(err)
	}
	r := New(dir)
	if ok, err := r.Charger(); !ok || err != nil {
		t.Fatalf("chargement : %v %v", ok, err)
	}
	if !r.Actif("sommeil") || r.Booleen("sommeil", "pas_si_flottes") {
		t.Error("les réglages conservés doivent être repris")
	}
	if _, err := semaine.Lire(r.Texte("sommeil", "semaine")); err != nil || r.Texte("sommeil", "semaine") == "" {
		t.Errorf("grille par défaut attendue : %v", err)
	}
}

func TestBatimentsDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("batiments") || r.Booleen("batiments", "echange_ressources") || r.Entier("batiments", "mine_metal") != 0 || r.Entier("batiments", "lune_base") != 0 {
		t.Fatalf("tout doit être éteint et à 0 par défaut : %+v", r.Valeurs()["batiments"])
	}
	if r.Entier("batiments", "intervalle_min") != 10 || r.Entier("batiments", "intervalle_max") != 20 || r.Texte("batiments", "exclure") != "" {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["batiments"])
	}
	if err := r.Enregistrer(Valeurs{"batiments": {"actif": true, "echange_ressources": true, "mine_metal": float64(40), "exclure": "3:333:15"}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("batiments") || !r.Booleen("batiments", "echange_ressources") || r.Entier("batiments", "mine_metal") != 40 || r.Texte("batiments", "exclure") != "3:333:15" {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["batiments"])
	}
	for _, mauvais := range []map[string]any{{"mine_metal": float64(-1)}, {"mine_metal": float64(101)}, {"intervalle_min": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"batiments": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

func TestFormesDeVieDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("formes_de_vie") || r.Entier("formes_de_vie", "base_population") != 0 || r.Entier("formes_de_vie", "tech_36") != 0 {
		t.Fatalf("tout doit être éteint et à 0 par défaut : %+v", r.Valeurs()["formes_de_vie"])
	}
	if r.Entier("formes_de_vie", "intervalle_min") != 30 || r.Entier("formes_de_vie", "intervalle_max") != 60 {
		t.Fatalf("intervalles par défaut inattendus : %+v", r.Valeurs()["formes_de_vie"])
	}
	if err := r.Enregistrer(Valeurs{"formes_de_vie": {"actif": true, "base_population": float64(20), "tech_11": float64(6)}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("formes_de_vie") || r.Entier("formes_de_vie", "base_population") != 20 || r.Entier("formes_de_vie", "tech_11") != 6 {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["formes_de_vie"])
	}
	for _, mauvais := range []map[string]any{{"tech_11": float64(-1)}, {"batiment_12": float64(101)}, {"intervalle_max": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"formes_de_vie": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

func TestDecouverteDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("decouverte") || r.Texte("decouverte", "origine") != "" {
		t.Fatalf("tout doit être éteint et sans planète de départ par défaut : %+v", r.Valeurs()["decouverte"])
	}
	if r.Entier("decouverte", "max_slots") != 3 || r.Entier("decouverte", "slots_libres") != 1 || r.Entier("decouverte", "max_echecs") != 5 ||
		r.Entier("decouverte", "intervalle_min") != 30 || r.Entier("decouverte", "intervalle_max") != 60 {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["decouverte"])
	}
	if err := r.Enregistrer(Valeurs{"decouverte": {"actif": true, "origine": "2:179:3", "max_slots": float64(4)}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("decouverte") || r.Texte("decouverte", "origine") != "2:179:3" || r.Entier("decouverte", "max_slots") != 4 {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["decouverte"])
	}
	for _, mauvais := range []map[string]any{{"max_slots": float64(0)}, {"max_slots": float64(21)}, {"slots_libres": float64(-1)}, {"max_echecs": float64(0)}, {"intervalle_max": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"decouverte": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

func TestColonisationDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("colonisation") || r.Texte("colonisation", "origine") != "" || r.Texte("colonisation", "cibles") != "" {
		t.Fatalf("tout doit être éteint et sans planète ni zone par défaut : %+v", r.Valeurs()["colonisation"])
	}
	if !r.Booleen("colonisation", "position_aleatoire") || r.Entier("colonisation", "planetes_libres") != 0 || r.Entier("colonisation", "slots_libres") != 1 ||
		r.Entier("colonisation", "temp_min") != -130 || r.Entier("colonisation", "temp_max") != 260 {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["colonisation"])
	}
	if err := r.Enregistrer(Valeurs{"colonisation": {"actif": true, "origine": "2:179:3", "cibles": "3:150-350:15:2", "temp_min": float64(-250)}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("colonisation") || r.Texte("colonisation", "cibles") != "3:150-350:15:2" || r.Entier("colonisation", "temp_min") != -250 {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["colonisation"])
	}
	for _, mauvais := range []map[string]any{{"planetes_libres": float64(-1)}, {"slots_libres": float64(21)}, {"temp_min": float64(-301)}, {"cases_min": float64(-1)}, {"intervalle_max": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"colonisation": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

func TestFarmDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("farm") || r.Texte("farm", "origine") != "" || r.Texte("farm", "portee") != "" {
		t.Fatalf("tout doit être éteint et sans planète ni portée par défaut : %+v", r.Valeurs()["farm"])
	}
	if r.Entier("farm", "sondes") != 10 || r.Entier("farm", "ressources_min") != 1000000 || r.Entier("farm", "duree_vol_max") != 120 ||
		r.Entier("farm", "vitesse") != 100 || !r.Booleen("farm", "grands_cargos") || r.Entier("farm", "slots_libres") != 1 ||
		r.Entier("farm", "intervalle_min") != 30 || r.Entier("farm", "intervalle_max") != 60 {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["farm"])
	}
	if err := r.Enregistrer(Valeurs{"farm": {"actif": true, "origine": "2:396:4", "portee": "2:360-420", "ressources_min": float64(500000)}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("farm") || r.Texte("farm", "portee") != "2:360-420" || r.Entier("farm", "ressources_min") != 500000 {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["farm"])
	}
	for _, mauvais := range []map[string]any{{"sondes": float64(0)}, {"vitesse": float64(5)}, {"vitesse": float64(101)}, {"surplus": float64(101)}, {"ressources_min": float64(-1)}, {"slots_libres": float64(21)}, {"intervalle_max": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"farm": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

func TestRecherchesDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("recherches") || r.Booleen("recherches", "echange_ressources") || r.Entier("recherches", "energie") != 0 || r.Entier("recherches", "protection") != 0 {
		t.Fatalf("tout doit être éteint et à 0 par défaut : %+v", r.Valeurs()["recherches"])
	}
	if r.Entier("recherches", "intervalle_min") != 10 || r.Entier("recherches", "intervalle_max") != 20 || r.Texte("recherches", "planete") != "" {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["recherches"])
	}
	if err := r.Enregistrer(Valeurs{"recherches": {"actif": true, "echange_ressources": true, "plasma": float64(12), "planete": "3:333:15"}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("recherches") || !r.Booleen("recherches", "echange_ressources") || r.Entier("recherches", "plasma") != 12 || r.Texte("recherches", "planete") != "3:333:15" {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["recherches"])
	}
	for _, mauvais := range []map[string]any{{"plasma": float64(-1)}, {"plasma": float64(101)}, {"intervalle_min": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"recherches": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

// Les champs « position de planète » proposent le résultat du scan : ils doivent être déclarés
// dans le catalogue, être des textes, et la case « lune » citée doit exister dans la même section.
func TestChampsPositionDuCatalogue(t *testing.T) {
	attendus := map[string]string{
		"orion/origine":           PosCasesPlanetes,
		"decouverte/origine":      PosPlanete,
		"farm/origine":            PosPlanete,
		"farm/exclure":            PosListePlanetes,
		"colonisation/origine":    PosPlanete,
		"defense/destination":     PosCelesteSuffixe,
		"banque/lunes":            PosCasesLunes,
		"batiments/exclure":       PosListePlanetes,
		"formes_de_vie/exclure":   PosListePlanetes,
		"centre_controle/exclure": PosListePlanetes,
		"cargos/cible":            PosCelesteCase,
		"cargos/exclure":          PosListePlanetes,
		"vaisseaux/par_planete":   PosGrilleVaisseaux,
		"vaisseaux/exclure":       PosListePlanetes,
		"ferraillage/par_planete": PosGrilleVaisseaux,
		"expeditions/origines":    PosCasesDeparts,
		"recherches/planete":      PosPlanete,
		"sommeil/semaine":         PosSemaine,
		"expeditions/semaine":     PosSemaine,
		"banque/semaine":          PosSemaine,
	}
	vus := 0
	for _, s := range Catalogue() {
		for _, c := range s.Champs {
			cle := s.Cle + "/" + c.Cle
			if c.Position == "" {
				if _, ok := attendus[cle]; ok {
					t.Errorf("%s : position non déclarée", cle)
				}
				continue
			}
			vus++
			if attendus[cle] != c.Position {
				t.Errorf("%s : position %q inattendue", cle, c.Position)
			}
			if c.Type != Texte {
				t.Errorf("%s : une position doit être un texte", cle)
			}
			if c.Position == PosCelesteCase {
				cb := s.champ(c.CaseLune)
				if cb == nil || cb.Type != Booleen {
					t.Errorf("%s : case lune %q introuvable", cle, c.CaseLune)
				}
			} else if c.CaseLune != "" {
				t.Errorf("%s : case lune inutile", cle)
			}
		}
	}
	if vus != len(attendus) {
		t.Errorf("%d champs de position, %d attendus", vus, len(attendus))
	}
}

func TestPageProposeLeScan(t *testing.T) {
	for _, m := range []string{"/reglage/scan", "scan_go", "choixScan", "celeste_case", "liste_celestes", "grille_vaisseaux", "majGrilles", "grille_semaine", "cible_"} {
		if !strings.Contains(string(pageHTML), m) {
			t.Errorf("page sans %q", m)
		}
	}
}

func TestVaisseauxDuCatalogue(t *testing.T) {
	r := New(t.TempDir())
	if r.Actif("vaisseaux") || r.Booleen("vaisseaux", "toutes_planetes") || r.Texte("vaisseaux", "cible_203") != "" || r.Texte("vaisseaux", "par_planete") != "" {
		t.Fatalf("tout doit être éteint et vide par défaut : %+v", r.Valeurs()["vaisseaux"])
	}
	if !r.Booleen("vaisseaux", "transferer_stationnaire") || !r.Booleen("vaisseaux", "construire_manquants") ||
		r.Entier("vaisseaux", "vitesse") != 100 || r.Entier("vaisseaux", "deut_a_laisser") != 0 ||
		r.Entier("vaisseaux", "max_construire") != 0 || r.Entier("vaisseaux", "slots_libres") != 1 ||
		r.Entier("vaisseaux", "intervalle_min") != 30 || r.Entier("vaisseaux", "intervalle_max") != 60 {
		t.Fatalf("valeurs par défaut inattendues : %+v", r.Valeurs()["vaisseaux"])
	}
	if err := r.Enregistrer(Valeurs{"vaisseaux": {"actif": true, "toutes_planetes": true, "cible_203": "5000", "vitesse": float64(80)}}); err != nil {
		t.Fatal(err)
	}
	if !r.Actif("vaisseaux") || !r.Booleen("vaisseaux", "toutes_planetes") || r.Texte("vaisseaux", "cible_203") != "5000" || r.Entier("vaisseaux", "vitesse") != 80 {
		t.Fatalf("valeurs non conservées : %+v", r.Valeurs()["vaisseaux"])
	}
	for _, mauvais := range []map[string]any{{"vitesse": float64(5)}, {"vitesse": float64(101)}, {"deut_a_laisser": float64(-1)}, {"max_construire": float64(-1)}, {"slots_libres": float64(21)}, {"intervalle_min": float64(0)}} {
		if err := r.Enregistrer(Valeurs{"vaisseaux": mauvais}); err == nil {
			t.Errorf("%v accepté", mauvais)
		}
	}
}

// La grille de la semaine : le défaut est lisible, et un texte mal formé est refusé à l'enregistrement.
func TestSommeilSemaine(t *testing.T) {
	r := New(t.TempDir())
	if _, err := semaine.Lire(r.Texte("sommeil", "semaine")); err != nil {
		t.Fatalf("semaine par défaut illisible : %v", err)
	}
	if r.Entier("sommeil", "variation_max") != 0 {
		t.Error("par défaut : pas de variation")
	}
	bon := `{"lun":[{"start":"08:00","end":"12:00"}],"mar":[],"mer":[],"jeu":[],"ven":[],"sam":[],"dim":[]}`
	if err := r.Enregistrer(Valeurs{"sommeil": {"semaine": bon, "variation_min": float64(5), "variation_max": float64(20)}}); err != nil {
		t.Fatal(err)
	}
	if r.Texte("sommeil", "semaine") != bon {
		t.Error("planning non conservé")
	}
	for _, mauvais := range []string{`n'importe quoi`, `{"lun":[{"start":"25:00","end":"07:00"}]}`, `{"xx":[]}`} {
		if err := r.Enregistrer(Valeurs{"sommeil": {"semaine": mauvais}}); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
	if r.Texte("sommeil", "semaine") != bon {
		t.Error("un refus ne doit rien changer")
	}
	if err := r.Enregistrer(Valeurs{"sommeil": {"variation_max": float64(121)}}); err == nil {
		t.Error("variation de plus de 120 minutes acceptée")
	}
	// Minimum plus grand que le maximum : refusé, avec le champ cité, et rien ne change.
	avant := r.Valeurs()["sommeil"]
	err := r.Enregistrer(Valeurs{"sommeil": {"variation_min": float64(50), "variation_max": float64(10)}})
	if err == nil || !strings.Contains(err.Error(), "« Variation au plus tôt »") || !strings.Contains(err.Error(), "10 min") {
		t.Errorf("minimum > maximum : %v", err)
	}
	if err == nil {
		t.Fatal("réglage invalide enregistré")
	}
	if r.Entier("sommeil", "variation_min") != avant["variation_min"] || r.Entier("sommeil", "variation_max") != avant["variation_max"] {
		t.Error("un refus ne doit rien changer")
	}
	// Le contrôle porte aussi sur la valeur déjà enregistrée : monter le minimum seul au-dessus du maximum est refusé.
	if err := r.Enregistrer(Valeurs{"sommeil": {"variation_min": float64(100)}}); err == nil {
		t.Error("minimum au-dessus du maximum enregistré (maximum déjà en place : 20)")
	}
	if err := r.Enregistrer(Valeurs{"sommeil": {"variation_min": float64(20), "variation_max": float64(20)}}); err != nil {
		t.Errorf("minimum égal au maximum refusé : %v", err)
	}
}

// Le planning des expéditions reste dans les heures d'éveil du Sommeil (quand les deux sont allumés).
func TestPlanningExpeditionsDansLeSommeil(t *testing.T) {
	r := New(t.TempDir())
	somme := `{"lun":[{"start":"08:00","end":"20:00"}]}`
	dans := `{"lun":[{"start":"09:00","end":"12:00"}]}`
	hors := `{"lun":[{"start":"07:00","end":"09:00"}]}`
	// Sommeil éteint ou planning éteint : aucune limite.
	if err := r.Enregistrer(Valeurs{"sommeil": {"semaine": somme}, "expeditions": {"planning_actif": true, "semaine": hors}}); err != nil {
		t.Fatalf("Sommeil éteint : %v", err)
	}
	// Sommeil allumé et planning allumé : la plage hors éveil est refusée, avec le champ cité, sans rien changer.
	err := r.Enregistrer(Valeurs{"sommeil": {"actif": true}})
	if err == nil || !strings.Contains(err.Error(), "« Heures d'expéditions de la semaine »") || !strings.Contains(err.Error(), "lundi à 07:00") {
		t.Fatalf("Sommeil allumé avec une grille hors éveil : %v", err)
	}
	if r.Actif("sommeil") {
		t.Fatal("un refus ne doit rien changer")
	}
	if err := r.Enregistrer(Valeurs{"sommeil": {"actif": true}, "expeditions": {"semaine": dans}}); err != nil {
		t.Fatalf("grille dans l'éveil : %v", err)
	}
	// Réduire le Sommeil seul, sous la grille des expéditions, est refusé.
	if err := r.Enregistrer(Valeurs{"sommeil": {"semaine": `{"lun":[{"start":"13:00","end":"20:00"}]}`}}); err == nil {
		t.Error("sommeil réduit sous la grille des expéditions : accepté")
	}
	// Planning éteint : plus de contrôle.
	if err := r.Enregistrer(Valeurs{"expeditions": {"planning_actif": false, "semaine": hors}}); err != nil {
		t.Fatalf("planning éteint : %v", err)
	}
}

// Le planning de la banque reste dans les heures d'éveil du Sommeil (quand la tâche Sommeil est allumée).
func TestPlanningBanqueDansLeSommeil(t *testing.T) {
	r := New(t.TempDir())
	somme := `{"lun":[{"start":"08:00","end":"20:00"}]}`
	dans := `{"lun":[{"start":"09:00","end":"12:00"}]}`
	hors := `{"lun":[{"start":"07:00","end":"09:00"}]}`
	// Sommeil éteint : aucune limite.
	if err := r.Enregistrer(Valeurs{"sommeil": {"semaine": somme}, "banque": {"semaine": hors}}); err != nil {
		t.Fatalf("Sommeil éteint : %v", err)
	}
	// Sommeil allumé : la plage hors éveil est refusée, avec le champ cité, sans rien changer.
	err := r.Enregistrer(Valeurs{"sommeil": {"actif": true}})
	if err == nil || !strings.Contains(err.Error(), "Banque") || !strings.Contains(err.Error(), "lundi à 07:00") {
		t.Fatalf("Sommeil allumé avec un planning hors éveil : %v", err)
	}
	if r.Actif("sommeil") {
		t.Fatal("un refus ne doit rien changer")
	}
	if err := r.Enregistrer(Valeurs{"sommeil": {"actif": true}, "banque": {"semaine": dans}}); err != nil {
		t.Fatalf("planning dans l'éveil : %v", err)
	}
	// Une grille illisible est refusée.
	if err := r.Enregistrer(Valeurs{"banque": {"semaine": "pas du json"}}); err == nil {
		t.Error("planning illisible accepté")
	}
}

// Tous les champs de durée et de rythme du catalogue doivent déclarer leur unité (Duree), être des
// entiers bornés, et aucun champ de durée ne doit être oublié.
func TestChampsDureeDuCatalogue(t *testing.T) {
	attendus := map[string]string{
		"sommeil/variation_min":            DureeMinutes,
		"sommeil/variation_max":            DureeMinutes,
		"orion/intervalle_min":             DureeMinutes,
		"orion/intervalle_max":             DureeMinutes,
		"batiments/intervalle_min":         DureeMinutes,
		"batiments/intervalle_max":         DureeMinutes,
		"centre_controle/intervalle_min":   DureeMinutes,
		"centre_controle/intervalle_max":   DureeMinutes,
		"recherches/intervalle_min":        DureeMinutes,
		"recherches/intervalle_max":        DureeMinutes,
		"formes_de_vie/intervalle_min":     DureeMinutes,
		"formes_de_vie/intervalle_max":     DureeMinutes,
		"expeditions/duree":                DureeHeures,
		"expeditions/attente_flotte_min":   DureeSecondes,
		"expeditions/attente_flotte_max":   DureeSecondes,
		"expeditions/attente_tour_min":     DureeSecondes,
		"expeditions/attente_tour_max":     DureeSecondes,
		"cargos/ecart_banque":              DureeMinutes,
		"cargos/intervalle_min":            DureeMinutes,
		"cargos/intervalle_max":            DureeMinutes,
		"construction_defenses/intervalle": DureeMinutes,
		"vaisseaux/intervalle_min":         DureeMinutes,
		"vaisseaux/intervalle_max":         DureeMinutes,
		"ferraillage/intervalle_min":       DureeMinutes,
		"ferraillage/intervalle_max":       DureeMinutes,
		"debris/intervalle_min":            DureeMinutes,
		"debris/intervalle_max":            DureeMinutes,
		"farm/garder_rapport":              DureeMinutes,
		"farm/duree_vol_max":               DureeMinutes,
		"farm/intervalle_min":              DureeMinutes,
		"farm/intervalle_max":              DureeMinutes,
		"banque/rapat_fenetre_min":         DureeMinutes,
		"banque/rapat_arrivee_marge_s":     DureeSecondes,
		"banque/rapat_avance_max_min":      DureeMinutes,
		"banque/rapat_pose_marge_s":        DureeSecondes,
		"defense/intervalle_min":           DureeMinutes,
		"defense/intervalle_max":           DureeMinutes,
		"colonisation/intervalle_min":      DureeMinutes,
		"colonisation/intervalle_max":      DureeMinutes,
		"decouverte/intervalle_min":        DureeMinutes,
		"decouverte/intervalle_max":        DureeMinutes,
	}
	vus := 0
	for _, s := range Catalogue() {
		for _, c := range s.Champs {
			cle := s.Cle + "/" + c.Cle
			for _, mot := range []string{"(minutes)", "(secondes)", "(heures)"} {
				if strings.Contains(c.Libelle, mot) {
					t.Errorf("%s : libellé %q contient encore %s (l'unité est affichée à côté des cases)", cle, c.Libelle, mot)
				}
			}
			if c.Duree == "" {
				if _, ok := attendus[cle]; ok {
					t.Errorf("%s : unité de durée non déclarée", cle)
				}
				continue
			}
			vus++
			if attendus[cle] != c.Duree {
				t.Errorf("%s : unité %q inattendue (%q attendu)", cle, c.Duree, attendus[cle])
			}
			if c.Type != Entier || c.Min == nil || c.Max == nil {
				t.Errorf("%s : un champ de durée doit être un entier borné", cle)
			}
		}
	}
	if vus != len(attendus) {
		t.Errorf("%d champs de durée, %d attendus", vus, len(attendus))
	}
}

func TestFormaterDureeEtErreurs(t *testing.T) {
	cas := []struct {
		n     int
		unite string
		want  string
	}{
		{0, DureeSecondes, "0 s"},
		{5, DureeSecondes, "5 s"},
		{300, DureeSecondes, "5 min"},
		{3600, DureeSecondes, "1 h"},
		{3665, DureeSecondes, "1 h 1 min 5 s"},
		{86400, DureeSecondes, "24 h"},
		{0, DureeMinutes, "0 min"},
		{1, DureeMinutes, "1 min"},
		{60, DureeMinutes, "1 h"},
		{90, DureeMinutes, "1 h 30 min"},
		{1440, DureeMinutes, "24 h"},
		{1500, DureeMinutes, "1 j 1 h"},
		{10080, DureeMinutes, "7 j"},
		{1, DureeHeures, "1 h"},
		{18, DureeHeures, "18 h"},
	}
	for _, tc := range cas {
		if got := formaterDuree(tc.n, tc.unite); got != tc.want {
			t.Errorf("formaterDuree(%d, %q) = %q, attendu %q", tc.n, tc.unite, got, tc.want)
		}
	}

	r := New(t.TempDir())
	erreurs := []struct {
		sec, cle string
		val      float64
		contient string
	}{
		{"batiments", "intervalle_min", 0, "au moins 1 min"},
		{"batiments", "intervalle_max", 1441, "au plus 24 h"},
		{"farm", "garder_rapport", 10081, "au plus 7 j"},
		{"expeditions", "attente_flotte_max", 3601, "au plus 1 h"},
		{"expeditions", "duree", 19, "au plus 18 h"},
	}
	for _, tc := range erreurs {
		err := r.Enregistrer(Valeurs{tc.sec: {tc.cle: tc.val}})
		if err == nil || !strings.Contains(err.Error(), tc.contient) {
			t.Errorf("%s/%s=%v : erreur %v, attendu %q", tc.sec, tc.cle, tc.val, err, tc.contient)
		}
	}

	// La page servie embarque bien le composant de saisie par unités de temps.
	for _, m := range []string{"dureeChamp", "unitesDuree", "decomposerDuree", "fmtDuree", "duree-part", "duree-u"} {
		if !strings.Contains(string(pageHTML), m) {
			t.Errorf("page sans %q", m)
		}
	}
}

func TestOrionSelectionEnregistree(t *testing.T) {
	cles := []string{"livraisons_jce", "livraisons_jcj", "combats_jce", "combats_jcj"}
	for masque := 0; masque < 16; masque++ {
		dir := t.TempDir()
		r := New(dir)
		choix := map[string]any{}
		for i, k := range cles {
			choix[k] = masque&(1<<i) != 0
		}
		if err := r.Enregistrer(Valeurs{"orion": choix}); err != nil {
			t.Fatal(err)
		}
		r = New(dir)
		if ok, err := r.Charger(); err != nil || !ok {
			t.Fatal(err)
		}
		for k, v := range choix {
			if r.Booleen("orion", k) != v {
				t.Fatal(masque, k)
			}
		}
	}
}

func TestOrionAnciennesAutorisations(t *testing.T) {
	for noms, autorise := range map[string]bool{"*": true, "": false, "Métal;Cristal": false} {
		r := New(t.TempDir())
		b, err := json.Marshal(Valeurs{"orion": {"missions": noms}})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(r.path, b, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = r.Charger(); err != nil {
			t.Fatal(err)
		}
		if r.Booleen("orion", "livraisons_jce") != autorise || r.Booleen("orion", "combats_jce") || r.Booleen("orion", "combats_jcj") || r.Booleen("orion", "livraisons_jcj") {
			t.Fatal(noms)
		}
	}
}

func TestSlotsPersistance(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	if err := r.Enregistrer(Valeurs{"farm": {"max_slots": 8, "slots_libres": 2}, "banque": {"rapat_slots_libres": 3}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Enregistrer(Valeurs{"slots": {"cargos": 4, "rapatriement": 1}}); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		section, cle string
		n            int
	}{{"farm", "max_slots", 8}, {"farm", "slots_libres", 2}, {"banque", "rapat_slots_libres", 3}, {"slots", "cargos", 4}, {"slots", "rapatriement", 1}, {"slots", "orion", 1}, {"slots", "expeditions", 0}} {
		if r.Entier(c.section, c.cle) != c.n {
			t.Fatal(c)
		}
	}
	for _, v := range []Valeurs{{"slots": {"cargos": -1}}, {"slots": {"orion": 2}}, {"slots": {"defense": 1.5}}} {
		if r.Enregistrer(v) == nil {
			t.Fatalf("valeur invalide acceptée %v", v)
		}
	}
}

func TestOrionReserveLithium(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	if err := os.WriteFile(r.path, []byte(`{"orion":{"scans_par_jour":8,"origine":"1:20:3"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	if r.Entier("orion", "reserve_lithium") != 0 || r.Texte("orion", "origine") != "1:20:3" {
		t.Fatal("migration Orion")
	}
	for _, v := range []any{-1, 1.5} {
		if r.Enregistrer(Valeurs{"orion": {"reserve_lithium": v}}) == nil {
			t.Fatal(v)
		}
	}
	if err := r.Enregistrer(Valeurs{"orion": {"reserve_lithium": 123456789}}); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if _, err := r.Charger(); err != nil || r.Entier("orion", "reserve_lithium") != 123456789 {
		t.Fatal("réserve non enregistrée", err)
	}
}

func TestOrionPorteeScan(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	if _, err := r.Charger(); err != nil || r.Entier("orion", "portee_scan") != 10 {
		t.Fatal("portée par défaut", err)
	}
	for _, v := range []int{50, 150, 10, 20, 0, -1} {
		err := r.Enregistrer(Valeurs{"orion": {"portee_scan": v}})
		if v == 50 || v == 150 || v == 10 {
			if err != nil {
				t.Fatal(err)
			}
			lu := New(dir)
			if _, err := lu.Charger(); err != nil || lu.Entier("orion", "portee_scan") != v {
				t.Fatal(v, err)
			}
		} else if err == nil {
			t.Fatal(v)
		}
	}
}

func TestOrionDefenseFlotte(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	choix := map[string]any{}
	for i, cle := range clesDefenseOrion(false) {
		choix[cle] = i + 1
	}
	if len(choix) != 15 {
		t.Fatal(choix)
	}
	for i, cle := range clesDefenseOrion(true) {
		choix[cle] = i + 100
	}
	if len(choix) != 30 {
		t.Fatal(choix)
	}
	for _, cle := range []string{"defense_bataille", "defense_traqueurs", "defense_destructeurs", "defense_faucheurs"} {
		if _, ok := choix[cle]; !ok {
			t.Fatal(cle)
		}
	}
	for cle := range choix {
		if r.Entier("orion", cle) != 0 {
			t.Fatal(cle)
		}
	}
	if err := r.Enregistrer(Valeurs{"orion": choix}); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	for cle, v := range choix {
		if r.Entier("orion", cle) != v {
			t.Fatal(cle)
		}
	}
}

func TestOrionRessourcesEnregistrees(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	if err := os.WriteFile(r.path, []byte(`{"orion":{"livraisons_jce":true,"livraisons_jcj":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	choix := map[string]any{}
	for _, secteur := range []string{"jce", "jcj"} {
		for _, ressource := range []string{"metal", "cristal", "deuterium"} {
			k := "livraisons_" + secteur + "_" + ressource
			if !r.Booleen("orion", k) {
				t.Fatal(k)
			}
			choix[k] = (secteur == "jce") == (ressource == "metal")
		}
	}
	if err := r.Enregistrer(Valeurs{"orion": choix}); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	for k, v := range choix {
		if r.Booleen("orion", k) != v {
			t.Fatal(k)
		}
	}
}

func TestOrionDelaiSommeil(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	const cle = "heures_avant_sommeil"
	if _, err := r.Charger(); err != nil || r.Entier("orion", cle) != 0 {
		t.Fatal("défaut", err)
	}
	for _, v := range []int{-1, 25, 0, 24, 2} {
		err := r.Enregistrer(Valeurs{"orion": {cle: v}})
		if (err == nil) != (v >= 0 && v <= 24) {
			t.Fatal(v, err)
		}
	}
	lu := New(dir)
	if _, err := lu.Charger(); err != nil || lu.Entier("orion", cle) != 2 {
		t.Fatal("relecture", err)
	}
}

func TestOrionPauseScans(t *testing.T) {
	dir := t.TempDir()
	r := New(dir)
	if r.Entier("orion", "intervalle_min") != 10 || r.Entier("orion", "intervalle_max") != 20 {
		t.Fatal("défauts")
	}
	for _, p := range [][2]int{{0, 1}, {5, 3}, {1, 1441}, {1, 1440}, {7, 7}, {3, 8}} {
		err := r.Enregistrer(Valeurs{"orion": {"intervalle_min": p[0], "intervalle_max": p[1]}})
		if (err == nil) != (p[0] >= 1 && p[0] <= p[1] && p[1] <= 1440) {
			t.Fatal(p, err)
		}
	}
	lu := New(dir)
	if _, err := lu.Charger(); err != nil || lu.Entier("orion", "intervalle_min") != 3 || lu.Entier("orion", "intervalle_max") != 8 {
		t.Fatal("relecture", err)
	}
}
