package defenses_test

import (
	"errors"
	"testing"

	"github.com/alaingilbert/ogame/pkg/defenses"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func etat() defenses.Etat {
	return defenses.Etat{
		Ressources:     ogame.Resources{Metal: 1000000000, Crystal: 1000000000, Deuterium: 1000000000},
		Constructibles: map[ogame.ID]bool{401: true, 402: true, 407: true, 408: true, 502: true, 503: true},
		Prix:           map[ogame.ID]ogame.Resources{401: {Metal: 2000}, 402: {Metal: 1500, Crystal: 500}, 407: {Metal: 10000, Crystal: 10000}, 408: {Metal: 50000, Crystal: 50000}, 502: {Metal: 8000, Deuterium: 2000}, 503: {Metal: 12500, Crystal: 2500, Deuterium: 10000}}, Silo: 2,
	}
}
func TestQuantite(t *testing.T) {
	tests := []struct {
		nom     string
		id      ogame.ID
		cible   int64
		lune    bool
		change  func(*defenses.Etat)
		attendu int64
	}{
		{"déjà présents et file", 401, 100, false, func(e *defenses.Etat) {
			e.Defenses.RocketLauncher = 30
			e.File = []ogame.Quantifiable{{ID: 401, Nbr: 40}}
		}, 30},
		{"objectif atteint", 401, 10, false, func(e *defenses.Etat) { e.Defenses.RocketLauncher = 10 }, 0},
		{"objectif réduit", 401, 10, false, func(e *defenses.Etat) { e.Defenses.RocketLauncher = 20 }, 0},
		{"ressources", 401, 100, false, func(e *defenses.Etat) { e.Ressources.Metal = 9000 }, 4},
		{"file bouclier", 407, 1, false, func(e *defenses.Etat) { e.File = []ogame.Quantifiable{{ID: 407, Nbr: 1}} }, 0},
		{"bouclier unique", 408, 20, false, nil, 1},
		{"missiles interdits sur lune", 502, 10, true, nil, 0},
		{"défenses sur lune", 401, 10, true, nil, 10},
		{"place missiles file comprise", 502, 100, false, func(e *defenses.Etat) {
			e.Defenses.InterplanetaryMissiles = 4
			e.File = []ogame.Quantifiable{{ID: 503, Nbr: 2}, {ID: 502, Nbr: 3}}
		}, 5},
		{"missile occupe deux places", 503, 100, false, func(e *defenses.Etat) { e.Defenses.AntiBallisticMissiles = 15 }, 2},
		{"silo plein", 502, 100, false, func(e *defenses.Etat) { e.Defenses.InterplanetaryMissiles = 10 }, 0},
		{"prérequis", 401, 10, false, func(e *defenses.Etat) { e.Constructibles[401] = false }, 0},
		{"travaux", 401, 10, false, func(e *defenses.Etat) { e.Travaux = true }, 0},
		{"plafond commande", 401, 200000, false, nil, 99999},
		{"désactivé", 401, 0, false, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.nom, func(t *testing.T) {
			e := etat()
			if tt.change != nil {
				tt.change(&e)
			}
			if n := defenses.Quantite(tt.id, tt.cible, e, tt.lune); n != tt.attendu {
				t.Fatalf("obtenu %d, attendu %d", n, tt.attendu)
			}
		})
	}
}

type fauxJeu struct {
	astres []defenses.Astre
	e      defenses.Etat
	appels []struct {
		id      ogame.CelestialID
		defense ogame.ID
		n       int64
	}
	err   error
	apres func()
}

func (j *fauxJeu) Astres() []defenses.Astre                   { return j.astres }
func (j *fauxJeu) Etat(defenses.Astre) (defenses.Etat, error) { return j.e, j.err }
func (j *fauxJeu) Construire(a defenses.Astre, id ogame.ID, n int64) error {
	j.appels = append(j.appels, struct {
		id      ogame.CelestialID
		defense ogame.ID
		n       int64
	}{a.ID, id, n})
	if j.apres != nil {
		j.apres()
	}
	return nil
}
func regler(t *testing.T, r *reglage.Reglages, v map[string]any) {
	t.Helper()
	if err := r.Enregistrer(reglage.Valeurs{defenses.Section: v}); err != nil {
		t.Fatal(err)
	}
}
func TestObjectifsPersistantsEtReconstruction(t *testing.T) {
	dir := t.TempDir()
	r := reglage.New(dir)
	if r.Actif(defenses.Section) {
		t.Fatal("actif par défaut")
	}
	regler(t, r, map[string]any{"actif": true, "planetes_401": 100, "lunes_401": 20})
	r = reglage.New(dir)
	if _, err := r.Charger(); err != nil {
		t.Fatal(err)
	}
	if !r.Actif(defenses.Section) || r.Entier(defenses.Section, "planetes_401") != 100 || r.Entier(defenses.Section, "lunes_401") != 20 {
		t.Fatal("objectifs perdus")
	}
	j := &fauxJeu{astres: []defenses.Astre{{ID: 1, Coord: ogame.Coordinate{Type: ogame.PlanetType}}, {ID: 2, Coord: ogame.Coordinate{Type: ogame.MoonType}}}, e: etat()}
	j.e.Defenses.RocketLauncher = 15
	defenses.New(r, func() defenses.Jeu { return j }, nil).Controler()
	if len(j.appels) != 2 || j.appels[0].n != 85 || j.appels[1].n != 5 || j.appels[1].id != 2 {
		t.Fatalf("objectifs distincts : %+v", j.appels)
	}
	// Passage suivant : une perte après attaque est reconstruite ; objectifs inchangés.
	j.appels = nil
	j.astres = j.astres[:1]
	j.e.Defenses.RocketLauncher = 70
	defenses.New(r, func() defenses.Jeu { return j }, nil).Controler()
	if len(j.appels) != 1 || j.appels[0].n != 30 {
		t.Fatalf("reconstruction : %+v", j.appels)
	}
	// La file couvre maintenant le manque, donc rien de plus ne part.
	j.appels = nil
	j.e.File = []ogame.Quantifiable{{ID: 401, Nbr: 30}}
	defenses.New(r, func() defenses.Jeu { return j }, nil).Controler()
	if len(j.appels) != 0 {
		t.Fatal("doublon de production")
	}
}
func TestArretsEtErreurs(t *testing.T) {
	for _, cas := range []string{"inactif", "repos", "lecture échouée", "arrêt en cours", "ressources partagées"} {
		t.Run(cas, func(t *testing.T) {
			r := reglage.New(t.TempDir())
			regler(t, r, map[string]any{"actif": cas != "inactif", "planetes_401": 10, "planetes_402": 10})
			j := &fauxJeu{astres: []defenses.Astre{{ID: 1, Coord: ogame.Coordinate{Type: ogame.PlanetType}}}, e: etat()}
			if cas == "lecture échouée" {
				j.err = errors.New("indisponible")
			}
			if cas == "arrêt en cours" {
				j.apres = func() { regler(t, r, map[string]any{"actif": false}) }
			}
			if cas == "ressources partagées" {
				j.e.Ressources.Metal = 20000
			}
			defenses.New(r, func() defenses.Jeu { return j }, func() bool { return cas == "repos" }).Controler()
			attendu := 0
			if cas == "arrêt en cours" || cas == "ressources partagées" {
				attendu = 1
			}
			if len(j.appels) != attendu {
				t.Fatalf("%d commandes au lieu de %d", len(j.appels), attendu)
			}
		})
	}
}
func TestLimitesReglages(t *testing.T) {
	r := reglage.New(t.TempDir())
	for _, v := range []map[string]any{{"planetes_407": 2}, {"lunes_408": 2}, {"planetes_401": -1}, {"planetes_401": 1000000000}, {"planetes_401": 1.5}, {"lunes_502": 1}} {
		if err := r.Enregistrer(reglage.Valeurs{defenses.Section: v}); err == nil {
			t.Fatalf("valeur invalide acceptée : %v", v)
		}
	}
}

func TestDepensesDefenses(t *testing.T) {
	r := reglage.New(t.TempDir())
	regler(t, r, map[string]any{"actif": true, "planetes_401": 100})
	for _, n := range []int64{99, 100} {
		j := &fauxJeu{astres: []defenses.Astre{{ID: 1, Coord: ogame.Coordinate{Type: ogame.PlanetType}}}, e: etat()}
		j.e.Ressources = ogame.Resources{}
		j.e.File = []ogame.Quantifiable{{ID: 401, Nbr: n}}
		tache := defenses.New(r, func() defenses.Jeu { return j }, nil)
		tache.Controler()
		if a, i := tache.Suivi.BilanDepenses(); a != (n < 100) || i {
			t.Fatal(n, a, i)
		}
	}
}

func TestDepensesLotApresCommande(t *testing.T) {
	r := reglage.New(t.TempDir())
	regler(t, r, map[string]any{"actif": true, "planetes_401": 100})
	j := &fauxJeu{astres: []defenses.Astre{{ID: 12, Coord: ogame.Coordinate{Type: ogame.PlanetType}}}, e: etat()}
	j.e.Defenses.RocketLauncher = 30
	j.e.Ressources = ogame.Resources{Metal: 20000}
	j.e.File = []ogame.Quantifiable{{ID: 401, Nbr: 40}}
	tache := defenses.New(r, func() defenses.Jeu { return j }, nil)
	tache.Controler()
	_, _, liste := tache.Suivi.DetailDepenses()
	if len(liste) != 1 || liste[0].Astre != 12 || liste[0].Acquis != 80 || liste[0].File != 50 || liste[0].Financable || liste[0].Motif != "Manque 40000 métal" {
		t.Fatal(liste)
	}
}
