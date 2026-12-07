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
