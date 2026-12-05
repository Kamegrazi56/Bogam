package pause

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPauseSauvegardeEtRelit(t *testing.T) {
	dir := t.TempDir()
	p := New(dir)
	if p.EnPause() {
		t.Fatal("pas de pause au départ")
	}
	ch, err := p.Mettre(true, "moi")
	if err != nil || !ch {
		t.Fatalf("Mettre(true) = %v, %v", ch, err)
	}
	if ch, _ := p.Mettre(true, "moi"); ch {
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
	if ch, err := q.Mettre(false, "moi"); err != nil || !ch {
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
	_, _ = p.Mettre(true, "x")
	if !f() {
		t.Fatal("la pause compte")
	}
	if !p.OuDort(nil)() {
		t.Fatal("dort nil accepté")
	}
}
