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
	_, w, err := orionDeliveryTarget(orionFiveWaves(""), 12345, false, allow)
	require.NoError(t, err)
	require.Equal(t, orionWaves{684, 8153}, w)
	body := orionFiveWaves(fleet)
	target, w, err := orionDeliveryTarget(body, 12345, false, allow)
	require.NoError(t, err)
	require.Equal(t, orionWaves{5699, 8153}, w)
	require.Equal(t, ogame.AnomalyType, target.Type)
	missions, err := parseOrionMissions(body, origin)
	require.NoError(t, err)
	require.Len(t, missions, 1)
	require.True(t, missions[0].HasFleet && missions[0].CanSend)
	require.False(t, missions[0].CanCollect)
	_, ready, err := trackedOrionReward(body, origin, 12345, false)
	require.NoError(t, err)
	require.False(t, ready)
	for _, changed := range []string{
		strings.Replace(fleet, "4785", "8385", 1),
		strings.Replace(fleet, "4785", "?", 1),
		fleet + fleet,
	} {
		_, _, err = orionDeliveryTarget(orionFiveWaves(changed), 12345, false, allow)
		require.Error(t, err)
	}
	for _, bad := range []string{strings.Replace(string(body), "8153", "", 1), strings.Replace(string(body), "pve", "pvp", 1), strings.Replace(string(body), "<button class=\"primaryAction", "<button disabled class=\"primaryAction", 1)} {
		_, _, err = orionDeliveryTarget([]byte(bad), 12345, false, allow)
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
		_, waves, err := orionDeliveryTarget([]byte(page), 12345, false, func(string) bool { return true })
		if tc.last == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, orionWaves{684, tc.last}, waves)
	}
}

// Structure réduite de la fiche JcJ observée sur Galileo le 22 décembre.
func TestOrionLivraisonPrecieuseJcJ(t *testing.T) {
	const card = `<div id="orionMission"><div class="anomalyMission pvp" data-space-object-id="123">
 <div class="possibleRewardsList">
 <div class="rewardLine"><resource-icon class="metal tooltip"></resource-icon></div>
 <div class="rewardLine"><resource-icon class="crystal tooltip"></resource-icon></div>
 <div class="rewardLine"><resource-icon class="deuterium tooltip"></resource-icon></div></div>
 <div class="missionDetailsTitle"><span class="missionNameText">Livraison précieuse</span>
 <div class="missionDetailsSubtitle">Niveau 552 <span class="titleTypeIcon pvp">PvP</span>
 <span class="titleTypeIcon delivery">Livraison</span></div></div>
 <div class="missionRouteLabels"><span class="nodeCoords">1:20:12</span></div>
 <div class="fleetEventRow npc"><span class="missionCountdown" data-seconds="2115"></span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="3805"></span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="5391"></span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="6964"></span></div>
 <button class="primaryAction" onclick="window.location='?component=fleetdispatch&amp;galaxy=1&amp;system=20&amp;position=12&amp;type=4&amp;mission=14'">Envoyer</button>
 </div></div>`
	origin := ogame.NewPlanetCoordinate(1, 29, 15)
	missions, err := parseOrionMissions([]byte(card), origin)
	require.NoError(t, err)
	require.Len(t, missions, 1)
	m := missions[0]
	require.True(t, m.PvP && m.CanSend && !m.CanCollect)
	require.Zero(t, m.Origin)
	require.EqualValues(t, 6964, m.LastWaveIn)
	require.Equal(t, "Livraison précieuse", m.Name)
	require.Equal(t, OrionAllResources, m.Resources)
	_, err = orionCargoForResources([]byte(card), 123, OrionMetal)
	require.ErrorContains(t, err, "ressources de la livraison Orion modifiées")
	allow := func(string) bool { return true }
	_, _, err = orionDeliveryTarget([]byte(card), 123, false, allow)
	require.Error(t, err)
	for _, bad := range []string{
		strings.Replace(card, "delivery", "pvp", 1),
		strings.Replace(card, "précieuse", "inconnue", 1),
		strings.Replace(card, "pvp", "pvp pve", 1),
		strings.Replace(card, "mission=14", "mission=1", 1),
		card + card,
	} {
		_, _, err = orionDeliveryTarget([]byte(bad), 123, true, allow)
		require.Error(t, err)
	}
	done := []byte(`<div id="orionMission">` + strings.Replace(completedCard, "pve", "pvp", 1) + `</div>`)
	_, ok, err := trackedOrionReward(done, origin, 123, true)
	require.NoError(t, err)
	require.True(t, ok)
	_, ok, err = trackedOrionReward(done, origin, 123, false)
	require.Error(t, err)
	require.False(t, ok)
}

func TestOrionScannerJcJ552(t *testing.T) {
	const card = `<div class="scannerResultCard">
 <div class="scannerResultTitle"><span class="scannerResultName">Livraison précieuse</span><span class="scannerResultTypeIcon pvp">PvP</span></div>
 <div class="scannerResultRow"><span class="cell">552</span><span class="cell"><a>[1:20:12]</a></span>
 <span class="titleTypeIcon delivery">Livraison</span><span title="3.153.828"><lithium-icon></lithium-icon></span></div>
 <button class="discoverButton" onclick="scanner.discoverAnomaly(this, 123)"></button></div>`
	body := `<div id="scanner">` + card +
		strings.Replace(card, "delivery", "pvp", 1) +
		strings.Replace(card, "pvp", "pvp pve", 1) +
		strings.Replace(card, "précieuse", "inconnue", 1) + `</div>`
	offers, err := parseOrionDeliveries([]byte(body))
	require.NoError(t, err)
	require.Len(t, offers, 1)
	o := offers[0]
	require.True(t, o.PvP)
	require.EqualValues(t, 552, o.Level)
	require.EqualValues(t, 3153828, o.RewardLithiumCost)
	require.Equal(t, ogame.Coordinate{Galaxy: 1, System: 20, Position: 12, Type: ogame.AnomalyType}, o.Target)
	page := parseFleetDispatchPage([]byte(`<script>var currentPlanet={"galaxy":1,"system":29,"position":15,"type":1};
 var shipsData={"203":{"id":203,"baseCargoCapacity":111211,"fuelConsumption":25,"speed":44989}};</script>`))
	page.Resources.Deuterium = 100000
	plan, err := planOrionFleet(page, ogame.ShipsInfos{LargeCargo: 10100}, o.Target, 37097500, orionWaves{2115, 6966}, ServerData{Galaxies: 9, Systems: 499, SpeedFleetWar: 3, SpeedFleetPeaceful: 1})
	require.NoError(t, err)
	require.Equal(t, ogame.ShipsInfos{LargeCargo: 334}, plan.ships)
	require.EqualValues(t, 2, plan.hours)
}
