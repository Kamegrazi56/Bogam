package compte

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if s := m.statut(); s.Error != "mauvais mot de passe" {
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
