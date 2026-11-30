package cargos

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif    bool
	entiers  map[string]int
	textes   map[string]string
	booleens map[string]bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }
func (p *param) Booleen(_, cle string) bool { return p.booleens[cle] }

type envoi struct {
	de     Cible
	dest   ogame.Coordinate
	n      int64
	charge ogame.Resources
}

type construction struct {
	sur Cible
	n   int64
}

// jeuFaux : aucune requête réelle ; compte les actions demandées.
type jeuFaux struct {
	cibles        []Cible
	etat          Etat
	inv           map[ogame.CelestialID]Inventaire
	capUnit       int64
	prix          ogame.Resources
	carburant     int64
	refuserEnvoi  bool
	refuserBuild  bool
	envois        []envoi
	constructions []construction
	lectures      int
}

func (j *jeuFaux) Cibles() ([]Cible, error) { return append([]Cible{}, j.cibles...), nil }
func (j *jeuFaux) Etat() (Etat, error)      { return j.etat, nil }
func (j *jeuFaux) Inventaire(c Cible) (Inventaire, error) {
	j.lectures++
	return j.inv[c.ID], nil
}
func (j *jeuFaux) CapaciteCargo(bool) (int64, error)                      { return j.capUnit, nil }
func (j *jeuFaux) PrixCargo(bool) (ogame.Resources, error)                { return j.prix, nil }
func (j *jeuFaux) Carburant(_, _ ogame.Coordinate, _ bool, n int64) int64 { return j.carburant * n }
func (j *jeuFaux) Distance(a, b ogame.Coordinate) int64 {
	d := a.System - b.System
	if d < 0 {
		d = -d
	}
	return d
}
func (j *jeuFaux) Construire(c Cible, _ bool, n int64) error {
	if j.refuserBuild {
		return errors.New("refusé")
	}
	j.constructions = append(j.constructions, construction{c, n})
	return nil
}
func (j *jeuFaux) Envoyer(c Cible, dest ogame.Coordinate, _ bool, n int64, charge ogame.Resources) error {
	if j.refuserEnvoi {
		return errors.New("refusé")
	}
	j.envois = append(j.envois, envoi{c, dest, n, charge})
	return nil
}

func co(g, s, p int64) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}
}

func planete(id int, s int64) Cible { return Cible{ID: ogame.CelestialID(id), Coord: co(1, s, 8)} }
func lune(id int, s int64) Cible {
	c := co(1, s, 8)
	c.Type = ogame.MoonType
	return Cible{ID: ogame.CelestialID(id), Coord: c, Lune: true}
}

// nouveau : tâche allumée, cargos de 100, trois planètes (1:10, 1:20, 1:30), cible 1:10:8 (la première),
// minimum 500, rien à construire.
func nouveau() (*Tache, *param, *jeuFaux) {
	p := &param{actif: true,
		entiers:  map[string]int{CleParPassage: 50, CleRessourcesMin: 500, CleSlotsLibres: 1, CleIntervalleMin: 30, CleIntervalleMax: 60},
		textes:   map[string]string{CleCible: "1:10:8"},
		booleens: map[string]bool{CleGrands: true, CleLimiter: true, CleSauterSiTransport: true}}
	j := &jeuFaux{
		cibles: []Cible{planete(1, 10), planete(2, 20), planete(3, 30)},
		etat:   Etat{Utilises: 0, Total: 10},
		inv: map[ogame.CelestialID]Inventaire{
			1: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}},
			2: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 1000, Crystal: 500}},
			3: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 100}},
		},
		capUnit: 100,
		prix:    ogame.Resources{Metal: 2000, Crystal: 2000},
	}
	t := New(p, func() Jeu { return j }, nil)
	t.pause = nil
	return t, p, j
}

func TestEteinteNeFaitRien(t *testing.T) {
	tache, p, j := nouveau()
	p.actif = false
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 || len(j.constructions) != 0 {
		t.Fatal("la tâche éteinte a agi")
	}
}

func TestSansCibleNiCargosNeFaitRien(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCible] = ""
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 || len(j.constructions) != 0 {
		t.Fatal("la tâche a agi sans réglage")
	}
	if tache.message == "" {
		t.Error("pas de message")
	}
}

func TestRéglageInvalide(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCible] = "n'importe quoi"
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 {
		t.Fatal("la tâche a agi avec une cible invalide")
	}
	p.textes[CleCible] = "1:10:8"
	p.textes[CleExclure] = "pas des coordonnées"
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 {
		t.Fatal("la tâche a agi avec une exclusion invalide")
	}
}

func TestSommeilNeFaitRien(t *testing.T) {
	tache, _, j := nouveau()
	tache.dort = func() bool { return true }
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 {
		t.Fatal("la tâche a agi pendant le sommeil")
	}
}

func TestPasDeJeuNeFaitRien(t *testing.T) {
	tache, _, _ := nouveau()
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	if tache.message == "" {
		t.Error("pas de message")
	}
}

func TestRapatrieVersLaCibleSansLaToucher(t *testing.T) {
	tache, _, j := nouveau()
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].de.ID != 2 {
		t.Fatalf("envois : %+v", j.envois)
	}
	for _, e := range j.envois {
		if e.de.ID == 1 {
			t.Fatal("la cible s'envoie à elle-même")
		}
		if e.dest != co(1, 10, 8) {
			t.Errorf("mauvaise destination %+v", e.dest)
		}
	}
	// planète 3 : 100 < minimum 500, rien ne part.
	for _, e := range j.envois {
		if e.de.ID == 3 {
			t.Fatal("envoi sous le minimum")
		}
	}
	if len(j.constructions) != 0 {
		t.Fatal("construction sans cargos à avoir")
	}
}

func TestDeuxiemeTourAvantLIntervalleNeFaitRien(t *testing.T) {
	tache, _, j := nouveau()
	now := time.Now()
	tache.local = func() time.Time { return now }
	tache.Controler()
	n := len(j.envois)
	tache.Controler()
	if len(j.envois) != n {
		t.Fatal("deux passages dans le même intervalle")
	}
	now = now.Add(2 * time.Hour)
	tache.Controler()
	if len(j.envois) != 2*n {
		t.Fatalf("pas de nouveau passage après l'intervalle : %d", len(j.envois))
	}
}

func TestLaCibleLuneNEstPasLaPlaneteDuMemeNom(t *testing.T) {
	tache, p, j := nouveau()
	// cibles : la planète 1:10:8 et sa lune ; la cible est la lune.
	j.cibles = []Cible{planete(1, 10), lune(4, 10)}
	j.inv[4] = Inventaire{GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}}
	p.booleens[CleCibleLune] = true
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].de.ID != 1 || j.envois[0].dest.Type != ogame.MoonType {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestExclusionsEtTransportDejaEnRoute(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleExclure] = "1:20:8"
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois malgré l'exclusion : %+v", j.envois)
	}
	p.textes[CleExclure] = ""
	j.etat.Transports = []ogame.Coordinate{co(1, 20, 8)}
	tache2, _, _ := nouveau()
	tache2.param, tache2.jeu = p, func() Jeu { return j }
	tache2.pause = nil
	tache2.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envoi malgré le transport en route : %+v", j.envois)
	}
	p.booleens[CleSauterSiTransport] = false
	tache2.prochaine = time.Time{}
	tache2.Controler()
	if len(j.envois) != 1 || j.envois[0].de.ID != 2 {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestEmplacementsDeFlotte(t *testing.T) {
	tache, _, j := nouveau()
	j.etat = Etat{Utilises: 8, Total: 10} // 10 - 8 - 1 libre = 1 envoi
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("envois : %+v", j.envois)
	}
	tache, _, j = nouveau()
	j.etat = Etat{Utilises: 9, Total: 10}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois sans emplacement : %+v", j.envois)
	}
}

func TestLunesSelonLesReglages(t *testing.T) {
	tache, p, j := nouveau()
	j.cibles = []Cible{planete(1, 10), lune(5, 50)}
	j.inv[5] = Inventaire{GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}}
	p.booleens[CleSansLunesRapatr] = true
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("la lune a envoyé : %+v", j.envois)
	}
	p.booleens[CleSansLunesRapatr] = false
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].de.ID != 5 {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestDeuterium(t *testing.T) {
	tache, p, j := nouveau()
	j.cibles = []Cible{planete(1, 10), planete(2, 20), lune(5, 50)}
	j.inv[2] = Inventaire{GrandsCargos: 50, Ressources: ogame.Resources{Deuterium: 3000}}
	j.inv[5] = Inventaire{GrandsCargos: 50, Ressources: ogame.Resources{Deuterium: 3000}}
	p.entiers[CleDeutLaisser] = 1000
	p.booleens[CleDeutLunesSeules] = true
	tache.Controler()
	if len(j.envois) != 2 {
		t.Fatalf("envois : %+v", j.envois)
	}
	for _, e := range j.envois {
		want := int64(3000)
		if e.de.Lune {
			want = 2000
		}
		if e.charge.Deuterium != want {
			t.Errorf("%s : %d au lieu de %d", e.de, e.charge.Deuterium, want)
		}
	}
}

func TestRefusArretLePassage(t *testing.T) {
	tache, _, j := nouveau()
	j.refuserEnvoi = true
	j.cibles = []Cible{planete(1, 10), planete(2, 20), planete(6, 60), planete(7, 70), planete(8, 80)}
	for _, id := range []ogame.CelestialID{6, 7, 8} {
		j.inv[id] = Inventaire{GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}}
	}
	tache.Controler()
	if j.lectures != 3 {
		t.Fatalf("%d lectures : le passage aurait dû s'arrêter après %d refus", j.lectures, maxRefus)
	}
}

func TestConstruitDesCargos(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCible] = ""
	p.entiers[CleGarder] = 100
	// planète 1 : 9000 de métal, soute vide (cargos 0) : 90 cargos à construire mais seulement 4 payables
	// (9000 métal / 2000) et le cristal manque : 0.
	j.inv[1] = Inventaire{Ressources: ogame.Resources{Metal: 9000, Crystal: 9000}}
	j.inv[2] = Inventaire{ProductionEnCours: true, Ressources: ogame.Resources{Metal: 90000, Crystal: 90000}}
	j.inv[3] = Inventaire{ChantierEnTravaux: true, Ressources: ogame.Resources{Metal: 90000, Crystal: 90000}}
	tache.Controler()
	if len(j.constructions) != 1 || j.constructions[0].sur.ID != 1 || j.constructions[0].n != 4 {
		t.Fatalf("constructions : %+v", j.constructions)
	}
	if len(j.envois) != 0 {
		t.Fatal("envoi sans cible")
	}
}

func TestConstructionSansLunesEtDepenseDeduite(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCible] = "1:10:8"
	p.entiers[CleGarder] = 100
	p.booleens[CleSansLunesBuild] = true
	j.cibles = []Cible{planete(2, 20), lune(5, 50)}
	j.inv[2] = Inventaire{Ressources: ogame.Resources{Metal: 20000, Crystal: 20000}}
	j.inv[5] = Inventaire{Ressources: ogame.Resources{Metal: 20000, Crystal: 20000}}
	j.prix = ogame.Resources{Metal: 2000, Crystal: 2000}
	tache.Controler()
	if len(j.constructions) != 1 || j.constructions[0].sur.ID != 2 || j.constructions[0].n != 10 {
		t.Fatalf("constructions : %+v", j.constructions)
	}
	// Les cargos construits ont dépensé les ressources : plus rien à rapatrier depuis la planète 2.
	if len(j.envois) != 0 {
		t.Fatalf("envois avec des ressources déjà dépensées : %+v", j.envois)
	}
}

func TestRefusDeConstruction(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCible] = ""
	p.entiers[CleGarder] = 100
	j.refuserBuild = true
	j.inv[1] = Inventaire{Ressources: ogame.Resources{Metal: 90000, Crystal: 90000}}
	tache.Controler()
	if len(j.constructions) != 0 {
		t.Fatal("construction acceptée")
	}
}

func TestArretPendantLePassage(t *testing.T) {
	tache, _, j := nouveau()
	appels := 0
	tache.dort = func() bool { appels++; return appels > 3 }
	tache.Controler()
	if len(j.envois) > 1 {
		t.Fatalf("la tâche a continué malgré le sommeil : %+v", j.envois)
	}
}
