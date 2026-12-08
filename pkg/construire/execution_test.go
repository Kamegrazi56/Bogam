package construire

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/labstack/echo/v4"
)

type envoiFait struct {
	de, vers ogame.CelestialID
	n        int64
	charge   ogame.Resources
}

// fauxJeu : un jeu en mémoire. Transporter déplace les ressources immédiatement (l'arrivée est
// simulée par le temps donné à Avancer).
type fauxJeu struct {
	calcFixe
	planetes  []Planete
	etats     map[ogame.CelestialID]EtatPlanete
	attaques  int
	libres    int64
	refusEnv  bool
	envois    []envoiFait
	lancees   []ogame.CelestialID
	enVol     map[ogame.CelestialID]ogame.Resources // arrive quand livrer() est appelé
	erreurLir error
}

func (f *fauxJeu) Planetes() ([]Planete, error) { return f.planetes, nil }
func (f *fauxJeu) Lire(p Planete, d Demande) (EtatPlanete, error) {
	if f.erreurLir != nil {
		return EtatPlanete{}, f.erreurLir
	}
	return f.etats[p.ID], nil
}
func (f *fauxJeu) Stock(p Planete) (ogame.Resources, int64, error) {
	e := f.etats[p.ID]
	return e.Ressources, e.Cargos, nil
}
func (f *fauxJeu) Attaques() (int, error)             { return f.attaques, nil }
func (f *fauxJeu) EmplacementsLibres() (int64, error) { return f.libres, nil }
func (f *fauxJeu) Transporter(de, vers Planete, n int64, ch ogame.Resources) error {
	if f.refusEnv {
		return errors.New("refus")
	}
	e := f.etats[de.ID]
	e.Ressources.Metal -= ch.Metal
	e.Ressources.Crystal -= ch.Crystal
	e.Ressources.Deuterium -= ch.Deuterium + 100*n
	e.Cargos -= n
	f.etats[de.ID] = e
	v := f.enVol[vers.ID]
	v.Metal += ch.Metal
	v.Crystal += ch.Crystal
	v.Deuterium += ch.Deuterium
	f.enVol[vers.ID] = v
	f.envois = append(f.envois, envoiFait{de.ID, vers.ID, n, ch})
	return nil
}
func (f *fauxJeu) livrer() {
	for id, r := range f.enVol {
		e := f.etats[id]
		e.Ressources.Metal += r.Metal
		e.Ressources.Crystal += r.Crystal
		e.Ressources.Deuterium += r.Deuterium
		f.etats[id] = e
	}
	f.enVol = map[ogame.CelestialID]ogame.Resources{}
}
func (f *fauxJeu) Lancer(p Planete, d Demande) error {
	e := f.etats[p.ID]
	e.Ressources.Metal -= e.Cout.Metal
	e.Ressources.Crystal -= e.Cout.Crystal
	e.Ressources.Deuterium -= e.Cout.Deuterium
	e.Occupee = "en construction"
	f.etats[p.ID] = e
	f.lancees = append(f.lancees, p.ID)
	return nil
}

// deuxPlanetes : A paye sur place, B a besoin de 700 de métal et 400 de cristal venant de A.
func deuxPlanetes() *fauxJeu {
	return &fauxJeu{
		planetes: []Planete{pl(1, "A"), pl(2, "B")},
		etats: map[ogame.CelestialID]EtatPlanete{
			1: etat(10, rs(1000, 500, 0), rs(50000, 20000, 10000), 10),
			2: etat(8, rs(800, 400, 0), rs(100, 0, 0), 0),
		},
		libres: 5, enVol: map[ogame.CelestialID]ogame.Resources{},
	}
}

func planConfirme(t *testing.T, f *fauxJeu) Plan {
	t.Helper()
	var lus []Lu
	for _, p := range f.planetes {
		lus = append(lus, Lu{Planete: p, Etat: f.etats[p.ID]})
	}
	p := Planifier(demMine, lus, f, time.Now())
	p.Etape = EtapeEnCours
	return p
}

func TestExecutionComplete(t *testing.T) {
	f := deuxPlanetes()
	p := planConfirme(t, f)
	t0 := time.Now()
	// Tour 1 : B (la moins chère, première du plan) : envoi depuis A.
	Avancer(f, &p, t0, false)
	if len(f.envois) != 1 || f.envois[0].vers != 2 || f.envois[0].charge != rs(700, 400, 0) {
		t.Fatalf("envois : %+v", f.envois)
	}
	if b := cible(t, p, "B"); b.Etat != CibleEnRoute {
		t.Fatalf("B : %+v", b)
	}
	// Tour 2 : A est payée sur place, lancée tout de suite ; B attend l'arrivée.
	Avancer(f, &p, t0.Add(time.Minute), false)
	if len(f.lancees) != 1 || f.lancees[0] != 1 {
		t.Fatalf("lancées : %v", f.lancees)
	}
	if cible(t, p, "B").Etat != CibleEnRoute {
		t.Fatal("B ne doit pas être lancée avant l'arrivée")
	}
	// Arrivée : B est lancée, le plan est fini.
	f.livrer()
	Avancer(f, &p, t0.Add(time.Hour+time.Minute), false)
	if len(f.lancees) != 2 || cible(t, p, "B").Etat != CibleLancee || p.Etape != EtapeFini {
		t.Fatalf("après l'arrivée : %v %+v %s", f.lancees, cible(t, p, "B"), p.Etape)
	}
}

func TestExecutionRefusSansEnvoi(t *testing.T) {
	cas := []struct {
		nom    string
		regler func(f *fauxJeu)
		repos  bool
		attend string
	}{
		{"attaque", func(f *fauxJeu) { f.attaques = 1 }, false, "hostile"},
		{"pause ou sommeil", func(f *fauxJeu) {}, true, "pause"},
		{"cargos absents", func(f *fauxJeu) { e := f.etats[1]; e.Cargos = 1; f.etats[1] = e }, false, ""},
		{"emplacements", func(f *fauxJeu) { f.libres = 0 }, false, ""},
	}
	for _, c := range cas {
		f := deuxPlanetes()
		p := planConfirme(t, f)
		c.regler(f)
		Avancer(f, &p, time.Now(), c.repos)
		if len(f.envois) != 0 || len(f.lancees) != 0 {
			t.Errorf("%s : rien ne doit partir (%v, %v)", c.nom, f.envois, f.lancees)
		}
		if c.attend != "" && !strings.Contains(p.Message, c.attend) {
			t.Errorf("%s : message %q", c.nom, p.Message)
		}
		if b := cible(t, p, "B"); c.attend == "" && (b.Etat != CiblePrevue || !strings.Contains(b.Message, "attend")) {
			t.Errorf("%s : B doit attendre : %+v", c.nom, b)
		}
	}
}

func TestExecutionEcarteeAvantEnvoi(t *testing.T) {
	cas := []struct {
		nom    string
		regler func(f *fauxJeu)
		attend string
	}{
		{"file occupée", func(f *fauxJeu) { e := f.etats[2]; e.Occupee = "Usine"; f.etats[2] = e }, "file occupée"},
		{"plus de champ", func(f *fauxJeu) { e := f.etats[2]; e.ChampsLibres = 0; f.etats[2] = e }, "champ"},
		{"prix relu plus cher", func(f *fauxJeu) { e := f.etats[2]; e.Cout = rs(5000, 400, 0); f.etats[2] = e }, "prix relu"},
		{"donneur vidé", func(f *fauxJeu) { e := f.etats[1]; e.Ressources = rs(0, 0, 0); f.etats[1] = e }, "plus assez"},
		{"niveau changé", func(f *fauxJeu) { e := f.etats[2]; e.Niveau = 7; f.etats[2] = e }, "niveau a changé"},
	}
	for _, c := range cas {
		f := deuxPlanetes()
		p := planConfirme(t, f)
		c.regler(f)
		Avancer(f, &p, time.Now(), false)
		if len(f.envois) != 0 {
			t.Errorf("%s : rien ne doit partir vers B : %v", c.nom, f.envois)
		}
		if b := cible(t, p, "B"); b.Etat != CibleEcartee || !strings.Contains(b.Message, c.attend) {
			t.Errorf("%s : %+v", c.nom, b)
		}
	}
}

func TestExecutionManqueALArrivee(t *testing.T) {
	f := deuxPlanetes()
	p := planConfirme(t, f)
	t0 := time.Now()
	Avancer(f, &p, t0, false)
	f.livrer()
	// Une autre tâche a dépensé le métal de B entre-temps.
	e := f.etats[2]
	e.Ressources.Metal = 0
	f.etats[2] = e
	Avancer(f, &p, t0.Add(time.Hour+time.Minute), false)
	if cible(t, p, "B").Etat != CibleEnRoute {
		t.Fatal("dans le délai de grâce, B attend encore")
	}
	Avancer(f, &p, t0.Add(time.Hour+10*time.Minute), false)
	b := cible(t, p, "B")
	if b.Etat != CibleArretee || !strings.Contains(b.Message, "il manque") || !p.EnvoisArretes {
		t.Fatalf("B : %+v, envois arrêtés %v", b, p.EnvoisArretes)
	}
	for _, id := range f.lancees {
		if id == 2 {
			t.Fatal("B ne doit pas être lancée")
		}
	}
}

func TestExecutionEnvoiRefuse(t *testing.T) {
	f := deuxPlanetes()
	p := planConfirme(t, f)
	f.refusEnv = true
	Avancer(f, &p, time.Now(), false)
	if b := cible(t, p, "B"); b.Etat != CibleArretee || !p.EnvoisArretes {
		t.Fatalf("B : %+v", b)
	}
	// Tour suivant : A, payée sur place, n'est plus lancée non plus ; le plan se termine.
	Avancer(f, &p, time.Now(), false)
	if len(f.lancees) != 0 {
		t.Error("rien ne doit être lancé après un refus d'envoi")
	}
	if a := cible(t, p, "A"); a.Etat != CibleArretee || p.Etape != EtapeFini {
		t.Errorf("A : %+v, étape %s", a, p.Etape)
	}
}

func TestRoutesPlan(t *testing.T) {
	c := New(t.TempDir(), nil)
	e := echo.New()
	c.Routes(e)
	corps := `{"type":"mine","id":1,"planete":1,"niveau":10,"nom":"Mine de métal"}`
	if w := requete(e, http.MethodPost, "/construire/api/plan", corps, nil); w.Code != http.StatusForbidden {
		t.Errorf("sans X-Bogam : %d", w.Code)
	}
	if w := requete(e, http.MethodPost, "/construire/api/plan", corps, ouiBogam); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "connecté") {
		t.Errorf("sans jeu : %d %s", w.Code, w.Body.String())
	}
	if w := requete(e, http.MethodPost, "/construire/api/plan", `{"type":"mine","id":124,"niveau":3}`, ouiBogam); w.Code != http.StatusConflict {
		t.Errorf("demande incohérente : %d", w.Code)
	}
	if w := requete(e, http.MethodPost, "/construire/api/confirmer", "", ouiBogam); w.Code != http.StatusConflict {
		t.Errorf("confirmer sans plan : %d", w.Code)
	}

	// Avec un faux jeu : le clic prépare un plan, rien n'est envoyé avant « Confirmer ».
	f := deuxPlanetes()
	pauseLecture = 0
	c.Brancher(func() JeuAction { return f }, func() bool { return true })
	if w := requete(e, http.MethodPost, "/construire/api/plan", corps, ouiBogam); w.Code != http.StatusOK {
		t.Fatalf("plan : %d %s", w.Code, w.Body.String())
	}
	attendre(t, func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.plan != nil && c.plan.Etape == EtapePret })
	if len(f.envois)+len(f.lancees) != 0 {
		t.Fatal("le plan seul ne doit rien envoyer")
	}
	if w := requete(e, http.MethodPost, "/construire/api/plan", corps, ouiBogam); w.Code != http.StatusOK {
		t.Errorf("un plan prêt non confirmé peut être remplacé : %d", w.Code)
	}
	attendre(t, func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.plan != nil && c.plan.Etape == EtapePret })
	// Plan trop ancien : refusé.
	c.mu.Lock()
	c.plan.Date = time.Now().Add(-time.Hour)
	c.mu.Unlock()
	if w := requete(e, http.MethodPost, "/construire/api/confirmer", "", ouiBogam); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ancien") {
		t.Errorf("plan ancien : %d %s", w.Code, w.Body.String())
	}
	c.mu.Lock()
	c.plan.Date = time.Now()
	c.mu.Unlock()
	// Confirmé, mais le robot est en pause : rien ne part.
	if w := requete(e, http.MethodPost, "/construire/api/confirmer", "", ouiBogam); w.Code != http.StatusOK {
		t.Fatalf("confirmer : %d %s", w.Code, w.Body.String())
	}
	attendre(t, func() bool { c.mu.Lock(); defer c.mu.Unlock(); return strings.Contains(c.plan.Message, "pause") })
	if w := requete(e, http.MethodPost, "/construire/api/plan", corps, ouiBogam); w.Code != http.StatusConflict {
		t.Errorf("un seul plan actif à la fois : %d", w.Code)
	}
	if w := requete(e, http.MethodPost, "/construire/api/arreter", "", ouiBogam); w.Code != http.StatusOK {
		t.Errorf("arrêter : %d", w.Code)
	}
	c.mu.Lock()
	etape := c.plan.Etape
	c.mu.Unlock()
	if etape != EtapeArrete || len(f.envois)+len(f.lancees) != 0 {
		t.Errorf("après arrêt : %s, %v %v", etape, f.envois, f.lancees)
	}
}

func attendre(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("délai dépassé")
}
