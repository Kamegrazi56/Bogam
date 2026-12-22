package reglage

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

func TestPassageReglages(t *testing.T) {
	r := New(t.TempDir())
	e := echo.New()
	refus := ""
	r.RoutesPassages(e, func(string) string { return refus })
	r.Brancher("banque")
	r.Brancher(Rapatriement)
	demander := func(action, entete string, attendu int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/reglage/passage/"+action, nil)
		req.Header.Set("X-Bogam", entete)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != attendu {
			t.Fatalf("%s : %d au lieu de %d (%s)", action, rec.Code, attendu, rec.Body.String())
		}
	}
	r.vals["banque"]["actif"] = true
	demander("banque", "1", 409) // boucle occupée
	r.vals["banque"]["actif"] = false
	// Des canaux tamponnés rendent le destinataire observable sans course dans le test.
	for _, action := range []string{"banque", Rapatriement} {
		r.passages[action] = make(chan struct{}, 1)
	}
	banque, rapat := r.passages["banque"], r.passages[Rapatriement]
	demander("banque", "", 403)
	demander("inconnue", "1", 404)
	demander("banque", "1", 409)
	r.vals["banque"]["actif"] = true
	demander(Rapatriement, "1", 409)
	r.vals["banque"]["rapat_actif"] = true
	refus = "En pause"
	demander("banque", "1", 409)
	refus = ""
	demander(Rapatriement, "1", 202)
	if len(rapat) != 1 || len(banque) != 0 {
		t.Fatal("mauvaise tâche lancée")
	}
	demander("banque", "1", 202)
	if len(banque) != 1 {
		t.Fatal("banque non déclenchée")
	}
}

func TestHorairesReglages(t *testing.T) {
	r := New(t.TempDir())
	if err := r.Enregistrer(Valeurs{"batiments": {CleActif: true}}); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	refus := ""
	var s passage.Suivi
	r.RouteHoraires(e, func(string) string { return refus }, map[string]*passage.Suivi{"batiments": &s, "banque": &s})
	lire := func() passage.Horaires {
		t.Helper()
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", "/reglage/horaires", nil))
		var h map[string]passage.Horaires
		if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil || len(h) != 1 {
			t.Fatal(w.Body.String())
		}
		return h["batiments"]
	}
	date := time.Now().Add(time.Hour)
	s.Fin(&date)
	if h := lire(); h.Dernier != nil || h.Prochain == nil || !date.Equal(*h.Prochain) {
		t.Fatal(h)
	}
	s.Debut()
	h := lire()
	if !h.EnCours || h.Dernier == nil || h.Prochain != nil {
		t.Fatal(h)
	}
	s.Debut()
	s.Fin(&date)
	s.Fin(&date)
	if v := lire(); v.EnCours || v.Dernier == nil || !h.Dernier.Equal(*v.Dernier) || v.Prochain == nil {
		t.Fatal(v)
	}
	refus = "pause"
	if v := lire(); v.Dernier == nil || v.Prochain != nil {
		t.Fatal(v)
	}
	refus = ""
	date = time.Now().Add(-time.Minute)
	s.Fin(&date)
	if lire().Prochain != nil {
		t.Fatal("échéance passée")
	}
}

func TestHorairesBanqueEtRapatriement(t *testing.T) {
	r := New(t.TempDir())
	r.vals["banque"]["actif"] = true
	e := echo.New()
	var banque, rapat passage.Suivi
	a := time.Now().Add(time.Hour)
	b := a.Add(time.Hour)
	banque.Fin(&a)
	rapat.Fin(&b)
	r.RouteHoraires(e, func(section string) string {
		if section != "banque" {
			t.Fatal(section)
		}
		return ""
	}, map[string]*passage.Suivi{"banque": &banque, Rapatriement: &rapat})
	for _, actif := range []bool{false, true} {
		r.vals["banque"]["rapat_actif"] = actif
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("GET", "/reglage/horaires", nil))
		var h map[string]passage.Horaires
		if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		v, ok := h[Rapatriement]
		if h["banque"].Prochain == nil || !a.Equal(*h["banque"].Prochain) || ok != actif ||
			(actif && (v.Prochain == nil || !b.Equal(*v.Prochain))) {
			t.Fatal(w.Body.String())
		}
	}
}
