package pause

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

func TestPauseSauvegardeEtRelit(t *testing.T) {
	dir := t.TempDir()
	p := New(dir)
	if p.EnPause() {
		t.Fatal("pas de pause au départ")
	}
	ch, err := p.Mettre(true, "moi", 0)
	if err != nil || !ch {
		t.Fatalf("Mettre(true) = %v, %v", ch, err)
	}
	if ch, _ := p.Mettre(true, "moi", 0); ch {
		t.Fatal("déjà en pause : rien ne change")
	}
	q := New(dir)
	if err := q.Charger(); err != nil {
		t.Fatal(err)
	}
	en, depuis, par := q.Etat()
	if !en || par != "moi" || depuis.IsZero() {
		t.Fatalf("état relu = %v %v %q", en, depuis, par)
	}
	if ch, err := q.Mettre(false, "moi", 0); err != nil || !ch {
		t.Fatalf("reprise = %v, %v", ch, err)
	}
	r := New(dir)
	if err := r.Charger(); err != nil || r.EnPause() {
		t.Fatalf("après reprise : %v, pause=%v", err, r.EnPause())
	}
}

func TestChargerSansFichierOuIllisible(t *testing.T) {
	dir := t.TempDir()
	p := New(dir)
	if err := p.Charger(); err != nil || p.EnPause() {
		t.Fatalf("sans fichier : %v %v", err, p.EnPause())
	}
	if err := os.WriteFile(filepath.Join(dir, "pause.json"), []byte("{pas du json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.Charger(); err == nil {
		t.Fatal("un fichier illisible doit donner une erreur")
	}
}

func TestOuDort(t *testing.T) {
	p := New(t.TempDir())
	p.now = func() time.Time { return time.Unix(1, 0) }
	dort := false
	f := p.OuDort(func() bool { return dort })
	if f() {
		t.Fatal("ni pause ni sommeil")
	}
	dort = true
	if !f() {
		t.Fatal("le sommeil compte")
	}
	dort = false
	_, _ = p.Mettre(true, "x", 0)
	if !f() {
		t.Fatal("la pause compte")
	}
	if !p.OuDort(nil)() {
		t.Fatal("dort nil accepté")
	}
}

func horloge(p *Pause, t *time.Time) { p.now = func() time.Time { return *t } }

func TestPauseAvecDuree(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	p := New(dir)
	horloge(p, &now)
	if ch, err := p.Mettre(true, "moi", 5*time.Minute); err != nil || !ch {
		t.Fatalf("Mettre = %v, %v", ch, err)
	}
	if !p.EnPause() || !p.Fin().Equal(now.Add(5*time.Minute)) {
		t.Fatalf("pause=%v fin=%v", p.EnPause(), p.Fin())
	}
	// Relue après un redémarrage : la fin est conservée.
	q := New(dir)
	horloge(q, &now)
	if err := q.Charger(); err != nil || !q.EnPause() || !q.Fin().Equal(now.Add(5*time.Minute)) {
		t.Fatalf("relue : %v pause=%v fin=%v", err, q.EnPause(), q.Fin())
	}
	// Juste avant la fin : toujours en pause. À la fin : plus de pause, même sans Controler.
	now = now.Add(5*time.Minute - time.Second)
	if !p.EnPause() {
		t.Fatal("encore en pause une seconde avant la fin")
	}
	now = now.Add(time.Second)
	if p.EnPause() || !p.Fin().IsZero() {
		t.Fatal("la pause doit être terminée à l'heure dite")
	}
	if en, _, _ := p.Etat(); en {
		t.Fatal("Etat doit dire hors pause")
	}
	// Controler nettoie le fichier.
	p.Controler()
	r := New(dir)
	horloge(r, &now)
	if err := r.Charger(); err != nil || r.EnPause() {
		t.Fatalf("après la fin : %v pause=%v", err, r.EnPause())
	}
}

func TestPauseRemplaceLaPauseEnCours(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	p := New(t.TempDir())
	horloge(p, &now)
	_, _ = p.Mettre(true, "moi", 0)
	if ch, _ := p.Mettre(true, "moi", 0); ch {
		t.Fatal("pause sans fin déjà en place : rien ne change")
	}
	if ch, _ := p.Mettre(true, "moi", 5*time.Minute); !ch || p.Fin().IsZero() {
		t.Fatalf("une durée limite la pause sans fin : changed=%v fin=%v", ch, p.Fin())
	}
	if ch, _ := p.Mettre(true, "moi", 10*time.Minute); !ch || !p.Fin().Equal(now.Add(10*time.Minute)) {
		t.Fatalf("une nouvelle durée remplace l'ancienne : fin=%v", p.Fin())
	}
	if ch, _ := p.Mettre(true, "moi", 0); !ch || !p.Fin().IsZero() || !p.EnPause() {
		t.Fatalf("sans durée : pause sans fin : fin=%v", p.Fin())
	}
	if ch, _ := p.Mettre(false, "moi", 5*time.Minute); !ch || p.EnPause() {
		t.Fatal("la reprise arrête la pause, durée ignorée")
	}
}

func TestOuDortSuitLaFinDeLaPause(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	p := New(t.TempDir())
	horloge(p, &now)
	f := p.OuDort(nil)
	_, _ = p.Mettre(true, "moi", time.Minute)
	if !f() {
		t.Fatal("en pause")
	}
	now = now.Add(time.Minute)
	if f() {
		t.Fatal("les tâches repartent à la fin de la durée")
	}
}

func TestRoutesBoutonBandeau(t *testing.T) {
	p := New(t.TempDir())
	e := echo.New()
	p.Routes(e)
	do := func(methode, corps string, entetes map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(methode, "/pause/api", strings.NewReader(corps))
		for k, v := range entetes {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w
	}
	ok := map[string]string{"X-Bogam": "1"}
	if w := do("GET", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"enPause":false`) {
		t.Fatalf("GET au départ : %d %s", w.Code, w.Body)
	}
	if w := do("POST", `{"enPause":true}`, nil); w.Code != http.StatusForbidden || p.EnPause() {
		t.Fatalf("sans X-Bogam le POST doit être refusé : %d", w.Code)
	}
	if w := do("POST", `n'importe quoi`, ok); w.Code != http.StatusBadRequest {
		t.Fatalf("données illisibles : %d", w.Code)
	}
	if w := do("POST", `{}`, ok); w.Code != http.StatusBadRequest || p.EnPause() {
		t.Fatalf("sans enPause : %d", w.Code)
	}
	if w := do("POST", `{"enPause":true}`, ok); w.Code != 200 || !p.EnPause() || !strings.Contains(w.Body.String(), `"enPause":true`) {
		t.Fatalf("mise en pause : %d %s", w.Code, w.Body)
	}
	if _, _, par := p.Etat(); par != "Bandeau" {
		t.Fatalf("la pause doit noter son origine, reçu %q", par)
	}
	if w := do("POST", `{"enPause":false}`, ok); w.Code != 200 || p.EnPause() {
		t.Fatalf("reprise : %d", w.Code)
	}
}
