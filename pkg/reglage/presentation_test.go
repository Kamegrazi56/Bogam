package reglage

import (
	"encoding/json"
	"strings"
	"testing"
)

// Chaque réglage du catalogue doit être rangé dans un groupe, une seule fois, et chaque tâche dans
// une famille : sinon un réglage pourrait disparaître de la page.
func TestPresentationCouvreTout(t *testing.T) {
	p := presentationPage()
	famDe := map[string]int{}
	for _, f := range p.Familles {
		for _, k := range f.Cles {
			famDe[k]++
		}
	}
	for _, s := range Catalogue() {
		if famDe[s.Cle] != 1 {
			t.Errorf("tâche %q : dans %d familles (1 attendue)", s.Cle, famDe[s.Cle])
		}
		r, ok := p.Rubriques[s.Cle]
		if !ok {
			t.Errorf("tâche %q : présentation absente", s.Cle)
			continue
		}
		if r.Consequences == "" {
			t.Errorf("tâche %q : détails absents", s.Cle)
		}
		if r.Intro == "" {
			t.Errorf("tâche %q : introduction absente", s.Cle)
		}
		rangé := map[string]int{}
		for _, g := range r.Groupes {
			if g.Titre == "" || len(g.Cles) == 0 {
				t.Errorf("tâche %q : groupe vide ou sans titre", s.Cle)
			}
			for _, k := range g.Cles {
				rangé[k]++
			}
		}
		for _, c := range s.Champs {
			if rangé[c.Cle] != 1 {
				t.Errorf("tâche %q, réglage %q : rangé %d fois (1 attendue)", s.Cle, c.Cle, rangé[c.Cle])
			}
			delete(rangé, c.Cle)
		}
		for k := range rangé {
			t.Errorf("tâche %q : le groupe cite %q, absent du catalogue", s.Cle, k)
		}
	}
	for k := range famDe {
		trouvé := false
		for _, s := range Catalogue() {
			trouvé = trouvé || s.Cle == k
		}
		if !trouvé {
			t.Errorf("la famille cite la tâche %q, absente du catalogue", k)
		}
	}
	// Expéditions : les groupes, dans cet ordre.
	want := []string{"Départs", "Vaisseaux par expédition", "Durée et carburant", "Envois et retours", "Planning des expéditions"}
	got := p.Rubriques["expeditions"].Groupes
	if len(got) != len(want) {
		t.Fatalf("expéditions : %d groupes, %d attendus", len(got), len(want))
	}
	for i := range want {
		if got[i].Titre != want[i] {
			t.Errorf("expéditions, groupe %d : %q, %q attendu", i+1, got[i].Titre, want[i])
		}
	}
}

// La page servie contient la présentation (JSON valide) et plus le marqueur.
func TestPageContientPresentation(t *testing.T) {
	h := string(pageHTML)
	if strings.Contains(h, marquePresentation) {
		t.Fatal("la présentation n'a pas été insérée dans la page")
	}
	if strings.Count(page, marquePresentation) != 1 {
		t.Fatal("le marqueur doit apparaître une seule fois dans le modèle")
	}
	i := strings.Index(h, "const PRES = ")
	if i < 0 {
		t.Fatal("PRES absent")
	}
	dec := json.NewDecoder(strings.NewReader(h[i+len("const PRES = "):]))
	var p presentation
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("présentation illisible dans la page : %v", err)
	}
	if len(p.Familles) != 4 || len(p.Rubriques) != 19 {
		t.Fatalf("familles %d, rubriques %d", len(p.Familles), len(p.Rubriques))
	}
	if strings.Contains(h, marqueIcones) {
		t.Fatal("les icônes officielles n'ont pas été insérées dans la page")
	}
	j := strings.Index(h, "const ICONES = ")
	if j < 0 {
		t.Fatal("ICONES absent")
	}
	var icones map[string]string
	if err := json.NewDecoder(strings.NewReader(h[j+len("const ICONES = "):])).Decode(&icones); err != nil {
		t.Fatalf("icônes illisibles dans la page : %v", err)
	}
	for cle := range correspondanceIcones {
		if !strings.Contains(icones[cle], `width="24" height="24"`) {
			t.Errorf("icône %q manquante ou mauvaise taille : %q", cle, icones[cle])
		}
	}
}

func TestAvertissementsReglages(t *testing.T) {
	for cle, r := range presentationPage().Rubriques {
		switch cle {
		case "slots", "sommeil", "ferraillage":
			if r.Risque == "" {
				t.Errorf("%s : avertissement absent", cle)
			}
		case "expeditions":
			if r.Risque != "Pertes de vaisseaux possibles." {
				t.Errorf("expéditions : avertissement inattendu %q", r.Risque)
			}
		default:
			if r.Risque != "" {
				t.Errorf("%s : encadré inattendu %q", cle, r.Risque)
			}
		}
	}
}
