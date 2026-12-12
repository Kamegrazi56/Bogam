package habillage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestHabillerRemplaceLesMarqueurs(t *testing.T) {
	modele := "<head></head><style>" + MarqueStyle + "</style><body>" + MarqueBarre + "</body>"
	h := Habiller(modele, "/journal")
	if strings.Contains(h, MarqueStyle) || strings.Contains(h, MarqueBarre) {
		t.Fatal("un marqueur n'a pas été remplacé")
	}
	if !strings.Contains(h, "--fond:#080C12") || !strings.Contains(h, `<header class="haut">`) {
		t.Fatal("style ou barre absents")
	}
	if !strings.Contains(h, `rel="icon"`) || !strings.Contains(h, "Chakra Petch") {
		t.Fatal("favicon officiel ou police de la charte absents")
	}
	for _, m := range []string{".duree{", ".duree-part{", ".duree-u{", "user-select:none"} {
		if !strings.Contains(h, m) {
			t.Errorf("style commun sans %q", m)
		}
	}
}

func TestBarreMetEnAvantLaPageCourante(t *testing.T) {
	for _, o := range onglets {
		b := Barre(o.href)
		if strings.Count(b, `aria-current="page"`) != 1 {
			t.Errorf("%s : un seul onglet doit être courant", o.href)
		}
		if !strings.Contains(b, `<a href="`+o.href+`" class="cur" aria-current="page">`) {
			t.Errorf("%s : onglet courant non marqué", o.href)
		}
	}
	if n := strings.Count(Barre("/"), `href="/`); n < len(onglets) {
		t.Errorf("%d liens, %d onglets attendus", n, len(onglets))
	}
}

func TestPasDAccentGraveDansLeStyleEtLaBarre(t *testing.T) {
	if strings.Contains(css+script+Barre(""), "`") {
		t.Fatal("accent grave interdit : ces textes sont inclus dans des pages écrites entre accents graves")
	}
}

func TestBarreAUnBoutonOnOffDeLaMemeForme(t *testing.T) {
	b := Barre("/jeu")
	if !strings.Contains(b, `id="onoff"`) || !strings.Contains(b, "/pause/api") {
		t.Fatal("la barre doit avoir le bouton On/Off relié à /pause/api")
	}
	// Onglets, bouton On/Off et bulle d'état partagent le même arrondi (--forme-haut) : aucune forme à part.
	if strings.Contains(css, "border-radius:999px") {
		t.Fatal("la bulle d'état ne doit plus avoir sa propre forme (pilule)")
	}
	if n := strings.Count(css, "border-radius:var(--forme-haut)"); n != 2 {
		t.Fatalf("onglets et bulles/bouton doivent utiliser --forme-haut, trouvé %d règles", n)
	}
	if strings.Contains(css, ".onoff.on") || strings.Contains(css, ".onoff.off") {
		t.Fatal("les classes on/off entrent en conflit avec button.on du style commun")
	}
}

func TestPolicesEtIconesEmbarquees(t *testing.T) {
	e := echo.New()
	Routes(e)

	for _, f := range []string{
		"chakra-petch-600-latin.woff2",
		"chakra-petch-700-latin.woff2",
		"ibm-plex-sans-latin.woff2",
		"jetbrains-mono-latin.woff2",
	} {
		req := httptest.NewRequest(http.MethodGet, "/habillage/polices/"+f, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "font/woff2" || rec.Body.Len() < 1000 {
			t.Fatalf("police %s : code=%d type=%q len=%d", f, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	}
	for _, bad := range []string{"../habillage.go", "inconnue.woff2", "LICENCES.txt"} {
		req := httptest.NewRequest(http.MethodGet, "/habillage/polices/"+bad, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("chemin refusé %s : code=%d", bad, rec.Code)
		}
	}

	svg := Icone("nav-reglage", 24)
	if !strings.Contains(svg, `width="24" height="24"`) || !strings.Contains(svg, `aria-hidden="true"`) {
		t.Fatalf("icône 24 px invalide : %s", svg)
	}
}
