package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/labstack/echo/v4"
)

func TestTableau(t *testing.T) {
	dir := t.TempDir()
	r := reglage.New(dir)
	suivis := map[string]*passage.Suivi{}
	v := reglage.Valeurs{}
	for i, k := range []string{"expeditions", "recherches", "batiments", "debris", "farm", "defense", "cargos", "colonisation"} {
		v[k] = map[string]any{reglage.CleActif: i != 6}
		s := new(passage.Suivi)
		date := time.Now().Add(time.Duration(7-i) * time.Hour)
		s.Fin(&date)
		suivis[k] = s
	}
	if err := r.Enregistrer(v); err != nil {
		t.Fatal(err)
	}
	suivis["expeditions"].Debut()
	e := echo.New()
	j := journal.New()
	j.MasquerValeur("motsecret")
	j.Write([]byte("ancienne\nmotsecret\n"))
	tableau(e, r, j, sommeil.New(r, nil), pause.New(dir), func(k string) string {
		if k == "defense" {
			return "refus"
		}
		return ""
	}, suivis, nil, func() *construire.Plan { return nil })
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest("GET", "/compte/tableau", nil))
	var b bilan
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.Actives != 7 || len(b.EnCours) != 1 || b.EnCours[0] != "Expéditions" || len(b.Suite) != 3 || b.Suite[0].Nom != "Farm (attaques de ressources)" || !b.Suite[1].Date.Before(b.Suite[2].Date) || b.Sommeil != "Désactivé" {
		t.Fatalf("%+v", b)
	}
	if len(b.Activite) != 2 || b.Activite[0].Texte == "motsecret" || b.Activite[1].Texte != "ancienne" {
		t.Fatal(b.Activite)
	}
}

func TestDepensesTableau(t *testing.T) {
	r := reglage.New(t.TempDir())
	if err := r.Enregistrer(reglage.Valeurs{"recherches": {"actif": true}, "banque": {"actif": true}}); err != nil {
		t.Fatal(err)
	}
	s := map[string]*passage.Suivi{"recherches": {}, "batiments": {}}
	s["batiments"].Depense(1, passage.EnAttente)
	if d := bilanDepenses(r, s, nil); !d.Banque || len(d.Incomplet) != 1 || len(d.Attente) != 0 {
		t.Fatal(d)
	}
	s["recherches"].Depense(0, passage.EnAttente)
	plan := &construire.Plan{Etape: construire.EtapeEnCours, Cibles: []construire.CiblePlan{{Etat: construire.CibleAttente}, {Etat: construire.CibleEnRoute}}}
	if d := bilanDepenses(r, s, plan); len(d.Attente) != 2 || len(d.Incomplet) != 0 {
		t.Fatal(d)
	}
	s["recherches"].Depense(0, passage.Aucune)
	plan.Cibles[0].Etat = construire.CibleLancee
	plan.Cibles[1].Etat = construire.CibleArretee
	if d := bilanDepenses(r, s, plan); len(d.Attente)+len(d.Incomplet) != 0 {
		t.Fatal(d)
	}
}
