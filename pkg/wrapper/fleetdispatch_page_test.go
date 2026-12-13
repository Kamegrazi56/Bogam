package wrapper

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"

	"github.com/alaingilbert/ogame/pkg/device"
	v11_15_0 "github.com/alaingilbert/ogame/pkg/extractor/v11_15_0"
	"github.com/alaingilbert/ogame/pkg/httpclient"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFleetDispatchPage_V11(t *testing.T) {
	pageHTML, err := os.ReadFile("../../samples/v11.15.8/en/fleetdispatch_acs.html")
	require.NoError(t, err)

	got := parseFleetDispatchPage(pageHTML)
	assert.True(t, got.HasResources)
	assert.Equal(t, ogame.Resources{Metal: 5355000, Crystal: 5355000, Deuterium: 5355000}, got.Resources)

	assert.True(t, got.HasCurrentPlanet)
	assert.Equal(t, ogame.Coordinate{Galaxy: 3, System: 181, Position: 6, Type: ogame.PlanetType}, got.CurrentPlanet)

	assert.Equal(t, 0.5, got.DeutSaveFactor)
	assert.True(t, got.HasDonutGalaxy)
	assert.True(t, got.DonutGalaxy)
	assert.True(t, got.HasDonutSystem)
	assert.True(t, got.DonutSystem)
	assert.Equal(t, int64(5), got.MaxGalaxy)
	assert.Equal(t, int64(499), got.MaxSystem)
	assert.Equal(t, int64(4), got.SpeedFleetPeaceful)
	assert.Equal(t, int64(1), got.SpeedFleetWar)
	assert.Equal(t, int64(1), got.SpeedFleetHolding)

	lc, ok := got.ShipsData[ogame.LargeCargoID]
	require.True(t, ok)
	assert.Equal(t, float64(25000), lc.BaseCargoCapacity)
	assert.Equal(t, float64(25), lc.FuelConsumption)
	assert.Equal(t, float64(9000), lc.Speed)
	assert.Equal(t, float64(25), lc.fuelPerShip(got.DeutSaveFactor))

	hf, ok := got.ShipsData[ogame.HeavyFighterID]
	require.True(t, ok)
	assert.Equal(t, float64(37), hf.FuelConsumption)
	assert.Equal(t, float64(37), hf.fuelPerShip(got.DeutSaveFactor))
}

func TestParseFleetDispatchPage_V7(t *testing.T) {
	pageHTML, err := os.ReadFile("../../samples/v7/fleetdispatch.html")
	require.NoError(t, err)

	got := parseFleetDispatchPage(pageHTML)
	assert.True(t, got.HasResources)
	assert.Equal(t, ogame.Resources{Metal: 1, Crystal: 0, Deuterium: 1}, got.Resources)

	assert.True(t, got.HasCurrentPlanet)
	assert.Equal(t, ogame.Coordinate{Galaxy: 9, System: 297, Position: 12, Type: ogame.PlanetType}, got.CurrentPlanet)
	assert.Equal(t, 1.0, got.DeutSaveFactor)
	assert.Equal(t, int64(4), got.SpeedFleet)

	lc, ok := got.ShipsData[ogame.LargeCargoID]
	require.True(t, ok)
	// Collector (+25 %) already included by OGame server in baseCargoCapacity.
	assert.Equal(t, float64(31250), lc.BaseCargoCapacity)
	assert.Equal(t, float64(0), lc.FuelConsumption)
	assert.Equal(t, float64(50), lc.BaseFuelConsumption)
	assert.Equal(t, float64(50), lc.fuelPerShip(got.DeutSaveFactor))
	assert.Equal(t, float64(13125), lc.Speed)
}

func TestCalcFleetDispatchCargoAndFuel_SpeedAndSystemsSkip(t *testing.T) {
	pageHTML, err := os.ReadFile("../../samples/v11.15.8/en/fleetdispatch_acs.html")
	require.NoError(t, err)
	page := parseFleetDispatchPage(pageHTML)

	// Simulate Lifeforms + Collector cargo boost and reduced fuel consumption directly in shipsData.
	lc := page.ShipsData[ogame.LargeCargoID]
	lc.BaseCargoCapacity = 62500 // e.g. Hyperspace + Collector + LF bonuses
	lc.FuelConsumption = 18      // e.g. LF fuel reduction
	lc.Speed = 30000
	page.ShipsData[ogame.LargeCargoID] = lc

	origin := ogame.Coordinate{Galaxy: 3, System: 100, Position: 8, Type: ogame.MoonType}
	dest := ogame.Coordinate{Galaxy: 3, System: 200, Position: 8, Type: ogame.MoonType}
	ships := ogame.ShipsInfos{LargeCargo: 1000}
	serverData := ServerData{Galaxies: 5, Systems: 499, DonutGalaxy: true, DonutSystem: true, GlobalDeuteriumSaveFactor: 0.5, SpeedFleetPeaceful: 4}

	cargo100, fuel100, ok := calcFleetDispatchCargoAndFuel(page, origin, dest, ogame.HundredPercent, ships, ogame.Park, 0, 0, serverData)
	require.True(t, ok)
	assert.Equal(t, int64(62_500_000), cargo100)

	cargo10, fuel10, ok := calcFleetDispatchCargoAndFuel(page, origin, dest, ogame.TenPercent, ships, ogame.Park, 0, 0, serverData)
	require.True(t, ok)
	assert.Equal(t, cargo100, cargo10)
	// Lower speed must consume strictly less fuel so more deuterium is carried.
	assert.Less(t, fuel10, fuel100)

	// Skipping empty/inactive systems returned by checkTarget must strictly reduce fuel.
	_, fuelSkipped, ok := calcFleetDispatchCargoAndFuel(page, origin, dest, ogame.HundredPercent, ships, ogame.Park, 0, 40, serverData)
	require.True(t, ok)
	assert.Less(t, fuelSkipped, fuel100)

	// Verify exact match with CalcFlightTime when stats match standard ships.
	stdPage := parseFleetDispatchPage(pageHTML)
	originStd := ogame.Coordinate{Galaxy: 4, System: 116, Position: 12, Type: ogame.PlanetType}
	destStd := ogame.Coordinate{Galaxy: 3, System: 116, Position: 12, Type: ogame.PlanetType}
	stdPage.MaxGalaxy = 6
	stdPage.SpeedFleetPeaceful = 2
	// Match TestCalcFlightTime (line 175): LargeCargo 1931, Comb 18 -> speed 7500*(1+1.8)=21000, fuel 25.
	stdLC := stdPage.ShipsData[ogame.LargeCargoID]
	stdLC.Speed = 21000
	stdLC.FuelConsumption = 25
	stdPage.ShipsData[ogame.LargeCargoID] = stdLC
	_, exactFuel, ok := calcFleetDispatchCargoAndFuel(stdPage, originStd, destStd, ogame.HundredPercent, ogame.ShipsInfos{LargeCargo: 1931}, ogame.Park, 0, 0, serverData)
	require.True(t, ok)
	assert.Equal(t, int64(110336), exactFuel)
}

func TestComputeAllResourcesLoad(t *testing.T) {
	// Everything fits: takes 100 % metal, 100 % crystal, and 100 % (deuterium - fuel).
	res := ogame.Resources{Metal: 4_000_000, Crystal: 2_000_000, Deuterium: 1_000_000}
	load, err := computeAllResourcesLoad(res, 100_000_000, 12_345)
	require.NoError(t, err)
	assert.Equal(t, ogame.Resources{Metal: 4_000_000, Crystal: 2_000_000, Deuterium: 987_655}, load)

	// Cargo smaller than resources: fills 100 % of (cargo - fuel) in Deuterium -> Crystal -> Metal order, no overflow with trillions.
	big := ogame.Resources{Metal: 10_000_000_000_000, Crystal: 5_000_000_000_000, Deuterium: 2_000_000_000_000}
	load, err = computeAllResourcesLoad(big, 8_000_000_000_000, 500_000_000_000)
	require.NoError(t, err)
	assert.Equal(t, ogame.Resources{
		Deuterium: 1_500_000_000_000,
		Crystal:   5_000_000_000_000,
		Metal:     1_000_000_000_000,
	}, load)
	assert.Equal(t, int64(7_500_000_000_000), load.Total())

	// Not enough deuterium for fuel: returns ErrNotEnoughDeuterium.
	_, err = computeAllResourcesLoad(ogame.Resources{Metal: 1000, Crystal: 1000, Deuterium: 500}, 100_000, 501)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ogame.ErrNotEnoughDeuterium))

	// No remaining cargo space after fuel: sends empty fleet safely.
	load, err = computeAllResourcesLoad(res, 10_000, 12_000)
	require.NoError(t, err)
	assert.Equal(t, ogame.Resources{}, load)
}

func newTestBotForHTTP(t *testing.T, serverURL string) *OGame {
	t.Helper()
	dev := &device.Device{}
	dev.SetClient(httpclient.NewClient("test-ua"))
	bot, err := NewNoLogin(dev, "test", "user", "pass", "fr")
	require.NoError(t, err)
	bot.extractor = v11_15_0.NewExtractor()
	bot.isEnabledAtom.Store(true)
	bot.isLoggedInAtom.Store(true)
	bot.isConnectedAtom.Store(true)
	bot.cache.serverURL = serverURL
	bot.cache.serverData = ServerData{
		Version:                    "13.0.0",
		Galaxies:                   5,
		Systems:                    499,
		DonutGalaxy:                true,
		DonutSystem:                true,
		GlobalDeuteriumSaveFactor:  0.5,
		SpeedFleetPeaceful:         4,
		SpeedFleetWar:              1,
		SpeedFleetHolding:          1,
		FleetIgnoreEmptySystems:    true,
		FleetIgnoreInactiveSystems: true,
	}
	return bot
}

func TestCheckTargetUpdatesCachedToken(t *testing.T) {
	var seenTokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		seenTokens = append(seenTokens, r.FormValue("token"))
		next := "tok-" + strconv.Itoa(len(seenTokens)+1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"targetOk":true,"status":"success","message":"ok","emptySystems":12,"inactiveSystems":5,"newAjaxToken":"` + next + `"}`))
	}))
	defer srv.Close()

	bot := newTestBotForHTTP(t, srv.URL)
	bot.cache.token = "tok-1"
	dest := ogame.Coordinate{Galaxy: 3, System: 200, Position: 8, Type: ogame.MoonType}

	res1, err := bot.checkTarget(ogame.ShipsInfos{LargeCargo: 100}, dest)
	require.NoError(t, err)
	assert.Equal(t, int64(12), res1.EmptySystems)
	assert.Equal(t, "tok-2", bot.cache.token)

	res2, err := bot.checkTarget(ogame.ShipsInfos{LargeCargo: 100}, dest)
	require.NoError(t, err)
	assert.Equal(t, int64(5), res2.InactiveSystems)
	assert.Equal(t, "tok-3", bot.cache.token)
	assert.Equal(t, []string{"tok-1", "tok-2"}, seenTokens)
}

func TestSendFleetAllResources_EndToEndMockHTTP(t *testing.T) {
	makeFleetDispatchHTML := func(metal, crystal, deut int64) string {
		return `<!doctype html><html><head><meta name="ogame-session" content="testsession123"/></head><body id="fleetdispatch">
<a href="?page=logout">Logout</a>
<div id="planetList">
  <div id="planet-1" class="smallplanet">
    <a class="planetlink" href="?cp=1"><span class="planet-koords">[3:100:8]</span></a>
    <a class="moonlink" href="?cp=101"></a>
  </div>
</div>
<div id="fleetdispatchcomponent">
<script type="text/javascript">
var token = "tok-page";
var FLEET_DEUTERIUM_SAVE_FACTOR = 0.5;
var shipsData = {"203":{"id":203,"name":"Large Cargo","baseFuelCapacity":25000,"baseCargoCapacity":60000,"fuelConsumption":18,"speed":30000}};
var DONUT_GALAXY = 1;
var DONUT_SYSTEM = 1;
var MAX_GALAXY = 5;
var MAX_SYSTEM = 499;
var SPEEDFAKTOR_FLEET_PEACEFUL = 4;
var SPEEDFAKTOR_FLEET_WAR = 1;
var SPEEDFAKTOR_FLEET_HOLDING = 1;
var currentPlanet = {"galaxy":3,"system":100,"position":8,"type":3,"name":"Lune"};
var shipsOnPlanet = [{"id":203,"number":1000}];
var metalOnPlanet = ` + strconv.FormatInt(metal, 10) + `;
var crystalOnPlanet = ` + strconv.FormatInt(crystal, 10) + `;
var deuteriumOnPlanet = ` + strconv.FormatInt(deut, 10) + `;
</script>
<div id="civil"><li class="transporterLarge" data-technology="203"><span class="amount" data-value="1000">1000</span></li></div>
</div></body></html>`
	}

	makeMovementHTML := func(sent bool, metal, crystal, deut int64) string {
		fleetDiv := ""
		if sent {
			fleetDiv = `<div class="fleetDetails detailsOpened" id="fleet999" data-mission-type="4" data-return-flight="false" data-arrival-time="1700003600">
  <span class="originData">
    <span class="originCoords"><a href="#">[3:100:8]</a></span>
    <span class="originPlanet"><figure class="planetIcon moon"></figure>Lune</span>
  </span>
  <span class="starStreak"><div id="bl999"><div class="htmlTooltip"><table class="fleetinfo">
    <tr><th colspan="2">Ships:</th></tr>
    <tr><td>Large Cargo:</td><td class="value">1.000</td></tr>
    <tr><td colspan="2">&nbsp;</td></tr>
    <tr><th colspan="2">Shipment:</th></tr>
    <tr><td>Metal:</td><td class="value">` + strconv.FormatInt(metal, 10) + `</td></tr>
    <tr><td>Crystal:</td><td class="value">` + strconv.FormatInt(crystal, 10) + `</td></tr>
    <tr><td>Deuterium:</td><td class="value">` + strconv.FormatInt(deut, 10) + `</td></tr>
  </table></div></div></span>
  <span class="destinationData">
    <span class="destinationPlanet"><span><figure class="planetIcon moon"></figure>Lune2</span></span>
    <span class="destinationCoords"><a href="#">[3:200:8]</a></span>
  </span>
  <span class="openDetails"><a class="openCloseDetails" data-mission-id="999" data-end-time="1700003600"></a></span>
</div>`
		}
		return `<!doctype html><html><head><meta name="ogame-session" content="testsession123"/><meta name="ogame-timestamp" content="1700000000"/><meta name="ogame-planet-coordinates" content="3:100:8"/><meta name="ogame-planet-type" content="moon"/></head>
<body id="movement"><a href="?page=logout">Logout</a>
<span class="fleetSlots"><span class="current">0</span>/<span class="all">10</span></span>` + fleetDiv + `</body></html>`
	}

	var sentForm url.Values
	var sendCalls int
	currentDeut := int64(10_000_000)
	fleetSent := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("action") {
		case "checkTarget":
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "tok-page", r.FormValue("token"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"targetOk":true,"status":"success","message":"ok","emptySystems":30,"inactiveSystems":10,"newAjaxToken":"tok-send"}`))
			return
		case "sendFleet":
			require.NoError(t, r.ParseForm())
			sendCalls++
			sentForm = r.Form
			fleetSent = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"message":"Your fleet has been successfully sent.","fleetSendingToken":"tok-after"}`))
			return
		}
		switch q.Get("component") {
		case "fleetdispatch":
			_, _ = w.Write([]byte(makeFleetDispatchHTML(40_000_000, 20_000_000, currentDeut)))
		case "movement":
			m, _ := strconv.ParseInt(sentForm.Get("metal"), 10, 64)
			c, _ := strconv.ParseInt(sentForm.Get("crystal"), 10, 64)
			d, _ := strconv.ParseInt(sentForm.Get("deuterium"), 10, 64)
			_, _ = w.Write([]byte(makeMovementHTML(fleetSent, m, c, d)))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	bot := newTestBotForHTTP(t, srv.URL)
	origin := ogame.Coordinate{Galaxy: 3, System: 100, Position: 8, Type: ogame.MoonType}
	dest := ogame.Coordinate{Galaxy: 3, System: 200, Position: 8, Type: ogame.MoonType}
	ships := ogame.ShipsInfos{LargeCargo: 1000}

	// Expected exact fuel from fleetdispatch shipsData + checkTarget (30 empty + 10 inactive = 40 skipped).
	pageData := parseFleetDispatchPage([]byte(makeFleetDispatchHTML(40_000_000, 20_000_000, currentDeut)))
	_, expectedFuel10, ok := calcFleetDispatchCargoAndFuel(pageData, origin, dest, ogame.TenPercent, ships, ogame.Park, 0, 40, bot.cache.serverData)
	require.True(t, ok)

	// 1. Live send at 10 % speed: must load 100 % deuterium - exactFuel10, 100 % crystal, and metal up to exact 60M shipsData cargo.
	currentDeut = 10_000_000
	sentForm = nil
	sendCalls = 0
	fleetSent = false
	fleet, err := bot.sendFleet(ogame.CelestialID(101), ships, ogame.TenPercent, dest, ogame.Park, ogame.Resources{}, 0, 0, true, true)
	require.NoError(t, err)
	assert.Equal(t, 1, sendCalls)
	assert.Equal(t, "tok-send", sentForm.Get("token"))
	assert.Equal(t, "1", sentForm.Get("speed"))
	assert.Equal(t, strconv.FormatInt(10_000_000-expectedFuel10, 10), sentForm.Get("deuterium"))
	assert.Equal(t, "20000000", sentForm.Get("crystal"))
	assert.Equal(t, "30000000", sentForm.Get("metal"))
	assert.Equal(t, int64(10_000_000-expectedFuel10), fleet.Resources.Deuterium)

	// 2. Live send at 100 % speed: higher fuel consumption -> exact deuterium loaded adjusts for 100 % speed!
	_, expectedFuel100, ok := calcFleetDispatchCargoAndFuel(pageData, origin, dest, ogame.HundredPercent, ships, ogame.Park, 0, 40, bot.cache.serverData)
	require.True(t, ok)
	assert.Greater(t, expectedFuel100, expectedFuel10)
	sentForm = nil
	sendCalls = 0
	fleetSent = false
	_, err = bot.sendFleet(ogame.CelestialID(101), ships, ogame.HundredPercent, dest, ogame.Park, ogame.Resources{}, 0, 0, true, true)
	require.NoError(t, err)
	assert.Equal(t, "10", sentForm.Get("speed"))
	assert.Equal(t, strconv.FormatInt(10_000_000-expectedFuel100, 10), sentForm.Get("deuterium"))

	// 3. Not enough deuterium for chosen speed: returns ErrNotEnoughDeuterium, updates token, never calls sendFleet.
	currentDeut = expectedFuel10 - 1
	sendCalls = 0
	fleetSent = false
	_, err = bot.sendFleet(ogame.CelestialID(101), ships, ogame.TenPercent, dest, ogame.Park, ogame.Resources{}, 0, 0, true, true)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ogame.ErrNotEnoughDeuterium))
	assert.Equal(t, 0, sendCalls)
	assert.Equal(t, "tok-send", bot.cache.token)
}
