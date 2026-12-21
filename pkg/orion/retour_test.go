package orion

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/stretchr/testify/require"
)

func TestOrionRetourApresRetraitEtRedemarrage(t *testing.T) {
	dir := t.TempDir()
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, CanSend: true}}}
	redemarrer := func() *Tache { return New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false }) }
	task := redemarrer()
	require.NoError(t, task.controler())
	require.FileExists(t, task.retourPath)
	j.missions = []wrapper.OrionMission{{ID: 8, CanCollect: true}, {ID: 7, CanCollect: true}}
	task = redemarrer()
	require.NoError(t, task.controler())
	require.Equal(t, []string{"envoi", "retrait"}, j.actions)
	task = redemarrer()
	require.NoError(t, task.controler())
	j.missions = nil
	j.livraisons = []wrapper.OrionDelivery{{ID: 11}}
	j.flottes[0].ReturnFlight = true
	j.flottes[0].BackTime = time.Now().Add(-time.Second)
	require.NoError(t, task.controler())
	// Toujours en vol malgré l'échéance dépassée.
	require.FileExists(t, task.retourPath)
	task = redemarrer()
	j.flottes = nil
	require.NoError(t, task.controler())
	require.FileExists(t, task.retourPath)
	j.erreurFlottes = errors.New("mouvements indisponibles")
	require.ErrorIs(t, task.controler(), j.erreurFlottes)
	j.erreurFlottes = nil
	j.slotsPris = 1
	require.ErrorContains(t, task.controler(), "non confirmé")
	j.slotsPris = 0
	require.NoError(t, task.controler())
	require.FileExists(t, task.retourPath)
	require.NoError(t, task.controler())
	require.NoFileExists(t, task.retourPath)
	require.Equal(t, []string{"envoi", "retrait"}, j.actions)
	require.NoError(t, task.controler())
	require.Equal(t, []string{"envoi", "retrait", "activation"}, j.actions)
}

func TestOrionSuiviInvalideOuFlotteAbsenteAvantRetour(t *testing.T) {
	j := &testJeu{}
	task := New(t.TempDir(), testParam{true}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, os.WriteFile(task.retourPath, []byte("{"), 0600))
	require.ErrorContains(t, task.controler(), "invalide")
	suivi := suiviRetour{Flotte: 99, Depart: 1, Mission: 7, Prevu: time.Now().Add(time.Hour)}
	require.NoError(t, task.enregistrerRetour(suivi))
	for i := 0; i < 2; i++ {
		require.ErrorContains(t, task.controler(), "non confirmé")
	}
	require.FileExists(t, task.retourPath)
	require.Empty(t, j.actions)
}

func TestOrionEchecSauvegardeApresEnvoi(t *testing.T) {
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, CanSend: true}}}
	dir := t.TempDir()
	task := New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false })
	// Simuler un répertoire de sauvegarde indisponible après le départ.
	path := task.retourPath
	task.retourPath = path + "/suivi.json"
	require.ErrorContains(t, task.controler(), "suivi non enregistré")
	require.ErrorContains(t, task.controler(), "suivi non enregistré")
	task.retourPath = path
	require.NoError(t, task.controler())
	require.FileExists(t, path)
	require.Equal(t, []string{"envoi"}, j.actions)
}

func TestOrionRetraitReponsePerdue(t *testing.T) {
	dir := t.TempDir()
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, CanSend: true}}}
	nouveau := func() *Tache { return New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false }) }
	task := nouveau()
	require.NoError(t, task.controler())
	j.missions = []wrapper.OrionMission{{ID: 8, CanCollect: true}, {ID: 7, CanCollect: true}}
	j.erreurRetrait = errors.New("réponse perdue")
	require.ErrorIs(t, task.controler(), j.erreurRetrait)
	require.EqualValues(t, 7, j.retraitID)
	require.NoError(t, nouveau().controler())
	require.Equal(t, []string{"envoi", "retrait"}, j.actions)
}

func TestOrionRelaisManuel(t *testing.T) {
	for _, relais := range []bool{true, false} {
		dir := t.TempDir()
		j := &testJeu{missions: []wrapper.OrionMission{{ID: 12345, HasFleet: true, Origin: ogame.NewPlanetCoordinate(6, 440, 14), LastWaveIn: 8153, CanCollect: true}}}
		restart := func() *Tache { return New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false }) }
		task := restart()
		require.NoError(t, task.controler())
		require.Empty(t, j.actions)
		j.missions[0].CanSend = relais
		require.NoError(t, restart().controler())
		require.NoError(t, restart().controler())
		if relais {
			require.Equal(t, []string{"envoi"}, j.actions)
		} else {
			require.Empty(t, j.actions)
		}
		s, err := task.lireRetour()
		require.NoError(t, err)
		require.NotNil(t, s)
		s.FinVagues = time.Now().Add(-time.Minute)
		require.NoError(t, task.enregistrerRetour(*s))
		j.missions[0].LastWaveIn = 0
		j.missions[0].CanSend = false
		require.NoError(t, restart().controler())
		require.NoError(t, restart().controler())
		if relais {
			require.Equal(t, []string{"envoi", "retrait"}, j.actions)
		} else {
			require.Equal(t, []string{"retrait"}, j.actions)
		}
	}
}

func TestOrionRelaisReponsePerdue(t *testing.T) {
	dir := t.TempDir()
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, HasFleet: true, CanSend: true, Origin: ogame.NewPlanetCoordinate(6, 440, 14), LastWaveIn: 5000}}, erreurEnvoi: wrapper.ErrOrionDispatchUnconfirmed}
	restart := func() *Tache { return New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false }) }
	require.ErrorIs(t, restart().controler(), wrapper.ErrOrionDispatchUnconfirmed)
	j.erreurEnvoi = nil
	require.NoError(t, restart().controler())
	require.Equal(t, []string{"envoi"}, j.actions)
}

func TestOrionRelaisSlotsEtOrigine(t *testing.T) {
	for _, param := range []Parametres{zeroSlots{testParam{true}}, testSelection{testParam{true}, "1:2:3"}} {
		j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, HasFleet: true, CanSend: true, Origin: ogame.NewPlanetCoordinate(6, 440, 14), LastWaveIn: 5000}}}
		task := New(t.TempDir(), param, func() Jeu { return j }, func() bool { return false })
		require.NoError(t, task.controler())
		require.NoError(t, task.controler())
		require.Empty(t, j.actions)
	}
}

func TestOrionVagueDecaleeApresRedemarrage(t *testing.T) {
	dir := t.TempDir()
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 7, HasFleet: true, Origin: ogame.NewPlanetCoordinate(6, 440, 14), LastWaveIn: 7200, CanCollect: true}}}
	restart := func() *Tache { return New(dir, testParam{true}, func() Jeu { return j }, func() bool { return false }) }
	require.NoError(t, restart().enregistrerRetour(suiviRetour{Depart: 1, Mission: 7, FinVagues: time.Now().Add(-time.Minute)}))
	require.NoError(t, restart().controler())
	s, err := restart().lireRetour()
	require.NoError(t, err)
	require.NotNil(t, s)
	require.WithinDuration(t, time.Now().Add(2*time.Hour), s.FinVagues, 5*time.Second)
	require.Empty(t, j.actions)
	j.missions[0].CanSend = true
	require.NoError(t, restart().controler())
	require.Equal(t, []string{"envoi"}, j.actions)
}
