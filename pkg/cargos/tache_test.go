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
	de      Cible
	dest    ogame.Coordinate
	n       int64
	charge  ogame.Resources
	vitesse ogame.Speed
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
	parSysteme    time.Duration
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
func (j *jeuFaux) CapaciteCargo(bool) (int64, error)       { return j.capUnit, nil }
func (j *jeuFaux) PrixCargo(bool) (ogame.Resources, error) { return j.prix, nil }
func (j *jeuFaux) Carburant(_, _ ogame.Coordinate, _ bool, n int64, _ ogame.Speed) int64 {
	return j.carburant * n
}
func (j *jeuFaux) Duree(a, b ogame.Coordinate, g bool, v ogame.Speed) time.Duration {
	return j.duree(a, b, v)
}
func (j *jeuFaux) DureeExacte(a, b ogame.Coordinate, g bool, v ogame.Speed) time.Duration {
	return j.duree(a, b, v)
}
func (j *jeuFaux) duree(a, b ogame.Coordinate, v ogame.Speed) time.Duration {
	// À 100 % : parSysteme par système d'écart, plus une minute ; la durée est inversement
	// proportionnelle à la vitesse (10 % = 10 fois plus long).
	d := a.System - b.System
	if d < 0 {
		d = -d
	}
	return time.Duration(float64(j.parSysteme*time.Duration(d)+time.Minute) * 10 / float64(v))
}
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
func (j *jeuFaux) Envoyer(c Cible, dest ogame.Coordinate, _ bool, n int64, charge ogame.Resources, vitesse ogame.Speed) error {
	if j.refuserEnvoi {
		return errors.New("refusé")
	}
	j.envois = append(j.envois, envoi{c, dest, n, charge, vitesse})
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

// --- Mode « rapatrier vers la banque » ---------------------------------------------------------

// nouveauBanque : lunes 1:10, 1:20, 1:30 (la banque en route vers la lune 1:10), planète 1:40 qui a
// des cargos et des ressources. À 100 %, 1 système d'écart = 1 minute (+ 1 minute) ; 10 % = 10 fois plus.
func nouveauBanque() (*Tache, *param, *jeuFaux) {
	t, p, j := nouveau()
	p.textes[CleCible] = "" // la cible fixe n'est pas utilisée
	p.textes["lunes"] = "1:10:8 lune ; 1:20:8 lune"
	p.booleens[CleSuivreBanque] = true
	p.entiers[CleEcartBanque] = 30
	j.parSysteme = time.Minute
	j.cibles = []Cible{lune(1, 10), lune(2, 20), planete(3, 40)}
	j.inv = map[ogame.CelestialID]Inventaire{
		1: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 1000}},
		2: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}},
		3: {GrandsCargos: 50, Ressources: ogame.Resources{Metal: 9000}},
	}
	// La banque arrive sur la lune 1:10 dans 6 h.
	j.etat.Banques = []VolBanque{{Destination: lune(1, 10).Coord, Dans: 6 * time.Hour}}
	return t, p, j
}

func TestVitesseBanque(t *testing.T) {
	// Durée à 100 % : 1 h ; à v/10 de vitesse : 1 h * 10 / v.
	duree := func(v ogame.Speed) time.Duration { return time.Duration(float64(time.Hour) * 10 / float64(v)) }
	// La banque arrive dans 3 h : à 30 % (3 h 20) c'est trop tard, à 40 % (2 h 30) c'est 30 min avant.
	v, avance, ok := VitesseBanque(3*time.Hour, duree, time.Hour)
	if !ok || v != ogame.FourtyPercent || avance != 30*time.Minute {
		t.Errorf("vitesse %v, avance %v, ok %v", v, avance, ok)
	}
	// Écart maximum de 10 minutes : aucune vitesse (40 % = 30 min d'avance, 50 % = 1 h) ne convient en dessous de 30.
	if _, _, ok := VitesseBanque(3*time.Hour, duree, 10*time.Minute); ok {
		t.Error("l'écart maximum n'est pas respecté")
	}
	// Les cargos ne peuvent pas arriver avant 1 h (100 %) : la banque arrive dans 30 min.
	if _, _, ok := VitesseBanque(30*time.Minute, duree, time.Hour); ok {
		t.Error("des cargos arriveraient après la banque")
	}
	// Moins de 20 secondes d'avance ne suffit pas.
	if _, _, ok := VitesseBanque(time.Hour+10*time.Second, duree, time.Hour); ok {
		t.Error("avance trop faible acceptée")
	}
	// Trop tôt même à 10 % : 10 h de vol, banque dans 12 h, écart maximum 30 min.
	if _, _, ok := VitesseBanque(12*time.Hour, duree, 30*time.Minute); ok {
		t.Error("trop tôt : aucune vitesse ne doit convenir")
	}
}

func TestSuivreBanqueEnvoieVersLaLuneDeLaBanqueEtCaleLaVitesse(t *testing.T) {
	tache, _, j := nouveauBanque()
	// Planète 1:40 -> lune 1:10 : 30 systèmes = 31 min à 100 %, 5 h 10 à 10 %, 2 h 35 à 20 %.
	// La banque arrive dans 5 h 30 : seule la vitesse de 10 % arrive avant elle, avec 20 min d'avance.
	j.cibles = []Cible{lune(1, 10), planete(3, 40)}
	j.etat.Banques[0].Dans = 5*time.Hour + 30*time.Minute
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("%d envoi(s) : %+v", len(j.envois), j.envois)
	}
	e := j.envois[0]
	if e.dest != lune(1, 10).Coord {
		t.Errorf("destination %v : doit être la lune où la banque arrive", e.dest)
	}
	if e.vitesse != ogame.TenPercent {
		t.Errorf("vitesse %v : seule la plus lente fait arriver les cargos juste avant la banque", e.vitesse)
	}
}

func TestSuivreBanqueChoisitLaVitesseLaPlusProcheDeLArrivee(t *testing.T) {
	tache, _, j := nouveauBanque()
	j.cibles = []Cible{lune(1, 10), planete(3, 40)}
	// Planète 1:40 -> lune 1:10 : 31 min à 100 %, 62 min à 50 %, 155 min à 20 %.
	j.etat.Banques[0].Dans = 70 * time.Minute // 62 min (50 %) arrive 8 min avant ; 100 % arriverait 39 min avant
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].vitesse != ogame.FiftyPercent {
		t.Fatalf("envois = %+v", j.envois)
	}
}

func TestSuivreBanqueSansBanqueEnVolNEnvoieRien(t *testing.T) {
	tache, _, j := nouveauBanque()
	j.etat.Banques = nil
	tache.Controler()
	if len(j.envois) != 0 || j.lectures != 0 {
		t.Fatalf("aucune banque en vol : %d envoi(s), %d lecture(s)", len(j.envois), j.lectures)
	}
}

func TestSuivreBanqueIgnoreUnVolVersUneLuneHorsDeLaListe(t *testing.T) {
	tache, _, j := nouveauBanque()
	j.etat.Banques = []VolBanque{{Destination: lune(1, 99).Coord, Dans: 6 * time.Hour}}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("un vol vers une lune qui n'est pas dans la tâche Banque n'est pas la banque")
	}
}

func TestSuivreBanqueTropTardOuTropTotAttend(t *testing.T) {
	tache, _, j := nouveauBanque()
	j.cibles = []Cible{lune(1, 10), planete(3, 40)}
	j.etat.Banques[0].Dans = 10 * time.Minute // 31 min à 100 % : trop tard
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("des cargos seraient arrivés après la banque")
	}
	tache.prochaine = time.Time{}
	j.etat.Banques[0].Dans = 40 * time.Hour // 5 h 10 min à 10 % : trop tôt de plus de 30 min
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("des cargos seraient arrivés bien trop tôt")
	}
}

func TestSuivreBanqueNeVideJamaisLaLuneOuArriveLaBanque(t *testing.T) {
	tache, _, j := nouveauBanque()
	j.etat.Banques[0].Dans = 2 * time.Hour
	tache.Controler()
	for _, e := range j.envois {
		if e.de.ID == 1 {
			t.Errorf("la lune où la banque arrive ne s'envoie rien à elle-même : %+v", e)
		}
	}
}

func TestSansSuivreBanqueLaCibleFixeResteSurCentPourCent(t *testing.T) {
	tache, p, j := nouveau()
	p.booleens[CleSuivreBanque] = false
	j.etat.Banques = []VolBanque{{Destination: lune(1, 10).Coord, Dans: 6 * time.Hour}}
	tache.Controler()
	if len(j.envois) == 0 {
		t.Fatal("rien envoyé")
	}
	for _, e := range j.envois {
		if e.vitesse != ogame.HundredPercent {
			t.Errorf("vitesse %v : 100 %% attendu hors mode banque", e.vitesse)
		}
	}
}

func TestSlotsCargos(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.PlacesFonction = func(int64) int64 { return 1 }
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatal(j.envois)
	}
}

func TestDepensesCargos(t *testing.T) {
	for _, n := range []int64{99, 100} {
		tache, p, j := nouveau()
		p.entiers[CleGarder] = 100
		p.booleens[CleLimiter] = false
		p.textes[CleCible] = ""
		j.cibles = j.cibles[:1]
		j.inv[1] = Inventaire{File: ogame.ShipsInfos{LargeCargo: n}, ProductionEnCours: true}
		tache.Controler()
		if a, i := tache.Suivi.BilanDepenses(); a != (n < 100) || i {
			t.Fatal(n, a, i)
		}
	}
}
