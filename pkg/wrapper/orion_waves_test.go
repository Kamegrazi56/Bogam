package wrapper

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
)

// À 15 h 43 min 53, les cinq vagues de la livraison et les événements de la flotte
// sont exprimés en secondes. Le premier horaire est répété dans les détails.
func orionFiveWaves(own string) []byte {
	var rows strings.Builder
	for _, seconds := range []int{684, 2258, 4166, 5699, 8153} {
		fmt.Fprintf(&rows, `<div class="missionDetailsRow"><span class="missionCountdown" data-seconds="%d"></span><button class="waveApiButton"></button></div>`, seconds)
	}
	return []byte(`<div id="orionMission"><div class="anomalyMission pve" data-space-object-id="12345">
 <h3><span class="titleTypeIcon delivery"></span>Livraison : cristal</h3>
 <div class="missionRouteLabels"><span class="nodeCoords">1:20:3</span><span class="nodeCoords">1:30:4</span></div>
 <div class="fleetEventRow npc"><span class="missionCountdown" data-seconds="684"></span></div>` + own + rows.String() + `
 <button class="collectRewards"></button>
 <button class="primaryAction" onclick="window.location='?component=fleetdispatch&amp;galaxy=1&amp;system=30&amp;position=4&amp;type=4&amp;mission=14'">Renforcer</button>
 </div></div>`)
}

func TestOrionVaguesLivraison(t *testing.T) {
	const fleet = `<span class="ownFleet"></span>
 <div class="fleetEventRow own flying"><span class="missionCountdown" data-seconds="1185"></span></div>
 <div class="fleetEventRow own holding"><span class="missionCountdown" data-seconds="4785"></span></div>
 <div class="fleetEventRow own returning"><span class="missionCountdown" data-seconds="6444"></span></div>`
	allow := func(string) bool { return true }
	origin := ogame.NewPlanetCoordinate(1, 20, 3)
	_, w, err := orionDeliveryTarget(orionFiveWaves(""), 12345, allow)
	require.NoError(t, err)
	require.Equal(t, orionWaves{684, 8153}, w)
	body := orionFiveWaves(fleet)
	target, w, err := orionDeliveryTarget(body, 12345, allow)
	require.NoError(t, err)
	require.Equal(t, orionWaves{5699, 8153}, w)
	require.Equal(t, ogame.AnomalyType, target.Type)
	missions, err := parseOrionMissions(body, origin)
	require.NoError(t, err)
	require.Len(t, missions, 1)
	require.True(t, missions[0].HasFleet && missions[0].CanSend)
	require.False(t, missions[0].CanCollect)
	_, ready, err := trackedOrionReward(body, origin, 12345)
	require.NoError(t, err)
	require.False(t, ready)
	for _, changed := range []string{
		strings.Replace(fleet, "4785", "8385", 1),
		strings.Replace(fleet, "4785", "?", 1),
		fleet + fleet,
	} {
		_, _, err = orionDeliveryTarget(orionFiveWaves(changed), 12345, allow)
		require.Error(t, err)
	}
	for _, bad := range []string{strings.Replace(string(body), "8153", "", 1), strings.Replace(string(body), "pve", "pvp", 1), strings.Replace(string(body), "<button class=\"primaryAction", "<button disabled class=\"primaryAction", 1)} {
		_, _, err = orionDeliveryTarget([]byte(bad), 12345, allow)
		require.Error(t, err)
	}
}

func TestOrionReserve(t *testing.T) {
	require.True(t, orionAffordable(3200.5, 1772.5, 1428))
	require.False(t, orionAffordable(3200.49, 1772.5, 1428))
	require.False(t, orionAffordable(3200, 0, -1))
	require.True(t, orionAffordable(100, 100, 0))
	require.False(t, orionAffordable(100, 101, 0))
	for _, bad := range []string{"", "1.2M", "NaN", "Inf", "-1"} {
		_, err := orionBalance([]byte(`<span class="orionLithiumAmount" data-value="` + bad + `"></span>`))
		require.Error(t, err)
	}
}

func TestOrionHorairesFixes(t *testing.T) {
	for _, tc := range []struct {
		start, end string
		last       int64
	}{
		{"15:55:17", "17:59:46", 8153},
		{"23:55:17", "01:59:46", 8153},
		{"23:55:17", "25:16:00", 0},
		{"", "17:59:46", 0},
	} {
		page := strings.Replace(string(orionFiveWaves("")), `class="fleetEventRow npc">`, `class="fleetEventRow npc"><span class="feClock">`+tc.start+`</span>`, 1)
		page = strings.Replace(page, `<span class="missionCountdown" data-seconds="8153"></span>`, `<span>`+tc.end+`</span>`, 1)
		_, waves, err := orionDeliveryTarget([]byte(page), 12345, func(string) bool { return true })
		if tc.last == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, orionWaves{684, tc.last}, waves)
	}
}
