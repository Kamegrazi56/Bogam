package reglage

import (
	"net/http/httptest"
	"testing"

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
