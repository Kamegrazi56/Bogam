package batiments

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

type envoiNote struct {
	de, vers ogame.CelestialID
	n        int64
	charge   ogame.Resources
}

type constructionNotee struct {
	cible ogame.CelestialID
	id    ogame.ID
}

type jeuEchangeFaux struct {
	cibles       []Cible
	etats        map[ogame.CelestialID]Etat
	cargos       map[ogame.CelestialID]int64
	capCargo     int64
	couts        map[ogame.CelestialID]ogame.Resources
	attaques     int
	errAttaques  error
	slotsLibres  int64
	refusEnvoi   bool
	refusConstr  bool
	enVol        map[ogame.CelestialID]ogame.Resources
	envois       []envoiNote
	construit    []constructionNotee
	stockAppels  int
}

func nouveauJeuEchange() *jeuEchangeFaux {
	return &jeuEchangeFaux{
		etats:       map[ogame.CelestialID]Etat{},
		cargos:      map[ogame.CelestialID]int64{},
		couts:       map[ogame.CelestialID]ogame.Resources{},
		enVol:       map[ogame.CelestialID]ogame.Resources{},
		capCargo:    25000,
		slotsLibres: 5,
	}
}

func (j *jeuEchangeFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuEchangeFaux) Etat(c Cible) (Etat, error) {
	e, ok := j.etats[c.ID]
	if !ok {
		return Etat{}, errors.New("inconnue")
	}
	return e, nil
}
func (j *jeuEchangeFaux) Cout(c Cible, _ ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.couts[c.ID], 5 * time.Minute, nil
}
func (j *jeuEchangeFaux) Construire(c Cible, id ogame.ID) error {
	if j.refusConstr {
		return errors.New("refus construction")
	}
	e := j.etats[c.ID]
	cout := j.couts[c.ID]
	e.Dispo = transport.Deduit(e.Dispo, cout)
	e.Construction = id
	e.ResteConstruct = 300
	j.etats[c.ID] = e
	j.construit = append(j.construit, constructionNotee{cible: c.ID, id: id})
	return nil
}
func (j *jeuEchangeFaux) Stock(c Cible) (ogame.Resources, int64, error) {
	j.stockAppels++
	if c.Lune {
		return ogame.Resources{}, 0, errors.New("lune interdite")
	}
	return j.etats[c.ID].Dispo, j.cargos[c.ID], nil
}
func (j *jeuEchangeFaux) CapaciteGT() int64                                  { return j.capCargo }
func (j *jeuEchangeFaux) Carburant(_, _ ogame.Coordinate, n int64) int64     { return 100 * n }
func (j *jeuEchangeFaux) Duree(_, _ ogame.Coordinate) time.Duration          { return time.Hour }
func (j *jeuEchangeFaux) Attaques() (int, error)                             { return j.attaques, j.errAttaques }
func (j *jeuEchangeFaux) EmplacementsLibres() (int64, error)                 { return j.slotsLibres, nil }
func (j *jeuEchangeFaux) Transporter(de, vers Cible, n int64, ch ogame.Resources) error {
	if de.Lune || vers.Lune {
		return errors.New("lune interdite")
	}
	if j.refusEnvoi {
		return errors.New("refus envoi")
	}
	e := j.etats[de.ID]
	e.Dispo.Metal -= ch.Metal
	e.Dispo.Crystal -= ch.Crystal
	e.Dispo.Deuterium -= ch.Deuterium + 100*n
	j.etats[de.ID] = e
	j.cargos[de.ID] -= n
	v := j.enVol[vers.ID]
	v.Metal += ch.Metal
	v.Crystal += ch.Crystal
	v.Deuterium += ch.Deuterium
	j.enVol[vers.ID] = v
	j.envois = append(j.envois, envoiNote{de: de.ID, vers: vers.ID, n: n, charge: ch})
	return nil
}
func (j *jeuEchangeFaux) livrer() {
	for id, r := range j.enVol {
		e := j.etats[id]
		e.Dispo.Metal += r.Metal
		e.Dispo.Crystal += r.Crystal
		e.Dispo.Deuterium += r.Deuterium
		j.etats[id] = e
	}
	j.enVol = map[ogame.CelestialID]ogame.Resources{}
}

func planeteCible(id int64, nom string) Cible {
	return Cible{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: id, Position: 8, Type: ogame.PlanetType}}
}

func luneCible(id int64, sys int64, nom string) Cible {
	return Cible{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: sys, Position: 8, Type: ogame.MoonType}, Lune: true}
}

func etatPlanete(niv map[ogame.ID]int64, dispo ogame.Resources) Etat {
	return Etat{
		Niveaux:      niv,
		Recherches:   map[ogame.ID]int64{},
		ChampsLibres: 50,
		Dispo:        dispo,
		Capacite:     ogame.Resources{Metal: 100000, Crystal: 100000, Deuterium: 100000},
	}
}

func setupDeuxPlanetes(echange bool) (*param, *jeuEchangeFaux, *bool, *Tache, *time.Time) {
	p := &param{
		actif:   true,
		echange: echange,
		entiers: map[string]int{"mine_metal": 10, CleIntervalleMin: 10, CleIntervalleMax: 10},
	}
	j := nouveauJeuEchange()
	pA, pB := planeteCible(1, "A"), planeteCible(2, "B")
	j.cibles = []Cible{pA, pB}
	// A est déjà au niveau max (10) et dispose de ressources + cargos ; B est niveau 8 et manque de ressources.
	j.etats[1] = etatPlanete(map[ogame.ID]int64{ogame.MetalMineID: 10}, ogame.Resources{Metal: 50000, Crystal: 20000, Deuterium: 10000})
	j.etats[2] = etatPlanete(map[ogame.ID]int64{ogame.MetalMineID: 8}, ogame.Resources{Metal: 100, Crystal: 0, Deuterium: 0})
	j.cargos[1] = 10
	j.couts[2] = ogame.Resources{Metal: 800, Crystal: 400}

	dort := false
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return p, j, &dort, t, &now
}

func TestEchangeDesactiveParDefautNeTransporteRien(t *testing.T) {
	_, j, _, tache, _ := setupDeuxPlanetes(false)
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 || j.stockAppels != 0 {
		t.Fatalf("interrupteur éteint : aucun transport ni lecture de stock attendu (envois=%v const=%v stock=%d)", j.envois, j.construit, j.stockAppels)
	}
}

func TestEchangeCompletTransportPuisConstructionALArrivee(t *testing.T) {
	p, j, _, tache, now := setupDeuxPlanetes(true)
	// Seule B doit agrandir son réservoir, vide au départ.
	p.entiers["reservoir_deuterium"] = 5
	j.etats[1].Niveaux[ogame.DeuteriumTankID] = 5

	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)

	// Tour 1 : envoi de 2 grands transporteurs (minimum) depuis A vers B avec 700 M et 400 C.
	tache.Controler()
	if len(j.envois) != 1 || len(j.construit) != 0 {
		t.Fatalf("1 envoi attendu, aucune construction avant l'arrivée : envois=%+v const=%+v", j.envois, j.construit)
	}
	env := j.envois[0]
	if env.de != 1 || env.vers != 2 || env.n != transport.MinCargos || env.charge != (ogame.Resources{Metal: 700, Crystal: 400}) {
		t.Fatalf("envoi inattendu : %+v", env)
	}
	if src, ok := coord.BatimentReserve(2, ""); !ok || src != transport.SourceBatiments {
		t.Fatalf("B doit être réservée dans le coordinateur pendant le vol : %v %v", src, ok)
	}

	// Tour 2 pendant le vol (30 min) : aucun second envoi, aucune construction.
	*now = now.Add(30 * time.Minute)
	tache.Controler()
	if len(j.envois) != 1 || len(j.construit) != 0 {
		t.Fatalf("pendant le vol : rien de nouveau attendu (%v, %v)", j.envois, j.construit)
	}

	// Arrivée (1 h + marge) : construction lancée automatiquement, réservation libérée.
	j.livrer()
	*now = now.Add(31 * time.Minute)
	tache.Controler()
	if len(j.construit) != 1 || j.construit[0].cible != 2 || j.construit[0].id != ogame.DeuteriumTankID {
		t.Fatalf("réservoir attendu sur B à l'arrivée : %+v", j.construit)
	}
	if _, ok := coord.BatimentReserve(2, ""); ok {
		t.Error("la réservation doit être libérée après le lancement")
	}
}

func TestEchangeRefusSansEnvoiPartiel(t *testing.T) {
	cas := []struct {
		nom    string
		regler func(p *param, j *jeuEchangeFaux)
	}{
		{"ressources globales insuffisantes", func(_ *param, j *jeuEchangeFaux) {
			e := j.etats[1]
			e.Dispo = ogame.Resources{Metal: 500, Crystal: 400, Deuterium: 1000} // 100 + 500 = 600 < 800
			j.etats[1] = e
		}},
		{"moins de 2 grands transporteurs", func(_ *param, j *jeuEchangeFaux) { j.cargos[1] = 1 }},
		{"carburant insuffisant", func(_ *param, j *jeuEchangeFaux) {
			e := j.etats[1]
			e.Dispo.Deuterium = 100 // 200 requis pour 2 GT
			j.etats[1] = e
		}},
		{"emplacements de flotte pleins", func(_ *param, j *jeuEchangeFaux) { j.slotsLibres = 0 }},
		{"donneur exclu dans les réglages", func(p *param, _ *jeuEchangeFaux) { p.exclure = "1:1:8" }},
		{"refus du jeu sur Transporter", func(_ *param, j *jeuEchangeFaux) { j.refusEnvoi = true }},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			p, j, _, tache, _ := setupDeuxPlanetes(true)
			c.regler(p, j)
			tache.Controler()
			if len(j.envois) != 0 || len(j.construit) != 0 || len(tache.livraisons) != 0 {
				t.Errorf("%s : rien ne doit partir (envois=%v const=%v livraisons=%d)", c.nom, j.envois, j.construit, len(tache.livraisons))
			}
		})
	}
}

func TestEchangeExclutLesLunes(t *testing.T) {
	// 1. Une lune qui manque de ressources ne reçoit jamais de transport depuis une planète riche.
	p, j, _, tache, _ := setupDeuxPlanetes(true)
	p.entiers["lune_base"] = 5
	lune := luneCible(9, 1, "Lune A")
	j.cibles = []Cible{j.cibles[0], lune}
	j.etats[9] = etatPlanete(map[ogame.ID]int64{}, ogame.Resources{Metal: 100})
	j.couts[9] = ogame.Resources{Metal: 20000, Crystal: 40000, Deuterium: 20000}
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 {
		t.Fatalf("une lune ne doit jamais recevoir de transport : envois=%v const=%v", j.envois, j.construit)
	}

	// 2. Une lune riche avec cargos ne donne jamais de ressources à une planète.
	p, j, _, tache, _ = setupDeuxPlanetes(true)
	j.cibles = []Cible{j.cibles[1], lune} // planète B pauvre + lune riche uniquement
	j.etats[9] = etatPlanete(map[ogame.ID]int64{}, ogame.Resources{Metal: 999999, Crystal: 999999, Deuterium: 999999})
	j.cargos[9] = 100
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 {
		t.Fatalf("une lune ne doit jamais donner de ressources : envois=%v const=%v", j.envois, j.construit)
	}

	// 3. Une lune qui a ses propres ressources continue de construire normalement en local.
	p.entiers["lune_base"] = 5
	j.couts[9] = ogame.Resources{Metal: 20000, Crystal: 40000, Deuterium: 20000}
	tache.prochaine = map[ogame.CelestialID]time.Time{}
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 1 || j.construit[0].cible != 9 || j.construit[0].id != ogame.LunarBaseID {
		t.Fatalf("la lune doit construire sur place sans aucun transport : envois=%v const=%+v", j.envois, j.construit)
	}
}

func TestEchangeGardesPauseSommeilEtAttaque(t *testing.T) {
	// 1. Pause ou sommeil avant envoi : aucun appel, aucun envoi.
	_, j, dort, tache, _ := setupDeuxPlanetes(true)
	*dort = true
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 || j.stockAppels != 0 {
		t.Fatalf("en pause/sommeil : rien attendu (%v, %v, %d)", j.envois, j.construit, j.stockAppels)
	}

	// 2. Attaque en cours avant envoi : aucun envoi.
	*dort = false
	j.attaques = 1
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 {
		t.Fatalf("pendant une attaque : rien ne doit partir (%v, %v)", j.envois, j.construit)
	}

	// 3. Attaque puis pause/sommeil à l'arrivée d'un transport : lancement différé jusqu'à la fin.
	_, j, dort, tache, now := setupDeuxPlanetes(true)
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("1 envoi attendu : %v", j.envois)
	}
	j.livrer()
	*now = now.Add(time.Hour + time.Minute)
	j.attaques = 1
	tache.Controler()
	if len(j.construit) != 0 {
		t.Fatal("aucun lancement à l'arrivée pendant une attaque")
	}
	j.attaques = 0
	*dort = true
	tache.Controler()
	if len(j.construit) != 0 {
		t.Fatal("aucun lancement à l'arrivée pendant la pause ou le sommeil")
	}
	*dort = false
	tache.Controler()
	if len(j.construit) != 1 {
		t.Fatalf("le lancement doit partir dès la fin de la pause/attaque : %v", j.construit)
	}
}

func TestEchangeManqueRessourcesALArrivee(t *testing.T) {
	_, j, _, tache, now := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)
	tache.Controler()
	j.livrer()
	// Les ressources de B ont disparu entre-temps.
	e := j.etats[2]
	e.Dispo.Metal = 0
	j.etats[2] = e

	// Dans le délai de grâce (2 min après arrivée) : on attend encore.
	*now = now.Add(time.Hour + 2*time.Minute)
	tache.Controler()
	if len(j.construit) != 0 || len(tache.livraisons) != 1 {
		t.Fatalf("dans le délai de grâce, la livraison reste suivie : const=%v liv=%d", j.construit, len(tache.livraisons))
	}

	// Passé le délai de grâce (10 min après arrivée) : abandon propre, réservation libérée.
	*now = now.Add(8 * time.Minute)
	tache.Controler()
	if len(j.construit) != 0 || len(tache.livraisons) != 0 {
		t.Fatalf("après grâce : abandon sans lancement attendu (const=%v liv=%d)", j.construit, len(tache.livraisons))
	}
	if _, ok := coord.BatimentReserve(2, ""); ok {
		t.Error("la réservation doit être libérée après abandon")
	}
}

func TestEchangePrioriteAvecConstruire(t *testing.T) {
	// 1. Construire en attente NON payable (500 000 M) ne bloque PAS Bâtiments (1 200 payable).
	_, j, _, tache, _ := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	reveilConstruire := 0
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilConstruire++ })
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:1",
		Planete:        versPlaneteTransport(j.cibles[0]),
		Nom:            "Mine de métal",
		Cout:           ogame.Resources{Metal: 500000},
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 1 || reveilConstruire != 0 {
		t.Fatalf("Construire non payable ne doit pas bloquer Bâtiments : envois=%v reveil=%d", j.envois, reveilConstruire)
	}

	// 2. Les deux payables : Construire (7 000) > Bâtiments (1 200) -> Construire passe devant et est réveillé !
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	coord = transport.NewCoordinateur()
	reveilConstruire = 0
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilConstruire++ })
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:1",
		Planete:        versPlaneteTransport(j.cibles[0]),
		Nom:            "Mine de métal",
		Cout:           ogame.Resources{Metal: 5000, Crystal: 2000}, // 7 000 > 1 200
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 || reveilConstruire != 1 {
		t.Fatalf("Construire plus coûteux et payable doit gagner : envois=%v const=%v reveil=%d", j.envois, j.construit, reveilConstruire)
	}
	if msg := tache.etats[2]; !strings.Contains(msg, "priorité à Construire") {
		t.Errorf("message attendu avec priorité à Construire, obtenu %q", msg)
	}

	// 3. Les deux payables : Bâtiments (10 000) > Construire (7 000) -> Bâtiments passe devant !
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	j.couts[2] = ogame.Resources{Metal: 6000, Crystal: 4000} // 10 000 > 7 000
	coord = transport.NewCoordinateur()
	reveilConstruire = 0
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilConstruire++ })
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:1",
		Planete:        versPlaneteTransport(j.cibles[0]),
		Nom:            "Mine de métal",
		Cout:           ogame.Resources{Metal: 5000, Crystal: 2000},
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 1 || reveilConstruire != 0 {
		t.Fatalf("Bâtiments plus coûteux (10 000 > 7 000) doit gagner : envois=%v reveil=%d", j.envois, reveilConstruire)
	}

	// 4. Même sur une construction locale de Bâtiments (500 M sur A), Construire plus coûteux et payable (8 000) gagne !
	p, j, _, tache, _ := setupDeuxPlanetes(true)
	p.entiers["mine_metal"] = 15
	j.couts[1] = ogame.Resources{Metal: 500}
	j.cibles = []Cible{j.cibles[0], j.cibles[1]}
	eB := j.etats[2]
	eB.Niveaux[ogame.MetalMineID] = 15 // B n'a rien à construire dans Bâtiments
	j.etats[2] = eB
	coord = transport.NewCoordinateur()
	reveilConstruire = 0
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilConstruire++ })
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:2",
		Planete:        versPlaneteTransport(j.cibles[1]),
		Nom:            "Mine de cristal",
		Cout:           ogame.Resources{Metal: 8000},
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.construit) != 0 || reveilConstruire != 1 {
		t.Fatalf("Construire (8 000) devait passer devant le lancement local Bâtiments (500) : const=%v reveil=%d", j.construit, reveilConstruire)
	}
}

func TestEchangePlusieursPlanetesPlusCouteuseDAbord(t *testing.T) {
	p, j, _, tache, _ := setupDeuxPlanetes(true)
	pC := planeteCible(3, "C")
	j.cibles = append(j.cibles, pC)
	// A n'a que 5 500 M (assez pour C à 5 000 M OU B à 1 000 M, pas les deux).
	eA := j.etats[1]
	eA.Dispo = ogame.Resources{Metal: 5500, Crystal: 0, Deuterium: 1000}
	j.etats[1] = eA
	j.etats[2] = etatPlanete(map[ogame.ID]int64{ogame.MetalMineID: 5}, ogame.Resources{})
	j.etats[3] = etatPlanete(map[ogame.ID]int64{ogame.MetalMineID: 8}, ogame.Resources{})
	j.couts[2] = ogame.Resources{Metal: 1000}
	j.couts[3] = ogame.Resources{Metal: 5000}
	p.entiers["mine_metal"] = 10

	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].vers != 3 || j.envois[0].charge.Metal != 5000 {
		t.Fatalf("C (5 000 M) devait passer avant B (1 000 M) : envois=%+v", j.envois)
	}
}

func TestEchangeCoordinationVerrouEtReservationConstruire(t *testing.T) {
	// 1. Verrou d'envoi tenu par Construire : Bâtiments attend.
	_, j, _, tache, _ := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)
	if !coord.AcquerirEnvoi(transport.SourceConstruire) {
		t.Fatal("verrou attendu")
	}
	tache.Controler()
	if len(j.envois) != 0 || !strings.Contains(tache.etats[2], "Construire") {
		t.Fatalf("Bâtiments doit attendre pendant un envoi Construire : envois=%v msg=%q", j.envois, tache.etats[2])
	}
	coord.LibererEnvoi(transport.SourceConstruire)

	// 2. Réservation en route de Construire sur B : même interrupteur éteint, Bâtiments ne touche pas B.
	_, j, _, tache, _ = setupDeuxPlanetes(false)
	eB := j.etats[2]
	eB.Dispo = ogame.Resources{Metal: 1000, Crystal: 500} // suffirait sans la réservation
	j.etats[2] = eB
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:             "construire:2",
		Source:         transport.SourceConstruire,
		CibleID:        2,
		OccupeBatiment: true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{2: {Metal: 800, Crystal: 400}},
	})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.construit) != 0 {
		t.Fatalf("Bâtiments ne doit pas lancer sur une planète réservée par Construire : %+v", j.construit)
	}
}

func TestEchangeCoordinationBatimentsAvecRecherches(t *testing.T) {
	// 1. Verrou d'envoi tenu par Recherches : Bâtiments attend en citant Recherches.
	_, j, _, tache, _ := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)
	if !coord.AcquerirEnvoi(transport.SourceRecherches) {
		t.Fatal("verrou attendu")
	}
	tache.Controler()
	if len(j.envois) != 0 || !strings.Contains(tache.etats[2], "Recherches") {
		t.Fatalf("Bâtiments doit attendre pendant un envoi Recherches : envois=%v msg=%q", j.envois, tache.etats[2])
	}
	coord.LibererEnvoi(transport.SourceRecherches)

	// 2. Livraison Recherches en route : Bâtiments diffère l'amélioration d'un laboratoire de recherche.
	p, j, _, tache, _ := setupDeuxPlanetes(true)
	p.entiers = map[string]int{"laboratoire": 10, CleIntervalleMin: 10, CleIntervalleMax: 10}
	j.etats[1] = etatPlanete(map[ogame.ID]int64{ogame.ResearchLabID: 10}, ogame.Resources{Metal: 50000, Crystal: 20000, Deuterium: 10000})
	j.etats[2] = etatPlanete(map[ogame.ID]int64{ogame.ResearchLabID: 5}, ogame.Resources{Metal: 100})
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:              "recherches:1",
		Source:          transport.SourceRecherches,
		CibleID:         1,
		OccupeRecherche: true,
		Ressources:      map[ogame.CelestialID]ogame.Resources{1: {Crystal: 1000}},
	})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 0 || len(j.construit) != 0 || !strings.Contains(tache.etats[2], "Recherches") {
		t.Fatalf("un laboratoire ne doit pas être lancé pendant une livraison Recherches : envois=%v const=%v msg=%q", j.envois, j.construit, tache.etats[2])
	}
}

func TestEscaleBatiments(t *testing.T) {
	for _, echange := range []bool{false, true} {
		p, j, dort, tache, now := setupDeuxPlanetes(echange)
		coord := transport.NewCoordinateur()
		tache.Coordonner(coord)
		lune := luneCible(99, 2, "Lune").Coord
		appels := 0
		apporter := func(c transport.Planete, cout ogame.Resources) (time.Duration, bool) {
			appels++
			if c.ID != 2 || cout != j.couts[2] {
				t.Fatalf("cible ou coût incorrect : %+v %v", c, cout)
			}
			return time.Minute, true
		}
		*dort = true
		if tache.FinancerEscale(lune, apporter) {
			t.Fatal("sommeil")
		}
		*dort = false
		p.exclure = "1:2:8"
		if tache.FinancerEscale(lune, apporter) {
			t.Fatal("exclusion")
		}
		p.exclure = ""
		if !tache.FinancerEscale(lune, apporter) || tache.FinancerEscale(lune, apporter) || appels != 1 {
			t.Fatal("une seule livraison attendue")
		}
		tache.Controler()
		if len(j.envois) != 0 || len(j.construit) != 0 || coord.RessourcesProtegees(2) != j.couts[2] {
			t.Fatal("livraison non protégée")
		}
		*now = now.Add(2 * time.Minute)
		e := j.etats[2]
		e.Dispo = j.couts[2]
		j.etats[2] = e
		tache.Controler()
		if len(j.construit) != 1 || j.construit[0].cible != 2 || transport.Positif(coord.RessourcesProtegees(2)) {
			t.Fatalf("arrivée : %v", j.construit)
		}
	}
}

func TestHorairesConstruction(t *testing.T) {
	for _, echange := range []bool{false, true} {
		_, _, _, tache, now := setupDeuxPlanetes(echange)
		*now = time.Now()
		tache.Controler()
		h := tache.Suivi.Horaires()
		if h.EnCours || h.Dernier == nil || h.Prochain == nil || !h.Prochain.Equal(tache.prochaine[1]) {
			t.Fatalf("échange=%v : horaires après contrôle %+v", echange, h)
		}
		tache.Controler()
		suivant := tache.Suivi.Horaires()
		if suivant.Dernier == nil || !suivant.Dernier.Equal(*h.Dernier) || suivant.Prochain == nil || !suivant.Prochain.Equal(*h.Prochain) {
			t.Fatalf("échange=%v : horaires modifiés sans contrôle %+v", echange, suivant)
		}
	}
}

func TestHorairesConstructionLivraison(t *testing.T) {
	_, j, _, tache, now := setupDeuxPlanetes(true)
	*now = time.Now()
	tache.Controler()
	liv := tache.livraisons[2]
	if liv == nil {
		t.Fatal("livraison attendue")
	}
	tache.prochaine[1] = now.Add(2 * time.Hour)
	tache.Controler()
	h := tache.Suivi.Horaires()
	if h.Prochain == nil || !h.Prochain.Equal(liv.Arrivee.Add(margeArrivee)) {
		t.Fatalf("contrôle à l’arrivée attendu, obtenu %+v", h)
	}

	j.livrer()
	*now = *h.Prochain
	debut := time.Now()
	tache.Controler()
	apres := tache.Suivi.Horaires()
	if apres.Dernier == nil || apres.Dernier.Before(debut) || apres.Prochain == nil || !apres.Prochain.Equal(tache.prochaine[2]) {
		t.Fatalf("horaires après livraison %+v", apres)
	}
}

func TestHorairesConstructionLune(t *testing.T) {
	_, j, _, tache, now := setupDeuxPlanetes(true)
	*now = time.Now()
	j.cibles = []Cible{luneCible(3, 1, "Lune")}
	j.etats[3] = Etat{Niveaux: map[ogame.ID]int64{}}
	tache.Controler()
	h := tache.Suivi.Horaires()
	if h.Dernier == nil || h.Prochain == nil || !h.Prochain.Equal(tache.prochaine[3]) {
		t.Fatalf("horaires de la lune %+v", h)
	}
}

func TestPrioriteUsinesAvecLivraison(t *testing.T) {
	p, j, _, tache, now := setupDeuxPlanetes(true)
	p.prioriteUsines = true
	p.entiers["usine_robots"] = 1
	j.etats[1].Niveaux[ogame.RoboticsFactoryID] = 1
	j.etats[2].Niveaux[ogame.MetalMineID] = 0
	tache.Controler()
	if len(j.envois) != 1 || len(j.construit) != 0 {
		t.Fatal("livraison attendue avant la construction")
	}
	j.livrer()
	*now = now.Add(61 * time.Minute)
	tache.Controler()
	if len(j.construit) != 1 || j.construit[0] != (constructionNotee{cible: 2, id: ogame.RoboticsFactoryID}) {
		t.Fatalf("usine de robots attendue sur B, obtenu %v", j.construit)
	}
}
