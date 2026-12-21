package orion

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

type testParam struct{ actif bool }

func (p testParam) Actif(string) bool        { return p.actif }
func (testParam) Texte(_, _ string) string   { return "6:440:14" }
func (testParam) Booleen(_, cle string) bool { return cle == "livraisons_jce" }
func (testParam) Entier(_, cle string) int {
	if cle == "scans_par_jour" || cle == "orion" {
		return 1
	}
	return 0
}

type testPlanete struct{ wrapper.Celestial }

func (testPlanete) GetID() ogame.CelestialID { return 1 }

type testJeu struct {
	erreurRetrait error
	retraitID     int64
	flottes       []ogame.Fleet
	erreurFlottes error
	slotsPris     int64
	activated     int64
	actions       []string
	missions      []wrapper.OrionMission
	livraisons    []wrapper.OrionDelivery
}

func (j *testJeu) GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error) {
	return testPlanete{}, nil
}
func (j *testJeu) GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error) {
	return j.missions, nil
}
func (j *testJeu) GetOrionOffers(ogame.CelestialID) ([]wrapper.OrionOffer, error) {
	return []wrapper.OrionOffer{{Group: "combats_jce", Name: "Sauvetage"}}, nil
}
func (j *testJeu) GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error) {
	return j.livraisons, nil
}
func (j *testJeu) ServerTime() (time.Time, error) { return time.Now(), nil }
func (j *testJeu) ScanOrion(_ ogame.CelestialID, reserve func() (bool, error)) error {
	allowed, err := reserve()
	if err != nil || !allowed {
		return err
	}
	j.actions = append(j.actions, "scan")
	return nil
}
func (j *testJeu) ActivateOrionDelivery(_ ogame.CelestialID, id int64, _ int64, _ func(string) bool) error {
	j.activated = id
	j.actions = append(j.actions, "activation")
	return nil
}
func (j *testJeu) SendOrionDelivery(ogame.CelestialID, int64, func(string) bool) (ogame.Fleet, error) {
	j.actions = append(j.actions, "envoi")
	f := ogame.Fleet{ID: 99, Mission: ogame.VisitAnomaly, BackTime: time.Now().Add(time.Hour)}
	j.flottes = []ogame.Fleet{f}
	return f, nil
}
func (j *testJeu) GetFleets(...wrapper.Option) ([]ogame.Fleet, ogame.Slots, error) {
	return j.flottes, ogame.Slots{Total: 10, InUse: j.slotsPris}, j.erreurFlottes
}
func (j *testJeu) CollectOrionDelivery(ogame.CelestialID, int64, int64) error {
	j.actions = append(j.actions, "retrait")
	return nil
}

func TestOrionCycle(t *testing.T) {
	j := &testJeu{}
	repos := true
	tache := New(t.TempDir(), testParam{actif: true}, func() Jeu { return j }, func() bool { return repos })
	require.NoError(t, tache.controler())
	require.Empty(t, j.actions)
	repos = false
	require.NoError(t, tache.controler())
	require.NoError(t, tache.controler())
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Level: 5, RewardLithiumCost: 200}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2, CanSend: true}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2}}
	require.NoError(t, tache.controler())
	j.missions[0].CanCollect = true
	require.NoError(t, tache.controler())
	require.Equal(t, []string{"scan", "activation", "envoi", "retrait"}, j.actions)
}

type testSelection struct {
	testParam
	texte string
}

func (p testSelection) Texte(string, string) string { return p.texte }

type testSelectionJeu struct{ testJeu }
type testPlaneteID struct {
	wrapper.Celestial
	id ogame.CelestialID
}

func (c testPlaneteID) GetID() ogame.CelestialID { return c.id }

func (testSelectionJeu) GetCachedCelestial(v wrapper.IntoCelestial) (wrapper.Celestial, error) {
	coord := v.(ogame.Coordinate)
	if coord.System < 10 {
		return testPlaneteID{id: ogame.CelestialID(coord.System)}, nil
	}
	return nil, nil
}

func TestOrionChoisitUnDepartCoche(t *testing.T) {
	j := &testSelectionJeu{}
	param := testSelection{texte: "1:2:3 ; 1:4:3 ; 1:500:3 ; 1:6:3 lune ; 1:2:3"}
	tache := New(t.TempDir(), param, func() Jeu { return j }, func() bool { return false })
	for i := 0; i < 10; i++ {
		require.Contains(t, []ogame.CelestialID{2, 4}, tache.choisirDepart(j))
	}
	tache.departEnCours = 4
	require.EqualValues(t, 4, tache.choisirDepart(j))
	param.texte = "1:2:3"
	tache.param = param
	require.EqualValues(t, 2, tache.choisirDepart(j))
	require.Zero(t, tache.departEnCours)
}

func TestQuotaOrionSurvitAuRedemarrage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orion-scans.json")
	day := time.Date(2026, 12, 17, 23, 59, 0, 0, time.FixedZone("jeu", 3600))
	ok, err := reserveScan(path, day, 0)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = reserveScan(path, day, 1)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = reserveScan(path, day, 1)
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = reserveScan(path, day.Add(time.Minute), 1)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = reserveScan(path, day, 1)
	require.Error(t, err)
	require.False(t, ok)
}

type autorisationsTest struct {
	testParam
	choix map[string]bool
}

func (p autorisationsTest) Booleen(_, cle string) bool { return p.choix[cle] }

func TestOrionAutorisations(t *testing.T) {
	p := autorisationsTest{testParam{true}, map[string]bool{"combats_jce": true, "combats_jcj": true, "livraisons_jcj": true}}
	j := &testJeu{}
	task := New(t.TempDir(), p, func() Jeu { return j }, func() bool { return false })
	passage := func() { t.Helper(); require.NoError(t, task.controler()) }
	passage()
	j.livraisons = []wrapper.OrionDelivery{{ID: 2, Name: "Livraison encore inconnue"}}
	passage()
	require.Empty(t, j.actions)
	p.choix["livraisons_jce"] = true
	passage()
	require.Equal(t, int64(2), j.activated)
	j.missions = []wrapper.OrionMission{{ID: 3, Name: "Autre libellé", CanSend: true}}
	p.choix["livraisons_jce"] = false
	passage()
	require.Equal(t, []string{"activation"}, j.actions)
	p.choix["livraisons_jce"] = true
	passage()
	p.choix["livraisons_jce"] = false
	j.missions[0].CanCollect = true
	passage()
	require.Equal(t, []string{"activation", "envoi", "retrait"}, j.actions)
}

func TestOrionLectureSansScan(t *testing.T) {
	j := &testJeu{livraisons: []wrapper.OrionDelivery{{Name: "Métal"}, {Name: "Métal "}, {Name: "Cristal"}}}
	task := New(t.TempDir(), testParam{}, func() Jeu { return j }, func() bool { return false })
	e := echo.New()
	task.Routes(e)
	req := httptest.NewRequest("POST", "/reglage/orion/livraisons?origine=1:2:3", nil)
	req.Header.Set("X-Bogam", "1")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `["Cristal","Métal"]`, w.Body.String())
	require.Empty(t, j.actions)
}

func TestOrionCatalogueSansScan(t *testing.T) {
	j := &testJeu{}
	task := New(t.TempDir(), testParam{}, func() Jeu { return j }, func() bool { return false })
	e := echo.New()
	task.Routes(e)
	req := httptest.NewRequest("POST", "/reglage/orion/missions?origine=1:2:3", nil)
	req.Header.Set("X-Bogam", "1")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `[{"nom":"Sauvetage","groupe":"combats_jce"}]`, w.Body.String())
	require.Empty(t, j.actions)
}

func (*testJeu) Distance(a, b ogame.Coordinate) int64 {
	return wrapper.Distance(a, b, 9, 499, 0, false, false)
}
func (*testJeu) CheckOrionDeparture(ogame.CelestialID, wrapper.OrionDelivery) error { return nil }

func TestOrionPrioriteDistance(t *testing.T) {
	j := &testSelectionJeu{}
	task := New(t.TempDir(), testSelection{texte: "1:2:3;1:4:3"}, func() Jeu { return j }, func() bool { return false })
	var essais []ogame.CelestialID
	cible := ogame.NewPlanetCoordinate(1, 5, 3)
	err := task.avecDepart(j, cible, func(id ogame.CelestialID) error {
		essais = append(essais, id)
		if id == 4 {
			return wrapper.ErrOrionDeparture
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []ogame.CelestialID{4, 2}, essais)
	require.EqualValues(t, 2, task.departEnCours)
	essais = nil
	require.Error(t, task.avecDepart(j, cible, func(id ogame.CelestialID) error { essais = append(essais, id); return ogame.ErrAllSlotsInUse }))
	require.Equal(t, []ogame.CelestialID{4}, essais)
}

func TestOrionRepriseDepuisAutrePlanete(t *testing.T) {
	j := &testSelectionJeu{}
	j.missions = []wrapper.OrionMission{{ID: 7, Origin: ogame.NewPlanetCoordinate(1, 4, 3)}}
	task := New(t.TempDir(), testSelection{testParam{true}, "1:2:3;1:4:3"}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, task.controler())
	require.EqualValues(t, 4, task.departEnCours)
	require.Empty(t, j.actions)
	j.missions[0].CanCollect = true
	require.NoError(t, task.controler())
	require.Equal(t, []string{"retrait"}, j.actions)
}

func TestOrionRetraitPlaneteAvantDepart(t *testing.T) {
	j := &testSelectionJeu{}
	param := testSelection{testParam{true}, "1:2:3;1:4:3"}
	task := New(t.TempDir(), &param, func() Jeu { return j }, func() bool { return false })
	autorise := task.autorisationDepart(j, 4)
	require.True(t, autorise("Cristal"))
	param.texte = "1:2:3"
	require.False(t, autorise("Cristal"))
}

func (j *testJeu) CollectTrackedOrionDelivery(origin ogame.CelestialID, id int64, before func() error) (bool, error) {
	for _, m := range j.missions {
		if m.ID == id && m.CanCollect {
			if err := before(); err != nil {
				return false, err
			}
			j.retraitID = id
			j.actions = append(j.actions, "retrait")
			return j.erreurRetrait == nil, j.erreurRetrait
		}
	}
	return false, nil
}

type zeroSlots struct{ testParam }

func (zeroSlots) Entier(s, k string) int {
	if s == "slots" {
		return 0
	}
	return 1
}
func TestSlotsOrion(t *testing.T) {
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 2, CanSend: true}}}
	tache := New(t.TempDir(), zeroSlots{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, tache.controler())
	require.Empty(t, j.actions)
}
