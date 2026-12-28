package wrapper

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
)

const completedCard = `<div class="anomalyMission pve" data-space-object-id="123">
<div class="missionCompleted"><div class="missionCompletedRewards">Cristal 2.780.276</div>
<p class="missionCompletedCost">Cout en lithium&nbsp;: 708.358</p>
<button class="collectRewards">Récupérer les récompenses</button></div></div>`

func TestOrionCompletedCard(t *testing.T) {
	origin := ogame.NewPlanetCoordinate(5, 50, 14)
	wrap := func(card string) []byte { return []byte(`<div id="orionMission">` + card + `</div>`) }
	generic, err := parseOrionMissions(wrap(completedCard), origin)
	require.NoError(t, err)
	require.Empty(t, generic)
	limit, ready, err := trackedOrionReward(wrap(completedCard), origin, 123, false)
	require.NoError(t, err)
	require.True(t, ready)
	require.EqualValues(t, 708358, limit)
	for _, card := range []string{
		strings.Replace(completedCard, "123", "124", 1),
		strings.Replace(completedCard, "pve", "pvp", 1),
		strings.Replace(completedCard, "<button", "<button disabled", 1),
		strings.Replace(completedCard, "708.358", "708K", 1),
		completedCard + completedCard,
		strings.Replace(completedCard, "<p", `<span class="titleTypeIcon combat"></span><p`, 1),
	} {
		_, ready, _ := trackedOrionReward(wrap(card), origin, 123, false)
		require.False(t, ready)
	}
}

func TestOrionTrackedRewardHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, planet, destination, cost string
		ok                              bool
	}{
		{"exact", "1", "5:50:14", "708.358", true},
		{"lower quote", "1", "5:50:14", "708.357", true},
		{"refused", "1", "5:50:14", "708.358", false},
		{"reserve", "1", "5:50:14", "708.358", false},
		{"wrong page", "2", "5:50:14", "708.358", false},
		{"wrong destination", "1", "5:50:13", "708.358", false},
		{"higher cost", "1", "5:50:14", "708.359", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&output)
			t.Cleanup(func() { log.SetOutput(previous) })
			var posts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Query().Get("action") {
				case "fetchMissions":
					json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"orion": `<span class="orionLithiumAmount" data-value="708458"></span><div id="orionMission">` + completedCard + `</div>`}, "newAjaxToken": fmt.Sprint(2)})
				case "fetchCollectRewardsOverlay":
					fmt.Fprintf(w, `<div class="orionCollectRewards" data-space-object-id="123"><a class="planetCoods">[%s]</a><span class="collectTotal">Cout total&nbsp;: %s</span><button class="orionCollectConfirm">Accepter</button></div>`, tc.destination, tc.cost)
				case "collectRewards":
					posts.Add(1)
					if tc.name == "refused" {
						fmt.Fprint(w, `{"status":"error"}`)
						return
					}
					if r.Method != "POST" || r.FormValue("spaceObjectId") != "123" || r.FormValue("cp") != "1" {
						t.Error("wrong reward request")
					}
					fmt.Fprint(w, `{"status":"success"}`)
				default:
					fmt.Fprintf(w, `<html><head><meta name="ogame-session" content="test"/><meta name="ogame-planet-id" content="%s"/></head><body id="orion"><a href="?page=logout">Logout</a><div class="smallplanet" id="planet-1"><a class="planetlink" title="Test [5:50:14]12000km (10/200) 0°C à 40°C"></a></div><script>var token = %q;</script></body></html>`, tc.planet, fmt.Sprintf("%032x", 1))
				}
			}))
			defer srv.Close()
			bot := newTestBotForHTTP(t, srv.URL)
			avecGains(t, bot)
			attempts := 0
			ok, err := bot.CollectTrackedOrionDelivery(1, 123, false, func() int64 {
				if tc.name == "reserve" {
					return 101
				}
				return 100
			}, func() error { attempts++; return nil })
			vue, lectureErr := bot.VueGains()
			require.NoError(t, lectureErr)
			if tc.ok {
				require.Len(t, vue.Jours, 1)
				for _, jour := range vue.Jours {
					require.EqualValues(t, 2780276, jour[1]["crystal"])
				}
				require.NoError(t, err)
				require.Equal(t, 1, attempts)
				require.Equal(t, 1, strings.Count(output.String(), "retrait accepté"))
				require.Contains(t, output.String(), "mission 123, retrait accepté, "+strings.ReplaceAll(tc.cost, ".", " ")+" lithium dépensé, livraison attendue : 2 780 276 de cristal")
			} else {
				require.Empty(t, vue.Jours)
				require.Error(t, err)
				require.NotContains(t, output.String(), "retrait accepté")
				if tc.name == "refused" {
					require.Equal(t, 1, attempts)
					require.ErrorContains(t, err, "retrait non confirmé")
				} else {
					require.Zero(t, attempts)
				}
			}
			require.Equal(t, tc.ok, ok)
			require.EqualValues(t, attempts, posts.Load())
		})
	}
}

func TestOrionScanReserveHTTP(t *testing.T) {
	var scans, activations, maxLevel, used atomic.Int32
	used.Store(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("action") {
		case "fetchScanner":
			json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"orion": fmt.Sprintf(`<div id="scanner"><span id="anomalyDiscoveryUsage" data-value="%[1]d" data-capacity="3">%[1]d</span>/<span id="anomalyDiscoveryCapacity">3</span><input id="anomalyLevelInput" value="660" data-max="%d"><span class="scannerRangeSelected" data-value="10"></span>
            <span id="lithiumAmount" data-value="3200.5"></span>
            <div class="scannerResultCard"><div class="scannerResultTitle"><span class="scannerResultName">Cristal</span><span class="scannerResultTypeIcon pve"></span></div>
            <div class="scannerResultRow"><span class="cell">660</span><span class="titleTypeIcon delivery"></span><span title="1.772"><lithium-icon></lithium-icon></span></div>
            <button class="discoverButton" onclick="scanner.discoverAnomaly(this, 123)"></button></div></div>`, used.Load(), maxLevel.Load())}, "newAjaxToken": "2"})
		case "fetchScanCost":
			if r.FormValue("anomalyQuantity") != fmt.Sprint(maxLevel.Load()) || r.FormValue("scannerRange") != "50" {
				t.Error("wrong scan quote parameters")
			}
			fmt.Fprint(w, `{"scanCost":1772,"currentLithium":3200.5,"newAjaxToken":"3"}`)
		case "activateMission":
			activations.Add(1)
			fmt.Fprint(w, `{"status":"success"}`)
		case "performScan":
			if r.FormValue("anomalyQuantity") != fmt.Sprint(maxLevel.Load()) || r.FormValue("range") != "50" {
				t.Error("wrong scan parameters")
			}
			scans.Add(1)
			fmt.Fprint(w, `{"status":"success"}`)
		default:
			fmt.Fprintf(w, `<html><head><meta name="ogame-session" content="test"/><meta name="ogame-planet-id" content="1"/></head><body id="orion"><a href="?page=logout">Logout</a><script>var token = %q;</script></body></html>`, fmt.Sprintf("%032x", 1))
		}
	}))
	defer srv.Close()
	bot := newTestBotForHTTP(t, srv.URL)
	maxLevel.Store(710)
	for _, floor := range []int64{1429, -1, 1428} {
		scanErr := bot.ScanOrion(1, 50, func() int64 { return floor })
		if floor == 1428 {
			require.NoError(t, scanErr)
		} else {
			require.ErrorIs(t, scanErr, ErrOrionReserve)
		}
		err := bot.ActivateOrionDelivery(1, 123, 1772, false, func(string) bool { return true }, func() int64 { return floor })
		if floor != 1428 {
			require.ErrorIs(t, err, ErrOrionReserve)
			require.Zero(t, activations.Load())
			require.Zero(t, scans.Load())
		} else {
			require.NoError(t, err)
			require.EqualValues(t, 1, activations.Load())
		}
	}
	require.EqualValues(t, 1, scans.Load())

	// The displayed value stays at 660 while the maximum changes between scans.
	maxLevel.Store(711)
	require.NoError(t, bot.ScanOrion(1, 50, func() int64 { return 1428 }))
	require.EqualValues(t, 2, scans.Load())

	used.Store(3)
	require.ErrorContains(t, bot.ScanOrion(1, 50, func() int64 { return 0 }), "limite")
	require.ErrorContains(t, bot.ActivateOrionDelivery(1, 123, 1772, false, func(string) bool { return true }, func() int64 { return 0 }), "limite")
	require.EqualValues(t, 2, scans.Load())
	require.EqualValues(t, 1, activations.Load())
	used.Store(1)
	maxLevel.Store(0)
	require.Error(t, bot.ScanOrion(1, 50, func() int64 { return 1428 }))
	require.EqualValues(t, 2, scans.Load())
}

func TestOrionRewardSummary(t *testing.T) {
	summary := func(content string) string {
		return orionRewardSummary([]byte(`<div id="orionMission">`+completedCard+`<div class="anomalyMission pve" data-space-object-id="456">`+content+`</div></div>`), 456)
	}
	require.Equal(t, "10 280 387 de métal, 31 937 734 de cristal, 8 506 324 de deutérium", summary(
		`<div class="missionCompletedRewards"><span>Métal</span><b>10.280.387</b><resource-icon class="crystal"></resource-icon>31&nbsp;937&nbsp;734<span>Deutérium 8 506 324</span></div>`))
	require.Equal(t, "8 007 436 de cristal", summary(`Récompenses possibles Cristal ≈24.022.308<div>Récompenses de mission</div>Cristal 8.007.436<div>Flottes</div>Métal 123`))
	for _, content := range []string{"", "Récompenses possibles Cristal 123", "Récompenses de mission Cristal ≈123", "Récompenses de mission Cristal 1.2M", "Récompenses de mission Cristal 123K"} {
		require.Equal(t, "ressources non précisées", summary(content))
	}
}

// La carte finale ne reprend ni le nom ni les coordonnées. Le bouton
// se trouve après le récapitulatif et le devis détaille quatre vagues.
func TestOrionRetraitJcJ552(t *testing.T) {
	origin := ogame.NewPlanetCoordinate(1, 29, 15)
	card := []byte(`<div id="orionMission"><div class="anomalyMission pvp" data-space-object-id="123">
 <div class="missionCompleted"><span class="missionCountdown missionCompletedTimer" data-seconds="3551"></span>
 <div class="missionCompletedRewards">Cristal 12.920.283 Deutérium 3.459.371 Métal 4.158.889</div>
 <p class="missionCompletedCost">Cout en lithium&nbsp;: 3.153.828</p></div>
 <div class="missionActionBar"><button class="collectRewards">Récupérer</button></div></div></div>`)
	generic, err := parseOrionMissions(card, origin)
	require.NoError(t, err)
	require.Empty(t, generic)
	limit, ready, err := trackedOrionReward(card, origin, 123, true)
	require.NoError(t, err)
	require.True(t, ready)
	require.EqualValues(t, 3153828, limit)
	require.Equal(t, "12 920 283 de cristal, 3 459 371 de deutérium, 4 158 889 de métal", orionRewardSummary(card, 123))
	quote := []byte(`<div class="orionCollectRewards" data-space-object-id="123">` +
		strings.Repeat(`<span class="cwCost">Cout en lithium&nbsp;: 788.457</span>`, 4) +
		`<a class="planetCoods">[1:29:15]</a><span class="collectTotal">Cout total&nbsp;: <span class="collectTotalValue">3.153.828</span></span>
 <button class="orionCollectConfirm">Accepter</button></div>`)
	cost, err := parseOrionRewardCost(quote, 123, origin)
	require.NoError(t, err)
	require.Equal(t, limit, cost)
	_, err = parseOrionRewardCost(quote, 123, ogame.NewPlanetCoordinate(1, 29, 14))
	require.Error(t, err)
}
