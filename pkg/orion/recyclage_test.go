package orion

import (
	"errors"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func (*testJeu) GalaxyInfos(int64, int64, ...wrapper.Option) (ogame.SystemInfos, error) {
	panic("lecture inattendue")
}
func (*testJeu) GetShips(ogame.CelestialID, ...wrapper.Option) (ogame.ShipsInfos, error) {
	panic("lecture inattendue")
}
func (*testJeu) SendOrionRecyclers(ogame.CelestialID, ogame.Coordinate, int64, func() error) error {
	panic("envoi inattendu")
}

type jeuRecyclage struct {
	testJeu
	champ          ogame.PlanetInfos
	lectures       int
	stock, envoyes int64
	destination    ogame.Coordinate
	perte          bool
}

func (j *jeuRecyclage) GalaxyInfos(g, s int64, _ ...wrapper.Option) (ogame.SystemInfos, error) {
	j.lectures++
	var si ogame.SystemInfos
	si.SetGalaxy(g)
	si.SetSystem(s)
	si.SetPlanet(9, &j.champ)
	return si, nil
}
func (j *jeuRecyclage) GetShips(ogame.CelestialID, ...wrapper.Option) (ogame.ShipsInfos, error) {
	return ogame.ShipsInfos{Recycler: j.stock}, nil
}
func (j *jeuRecyclage) SendOrionRecyclers(_ ogame.CelestialID, c ogame.Coordinate, n int64, before func() error) error {
	if err := before(); err != nil {
		return err
	}
	j.envoyes += n
	j.destination = c
	if j.perte {
		return errors.New("réponse perdue")
	}
	return nil
}
func TestOrionRecyclage(t *testing.T) {
	for _, perte := range []bool{false, true} {
		j := &jeuRecyclage{stock: 2, perte: perte}
		p := autorisationsTest{testParam{true}, map[string]bool{"recyclage": true}}
		dir := t.TempDir()
		nouveau := func() *Tache { return New(dir, p, func() Jeu { return j }, func() bool { return false }) }
		task := nouveau()
		now := time.Now()
		s := suiviRetour{Defense: true, Cible: ogame.NewCoordinate(2, 102, 10, ogame.AnomalyType), Depart: 1, Mission: 123, Flotte: 7, FinVagues: now.Add(time.Hour), Vagues: []time.Time{now, now.Add(time.Hour)}}
		_, err := task.recycler(j, &s, now)
		require.NoError(t, err)
		require.Zero(t, j.lectures)
		now = now.Add(6 * time.Second)
		j.champ.Debris.Metal = 3000
		j.champ.Debris.Crystal = 3500
		j.champ.Debris.RecyclersNeeded = 3
		j.slotsPris = 10
		_, err = task.recycler(j, &s, now)
		require.NoError(t, err)
		require.Zero(t, j.envoyes)
		j.slotsPris = 0
		j.flottes = []ogame.Fleet{{Mission: ogame.RecycleDebrisField, Destination: s.Cible.Debris()}}
		_, err = task.recycler(j, &s, now)
		require.NoError(t, err)
		require.Zero(t, j.envoyes)
		j.flottes = nil
		sent, err := task.recycler(j, &s, now)
		require.True(t, sent)
		require.Equal(t, perte, err != nil)
		require.EqualValues(t, 2, j.envoyes)
		require.Equal(t, ogame.NewDebrisCoordinate(2, 102, 10), j.destination)
		task = nouveau()
		saved, err := task.lireRetour()
		require.NoError(t, err)
		require.Len(t, saved.Vagues, 1)
		_, err = task.recycler(j, saved, now)
		require.NoError(t, err)
		require.EqualValues(t, 2, j.envoyes)
		j.champ = ogame.PlanetInfos{}
		_, err = task.recycler(j, saved, now.Add(time.Hour))
		require.NoError(t, err)
		require.Empty(t, saved.Vagues)
		require.EqualValues(t, 2, j.envoyes)
	}
}
