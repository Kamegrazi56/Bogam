package wrapper

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
)

func TestVerifyOrionFleetOrigin(t *testing.T) {
	page := []byte(`<script>var currentPlanet = {"galaxy":2,"system":258,"position":15,"type":1};</script>`)
	require.NoError(t, verifyOrionFleetOrigin(page, ogame.NewPlanetCoordinate(2, 258, 15)))
	require.Error(t, verifyOrionFleetOrigin(page, ogame.NewPlanetCoordinate(6, 135, 15)))
	require.Error(t, verifyOrionFleetOrigin(page, ogame.NewMoonCoordinate(2, 258, 15)))
	require.Error(t, verifyOrionFleetOrigin(nil, ogame.NewPlanetCoordinate(2, 258, 15)))
}

func TestOrionDeliveryTarget(t *testing.T) {
	html := func(mode, fleet string) []byte {
		return []byte(fmt.Sprintf(`<div class="anomalyMission %s" data-space-object-id="123">
			<span class="titleTypeIcon delivery"></span>%s
			<div class="targetNode"><span class="missionCountdown" data-seconds="4476"></span></div>
			<button class="primaryAction" onclick="window.location='https://game.example/game/index.php?page=ingame&amp;component=fleetdispatch&amp;galaxy=2&amp;system=255&amp;position=11&amp;type=4&amp;mission=14'">Envoyer</button>
		</div>`, mode, fleet))
	}
	target, secondsUntilWave, err := orionDeliveryTarget(html("pve", ""), 123, false, func(string) bool { return true })
	require.NoError(t, err)
	require.Equal(t, ogame.Coordinate{Galaxy: 2, System: 255, Position: 11, Type: ogame.AnomalyType}, target)
	require.EqualValues(t, 4476, secondsUntilWave.first)
	_, _, err = orionDeliveryTarget(html("pvp", ""), 123, false, func(string) bool { return true })
	require.Error(t, err)
	_, _, err = orionDeliveryTarget(html("pve", `<span class="ownFleet"></span>`), 123, false, func(string) bool { return true })
	require.Error(t, err)
}

func TestVerifyOrionArrival(t *testing.T) {
	require.NoError(t, verifyOrionArrival(time.Now(), 4476, 954))
	require.Error(t, verifyOrionArrival(time.Now(), 4476, 4923))
	require.Error(t, verifyOrionArrival(time.Now().Add(-30*time.Second), 100, 80))
	require.Error(t, verifyOrionArrival(time.Now(), 100, 0))
}

func TestOrionScanQuote(t *testing.T) {
	var quote orionScanQuote
	require.NoError(t, json.Unmarshal([]byte(`{"scanCost":1772,"currentLithium":3200.5,"newAjaxToken":"token"}`), &quote))
	require.NoError(t, quote.verify(1772))
	require.Error(t, quote.verify(1771))

	var insufficient orionScanQuote
	require.NoError(t, json.Unmarshal([]byte(`{"scanCost":1772,"currentLithium":1771.99,"newAjaxToken":"token"}`), &insufficient))
	require.Error(t, insufficient.verify(1772))
	require.Error(t, (orionScanQuote{}).verify(1772))
}

func TestParseOrionDeliveries(t *testing.T) {
	card := func(mode, kind, buttonAttrs, cost string, id int) string {
		return fmt.Sprintf(`<div class="scannerResultCard">
			<div class="scannerResultTitle">
				<span class="scannerResultName">Livraison</span>
				<span class="scannerResultTypeIcon %s"></span>
			</div>
			<div class="scannerResultRow header"><span class="cell">Niveau</span></div>
			<div class="scannerResultRow">
				<span class="cell">473</span>
				<span class="cell"><span class="titleTypeIcon %s"></span></span>
				<span class="cell" data-tooltip-title="%s"><lithium-icon></lithium-icon>706K</span>
			</div>
			<button class="discoverButton" onclick="scanner.discoverAnomaly(this, %d)" %s>Rechercher</button>
		</div>`, mode, kind, cost, id, buttonAttrs)
	}
	html := `<div id="scanner">` +
		card("pve", "delivery", "", "706.217", 100) +
		card("pvp", "delivery", "", "706.217", 101) +
		card("pve", "pvp", "", "706.217", 102) +
		card("pve", "delivery", "disabled", "706.217", 103) +
		card("pve", "delivery", "", "706K", 104) + `</div>`

	got, err := parseOrionDeliveries([]byte(html))
	require.NoError(t, err)
	require.Equal(t, []OrionDelivery{{ID: 100, Name: "Livraison", Level: 473, RewardLithiumCost: 706217}}, got)
}

func TestParseOrionDeliveriesEmptyOrMissingScanner(t *testing.T) {
	got, err := parseOrionDeliveries([]byte(`<div id="scanner"></div>`))
	require.NoError(t, err)
	require.Empty(t, got)

	_, err = parseOrionDeliveries([]byte(`<h1>Connexion</h1>`))
	require.Error(t, err)
}

func TestOrionRewardCost(t *testing.T) {
	offer := func(extra, buttonAttr string) []byte {
		return []byte(`<div class="orionCollectRewards" data-space-object-id="33727706">
			<div class="cwCost">Cout en lithium : 431.400</div>
			<div>Cout total : 862.800</div>` + extra + `
			<button class="orionCollectConfirm" ` + buttonAttr + `>Accepter</button>
		</div>`)
	}
	cost, err := parseOrionRewardCost(offer("", ""), 33727706, ogame.Coordinate{})
	require.NoError(t, err)
	require.EqualValues(t, 862800, cost)
	_, err = parseOrionRewardCost(offer("", ""), 123, ogame.Coordinate{})
	require.Error(t, err)
	_, err = parseOrionRewardCost(offer("<div>Antimatière : 51</div>", ""), 33727706, ogame.Coordinate{})
	require.Error(t, err)
	_, err = parseOrionRewardCost(offer("", "disabled"), 33727706, ogame.Coordinate{})
	require.Error(t, err)
}

func TestOrionScanParams(t *testing.T) {
	body := []byte(`<div id="scanner"><input id="anomalyLevelInput" value="535" data-max="596" />
	<span class="scannerRangeSelected" data-value="10">10 systèmes</span></div>`)
	level, scanRange, err := orionScanParams(body, 150)
	require.NoError(t, err)
	require.Equal(t, "596", level)
	require.Equal(t, "150", scanRange)
	_, _, err = orionScanParams(body, 20)
	require.Error(t, err)
	_, _, err = orionScanParams([]byte(`<div id="scanner"><input id="anomalyLevelInput" value="535"></div>`), 10)
	require.Error(t, err)
}

func TestOrionCargoExactMargin(t *testing.T) {
	body := []byte(`<div class="anomalyMission" data-space-object-id="1">
	  <div class="fleetTooltip"><div class="fleetTooltipRow">
	    <span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">2</span>
	  </div></div>
	  <div class="fleetTooltip"><div class="fleetTooltipRow">
	    <span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">4</span>
	  </div></div>
	  <div class="fleetTooltip"><div class="fleetTooltipRow">
	    <span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">3</span>
	  </div></div></div>`)
	required, err := orionCargoForResources(body, 1, 0)
	require.NoError(t, err)
	require.EqualValues(t, 110_000, required)
	available := ogame.ShipsInfos{LargeCargo: 4, SmallCargo: 2}
	ships, err := orionCargoFleet(required, available, 25000, 5000)
	require.NoError(t, err)
	require.Equal(t, available, ships)
}

func TestOrionCargoFromLargestWave(t *testing.T) {
	body := []byte(`<div class="anomalyMission" data-space-object-id="33727706">
	  <div class="fleetTooltip"><div class="fleetTooltipRow">
	    <span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">200</span></div></div>
	  <div class="fleetTooltip"><div class="fleetTooltipRow">
	    <span class="fleetTooltipName">Petit transporteur</span><span class="fleetTooltipCount">1.476</span></div>
	    <div class="fleetTooltipRow"><span class="fleetTooltipName">Grand transporteur</span><span class="fleetTooltipCount">236</span></div>
	    <div class="fleetTooltipRow"><span class="fleetTooltipName">Sonde d'espionnage</span><span class="fleetTooltipCount">4.253</span></div></div>
	</div>`)
	required, err := orionCargoForResources(body, 33727706, 0)
	require.NoError(t, err)
	require.EqualValues(t, 14_608_000, required)
	ships, err := orionCargoFleet(required, ogame.ShipsInfos{LargeCargo: 600}, 25000, 5000)
	require.NoError(t, err)
	require.EqualValues(t, 585, ships.LargeCargo)
	ships, err = orionCargoFleet(required, ogame.ShipsInfos{LargeCargo: 500, SmallCargo: 422}, 25000, 5000)
	require.NoError(t, err)
	require.EqualValues(t, 500, ships.LargeCargo)
	require.EqualValues(t, 422, ships.SmallCargo)
	_, err = orionCargoFleet(required, ogame.ShipsInfos{LargeCargo: 500, SmallCargo: 421}, 25000, 5000)
	require.Error(t, err)
}

func TestOrionNomAvantEnvoi(t *testing.T) {
	body := []byte(`<div id="orionMission"><div class="anomalyMission pve" data-space-object-id="123">
 <h3><span class="titleTypeIcon delivery"></span>Livraison cristal</h3>
 <span class="missionCountdown" data-seconds="4476"></span>
 <button class="primaryAction" onclick="window.location='https://game.example/game/index.php?page=ingame&amp;component=fleetdispatch&amp;galaxy=2&amp;system=255&amp;position=11&amp;type=4&amp;mission=14'">Envoyer</button>
 </div></div>`)
	missions, err := parseOrionMissions(body, ogame.Coordinate{})
	require.NoError(t, err)
	require.Len(t, missions, 1)
	require.Equal(t, "Livraison cristal", missions[0].Name)
	_, _, err = orionDeliveryTarget(body, 123, false, func(n string) bool { return n == "Métal" })
	require.Error(t, err)
	_, _, err = orionDeliveryTarget(body, 123, false, func(n string) bool { return n == "Livraison cristal" })
	require.NoError(t, err)
}

func TestOrionCatalogueSecteurs(t *testing.T) {
	card := func(name, sector, kind string) string {
		return fmt.Sprintf(`<div class="scannerResultCard"><div class="scannerResultTitle">
 <span class="scannerResultName">%s</span><span class="scannerResultTypeIcon tooltip %s"></span></div>
 <div class="scannerResultRow"><span class="scannerResultTypeIcon %s titleTypeIcon"></span></div></div>`, name, sector, kind)
	}
	body := []byte(`<div id="scanner">` + card("Sauvetage", "pve", "pvp") + card("Sauvetage", "pvp", "pvp") + card("Sauvetage", "pve", "pvp") + card("Livraison&nbsp;: métal", "pve", "delivery") + card("Nébuleuse mystérieuse", "pvp", "delivery") + card("Inconnue", "pve", "other") + card("Ambiguë", "pve pvp", "delivery") + "</div>")
	got, err := parseOrionOffers(body)
	require.NoError(t, err)
	require.Equal(t, []OrionOffer{{"Sauvetage", "combats_jce"}, {"Sauvetage", "combats_jcj"}, {"Livraison : métal", "livraisons_jce"}, {"Nébuleuse mystérieuse", "livraisons_jcj"}}, got)
}

func TestOrionLivraisonCristal(t *testing.T) {
	offers, err := parseOrionDeliveries([]byte(`<div id="scanner"><div class="scannerResultCard">
 <div class="scannerResultTitle"><span class="scannerResultName">Livraison cristal</span><span class="scannerResultTypeIcon pve"></span></div>
 <div class="scannerResultRow"><span class="cell">529</span><span class="cell"><a>[5:45:5]</a><span class="titleTypeIcon delivery"></span></span><span title="708.358"><lithium-icon></lithium-icon></span></div>
 <div class="scannerResultRewards"><div class="rewardLine"><resource-icon class="crystal"></resource-icon><span class="rewardAmount">≈2.780.276</span></div></div>
 <button class="discoverButton" onclick="scanner.discoverAnomaly(this, 177020)"></button></div></div>`))
	require.NoError(t, err)
	require.Len(t, offers, 1)
	offer := offers[0]
	require.Equal(t, OrionCrystal, offer.Resources)
	require.EqualValues(t, 2780276, offer.EstimatedCargo)
	require.EqualValues(t, 708358, offer.RewardLithiumCost)
	require.Equal(t, ogame.Coordinate{Galaxy: 5, System: 45, Position: 5, Type: ogame.AnomalyType}, offer.Target)
	page := parseFleetDispatchPage([]byte(`<script>var currentPlanet={"galaxy":5,"system":50,"position":14,"type":1};
 var shipsData={"203":{"id":203,"baseCargoCapacity":111211,"fuelConsumption":25,"speed":44989}};</script>`))
	page.Resources.Deuterium = 100000
	server := ServerData{Galaxies: 9, Systems: 499, SpeedFleetWar: 3, SpeedFleetPeaceful: 1}
	ships := ogame.ShipsInfos{LargeCargo: 200}
	plan, err := planOrionFleet(page, ships, offer.Target, 11682000, orionWaves{2200, 2200}, server)
	require.NoError(t, err)
	require.EqualValues(t, 106, plan.ships.LargeCargo)
	require.EqualValues(t, 1, plan.hours)
	require.EqualValues(t, 983, plan.duration)
	plan, err = planOrionFleet(page, ships, offer.Target, 111211, orionWaves{2200, 5000}, server)
	require.NoError(t, err)
	require.EqualValues(t, 2, plan.ships.LargeCargo)
	require.EqualValues(t, 2, plan.hours)
	_, err = planOrionFleet(page, ships, offer.Target, 11682000, orionWaves{900, 2200}, server)
	require.ErrorIs(t, err, ErrOrionDeparture)
	page.Resources.Deuterium = 0
	_, err = planOrionFleet(page, ships, offer.Target, 11682000, orionWaves{2200, 2200}, server)
	require.ErrorIs(t, err, ErrOrionDeparture)
}

func TestOrionStationnement(t *testing.T) {
	var check CheckTargetResponse
	require.NoError(t, json.Unmarshal([]byte(`{"orders":{"14":true},"anomalyMaxHoldingTime":1}`), &check))
	data := url.Values{}
	require.NoError(t, setOrionHoldingTime(data, check, 0))
	require.Equal(t, "1", data.Get("holdingtime"))
	require.Error(t, setOrionHoldingTime(data, check, 2))
	check.AnomalyMaxHoldingTime = 4
	require.Error(t, setOrionHoldingTime(data, check, 3))
	check.Orders.Num14 = false
	require.Error(t, setOrionHoldingTime(data, check, 1))
}
