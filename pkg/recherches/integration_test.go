package recherches_test

import (
	"sync"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/recherches"
	"github.com/alaingilbert/ogame/pkg/transport"
)

// universTrois simule un univers OGame partagé entre Construire, Bâtiments et Recherches.
type universTrois struct {
	mu       sync.Mutex
	planetes []construire.Planete
	nivMine  map[ogame.CelestialID]int64
	nivRobot map[ogame.CelestialID]int64
	nivLabo  map[ogame.CelestialID]int64
	rechs    map[ogame.ID]int64
	res      map[ogame.CelestialID]ogame.Resources
	cargos   map[ogame.CelestialID]int64
	occBat   map[ogame.CelestialID]ogame.ID
	occRech  ogame.ID
	couts    map[ogame.ID]ogame.Resources
	enVol    map[ogame.CelestialID]ogame.Resources
	envois   []string
	lances   []string
}

func nouvelUniversTrois() *universTrois {
	p1 := construire.Planete{ID: 1, Nom: "A", Coord: ogame.Coordinate{Galaxy: 1, System: 1, Position: 8, Type: ogame.PlanetType}}
	p2 := construire.Planete{ID: 2, Nom: "B", Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 8, Type: ogame.PlanetType}}
	p3 := construire.Planete{ID: 3, Nom: "C", Coord: ogame.Coordinate{Galaxy: 1, System: 3, Position: 8, Type: ogame.PlanetType}}
	return &universTrois{
		planetes: []construire.Planete{p1, p2, p3},
		nivMine:  map[ogame.CelestialID]int64{1: 15, 2: 9, 3: 15},
		nivRobot: map[ogame.CelestialID]int64{1: 10, 2: 10, 3: 4},
		nivLabo:  map[ogame.CelestialID]int64{1: 4, 2: 4, 3: 10},
		rechs:    map[ogame.ID]int64{},
		res: map[ogame.CelestialID]ogame.Resources{
			1: {Metal: 3000, Crystal: 2500, Deuterium: 2000},
			2: {},
			3: {},
		},
		cargos: map[ogame.CelestialID]int64{1: 10, 2: 0, 3: 0},
		occBat: map[ogame.CelestialID]ogame.ID{},
		couts: map[ogame.ID]ogame.Resources{
			ogame.MetalMineID:        {Metal: 12000},                   // Construire sur B (12 000)
			ogame.RoboticsFactoryID:  {Metal: 2000, Crystal: 1000},     // Bâtiments sur C (3 000)
			ogame.EnergyTechnologyID: {Crystal: 2000, Deuterium: 1500}, // Recherches sur C (3 500)
			ogame.LaserTechnologyID:  {Crystal: 1500, Deuterium: 500},  // Recherches étape 2/3 sur C (2 000)
		},
		enVol: map[ogame.CelestialID]ogame.Resources{},
	}
}

func (u *universTrois) livrer() {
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

type jeuConstruire struct{ u *universTrois }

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
	if b := j.u.occBat[p.ID]; b != 0 {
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
	j.u.occBat[p.ID] = d.ID
	j.u.lances = append(j.u.lances, "construire:"+p.Nom)
	return nil
}

// --- Adaptateur Bâtiments ---

type jeuBatiments struct{ u *universTrois }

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
			ogame.ResearchLabID:     j.u.nivLabo[c.ID],
		},
		Recherches:       map[ogame.ID]int64{},
		ChampsLibres:     50,
		Dispo:            j.u.res[c.ID],
		Capacite:         ogame.Resources{Metal: 100000, Crystal: 100000, Deuterium: 100000},
		Construction:     j.u.occBat[c.ID],
		ResteConstruct:   300,
		RechercheEnCours: j.u.occRech != 0,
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
	j.u.occBat[c.ID] = id
	j.u.lances = append(j.u.lances, "batiments:"+c.Nom)
	return nil
}

// --- Adaptateur Recherches ---

type jeuRecherches struct{ u *universTrois }

func (j jeuRecherches) Carburant(_, _ ogame.Coordinate, n int64) int64 { return 100 * n }
func (j jeuRecherches) Duree(_, _ ogame.Coordinate) time.Duration      { return time.Hour }
func (j jeuRecherches) CapaciteGT() int64                              { return 25000 }
func (j jeuRecherches) Attaques() (int, error)                         { return 0, nil }
func (j jeuRecherches) EmplacementsLibres() (int64, error)             { return 5, nil }
func (j jeuRecherches) Cibles() ([]recherches.Cible, error) {
	out := make([]recherches.Cible, 0, len(j.u.planetes))
	for _, p := range j.u.planetes {
		out = append(out, recherches.Cible{ID: p.ID, Nom: p.Nom, Coord: p.Coord})
	}
	return out, nil
}
func (j jeuRecherches) Laboratoire(c recherches.Cible) (int64, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.nivLabo[c.ID], nil
}
func (j jeuRecherches) Etat(c recherches.Cible) (recherches.Etat, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	rechs := make(map[ogame.ID]int64, len(j.u.rechs))
	for k, v := range j.u.rechs {
		rechs[k] = v
	}
	return recherches.Etat{
		Recherches:     rechs,
		Laboratoire:    j.u.nivLabo[c.ID],
		Dispo:          j.u.res[c.ID],
		Recherche:      j.u.occRech,
		ResteRecherche: 300,
		LaboEnHausse:   j.u.occBat[c.ID] == ogame.ResearchLabID,
		ResteLabo:      300,
	}, nil
}
func (j jeuRecherches) Cout(_ recherches.Cible, id ogame.ID) (ogame.Resources, time.Duration, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.couts[id], 5 * time.Minute, nil
}
func (j jeuRecherches) Stock(c recherches.Cible) (ogame.Resources, int64, error) {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	return j.u.res[c.ID], j.u.cargos[c.ID], nil
}
func (j jeuRecherches) Transporter(de, vers recherches.Cible, n int64, ch ogame.Resources) error {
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
	j.u.envois = append(j.u.envois, "recherches->"+vers.Nom)
	return nil
}
func (j jeuRecherches) Lancer(c recherches.Cible, id ogame.ID) error {
	j.u.mu.Lock()
	defer j.u.mu.Unlock()
	j.u.res[c.ID] = transport.Deduit(j.u.res[c.ID], j.u.couts[id])
	j.u.occRech = id
	j.u.lances = append(j.u.lances, "recherches:"+c.Nom)
	return nil
}

type paramSimple struct {
	entiers map[string]int
	exclure string
}

func (p paramSimple) Actif(string) bool        { return true }
func (p paramSimple) Booleen(_, _ string) bool { return true }
func (p paramSimple) Entier(_, k string) int   { return p.entiers[k] }
func (p paramSimple) Texte(_, k string) string {
	if k == "exclure" {
		return p.exclure
	}
	return ""
}

func TestIntegrationConstruireBatimentsEtRecherchesEnsemble(t *testing.T) {
	u := nouvelUniversTrois()
	coord := transport.NewCoordinateur()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

	// Plan Construire pour Mine de métal sur B (12 000 M) : pas encore payable -> publie son intention.
	dem := construire.Demande{Type: "mine", ID: ogame.MetalMineID, Niveau: 9, Nom: "Mine de métal"}
	jc := jeuConstruire{u}
	var lus []construire.Lu
	for _, p := range u.planetes {
		e, _ := jc.Lire(p, dem)
		lus = append(lus, construire.Lu{Planete: p, Etat: e})
	}
	plan := construire.PlanifierAvecCoord(dem, lus, jc, now, coord)
	plan.Etape = construire.EtapeEnCours
	plan.RepriseH = 2
	construire.AvancerAvecCoord(jc, &plan, now, false, coord)
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:2",
		Planete:        transport.Planete{ID: 2, Nom: "B", Coord: u.planetes[1].Coord},
		Nom:            dem.Nom,
		Cout:           u.couts[ogame.MetalMineID],
		OccupeBatiment: true,
	}})

	// Tâche Bâtiments vise Usine de robots sur C (3 000) ; B est exclue pour accélérer le test sans pause inutile.
	tb := batiments.New(paramSimple{
		entiers: map[string]int{"usine_robots": 5, "intervalle_min": 10, "intervalle_max": 10},
		exclure: "1:2:8",
	}, func() batiments.Jeu { return jeuBatiments{u} }, nil)
	tb.Coordonner(coord)

	// Tâche Recherches vise Énergie (3 500) puis Laser (2 000) sur C (plus gros labo).
	tr := recherches.New(paramSimple{
		entiers: map[string]int{"energie": 1, "laser": 1, "intervalle_min": 10, "intervalle_max": 10},
	}, func() recherches.Jeu { return jeuRecherches{u} }, nil)
	recherches.ConfigurerTest(tr, func() time.Time { return now }, nil)
	tr.Coordonner(coord)

	// Étape 1 : Recherches déclare son intention (Énergie = 3 500) alors qu'il manque du cristal.
	u.res[1] = ogame.Resources{Metal: 2500, Crystal: 1500, Deuterium: 1000}
	tr.Controler()
	if len(u.envois) != 0 {
		t.Fatalf("Recherches ne devait pas encore partir : %v", u.envois)
	}
	// Les ressources arrivent sur A : Bâtiments (3 000) et Recherches (3 500) sont payables, Construire (12 000) non.
	u.res[1] = ogame.Resources{Metal: 3000, Crystal: 2500, Deuterium: 2000}
	tb.Controler()
	if len(u.envois) != 0 {
		t.Fatalf("Bâtiments (3 000) devait céder à Recherches (3 500) : envois=%v", u.envois)
	}
	// Réveillée par le coordinateur, Recherches part immédiatement vers C !
	tr.Controler()
	if len(u.envois) != 1 || u.envois[0] != "recherches->C" {
		t.Fatalf("Recherches devait envoyer vers C dès son réveil : envois=%v", u.envois)
	}

	// Arrivée sur C (+1 h 01 min) : Recherches lance Énergie sur C.
	u.livrer()
	now = now.Add(time.Hour + time.Minute)
	tr.Controler()
	if len(u.lances) != 1 || u.lances[0] != "recherches:C" {
		t.Fatalf("Recherches devait lancer sur C à l'arrivée : lances=%v", u.lances)
	}

	// Étape 2 : Énergie terminée (niveau 2 pour satisfaire le prérequis de Laser), ressources abondantes sur A.
	// Construire (12 000), Bâtiments (3 000) et Recherches (Laser 2 000) sont tous payables -> Construire gagne !
	u.mu.Lock()
	u.occRech = 0
	u.rechs[ogame.EnergyTechnologyID] = 2
	u.res[1] = ogame.Resources{Metal: 15000, Crystal: 5000, Deuterium: 5000}
	u.mu.Unlock()
	reveilC := false
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilC = true })
	now = now.Add(15 * time.Minute)
	tr.Controler()
	if !reveilC || len(u.envois) != 1 {
		t.Fatalf("Construire (12 000 > 2 000) devait gagner et être réveillé : reveilC=%v envois=%v", reveilC, u.envois)
	}

	// Construire envoie vers B et lance à l'arrivée, puis termine.
	plan.ProchainEssai = now
	construire.AvancerAvecCoord(jc, &plan, now, false, coord)
	construire.AvancerAvecCoord(jc, &plan, now.Add(time.Minute), false, coord)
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

	// Étape 3 : Construire terminé. Recherches (Laser 2 000) réessaie -> Bâtiments (Robots 3 000 > 2 000) gagne
	// et est réveillé aussitôt par le coordinateur, puis envoie vers C !
	now = now.Add(2 * time.Minute)
	tr.Controler()
	if len(u.envois) != 2 {
		t.Fatalf("Recherches (2 000) devait céder à Bâtiments (3 000) : envois=%v", u.envois)
	}
	tb.Controler()
	if len(u.envois) != 3 || u.envois[2] != "batiments->C" {
		t.Fatalf("Bâtiments réveillé devait envoyer vers C : envois=%v", u.envois)
	}
}
