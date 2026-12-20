package defense

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

type param struct {
	actif   bool
	entiers map[string]int
	textes  map[string]string
	bools   map[string]bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }
func (p *param) Booleen(_, cle string) bool { return p.bools[cle] }

type envoi struct {
	de     Cible
	dest   ogame.Coordinate
	ships  ogame.ShipsInfos
	charge ogame.Resources
}

// jeuFaux : aucune requête réelle ; garde les envois demandés.
type jeuFaux struct {
	attaques    []ogame.AttackEvent
	cibles      []Cible
	inv         map[ogame.CelestialID]Inventaire
	utilises    int64
	total       int64
	carburant   int64
	envois      []envoi
	refusCharge bool // refuse tout envoi qui porte des ressources
	refus       error
	errAttaques error
	lectures    int
}

func (j *jeuFaux) Attaques() ([]ogame.AttackEvent, error) {
	j.lectures++
	return j.attaques, j.errAttaques
}
func (j *jeuFaux) Cibles() ([]Cible, error)               { return j.cibles, nil }
func (j *jeuFaux) Inventaire(c Cible) (Inventaire, error) { return j.inv[c.ID], nil }
func (j *jeuFaux) Carburant(Cible, ogame.Coordinate, ogame.ShipsInfos) int64 {
	return j.carburant
}
func (j *jeuFaux) Emplacements() (int64, int64, error) { return j.utilises, j.total, nil }
func (j *jeuFaux) Replier(c Cible, dest ogame.Coordinate, s ogame.ShipsInfos, ch ogame.Resources) error {
	if j.refus != nil {
		return j.refus
	}
	if j.refusCharge && ch.Total() > 0 {
		return errors.New("chargement refusé")
	}
	j.envois = append(j.envois, envoi{c, dest, s, ch})
	return nil
}

func co(g, s, p int64, typ ogame.CelestialType) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: typ}
}

var (
	planeteA = Cible{ID: 1, Coord: co(1, 100, 8, ogame.PlanetType)}
	luneA    = Cible{ID: 2, Coord: co(1, 100, 8, ogame.MoonType), Lune: true}
	planeteB = Cible{ID: 3, Coord: co(1, 105, 4, ogame.PlanetType)}
)

func attaque(id int64, dest ogame.Coordinate, quand int64) ogame.AttackEvent {
	return ogame.AttackEvent{ID: id, MissionType: ogame.Attack, Destination: dest, ArriveIn: quand,
		ArrivalTime: time.Unix(1_800_000_000+quand, 0), AttackerID: 42, AttackerName: "Mechant"}
}

// nouveau : tâche allumée, repli vers la planète B, ressources emportées, alarme allumée.
func nouveau() (*Tache, *param, *jeuFaux, *time.Time) {
	p := &param{actif: true,
		entiers: map[string]int{CleIntervalleMin: 2, CleIntervalleMax: 10},
		textes:  map[string]string{CleDestination: "1:105:4"},
		bools:   map[string]bool{CleSommeil: true, CleSondes: true, CleAlarme: true, CleRessources: true}}
	j := &jeuFaux{
		cibles: []Cible{planeteA, luneA, planeteB}, total: 10, carburant: 100,
		inv: map[ogame.CelestialID]Inventaire{
			1: {Vaisseaux: ogame.ShipsInfos{LargeCargo: 10, Battlecruiser: 2}, Capacite: 1000, Ressources: ogame.Resources{Metal: 5000, Crystal: 400, Deuterium: 300}},
			2: {Vaisseaux: ogame.ShipsInfos{Destroyer: 1}, Capacite: 50, Ressources: ogame.Resources{Metal: 10, Deuterium: 500}},
		},
	}
	maintenant := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, nil)
	t.local = func() time.Time { return maintenant }
	return t, p, j, &maintenant
}

func TestEteinteOuJeuAbsentNeLitRien(t *testing.T) {
	tache, p, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	p.actif = false
	tache.Controler()
	p.actif = true
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 {
		t.Fatalf("rien ne devait être lu ni envoyé : %d lectures, %v", j.lectures, j.envois)
	}
}

func TestPasDAttaqueNeFaitRien(t *testing.T) {
	tache, _, j, _ := nouveau()
	tache.Controler()
	if j.lectures != 1 || len(j.envois) != 0 {
		t.Fatalf("%d lectures, envois %v", j.lectures, j.envois)
	}
}

func TestSommeilSelonLeReglage(t *testing.T) {
	tache, p, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.dort = func() bool { return true }
	p.bools[CleSommeil] = false
	tache.Controler()
	if j.lectures != 0 {
		t.Fatal("surveillance pendant le sommeil alors que le réglage dit non")
	}
	p.bools[CleSommeil] = true
	tache.Controler()
	if j.lectures != 1 || len(j.envois) != 1 {
		t.Fatalf("la surveillance devait continuer pendant le sommeil : %d lectures, %v", j.lectures, j.envois)
	}
}

func TestAttaqueMetLaFlotteALAbriAvecRessources(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("%d envois : %v", len(j.envois), j.envois)
	}
	e := j.envois[0]
	if e.de.ID != 1 || e.dest != planeteB.Coord || e.ships.LargeCargo != 10 || e.ships.Battlecruiser != 2 {
		t.Fatalf("envoi inattendu : %+v", e)
	}
	// Capacité 1000, carburant 100 : 900 de place. Deutérium (300-100=200), puis cristal 400, puis métal 300.
	if e.charge != (ogame.Resources{Deuterium: 200, Crystal: 400, Metal: 300}) {
		t.Fatalf("chargement inattendu : %+v", e.charge)
	}
	if tache.replis != 1 || tache.attaques != 1 || tache.alerte == "" {
		t.Fatalf("état : replis %d, attaques %d, alerte %q", tache.replis, tache.attaques, tache.alerte)
	}
}

func TestUneAttaqueNEstTraiteeQuUneFois(t *testing.T) {
	tache, _, j, now := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	*now = now.Add(11 * time.Minute)
	tache.Controler()
	if j.lectures != 2 || len(j.envois) != 1 {
		t.Fatalf("%d lectures, %d envois", j.lectures, len(j.envois))
	}
}

func TestLeControleRespecteLIntervalle(t *testing.T) {
	tache, _, j, now := nouveau()
	tache.Controler()
	*now = now.Add(time.Minute)
	tache.Controler() // moins de 2 minutes : pas de nouvelle lecture
	if j.lectures != 1 {
		t.Fatalf("%d lectures", j.lectures)
	}
	*now = now.Add(10 * time.Minute)
	tache.Controler()
	if j.lectures != 2 {
		t.Fatalf("%d lectures", j.lectures)
	}
}

func TestSansDestinationAlerteSeulement(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.textes[CleDestination] = ""
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 0 || tache.alerte == "" {
		t.Fatalf("envois %v, alerte %q", j.envois, tache.alerte)
	}
}

func TestDestinationInvalideOuInconnueNEnvoieRien(t *testing.T) {
	tache, p, j, now := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	p.textes[CleDestination] = "n'importe quoi"
	tache.Controler()
	p.textes[CleDestination] = "9:9:9"
	*now = now.Add(time.Hour)
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois inattendus : %v", j.envois)
	}
}

func TestListeBlancheIgnore(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.textes[CleListeBlanche] = "7, 42 ; abc"
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 0 || tache.attaques != 0 || tache.alerte != "" {
		t.Fatalf("attaquant en liste blanche : envois %v, alerte %q", j.envois, tache.alerte)
	}
	ids, ignores := ParserListeBlanche("7, 42 ; abc\n9")
	if !ids[7] || !ids[42] || !ids[9] || len(ids) != 3 || len(ignores) != 1 || ignores[0] != "abc" {
		t.Fatalf("liste blanche mal lue : %v %v", ids, ignores)
	}
}

func TestSondesIgnoreesSeulementSiReglageAllume(t *testing.T) {
	sondes := &ogame.ShipsInfos{EspionageProbe: 5}
	mixte := &ogame.ShipsInfos{EspionageProbe: 5, LightFighter: 1}
	cas := []struct {
		nom     string
		a       ogame.AttackEvent
		ignorer bool
		envois  int
		alerte  bool
	}{
		{"espionnage ignoré", ogame.AttackEvent{ID: 1, MissionType: ogame.Spy, Destination: planeteA.Coord, ArriveIn: 600}, true, 0, false},
		{"attaque de sondes ignorée", ogame.AttackEvent{ID: 2, MissionType: ogame.Attack, Destination: planeteA.Coord, ArriveIn: 600, Ships: sondes}, true, 0, false},
		{"attaque mixte réagit", ogame.AttackEvent{ID: 3, MissionType: ogame.Attack, Destination: planeteA.Coord, ArriveIn: 600, Ships: mixte}, true, 1, true},
		{"composition inconnue réagit", ogame.AttackEvent{ID: 4, MissionType: ogame.Attack, Destination: planeteA.Coord, ArriveIn: 600}, true, 1, true},
		{"espionnage non ignoré : alerte sans repli", ogame.AttackEvent{ID: 5, MissionType: ogame.Spy, Destination: planeteA.Coord, ArriveIn: 600}, false, 0, true},
		{"attaque de sondes non ignorée", ogame.AttackEvent{ID: 6, MissionType: ogame.Attack, Destination: planeteA.Coord, ArriveIn: 600, Ships: sondes}, false, 1, true},
	}
	for _, c := range cas {
		tache, p, j, _ := nouveau()
		p.bools[CleSondes] = c.ignorer
		j.attaques = []ogame.AttackEvent{c.a}
		tache.Controler()
		if len(j.envois) != c.envois || (tache.alerte != "") != c.alerte {
			t.Errorf("%s : %d envois (%d attendus), alerte %q", c.nom, len(j.envois), c.envois, tache.alerte)
		}
	}
}

func TestMissilesAlerteSansRepli(t *testing.T) {
	tache, _, j, _ := nouveau()
	a := attaque(1, planeteA.Coord, 600)
	a.MissionType = ogame.MissileAttack
	a.Missiles = 12
	j.attaques = []ogame.AttackEvent{a}
	tache.Controler()
	if len(j.envois) != 0 || tache.alerte == "" {
		t.Fatalf("envois %v, alerte %q", j.envois, tache.alerte)
	}
}

func TestAlarmeEteinteGardeLeRepliSansAlerte(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.bools[CleAlarme] = false
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 1 || tache.alerte != "" {
		t.Fatalf("envois %v, alerte %q", j.envois, tache.alerte)
	}
}

func TestPlusieursAttaquesSurLaMemeCibleUnSeulRepli(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600), attaque(2, planeteA.Coord, 700), attaque(3, luneA.Coord, 650)}
	tache.Controler()
	if len(j.envois) != 2 {
		t.Fatalf("%d envois : %v", len(j.envois), j.envois)
	}
	if j.envois[0].de.ID != 1 || j.envois[1].de.ID != 2 {
		t.Fatalf("planète puis lune attendues : %+v", j.envois)
	}
}

func TestLuneVisee(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, luneA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].de.ID != 2 || j.envois[0].ships.Destroyer != 1 {
		t.Fatalf("envois : %+v", j.envois)
	}
	// Capacité 50, carburant 100 : plus de place, aucun chargement.
	if j.envois[0].charge.Total() != 0 {
		t.Fatalf("chargement inattendu : %+v", j.envois[0].charge)
	}
}

func TestSansRessourcesSiReglageEteint(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.bools[CleRessources] = false
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].charge.Total() != 0 {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestRepliSansRessourcesSiLeJeuRefuseLeChargement(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.refusCharge = true
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].charge.Total() != 0 {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestRefusDuJeuReessayeTroisFoisPuisAbandonne(t *testing.T) {
	tache, _, j, now := nouveau()
	j.refus = errors.New("refusé")
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 3000)}
	for i := 0; i < 5; i++ {
		tache.Controler()
		*now = now.Add(time.Minute + time.Second)
	}
	// 3 essais, chacun avec puis sans ressources = 6 appels refusés, mais aucun envoi réussi.
	if len(j.envois) != 0 || j.lectures != 3 {
		t.Fatalf("%d envois, %d lectures (3 essais attendus)", len(j.envois), j.lectures)
	}
	j.refus = nil
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("repli abandonné relancé")
	}
}

func TestPasDeRepliSiLaDestinationEstAussiAttaquee(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600), attaque(2, planeteB.Coord, 500)}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois vers une destination attaquée : %+v", j.envois)
	}
}

func TestPasDeRepliVersLaCibleElleMeme(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.textes[CleDestination] = "1:100:8"
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois : %+v", j.envois)
	}
}

func TestPasDeRepliSansPlaceNiCarburantNiTempsNiCible(t *testing.T) {
	tache, _, j, now := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	j.utilises = 10 // emplacements pleins
	tache.Controler()
	j.utilises = 0
	j.carburant = 100000 // pas assez de deutérium
	*now = now.Add(time.Minute + time.Second)
	tache.Controler()
	j.carburant = 100
	// attaque déjà arrivée
	j.attaques = []ogame.AttackEvent{attaque(2, planeteA.Coord, 0)}
	*now = now.Add(time.Minute + time.Second)
	tache.Controler()
	// cible qui n'est pas à nous
	j.attaques = []ogame.AttackEvent{attaque(3, co(9, 9, 9, ogame.PlanetType), 600)}
	*now = now.Add(time.Minute + time.Second)
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envois inattendus : %+v", j.envois)
	}
}

func TestListeIllisibleOnRessaieDansUneMinute(t *testing.T) {
	tache, _, j, now := nouveau()
	j.errAttaques = errors.New("page illisible")
	tache.Controler()
	*now = now.Add(61 * time.Second)
	tache.Controler()
	if j.lectures != 2 {
		t.Fatalf("%d lectures", j.lectures)
	}
}

func TestParserDestination(t *testing.T) {
	cas := []struct {
		in  string
		out ogame.Coordinate
		ok  bool
		err bool
	}{
		{"", ogame.Coordinate{}, false, false},
		{"3:190:15", co(3, 190, 15, ogame.PlanetType), true, false},
		{"[3:190:15]", co(3, 190, 15, ogame.PlanetType), true, false},
		{"3:190:15 lune", co(3, 190, 15, ogame.MoonType), true, false},
		{"3:190:15 Lune", co(3, 190, 15, ogame.MoonType), true, false},
		{"3:190", ogame.Coordinate{}, false, true},
		{"3:x:15", ogame.Coordinate{}, false, true},
		{"0:1:1", ogame.Coordinate{}, false, true},
	}
	for _, c := range cas {
		got, ok, err := ParserDestination(c.in)
		if (err != nil) != c.err || ok != c.ok || (ok && got != c.out) {
			t.Errorf("%q : %v %v %v", c.in, got, ok, err)
		}
	}
}

func TestQueDesSondes(t *testing.T) {
	if QueDesSondes(nil) || QueDesSondes(&ogame.ShipsInfos{}) {
		t.Error("flotte inconnue ou vide ne compte pas comme sondes")
	}
	if !QueDesSondes(&ogame.ShipsInfos{EspionageProbe: 3}) {
		t.Error("3 sondes seules")
	}
	if QueDesSondes(&ogame.ShipsInfos{EspionageProbe: 3, SmallCargo: 1}) {
		t.Error("sondes et cargo")
	}
	inconnu := &ogame.ShipsInfos{EspionageProbe: 3}
	inconnu.Set(ogame.DestroyerID, -1)
	if QueDesSondes(inconnu) {
		t.Error("vaisseau au nombre masqué")
	}
}

func TestChargement(t *testing.T) {
	inv := Inventaire{Capacite: 1000, Ressources: ogame.Resources{Metal: 5000, Crystal: 400, Deuterium: 300}}
	if got := chargement(inv, 100); got != (ogame.Resources{Deuterium: 200, Crystal: 400, Metal: 300}) {
		t.Errorf("%+v", got)
	}
	if got := chargement(inv, 1000); got.Total() != 0 {
		t.Errorf("capacité mangée par le carburant : %+v", got)
	}
}

func TestClesDuCatalogue(t *testing.T) {
	r := reglage.New(t.TempDir())
	for _, s := range reglage.Catalogue() {
		if s.Cle != Section {
			continue
		}
		if !s.Disponible {
			t.Error("section non disponible")
		}
		have := map[string]bool{}
		for _, c := range s.Champs {
			have[c.Cle] = true
		}
		cles := []string{CleSommeil, CleIntervalleMin, CleIntervalleMax, CleSondes, CleListeBlanche, CleAlarme, CleDestination, CleRessources}
		for _, k := range cles {
			if !have[k] {
				t.Errorf("clé %q absente du catalogue", k)
			}
		}
		if len(have) != len(cles) {
			t.Errorf("%d champs au catalogue, %d attendus", len(have), len(cles))
		}
		if r.Actif(Section) || r.Texte(Section, CleDestination) != "" || r.Texte(Section, CleListeBlanche) != "" {
			t.Error("active ou préremplie par défaut")
		}
		if !r.Booleen(Section, CleSommeil) || !r.Booleen(Section, CleSondes) || !r.Booleen(Section, CleAlarme) || !r.Booleen(Section, CleRessources) ||
			r.Entier(Section, CleIntervalleMin) != 2 || r.Entier(Section, CleIntervalleMax) != 10 {
			t.Errorf("valeurs par défaut inattendues : %+v", r.Valeurs()[Section])
		}
		if err := r.Enregistrer(reglage.Valeurs{Section: {"actif": true, "destination": "3:190:15 lune", "liste_blanche": "1,2", "intervalle_min": float64(5)}}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := ParserDestination(r.Texte(Section, CleDestination)); !ok || err != nil || r.Entier(Section, CleIntervalleMin) != 5 {
			t.Errorf("valeurs non conservées : %+v", r.Valeurs()[Section])
		}
		return
	}
	t.Fatal("section absente du catalogue")
}

func TestSurAlerteRecoitLesAttaquesNonIgnorees(t *testing.T) {
	tache, p, j, _ := nouveau()
	var recus []string
	tache.SurAlerte(func(s string) { recus = append(recus, s) })
	p.textes[CleListeBlanche] = "7"
	blanche := attaque(2, planeteA.Coord, 600)
	blanche.AttackerID = 7
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600), blanche}
	tache.Controler()
	if len(recus) != 1 {
		t.Fatalf("une alerte attendue (la liste blanche est ignorée), reçu %d : %v", len(recus), recus)
	}
	if want := "Mechant"; !strings.Contains(recus[0], want) {
		t.Fatalf("l'alerte %q devrait citer l'attaquant", recus[0])
	}
	// Une seconde lecture de la même attaque ne renvoie pas d'alerte.
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(recus) != 1 {
		t.Fatalf("la même attaque ne doit alerter qu'une fois : %v", recus)
	}
}

func TestResume(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.attaques = []ogame.AttackEvent{attaque(1, planeteA.Coord, 600)}
	tache.Controler()
	actif, msg, alerte, attaques, _ := tache.Resume()
	if !actif || msg == "" || alerte == "" || attaques != 1 {
		t.Fatalf("Resume = %v %q %q %d", actif, msg, alerte, attaques)
	}
}

func TestPassageManuelRespecteSommeilEtReprendIntervalle(t *testing.T) {
	tache, p, j, _ := nouveau()
	tache.Controler()
	tache.controlerPassage(true)
	tache.Controler()
	if j.lectures != 2 {
		t.Fatalf("%d lectures au lieu de 2", j.lectures)
	}
	tache.dort = func() bool { return true }
	p.bools[CleSommeil] = false
	tache.controlerPassage(true)
	if j.lectures != 2 {
		t.Fatal("surveillance pendant le sommeil")
	}
}
