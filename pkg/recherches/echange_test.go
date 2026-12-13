package recherches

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

type lancementNote struct {
	cible ogame.CelestialID
	id    ogame.ID
}

type jeuEchangeFaux struct {
	cibles      []Cible
	labos       map[ogame.CelestialID]int64
	recherches  map[ogame.ID]int64
	dispos      map[ogame.CelestialID]ogame.Resources
	cargos      map[ogame.CelestialID]int64
	capCargo    int64
	cout        ogame.Resources
	rechEnCours ogame.ID
	resteRech   int64
	laboHausse  bool
	resteLabo   int64
	attaques    int
	errAttaques error
	slotsLibres int64
	refusEnvoi  bool
	refusLancer bool
	enVol       map[ogame.CelestialID]ogame.Resources
	envois      []envoiNote
	lances      []lancementNote
	stockAppels int
	labosLus    int
}

func nouveauJeuEchange() *jeuEchangeFaux {
	return &jeuEchangeFaux{
		labos:       map[ogame.CelestialID]int64{},
		recherches:  map[ogame.ID]int64{},
		dispos:      map[ogame.CelestialID]ogame.Resources{},
		cargos:      map[ogame.CelestialID]int64{},
		enVol:       map[ogame.CelestialID]ogame.Resources{},
		capCargo:    25000,
		slotsLibres: 5,
	}
}

func (j *jeuEchangeFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuEchangeFaux) Laboratoire(c Cible) (int64, error) {
	j.labosLus++
	return j.labos[c.ID], nil
}
func (j *jeuEchangeFaux) Etat(c Cible) (Etat, error) {
	if _, ok := j.dispos[c.ID]; !ok {
		return Etat{}, errors.New("inconnue")
	}
	rechs := make(map[ogame.ID]int64, len(j.recherches))
	for k, v := range j.recherches {
		rechs[k] = v
	}
	return Etat{
		Recherches:     rechs,
		Laboratoire:    j.labos[c.ID],
		Dispo:          j.dispos[c.ID],
		Recherche:      j.rechEnCours,
		ResteRecherche: j.resteRech,
		LaboEnHausse:   j.laboHausse,
		ResteLabo:      j.resteLabo,
	}, nil
}
func (j *jeuEchangeFaux) Cout(Cible, ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.cout, 5 * time.Minute, nil
}
func (j *jeuEchangeFaux) Lancer(c Cible, id ogame.ID) error {
	if j.refusLancer {
		return errors.New("refus lancement")
	}
	j.dispos[c.ID] = transport.Deduit(j.dispos[c.ID], j.cout)
	j.rechEnCours = id
	j.resteRech = 300
	j.lances = append(j.lances, lancementNote{cible: c.ID, id: id})
	return nil
}
func (j *jeuEchangeFaux) Stock(c Cible) (ogame.Resources, int64, error) {
	j.stockAppels++
	if transport.EstLune(c.Coord) {
		return ogame.Resources{}, 0, errors.New("lune interdite")
	}
	return j.dispos[c.ID], j.cargos[c.ID], nil
}
func (j *jeuEchangeFaux) CapaciteGT() int64                              { return j.capCargo }
func (j *jeuEchangeFaux) Carburant(_, _ ogame.Coordinate, n int64) int64 { return 100 * n }
func (j *jeuEchangeFaux) Duree(_, _ ogame.Coordinate) time.Duration      { return time.Hour }
func (j *jeuEchangeFaux) Attaques() (int, error)                         { return j.attaques, j.errAttaques }
func (j *jeuEchangeFaux) EmplacementsLibres() (int64, error)             { return j.slotsLibres, nil }
func (j *jeuEchangeFaux) Transporter(de, vers Cible, n int64, ch ogame.Resources) error {
	if transport.EstLune(de.Coord) || transport.EstLune(vers.Coord) {
		return errors.New("lune interdite")
	}
	if j.refusEnvoi {
		return errors.New("refus envoi")
	}
	r := j.dispos[de.ID]
	r.Metal -= ch.Metal
	r.Crystal -= ch.Crystal
	r.Deuterium -= ch.Deuterium + 100*n
	j.dispos[de.ID] = r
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
		cur := j.dispos[id]
		cur.Metal += r.Metal
		cur.Crystal += r.Crystal
		cur.Deuterium += r.Deuterium
		j.dispos[id] = cur
	}
	j.enVol = map[ogame.CelestialID]ogame.Resources{}
}

func planeteCible(id int64, nom string) Cible {
	return Cible{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: id, Position: 8, Type: ogame.PlanetType}}
}

func luneCible(id int64, sys int64, nom string) Cible {
	return Cible{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: sys, Position: 8, Type: ogame.MoonType}}
}

func setupDeuxPlanetes(echange bool) (*param, *jeuEchangeFaux, *bool, *Tache, *time.Time) {
	p := &param{
		actif:   true,
		echange: echange,
		entiers: map[string]int{"energie": 5, CleIntervalleMin: 10, CleIntervalleMax: 10},
	}
	j := nouveauJeuEchange()
	pA, pB := planeteCible(1, "A"), planeteCible(2, "B")
	j.cibles = []Cible{pA, pB}
	// B a le plus gros laboratoire (8) mais manque de ressources ; A a ressources + cargos.
	j.labos[1], j.labos[2] = 3, 8
	j.dispos[1] = ogame.Resources{Metal: 50000, Crystal: 20000, Deuterium: 10000}
	j.dispos[2] = ogame.Resources{Metal: 0, Crystal: 100, Deuterium: 0}
	j.cargos[1] = 10
	j.cout = ogame.Resources{Metal: 0, Crystal: 800, Deuterium: 400}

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
	if len(j.envois) != 0 || len(j.lances) != 0 || j.stockAppels != 0 {
		t.Fatalf("interrupteur éteint : aucun transport ni lecture de stock attendu (envois=%v lances=%v stock=%d)", j.envois, j.lances, j.stockAppels)
	}
}

func TestEchangeCompletTransportPuisRechercheALArrivee(t *testing.T) {
	_, j, _, tache, now := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)

	// Tour 1 : envoi de 2 grands transporteurs depuis A vers B (plus gros labo) avec 700 C et 400 D.
	tache.Controler()
	if len(j.envois) != 1 || len(j.lances) != 0 {
		t.Fatalf("1 envoi attendu, aucun lancement avant l'arrivée : envois=%+v lances=%+v", j.envois, j.lances)
	}
	env := j.envois[0]
	if env.de != 1 || env.vers != 2 || env.n != transport.MinCargos || env.charge != (ogame.Resources{Crystal: 700, Deuterium: 400}) {
		t.Fatalf("envoi inattendu : %+v", env)
	}
	if src, ok := coord.RechercheReservee(""); !ok || src != transport.SourceRecherches {
		t.Fatalf("la file de recherche doit être réservée pendant le vol : %v %v", src, ok)
	}
	if res := coord.RessourcesReservees(2, ""); res != (ogame.Resources{Crystal: 800, Deuterium: 400}) {
		t.Fatalf("coût attendu réservé sur B, obtenu %+v", res)
	}

	// Tour 2 pendant le vol (30 min) : aucun second envoi, aucune relecture des laboratoires.
	labosAvant := j.labosLus
	*now = now.Add(30 * time.Minute)
	tache.Controler()
	if len(j.envois) != 1 || len(j.lances) != 0 || j.labosLus != labosAvant {
		t.Fatalf("pendant le vol : rien de nouveau ni relecture de labos attendus (envois=%v lances=%v labos=%d->%d)", j.envois, j.lances, labosAvant, j.labosLus)
	}

	// Arrivée (1 h + marge) : recherche lancée automatiquement, réservation libérée.
	j.livrer()
	*now = now.Add(31 * time.Minute)
	tache.Controler()
	if len(j.lances) != 1 || j.lances[0].cible != 2 || j.lances[0].id != ogame.EnergyTechnologyID {
		t.Fatalf("énergie attendue sur B à l'arrivée : %+v", j.lances)
	}
	if _, ok := coord.RechercheReservee(""); ok {
		t.Error("la réservation de recherche doit être libérée après le lancement")
	}
}

func TestEchangeRefusSansEnvoiPartiel(t *testing.T) {
	cas := []struct {
		nom    string
		regler func(j *jeuEchangeFaux)
	}{
		{"ressources globales insuffisantes", func(j *jeuEchangeFaux) {
			j.dispos[1] = ogame.Resources{Crystal: 500, Deuterium: 1000} // 100 + 500 = 600 < 800
		}},
		{"moins de 2 grands transporteurs", func(j *jeuEchangeFaux) { j.cargos[1] = 1 }},
		{"carburant insuffisant", func(j *jeuEchangeFaux) {
			j.dispos[1] = ogame.Resources{Crystal: 1000, Deuterium: 500} // 400 charge + 200 carburant = 600 > 500
		}},
		{"emplacements de flotte pleins", func(j *jeuEchangeFaux) { j.slotsLibres = 0 }},
		{"refus du jeu sur Transporter", func(j *jeuEchangeFaux) { j.refusEnvoi = true }},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			_, j, _, tache, _ := setupDeuxPlanetes(true)
			c.regler(j)
			tache.Controler()
			if len(j.envois) != 0 || len(j.lances) != 0 || tache.livraison != nil {
				t.Errorf("%s : rien ne doit partir (envois=%v lances=%v liv=%+v)", c.nom, j.envois, j.lances, tache.livraison)
			}
		})
	}
}

func TestEchangeExclutLesLunes(t *testing.T) {
	// Une lune riche avec cargos ne donne jamais de ressources à la planète de recherche.
	_, j, _, tache, _ := setupDeuxPlanetes(true)
	lune := luneCible(9, 1, "Lune A")
	j.cibles = []Cible{j.cibles[1], lune} // planète B pauvre + lune riche uniquement
	j.dispos[9] = ogame.Resources{Metal: 999999, Crystal: 999999, Deuterium: 999999}
	j.cargos[9] = 100
	tache.Controler()
	if len(j.envois) != 0 || len(j.lances) != 0 {
		t.Fatalf("une lune ne doit jamais donner de ressources : envois=%v lances=%v", j.envois, j.lances)
	}
}

func TestEchangeGardesPauseSommeilEtAttaque(t *testing.T) {
	// 1. Pause ou sommeil avant envoi : aucun appel, aucun envoi.
	_, j, dort, tache, _ := setupDeuxPlanetes(true)
	*dort = true
	tache.Controler()
	if len(j.envois) != 0 || len(j.lances) != 0 || j.stockAppels != 0 {
		t.Fatalf("en pause/sommeil : rien attendu (%v, %v, %d)", j.envois, j.lances, j.stockAppels)
	}

	// 2. Attaque en cours avant envoi : aucun envoi.
	*dort = false
	j.attaques = 1
	tache.Controler()
	if len(j.envois) != 0 || len(j.lances) != 0 {
		t.Fatalf("pendant une attaque : rien ne doit partir (%v, %v)", j.envois, j.lances)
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
	if len(j.lances) != 0 {
		t.Fatal("aucun lancement à l'arrivée pendant une attaque")
	}
	j.attaques = 0
	*dort = true
	tache.Controler()
	if len(j.lances) != 0 {
		t.Fatal("aucun lancement à l'arrivée pendant la pause ou le sommeil")
	}
	*dort = false
	tache.Controler()
	if len(j.lances) != 1 {
		t.Fatalf("le lancement doit partir dès la fin de la pause/attaque : %v", j.lances)
	}
}

func TestEchangeManqueEtBlocagesALArrivee(t *testing.T) {
	// 1. Ressources disparues à l'arrivée : attente dans le délai de grâce, puis abandon propre.
	_, j, _, tache, now := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)
	tache.Controler()
	j.livrer()
	j.dispos[2] = ogame.Resources{}

	*now = now.Add(time.Hour + 2*time.Minute)
	tache.Controler()
	if len(j.lances) != 0 || tache.livraison == nil {
		t.Fatalf("dans le délai de grâce, la livraison reste suivie : lances=%v liv=%+v", j.lances, tache.livraison)
	}
	*now = now.Add(8 * time.Minute)
	tache.Controler()
	if len(j.lances) != 0 || tache.livraison != nil {
		t.Fatalf("après grâce : abandon sans lancement attendu (lances=%v liv=%+v)", j.lances, tache.livraison)
	}
	if _, ok := coord.RechercheReservee(""); ok {
		t.Error("la réservation doit être libérée après abandon")
	}

	// 2. Laboratoire en construction à l'arrivée : attend pendant graceFile, puis lance dès la fin.
	_, j, _, tache, now = setupDeuxPlanetes(true)
	tache.Controler()
	j.livrer()
	j.laboHausse = true
	*now = now.Add(time.Hour + 2*time.Minute)
	tache.Controler()
	if len(j.lances) != 0 || tache.livraison == nil {
		t.Fatalf("labo en hausse dans le délai de grâce : attente attendue (lances=%v liv=%+v)", j.lances, tache.livraison)
	}
	j.laboHausse = false
	*now = now.Add(2 * time.Minute)
	tache.Controler()
	if len(j.lances) != 1 || tache.livraison != nil {
		t.Fatalf("après fin du labo, la recherche doit partir : lances=%v liv=%+v", j.lances, tache.livraison)
	}
}

func TestEchangePrioriteAvecConstruireEtBatiments(t *testing.T) {
	// 1. Construire non payable (500 000 M) ne bloque PAS Recherches (1 200 payable).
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
		t.Fatalf("Construire non payable ne doit pas bloquer Recherches : envois=%v reveil=%d", j.envois, reveilConstruire)
	}

	// 2. Les deux payables : Bâtiments (7 000) > Recherches (1 200) -> Bâtiments passe devant et est réveillé !
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	coord = transport.NewCoordinateur()
	reveilBatiments := 0
	coord.EnregistrerReveil(transport.SourceBatiments, func() { reveilBatiments++ })
	coord.DefinirIntentions(transport.SourceBatiments, []transport.Intention{{
		ID:             "batiments:1",
		Planete:        versPlaneteTransport(j.cibles[0]),
		Nom:            "usine de nanites",
		Cout:           ogame.Resources{Metal: 5000, Crystal: 2000}, // 7 000 > 1 200
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 0 || len(j.lances) != 0 || reveilBatiments != 1 {
		t.Fatalf("Bâtiments plus coûteux et payable doit gagner : envois=%v lances=%v reveil=%d", j.envois, j.lances, reveilBatiments)
	}
	if !strings.Contains(tache.message, "priorité à Bâtiments") {
		t.Errorf("message attendu avec priorité à Bâtiments, obtenu %q", tache.message)
	}

	// 3. Les deux payables : Recherches (10 000) > Construire (7 000) -> Recherches passe devant !
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	j.cout = ogame.Resources{Crystal: 6000, Deuterium: 4000} // 10 000 > 7 000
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
		t.Fatalf("Recherches plus coûteuse (10 000 > 7 000) doit gagner : envois=%v reveil=%d", j.envois, reveilConstruire)
	}

	// 4. Même sur un lancement local de Recherches (500 C sur B), Construire plus coûteux et payable (8 000) gagne !
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	j.dispos[2] = ogame.Resources{Crystal: 1000, Deuterium: 1000}
	j.cout = ogame.Resources{Crystal: 500}
	coord = transport.NewCoordinateur()
	reveilConstruire = 0
	coord.EnregistrerReveil(transport.SourceConstruire, func() { reveilConstruire++ })
	coord.DefinirIntentions(transport.SourceConstruire, []transport.Intention{{
		ID:             "construire:1",
		Planete:        versPlaneteTransport(j.cibles[0]),
		Nom:            "Mine de cristal",
		Cout:           ogame.Resources{Metal: 8000},
		OccupeBatiment: true,
	}})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.lances) != 0 || reveilConstruire != 1 {
		t.Fatalf("Construire (8 000) devait passer devant le lancement local Recherches (500) : lances=%v reveil=%d", j.lances, reveilConstruire)
	}
}

func TestEchangeCoordinationVerrouEtReservationsExternes(t *testing.T) {
	// 1. Verrou d'envoi tenu par Bâtiments : Recherches attend.
	_, j, _, tache, _ := setupDeuxPlanetes(true)
	coord := transport.NewCoordinateur()
	tache.Coordonner(coord)
	if !coord.AcquerirEnvoi(transport.SourceBatiments) {
		t.Fatal("verrou attendu")
	}
	tache.Controler()
	if len(j.envois) != 0 || !strings.Contains(tache.message, "Bâtiments") {
		t.Fatalf("Recherches doit attendre pendant un envoi Bâtiments : envois=%v msg=%q", j.envois, tache.message)
	}
	coord.LibererEnvoi(transport.SourceBatiments)

	// 2. Livraison Plasma de Construire en route : même interrupteur éteint, Recherches attend.
	_, j, _, tache, _ = setupDeuxPlanetes(false)
	j.dispos[2] = ogame.Resources{Crystal: 5000, Deuterium: 5000}
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:              "construire:1",
		Source:          transport.SourceConstruire,
		CibleID:         1,
		OccupeRecherche: true,
		Ressources:      map[ogame.CelestialID]ogame.Resources{1: {Crystal: 1000}},
	})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.lances) != 0 || !strings.Contains(tache.message, "Construire") {
		t.Fatalf("Recherches ne doit pas lancer pendant une livraison Plasma de Construire : lances=%+v msg=%q", j.lances, tache.message)
	}

	// 3. Livraison Laboratoire de Bâtiments en route : Recherches attend.
	_, j, _, tache, _ = setupDeuxPlanetes(true)
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:             "batiments:1",
		Source:         transport.SourceBatiments,
		CibleID:        1,
		OccupeBatiment: true,
		OccupeLabo:     true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{1: {Metal: 500}},
	})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.envois) != 0 || len(j.lances) != 0 || !strings.Contains(tache.message, "laboratoire") {
		t.Fatalf("Recherches doit attendre pendant une livraison de laboratoire : envois=%v lances=%v msg=%q", j.envois, j.lances, tache.message)
	}

	// 4. Ressources réservées sur B par Bâtiments (pour un bâtiment) : en mode local, Recherches ne les dépense pas.
	_, j, _, tache, _ = setupDeuxPlanetes(false)
	j.dispos[2] = ogame.Resources{Crystal: 1000, Deuterium: 500}
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:             "batiments:2",
		Source:         transport.SourceBatiments,
		CibleID:        2,
		OccupeBatiment: true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{2: {Crystal: 900}},
	})
	tache.Coordonner(coord)
	tache.Controler()
	if len(j.lances) != 0 {
		t.Fatalf("Recherches ne doit pas dépenser les ressources réservées sur B : %+v", j.lances)
	}
}
