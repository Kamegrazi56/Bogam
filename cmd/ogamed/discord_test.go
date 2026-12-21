package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/compte"
	"github.com/alaingilbert/ogame/pkg/defense"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/labstack/echo/v4"
)

func TestReglagesDiscordSansOGame(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BOGAM_DATA_DIR", dir)
	ouvrir := func() *echo.Echo {
		e := echo.New()
		m := compte.New(context.Background(), dir, nil)
		e.Use(m.Middleware())
		m.Routes(e)
		demarrerDiscord(context.Background(), e, journal.New(), m, pause.New(dir), &sommeil.Gardien{}, &defense.Tache{})
		return e
	}
	e := ouvrir()
	lire := func(methode, chemin, corps string) string {
		t.Helper()
		r := httptest.NewRequest(methode, chemin, strings.NewReader(corps))
		r.Header.Set("X-Bogam", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		if w.Code != 200 || strings.Contains(w.Body.String(), "jeton-fictif") {
			t.Fatalf("%s %s : réponse inattendue ou confidentielle (%d)", methode, chemin, w.Code)
		}
		return w.Body.String()
	}
	if !strings.Contains(lire("GET", "/compte", ""), `id="discordForm"`) {
		t.Fatal("formulaire Discord absent")
	}
	const route = "/compte/discord"
	// Garder Discord désactivé pour ne jamais contacter le réseau.
	lire("POST", route, `{"actif":false,"token":"jeton-fictif","salon":"1111111111111111111","proprietaire":"2222222222222222222"}`)
	e = ouvrir()
	reponse := lire("GET", route, "")
	for _, attendu := range []string{`"jetonEnregistre":true`, `"salon":"1111111111111111111"`, `"proprietaire":"2222222222222222222"`, `"etat":"Désactivé"`} {
		if !strings.Contains(reponse, attendu) {
			t.Errorf("réglage manquant après rechargement : %s", attendu)
		}
	}
}
