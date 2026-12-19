package construire

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/labstack/echo/v4"
)

// pauvre : A et B sous le niveau visé ; A peut se payer, B non (rien à donner ailleurs).
func pauvre() *fauxJeu {
	return &fauxJeu{
		planetes: []Planete{pl(1, "A"), pl(2, "B")},
		etats: map[ogame.CelestialID]EtatPlanete{
			1: etat(8, rs(500, 0, 0), rs(500, 0, 1000), 10),
			2: etat(9, rs(800, 400, 0), rs(0, 0, 0), 0),
		},
		libres: 5, enVol: map[ogame.CelestialID]ogame.Resources{},
	}
}

func TestRepriseQuandRessourcesArrivent(t *testing.T) {
	pauseLecture = 0
	f := pauvre()
	p := planConfirme(t, f)
	p.RepriseH = 3
	t0 := time.Now()
	Avancer(f, &p, t0, false)
	if len(f.lancees) != 1 || cible(t, p, "B").Etat != CibleAttente || p.Etape != EtapeEnCours || !p.ProchainEssai.Equal(t0.Add(3*time.Hour)) {
		t.Fatalf("A lancée, B en attente 3 h : %v %+v", f.lancees, p)
	}
	// Les ressources arrivent : rien avant l'heure, même si elles sont là.
	e := f.etats[1]
	e.Niveau, e.Occupee, e.Ressources = 9, "", rs(5000, 5000, 5000)
	f.etats[1] = e
	Avancer(f, &p, t0.Add(2*time.Hour), false)
	if len(f.envois) != 0 || cible(t, p, "B").Etat != CibleAttente {
		t.Fatal("aucun essai avant 3 h")
	}
	// À l'heure, mais attaque ou pause : rien.
	t1 := t0.Add(3*time.Hour + time.Minute)
	Avancer(f, &p, t1, true)
	f.attaques = 1
	Avancer(f, &p, t1, false)
	f.attaques = 0
	if cible(t, p, "B").Etat != CibleAttente {
		t.Fatal("pas d'essai pendant une pause ou une attaque")
	}
	Avancer(f, &p, t1, false) // relecture
	if cible(t, p, "B").Etat != CiblePrevue || len(f.envois) != 0 {
		t.Fatalf("B doit être prévue : %+v", cible(t, p, "B"))
	}
	Avancer(f, &p, t1, false) // envoi
	f.livrer()
	Avancer(f, &p, t1.Add(2*time.Hour), false)
	// A était déjà servie (8 → 9) : elle ne monte pas une seconde fois alors qu'elle est sous le niveau visé.
	if len(f.envois) != 1 || len(f.lancees) != 2 || f.lancees[1] != 2 || p.Etape != EtapeFini {
		t.Fatalf("fin : envois %v, lancées %v, %s", f.envois, f.lancees, p.Etape)
	}
}

func TestRepriseToujoursPauvreOuCoupee(t *testing.T) {
	pauseLecture = 0
	f := pauvre()
	p := planConfirme(t, f)
	p.RepriseH = 2
	t0 := time.Now()
	Avancer(f, &p, t0, false)
	for i := 1; i <= 3; i++ {
		tour := t0.Add(time.Duration(i) * 3 * time.Hour)
		Avancer(f, &p, tour, false)
		if cible(t, p, "B").Etat != CibleAttente || !p.ProchainEssai.Equal(tour.Add(2*time.Hour)) {
			t.Fatalf("essai %d : %+v", i, p)
		}
	}
	// Le jeu ne répond pas : B reste en attente, essai plus proche.
	f.erreurLir = errors.New("déconnecté")
	t1 := t0.Add(24 * time.Hour)
	Avancer(f, &p, t1, false)
	if cible(t, p, "B").Etat != CibleAttente || !p.ProchainEssai.Equal(t1.Add(repriseIllisible)) {
		t.Fatalf("jeu illisible : %+v", p)
	}
	f.erreurLir = nil
	// File occupée : attente ; niveau monté par ailleurs : B sort du plan, plan fini.
	e := f.etats[2]
	e.Occupee = "Usine"
	f.etats[2] = e
	t1 = t1.Add(time.Hour)
	Avancer(f, &p, t1, false)
	if cible(t, p, "B").Etat != CibleAttente {
		t.Fatal("file occupée : B attend")
	}
	e.Occupee, e.Niveau = "", 10
	f.etats[2] = e
	Avancer(f, &p, t1.Add(3*time.Hour), false)
	if cible(t, p, "B").Etat != CibleEcartee || p.Etape != EtapeFini || len(f.lancees) != 1 {
		t.Fatalf("niveau monté ailleurs : %+v", p)
	}
	// Réglage à 0 : pas de nouvel essai.
	f = pauvre()
	p = planConfirme(t, f)
	Avancer(f, &p, t0, false)
	if p.Etape != EtapeFini || cible(t, p, "B").Etat != CibleEcartee {
		t.Fatalf("réglage 0 : %+v", p)
	}
}

// Un plan dont aucune planète n'est servie attend, survit à un redémarrage et s'arrête.
func TestRepriseApresRedemarrage(t *testing.T) {
	pauseLecture = 0
	dir := t.TempDir()
	f := pauvre()
	e1 := f.etats[1]
	e1.Niveau, e1.Ressources = 11, rs(0, 0, 0)
	f.etats[1] = e1
	lire := func(c *Construire) Plan { c.mu.Lock(); defer c.mu.Unlock(); return *copiePlan(c.plan) }
	c := New(dir, nil)
	c.Brancher(func() JeuAction { return f }, nil)
	if err := c.preparerPlan(demMine); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return !lire(c).ProchainEssai.IsZero() })
	avant := lire(c).ProchainEssai

	c2 := New(dir, nil)
	c2.Brancher(func() JeuAction { return f }, nil)
	if err := c2.Reprendre(); err != nil {
		t.Fatal(err)
	}
	if p := lire(c2); p.Etape != EtapeEnCours || !p.ProchainEssai.Equal(avant) || cible(t, p, "B").Etat != CibleAttente {
		t.Fatalf("repris : %+v", p)
	}
	ec := echo.New()
	c2.Routes(ec)
	if w := requete(ec, http.MethodPost, "/construire/api/arreter", "", ouiBogam); w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	if p := lire(c2); cible(t, p, "B").Etat != CibleArretee {
		t.Errorf("arrêt : %+v", p)
	}
	if _, err := os.Stat(c2.cheminPlan()); err == nil {
		t.Error("le fichier doit être effacé après l'arrêt")
	}
	_ = c.arreter()
}

// Redémarrage pendant un vol : on attend l'arrivée avant de relire, donc pas de second envoi.
func TestRepriseEnVol(t *testing.T) {
	pauseLecture = 0
	f := deuxPlanetes()
	p := planConfirme(t, f)
	p.RepriseH = 2
	t0 := time.Now()
	Avancer(f, &p, t0, false)
	c := New(t.TempDir(), nil)
	coord := transport.NewCoordinateur()
	c.Coordonner(coord)
	c.mu.Lock()
	c.plan = &p
	c.garderPlan()
	c.plan = nil
	c.mu.Unlock()
	if err := c.Reprendre(); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	q := *copiePlan(c.plan)
	c.mu.Unlock()
	if r := coord.RessourcesProtegees(2); r.Metal != 800 || r.Crystal != 400 {
		t.Fatalf("livraison engagée après redémarrage : %v", r)
	}
	if q.ProchainEssai.Before(t0.Add(time.Hour + graceArrivee)) {
		t.Fatalf("doit attendre l'arrivée : %v", q.ProchainEssai)
	}
	f.livrer()
	t1 := t0.Add(2 * time.Hour)
	for i := 0; i < 4; i++ {
		AvancerAvecCoord(f, &q, t1.Add(time.Duration(i)*time.Minute), false, coord)
	}
	_ = c.arreter()
	if len(f.envois) != 1 || len(f.lancees) != 2 || q.Etape != EtapeFini {
		t.Fatalf("envois %v, lancées %v, %s", f.envois, f.lancees, q.Etape)
	}
}

// Scan manuel : plan en attente réessayé tout de suite.
func TestScanManuel(t *testing.T) {
	pauseLecture = 0
	f := pauvre()
	a := f.etats[1]
	a.Niveau, a.Ressources = 11, rs(100, 0, 0)
	f.etats[1] = a
	repos := false
	c := New(t.TempDir(), nil)
	e := echo.New()
	c.Routes(e)
	lire := func() Plan { c.mu.Lock(); defer c.mu.Unlock(); return *copiePlan(c.plan) }
	scan := func(code int, attendu string) {
		t.Helper()
		w := requete(e, http.MethodPost, "/construire/api/scanner", "", ouiBogam)
		if w.Code != code || !strings.Contains(w.Body.String(), attendu) {
			t.Fatalf("scan : %d %s", w.Code, w.Body.String())
		}
	}
	if w := requete(e, http.MethodPost, "/construire/api/scanner", "", nil); w.Code != http.StatusForbidden {
		t.Fatal("sans X-Bogam", w.Code)
	}
	scan(http.StatusConflict, "connecté")
	c.Brancher(func() JeuAction { return f }, func() bool { return repos })
	scan(http.StatusConflict, "aucun plan")
	if err := c.preparerPlan(demMine); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return !lire().ProchainEssai.IsZero() })
	premier := lire()
	if premier.AQuai != rs(100, 0, 0) || premier.DateScan.IsZero() {
		t.Fatalf("à quai : %+v", premier.AQuai)
	}
	repos = true
	scan(http.StatusConflict, "pause")
	repos = false
	// Toujours pas assez : B reste en attente, l'heure de lecture avance.
	avant := lire().DateScan
	scan(http.StatusOK, "scanEnCours")
	attendre(t, func() bool { p := lire(); return !p.ScanEnCours && p.DateScan.After(avant) })
	if p := lire(); cible(t, p, "B").Etat != CibleAttente || !p.ProchainEssai.After(time.Now().Add(time.Hour)) {
		t.Fatalf("toujours pauvre : %+v", p)
	}
	// Assez de ressources : B est prévue dès le scan, sans attendre 2 h.
	c.mu.Lock()
	a.Ressources = rs(5000, 5000, 5000)
	f.etats[1] = a
	c.mu.Unlock()
	scan(http.StatusOK, "scanEnCours")
	attendre(t, func() bool { return cible(t, lire(), "B").Etat == CiblePrevue })
	if p := lire(); p.AQuai != rs(5000, 5000, 5000) {
		t.Fatalf("à quai : %+v", p.AQuai)
	}
	scan(http.StatusConflict, "avance déjà")
	_ = c.arreter()
	scan(http.StatusConflict, "n'attend pas")
}

// Un clic suffit : le plan démarre tout seul si les ressources sont là, et un plan annulé pendant la
// lecture ne part jamais, même si un autre plan est demandé juste après.
func TestDemarrageSansConfirmation(t *testing.T) {
	pauseLecture = 0
	f := pauvre()
	c := New(t.TempDir(), nil)
	c.Brancher(func() JeuAction { return f }, nil)
	lire := func() Plan {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.plan == nil {
			return Plan{}
		}
		return *copiePlan(c.plan)
	}
	if err := c.preparerPlan(demMine); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return !lire().ProchainEssai.IsZero() })
	if p := lire(); cible(t, p, "A").Etat != CibleLancee || cible(t, p, "B").Etat != CibleAttente {
		t.Fatalf("A lancée sans confirmation, B en attente : %+v", p)
	}
	_ = c.arreter()

	// Annulé pendant la lecture, puis un autre plan (rien à faire) : le premier ne part pas.
	pauseLecture = 100 * time.Millisecond
	defer func() { pauseLecture = 0 }()
	f = deuxPlanetes()
	c = New(t.TempDir(), nil)
	c.Brancher(func() JeuAction { return f }, nil)
	if err := c.preparerPlan(demMine); err != nil {
		t.Fatal(err)
	}
	if err := c.arreter(); err != nil {
		t.Fatal(err)
	}
	rien := demMine
	rien.Niveau = 1
	if err := c.preparerPlan(rien); err != nil {
		t.Fatal(err)
	}
	attendre(t, func() bool { return lire().Etape == EtapeFini })
	time.Sleep(150 * time.Millisecond)
	if p := lire(); p.Demande.Niveau != 1 || len(f.envois)+len(f.lancees) != 0 || !strings.Contains(p.Message, "Rien n'a été envoyé") {
		t.Fatalf("plan annulé : %+v %v %v", p, f.envois, f.lancees)
	}
}
