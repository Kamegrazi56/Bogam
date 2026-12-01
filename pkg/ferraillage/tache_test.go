package ferraillage

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif   bool
	entiers map[string]int
	textes  map[string]string
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }

type ferraillage struct {
	sur  Planete
	plan map[ogame.ID]int64
}

// jeuFaux : aucune requête réelle ; applique le plan sur ses quantités et compte les actions.
type jeuFaux struct {
	planetes    []Planete
	vaisseaux   map[ogame.CelestialID]map[ogame.ID]int64
	refuser     bool
	prendreTrop bool // le jeu ferraille un vaisseau de plus que prévu
	faits       []ferraillage
	lectures    int
}

func (j *jeuFaux) Planetes() ([]Planete, error) { return append([]Planete{}, j.planetes...), nil }
func (j *jeuFaux) Vaisseaux(p Planete) (map[ogame.ID]int64, error) {
	j.lectures++
	out := map[ogame.ID]int64{}
	for k, v := range j.vaisseaux[p.ID] {
		out[k] = v
	}
	return out, nil
}
func (j *jeuFaux) Ferrailler(p Planete, plan map[ogame.ID]int64) (map[ogame.ID]int64, error) {
	if j.refuser {
		return nil, errors.New("refusé")
	}
	j.faits = append(j.faits, ferraillage{p, plan})
	for id, n := range plan {
		if j.prendreTrop && id == 203 {
			n++
		}
		j.vaisseaux[p.ID][id] -= n
	}
	out := map[ogame.ID]int64{}
	for k, v := range j.vaisseaux[p.ID] {
		out[k] = v
	}
	return out, nil
}

func pl(id int64, g, s, p int64) Planete {
	return Planete{ID: ogame.CelestialID(id), Coord: ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}}
}

func nouvelle(p *param, jeu *jeuFaux, dort func() bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu {
		if jeu == nil {
			return nil
		}
		return jeu
	}, dort)
	t.local = func() time.Time { return now }
	t.pause = func(time.Duration) {}
	return t, &now
}

func reglages() *param {
	return &param{actif: true, entiers: map[string]int{CleIntervalleMin: 30, CleIntervalleMax: 30},
		textes: map[string]string{ClePlanetes: "1:1:1", "garder_203": "100", "garder_210": "0"}}
}

func nouveauJeu() *jeuFaux {
	return &jeuFaux{
		planetes: []Planete{pl(1, 1, 1, 1), pl(2, 1, 2, 2)},
		vaisseaux: map[ogame.CelestialID]map[ogame.ID]int64{
			1: {203: 500, 210: 40, 218: 2},
			2: {203: 900, 210: 70},
		},
	}
}

func TestFerrailleSeulementLePlanetesChoisiesEtLesTypesReglés(t *testing.T) {
	jeu := nouveauJeu()
	tache, _ := nouvelle(reglages(), jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 1 {
		t.Fatalf("%d ferraillages", len(jeu.faits))
	}
	f := jeu.faits[0]
	if f.sur.ID != 1 || f.plan[203] != 400 || f.plan[210] != 40 || len(f.plan) != 2 {
		t.Errorf("%+v", f)
	}
	if jeu.vaisseaux[1][218] != 2 {
		t.Error("un type sans nombre à garder a été touché")
	}
	if jeu.vaisseaux[2][203] != 900 || jeu.lectures != 1 {
		t.Error("une planète non choisie a été visitée")
	}
}

func TestSecondPassageNeFerrailleRienDeNouveau(t *testing.T) {
	jeu := nouveauJeu()
	tache, now := nouvelle(reglages(), jeu, nil)
	tache.Controler()
	*now = now.Add(31 * time.Minute)
	tache.Controler()
	if len(jeu.faits) != 1 {
		t.Errorf("%d ferraillages", len(jeu.faits))
	}
	if jeu.lectures != 2 {
		t.Errorf("%d lectures", jeu.lectures)
	}
}

func TestAttendLIntervalleEntreDeuxPassages(t *testing.T) {
	jeu := nouveauJeu()
	tache, now := nouvelle(reglages(), jeu, nil)
	tache.Controler()
	*now = now.Add(5 * time.Minute)
	tache.Controler()
	if jeu.lectures != 1 {
		t.Errorf("%d lectures", jeu.lectures)
	}
}

func TestRienSiEteinteSansPlaneteSansNombreOuEnSommeil(t *testing.T) {
	cas := map[string]func(*param) (func() bool, *param){
		"éteinte":      func(p *param) (func() bool, *param) { p.actif = false; return nil, p },
		"sans planète": func(p *param) (func() bool, *param) { p.textes[ClePlanetes] = ""; return nil, p },
		"sans nombre": func(p *param) (func() bool, *param) {
			p.textes["garder_203"], p.textes["garder_210"] = "", ""
			return nil, p
		},
		"sommeil":          func(p *param) (func() bool, *param) { return func() bool { return true }, p },
		"nombre invalide":  func(p *param) (func() bool, *param) { p.textes["garder_203"] = "beaucoup"; return nil, p },
		"planète invalide": func(p *param) (func() bool, *param) { p.textes[ClePlanetes] = "1:1"; return nil, p },
	}
	for nom, f := range cas {
		jeu := nouveauJeu()
		dort, p := f(reglages())
		tache, _ := nouvelle(p, jeu, dort)
		tache.Controler()
		if len(jeu.faits) != 0 || jeu.lectures != 0 {
			t.Errorf("%s : le jeu a été touché", nom)
		}
	}
}

func TestAttendLaConnexionAuJeu(t *testing.T) {
	tache, _ := nouvelle(reglages(), nil, nil)
	tache.Controler()
	if !strings.Contains(tache.message, "connexion") {
		t.Errorf("%q", tache.message)
	}
}

func TestRienAFerrailleQuandOnEstSousLeNombreAGarder(t *testing.T) {
	jeu := nouveauJeu()
	jeu.vaisseaux[1] = map[ogame.ID]int64{203: 100, 210: 0}
	tache, _ := nouvelle(reglages(), jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 0 {
		t.Errorf("%d ferraillages", len(jeu.faits))
	}
}

func TestRefusDuJeuStoppeApresTroisEchecs(t *testing.T) {
	jeu := nouveauJeu()
	jeu.planetes = []Planete{pl(1, 1, 1, 1), pl(2, 1, 2, 2), pl(3, 1, 3, 3), pl(4, 1, 4, 4), pl(5, 1, 5, 5)}
	for i := ogame.CelestialID(3); i <= 5; i++ {
		jeu.vaisseaux[i] = map[ogame.ID]int64{203: 500}
	}
	jeu.refuser = true
	p := reglages()
	p.textes[ClePlanetes] = "1:1:1, 1:2:2, 1:3:3, 1:4:4, 1:5:5"
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if jeu.lectures != 3 {
		t.Errorf("%d lectures au lieu de 3", jeu.lectures)
	}
	if !strings.Contains(tache.message, "Trop d'échecs") {
		t.Errorf("%q", tache.message)
	}
}

func TestSuspensionSiLeJeuPrendTropPuisReprise(t *testing.T) {
	jeu := nouveauJeu()
	jeu.prendreTrop = true
	p := reglages()
	p.textes[ClePlanetes] = "1:1:1, 1:2:2"
	tache, now := nouvelle(p, jeu, nil)
	tache.Controler()
	if tache.suspendu == "" {
		t.Fatal("pas de suspension")
	}
	if len(jeu.faits) != 1 {
		t.Errorf("%d ferraillages : la 2e planète ne devait pas être faite", len(jeu.faits))
	}
	// Même réglages : toujours suspendu, rien de plus.
	jeu.prendreTrop = false
	*now = now.Add(2 * time.Hour)
	tache.Controler()
	if len(jeu.faits) != 1 || !strings.Contains(tache.message, "SUSPENDU") {
		t.Errorf("%d ferraillages, %q", len(jeu.faits), tache.message)
	}
	// Réglages changés : la tâche reprend.
	p.textes["garder_203"] = "50"
	tache.Controler()
	if tache.suspendu != "" || len(jeu.faits) < 2 {
		t.Errorf("pas de reprise : %q, %d ferraillages", tache.suspendu, len(jeu.faits))
	}
}

func TestPlaneteInconnueIgnoree(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.textes[ClePlanetes] = "9:9:9"
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 0 || jeu.lectures != 0 {
		t.Error("une planète inconnue a été visitée")
	}
}

func TestArretPendantLePassage(t *testing.T) {
	jeu := nouveauJeu()
	appels := 0
	tache, _ := nouvelle(reglages(), jeu, func() bool { appels++; return appels > 1 }) // s'endort après le contrôle initial
	tache.Controler()
	if len(jeu.faits) != 0 {
		t.Errorf("%d ferraillages malgré l'arrêt", len(jeu.faits))
	}
}
