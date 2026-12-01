package scanplanetes

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

type faux struct {
	l   []Celeste
	err error
}

func (f faux) Celestes() ([]Celeste, error) { return f.l, f.err }

func jeuDe(f faux) func() Jeu { return func() Jeu { return f } }

func liste() []Celeste {
	return []Celeste{
		NouvelleCeleste(3, "Colonie", 2, 100, 4, false),
		NouvelleCeleste(2, "Lune", 1, 50, 8, true),
		NouvelleCeleste(1, "Mère", 1, 50, 8, false),
		NouvelleCeleste(1, "Mère", 1, 50, 8, false), // doublon
	}
}

func TestScanTrieEtGarde(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, jeuDe(faux{l: liste()}))
	s.now = func() time.Time { return time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC) }
	r, err := s.Scanner()
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, c := range r.Celestes {
		x := c.Coord
		if c.Lune {
			x += " lune"
		}
		got = append(got, x)
	}
	if strings.Join(got, "|") != "1:50:8|1:50:8 lune|2:100:4" {
		t.Fatalf("ordre ou doublon : %v", got)
	}
	st, err := os.Stat(filepath.Join(dir, "scan-planetes.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("fichier : %v %v", err, st)
	}
	s2 := New(dir, nil)
	if ok, err := s2.Charger(); !ok || err != nil {
		t.Fatalf("rechargement : %v %v", ok, err)
	}
	r2, fait := s2.Dernier()
	if !fait || len(r2.Celestes) != 3 || !r2.Date.Equal(r.Date) {
		t.Fatalf("rechargé : %+v", r2)
	}
}

func TestScanSansScanEnregistre(t *testing.T) {
	s := New(t.TempDir(), nil)
	if ok, err := s.Charger(); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if _, fait := s.Dernier(); fait {
		t.Fatal("scan annoncé alors qu'il n'y en a pas")
	}
}

func TestScanFichierAbime(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "scan-planetes.json"), []byte("{pas du json"), 0o600)
	if _, err := New(dir, nil).Charger(); err == nil {
		t.Fatal("fichier abîmé accepté")
	}
}

func TestScanPasConnecte(t *testing.T) {
	s := New(t.TempDir(), func() Jeu { return nil })
	if _, err := s.Scanner(); !errors.Is(err, ErrPasConnecte) {
		t.Fatalf("%v", err)
	}
}

func TestEchecGardeLeScanPrecedent(t *testing.T) {
	cur := faux{l: liste()}
	s := New(t.TempDir(), func() Jeu { return cur })
	if _, err := s.Scanner(); err != nil {
		t.Fatal(err)
	}
	cur = faux{err: errors.New("panne")}
	if _, err := s.Scanner(); err == nil {
		t.Fatal("erreur attendue")
	}
	if r, fait := s.Dernier(); !fait || len(r.Celestes) != 3 {
		t.Fatalf("ancien scan perdu : %+v", r)
	}
}

func TestRoutes(t *testing.T) {
	s := New(t.TempDir(), jeuDe(faux{l: liste()}))
	e := echo.New()
	s.Routes(e)
	do := func(m, hdr string) (int, map[string]any) {
		req := httptest.NewRequest(m, "/reglage/scan", nil)
		if hdr != "" {
			req.Header.Set("X-Bogam", hdr)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var j map[string]any
		json.Unmarshal(rec.Body.Bytes(), &j)
		return rec.Code, j
	}
	if code, j := do("GET", ""); code != http.StatusOK || j["fait"] != false {
		t.Fatalf("GET avant scan : %d %v", code, j)
	}
	if code, _ := do("POST", ""); code != http.StatusForbidden {
		t.Fatalf("POST sans en-tête : %d", code)
	}
	if code, j := do("POST", "1"); code != http.StatusOK || j["fait"] != true || len(j["celestes"].([]any)) != 3 {
		t.Fatalf("POST : %d %v", code, j)
	}
	if code, j := do("GET", ""); code != http.StatusOK || j["fait"] != true {
		t.Fatalf("GET après scan : %d %v", code, j)
	}
	off := New(t.TempDir(), func() Jeu { return nil })
	e2 := echo.New()
	off.Routes(e2)
	req := httptest.NewRequest("POST", "/reglage/scan", nil)
	req.Header.Set("X-Bogam", "1")
	rec := httptest.NewRecorder()
	e2.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("robot non connecté : %d", rec.Code)
	}
}
