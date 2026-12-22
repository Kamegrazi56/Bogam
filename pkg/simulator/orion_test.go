package simulator

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestOrionCampaign(t *testing.T) {
	own := OrionFleet{Ships: ogame.ShipsInfos{Reaper: 50, Pathfinder: 50}}
	weak := OrionFleet{Ships: ogame.ShipsInfos{SmallCargo: 49}}
	strong := OrionFleet{Ships: ogame.ShipsInfos{Deathstar: 100}}
	require.NoError(t, CheckOrion(own, []OrionFleet{weak, weak}))
	require.ErrorContains(t, CheckOrion(own, []OrionFleet{weak, strong}), "vague 2")
	require.Error(t, CheckOrion(weak, []OrionFleet{weak}))
	require.Error(t, CheckOrion(own, nil))
	require.Error(t, CheckOrion(own, []OrionFleet{{}}))
}

func TestOrionDegatsCumules(t *testing.T) {
	own := OrionFleet{Ships: ogame.ShipsInfos{Battleship: 1}, Tech: ogame.Researches{WeaponsTechnology: 15}}
	enemy := OrionFleet{Ships: ogame.ShipsInfos{HeavyFighter: 1}, Tech: ogame.Researches{WeaponsTechnology: 40}}
	require.NoError(t, CheckOrion(own, []OrionFleet{enemy}))
	waves := make([]OrionFleet, 10)
	for i := range waves {
		waves[i] = enemy
	}
	require.Error(t, CheckOrion(own, waves))
}
