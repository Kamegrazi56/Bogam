package batiments_test

import (
	"sync"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

// universPartage simule un univers OGame commun à la fois pour Construire et pour Bâtiments,
// afin de vérifier leur coordination réelle de bout en bout.
type universPartage struct {
	mu       sync.Mutex
	planetes []construire.Planete
	nivMine  map[ogame.CelestialID]int64
	nivRobot map[ogame.CelestialID]int64
	res      map[ogame.CelestialID]ogame.Resources
	cargos   map[ogame.CelestialID]int64
	occupee  map[ogame.CelestialID]ogame.ID
	couts    map[ogame.ID]ogame.Resources
	enVol    map[ogame.CelestialID]ogame.Resources
	envois   []string
	lances   []string
}

func nouvelUnivers() *universPartage {
	p1 := construire.Planete{ID: 1, Nom: "A", Coord: ogame.Coordinate{Galaxy: 1, System: 1, Position: 8, Type: ogame.PlanetType}}
	p2 := construire.Planete{ID: 2, Nom: "B", Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 8, Type: ogame.PlanetType}}
	p3 := construire.Planete{ID: 3, Nom: "C", Coord: ogame.Coordinate{Galaxy: 1, System: 3, Position: 8, Type: ogame.PlanetType}}
	return &universPartage{
		planetes: []construire.Planete{p1, p2, p3},
		nivMine:  map[ogame.CelestialID]int64{1: 15, 2: 9, 3: 15},
		nivRobot: map[ogame.CelestialID]int64{1: 10, 2: 10, 3: 4},
		res: map[ogame.CelestialID]ogame.Resources{
			1: {Metal: 3000, Crystal: 1500, Deuterium: 2000},
			2: {},
			3: {},
		},
		cargos:  map[ogame.CelestialID]int64{1: 10, 2: 0, 3: 0},
		occupee: map[ogame.CelestialID]ogame.ID{},
		couts: map[ogame.ID]ogame.Resources{
			ogame.MetalMineID:       {Metal: 10000, Crystal: 0, Deuterium: 0}, // Construire vise B (10 000)
			ogame.RoboticsFactoryID: {Metal: 2000, Crystal: 1000, Deuterium: 0}, // Bâtiments vise C (3 000)
		},
		enVol: map[ogame.CelestialID]ogame.Resources{},
	}
}

func (u *universPartage) livrer() {
	u.mu.Lock()
	defer u.mu.Unlock()
	for id, r := range u.enVol {
		cur := u.res[id]
		cur.Metal += r.Metal
		cur.Crystal += r.Crystal
		cur.Deuterium += r.Deuterium
		u.res[id] = cur
	}
	u.enVol = map[ogame.CelestialID]ogame.Resources{}
}

// --- Adaptateur Construire ---

type jeuConstruire struct{ u *universPartage }

func (j jeuConstruire) Carburant(_, _ ogame.Coordinate, n int64) int64 { return 100 * n }
func (j jeuConstruire) Duree(_, _ ogame.Coordinate) time.Duration      { return time.Hour }
func (j jeuConstruire) CapaciteGT() int64                              { return 25000 }
func (j jeuConstruire) Planetes() ([]construire.Planete, error)        { return j.u.planetes, nil }
func (j jeuConstruire) Attaques() (int, error)                         { return 0, nil }
func (j jeuConstruire) EmplacementsLibres() (int64, error)             { return 5, nil }
func (j jeuConstruire) Stock(p construire.Planete) (ogame.Resources, int64, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.res[p.ID], j.u.cargos[p.ID], nil
}
func (j jeuConstruire) Lire(p construire.Planete, d construire.Demande) (construire.EtatPlanete, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	occ := ""
	if b := j.u.occupee[p.ID]; b != 0 {
		occ = batiments.Nom(b)
	}
	return construire.EtatPlanete{
		Concernee:    true,
		Niveau:       j.u.nivMine[p.ID],
		Occupee:      occ,
		ChampsLibres: 50,
		Ressources:   j.u.res[p.ID],
		Cargos:       j.u.cargos[p.ID],
		CapCargo:     25000,
		Cout:         j.u.couts[d.ID],
	}, nil
}
func (j jeuConstruire) Transporter(de, vers construire.Planete, n int64, ch ogame.Resources) error {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	r := j.u.res[de.ID]
	r.Metal -= ch.Metal
	r.Crystal -= ch.Crystal
	r.Deuterium -= ch.Deuterium + 100*n
	j.u.res[de.ID] = r
	j.u.cargos[de.ID] -= n
	v := j.u.enVol[vers.ID]
	v.Metal += ch.Metal
	v.Crystal += ch.Crystal
	v.Deuterium += ch.Deuterium
	j.u.enVol[vers.ID] = v
	j.u.envois = append(j.u.envois, "construire->"+vers.Nom)
	return nil
}
func (j jeuConstruire) Lancer(p construire.Planete, d construire.Demande) error {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	j.u.res[p.ID] = transport.Deduit(j.u.res[p.ID], j.u.couts[d.ID])
	j.u.occupee[p.ID] = d.ID
	j.u.lances = append(j.u.lances, "construire:"+p.Nom)
	return nil
}

// --- Adaptateur Bâtiments ---

type jeuBatiments struct{ u *universPartage }

func (j jeuBatiments) Carburant(_, _ ogame.Coordinate, n int64) int64 { return 100 * n }
func (j jeuBatiments) Duree(_, _ ogame.Coordinate) time.Duration      { return time.Hour }
func (j jeuBatiments) CapaciteGT() int64                              { return 25000 }
func (j jeuBatiments) Attaques() (int, error)                         { return 0, nil }
func (j jeuBatiments) EmplacementsLibres() (int64, error)             { return 5, nil }
func (j jeuBatiments) Cibles() ([]batiments.Cible, error) {
	out := make([]batiments.Cible, 0, len(j.u.planetes))
	for _, p := range j.u.planetes {
		out = append(out, batiments.Cible{ID: p.ID, Nom: p.Nom, Coord: p.Coord})
	}
	return out, nil
}
func (j jeuBatiments) Etat(c batiments.Cible) (batiments.Etat, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return batiments.Etat{
		Niveaux: map[ogame.ID]int64{
			ogame.MetalMineID:       j.u.nivMine[c.ID],
			ogame.RoboticsFactoryID: j.u.nivRobot[c.ID],
		},
		Recherches:     map[ogame.ID]int64{},
		ChampsLibres:   50,
		Dispo:          j.u.res[c.ID],
		Capacite:       ogame.Resources{Metal: 100000, Crystal: 100000, Deuterium: 100000},
		Construction:   j.u.occupee[c.ID],
		ResteConstruct: 300,
	}, nil
}
func (j jeuBatiments) Cout(_ batiments.Cible, id ogame.ID) (ogame.Resources, time.Duration, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.couts[id], 5 * time.Minute, nil
}
func (j jeuBatiments) Stock(c batiments.Cible) (ogame.Resources, int64, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.res[c.ID], j.u.cargos[c.ID], nil
}
func (j jeuBatiments) Transporter(de, vers batiments.Cible, n int64, ch ogame.Resources) error {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	r := j.u.res[de.ID]
	r.Metal -= ch.Metal
	r.Crystal -= ch.Crystal
	r.Deuterium -= ch.Deuterium + 100*n
	j.u.res[de.ID] = r
	j.u.cargos[de.ID] -= n
	v := j.u.enVol[vers.ID]
	v.Metal += ch.Metal
	v.Crystal += ch.Crystal
	v.Deuterium += ch.Deuterium
	j.u.enVol[vers.ID] = v
	j.u.envois = append(j.u.envois, "batiments->"+vers.Nom)
	return nil
}
func (j jeuBatiments) Construire(c batiments.Cible, id ogame.ID) error {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	j.u.res[c.ID] = transport.Deduit(j.u.res[c.ID], j.u.couts[id])
	j.u.occupee[c.ID] = id
	j.u.lances = append(j.u.lances, "batiments:"+c.Nom)
	return nil
}

type paramSimple struct {
	entiers map[string]int
}

func (p paramSimple) Actif(string) bool   { return true }
func (p paramSimple) Booleen(_, _ string) bool { return true }
func (p paramSimple) Entier(_, k string) int   { return p.entiers[k] }
func (p paramSimple) Texte(_, _ string) string { return "" }

func TestIntegrationConstruireEtBatimentsAvancentEnsemble(t *testing.T) {
	u := nouvelUnivers()
	coord := transport.NewCoordinateur()

	// Plan Construire pour Mine de métal niv 10 sur B (coût 10 000 M) : pas encore payable (A n'a que 3 000 M).
	dem := construire.Demande{Type: "mine", ID: ogame.MetalMineID, Niveau: 9, Nom: "Mine de métal"}
	var lus []construire.Lu
	jc := jeuConstruire{u}
	for _, p := range u.planetes {
		e, _ := jc.Lire(p, dem)
		lus = append(lus, construire.Lu{Planete: p, Etat: e})
	}
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	plan := construire.PlanifierAvecCoord(dem, lus, jc, now, coord)
	plan.Etape = construire.EtapeEnCours
	plan.RepriseH = 2
	construire.AvancerAvecCoord(jc, &plan, now, false, coord)
	// Construire passe en attente de ressources et publie son intention (10 000 M).
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:2",
		Planete:        transport.Planete{ID: 2, Nom: "B", Coord: u.planetes[1].Coord},
		Nom:            dem.Nom,
		Cout:           u.couts[ogame.MetalMineID],
		OccupeBatiment: true,
	}})

	// Tâche Bâtiments vise Usine de robots sur C (coût 2 000 M + 1 000 C = 3 000).
	jb := jeuBatiments{u}
	tb := batiments.New(paramSimple{entiers: map[string]int{"usine_robots": 5, "intervalle_min": 10, "intervalle_max": 10}}, func() batiments.Jeu { return jb }, nil)
	batiments.ConfigurerTest(tb, func() time.Time { return now }, nil)
	tb.Coordonner(coord)

	// Étape 1 : seul Bâtiments (3 000) est payable (Construire demande 10 000) -> Bâtiments part vers C !
	tb.Controler()
	if len(u.envois) != 1 || u.envois[0] != "batiments->C" {
		t.Fatalf("Bâtiments devait partir vers C pendant que Construire attend : envois=%v", u.envois)
	}

	// Arrivée sur C (+1 h 01 min) : Bâtiments lance automatiquement l'usine de robots sur C.
	u.livrer()
	now = now.Add(time.Hour + time.Minute)
	tb.Controler()
	if len(u.lances) != 1 || u.lances[0] != "batiments:C" {
		t.Fatalf("Bâtiments devait lancer sur C à l'arrivée : lances=%v", u.lances)
	}

	// Étape 2 : les ressources arrivent sur A (15 000 M) et A peut aussi monter usine de robots (3 000).
	// Construire (10 000 M sur B) ET Bâtiments (3 000 sur A) sont tous les deux payables -> Construire gagne !
	u.mu.Lock()
	u.nivRobot[1] = 4
	u.res[1] = ogame.Resources{Metal: 15000, Crystal: 5000, Deuterium: 5000}
	u.mu.Unlock()
	reveille := false
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveille = true })
	now = now.Add(15 * time.Minute) // dépasse l'intervalle de A (10 min)
	tb.Controler()
	if !reveille || len(u.lances) != 1 {
		t.Fatalf("Construire (10 000 > 3 000) devait gagner l'arbitrage et être réveillé : reveille=%v lances=%v", reveille, u.lances)
	}

	// Construire reprend et envoie vers B, puis lance à l'arrivée !
	plan.ProchainEssai = now
	construire.AvancerAvecCoord(jc, &plan, now, false, coord)                  // relecture -> CiblePrevue
	construire.AvancerAvecCoord(jc, &plan, now.Add(time.Minute), false, coord) // envoi vers B
	if len(u.envois) != 2 || u.envois[1] != "construire->B" {
		t.Fatalf("Construire devait envoyer vers B : envois=%v", u.envois)
	}
	u.livrer()
	now = now.Add(time.Hour + 2*time.Minute)
	construire.AvancerAvecCoord(jc, &plan, now, false, coord)
	coord.DefinirIntentions(transport.SourceConstruire, nil)
	if plan.Etape != construire.EtapeFini || len(u.lances) != 2 || u.lances[1] != "construire:B" {
		t.Fatalf("Construire devait lancer sur B et terminer : etape=%s lances=%v", plan.Etape, u.lances)
	}

	// Étape 3 : Construire terminé, les 5 000 M restants sur A couvrent Bâtiments (3 000) -> Bâtiments lance sur A !
	tb.Controler()
	if len(u.lances) != 3 || u.lances[2] != "batiments:A" {
		t.Fatalf("Bâtiments devait lancer sur A ensuite : lances=%v", u.lances)
	}
}
