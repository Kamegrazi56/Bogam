package wrapper

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// ErrOrionDeparture only indicates a local feasibility failure BEFORE any dispatch.
var ErrOrionDeparture = errors.New("départ Orion impossible")

type orionPlan struct {
	ships           ogame.ShipsInfos
	duration, hours int64
}

func orionEstimate(card *goquery.Selection) int64 {
	var total int64
	for _, line := range card.Find(".scannerResultRewards .rewardLine").EachIter() {
		if line.Find("resource-icon.metal,resource-icon.crystal,resource-icon.deuterium").Length() != 1 {
			continue
		}
		amount := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line.Find(".rewardAmount").Text()), "≈"))
		if !orionLithiumAmount.MatchString(amount) {
			return 0
		}
		n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(amount), 10, 64)
		if err != nil || n > math.MaxInt64-total {
			return 0
		}
		total += n
	}
	return total
}

// CheckOrionDeparture checks the estimate before committing to a scanner result.
func (b *OGame) CheckOrionDeparture(origin ogame.CelestialID, delivery OrionDelivery) error {
	return b.CheckOrionMissionDeparture(origin, delivery, ogame.ShipsInfos{})
}

func (b *OGame) CheckOrionMissionDeparture(origin ogame.CelestialID, delivery OrionDelivery, ships ogame.ShipsInfos) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("CheckOrionDeparture")
	defer p.done()
	if delivery.Defense {
		if delivery.Name != OrionCombatName(delivery.PvP) || !validOrionDefenseFleet(ships) {
			return errors.New("combat Orion non configuré")
		}
		delivery.EstimatedCargo = 0
	} else if ships != (ogame.ShipsInfos{}) || delivery.EstimatedCargo <= 0 || delivery.EstimatedCargo > math.MaxInt64/2 {
		return errors.New("estimation Orion indisponible")
	}
	_, slots, err := b.getFleets()
	if err != nil {
		return err
	}
	if slots.IsAllSlotsInUse(ogame.VisitAnomaly) {
		return ogame.ErrAllSlotsInUse
	}
	_, err = b.orionOptions(origin, delivery.Target, delivery.EstimatedCargo+(delivery.EstimatedCargo+9)/10, orionWaves{}, ships)
	return err
}

func (b *OGame) orionOptions(origin ogame.CelestialID, target ogame.Coordinate, required int64, waves orionWaves, ships ogame.ShipsInfos) ([]orionPlan, error) {
	c, err := b.getCachedCelestial(origin)
	if err != nil || c == nil || target.Type != ogame.AnomalyType || target.Galaxy < 1 || target.System < 1 || target.Position < 1 {
		return nil, errors.New("trajet Orion inconnu")
	}
	html, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"fleetdispatch"}, "cp": {strconv.FormatInt(int64(origin), 10)}})
	if err != nil {
		return nil, err
	}
	if err = verifyOrionFleetOrigin(html, c.GetCoordinate()); err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return nil, err
	}
	available, err := b.extractor.ExtractFleet1ShipsFromDoc(doc)
	if err != nil {
		return nil, err
	}
	page := parseFleetDispatchPage(html)
	if !page.HasResources {
		page.Resources, err = b.extractor.ExtractResources(html)
		if err != nil {
			return nil, err
		}
	}
	server := b.getServerData()
	if ships == (ogame.ShipsInfos{}) {
		plan, err := planOrionFleet(page, available, target, required, waves, server)
		return []orionPlan{plan}, err
	}
	var options []orionPlan
	for _, candidate := range orionCandidates(ships, available) {
		plan, e := planOrionMission(page, available, target, required, waves, server, candidate)
		if e == nil {
			options = append(options, plan)
		}
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("%w : aucune flotte de combat disponible pour ce trajet", ErrOrionDeparture)
	}
	return options, nil
}

// Settings cap each ship type. Try escalating strengths and a military-only
// variant without ever drawing on unconfigured ships.
func orionCandidates(limit, available ogame.ShipsInfos) []ogame.ShipsInfos {
	var options []ogame.ShipsInfos
	seen := map[ogame.ShipsInfos]bool{}
	for _, pct := range []int64{50, 75, 90, 100} {
		var fleet, military ogame.ShipsInfos
		for id, n := range limit.IterFlyable() {
			count := min(n, available.ByID(id))
			if count <= 0 || count > 1000000 {
				continue
			}
			qty := (count*pct + 99) / 100
			fleet.Set(id, qty)
			if id.IsCombatShip() {
				military.Set(id, qty)
			}
		}
		for _, candidate := range []ogame.ShipsInfos{fleet, military} {
			if candidate.HasCombatShips() && !seen[candidate] {
				options = append(options, candidate)
				seen[candidate] = true
			}
		}
	}
	return options

}

func planOrionFleet(page fleetDispatchPage, available ogame.ShipsInfos, target ogame.Coordinate, required int64, waves orionWaves, server ServerData) (orionPlan, error) {
	return planOrionMission(page, available, target, required, waves, server, ogame.ShipsInfos{})
}
func planOrionMission(page fleetDispatchPage, available ogame.ShipsInfos, target ogame.Coordinate, required int64, waves orionWaves, server ServerData, combat ogame.ShipsInfos) (orionPlan, error) {
	defense := combat != (ogame.ShipsInfos{})
	if defense && (!validOrionDefenseFleet(combat) || !available.Has(combat)) {
		return orionPlan{}, fmt.Errorf("%w : flotte de défense indisponible", ErrOrionDeparture)
	}
	large := int64(page.ShipsData[ogame.LargeCargoID].BaseCargoCapacity)
	small := int64(page.ShipsData[ogame.SmallCargoID].BaseCargoCapacity)
	// Recalculate after adding ships, since the fuel itself occupies cargo space.
	gross := required
	for attempt := 0; attempt < 16; attempt++ {
		ships := combat
		if !defense {
			var err error
			ships, err = orionCargoFleet(gross, available, large, small)
			if err != nil {
				return orionPlan{}, fmt.Errorf("%w : %v", ErrOrionDeparture, err)
			}
		}
		hours := int64(1)
		for {
			cargo, fuel, duration, ok := fleetDispatchStats(page, page.CurrentPlanet, target, ogame.HundredPercent, ships, ogame.VisitAnomaly, hours, 0, server)
			if !ok || duration <= 0 || fuel <= 0 {
				return orionPlan{}, errors.New("données de vol Orion incomplètes")
			}
			if waves.first > 0 && duration >= waves.first {
				return orionPlan{}, fmt.Errorf("%w : vol trop long", ErrOrionDeparture)
			}
			if waves.last-duration >= hours*3600 {
				if hours >= 32 {
					return orionPlan{}, fmt.Errorf("%w : stationnement trop long", ErrOrionDeparture)
				}
				hours *= 2
				continue
			}
			if fuel > page.Resources.Deuterium {
				return orionPlan{}, fmt.Errorf("%w : deutérium insuffisant", ErrOrionDeparture)
			}
			if cargo-fuel >= required {
				return orionPlan{ships: ships, duration: duration, hours: hours}, nil
			}
			if defense {
				return orionPlan{}, fmt.Errorf("%w : carburant trop volumineux", ErrOrionDeparture)
			}
			if required > math.MaxInt64-fuel || required+fuel <= gross {
				return orionPlan{}, errors.New("soute Orion incohérente")
			}
			gross = required + fuel
			break
		}
	}
	return orionPlan{}, errors.New("calcul de la soute Orion sans résultat")
}

func setOrionHoldingTime(payload url.Values, check CheckTargetResponse, hours int64) error {
	if hours == 0 {
		hours = 1
	}
	if !check.Orders.Num14 || hours < 1 || hours > 32 || hours&(hours-1) != 0 || hours > check.AnomalyMaxHoldingTime {
		return errors.New("visite Orion ou durée de stationnement refusée par le jeu")
	}
	payload.Set("holdingtime", strconv.FormatInt(hours, 10))
	return nil
}

func validOrionDefenseFleet(ships ogame.ShipsInfos) bool {
	return ships.HasFlyableShips() && ships.Crawler == 0 && ships.SolarSatellite == 0
}

// SendOrionRecyclers only targets a debris field, never the anomaly itself.
func (b *OGame) SendOrionRecyclers(origin ogame.CelestialID, target ogame.Coordinate, count int64, beforeSend func() error) error {
	if origin <= 0 || !target.IsDebris() || target.Position < 1 || target.Position > 15 || count <= 0 || beforeSend == nil {
		return errors.New("récolte Orion invalide")
	}
	p := b.withPriority(taskRunner.Normal)
	p.begin("SendOrionRecyclers")
	defer p.done()
	_, err := b.sendFleetChecked(origin, ogame.ShipsInfos{Recycler: count}, ogame.HundredPercent, target, ogame.RecycleDebrisField, ogame.Resources{}, 0, 0, true, false, beforeSend)
	return err
}
