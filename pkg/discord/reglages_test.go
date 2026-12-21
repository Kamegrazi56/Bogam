package discord

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

const saisie = `{"actif":true,"token":"jeton-fictif","salon":"1111111111111111111","proprietaire":"2222222222222222222"}`

func requeteDiscord(t *testing.T, e *echo.Echo, corps, origine string, code int) string {
	t.Helper()
	methode := "POST"
	if corps == "" {
		methode = "GET"
	}
	r := httptest.NewRequest(methode, "/compte/discord", strings.NewReader(corps))
	r.Header.Set("X-Bogam", "1")
	r.Header.Set("Origin", origine)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "jeton-fictif") || strings.Contains(w.Body.String(), `"token"`) {
		t.Fatalf("réponse inattendue ou confidentielle, statut %d", w.Code)
	}
	return w.Body.String()
}

func TestReglagesDiscordPersistants(t *testing.T) {
	dir := t.TempDir()
	var sessions []Config
	ouvrir := func() *echo.Echo {
		e := echo.New()
		Reglages(e, dir, func(cfg Config) func() string {
			sessions = append(sessions, cfg)
			if !cfg.Actif {
				return nil
			}
			return func() string { return "Connecté" }
		})
		return e
	}
	e := ouvrir()
	if !strings.Contains(requeteDiscord(t, e, "", "", 200), "Non configuré") {
		t.Fatal("état initial")
	}
	vide := strings.Replace(saisie, "jeton-fictif", "", 1)
	requeteDiscord(t, e, vide, "", 400)
	requeteDiscord(t, e, saisie, "https://autre.example", 403)
	requeteDiscord(t, e, strings.Replace(saisie, "1111111111111111111", "abc", 1), "", 400)
	requeteDiscord(t, e, saisie, "http://example.com", 200)
	requeteDiscord(t, e, vide, "", 200)
	if len(sessions) != 1 {
		t.Fatal("session dupliquée ou invalide")
	}
	info, err := os.Stat(filepath.Join(dir, "discord.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("permissions du fichier")
	}
	e = ouvrir()
	if len(sessions) != 2 || sessions[1] != sessions[0] || sessions[1].Token != "jeton-fictif" || !strings.Contains(requeteDiscord(t, e, "", "", 200), "Connecté") {
		t.Fatal("rechargement")
	}
	requeteDiscord(t, e, strings.Replace(vide, "1111111111111111111", "3333333333333333333", 1), "", 400)
	requeteDiscord(t, e, strings.Replace(vide, "true", "false", 1), "", 200)
	e = ouvrir()
	if len(sessions) != 4 || sessions[3].Actif || sessions[3].Token != "jeton-fictif" || !strings.Contains(requeteDiscord(t, e, "", "", 200), "Désactivé") {
		t.Fatal("désactivation persistante")
	}
	requeteDiscord(t, e, vide, "", 200)
	if len(sessions) != 5 || sessions[4] != sessions[0] {
		t.Fatal("réactivation")
	}
}

func TestReglagesDiscordEchecEcriture(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "donnees")
	e := echo.New()
	appels := 0
	Reglages(e, dir, func(Config) func() string { appels++; return func() string { return "Connecté" } })
	requeteDiscord(t, e, saisie, "", 200)
	if err := os.Rename(dir, dir+"-sauve"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	requeteDiscord(t, e, strings.Replace(saisie, "true", "false", 1), "", 500)
	if appels != 1 || !strings.Contains(requeteDiscord(t, e, "", "", 200), "Connecté") {
		t.Fatal("session perdue")
	}
}

func TestReglagesDiscordFichierInvalide(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "discord.json"), []byte(`{"token":"jeton-fictif"`), 0600); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	var dernier Config
	Reglages(e, dir, func(c Config) func() string {
		dernier = c
		return func() string { return "Connecté" }
	})
	if !strings.Contains(requeteDiscord(t, e, "", "", 200), "illisible") || dernier.Token != "" {
		t.Fatal("la configuration invalide doit rester inactive")
	}
	requeteDiscord(t, e, saisie, "", 200)
	requeteDiscord(t, e, strings.Replace(saisie, "jeton-fictif", "jeton-fictif-remplace", 1), "", 200)
	if dernier.Token != "jeton-fictif-remplace" {
		t.Fatal("jeton non remplacé")
	}
}
