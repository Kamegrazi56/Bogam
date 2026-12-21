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

func (p testParam) Actif(string) bool { return p.actif }
func (testParam) Texte(_, cle string) string {
	if cle == "missions" {
		return "*"
	}
	return "6:440:14"
}
func (testParam) Entier(_, cle string) int {
	if cle == "scans_par_jour" {
		return 1
	}
	return 0
}

type testPlanete struct{ wrapper.Celestial }

func (testPlanete) GetID() ogame.CelestialID { return 1 }

type testJeu struct {
	activated  int64
	actions    []string
	missions   []wrapper.OrionMission
	livraisons []wrapper.OrionDelivery
}

func (j *testJeu) GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error) {
	return testPlanete{}, nil
}
func (j *testJeu) GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error) {
	return j.missions, nil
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
	return ogame.Fleet{}, nil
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
	noms string
}

func (p *autorisationsTest) Texte(s, cle string) string {
	if cle == "missions" {
		return p.noms
	}
	return p.testParam.Texte(s, cle)
}
func TestOrionAutorisations(t *testing.T) {
	p := &autorisationsTest{testParam{true}, ""}
	j := &testJeu{}
	task := New(t.TempDir(), p, func() Jeu { return j }, func() bool { return false })
	passage := func() { t.Helper(); require.NoError(t, task.controler()) }
	passage()
	require.Empty(t, j.actions)
	p.noms = "Métal;Livraison cristal"
	require.False(t, task.autorise("Livraison"))
	require.False(t, task.autorise(""))
	require.True(t, task.autorise(" LIVRAISON  cristal "))
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Name: "Autre"}, {ID: 2, Name: "Métal"}}
	passage()
	require.Equal(t, int64(2), j.activated)
	j.missions = []wrapper.OrionMission{{ID: 3, Name: "Métal", CanSend: true}}
	p.noms = "Livraison cristal"
	passage()
	require.Equal(t, []string{"activation"}, j.actions)
	p.noms = "Métal"
	passage()
	p.noms = ""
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
