package ferraillage

import (
	"errors"
	"strings"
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
	return &param{actif: true, entiers: map[string]int{CleIntervalleMin: 30, CleIntervalleMax: 30}, booleens: map[string]bool{},
		textes: map[string]string{CleParPlanete: `{"1:1:1":{"203":"100","210":"0"}}`}}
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
		"sans planète": func(p *param) (func() bool, *param) { p.textes[CleParPlanete] = ""; return nil, p },
		"sans nombre": func(p *param) (func() bool, *param) {
			p.textes[CleParPlanete] = `{"1:1:1":{"203":"","210":""}}`
			return nil, p
		},
		"sommeil": func(p *param) (func() bool, *param) { return func() bool { return true }, p },
		"nombre invalide": func(p *param) (func() bool, *param) {
			p.textes[CleParPlanete] = `{"1:1:1":{"203":"beaucoup"}}`
			return nil, p
		},
		"planète invalide": func(p *param) (func() bool, *param) { p.textes[CleParPlanete] = `{"1:1":{"203":"1"}}`; return nil, p },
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
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"100"},"1:2:2":{"203":"100"},"1:3:3":{"203":"100"},"1:4:4":{"203":"100"},"1:5:5":{"203":"100"}}`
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
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"100","210":"0"},"1:2:2":{"203":"100","210":"0"}}`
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
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"50","210":"0"},"1:2:2":{"203":"100","210":"0"}}`
	tache.Controler()
	if tache.suspendu != "" || len(jeu.faits) < 2 {
		t.Errorf("pas de reprise : %q, %d ferraillages", tache.suspendu, len(jeu.faits))
	}
}

func TestChaquePlaneteAvecSesPropresCases(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"100"},"1:2:2":{"203":"800","210":"10"}}`
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 2 {
		t.Fatalf("%d ferraillages", len(jeu.faits))
	}
	for _, f := range jeu.faits {
		switch f.sur.ID {
		case 1:
			if f.plan[203] != 400 || len(f.plan) != 1 {
				t.Errorf("planète 1 : %v", f.plan)
			}
		case 2:
			if f.plan[203] != 100 || f.plan[210] != 60 || len(f.plan) != 2 {
				t.Errorf("planète 2 : %v", f.plan)
			}
		}
	}
}

func TestModeToutesLesPlanetesMemesCasesPartout(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.booleens[CleToutes] = true
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"0"}}` // ignoré dans ce mode
	p.textes["garder_203"] = "200"
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 2 {
		t.Fatalf("%d ferraillages", len(jeu.faits))
	}
	for _, f := range jeu.faits {
		if len(f.plan) != 1 {
			t.Errorf("%v", f.plan)
		}
		if f.sur.ID == 1 && f.plan[203] != 300 || f.sur.ID == 2 && f.plan[203] != 700 {
			t.Errorf("planète %d : %v", f.sur.ID, f.plan)
		}
	}
	if jeu.vaisseaux[1][218] != 2 || jeu.vaisseaux[1][210] != 40 {
		t.Error("un type sans nombre à garder a été touché")
	}
}

func TestModeToutesLesPlanetesSansCasesNeFaitRien(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.booleens[CleToutes] = true // cases communes toutes vides ; le réglage par planète ne compte pas
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.faits) != 0 || jeu.lectures != 0 {
		t.Error("le jeu a été touché")
	}
}

func TestPlaneteInconnueIgnoree(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.textes[CleParPlanete] = `{"9:9:9":{"203":"1"}}`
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

// GRAZI-125 : une planète qui a déjà moins que le nombre à garder pour un type que le robot n'a pas
// touché (ici 218 : 2 présents pour 5 à garder) ne doit pas suspendre la tâche ni les autres planètes.
func TestPasDeSuspensionPourUnTypeNonFerraille(t *testing.T) {
	jeu := nouveauJeu()
	p := reglages()
	p.textes[CleParPlanete] = `{"1:1:1":{"203":"100","218":"5"},"1:2:2":{"203":"100"}}`
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if tache.suspendu != "" {
		t.Fatalf("suspension à tort : %q", tache.suspendu)
	}
	if len(jeu.faits) != 2 {
		t.Errorf("%d ferraillages au lieu de 2", len(jeu.faits))
	}
	if _, ok := jeu.faits[0].plan[218]; ok {
		t.Error("le type 218 ne devait pas être ferraillé")
	}
}

func TestAvantSommeilRespecteProtectionsEtAvancePassage(t *testing.T) {
	p, j := reglages(), nouveauJeu()
	pause := false
	tache, _ := nouvelle(p, j, func() bool { return pause })
	tache.Controler()
	j.vaisseaux[1][203] = 125
	tache.Controler()
	p.actif = false
	tache.AvantSommeil()
	p.actif, pause = true, true
	tache.AvantSommeil()
	if j.lectures != 1 {
		t.Fatal("contrôle anticipé, désactivé ou en pause")
	}
	pause = false
	tache.Controler()
	j.vaisseaux[1][203] = 150
	tache.AvantSommeil()
	if j.lectures != 3 || j.vaisseaux[1][203] != 100 || j.vaisseaux[2][203] != 900 {
		t.Fatalf("passage avant échéance : %d lectures, stocks %v", j.lectures, j.vaisseaux)
	}
	tache.suspendre("test")
	tache.AvantSommeil()
	if j.lectures != 3 {
		t.Fatal("suspension ignorée")
	}
}

func TestAvantSommeilAvecControleSimultane(t *testing.T) {
	j := nouveauJeu()
	tache, _ := nouvelle(reglages(), j, nil)
	depart := make(chan struct{})
	fin := make(chan struct{})
	for _, passage := range []func(){tache.Controler, tache.AvantSommeil} {
		go func() {
			<-depart
			passage()
			fin <- struct{}{}
		}()
	}
	close(depart)
	<-fin
	<-fin
	if len(j.faits) != 1 || j.vaisseaux[1][203] != 100 {
		t.Fatalf("ferraillage simultané : %d actions, stocks %v", len(j.faits), j.vaisseaux)
	}
}
