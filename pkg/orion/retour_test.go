package orion

import (
	"errors"
	"os"
	"testing"
	"time"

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
