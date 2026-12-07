package journal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestLignesGardeesEtCouleursRetirees(t *testing.T) {
	j := New()
	fmt.Fprint(j, "\x1b[36mINFO\x1b[0m [a.go:1] bonjour\npartiel")
	if l := j.Depuis(0); len(l) != 1 || l[0].Texte != "INFO [a.go:1] bonjour" {
		t.Fatalf("lignes = %+v", l)
	}
	fmt.Fprint(j, " fin\n\n")
	l := j.Depuis(0)
	if len(l) != 2 || l[1].Texte != "partiel fin" {
		t.Fatalf("lignes = %+v", l)
	}
	if r := j.Depuis(l[0].N); len(r) != 1 || r[0].N != l[1].N {
		t.Fatalf("depuis = %+v", r)
	}
}

func TestSecretsMasques(t *testing.T) {
	j := New()
	j.MasquerValeur("MonSuperMot2Passe")
	j.MasquerValeur("ab") // trop court : ignoré
	fmt.Fprintln(j, "login avec MonSuperMot2Passe ok ab")
	fmt.Fprintln(j, "Authorization: Bearer abcdef123456")
	fmt.Fprintln(j, "password=hunter22 user=moi")
	fmt.Fprintln(j, "jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig_nature-x fin")
	var tout []string
	for _, l := range j.Depuis(0) {
		tout = append(tout, l.Texte)
	}
	s := strings.Join(tout, "\n")
	for _, interdit := range []string{"MonSuperMot2Passe", "abcdef123456", "hunter22", "eyJhbGci"} {
		if strings.Contains(s, interdit) {
			t.Errorf("%q visible dans le journal :\n%s", interdit, s)
		}
	}
	if !strings.Contains(s, "user=moi") || !strings.Contains(s, " ab") {
		t.Errorf("texte normal abîmé :\n%s", s)
	}
}

func TestLimiteDeLignes(t *testing.T) {
	j := New()
	j.max = 5
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(j, "ligne %d\n", i)
	}
	l := j.Depuis(0)
	if len(l) != 5 || l[0].Texte != "ligne 8" || l[4].N != 12 {
		t.Fatalf("lignes = %+v", l)
	}
}

func TestRoutes(t *testing.T) {
	j := New()
	e := echo.New()
	j.Routes(e)
	fmt.Fprintln(j, "INFO un")
	fmt.Fprintln(j, "INFO deux")
	do := func(m, u string, h map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(m, u, nil)
		for k, v := range h {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w
	}
	if w := do("GET", "/journal", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Journal") {
		t.Fatalf("page : %d", w.Code)
	}
	if w := do("GET", "/journal", nil); !strings.Contains(w.Body.String(), "timeZone:'Europe/Paris'") {
		t.Fatal("l'heure de chaque ligne doit être affichée à l'heure de Paris")
	}
	if w := do("GET", "/journal", nil); !strings.Contains(w.Body.String(), ".reverse().forEach") || !strings.Contains(w.Body.String(), "z.prepend(f)") {
		t.Fatal("la page doit afficher le plus récent en haut (lignes inversées)")
	}
	var rep reponse
	w := do("GET", "/journal/api?depuis=1", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil || len(rep.Lignes) != 1 || rep.Dernier != 2 {
		t.Fatalf("api : %s", w.Body.String())
	}
	w = do("GET", "/journal/api?depuis=2", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if len(rep.Lignes) != 0 || rep.Dernier != 2 || !strings.Contains(w.Body.String(), `"lignes":[]`) {
		t.Fatalf("api vide : %s", w.Body.String())
	}
	if w := do("POST", "/journal/api/vider", nil); w.Code != http.StatusForbidden || len(j.Depuis(0)) != 2 {
		t.Fatalf("vider sans en-tête : %d", w.Code)
	}
	if w := do("POST", "/journal/api/vider", map[string]string{"X-Bogam": "1"}); w.Code != 200 || len(j.Depuis(0)) != 0 {
		t.Fatalf("vider : %d", w.Code)
	}
}
