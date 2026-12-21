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
	p := b.withPriority(taskRunner.Normal)
	p.begin("CheckOrionDeparture")
	defer p.done()
	if delivery.EstimatedCargo <= 0 || delivery.EstimatedCargo > math.MaxInt64/2 {
		return errors.New("estimation Orion indisponible")
	}
	_, slots, err := b.getFleets()
	if err != nil {
		return err
	}
	if slots.IsAllSlotsInUse(ogame.VisitAnomaly) {
		return ogame.ErrAllSlotsInUse
	}
	_, err = b.orionDeparture(origin, delivery.Target, delivery.EstimatedCargo+(delivery.EstimatedCargo+9)/10, orionWaves{})
	return err
}

func (b *OGame) orionDeparture(origin ogame.CelestialID, target ogame.Coordinate, required int64, waves orionWaves) (orionPlan, error) {
	c, err := b.getCachedCelestial(origin)
	if err != nil || c == nil || target.Type != ogame.AnomalyType || target.Galaxy < 1 || target.System < 1 || target.Position < 1 {
		return orionPlan{}, errors.New("trajet Orion inconnu")
	}
	html, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"fleetdispatch"}, "cp": {strconv.FormatInt(int64(origin), 10)}})
	if err != nil {
		return orionPlan{}, err
	}
	if err = verifyOrionFleetOrigin(html, c.GetCoordinate()); err != nil {
		return orionPlan{}, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return orionPlan{}, err
	}
	available, err := b.extractor.ExtractFleet1ShipsFromDoc(doc)
	if err != nil {
		return orionPlan{}, err
	}
	page := parseFleetDispatchPage(html)
	if !page.HasResources {
		page.Resources, err = b.extractor.ExtractResources(html)
		if err != nil {
			return orionPlan{}, err
		}
	}
	return planOrionFleet(page, available, target, required, waves, b.getServerData())
}

func planOrionFleet(page fleetDispatchPage, available ogame.ShipsInfos, target ogame.Coordinate, required int64, waves orionWaves, server ServerData) (orionPlan, error) {
	large := int64(page.ShipsData[ogame.LargeCargoID].BaseCargoCapacity)
	small := int64(page.ShipsData[ogame.SmallCargoID].BaseCargoCapacity)
	// Recalculate after adding ships, since the fuel itself occupies cargo space.
	gross := required
	for attempt := 0; attempt < 16; attempt++ {
		ships, err := orionCargoFleet(gross, available, large, small)
		if err != nil {
			return orionPlan{}, fmt.Errorf("%w : %v", ErrOrionDeparture, err)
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
