package orion

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/stretchr/testify/require"
)

type testParam struct{ actif bool }

func (p testParam) Actif(string) bool         { return p.actif }
func (testParam) Texte(string, string) string { return "6:440:14" }
func (testParam) Entier(_, cle string) int {
	return map[string]int{"niveau": 10, "portee": 10, "grands": 5, "plafond_scan": 100, "plafond_retrait": 500}[cle]
}

type testPlanete struct{ wrapper.Celestial }

func (testPlanete) GetID() ogame.CelestialID { return 1 }

type testJeu struct {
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
func (j *testJeu) ScanOrion(ogame.CelestialID, int64, int64, int64) error {
	j.actions = append(j.actions, "scan")
	return nil
}
func (j *testJeu) ActivateOrionDelivery(ogame.CelestialID, int64, int64) error {
	j.actions = append(j.actions, "activation")
	return nil
}
func (j *testJeu) SendOrionDelivery(ogame.CelestialID, int64, int64, int64) (ogame.Fleet, error) {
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
	tache := New(testParam{actif: true}, func() Jeu { return j }, func() bool { return repos })
	require.NoError(t, tache.controler())
	require.Empty(t, j.actions)
	repos = false
	require.NoError(t, tache.controler())
	require.NoError(t, tache.controler())
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Level: 5, RewardLithiumCost: 200}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2, Level: 5, CanSend: true}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2, Level: 5}}
	require.NoError(t, tache.controler())
	j.missions[0].CanCollect = true
	require.NoError(t, tache.controler())
	require.Equal(t, []string{"scan", "activation", "envoi", "retrait"}, j.actions)
}
