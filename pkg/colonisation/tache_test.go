package colonisation

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif   bool
	entiers map[string]int
	textes  map[string]string
	hasard  bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }
func (p *param) Booleen(_, cle string) bool { return cle == CleAleatoire && p.hasard }

// jeuFaux : aucune requête réelle ; compte les envois demandés.
type jeuFaux struct {
	planetes   []Planete
	astro      int64
	etat       Etat
	navires    int64
	occupees   map[[2]int64]map[int64]bool
	refus      map[[3]int64]bool
	envoyes    []ogame.Coordinate
	lectures   [][2]int64
	errEtat    error
	errGalaxie error
	nonConnu   bool
}

func (j *jeuFaux) Planetes() ([]Planete, error)  { return j.planetes, nil }
func (j *jeuFaux) Astrophysique() (int64, error) { return j.astro, nil }
func (j *jeuFaux) Etat() (Etat, error)           { return j.etat, j.errEtat }
func (j *jeuFaux) Vaisseaux(Planete) (int64, error) {
	return j.navires, nil
}
func (j *jeuFaux) Univers() (int64, int64) { return 4, 499 }
func (j *jeuFaux) Occupees(g, s int64) (map[int64]bool, error) {
	j.lectures = append(j.lectures, [2]int64{g, s})
	if j.errGalaxie != nil {
		return nil, j.errGalaxie
	}
	return j.occupees[[2]int64{g, s}], nil
}
func (j *jeuFaux) Distance(a, b ogame.Coordinate) int64 {
	abs := func(n int64) int64 {
		if n < 0 {
			return -n
		}
		return n
	}
	return abs(a.System-b.System)*100 + abs(a.Position-b.Position)
}
func (j *jeuFaux) Envoyer(_ Planete, dest ogame.Coordinate) error {
	if j.refus[[3]int64{dest.Galaxy, dest.System, dest.Position}] {
		return errors.New("refusé")
	}
	j.envoyes = append(j.envoyes, dest)
	return nil
}

func co(g, s, p int64) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}
}

// nouveau : tâche allumée, départ 1:100:8, zone 1:100-102:7-9, 4 planètes voulues (dont celle de départ), astrophysique 8
// (5 planètes permises), une seule planète possédée.
func nouveau() (*Tache, *param, *jeuFaux) {
	p := &param{actif: true, entiers: map[string]int{CleSlotsLibres: 1, CleIntervalleMin: 30, CleIntervalleMax: 60, CleTempMin: -130, CleTempMax: 260},
		textes: map[string]string{CleOrigine: "1:100:8", CleCibles: "1:100-102:7-9:4"}}
	j := &jeuFaux{
		planetes: []Planete{{ID: 1, Coord: co(1, 100, 8), Cases: 200, TempMax: 20}},
		astro:    8, navires: 5, etat: Etat{Utilises: 0, Total: 10},
		occupees: map[[2]int64]map[int64]bool{}, refus: map[[3]int64]bool{},
	}
	t := New(p, func() Jeu { return j }, nil)
	t.pause = func(time.Duration) {}
	return t, p, j
}

func TestEteinteOuSansReglagesNEnvoieRien(t *testing.T) {
	tache, p, j := nouveau()
	p.actif = false
	tache.Controler()
	p.actif = true
	p.textes[CleOrigine] = ""
	tache.Controler()
	p.textes[CleOrigine] = "1:100:8"
	p.textes[CleCibles] = ""
	tache.Controler()
	p.textes[CleCibles] = "n'importe quoi"
	tache.Controler()
	p.textes[CleCibles] = "1:100:8:1"
	p.textes[CleOrigine] = "pas bon"
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : %v, lectures %v", j.envoyes, j.lectures)
	}
}

func TestSommeilEtJeuDeconnecteNEnvoientRien(t *testing.T) {
	tache, _, j := nouveau()
	tache.dort = func() bool { return true }
	tache.Controler()
	tache.dort = func() bool { return false }
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("envoi pendant le sommeil ou sans jeu : %v", j.envoyes)
	}
}

func TestEnvoieAutantQuePermisDuPlusProche(t *testing.T) {
	tache, _, j := nouveau()
	// astrophysique 8 : 5 planètes permises, 1 possédée ; zone de 4 (celle de départ y compte) :
	// trois vaisseaux partent, vers les trois positions les plus proches (système 100 d'abord).
	tache.Controler()
	if len(j.envoyes) != 3 {
		t.Fatalf("%d envois, 3 attendus : %v", len(j.envoyes), j.envoyes)
	}
	// La planète de départ occupe 100:8 : restent 100:7, 100:9 puis, à distance égale, 101:8 ou 101:7…
	// ordre de distance : même système (écart de position) avant les autres systèmes.
	for _, d := range j.envoyes[:2] {
		if d.System != 100 || d.Position == 8 {
			t.Errorf("envoi inattendu : %v", d)
		}
	}
	if j.envoyes[0].Position != 7 || j.envoyes[1].Position != 9 {
		t.Errorf("ordre inattendu : %v", j.envoyes)
	}
}

func TestPlanetesLibresEtVaisseauxLimitentLEnvoi(t *testing.T) {
	tache, p, j := nouveau()
	p.entiers[ClePlanetesLibres] = 3 // 5 permises - 1 possédée - 3 libres = 1
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatalf("%d envois, 1 attendu : %v", len(j.envoyes), j.envoyes)
	}
	tache2, _, j2 := nouveau()
	j2.navires = 2
	tache2.Controler()
	if len(j2.envoyes) != 2 {
		t.Fatalf("%d envois avec 2 vaisseaux : %v", len(j2.envoyes), j2.envoyes)
	}
}

func TestSansVaisseauNiEmplacementRienNePart(t *testing.T) {
	tache, _, j := nouveau()
	j.navires = 0
	tache.Controler()
	tache2, _, j2 := nouveau()
	j2.etat = Etat{Utilises: 9, Total: 10} // 1 emplacement à laisser libre
	tache2.Controler()
	if len(j.envoyes)+len(j2.envoyes) != 0 {
		t.Fatalf("envois : %v %v", j.envoyes, j2.envoyes)
	}
}

func TestAucuneNouvellePlaneteNecessaire(t *testing.T) {
	tache, _, j := nouveau()
	j.astro = 0 // 1 planète permise, 1 possédée
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : %v %v", j.envoyes, j.lectures)
	}
}

func TestColonisationsEnVolCompteesEtReprise(t *testing.T) {
	tache, _, j := nouveau()
	j.astro = 3 // 3 planètes permises, 1 possédée, 2 en vol => rien à envoyer
	j.etat.Colonisations = []Vol{{Dest: co(1, 101, 7), Arrivee: 2 * time.Hour}, {Dest: co(1, 101, 9), Arrivee: time.Hour}}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tache.local = func() time.Time { return now }
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("envoi alors que tout est en vol : %v", j.envoyes)
	}
	if want := now.Add(time.Hour + margeArrivee); !tache.prochaine.Equal(want) {
		t.Errorf("prochain passage %v, %v attendu (première arrivée)", tache.prochaine, want)
	}
}

func TestZonePleineEtVolsDansLaZone(t *testing.T) {
	tache, _, j := nouveau()
	// 3 planètes dans la zone (départ comprise) + 1 en vol vers la zone = 4 = max : zone pleine.
	j.planetes = append(j.planetes, Planete{ID: 2, Coord: co(1, 101, 7), Cases: 200, TempMax: 20}, Planete{ID: 3, Coord: co(1, 102, 9), Cases: 200, TempMax: 20})
	j.etat.Colonisations = []Vol{{Dest: co(1, 101, 9), Arrivee: time.Hour}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("zone pleine mais envoi : %v", j.envoyes)
	}
}

func TestPlaneteHorsCriteresNeComptePas(t *testing.T) {
	tache, p, j := nouveau()
	p.entiers[CleCasesMin] = 250 // la planète de départ (200 cases) ne compte pas dans la zone
	p.textes[CleCibles] = "1:100-100:7-9:1"
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatalf("%d envois, 1 attendu (la planète à 200 cases ne compte pas) : %v", len(j.envoyes), j.envoyes)
	}
	tache2, p2, j2 := nouveau()
	j2.planetes[0].Cases = 0 // cases illisibles : comptée par prudence
	p2.entiers[CleCasesMin] = 250
	p2.textes[CleCibles] = "1:100-100:7-9:1"
	tache2.Controler()
	if len(j2.envoyes) != 0 {
		t.Fatalf("planète aux cases illisibles non comptée : %v", j2.envoyes)
	}
}

func TestPositionsInterditesParAstrophysiqueEtDejaPrises(t *testing.T) {
	tache, _, j := nouveau()
	j.astro = 4 // 3 planètes permises ; positions 4 à 13 seulement
	p := tache.param.(*param)
	p.textes[CleCibles] = "1:100:1-15:5"
	j.occupees[[2]int64{1, 100}] = map[int64]bool{4: true, 5: true, 8: true}
	tache.Controler()
	if len(j.envoyes) != 2 {
		t.Fatalf("%d envois, 2 attendus (3 permises, 1 possédée) : %v", len(j.envoyes), j.envoyes)
	}
	for _, d := range j.envoyes {
		if d.Position < 4 || d.Position > 13 || d.Position == 4 || d.Position == 5 || d.Position == 8 {
			t.Errorf("position interdite ou occupée visée : %v", d)
		}
	}
}

func TestPositionAleatoireEnvoieDansLaZone(t *testing.T) {
	tache, p, j := nouveau()
	p.hasard = true
	tache.Controler()
	if len(j.envoyes) != 3 {
		t.Fatalf("%d envois : %v", len(j.envoyes), j.envoyes)
	}
	z := Zone{1, 100, 102, 7, 9, 4}
	vus := map[ogame.Coordinate]bool{}
	for _, d := range j.envoyes {
		if !z.Contient(d) || (d.System == 100 && d.Position == 8) || vus[d] {
			t.Errorf("envoi hors zone, sur sa planète ou en double : %v", d)
		}
		vus[d] = true
	}
}

func TestPositionRefuseeEstMemoriseeUneHeure(t *testing.T) {
	tache, _, j := nouveau()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tache.local = func() time.Time { return now }
	j.refus[[3]int64{1, 100, 7}] = true
	tache.Controler()
	if len(j.envoyes) != 2 {
		t.Fatalf("%d envois, 2 attendus (un refus) : %v", len(j.envoyes), j.envoyes)
	}
	if until, ok := tache.interdites[[3]int64{1, 100, 7}]; !ok || !until.Equal(now.Add(apresRefus)) {
		t.Errorf("position refusée non mémorisée pour %v : %v", apresRefus, until)
	}
	j.envoyes = nil
	now = now.Add(3 * time.Hour)
	tache.Controler() // le refus (1 h) est oublié, mais les positions envoyées restent interdites 12 h
	for _, d := range j.envoyes {
		if d.System == 100 && d.Position == 9 {
			t.Errorf("position déjà visée renvoyée : %v", d)
		}
	}
}

func TestArretApresTropDeRefus(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCibles] = "1:100-102:7-9:9"
	for s := int64(100); s <= 102; s++ {
		for pos := int64(7); pos <= 9; pos++ {
			j.refus[[3]int64{1, s, pos}] = true
		}
	}
	j.astro = 14 // 8 planètes permises
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("envois : %v", j.envoyes)
	}
	// Le passage s'arrête après maxRefus refus : 3 positions seulement sont interdites.
	if n := len(tache.interdites); n != maxRefus {
		t.Errorf("%d positions interdites, %d attendues", n, maxRefus)
	}
}

func TestBudgetDeSystemesParPassage(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleCibles] = "1:1-100:8:1"
	j.planetes[0].Coord = co(1, 200, 8)
	p.textes[CleOrigine] = "1:200:8"
	for s := int64(1); s <= 100; s++ {
		j.occupees[[2]int64{1, s}] = map[int64]bool{8: true}
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tache.local = func() time.Time { return now }
	tache.Controler()
	if len(j.lectures) != budgetSysteme || len(j.envoyes) != 0 {
		t.Fatalf("%d lectures (budget %d), envois %v", len(j.lectures), budgetSysteme, j.envoyes)
	}
	if want := now.Add(attenteSuite); !tache.prochaine.Equal(want) {
		t.Errorf("suite à %v, %v attendu", tache.prochaine, want)
	}
	// Au passage suivant, les systèmes déjà vus occupés ne sont pas relus.
	j.lectures = nil
	now = now.Add(attenteSuite)
	tache.Controler()
	if len(j.lectures) != budgetSysteme {
		t.Fatalf("%d lectures au second passage", len(j.lectures))
	}
	vus := map[[2]int64]bool{}
	for _, l := range j.lectures {
		if vus[l] {
			t.Errorf("système %v lu deux fois", l)
		}
		vus[l] = true
	}
}

func TestPasDeNouveauPassageAvantLeDelai(t *testing.T) {
	tache, _, j := nouveau()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tache.local = func() time.Time { return now }
	j.astro = 0
	tache.Controler()
	j.astro = 8
	now = now.Add(5 * time.Minute)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("passage avant le délai : %v", j.envoyes)
	}
	now = now.Add(2 * time.Hour)
	tache.Controler()
	if len(j.envoyes) == 0 {
		t.Fatal("aucun passage après le délai")
	}
}

func TestErreursDeLectureNEnvoientRien(t *testing.T) {
	tache, _, j := nouveau()
	j.errEtat = errors.New("page illisible")
	tache.Controler()
	tache2, _, j2 := nouveau()
	j2.errGalaxie = errors.New("galaxie illisible")
	tache2.Controler()
	if len(j.envoyes)+len(j2.envoyes) != 0 {
		t.Fatalf("envois malgré l'erreur : %v %v", j.envoyes, j2.envoyes)
	}
}

func TestPlaneteDeDepartInconnueNEnvoieRien(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleOrigine] = "1:5:5"
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("envoi sans planète de départ valide : %v %v", j.envoyes, j.lectures)
	}
}

func TestExtinctionOubliLesPositionsMemorisees(t *testing.T) {
	tache, p, _ := nouveau()
	tache.Controler()
	if len(tache.interdites) == 0 {
		t.Fatal("rien de mémorisé")
	}
	p.actif = false
	tache.Controler()
	if len(tache.interdites) != 0 || !tache.prochaine.IsZero() {
		t.Fatal("mémoire non remise à zéro à l'extinction")
	}
}

func TestSlotsColonisation(t *testing.T) {
	tache, p, j := nouveau()
	p.entiers[Section] = 2
	j.etat.SlotsOccupes = 1
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatal(j.envoyes)
	}
}
