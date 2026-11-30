package decouverte

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

type param struct {
	actif   bool
	entiers map[string]int
	origine string
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Entier(_, cle string) int {
	return p.entiers[cle]
}
func (p *param) Texte(_, cle string) string {
	if cle == CleOrigine {
		return p.origine
	}
	return ""
}

// jeuFaux : aucune requête réelle ; compte les envois demandés.
type jeuFaux struct {
	planetes   []Cible
	systemes   int64
	etat       Etat
	positions  map[int64][]int64 // système -> positions où l'envoi est possible
	refus      map[[3]int64]bool
	envoyes    []ogame.Coordinate
	lectures   []int64
	errEtat    error
	errLecture error
}

func (j *jeuFaux) Planetes() ([]Cible, error) { return j.planetes, nil }
func (j *jeuFaux) Systemes() (int64, bool)    { return j.systemes, false }
func (j *jeuFaux) Etat() (Etat, error) {
	e := j.etat
	e.Utilises += int64(len(j.envoyes))
	for range j.envoyes {
		e.Retours = append(e.Retours, 40*time.Minute)
	}
	return e, j.errEtat
}
func (j *jeuFaux) Positions(c Cible, s int64) ([]ogame.Coordinate, error) {
	j.lectures = append(j.lectures, s)
	if j.errLecture != nil {
		return nil, j.errLecture
	}
	out := []ogame.Coordinate{}
	for _, p := range j.positions[s] {
		out = append(out, ogame.Coordinate{Galaxy: c.Coord.Galaxy, System: s, Position: p, Type: ogame.PlanetType})
	}
	return out, nil
}
func (j *jeuFaux) Envoyer(_ Cible, d ogame.Coordinate) error {
	if j.refus[[3]int64{d.Galaxy, d.System, d.Position}] {
		return errors.New("refusé")
	}
	j.envoyes = append(j.envoyes, d)
	return nil
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return t, &now
}

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true, origine: "2:10:5", entiers: map[string]int{
		CleMaxSlots: 3, CleSlotsLibres: 1, CleMaxEchecs: 5, CleIntervalleMin: 30, CleIntervalleMax: 30}}
	j := &jeuFaux{
		planetes:  []Cible{{ID: 7, Coord: ogame.Coordinate{Galaxy: 2, System: 10, Position: 5, Type: ogame.PlanetType}}},
		systemes:  20,
		etat:      Etat{Utilises: 1, Total: 10},
		positions: map[int64][]int64{10: {1, 2, 3, 4}, 11: {6, 7}, 9: {8}},
		refus:     map[[3]int64]bool{},
	}
	dort := false
	return p, j, &dort
}

func TestParserOrigine(t *testing.T) {
	c, ok, err := ParserOrigine(" [2:179:3] ")
	if err != nil || !ok || c.Galaxy != 2 || c.System != 179 || c.Position != 3 || c.Type != ogame.PlanetType {
		t.Fatalf("lecture : %+v %v %v", c, ok, err)
	}
	if _, ok, err := ParserOrigine("  "); ok || err != nil {
		t.Errorf("vide : ok=%v err=%v", ok, err)
	}
	for _, mauvais := range []string{"2:179", "a:b:c", "2:0:3", "1:2:3:4"} {
		if _, _, err := ParserOrigine(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

func TestOrdreSystemes(t *testing.T) {
	got := OrdreSystemes(3, 6, false)
	want := []int64{3, 2, 4, 1, 5, 6}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sans donut : %v", got)
		}
	}
	got = OrdreSystemes(1, 6, true) // circulaire : 6 est voisin de 1
	if got[0] != 1 || got[1] != 2 || got[2] != 6 {
		t.Fatalf("avec donut : %v", got)
	}
}

func TestEteinteOuSansPlaneteDeDepartNEnvoieRien(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	p.actif = false
	tache.Controler()
	p.actif, p.origine = true, ""
	tache.Controler()
	p.origine = "2:10"
	tache.Controler()
	p.origine = "2:99:9" // pas une de nos planètes
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("envois=%v lectures=%v", j.envoyes, j.lectures)
	}
}

func TestSommeilEtJeuDeconnecteNEnvoientRien(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	*dort = true
	tache.Controler()
	*dort = false
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("envois=%v lectures=%v", j.envoyes, j.lectures)
	}
}

func TestEnvoieAuPlusMaxSlotsDuPlusProcheAuPlusLointain(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 3 {
		t.Fatalf("attendu 3 envois, obtenu %v", j.envoyes)
	}
	for i, pos := range []int64{1, 2, 3} {
		if d := j.envoyes[i]; d.System != 10 || d.Position != pos || d.Galaxy != 2 {
			t.Errorf("envoi %d : %+v", i, d)
		}
	}
	// Emplacements : 3 découvertes en vol = maximum réglé, donc attente jusqu'au retour (40 min + marge).
	if want := tache.prochaine.Sub(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)); want != 40*time.Minute+margeRetour {
		t.Errorf("prochain passage dans %v", want)
	}
}

func TestLaisseLesEmplacementsLibres(t *testing.T) {
	p, j, dort := base()
	j.etat = Etat{Utilises: 7, Total: 10} // 3 libres, 1 à garder : 2 envois possibles
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 2 {
		t.Fatalf("attendu 2 envois, obtenu %v", j.envoyes)
	}
}

func TestDecouvertesDejaEnVolCompteesDansLeMaximum(t *testing.T) {
	p, j, dort := base()
	j.etat = Etat{Utilises: 3, Total: 10, Retours: []time.Duration{2 * time.Hour, 10 * time.Minute, time.Hour}}
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : envois=%v lectures=%v", j.envoyes, j.lectures)
	}
	if d := tache.prochaine.Sub(*now); d != 10*time.Minute+margeRetour {
		t.Errorf("attente %v", d)
	}
}

func TestAucunEmplacementLibre(t *testing.T) {
	p, j, dort := base()
	j.etat = Etat{Utilises: 9, Total: 10} // 1 libre = celui à garder
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("envois=%v lectures=%v", j.envoyes, j.lectures)
	}
}

func TestPasDeNouveauPassageAvantLeDelai(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleMaxSlots] = 1
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	tache.Controler()
	if len(j.envoyes) != 1 {
		t.Fatalf("envois=%v", j.envoyes)
	}
	*now = now.Add(24 * time.Hour)
	p.entiers[CleMaxSlots] = 2
	j.envoyes = nil
	j.etat = Etat{Utilises: 1, Total: 10}
	tache.Controler()
	// La position 1 du système 10 a déjà reçu un vaisseau : on ne la revise pas avant 7 jours.
	if len(j.envoyes) != 2 || j.envoyes[0].Position != 2 {
		t.Fatalf("envois=%v", j.envoyes)
	}
}

func TestPositionRefuseeEstComptee(t *testing.T) {
	p, j, dort := base()
	j.refus[[3]int64{2, 10, 1}] = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 3 || j.envoyes[0].Position != 2 {
		t.Fatalf("envois=%v", j.envoyes)
	}
	if _, ok := tache.interdites[[3]int64{2, 10, 1}]; !ok {
		t.Error("position refusée non mise de côté")
	}
}

func TestArretApresTropDEchecs(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleMaxEchecs] = 2
	for _, pos := range []int64{1, 2, 3, 4} {
		j.refus[[3]int64{2, 10, pos}] = true
	}
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("envois=%v", j.envoyes)
	}
	if d := tache.prochaine.Sub(*now); d != 30*time.Minute {
		t.Errorf("attente %v", d)
	}
	if tache.message == "" {
		t.Error("pas de message")
	}
}

func TestSystemeSansPositionEstSauteEtLeParcoursContinue(t *testing.T) {
	p, j, dort := base()
	j.positions = map[int64][]int64{10: nil, 9: nil, 11: {4}}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 1 || j.envoyes[0].System != 11 {
		t.Fatalf("envois=%v lectures=%v", j.envoyes, j.lectures)
	}
	if _, ok := tache.systemeVide[10]; !ok {
		t.Error("système vide non noté")
	}
}

func TestBudgetDeSystemesParPassage(t *testing.T) {
	p, j, dort := base()
	j.positions = map[int64][]int64{} // rien de libre nulle part
	j.systemes = 100
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.lectures) != budgetSysteme {
		t.Fatalf("%d systèmes lus, attendu %d", len(j.lectures), budgetSysteme)
	}
	if d := tache.prochaine.Sub(*now); d != attenteSuite {
		t.Errorf("la suite du parcours doit venir vite : %v", d)
	}
	// Au passage suivant, on reprend plus loin sans relire les systèmes vides.
	*now = now.Add(attenteSuite)
	j.lectures = nil
	tache.Controler()
	for _, s := range j.lectures {
		if _, vu := tache.systemeVide[s]; !vu {
			t.Errorf("système %d non noté", s)
		}
	}
	if len(j.lectures) != budgetSysteme {
		t.Errorf("%d systèmes lus au 2e passage", len(j.lectures))
	}
	seen := map[int64]bool{}
	for _, s := range j.lectures {
		seen[s] = true
	}
	if seen[10] {
		t.Error("le système 10 a été relu")
	}
}

func TestGalaxieEpuiseePatienteJusquAuProchainControle(t *testing.T) {
	p, j, dort := base()
	j.positions = map[int64][]int64{}
	j.systemes = 5
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if d := tache.prochaine.Sub(*now); d != 30*time.Minute {
		t.Errorf("attente %v", d)
	}
}

func TestErreursDeLectureNEnvoientRien(t *testing.T) {
	p, j, dort := base()
	j.errLecture = errors.New("panne")
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.envoyes) != 0 || tache.prochaine.Sub(*now) != attenteErr {
		t.Fatalf("envois=%v attente=%v", j.envoyes, tache.prochaine.Sub(*now))
	}
	j.errLecture, j.errEtat = nil, errors.New("panne")
	*now = now.Add(time.Hour)
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("envois=%v", j.envoyes)
	}
}

func TestExtinctionOubliLesPositionsMemorisees(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	p.actif = false
	tache.Controler()
	if len(tache.interdites) != 0 || len(tache.systemeVide) != 0 {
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
		for _, k := range []string{CleOrigine, CleMaxSlots, CleMaxEchecs, CleSlotsLibres, CleIntervalleMin, CleIntervalleMax} {
			if !have[k] {
				t.Errorf("clé %q absente du catalogue", k)
			}
		}
		if len(have) != 6 {
			t.Errorf("%d champs au catalogue, 6 attendus", len(have))
		}
		if r.Actif(Section) {
			t.Error("active par défaut")
		}
		return
	}
	t.Fatal("section absente du catalogue")
}
