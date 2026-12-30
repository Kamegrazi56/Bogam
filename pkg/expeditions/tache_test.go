package expeditions

import (
	"errors"
	"os"
	"testing"
	"time"

	v6 "github.com/alaingilbert/ogame/pkg/extractor/v6"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/semaine"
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
	depuis Cible
	flotte ogame.ShipsInfos
	dest   ogame.Coordinate
	fuel   int64
	heures int64
}

// jeuFaux : aucune requête réelle ; compte les envois demandés.
type jeuFaux struct {
	planetes []Cible
	univers  Univers
	etat     Etat
	navires  map[ogame.CelestialID]ogame.ShipsInfos
	refus    error
	envoyes  []envoi
	errEtat  error
	heure    time.Time // heure du serveur renvoyée (zéro : heure locale du test)
	errHeure error
	lectures int // nombre de lectures de l'heure du serveur
}

func (j *jeuFaux) HeureServeur() (time.Time, error) {
	j.lectures++
	if j.errHeure != nil {
		return time.Time{}, j.errHeure
	}
	return j.heure, nil
}
func (j *jeuFaux) Planetes() ([]Cible, error) { return j.planetes, nil }
func (j *jeuFaux) Univers() Univers           { return j.univers }
func (j *jeuFaux) Etat() (Etat, error) {
	e := j.etat
	e.Utilises += int64(len(j.envoyes))
	e.ExpUtilises += int64(len(j.envoyes))
	e.ParDepart = make(map[ogame.Coordinate]int)
	for c, n := range j.etat.ParDepart {
		e.ParDepart[c] = n
	}
	for _, envoi := range j.envoyes {
		e.ParDepart[envoi.depuis.Coord]++
		e.Retours = append(e.Retours, 90*time.Minute)
	}
	return e, j.errEtat
}
func (j *jeuFaux) Navires(c Cible) (ogame.ShipsInfos, error) { return j.navires[c.ID], nil }
func (j *jeuFaux) Envoyer(c Cible, n ogame.ShipsInfos, d ogame.Coordinate, fuel, heures int64) error {
	if j.refus != nil {
		return j.refus
	}
	j.envoyes = append(j.envoyes, envoi{c, n, d, fuel, heures})
	return nil
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	t.alea = func(int) int { return 0 }
	return t, &now
}

var lune1 = Cible{ID: 11, Coord: ogame.Coordinate{Galaxy: 5, System: 63, Position: 8, Type: ogame.MoonType}}
var lune2 = Cible{ID: 12, Coord: ogame.Coordinate{Galaxy: 5, System: 64, Position: 8, Type: ogame.MoonType}}
var planete1 = Cible{ID: 1, Coord: ogame.Coordinate{Galaxy: 5, System: 63, Position: 8, Type: ogame.PlanetType}}

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true,
		textes: map[string]string{CleOrigines: "5:63:8 lune", CleVaisseau(ogame.LargeCargoID): "288", CleVaisseau(ogame.EspionageProbeID): "1"},
		bools:  map[string]bool{CleHasard: false},
		entiers: map[string]int{CleDuree: 1, CleCarburant: 20000, CleSlotsLibres: 1,
			CleAttenteMin: 5, CleAttenteMax: 15, CleTourMin: 30, CleTourMax: 300, ClePortee: 1},
	}
	j := &jeuFaux{
		planetes: []Cible{planete1, lune1, lune2},
		univers:  Univers{Systemes: 499, Donut: true},
		etat:     Etat{Total: 10, ExpTotal: 4},
		navires:  map[ogame.CelestialID]ogame.ShipsInfos{11: ships(int64(ogame.LargeCargoID), 100000, int64(ogame.EspionageProbeID), 100), 12: ships(int64(ogame.LargeCargoID), 100000, int64(ogame.EspionageProbeID), 100)},
	}
	dort := false
	return p, j, &dort
}

func TestEteinteOuSansRienDeChoisi(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	p.actif = false
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("tâche éteinte : rien ne doit partir")
	}
	p.actif = true
	p.textes[CleOrigines] = ""
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("sans départ : rien ne doit partir")
	}
	p.textes[CleOrigines] = "5:63:8 lune"
	gt := CleVaisseau(ogame.LargeCargoID)
	sonde := CleVaisseau(ogame.EspionageProbeID)
	p.textes[gt], p.textes[sonde] = "", "  "
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("toutes les cases de vaisseaux vides : rien ne doit partir")
	}
	p.textes[gt], p.textes[sonde] = "0", "0"
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("toutes les cases à 0 : rien ne doit partir")
	}
	p.textes[gt] = "Banane"
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("case invalide : rien ne doit partir")
	}
	p.textes[gt], p.textes[sonde] = "288", "1"
	p.textes[CleOrigines] = "n'importe quoi"
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("réglage invalide : rien ne doit partir")
	}
	*dort = true
	p.textes[CleOrigines] = "5:63:8 lune"
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("robot endormi : rien ne doit partir")
	}
}

func TestEnvoieUneExpeditionParEmplacementLibreVersLaPosition16(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 4 {
		t.Fatalf("%d envois, 4 attendus", len(j.envoyes))
	}
	for _, e := range j.envoyes {
		if e.depuis.ID != 11 || e.dest.Position != 16 || e.dest.System != 63 || e.dest.Galaxy != 5 || e.fuel != 20000 || e.heures != 1 {
			t.Fatalf("envoi inattendu : %+v", e)
		}
		// La flotte est exactement celle des cases : rien en plus, rien en moins.
		if e.flotte.LargeCargo != 288 || e.flotte.EspionageProbe != 1 || Total(e.flotte) != 289 {
			t.Fatalf("flotte inattendue : %+v", e.flotte)
		}
	}
	if tache.envoyes != 4 {
		t.Fatalf("compteur : %d", tache.envoyes)
	}
	// Tous les emplacements d'expédition sont pris : prochain passage au retour de la première (90 min) + marge.
	if d := tache.prochaine.Sub(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)); d != 90*time.Minute+30*time.Second {
		t.Fatalf("prochain passage dans %v", d)
	}
}

func TestSlotsLibresEtUneSeuleLuneChoisie(t *testing.T) {
	p, j, dort := base()
	j.etat = Etat{Total: 3, ExpTotal: 5, Utilises: 0}
	p.entiers[CleSlotsLibres] = 1
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 2 {
		t.Fatalf("%d envois : 3 emplacements dont 1 à laisser libre = 2", len(j.envoyes))
	}
}

func TestPlafondDepartRetour(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleMaxParDepart] = 2
	p.textes[CleOrigines] = "5:63:8 lune ; 5:63:8"
	j.navires[planete1.ID] = j.navires[lune1.ID]
	j.etat.ExpTotal = 7
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	e, _ := j.Etat()
	if len(j.envoyes) != 4 || e.ParDepart[lune1.Coord] != 2 || e.ParDepart[planete1.Coord] != 2 {
		t.Fatalf("compteurs distincts attendus, reçu %v", e.ParDepart)
	}
	// Un nouveau passage, même après redémarrage, ne libère aucune place.
	tache, _ = nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 4 {
		t.Fatal("plafond dépassé avant le retour")
	}
	j.envoyes = j.envoyes[1:]
	tache, _ = nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 4 || j.envoyes[3].depuis != lune1 {
		t.Fatalf("une seule place libérée sur la lune, reçu %v", j.envoyes)
	}
}

func TestPlafondDepartRedistribution(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleMaxParDepart] = 2
	p.textes[CleOrigines] = "5:63:8 lune ; 5:64:8 lune"
	j.etat.ParDepart = map[ogame.Coordinate]int{lune1.Coord: 2}
	j.etat.ExpUtilises = 2
	j.etat.Retours = []time.Duration{time.Minute, time.Hour}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 2 || j.envoyes[0].depuis != lune2 || j.envoyes[1].depuis != lune2 {
		t.Fatalf("deux départs de la seconde lune attendus, reçu %v", j.envoyes)
	}
}

func TestPlafondDepartPendantPause(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleMaxParDepart] = 2
	tache, _ := nouvelle(p, j, dort)
	tache.pause = func(time.Duration) {
		j.etat.ParDepart = map[ogame.Coordinate]int{lune1.Coord: 1}
		j.etat.ExpUtilises = 1
		j.etat.Retours = []time.Duration{time.Hour}
	}
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatal("départ manuel pendant la pause ignoré")
	}
}

func TestRepartitionEntreDeuxDeparts(t *testing.T) {
	p, j, dort := base()
	p.textes[CleOrigines] = "5:63:8 lune ; 5:64:8 lune"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	par := map[ogame.CelestialID]int{}
	for _, e := range j.envoyes {
		par[e.depuis.ID]++
		if e.dest.System != e.depuis.Coord.System {
			t.Fatalf("sans répartition, le système visé est celui du départ : %+v", e)
		}
	}
	if par[11] != 2 || par[12] != 2 {
		t.Fatalf("répartition %v", par)
	}
}

func TestRepartirEntreSystemes(t *testing.T) {
	p, j, dort := base()
	p.bools[CleRepartir] = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	vus := map[int64]bool{}
	for _, e := range j.envoyes {
		if e.dest.System < 61 || e.dest.System > 65 || vus[e.dest.System] || e.dest.Position != 16 {
			t.Fatalf("destination %+v", e.dest)
		}
		vus[e.dest.System] = true
	}
	if len(j.envoyes) != 4 {
		t.Fatalf("%d envois", len(j.envoyes))
	}
}

func TestDepartPasAVousEstIgnore(t *testing.T) {
	p, j, dort := base()
	p.textes[CleOrigines] = "9:9:9 lune"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("départ inconnu : rien ne doit partir")
	}
	// La planète et la lune de mêmes coordonnées ne se confondent pas.
	p.textes[CleOrigines] = "5:63:8"
	tache.prochaine = time.Time{}
	tache.Controler()
	for _, e := range j.envoyes {
		if e.depuis.ID != 1 {
			t.Fatalf("la planète est choisie, pas la lune : %+v", e)
		}
	}
}

// Pas assez de vaisseaux pour toutes les expéditions : seules celles qu'on peut équiper partent,
// chacune avec la flotte demandée.
func TestSeulesLesExpeditionsEquipeesPartent(t *testing.T) {
	p, j, dort := base()
	j.navires[11] = ships(int64(ogame.LargeCargoID), 700, int64(ogame.EspionageProbeID), 100)
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 2 {
		t.Fatalf("%d envois, 2 attendus (700 grands transporteurs, 288 par expédition)", len(j.envoyes))
	}
	for _, e := range j.envoyes {
		if e.flotte.LargeCargo != 288 || e.flotte.EspionageProbe != 1 {
			t.Fatalf("flotte inattendue : %+v", e.flotte)
		}
	}
}

// Une case vide ou à 0 n'envoie pas ce vaisseau, et un vaisseau en trop sur la planète n'est pas ajouté.
func TestCaseVideNEnvoiePasLeVaisseau(t *testing.T) {
	p, j, dort := base()
	p.textes[CleVaisseau(ogame.EspionageProbeID)] = ""
	p.textes[CleVaisseau(ogame.LightFighterID)] = "0"
	j.navires[11] = ships(int64(ogame.LargeCargoID), 1000, int64(ogame.EspionageProbeID), 50, int64(ogame.LightFighterID), 50, int64(ogame.ReaperID), 50)
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 3 {
		t.Fatalf("%d envois, 3 attendus", len(j.envoyes))
	}
	for _, e := range j.envoyes {
		if e.flotte.LargeCargo != 288 || Total(e.flotte) != 288 {
			t.Fatalf("flotte inattendue : %+v", e.flotte)
		}
	}
}

func TestRefusDuJeuArreteLeDepart(t *testing.T) {
	p, j, dort := base()
	j.refus = errors.New("pas assez de deutérium")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 || tache.envoyes != 0 {
		t.Fatal("refus : rien n'est compté")
	}
	if tache.prochaine.IsZero() || !tache.prochaine.After(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatal("un prochain contrôle doit être prévu")
	}
	// Tous les emplacements pris entre-temps : on s'arrête sans bruit.
	j.refus = ogame.ErrAllSlotsInUse
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("rien ne doit partir")
	}
}

func TestPasAssezDeVaisseauxNeFaitRienPartir(t *testing.T) {
	p, j, dort := base()
	j.navires[11] = ships()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("sans vaisseau, rien ne part")
	}
	// Des emplacements restent libres : nouveau contrôle dans quelques minutes (4 à 6).
	d := tache.prochaine.Sub(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	if d < 4*time.Minute || d > 6*time.Minute {
		t.Fatalf("prochain passage dans %v", d)
	}
}

func TestSansAstrophysique(t *testing.T) {
	p, j, dort := base()
	j.etat.ExpTotal = 0
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("aucun emplacement d'expédition")
	}
}

func TestAttendreToutesLesExpeditions(t *testing.T) {
	p, j, dort := base()
	p.bools[CleToutes] = true
	j.etat = Etat{Total: 10, ExpTotal: 4, ExpUtilises: 1, Utilises: 1, Retours: []time.Duration{20 * time.Minute}}
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("une expédition est encore en vol : on attend les autres")
	}
	if d := tache.prochaine.Sub(*now); d < 20*time.Minute+30*time.Second {
		t.Fatalf("prochain passage trop tôt : %v", d)
	}
	// Plus aucune en vol : toutes partent.
	j.etat = Etat{Total: 10, ExpTotal: 4}
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envoyes) != 4 {
		t.Fatalf("%d envois", len(j.envoyes))
	}
}

func TestAttendreLaMajorite(t *testing.T) {
	p, j, dort := base()
	p.bools[CleMajorite] = true
	j.etat = Etat{Total: 10, ExpTotal: 4, ExpUtilises: 3, Utilises: 3, Retours: []time.Duration{20 * time.Minute, 30 * time.Minute, 40 * time.Minute}}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("la majorité est encore en vol : rien ne part")
	}
	j.etat = Etat{Total: 10, ExpTotal: 4, ExpUtilises: 1, Utilises: 1, Retours: []time.Duration{20 * time.Minute}}
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envoyes) != 3 {
		t.Fatalf("%d envois, 3 attendus", len(j.envoyes))
	}
}

func TestExtinctionRemetLaMemoireAZero(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	j.navires[11] = ships()
	tache.Controler()
	if len(tache.derniereErr) == 0 {
		t.Fatal("un message d'erreur devait être retenu")
	}
	p.actif = false
	tache.Controler()
	if len(tache.derniereErr) != 0 || !tache.prochaine.IsZero() {
		t.Fatal("mémoire non remise à zéro")
	}
}

// Les clés lues par la tâche doivent exister dans le catalogue de l'onglet Réglage.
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
		cles := Cles()
		for _, k := range cles {
			if !have[k] {
				t.Errorf("clé %q absente du catalogue", k)
			}
		}
		if len(have) != len(cles) {
			t.Errorf("%d champs au catalogue, %d attendus", len(have), len(cles))
		}
		if r.Actif(Section) || r.Texte(Section, CleOrigines) != "" {
			t.Error("active par défaut ou avec un départ par défaut")
		}
		// Par défaut : planning éteint, et la grille couvre toute la semaine (aucune limite).
		sem, err := semaine.Lire(r.Texte(Section, CleSemaine))
		if err != nil || r.Booleen(Section, ClePlanning) {
			t.Errorf("planning par défaut : %v (interrupteur %v)", err, r.Booleen(Section, ClePlanning))
		}
		for m := 0; m < 7*1440; m += 15 {
			if !sem.Contient(time.Date(2026, 11, 30, 0, m, 0, 0, time.UTC)) {
				t.Fatalf("grille par défaut : minute %d de la semaine non couverte", m)
			}
		}
		// Les valeurs par défaut doivent être comprises par la tâche.
		tache := New(r, func() Jeu { return nil }, nil)
		reg, err := tache.lire()
		if err != nil || Total(reg.flotte) != 0 || len(reg.origines) != 0 {
			t.Errorf("valeurs par défaut : %+v %v", reg, err)
		}
		return
	}
	t.Fatal("section absente du catalogue")
}

// Planning des expéditions : mardi 1er décembre 2026, 10 h 00 (heure du serveur = heure locale du test).
const semaineMardi8a12 = `{"mar":[{"start":"08:00","end":"12:00"}]}`

func planningBase() (*param, *jeuFaux, *bool) {
	p, j, dort := base()
	j.heure = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	p.bools[ClePlanning] = true
	p.textes[CleSemaine] = semaineMardi8a12
	return p, j, dort
}

func TestPlanningEteintPasDeLimite(t *testing.T) {
	p, j, dort := planningBase()
	p.bools[ClePlanning] = false
	p.textes[CleSemaine] = `{}` // grille vide : sans effet quand l'interrupteur est éteint
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) == 0 {
		t.Fatal("planning éteint : les expéditions doivent partir")
	}
	if j.lectures != 0 {
		t.Fatal("planning éteint : l'heure du serveur ne doit pas être lue")
	}
}

func TestPlanningDansLaPlageEnvoie(t *testing.T) {
	p, j, dort := planningBase()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) == 0 {
		t.Fatal("dans la plage (10 h, plage 8-12 h) : les expéditions doivent partir")
	}
}

func TestPlanningHorsPlageNEnvoieRien(t *testing.T) {
	p, j, dort := planningBase()
	j.heure = time.Date(2026, 12, 1, 14, 30, 0, 0, time.UTC) // mardi 14 h 30, après la plage
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("hors plage : rien ne doit partir")
	}
	if got := tache.message; got != "Hors du planning des expéditions : reprise mardi à 08:00 (heure du serveur)." {
		t.Fatalf("message inattendu : %q", got)
	}
}

func TestPlanningHorsPlageSemaineVide(t *testing.T) {
	p, j, dort := planningBase()
	p.textes[CleSemaine] = ``
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("aucune plage : rien ne doit partir")
	}
	if tache.message != "Hors du planning des expéditions : aucune plage n'est réglée dans la semaine." {
		t.Fatalf("message inattendu : %q", tache.message)
	}
}

func TestPlanningHeureIllisibleNEnvoieRien(t *testing.T) {
	p, j, dort := planningBase()
	j.errHeure = errors.New("page indisponible")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("heure du serveur illisible : rien ne doit partir")
	}
}

func TestPlanningInvalideEstRefuse(t *testing.T) {
	p, j, dort := planningBase()
	p.textes[CleSemaine] = `pas du json`
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatal("planning illisible : rien ne doit partir")
	}
}

// L'heure du serveur n'est relue qu'à l'expiration du délai de resynchronisation, et suit le temps local.
func TestPlanningHeureServeurSynchronisee(t *testing.T) {
	p, j, dort := planningBase()
	j.heure = time.Date(2026, 12, 1, 11, 59, 0, 0, time.UTC) // une minute avant la fin de la plage
	p.entiers[CleTourMin], p.entiers[CleTourMax] = 1, 1
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) == 0 {
		t.Fatal("11 h 59 : dans la plage")
	}
	nb := len(j.envoyes)
	*now = now.Add(5 * time.Minute) // 12 h 04 côté serveur, sans nouvelle lecture
	tache.prochaine = time.Time{}
	tache.Controler()
	if j.lectures != 1 {
		t.Fatalf("l'heure du serveur devait être lue une seule fois, %d lectures", j.lectures)
	}
	if len(j.envoyes) != nb {
		t.Fatal("12 h 04 : hors plage, rien de plus ne doit partir")
	}
}

func TestSuiviTableauExpeditions(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	cours, date := tache.Suivi.Lire()
	if cours || date.IsZero() || !date.Equal(tache.prochaine) {
		t.Fatal(cours, date)
	}
	// Relire le tableau ne déclenche aucun nouveau départ.
	tache.Suivi.Lire()
	if len(j.envoyes) != 4 {
		t.Fatal(len(j.envoyes))
	}
	p.actif = false
	tache.Controler()
	if actif, date := tache.Suivi.Lire(); actif || !date.IsZero() {
		t.Fatal("une expédition désactivée reste annoncée", date)
	}
}

func TestSlotsExpeditions(t *testing.T) {
	p, j, dort := base()
	p.entiers[Section] = 2
	j.etat = Etat{Total: 10, Utilises: 1, ExpTotal: 6, ExpUtilises: 1}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatal(j.envoyes)
	}
}

func TestPlafondDepartPageFlottes(t *testing.T) {
	page, err := os.ReadFile("../../samples/v7.2/en/fleets_expeditions.html")
	if err != nil {
		t.Fatal(err)
	}
	ex := v6.NewExtractor()
	ex.SetLocation(time.FixedZone("OGT", 3600))
	flottes, err := ex.ExtractFleets(page)
	if err != nil {
		t.Fatal(err)
	}
	origine := ogame.NewCoordinate(1, 432, 6, ogame.PlanetType)
	flottes = append(flottes, ogame.Fleet{Origin: origine, Mission: ogame.Transport})
	e := etatFlottes(flottes, ogame.Slots{ExpInUse: 5})
	if e.ParDepart[origine] != 5 || len(e.Retours) != 5 {
		t.Fatalf("cinq expéditions, retours inclus, transport exclu, reçu %+v", e)
	}
}

func TestPlafondDepartReglage(t *testing.T) {
	dir := t.TempDir()
	r := reglage.New(dir)
	if r.Entier(Section, CleMaxParDepart) != 0 {
		t.Fatal("plafond actif par défaut")
	}
	for _, n := range []float64{-1, 1.5} {
		if r.Enregistrer(reglage.Valeurs{Section: {CleMaxParDepart: n}}) == nil {
			t.Fatalf("valeur invalide acceptée %v", n)
		}
	}
	if err := r.Enregistrer(reglage.Valeurs{Section: {CleMaxParDepart: float64(2)}}); err != nil {
		t.Fatal(err)
	}
	r = reglage.New(dir)
	if _, err := r.Charger(); err != nil || r.Entier(Section, CleMaxParDepart) != 2 {
		t.Fatalf("plafond non conservé, erreur %v", err)
	}
}
