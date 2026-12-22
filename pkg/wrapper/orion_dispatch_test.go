package wrapper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
)

// Replay an activated delivery against a local game double. Movement reports
// the target as a planet even though the dispatch form requires type 4.
func TestOrionDispatchHTTP(t *testing.T) {
	for _, mode := range []string{"depart", "relais", "defense", "embuscade", "changed", "invalid", "recyclage"} {
		t.Run(mode, func(t *testing.T) { testOrionDispatch(t, mode) })
	}
}
func testOrionDispatch(t *testing.T, mode string) {
	relay, defense, pvp := mode == "relais", mode == "defense" || mode == "changed" || mode == "invalid" || mode == "embuscade", mode == "embuscade"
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
		ships.LargeCargo = 12
		hours = "2"
		shipKey, quantity = "am207", "38"
		mission = strings.Replace(mission, `<h3><span class="titleTypeIcon delivery"></span>Livraison cristal</h3>`, defenseTitle+`<span class="nodeWave">Vague: 1 / 2</span><div class="missionDetailsRow"><span class="missionCountdown" data-seconds="2200"></span><span class="waveMissionIcon combat"></span></div><div class="missionRouteLabels"><a class="nodeCoords">5:45:5</a></div>
  <div class="missionDetailsRow"><span class="missionCountdown" data-seconds="5000"></span><span class="waveMissionIcon combat"></span></div>`, 1)
		dispatch = strings.NewReplacer(
			`var shipsData = {`, `var shipsData = {"207":{"id":207,"baseCargoCapacity":1500,"fuelConsumption":500,"speed":44989},`,
			`var shipsOnPlanet = [`, `var shipsOnPlanet = [{"id":207,"number":75},`,
			`<div id="civil">`, `<div id="military"><li class="battleship" data-technology="207"><span class="amount" data-value="75">75</span></li></div><div id="civil">`,
		).Replace(dispatch)
	}
	if defense {
		mission = strings.ReplaceAll(mission, `<span class="waveMissionIcon combat"></span>`, `<span class="waveMissionIcon combat"></span>`+enemyTooltip)
	}
	if pvp {
		m.PvP = true
		name = OrionAmbush
		mission = strings.NewReplacer("anomalyMission pve", "anomalyMission pvp", defenseTitle, ambushTitle).Replace(mission)
	}
	const movement = `<body id="movement"><a href="?page=logout">Logout</a><div class="smallplanet" id="planet-1"><a class="planetlink" title="Test [5:50:14]12000km (10/200) 0°C à 40°C"></a></div><span class="fleetSlots"><span class="current">0</span>/<span class="all">10</span></span>`
	flight := `<div class="fleetDetails detailsOpened" id="fleet999" data-mission-type="14" data-return-flight="false" data-arrival-time="1700000983">
 <span class="originData"><span class="originCoords"><a href="#">[5:50:14]</a></span></span>
 <span class="destinationData"><span class="destinationCoords"><a href="#">[5:45:5]</a></span></span>
 <span class="openDetails"><a class="openCloseDetails" data-mission-id="999" data-end-time="1700000983"></a></span></div>`
	order := "14"
	if mode == "recyclage" {
		order = "8"
		dispatch = strings.NewReplacer("203", "209", "transporterLarge", "recycler").Replace(dispatch)
		flight = strings.NewReplacer(`data-mission-type="14"`, `data-mission-type="8"`, `<span class="destinationData">`, `<span class="destinationData"><span class="destinationPlanet"><figure class="tf"></figure></span>`).Replace(flight)
	}
	var checked atomic.Bool
	var sends []url.Values
	var simulations []string
	var starts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("component") == "combatsim" || q.Get("component") == "combatsimresult" {
			switch q.Get("action") {
			case "saveSim":
				var payload map[string]map[string]struct {
					Ships map[string]struct{ Amount int }
				}
				if json.Unmarshal([]byte(r.FormValue("participants")), &payload) != nil || r.FormValue("simId") != "0" || r.FormValue("token") != fixtureToken(5) {
					t.Error("invalid save")
					return
				}
				enemy, own := payload["attacker"]["0"].Ships, payload["defender"]["0"].Ships
				simulations = append(simulations, fmt.Sprintf("%d/%d/%d", enemy["202"].Amount, own["207"].Amount, own["203"].Amount))
				fmt.Fprintf(w, `{"success":true,"status":"success","newAjaxToken":"%s","simData":{"simId":%d}}`, fixtureToken(6), len(simulations))
			case "startSim":
				starts++
				if r.FormValue("token") != fixtureToken(6) || r.FormValue("simId") != strconv.Itoa(starts) {
					t.Error("wrong start")
				}
				fmt.Fprintf(w, `{"success":true,"status":"success","simId":"%d"}`, starts)
			default:
				if q.Get("component") == "combatsim" {
					fmt.Fprintf(w, "let token = '%s';", fixtureToken(5))
					return
				}
				if mode == "invalid" {
					fmt.Fprint(w, "<script>var combatData = JSON.parse('{}');</script>")
					return
				}
				switch q.Get("id") {
				case "1":
					if pvp {
						fmt.Fprint(w, officialFixture("attacker", 38, 6, 49, 0, 0))
					} else {
						fmt.Fprint(w, officialFixture("draw", 38, 6, 1, 1, 0))
					}
				case "2":
					fmt.Fprint(w, officialFixture("defender", 38, 0, 0, 37, 0))
				case "3":
					fmt.Fprint(w, officialFixture("defender", 37, 0, 0, 36, 0))
				default:
					t.Error("simulation en double")
				}
			}
			return
		}
		switch q.Get("action") {
		case "fetchMissions":
			if mode == "changed" && starts > 0 {
				mission = strings.ReplaceAll(mission, ">49<", ">50<")
			}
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
			json.NewEncoder(w).Encode(map[string]any{"targetOk": true, "orders": map[string]bool{order: true}, "anomalyMaxHoldingTime": 2, "newAjaxToken": dispatchOrder})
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
	bot.cache.researches = &ogame.Researches{WeaponsTechnology: 15, ShieldingTechnology: 15, ArmourTechnology: 15}
	bot.cache.planets.Store([]Planet{{Planet: ogame.Planet{ID: 1, Coordinate: ogame.NewPlanetCoordinate(5, 50, 14)}}})
	if mode == "recyclage" {
		dest := ogame.NewDebrisCoordinate(5, 45, 5)
		attempts := 0
		err := bot.SendOrionRecyclers(1, dest, 3, func() error { attempts++; return nil })
		require.NoError(t, err)
		require.Equal(t, 1, attempts)
		require.Len(t, sends, 1)
		for key, value := range map[string]string{"am209": "3", "mission": "8", "type": "2", "galaxy": "5", "system": "45", "position": "5"} {
			require.Equal(t, value, sends[0].Get(key), key)
		}
		return
	}
	if defense {
		_, blocked := bot.SendOrionMission(1, m, ogame.ShipsInfos{LightFighter: 1}, func(string) bool { return true })
		require.ErrorIs(t, blocked, ErrOrionDeparture)
		_, blocked = bot.SendOrionMission(1, m, ogame.ShipsInfos{Battleship: 1}, func(string) bool { return true })
		require.ErrorContains(t, blocked, "victoire non prévue")
		require.Empty(t, simulations)
		require.False(t, checked.Load())
		require.Empty(t, sends)
	}
	_, err := bot.SendOrionMission(1, m, ships, func(string) bool { return !checked.Load() })
	if mode == "changed" || mode == "invalid" {
		if mode == "changed" {
			require.ErrorContains(t, err, "mission Orion modifiée")
		} else {
			require.ErrorIs(t, err, errOfficial)
			require.Equal(t, 1, starts)
		}
		require.Empty(t, sends)
		require.False(t, checked.Load())
		return
	}
	require.ErrorContains(t, err, "autorisation Orion retirée")
	require.Empty(t, sends)
	fleet, err := bot.SendOrionMission(1, m, ships, func(got string) bool { return got == name })
	require.NoError(t, err)
	require.Len(t, sends, 1)
	if defense {
		require.Empty(t, sends[0].Get("am203"))
		require.Equal(t, []string{"49/38/6", "49/38/0", "49/37/0"}, simulations)
		require.Equal(t, 3, starts)
	}
	for key, value := range map[string]string{"cp": "1", shipKey: quantity, "holdingtime": hours, "mission": "14", "type": "4", "galaxy": "5", "system": "45", "position": "5", "token": dispatchOrder} {
		require.Equal(t, value, sends[0].Get(key), key)
	}
	require.EqualValues(t, 999, fleet.ID)
	require.Equal(t, ogame.AnomalyType, fleet.Destination.Type)
}
