package construire

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/labstack/echo/v4"
)

func ligneTest(nom string, id ogame.ID, niveau int64, coutEq, gain float64, enCours bool) Ligne {
	return Ligne{Type: "mine", ID: id, Nom: "Mine", PlaneteNom: nom, Niveau: niveau, CoutM: int64(coutEq), CoutEq: coutEq,
		GainJourEq: gain, Amortissement: coutEq / gain, EnConstruction: enCours}
}

func TestGrouper(t *testing.T) {
	g := Grouper([]Ligne{
		ligneTest("A", 3, 43, 100, 10, true), // en construction : ne retient pas le groupe au niveau 43
		ligneTest("B", 3, 44, 200, 10, false),
		ligneTest("C", 3, 44, 200, 30, false),
		ligneTest("D", 3, 45, 400, 10, false), // déjà plus haut : pas comptée
		ligneTest("A", 1, 10, 50, 10, true),
		ligneTest("B", 1, 10, 50, 10, true),
	})
	if len(g) != 2 {
		t.Fatalf("une ligne par amélioration : %+v", g)
	}
	// Triées par amortissement : 100/20 = 5 jours, puis 400/40 = 10 jours.
	m, s := g[0], g[1]
	if s.ID != 3 || s.Niveau != 44 || s.Concernees != 2 || s.Construction != 1 || s.Devant != 1 || !s.Lancable ||
		s.CoutEq != 400 || s.CoutM != 400 || s.GainJourEq != 40 || s.Amortissement != 10 || strings.Join(s.Planetes, ",") != "B,C" {
		t.Errorf("synthétiseur : %+v", s)
	}
	if m.ID != 1 || m.Lancable || m.Construction != 2 || m.Concernees != 2 || m.Niveau != 10 || m.Amortissement != 5 {
		t.Errorf("tout en construction : %+v", m)
	}
}

// Le classement réunit les planètes, et une construction en cours lue dans le jeu est prise en compte.
func TestAnalyserGroupes(t *testing.T) {
	j := jeuDeBase()
	j.enCours = map[ogame.CelestialID][]ogame.ID{2: {ogame.MetalMineID}}
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	vus := map[string]bool{}
	for _, g := range res.Groupes {
		k := g.Type + g.ID.String()
		if vus[k] {
			t.Errorf("%s en double", g.Nom)
		}
		vus[k] = true
		if g.ID == ogame.MetalMineID && (g.Concernees != 1 || g.Construction != 1 || g.Planetes[0] != "A") {
			t.Errorf("mine de métal : %+v", g)
		}
		if g.ID == ogame.DeuteriumSynthesizerID && g.Concernees != 2 {
			t.Errorf("synthétiseur : %+v", g)
		}
	}
	if len(res.Groupes) == 0 || len(res.Groupes) >= len(res.Lignes) {
		t.Errorf("%d groupes pour %d lignes", len(res.Groupes), len(res.Lignes))
	}
}

// Le dernier classement est retrouvé après un redémarrage, sans relire le jeu.
func TestClassementGarde(t *testing.T) {
	dir := t.TempDir()
	c := New(dir, func() Jeu { return jeuDeBase() })
	if err := c.ChargerClassement(); err != nil || c.resultat != nil {
		t.Fatalf("sans fichier : %v", err)
	}
	if err := c.demarrer(); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return !c.etatJSON().EnCours })
	avant := c.etatJSON().Resultat

	c2 := New(dir, nil) // robot pas encore connecté
	if err := c2.ChargerClassement(); err != nil {
		t.Fatal(err)
	}
	apres := c2.etatJSON().Resultat
	if apres == nil || !apres.Date.Equal(avant.Date) || len(apres.Groupes) != len(avant.Groupes) || apres.Groupes[0].Amortissement != avant.Groupes[0].Amortissement {
		t.Fatalf("classement retrouvé : %+v", apres)
	}
	e := echo.New()
	c2.Routes(e)
	if w := requete(e, http.MethodGet, "/construire/api", "", nil); !strings.Contains(w.Body.String(), `"groupes"`) || !strings.Contains(w.Body.String(), `"lancable"`) {
		t.Error("la page doit recevoir les groupes")
	}
	// Fichier abîmé : erreur dite, pas de classement.
	if err := os.WriteFile(c2.cheminClassement(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	c3 := New(dir, nil)
	if err := c3.ChargerClassement(); err == nil || c3.resultat != nil {
		t.Error("fichier abîmé accepté")
	}
}
