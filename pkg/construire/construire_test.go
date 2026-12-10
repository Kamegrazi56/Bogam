package construire

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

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
	lectures int // nombre de lectures du jeu (pages de production + bonus + expéditions)
	expe     wrapper.ResultatsExpedition
	expeErr  error
	enCours  map[ogame.CelestialID][]ogame.ID
}

func (j *jeuFaux) Expeditions() (wrapper.ResultatsExpedition, error) {
	j.lectures++
	return j.expe, j.expeErr
}

func (j *jeuFaux) EnConstruction(id ogame.CelestialID) ([]ogame.ID, error) {
	return j.enCours[id], nil
}

func (j *jeuFaux) Planetes() ([]Planete, error) { return j.planetes, nil }
func (j *jeuFaux) Production(id ogame.CelestialID) (wrapper.ProductionPlanete, error) {
	j.lectures++
	if err := j.prodErr[id]; err != nil {
		return wrapper.ProductionPlanete{}, err
	}
	return j.prod[id], nil
}
func (j *jeuFaux) BonusTechs() ([]wrapper.BonusTech, error) {
	j.lectures++
	return j.techs, j.techsErr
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
	prix, _ := coutFormule(ogame.MetalMineID, 10) // niveau 11 : 3 459 de métal, 864 de cristal
	if prix.Metal != 3459 || prix.Crystal != 864 || !proche(m.CoutEq, float64(prix.Metal)+float64(prix.Crystal)*1.5) || !proche(m.Amortissement, m.CoutEq/(24*gainH)) {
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
	if !proche(a.CoutEq, 3459+864*1.5) || !proche(b.CoutEq, 3459+864*3) {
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
	j.prodErr = map[ogame.CelestialID]error{2: errors.New("page illisible")}
	j.techsErr = errors.New("bonus illisibles")
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Planetes != 1 {
		t.Errorf("une planète illisible ne doit pas empêcher le reste : %d planète(s)", res.Planetes)
	}
	if _, ok := trouver(res, "mine", 1, ogame.DeuteriumSynthesizerID); !ok {
		t.Error("les autres lignes doivent rester classées")
	}
	raisons := ""
	for _, n := range res.NonClasses {
		raisons += n.Raison + " | "
	}
	for _, attendu := range []string{"page illisible", "bonus illisibles"} {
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
	// Une page de production par planète (2), la page des bonus et les résultats d'expédition : 4 lectures,
	// jamais une par amélioration.
	if j.lectures != 4 {
		t.Errorf("%d lectures du jeu, 4 attendues", j.lectures)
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

// Chiffres relevés dans le vrai jeu le 08/12/2026 sur une planète (prix du niveau suivant) : la formule
// est exacte pour les mines et les bâtiments de forme de vie ; pour les recherches, le jeu demande
// moins (95 % pour la forme de vie, 91,35 % pour le Plasma).
func TestCoutFormuleCommeLeJeu(t *testing.T) {
	for _, c := range []struct {
		nom              string
		id               ogame.ID
		niveau           int64
		m, c, d          int64
		partDuJeu        float64 // part de la formule que le jeu demande réellement
		jeuM, jeuC, jeuD int64
	}{
		{"mine de métal 47→48", ogame.MetalMineID, 47, 11335493337, 2833873334, 0, 1, 11335493337, 2833873334, 0},
		{"mine de cristal 39→40", ogame.CrystalMineID, 39, 4384504911, 2192252455, 0, 1, 4384504911, 2192252455, 0},
		{"mine de deutérium 44→45", ogame.DeuteriumSynthesizerID, 44, 12594992596, 4198330865, 0, 1, 12594992596, 4198330865, 0},
		{"bâtiment de forme de vie 13110 14→15", 13110, 14, 437893890, 175157556, 87578778, 1, 437893890, 175157556, 87578778},
		{"recherche de forme de vie 11202 18→19", 11202, 18, 196559620, 280799457, 140399728, 0.95, 186731639, 266759484, 133379742},
		{"Plasma 22→23", ogame.PlasmaTechnologyID, 22, 8388608000, 16777216000, 4194304000, 0.9135, 7663228289, 15326456578, 3831614144},
	} {
		got, err := coutFormule(c.id, c.niveau)
		if err != nil {
			t.Fatal(c.nom, err)
		}
		if got.Metal != c.m || got.Crystal != c.c || got.Deuterium != c.d {
			t.Errorf("%s : formule %+v, attendu %d / %d / %d", c.nom, got, c.m, c.c, c.d)
		}
		// Écart avec le jeu : nul pour les mines et bâtiments, sinon la part annoncée (à 0,01 % près).
		if c.partDuJeu == 1 && (got.Metal != c.jeuM || got.Crystal != c.jeuC || got.Deuterium != c.jeuD) {
			t.Errorf("%s : la formule doit être identique au jeu", c.nom)
		}
		if c.partDuJeu != 1 && math.Abs(float64(c.jeuM)/float64(got.Metal)-c.partDuJeu) > 0.0001 {
			t.Errorf("%s : le jeu demande %.4f de la formule, %.4f annoncé", c.nom, float64(c.jeuM)/float64(got.Metal), c.partDuJeu)
		}
	}
	if _, err := coutFormule(ogame.ID(99999), 1); err == nil {
		t.Error("un identifiant inconnu doit être signalé")
	}
}

func TestRecherchesPortentLaMention(t *testing.T) {
	res, err := Analyser(jeuDeBase(), ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	vus := map[string]bool{}
	for _, l := range res.Lignes {
		avec := strings.Contains(l.Note, "légèrement surestimé")
		switch l.Type {
		case "plasma", "tech_lf":
			if !avec {
				t.Errorf("%s : la mention de surestimation manque", l.Type)
			}
		default:
			if avec {
				t.Errorf("%s : coût exact, pas de mention attendue", l.Type)
			}
		}
		vus[l.Type] = true
	}
	for _, typ := range []string{"mine", "plasma", "batiment_lf", "tech_lf"} {
		if !vus[typ] {
			t.Errorf("type %s absent du classement", typ)
		}
	}
}

// jeuAvecExpeditions : en plus de jeuDeBase, la technologie 14205 (niveau 18, 4,31 % de bonus sur chacune des
// deux planètes) augmente les ressources trouvées en expédition, et 49 résultats couvrent 48 h.
func jeuAvecExpeditions() *jeuFaux {
	j := jeuDeBase()
	j.techs = append(j.techs,
		wrapper.BonusTech{Planete: 1, Ressource: wrapper.RessourceExpedition, Case: 5, Niveau: 18, ID: 14205, Nom: "Détection améliorée", Total: 0.0431},
		wrapper.BonusTech{Planete: 2, Ressource: wrapper.RessourceExpedition, Case: 5, Niveau: 18, ID: 14205, Nom: "Détection améliorée", Total: 0.0431},
	)
	debut := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	j.expe = wrapper.ResultatsExpedition{Messages: 49, Pages: 1, Debut: debut, Fin: debut.Add(48 * time.Hour),
		Metal: 4900, Cristal: 980, Deuterium: 490}
	return j
}

func TestGainsExpedition(t *testing.T) {
	par := ParDefaut()
	par.BonusExpeditionAutre = 20
	res, err := Analyser(jeuAvecExpeditions(), par, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 49 résultats sur 48 h couvrent 49 h : 4 900 de métal en 49/24 jour = 2 400 par jour (480 de cristal, 240 de deutérium).
	r := res.Expedition
	if r == nil || r.Expeditions != 49 || !proche(r.Heures, 49) || !proche(r.RevenuJourM, 2400) || !proche(r.RevenuJourC, 480) || !proche(r.RevenuJourD, 240) {
		t.Fatalf("revenu mesuré : %+v", r)
	}
	if !proche(r.BonusLf, 0.0862) || !proche(r.BonusAutre, 0.2) {
		t.Errorf("bonus : %+v", r)
	}
	// Un niveau de plus : e = 0,0862 / 36 = 0,0023944 ; gain = revenu × e / (1 + 0,0862 + 0,2).
	e := 0.0862 / 36
	denom := 1 + 0.0862 + 0.2
	for _, p := range []ogame.CelestialID{1, 2} {
		l, ok := trouver(res, "tech_lf", p, 14205)
		if !ok {
			t.Fatalf("recherche d'expédition absente sur la planète %d", p)
		}
		if !proche(l.GainJourM, 2400*e/denom) || !proche(l.GainJourC, 480*e/denom) || !proche(l.GainJourD, 240*e/denom) {
			t.Errorf("gain d'expédition : %+v (attendu métal %.6f par jour)", l, 2400*e/denom)
		}
		eq := ParDefaut().Equivalent(2400*e/denom, 480*e/denom, 240*e/denom)
		if !proche(l.GainExpeEq, eq) || !proche(l.GainJourEq, eq) {
			t.Errorf("part d'expédition : %+v (attendu %.6f)", l, eq)
		}
		if !strings.Contains(l.Note, "gains d'expédition") || !strings.Contains(l.Note, "légèrement surestimé") {
			t.Errorf("note : %q", l.Note)
		}
	}
	// Le bonus supposé plus grand réduit le gain : un bonus « autre » de 0 donne plus.
	res0, _ := Analyser(jeuAvecExpeditions(), ParDefaut(), nil)
	a, _ := trouver(res, "tech_lf", 1, 14205)
	b, _ := trouver(res0, "tech_lf", 1, 14205)
	if !(b.GainJourM > a.GainJourM) {
		t.Errorf("sans autre bonus le gain doit être plus grand : %v contre %v", b.GainJourM, a.GainJourM)
	}
}

func TestExpeditionsPeuDeResultats(t *testing.T) {
	j := jeuAvecExpeditions()
	j.expe.Messages = 10 // moins de 20 résultats : la mesure n'est pas fiable
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := trouver(res, "tech_lf", 1, 14205); ok {
		t.Error("sans mesure fiable, la recherche d'expédition ne doit pas être classée")
	}
	vu := false
	for _, n := range res.NonClasses {
		if n.Nom == "Gains d'expédition" && strings.Contains(n.Raison, "pas assez de résultats") {
			vu = true
		}
	}
	if !vu || res.Expedition == nil {
		t.Errorf("la raison doit être dite : %+v", res.NonClasses)
	}
	// Moins de 12 h couvertes : même chose.
	j = jeuAvecExpeditions()
	j.expe.Fin = j.expe.Debut.Add(5 * time.Hour)
	res, _ = Analyser(j, ParDefaut(), nil)
	if _, ok := trouver(res, "tech_lf", 1, 14205); ok {
		t.Error("moins de 12 h : pas de classement des gains d'expédition")
	}
}

func TestExpeditionsIllisibles(t *testing.T) {
	j := jeuAvecExpeditions()
	j.expeErr = errors.New("messages inaccessibles")
	res, err := Analyser(j, ParDefaut(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Expedition != nil {
		t.Error("sans lecture, pas de résumé d'expédition")
	}
	if _, ok := trouver(res, "mine", 1, ogame.MetalMineID); !ok {
		t.Error("le reste du classement doit rester")
	}
	vu := false
	for _, n := range res.NonClasses {
		if strings.Contains(n.Raison, "messages inaccessibles") {
			vu = true
		}
	}
	if !vu {
		t.Errorf("l'erreur doit être dite : %+v", res.NonClasses)
	}
}

func TestParametresBonusExpedition(t *testing.T) {
	for _, mauvais := range []float64{-1, 1001, math.NaN(), math.Inf(1)} {
		p := ParDefaut()
		p.BonusExpeditionAutre = mauvais
		if p.Valider() == nil {
			t.Errorf("%v doit être refusé", mauvais)
		}
	}
	p := ParDefaut()
	p.BonusExpeditionAutre = 50
	if err := p.Valider(); err != nil {
		t.Error(err)
	}
}
