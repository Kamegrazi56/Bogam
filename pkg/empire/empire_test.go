package empire

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

type simulation struct {
	exclus        string
	panne         bool
	chantier      ogame.ID
	stocks, couts int
}

func (s *simulation) Entier(_, cle string) int {
	return map[string]int{"mine_metal": 12, "mine_cristal": 6, "base_population": 5, "collecte": 4}[cle]
}
func (s *simulation) Texte(string, string) string { return s.exclus }
func (s *simulation) Actif(string) bool           { return true }
func (s *simulation) GetResourcesBuildings(ogame.CelestialID, ...wrapper.Option) (ogame.ResourcesBuildings, error) {
	if s.panne {
		return ogame.ResourcesBuildings{}, errors.New("indisponible")
	}
	return ogame.ResourcesBuildings{MetalMine: 10, CrystalMine: 6}, nil
}
func (s *simulation) GetFacilities(ogame.CelestialID, ...wrapper.Option) (ogame.Facilities, error) {
	return ogame.Facilities{AllianceDepot: 1}, nil
}
func (s *simulation) GetControlCenter(ogame.CelestialID) (wrapper.ControlCenter, error) {
	return wrapper.ControlCenter{Buildings: map[ogame.ID]wrapper.ControlCenterBuilding{4001: {Level: 3}}}, nil
}
func (s *simulation) NiveauxVie(_ ogame.CelestialID, tech bool) ([]wrapper.NiveauVie, error) {
	if tech {
		return []wrapper.NiveauVie{{ID: 14202, Nom: "Procédé", Niveau: 7}}, nil
	}
	return []wrapper.NiveauVie{{ID: 11101, Nom: "Secteur résidentiel", Niveau: 4}}, nil
}
func (s *simulation) ConstructionsBeingBuilt(ogame.CelestialID) (ogame.Constructions, error) {
	return ogame.Constructions{Building: ogame.Construction{ID: s.chantier}, LfBuilding: ogame.Construction{ID: 11101}}, nil
}
func (s *simulation) GetResourcesDetails(ogame.CelestialID) (ogame.ResourcesDetails, error) {
	s.stocks++
	var r ogame.ResourcesDetails
	r.Metal.Available = 80
	return r, nil
}
func (s *simulation) TechnologyDetails(_ ogame.CelestialID, id ogame.ID) (ogame.TechnologyDetails, error) {
	s.couts++
	if s.panne {
		return ogame.TechnologyDetails{}, errors.New("prix")
	}
	prix := int64(100)
	if id == 4001 {
		prix = 80
	}
	return ogame.TechnologyDetails{Price: ogame.Resources{Metal: prix}}, nil
}
func niveaux(s *simulation, plan *construire.Plan) map[ogame.ID]niveau {
	col := lire(context.Background(), s, construire.Planete{ID: 42, Coord: ogame.NewPlanetCoordinate(1, 2, 3)}, s, plan)
	m := map[ogame.ID]niveau{}
	for _, n := range col.Niveaux {
		m[n.ID] = n
	}
	return m
}
func TestEmpireObjectifs(t *testing.T) {
	s := &simulation{}
	m := niveaux(s, nil)
	if m[1].Valeur != 10 || m[1].Cible != 12 || m[1].Etat != "attente" || m[2].Cible != 0 || m[4001].Etat != "objectif" || m[11101].Etat != "cours" || m[14202].Valeur != 7 || m[34].Valeur != 1 || s.stocks != 1 || s.couts != 2 {
		t.Fatalf("niveaux %v, appels %+v", m, s)
	}
	if _, ok := m[ogame.LunarBaseID]; ok {
		t.Fatal("base lunaire sur une planète")
	}
	s.exclus = "1:2:3"
	if m = niveaux(s, nil); m[1].Cible != 0 || m[4001].Cible != 0 || m[11101].Etat != "cours" {
		t.Fatal(m)
	}
}
func TestEmpirePlan(t *testing.T) {
	s := &simulation{exclus: "1:2:3"}
	p := &construire.Plan{Etape: construire.EtapeEnCours, Demande: construire.Demande{ID: 1}, Cibles: []construire.CiblePlan{{ID: 42, Vers: 11}}}
	for _, tc := range []struct{ etat, attendu string }{{"prevue", "attente"}, {"en_route", "en_route"}, {"attente", "attente"}, {"ecartee", ""}, {"arretee", ""}, {"lancee", ""}} {
		p.Cibles[0].Etat = tc.etat
		if n := niveaux(s, p)[1]; n.Etat != tc.attendu {
			t.Errorf("%s donne %+v", tc.etat, n)
		}
	}
	p.Cibles[0].Etat = "attente"
	s.chantier = 1
	if n := niveaux(s, p)[1]; n.Etat != "cours" || n.Cible != 11 {
		t.Fatal(n)
	}
	s.chantier = 0
	p.Etape = construire.EtapeArrete
	if n := niveaux(s, p)[1]; n.Etat != "" {
		t.Fatal(n)
	}
}
func TestEmpireLecturePartielle(t *testing.T) {
	m := niveaux(&simulation{panne: true}, nil)
	if _, ok := m[1]; ok || m[4001].Etat != "objectif" || m[34].Valeur != 1 {
		t.Fatal(m)
	}
}
func TestEmpireRoutes(t *testing.T) {
	e := echo.New()
	Routes(e, func() *wrapper.OGame { return nil }, nil, nil, t.TempDir())
	for _, cas := range []struct {
		url, header string
		code        int
	}{{"/empire", "", 200}, {"/empire/api", "", 403}, {"/empire/api", "1", 503}, {"/empire/dernier", "", 403}, {"/empire/dernier", "1", 503}} {
		req := httptest.NewRequest("GET", cas.url, nil)
		req.Header.Set("X-Bogam", cas.header)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != cas.code || (cas.code == 200 && !strings.Contains(rec.Body.String(), `href="/empire" class="cur"`)) {
			t.Fatal(cas, rec.Code)
		}
	}
}

func TestEmpireDernierReleve(t *testing.T) {
	var cache memoire
	a, b := session{bot: new(wrapper.OGame)}, session{bot: new(wrapper.OGame)}
	liste := []entete{{ID: 42}, {ID: 99}}
	if len(cache.derniers(a, liste)) != 0 {
		t.Fatal("relevé avant le premier clic")
	}
	v := releve{colonne: colonne{Niveaux: []niveau{{ID: 1, Valeur: 12}}}}
	cache.noter(a, 42, v)
	cache.noter(a, 100, v)
	for i := 0; i < 2; i++ {
		dernier := cache.derniers(a, liste)
		if len(dernier) != 1 || dernier[42].Niveaux[0].Valeur != 12 {
			t.Fatal(dernier)
		}
	}
	if len(cache.derniers(b, liste)) != 0 {
		t.Fatal("relevé partagé entre comptes")
	}
	cache.noter(a, 42, releve{colonne: colonne{Niveaux: []niveau{{ID: 1, Valeur: 13}}}})
	if cache.derniers(a, liste)[42].Niveaux[0].Valeur != 13 {
		t.Fatal("ancien niveau après actualisation")
	}
	cache.noter(b, 99, v)
	if len(cache.derniers(a, liste)) != 0 {
		t.Fatal("session précédente conservée")
	}
}

func TestEmpirePersistance(t *testing.T) {
	dir := t.TempDir()
	a := session{new(wrapper.OGame), "https://s1-fr.ogame.gameforge.com/123"}
	cache := memoire{dossier: dir}
	v := releve{colonne: colonne{Niveaux: []niveau{{ID: 1, Valeur: 12, Cible: 14, Source: "Réglages"}}, Indisponibles: []string{"installations"}}, Date: time.Now().UTC()}
	cache.noter(a, 42, v)
	cache.noter(a, 43, v)
	cache.noter(a, 44, v)
	v.Niveaux = []niveau{{ID: 1, Valeur: 13, Cible: 14, Source: "Réglages"}}
	cache.noter(a, 42, v)
	if err := os.WriteFile(cache.fichier(43), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	liste := []entete{{ID: 42}, {ID: 43}, {ID: 99}}
	apres := memoire{dossier: dir}
	reconnexion := session{new(wrapper.OGame), a.compte}
	if got := apres.derniers(reconnexion, liste); !reflect.DeepEqual(got, map[int64]releve{42: v}) {
		t.Fatalf("restauration : %+v", got)
	}
	for _, cle := range []string{"", "https://s1-fr.ogame.gameforge.com/124", "https://s2-fr.ogame.gameforge.com/123"} {
		autre := session{new(wrapper.OGame), cle}
		if len(apres.derniers(autre, liste)) != 0 {
			t.Fatal("relevé partagé", cle)
		}
	}
}

func TestEmpireEchecSauvegarde(t *testing.T) {
	dir := t.TempDir()
	cache := memoire{dossier: dir}
	a := session{new(wrapper.OGame), "serveur/123"}
	v := releve{colonne: colonne{Niveaux: []niveau{{ID: 1, Valeur: 12}}}, Date: time.Now().UTC()}
	// Un fichier à la place du dossier bloque la sauvegarde même en tant que root.
	if err := os.WriteFile(filepath.Join(dir, "empire"), []byte("intact"), 0600); err != nil {
		t.Fatal(err)
	}
	cache.noter(a, 42, v)
	if got := cache.derniers(a, []entete{{ID: 42}}); !reflect.DeepEqual(got[42], v) {
		t.Fatal("relevé perdu en mémoire")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "empire")); err != nil || string(data) != "intact" {
		t.Fatal("fichier existant modifié", err)
	}
}
