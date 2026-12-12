package compte

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/gameforge"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

func serveur(t *testing.T, f Factory) (*Manager, *echo.Echo, string) {
	dir := t.TempDir()
	m := New(context.Background(), dir, f)
	e := echo.New()
	e.Use(m.Middleware())
	m.Routes(e)
	e.GET("/", func(c echo.Context) error { return c.String(200, "accueil") })
	e.GET("/bot/x", func(c echo.Context) error { return c.String(200, "bot") })
	return m, e, dir
}

func appel(e *echo.Echo, methode, chemin, corps, accept string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(methode, chemin, strings.NewReader(corps))
	r.Header.Set("Content-Type", "application/json")
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func attendre(t *testing.T, m *Manager, etat string) {
	for i := 0; i < 100; i++ {
		if m.statut().State == etat {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("état %q jamais atteint (actuel %q)", etat, m.statut().State)
}

func TestValidation(t *testing.T) {
	for _, c := range []Config{
		{Language: "fr", Username: "a@b.c", Password: "x"},
		{Universe: "Fornax", Language: "français", Username: "a@b.c", Password: "x"},
		{Universe: "Fornax", Language: "fr", Password: "x"},
		{Universe: "Fornax", Language: "fr", Username: "a@b.c"},
		{Universe: "<script>", Language: "fr", Username: "a@b.c", Password: "x"},
	} {
		if c.Valider(false) == nil {
			t.Errorf("devrait refuser %+v", c)
		}
	}
	ok := Config{Universe: " Fornax ", Language: "FR", Username: " a@b.c ", Password: "x"}
	if err := ok.Valider(false); err != nil || ok.Universe != "Fornax" || ok.Language != "fr" || ok.Username != "a@b.c" {
		t.Errorf("devrait accepter et nettoyer : %v %+v", err, ok)
	}
}

func TestEnregistrementEtConnexion(t *testing.T) {
	m, e, dir := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) { return &wrapper.OGame{}, nil })

	if w := appel(e, "GET", "/bot/x", "", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("sans compte : attendu 503, reçu %d", w.Code)
	}
	if w := appel(e, "GET", "/", "", "text/html"); w.Code != http.StatusFound || w.Header().Get("Location") != "/compte" {
		t.Fatalf("navigateur sans compte : attendu renvoi vers /compte, reçu %d", w.Code)
	}
	if w := appel(e, "GET", "/", "", "application/json"); w.Code != 200 {
		t.Fatalf("API sur / : attendu 200, reçu %d", w.Code)
	}
	if w := appel(e, "GET", "/compte", "", "text/html"); w.Code != 200 || !strings.Contains(w.Body.String(), "Compte Ogame") {
		t.Fatalf("page /compte absente")
	}
	if w := appel(e, "POST", "/compte/api", `{"universe":"","language":"fr","username":"a@b.c","password":"x"}`, ""); w.Code != 400 {
		t.Fatalf("champ vide : attendu 400, reçu %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "compte.json")); err == nil {
		t.Fatal("rien ne doit être enregistré si les champs sont faux")
	}

	w := appel(e, "POST", "/compte/api", `{"universe":"Fornax","language":"fr","username":"a@b.c","password":"secret"}`, "")
	if w.Code != 200 {
		t.Fatalf("enregistrement : %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Fatal("le mot de passe ne doit jamais être renvoyé")
	}
	attendre(t, m, EtatConnecte)
	if w := appel(e, "GET", "/bot/x", "", ""); w.Code != 200 {
		t.Fatalf("connecté : attendu 200, reçu %d", w.Code)
	}
	if st, _ := os.Stat(filepath.Join(dir, "compte.json")); st == nil || st.Mode().Perm() != 0o600 {
		t.Fatal("fichier absent ou droits trop larges")
	}
	if w := appel(e, "GET", "/compte/api", "", ""); strings.Contains(w.Body.String(), "secret") {
		t.Fatal("GET ne doit pas montrer le mot de passe")
	}

	// Mot de passe vide = on garde l'ancien.
	if w := appel(e, "POST", "/compte/api", `{"universe":"Autre","language":"fr","username":"a@b.c","password":""}`, ""); w.Code != 200 {
		t.Fatalf("mot de passe gardé : %d %s", w.Code, w.Body)
	}
	m2 := New(context.Background(), dir, nil)
	if ok, err := m2.Charger(); !ok || err != nil || m2.cfg.Password != "secret" || m2.cfg.Universe != "Autre" {
		t.Fatalf("rechargement : %v %v %+v", ok, err, m2.cfg)
	}
}

func TestErreurDeConnexion(t *testing.T) {
	m, e, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) {
		return nil, errors.New("mauvais mot de passe")
	})
	appel(e, "POST", "/compte/api", `{"universe":"Fornax","language":"fr","username":"a@b.c","password":"x"}`, "")
	attendre(t, m, EtatErreur)
	if s := m.statut(); s.Error != "La connexion a échoué : mauvais mot de passe" {
		t.Fatalf("erreur non affichée : %+v", s)
	}
	b, _ := json.Marshal(m.statut())
	if !strings.Contains(string(b), "mauvais mot de passe") {
		t.Fatal("message d'erreur absent du statut")
	}
	if w := appel(e, "GET", "/bot/x", "", ""); w.Code != 503 {
		t.Fatalf("attendu 503, reçu %d", w.Code)
	}
}

func TestConnecterAvecJeton(t *testing.T) {
	vu := make(chan Config, 4)
	m, _, dir := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) {
		vu <- c
		return nil, errors.New("test")
	})
	if err := m.ConnecterAvecJeton("jeton-secret"); err == nil {
		t.Fatal("sans compte enregistré, la reprise doit être refusée")
	}
	if err := m.Enregistrer(Config{Universe: "Fornax", Language: "fr", Username: "a@b.c", Password: "mdp"}); err != nil {
		t.Fatal(err)
	}
	<-vu
	if err := m.ConnecterAvecJeton("jeton-secret"); err != nil {
		t.Fatal(err)
	}
	if c := <-vu; c.Jeton != "jeton-secret" || c.Password != "mdp" {
		t.Fatalf("le robot n'a pas reçu le jeton : %+v", c)
	}
	fichier, _ := os.ReadFile(filepath.Join(dir, "compte.json"))
	if strings.Contains(string(fichier), "jeton-secret") {
		t.Fatal("le jeton ne doit pas être écrit dans le dossier de données")
	}
	if b, _ := json.Marshal(m.statut()); strings.Contains(string(b), "jeton-secret") {
		t.Fatal("le jeton ne doit pas être renvoyé à la page")
	}
}

func TestExpliquerRefusGameforge(t *testing.T) {
	err := fmt.Errorf("x: %w", &gameforge.LoginError{Status: 409, Body: `{"error":"Invalid credentials"}`,
		Headers: http.Header{"Secret": {"valeur-technique"}}})
	ex := Expliquer(err)
	if ex.Code != "409 – Invalid credentials" {
		t.Fatalf("code : %q", ex.Code)
	}
	if !strings.Contains(ex.Message, "Gameforge a refusé") || strings.Contains(ex.Message, "valeur-technique") || strings.Contains(ex.Message, "headers") {
		t.Fatalf("message : %q", ex.Message)
	}
	if ex := Expliquer(&gameforge.LoginError{Status: 500, Body: "<html>"}); ex.Code != "500" {
		t.Fatalf("code sans JSON : %q", ex.Code)
	}
	if ex := Expliquer(errors.New("login failed (status 1): a | headers: map[Z:[1]]")); strings.Contains(ex.Message, "headers") {
		t.Fatalf("en-têtes affichés : %q", ex.Message)
	}
}

func TestDiagnosticSansSecret(t *testing.T) {
	d := diagnostiquer(Config{Username: "a@b.c", Password: " sécret1 "}, true)
	if d.LongueurMotDePasse != 9 || !d.EspaceDebut || !d.EspaceFin || !d.CaracteresSpeciaux || !d.MotDePasseConserve {
		t.Fatalf("diagnostic : %+v", d)
	}
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "sécret") {
		t.Fatal("le mot de passe fuit dans le diagnostic")
	}
	if d := diagnostiquer(Config{}, false); d.LongueurMotDePasse != 0 || d.EspaceDebut {
		t.Fatalf("mot de passe vide : %+v", d)
	}
}

func TestStatutMontreDiagnosticEtCode(t *testing.T) {
	m, e, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) {
		return nil, &gameforge.LoginError{Status: 409, Body: `{"error":"Invalid credentials"}`}
	})
	appel(e, "POST", "/compte/api", `{"universe":"Fornax","language":"fr","username":"a@b.c","password":"abc "}`, "")
	attendre(t, m, EtatErreur)
	s := m.statut()
	if s.ErrorCode != "409 – Invalid credentials" || s.Diagnostic == nil || s.Diagnostic.LongueurMotDePasse != 4 || !s.Diagnostic.EspaceFin || s.Diagnostic.MotDePasseConserve {
		t.Fatalf("statut : %+v %+v", s, s.Diagnostic)
	}
	appel(e, "POST", "/compte/api", `{"universe":"Fornax","language":"fr","username":"a@b.c","password":""}`, "")
	if !m.statut().Diagnostic.MotDePasseConserve {
		t.Fatal("mot de passe conservé non signalé")
	}
	b, _ := json.Marshal(m.statut())
	if strings.Contains(string(b), "abc") {
		t.Fatal("mot de passe renvoyé à la page")
	}
}

func TestPageAfficheBoutonVoir(t *testing.T) {
	if !strings.Contains(page, `id="voir"`) {
		t.Fatal("bouton Afficher absent")
	}
}

// La page Journal doit rester visible même sans compte connecté.
func TestJournalAccessibleSansCompte(t *testing.T) {
	_, e, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) { return &wrapper.OGame{}, nil })
	e.GET("/journal", func(c echo.Context) error { return c.String(200, "journal") })
	e.GET("/journal/api", func(c echo.Context) error { return c.String(200, "[]") })
	for _, p := range []string{"/journal", "/journal/api"} {
		if w := appel(e, "GET", p, "", ""); w.Code != 200 {
			t.Errorf("%s sans compte : attendu 200, reçu %d", p, w.Code)
		}
	}
}

// La page Réglage doit rester visible même sans compte connecté.
func TestReglageAccessibleSansCompte(t *testing.T) {
	_, e, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) { return &wrapper.OGame{}, nil })
	e.GET("/reglage", func(c echo.Context) error { return c.String(200, "reglage") })
	e.GET("/reglage/api", func(c echo.Context) error { return c.String(200, "{}") })
	e.GET("/habillage/polices/test.woff2", func(c echo.Context) error { return c.String(200, "ok") })
	for _, p := range []string{"/reglage", "/reglage/api", "/habillage/polices/test.woff2"} {
		if w := appel(e, "GET", p, "", ""); w.Code != 200 {
			t.Errorf("%s sans compte : attendu 200, reçu %d", p, w.Code)
		}
	}
}

func TestConnecterApresSessionDuNavigateur(t *testing.T) {
	vu := make(chan Config, 4)
	m, _, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) {
		vu <- c
		return nil, errors.New("test")
	})
	if m.AttendreSession() != 0 {
		t.Fatal("sans compte enregistré, il n'y a rien à attendre")
	}
	m.mu.Lock()
	m.cfg, m.has = Config{Universe: "Fornax", Language: "fr", Username: "a@b.c", Password: "mdp"}, true
	m.mu.Unlock()
	n := m.AttendreSession()
	if n == 0 || m.statut().State != EtatConnexion {
		t.Fatalf("l'état doit être « connexion » pendant la recherche (n=%d, état %q)", n, m.statut().State)
	}
	select {
	case <-vu:
		t.Fatal("rien ne doit être lancé avant la fin de la recherche")
	case <-time.After(100 * time.Millisecond):
	}
	m.ConnecterApres(n, "jeton-navigateur")
	if c := <-vu; c.Jeton != "jeton-navigateur" || c.Password != "mdp" {
		t.Fatalf("le robot doit recevoir le jeton et garder le mot de passe en secours : %+v", c)
	}
	// session non trouvée : connexion par mot de passe, sans jeton
	n = m.AttendreSession()
	m.mu.Lock()
	m.cfg.Jeton = ""
	m.mu.Unlock()
	m.ConnecterApres(n, "")
	if c := <-vu; c.Jeton != "" {
		t.Fatalf("pas de jeton attendu : %+v", c)
	}
}

func TestConnecterApresIgnoreSiUneAutreConnexionAEuLieu(t *testing.T) {
	vu := make(chan Config, 4)
	m, _, _ := serveur(t, func(ctx context.Context, c Config) (*wrapper.OGame, error) {
		vu <- c
		return nil, errors.New("test")
	})
	m.mu.Lock()
	m.cfg, m.has = Config{Universe: "Fornax", Language: "fr", Username: "a@b.c", Password: "mdp"}, true
	m.mu.Unlock()
	n := m.AttendreSession()
	if err := m.Enregistrer(Config{Universe: "Fornax", Language: "fr", Username: "autre@b.c", Password: "mdp2"}); err != nil {
		t.Fatal(err)
	}
	if c := <-vu; c.Username != "autre@b.c" {
		t.Fatalf("première connexion inattendue : %+v", c)
	}
	m.ConnecterApres(n, "vieux-jeton")
	select {
	case c := <-vu:
		t.Fatalf("la recherche périmée ne doit plus rien lancer : %+v", c)
	case <-time.After(150 * time.Millisecond):
	}
}
