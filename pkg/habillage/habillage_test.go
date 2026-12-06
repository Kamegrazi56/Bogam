package habillage

import (
	"strings"
	"testing"
)

func TestHabillerRemplaceLesMarqueurs(t *testing.T) {
	modele := "<style>" + MarqueStyle + "</style><body>" + MarqueBarre + "</body>"
	h := Habiller(modele, "/journal")
	if strings.Contains(h, MarqueStyle) || strings.Contains(h, MarqueBarre) {
		t.Fatal("un marqueur n'a pas été remplacé")
	}
	if !strings.Contains(h, "--fond:") || !strings.Contains(h, `<header class="haut">`) {
		t.Fatal("style ou barre absents")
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
