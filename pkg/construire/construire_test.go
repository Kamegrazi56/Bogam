package construire

import (
	"errors"
	"math"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// jeuFaux rend des chiffres choisis pour que les gains se calculent de tête.
type jeuFaux struct {
	planetes []Planete
	prod     map[ogame.CelestialID]wrapper.ProductionPlanete
	prodErr  map[ogame.CelestialID]error
	techs    []wrapper.BonusTech
	techsErr error
	couts    map[ogame.ID]ogame.Resources
	coutErr  map[ogame.ID]error
	appels   []ogame.ID
}

func (j *jeuFaux) Planetes() ([]Planete, error) { return j.planetes, nil }
func (j *jeuFaux) Production(id ogame.CelestialID) (wrapper.ProductionPlanete, error) {
	if err := j.prodErr[id]; err != nil {
		return wrapper.ProductionPlanete{}, err
	}
	return j.prod[id], nil
}
func (j *jeuFaux) BonusTechs() ([]wrapper.BonusTech, error) { return j.techs, j.techsErr }
func (j *jeuFaux) Cout(_ ogame.CelestialID, id ogame.ID) (ogame.Resources, error) {
	j.appels = append(j.appels, id)
	if err := j.coutErr[id]; err != nil {
		return ogame.Resources{}, err
	}
	return j.couts[id], nil
}

func palier(id ogame.ID, nom string, niveau int64, m, c, d float64) wrapper.LigneProduction {
	return wrapper.LigneProduction{ID: id, Libelle: nom, Niveau: niveau, APalier: true, Metal: m, Cristal: c, Deuterium: d}
}

func proche(a, b float64) bool { return math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(b)) }

// Deux planètes. A : mine de métal niveau 10 (ligne 1000), bonus Plasma 200 (niveau 20) et Géologue 100,
// mine de deutérium niveau 5 (ligne 400), bâtiment de forme de vie 13110 niveau 4 qui donne 80 de deutérium.
// B : mine de métal 2000, mine de deutérium 800, le même bâtiment au niveau 0.
func jeuDeBase() *jeuFaux {
	a := wrapper.ProductionPlanete{Lignes: []wrapper.LigneProduction{
		palier(ogame.MetalMineID, "Mine de métal", 10, 1000, 0, 0),
		palier(ogame.DeuteriumSynthesizerID, "Synthétiseur de deutérium", 5, 0, 0, 400),
		palier(ogame.FusionReactorID, "Centrale de fusion", 3, 0, 0, -50), // consomme : ne compte pas comme bonus
		palier(ogame.PlasmaTechnologyID, "Technologie Plasma", 20, 200, 0, 0),
		{ID: 1001, Libelle: "Géologue", Metal: 100},
		palier(13110, "Synthétiseur de test", 4, 0, 0, 80),
		palier(13112, "Réservoir de test", 6, 0, 0, 0), // aucun effet sur la production
	}}
	b := wrapper.ProductionPlanete{Lignes: []wrapper.LigneProduction{
		palier(ogame.MetalMineID, "Mine de métal", 10, 2000, 0, 0),
		palier(ogame.DeuteriumSynthesizerID, "Synthétiseur de deutérium", 5, 0, 0, 800),
		palier(ogame.PlasmaTechnologyID, "Technologie Plasma", 20, 400, 0, 0),
		palier(13110, "Synthétiseur de test", 0, 0, 0, 0),
		palier(13112, "Réservoir de test", 0, 0, 0, 0),
	}}
	return &jeuFaux{
		planetes: []Planete{{ID: 1, Nom: "A"}, {ID: 2, Nom: "B"}},
		prod:     map[ogame.CelestialID]wrapper.ProductionPlanete{1: a, 2: b},
		techs: []wrapper.BonusTech{
			{Planete: 1, Ressource: "metal", Case: 2, Niveau: 18, ID: 11202, Nom: "Extracteurs", Total: 0.0180},
			{Planete: 2, Ressource: "metal", Case: 2, Niveau: 18, ID: 11202, Nom: "Extracteurs", Total: 0.0180},
		},
		couts: map[ogame.ID]ogame.Resources{
			ogame.MetalMineID: {Metal: 1000, Crystal: 200}, ogame.DeuteriumSynthesizerID: {Metal: 500, Crystal: 100, Deuterium: 50},
			ogame.PlasmaTechnologyID: {Metal: 6000, Crystal: 3000, Deuterium: 1000}, 13110: {Metal: 4000}, 11202: {Metal: 9000},
		},
		coutErr: map[ogame.ID]error{},
	}
}

func trouver(res Resultat, typ string, planete ogame.CelestialID, id ogame.ID) (Ligne, bool) {
	for _, l := range res.Lignes {
		if l.Type == typ && l.Planete == planete && l.ID == id {
			return l, true
		}
	}
	return Ligne{}, false
}

func TestAnalyserGains(t *testing.T) {
	res, err := Analyser(jeuDeBase(), ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Planetes != 2 {
		t.Errorf("planètes lues : %d", res.Planetes)
	}

	// Mine de métal de A : ligne 1000, multiplicateur 1 + (200 + 100)/1000 = 1,3, saut de niveau 10→11 de +21 %.
	m, ok := trouver(res, "mine", 1, ogame.MetalMineID)
	if !ok {
		t.Fatalf("mine de métal de A absente : %+v", res.Lignes)
	}
	gainH := 1000 * 0.21 * 1.3
	if !proche(m.GainJourM, 24*gainH) || m.GainJourC != 0 || m.GainJourD != 0 {
		t.Errorf("gain de la mine : %+v (attendu %.4f par jour)", m, 24*gainH)
	}
	if m.CoutEq != 1000+200*1.5 || !proche(m.Amortissement, m.CoutEq/(24*gainH)) {
		t.Errorf("coût / amortissement : %+v", m)
	}
	if m.Niveau != 10 || m.Nom != "Mine de métal" || m.PlaneteNom != "A" {
		t.Errorf("fiche de la mine : %+v", m)
	}

	// Mine de deutérium de A : la consommation de la fusion (-50) n'est PAS un bonus : multiplicateur 1.
	d, _ := trouver(res, "mine", 1, ogame.DeuteriumSynthesizerID)
	gD := 400 * (g(6)/g(5) - 1) * 1.0
	// Le bâtiment de forme de vie (80 de deutérium) est un bonus de la planète : il compte dans le multiplicateur.
	gD = 400 * (g(6)/g(5) - 1) * (1 + 80.0/400)
	if !proche(d.GainJourD, 24*gD) {
		t.Errorf("gain de la mine de deutérium : %v (attendu %v)", d.GainJourD, 24*gD)
	}

	// Plasma : (200 + 400) / 20 = 30 de métal par heure, pour toutes les planètes ; coût lu une fois.
	var plasma Ligne
	for _, l := range res.Lignes {
		if l.Type == "plasma" {
			plasma = l
		}
	}
	if plasma.ID != ogame.PlasmaTechnologyID || !proche(plasma.GainJourM, 24*30) || plasma.Niveau != 20 {
		t.Errorf("plasma : %+v", plasma)
	}

	// Bâtiment de forme de vie : 80 / (4 × 400) = 0,05 par niveau de la mine de deutérium.
	// A : +0,05 × 400 = 20 par heure ; B (niveau 0) : +0,05 × 800 = 40 par heure.
	ba, _ := trouver(res, "batiment_lf", 1, 13110)
	bb, ok := trouver(res, "batiment_lf", 2, 13110)
	if !ok || !proche(ba.GainJourD, 24*20) || !proche(bb.GainJourD, 24*40) {
		t.Errorf("bâtiments de forme de vie : A=%+v B=%+v", ba, bb)
	}
	if _, trouve := trouver(res, "batiment_lf", 1, 13112); trouve {
		t.Error("un bâtiment sans effet sur la production ne doit pas être classé")
	}

	// Technologie : bonus par niveau 0,018/18 = 0,001 ; somme des lignes de mine de métal = 3000 ; gain 3 par heure.
	ta, ok := trouver(res, "tech_lf", 1, 11202)
	tb, _ := trouver(res, "tech_lf", 2, 11202)
	if !ok || !proche(ta.GainJourM, 24*3) || !proche(tb.GainJourM, 24*3) {
		t.Errorf("technologies : A=%+v B=%+v", ta, tb)
	}

	// Classement : du plus court amortissement au plus long.
	for i := 1; i < len(res.Lignes); i++ {
		if res.Lignes[i-1].Amortissement > res.Lignes[i].Amortissement {
			t.Fatalf("classement non trié à la ligne %d", i)
		}
	}
	// Le réservoir sans effet est expliqué dans les non classés.
	vu := false
	for _, n := range res.NonClasses {
		if n.Nom == "Réservoir de test" && n.Raison != "" {
			vu = true
		}
	}
	if !vu {
		t.Errorf("le bâtiment sans effet doit être expliqué : %+v", res.NonClasses)
	}
}

func TestAnalyserTauxChangentLeClassement(t *testing.T) {
	r1, err := Analyser(jeuDeBase(), ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	p := ParDefaut()
	p.TauxCristal = 1 // le cristal vaut alors 3 fois le métal (3 : 1)
	r2, err := Analyser(jeuDeBase(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := trouver(r1, "mine", 1, ogame.MetalMineID)
	b, _ := trouver(r2, "mine", 1, ogame.MetalMineID)
	if a.CoutEq != 1300 || b.CoutEq != 1600 {
		t.Errorf("coût en équivalent métal : %v puis %v", a.CoutEq, b.CoutEq)
	}
	if err := (Parametres{TauxMetal: 3, TauxCristal: 0, TauxDeuterium: 1}).Valider(); err == nil {
		t.Error("un taux nul doit être refusé")
	}
	if _, err := Analyser(jeuDeBase(), Parametres{}, nil); err == nil {
		t.Error("des taux absents doivent être refusés")
	}
}

func TestAnalyserErreursPartielles(t *testing.T) {
	j := jeuDeBase()
	j.coutErr[ogame.MetalMineID] = errors.New("le jeu ne répond pas")
	j.prodErr = map[ogame.CelestialID]error{2: errors.New("page illisible")}
	j.techsErr = errors.New("bonus illisibles")
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Planetes != 1 {
		t.Errorf("une planète illisible ne doit pas empêcher le reste : %d planète(s)", res.Planetes)
	}
	if _, ok := trouver(res, "mine", 1, ogame.MetalMineID); ok {
		t.Error("une mine dont le coût est illisible ne doit pas être classée")
	}
	if _, ok := trouver(res, "mine", 1, ogame.DeuteriumSynthesizerID); !ok {
		t.Error("les autres lignes doivent rester classées")
	}
	raisons := ""
	for _, n := range res.NonClasses {
		raisons += n.Raison + " | "
	}
	for _, attendu := range []string{"le jeu ne répond pas", "page illisible", "bonus illisibles"} {
		if !contient(raisons, attendu) {
			t.Errorf("la raison %q doit être dite : %s", attendu, raisons)
		}
	}
	for _, l := range res.Lignes {
		if l.Type == "tech_lf" {
			t.Error("sans la page des bonus, aucune technologie ne doit être classée")
		}
	}
}

func contient(s, sous string) bool {
	for i := 0; i+len(sous) <= len(s); i++ {
		if s[i:i+len(sous)] == sous {
			return true
		}
	}
	return false
}

func TestAnalyserSansPlaneteNiNiveau(t *testing.T) {
	if _, err := Analyser(&jeuFaux{}, ParDefaut(), nil); err == nil {
		t.Error("sans planète, l'analyse doit s'arrêter avec une raison")
	}
	// Une mine au niveau 0 : sa ligne ne dit rien du gain, on ne devine pas.
	j := jeuDeBase()
	j.prod[1] = wrapper.ProductionPlanete{Lignes: []wrapper.LigneProduction{palier(ogame.MetalMineID, "Mine de métal", 0, 0, 0, 0)}}
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := trouver(res, "mine", 1, ogame.MetalMineID); ok {
		t.Error("une mine au niveau 0 ne doit pas être classée")
	}
}

func TestAnalyserNeLanceRien(t *testing.T) {
	// L'interface Jeu n'a que des lectures : aucune méthode ne peut construire. Ce test garde la liste.
	var _ Jeu = (*jeuFaux)(nil)
	j := jeuDeBase()
	if _, err := Analyser(j, ParDefaut(), func(string, int, int) {}); err != nil {
		t.Fatal(err)
	}
	if len(j.appels) == 0 {
		t.Error("les coûts doivent être lus")
	}
}

func TestCoordTexte(t *testing.T) {
	if got := coordTexte(ogame.Coordinate{Galaxy: 2, System: 98, Position: 15, Type: ogame.PlanetType}); got != "[2:98:15]" {
		t.Errorf("coordonnées : %q", got)
	}
	if got := coordTexte(ogame.Coordinate{}); got != "" {
		t.Errorf("coordonnées vides : %q", got)
	}
}
