package construire

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

func requete(e *echo.Echo, methode, chemin, corps string, entetes map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(methode, chemin, strings.NewReader(corps))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range entetes {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

var ouiBogam = map[string]string{"X-Bogam": "1"}

func TestPageEtEtat(t *testing.T) {
	c := New(t.TempDir(), nil)
	e := echo.New()
	c.Routes(e)

	w := requete(e, http.MethodGet, "/construire", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Construire") || !strings.Contains(w.Body.String(), `class="cur"`) {
		t.Errorf("page : %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "ne lance rien") {
		t.Error("la page doit dire qu'elle ne lance rien dans le jeu")
	}
	for _, m := range []string{`class="duree"`, `class="duree-part"`, `class="duree-u"`, `id="rh"`, `aria-label="Nouvel essai (heures)"`} {
		if !strings.Contains(w.Body.String(), m) {
			t.Errorf("page /construire sans %q", m)
		}
	}

	var s etatJSON
	w = requete(e, http.MethodGet, "/construire/api", "", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || w.Code != 200 {
		t.Fatalf("état : %v %d", err, w.Code)
	}
	if s.Connecte || s.EnCours || s.Resultat != nil || s.Parametres != ParDefaut() {
		t.Errorf("état initial inattendu : %+v", s)
	}
}

func TestParametres(t *testing.T) {
	dir := t.TempDir()
	c := New(dir, nil)
	e := echo.New()
	c.Routes(e)
	corps := `{"tauxMetal":3,"tauxCristal":1.5,"tauxDeuterium":1}`

	if w := requete(e, http.MethodPost, "/construire/api/parametres", corps, nil); w.Code != http.StatusForbidden {
		t.Errorf("sans X-Bogam : %d (403 attendu)", w.Code)
	}
	for nom, mauvais := range map[string]string{
		"illisible": `pas du json`,
		"nul":       `{"tauxMetal":3,"tauxCristal":0,"tauxDeuterium":1}`,
		"négatif":   `{"tauxMetal":-3,"tauxCristal":2,"tauxDeuterium":1}`,
		"absent":    `{}`,
	} {
		if w := requete(e, http.MethodPost, "/construire/api/parametres", mauvais, ouiBogam); w.Code != http.StatusBadRequest {
			t.Errorf("%s : %d (400 attendu)", nom, w.Code)
		}
	}
	if c.params != ParDefaut() {
		t.Errorf("des taux refusés ne doivent rien changer : %+v", c.params)
	}
	if w := requete(e, http.MethodPost, "/construire/api/parametres", corps, ouiBogam); w.Code != 200 {
		t.Fatalf("taux valides : %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "construire.json")); err != nil {
		t.Fatal("les taux doivent être enregistrés :", err)
	}
	// Après un redémarrage, les taux sont retrouvés.
	c2 := New(dir, nil)
	if err := c2.Charger(); err != nil || c2.params.TauxCristal != 1.5 {
		t.Errorf("relecture : %v %+v", err, c2.params)
	}
	// Un fichier abîmé est signalé et les valeurs par défaut restent.
	if err := os.WriteFile(filepath.Join(dir, "construire.json"), []byte(`{"tauxMetal":-1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c3 := New(dir, nil)
	if err := c3.Charger(); err == nil || c3.params != ParDefaut() {
		t.Errorf("fichier invalide : %v %+v", err, c3.params)
	}
}

func TestCalculer(t *testing.T) {
	var jeu Jeu
	c := New(t.TempDir(), func() Jeu { return jeu })
	e := echo.New()
	c.Routes(e)

	if w := requete(e, http.MethodPost, "/construire/api/calculer", "{}", nil); w.Code != http.StatusForbidden {
		t.Errorf("sans X-Bogam : %d (403 attendu)", w.Code)
	}
	if w := requete(e, http.MethodPost, "/construire/api/calculer", "{}", ouiBogam); w.Code != http.StatusConflict {
		t.Errorf("robot non connecté : %d (409 attendu)", w.Code)
	}

	jeu = jeuDeBase()
	if w := requete(e, http.MethodPost, "/construire/api/calculer", "{}", ouiBogam); w.Code != 200 {
		t.Fatalf("calcul : %d %s", w.Code, w.Body.String())
	}
	var s etatJSON
	for i := 0; i < 200; i++ {
		w := requete(e, http.MethodGet, "/construire/api", "", nil)
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if !s.EnCours && s.Resultat != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s.EnCours || s.Resultat == nil || len(s.Resultat.Lignes) == 0 || s.Erreur != "" || !s.Connecte {
		t.Fatalf("résultat attendu : %+v", s)
	}
	// Le JSON envoyé à la page porte les noms attendus par le script de la page.
	w := requete(e, http.MethodGet, "/construire/api", "", nil)
	for _, champ := range []string{`"coutEq"`, `"gainJourEq"`, `"amortissement"`, `"planeteNom"`, `"nonClasses"`, `"parametres"`} {
		if !strings.Contains(w.Body.String(), champ) {
			t.Errorf("champ %s absent du JSON", champ)
		}
	}
}

func TestCalculerRefuseSiDejaEnCours(t *testing.T) {
	c := New(t.TempDir(), func() Jeu { return jeuDeBase() })
	c.enCours = true
	if err := c.demarrer(); err == nil || !strings.Contains(err.Error(), "déjà en cours") {
		t.Errorf("deux calculs en même temps : %v", err)
	}
}

func TestCalculErreurMontreeALaPage(t *testing.T) {
	c := New(t.TempDir(), func() Jeu { return &jeuFaux{} }) // aucune planète
	if err := c.demarrer(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		if s := c.etatJSON(); !s.EnCours {
			if s.Erreur == "" || s.Resultat != nil {
				t.Errorf("l'erreur doit être dite : %+v", s)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("le calcul ne s'est pas terminé")
}
