package wrapper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
)

// Replay an activated delivery against a local game double. Movement reports
// the target as a planet even though the dispatch form requires type 4.
func TestOrionDispatchHTTP(t *testing.T) {
	t.Run("depart", func(t *testing.T) { testOrionDispatch(t, false, false) })
	t.Run("relais", func(t *testing.T) { testOrionDispatch(t, true, false) })
	t.Run("defense", func(t *testing.T) { testOrionDispatch(t, false, true) })
}
func testOrionDispatch(t *testing.T, relay, defense bool) {
	// The local server issues distinct synthetic values in the game's wire format.
	fixtureToken := func(step int) string { return fmt.Sprintf("%032x", step) }
	pageToken := func(value string) string { return fmt.Sprintf(`var token = %q;`, value) }
	orionPage, missionList, fleetPage, dispatchOrder := fixtureToken(1), fixtureToken(2), fixtureToken(3), fixtureToken(4)
	mission := `<div id="orionMission"><div class="anomalyMission pve" data-space-object-id="123">
 <h3><span class="titleTypeIcon delivery"></span>Livraison cristal</h3>
 <div class="fleetEventRow npc"><span class="missionCountdown" data-seconds="2200"></span></div>
 <div class="fleetTooltip">
 <div class="fleetTooltipRow"><span class="fleetTooltipName">Petit transporteur</span><span class="fleetTooltipCount">479</span></div>
 <div class="fleetTooltipRow"><span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">329</span></div></div>
 <button class="primaryAction" onclick="window.location='?page=ingame&amp;component=fleetdispatch&amp;galaxy=5&amp;system=45&amp;position=5&amp;type=4&amp;mission=14'">Envoyer</button>
 </div></div>`
	hours := "1"
	if relay {
		hours = "2"
		mission = strings.Replace(mission, `<div class="fleetTooltip">`, `<div class="ownFleet"></div>
 <div class="fleetEventRow own holding"><span class="missionCountdown" data-seconds="2500"></span></div>
 <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="5000"></span></div>
 <div class="fleetTooltip">`, 1)
	}
	const head = `<html><head><meta name="ogame-session" content="testsession123"/><meta name="ogame-timestamp" content="1700000000"/><meta name="ogame-planet-coordinates" content="5:50:14"/><meta name="ogame-planet-type" content="planet"/></head>`
	dispatch := `<body id="fleetdispatch"><a href="?page=logout">Logout</a><div class="smallplanet" id="planet-1"><a class="planetlink" title="Test [5:50:14]12000km (10/200) 0°C à 40°C"></a></div>
 <div id="fleetdispatchcomponent"><script>
 ` + pageToken(fleetPage) + `
 var currentPlanet = {"galaxy":5,"system":50,"position":14,"type":1};
 var shipsData = {"203":{"id":203,"baseCargoCapacity":111211,"fuelConsumption":25,"speed":44989}};
 var shipsOnPlanet = [{"id":203,"number":200}];
 var metalOnPlanet = 0;
 var crystalOnPlanet = 0;
 var deuteriumOnPlanet = 100000;
 </script><div id="civil"><li class="transporterLarge" data-technology="203"><span class="amount" data-value="200">200</span></li></div></div></body></html>`
	shipKey, quantity := "am203", "106"
	name := "Livraison cristal"
	m := OrionMission{ID: 123}
	ships := ogame.ShipsInfos{}
	if defense {
		name = OrionDefense
		m.Defense = true
		m.Target = ogame.Coordinate{Galaxy: 5, System: 45, Position: 5, Type: ogame.AnomalyType}
		ships.Battleship = 75
		hours = "2"
		shipKey, quantity = "am207", "75"
		mission = strings.Replace(mission, `<h3><span class="titleTypeIcon delivery"></span>Livraison cristal</h3>`, defenseTitle+`<span class="nodeWave">Vague: 1 / 2</span><div class="missionDetailsRow"><span class="missionCountdown" data-seconds="2200"></span><span class="waveMissionIcon combat"></span></div><div class="missionRouteLabels"><a class="nodeCoords">5:45:5</a></div>
  <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="5000"></span><span class="waveMissionIcon combat"></span></div>`, 1)
		dispatch = strings.NewReplacer("203", "207", "transporterLarge", "battleship", "civil", "military").Replace(dispatch)
	}
	const movement = `<body id="movement"><a href="?page=logout">Logout</a><div class="smallplanet" id="planet-1"><a class="planetlink" title="Test [5:50:14]12000km (10/200) 0°C à 40°C"></a></div><span class="fleetSlots"><span class="current">0</span>/<span class="all">10</span></span>`
	const flight = `<div class="fleetDetails detailsOpened" id="fleet999" data-mission-type="14" data-return-flight="false" data-arrival-time="1700000983">
 <span class="originData"><span class="originCoords"><a href="#">[5:50:14]</a></span></span>
 <span class="destinationData"><span class="destinationCoords"><a href="#">[5:45:5]</a></span></span>
 <span class="openDetails"><a class="openCloseDetails" data-mission-id="999" data-end-time="1700000983"></a></span></div>`
	var checked atomic.Bool
	var sends []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("action") {
		case "fetchMissions":
			if r.FormValue("token") != orionPage {
				http.Error(w, "unexpected scanner token", http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"orion": mission}, "newAjaxToken": missionList})
			return
		case "checkTarget":
			if r.FormValue("token") != fleetPage {
				http.Error(w, "unexpected fleet token", http.StatusBadRequest)
				return
			}
			checked.Store(true)
			json.NewEncoder(w).Encode(map[string]any{"targetOk": true, "orders": map[string]bool{"14": true}, "anomalyMaxHoldingTime": 2, "newAjaxToken": dispatchOrder})
			return
		case "sendFleet":
			r.ParseForm()
			sends = append(sends, r.Form)
			fmt.Fprint(w, `{"success":true}`)
			return
		}
		switch q.Get("component") {
		case "orion":
			fmt.Fprint(w, head+`<body id="orion"><a href="?page=logout">Logout</a><div class="smallplanet" id="planet-1"><a class="planetlink" title="Test [5:50:14]12000km (10/200) 0°C à 40°C"></a></div><script>`+pageToken(orionPage)+`</script></body></html>`)
		case "fleetdispatch":
			fmt.Fprint(w, head+dispatch)
		case "movement":
			fmt.Fprint(w, head+movement)
			if len(sends) > 0 {
				fmt.Fprint(w, flight)
			}
			fmt.Fprint(w, "</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	bot := newTestBotForHTTP(t, srv.URL)
	bot.cache.serverData.SpeedFleetWar = 3
	bot.cache.lfBonuses = &ogame.LfBonuses{}
	bot.cache.researches = &ogame.Researches{}
	bot.cache.planets.Store([]Planet{{Planet: ogame.Planet{ID: 1, Coordinate: ogame.NewPlanetCoordinate(5, 50, 14)}}})
	_, err := bot.SendOrionMission(1, m, ships, func(string) bool { return !checked.Load() })
	require.ErrorContains(t, err, "autorisation Orion retirée")
	require.Empty(t, sends)
	fleet, err := bot.SendOrionMission(1, m, ships, func(got string) bool { return got == name })
	require.NoError(t, err)
	require.Len(t, sends, 1)
	for key, value := range map[string]string{"cp": "1", shipKey: quantity, "holdingtime": hours, "mission": "14", "type": "4", "galaxy": "5", "system": "45", "position": "5", "token": dispatchOrder} {
		require.Equal(t, value, sends[0].Get(key), key)
	}
	require.EqualValues(t, 999, fleet.ID)
	require.Equal(t, ogame.AnomalyType, fleet.Destination.Type)
}
