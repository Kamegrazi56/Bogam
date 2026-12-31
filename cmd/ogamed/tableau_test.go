package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/alaingilbert/ogame/pkg/wrapper"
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

func TestDepensesGrilleSeizePlanetes(t *testing.T) {
	r := reglage.New(t.TempDir())
	if err := r.Enregistrer(reglage.Valeurs{"batiments": {"actif": true}, "vaisseaux": {"actif": true}, "cargos": {"actif": true}}); err != nil {
		t.Fatal(err)
	}
	suivis := map[string]*passage.Suivi{"batiments": {}, "vaisseaux": {}, "cargos": {}, "recherches": {}}
	mine := passage.Objectif{Astre: 1, ID: 1, Nom: "Mine", Niveau: true, Acquis: 32, Cible: 35}
	suivis["batiments"].Objectifs(1, []passage.Objectif{mine})
	suivis["batiments"].Objectifs(99, []passage.Objectif{{Astre: 99, ID: 41, Nom: "Base lunaire", Niveau: true, Cible: 3}})
	suivis["recherches"].Objectifs(0, []passage.Objectif{{Astre: 2, ID: 122, Cible: 15}})
	suivis["vaisseaux"].Objectifs(0, []passage.Objectif{{Astre: 1, ID: 203, Cible: 200, Acquis: 180}})
	suivis["cargos"].Objectifs(0, []passage.Objectif{{Astre: 1, ID: 203, Cible: 190, Acquis: 180}})
	plan := &construire.Plan{Etape: construire.EtapeEnCours, Demande: construire.Demande{ID: 1, Nom: "Mine"}, Cibles: []construire.CiblePlan{{ID: 1, De: 32, Vers: 33, Etat: construire.CibleAttente}, {ID: 3, De: 32, Vers: 33, Etat: construire.CibleEnRoute}, {ID: 4, De: 32, Vers: 33, Etat: construire.CibleLancee}}}
	var ps []wrapper.Planet
	for i := 1; i <= 16; i++ {
		ps = append(ps, wrapper.Planet{Planet: ogame.Planet{ID: ogame.PlanetID(i), Coordinate: ogame.NewPlanetCoordinate(1, int64(i), 8)}})
	}
	ps[0].Moon = &wrapper.Moon{Moon: ogame.Moon{ID: 99}}
	d := bilanDepenses(r, suivis, plan)
	d.regrouper(ps)
	if len(d.Planetes) != 16 || d.Planetes[0].Coord != "[1:1:8]" {
		t.Fatal(d.Planetes)
	}
	liste := d.Planetes[0].Objectifs
	if len(liste) != 3 || liste[0].Cible != 35 || liste[1].Cible != 200 || !liste[2].Lune {
		t.Fatal(liste)
	}
	if len(d.Planetes[1].Objectifs) != 0 || len(d.Planetes[3].Objectifs) != 0 || len(d.Planetes[2].Objectifs) != 1 || d.Planetes[2].Objectifs[0].Motif != "Livraison en route" {
		t.Fatal(d.Planetes)
	}
}
