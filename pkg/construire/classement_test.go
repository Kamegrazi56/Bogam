package construire

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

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

func TestActualiserObjectifDetection(t *testing.T) {
	dir := t.TempDir()
	c := New(dir, nil)
	f := deuxPlanetes()
	c.Brancher(func() JeuAction { return f }, nil)
	d := Demande{Type: "tech_lf", ID: 14205, Niveau: 18, Nom: "Détection"}
	r := &Resultat{Planetes: 16}
	f.planetes = nil
	for id := 1; id <= 16; id++ {
		p := pl(int64(id), "Colonie")
		f.planetes = append(f.planetes, p)
		e := EtatPlanete{Concernee: true, Niveau: 19}
		if id == 16 {
			e.Niveau = 18
			e.Occupee = "recherche en cours"
			e.EnConstruction = true
		}
		f.etats[p.ID] = e
		l := ligneTest(p.Nom, d.ID, 19, 100, 10, id == 14 || id == 15)
		if id >= 14 {
			l.Niveau = 18
		}
		l.Planete, l.Type = p.ID, d.Type
		r.Lignes = append(r.Lignes, l)
	}
	r.Date = time.Now()
	r.Groupes = Grouper(r.Lignes)
	c.resultat = r
	pause := pauseLecture
	pauseLecture = 0
	defer func() { pauseLecture = pause }()
	if err := c.preparerPlan(d); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return c.etatJSON().Plan.Etape == EtapeFini })
	g := c.etatJSON().Resultat.Groupes[0]
	if g.Lancable || g.Concernees != 0 || g.Devant != 15 || g.Construction != 1 || g.CoutEq != 0 || len(f.envois)+len(f.lancees) != 0 {
		t.Fatal(g)
	}
	if !r.Groupes[0].Lancable {
		t.Fatal("ancien résultat modifié")
	}
	if err := c.preparerPlan(d); err == nil {
		t.Fatal("relance acceptée")
	}
	relu := New(dir, nil)
	if err := relu.ChargerClassement(); err != nil || relu.resultat.Groupes[0].Lancable {
		t.Fatal("classement perdu", err)
	}
}

func TestActualiserObjectifPartiel(t *testing.T) {
	c := New(t.TempDir(), nil)
	a := ligneTest("A", demMine.ID, 10, 100, 10, false)
	b := ligneTest("B", demMine.ID, 10, 200, 20, false)
	a.Planete, b.Planete = 1, 2
	lignes := []Ligne{a, b}
	c.resultat = &Resultat{Lignes: lignes, Groupes: Grouper(lignes)}
	c.plan = &Plan{Demande: demMine, Etape: EtapeFini, Cibles: []CiblePlan{{ID: 1, Etat: CibleLancee}, {ID: 2, Etat: CibleEcartee, Message: "file occupée par un autre bâtiment", Vers: 11}}}
	c.actualiserObjectif()
	g := c.resultat.Groupes[0]
	if !g.Lancable || g.Concernees != 1 || g.Planetes[0] != "B" || g.CoutM != 200 || g.Construction != 1 {
		t.Fatal(g)
	}
}

func TestActualiserObjectifPlasma(t *testing.T) {
	c := New(t.TempDir(), nil)
	l := ligneTest("Compte", ogame.PlasmaTechnologyID, 10, 100, 10, false)
	l.Type, l.Planete = "plasma", 1
	lignes := []Ligne{l}
	c.resultat = &Resultat{Lignes: lignes, Groupes: Grouper(lignes)}
	c.plan = &Plan{Demande: Demande{Type: l.Type, ID: l.ID, Niveau: l.Niveau}, Etape: EtapeFini, Cibles: []CiblePlan{{ID: 2, Atteint: true, Vers: 12}}}
	c.actualiserObjectif()
	if g := c.resultat.Groupes[0]; g.Lancable || g.Devant != 1 || g.Construction != 0 {
		t.Fatal(g)
	}
}

func TestActualiserObjectifAncienOnglet(t *testing.T) {
	c := New(t.TempDir(), nil)
	f := deuxPlanetes()
	c.Brancher(func() JeuAction { return f }, nil)
	for _, groupes := range [][]Groupe{nil, {{Type: demMine.Type, ID: demMine.ID, Niveau: demMine.Niveau + 1, Lancable: true}}} {
		c.resultat = &Resultat{Groupes: groupes}
		if err := c.preparerPlan(demMine); err == nil || c.plan != nil {
			t.Fatal("un ancien onglet a pu créer un plan obsolète")
		}
	}
}
