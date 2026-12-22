package wrapper

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

const defenseTitle = `<div class="missionDetailsTitle"><span class="missionNameText">Défense</span><span class="titleTypeIcon pve"></span><span class="titleTypeIcon pvp"></span></div>`

const ambushTitle = `<div class="missionDetailsTitle"><span class="missionNameText">Embuscade de pirates</span><span class="titleTypeIcon pvp">PvP</span><span class="titleTypeIcon pvp">Combat</span></div>`

func TestOrionDefenseScanner(t *testing.T) {
	const scan = `<div id="scanner"><div class="scannerResultCard"><div class="scannerResultTitle"><span class="scannerResultName">Défense</span><span class="scannerResultTypeIcon pve"></span></div>
 <div class="scannerResultRow"><span class="cell">691</span><span class="cell"><a>[2:98:8]</a></span><span class="titleTypeIcon pvp"></span><span title="6.908.993"><lithium-icon></lithium-icon></span></div>
 <button class="discoverButton" onclick="scanner.discoverAnomaly(this, 184733)"></button></div></div>`
	offers, err := parseOrionCandidates([]byte(scan), true)
	require.NoError(t, err)
	require.Len(t, offers, 1)
	require.True(t, offers[0].Defense)
	require.EqualValues(t, 6908993, offers[0].RewardLithiumCost)
	ambush := strings.NewReplacer("Défense", OrionAmbush, "pve", "pvp").Replace(scan)
	jcj, e := parseOrionCandidates([]byte(ambush), true)
	require.NoError(t, e)
	require.Len(t, jcj, 1)
	require.True(t, jcj[0].PvP && jcj[0].Defense)
	require.Equal(t, OrionAmbush, jcj[0].Name)
	none, e := parseOrionCandidates([]byte(ambush), false)
	require.NoError(t, e)
	require.Empty(t, none)
	old, err := parseOrionDeliveries([]byte(scan))
	require.NoError(t, err)
	require.Empty(t, old)
	for _, bad := range []string{strings.Replace(scan, "pve", "pvp", 1), strings.Replace(scan, "Défense", "Sauvetage", 1), strings.Replace(scan, "6.908.993", "6M", 1)} {
		o, e := parseOrionCandidates([]byte(bad), true)
		require.NoError(t, e)
		require.Empty(t, o)
	}
}
func TestOrionDefenseMission(t *testing.T) {
	html := `<div id="orionMission"><div class="anomalyMission pve" data-space-object-id="33746180">` + defenseTitle + `
 <span class="nodeWave">Vague: 1 / 2</span><div class="missionRouteLabels"><span class="nodeCoords">2:98:8</span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="1510"></span><span class="waveMissionIcon combat"></span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="5084"></span><span class="waveMissionIcon combat"></span></div>
 <button class="primaryAction" onclick="window.location='?component=fleetdispatch&amp;galaxy=2&amp;system=98&amp;position=8&amp;type=4&amp;mission=14'"></button></div></div>`
	m, e := parseOrionMissions([]byte(html), ogame.Coordinate{})
	require.NoError(t, e)
	require.Len(t, m, 1)
	require.True(t, m[0].Defense && m[0].CanSend)
	require.EqualValues(t, 5084, m[0].LastWaveIn)
	for _, bad := range []string{strings.Replace(html, "1 / 2", "2 / 2", 1), strings.Replace(html, "1 / 2", "1 / 3", 1), strings.Replace(html, "anomalyMission pve", "anomalyMission pvp", 1), strings.Replace(html, "Défense", "Sauvetage", 1), strings.Replace(html, "primaryAction", "primaryAction ownFleet", 1), strings.Replace(html, "system=98", "system=99", 1), strings.Replace(html, "mission=14", "mission=1", 1)} {
		_, _, e := orionMissionTarget([]byte(bad), 33746180, false, true, func(string) bool { return true })
		require.Error(t, e)
	}
}

func TestOrionDefenseReward(t *testing.T) {
	card := strings.Replace(completedCard, `<div class="missionCompleted">`, defenseTitle+`<div class="missionCompleted">`, 1)
	body := []byte(`<div id="orionMission">` + card + `</div>`)
	limit, ready, err := trackedMissionReward(body, ogame.Coordinate{}, 123, false, true)
	require.NoError(t, err)
	require.True(t, ready)
	require.EqualValues(t, 708358, limit)
	_, ready, err = trackedMissionReward(body, ogame.Coordinate{}, 123, false, false)
	require.Error(t, err)
	require.False(t, ready)
}

func TestOrionAmbushReward(t *testing.T) {
	card := strings.NewReplacer("anomalyMission pve", "anomalyMission pvp", `<div class="missionCompleted">`, ambushTitle+`<div class="missionCompleted">`).Replace(completedCard)
	body := []byte(`<div id="orionMission">` + card + `</div>`)
	for _, mode := range [][2]bool{{true, true}, {true, false}, {false, true}} {
		_, ready, err := trackedMissionReward(body, ogame.Coordinate{}, 123, mode[0], mode[1])
		if mode[0] && mode[1] {
			require.NoError(t, err)
			require.True(t, ready)
		} else {
			require.Error(t, err)
			require.False(t, ready)
		}
	}
}
