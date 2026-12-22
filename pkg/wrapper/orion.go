package wrapper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// OrionDelivery is a delivery from the Orion scanner.
type OrionDelivery struct {
	PvP               bool
	Target            ogame.Coordinate
	EstimatedCargo    int64
	ID                int64
	Name              string
	Level             int64
	RewardLithiumCost int64
}

var orionDiscoveryAction = regexp.MustCompile(`^scanner\.discoverAnomaly\(this,\s*([0-9]+)\);?$`)
var orionLithiumAmount = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:[., \x{00a0}\x{202f}][0-9]{3})+)$`)
var orionToken = regexp.MustCompile(`\bvar token\s*=\s*['"]([a-fA-F0-9]{32})['"]`)
var orionFleetLink = regexp.MustCompile(`^window\.location\s*=\s*['"]([^'"]+)['"];?$`)

func parseOrionDeliveries(body []byte) ([]OrionDelivery, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	scanner := doc.Find("#scanner")
	if scanner.Length() != 1 {
		return nil, errors.New("page du scanner Orion introuvable")
	}
	var deliveries []OrionDelivery
	scanner.Find(".scannerResultCard").Each(func(_ int, card *goquery.Selection) {
		sector := card.Find(".scannerResultTitle .scannerResultTypeIcon")
		if sector.Length() != 1 || sector.HasClass("pve") == sector.HasClass("pvp") {
			return
		}
		row := card.Find(".scannerResultRow").Not(".header")
		kind := row.Find(".titleTypeIcon")
		if row.Length() != 1 || kind.Length() != 1 || !kind.Is(".delivery") || kind.Is(".pvp") {
			return
		}
		button := card.Find("button.discoverButton")
		if button.Length() != 1 || button.Is(":disabled, .disabled, [aria-disabled=true]") {
			return
		}
		action := orionDiscoveryAction.FindStringSubmatch(strings.TrimSpace(button.AttrOr("onclick", "")))
		if action == nil {
			return
		}
		id, idErr := strconv.ParseInt(action[1], 10, 64)
		level, levelErr := strconv.ParseInt(strings.TrimSpace(row.ChildrenFiltered(".cell").First().Text()), 10, 64)
		costCell := row.Find("lithium-icon").Parent()
		if costCell.Length() != 1 {
			return
		}
		costText := strings.TrimSpace(costCell.AttrOr("data-tooltip-title", costCell.AttrOr("title", "")))
		if !orionLithiumAmount.MatchString(costText) {
			return
		}
		cost, costErr := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(costText), 10, 64)
		name := strings.Join(strings.Fields(card.Find(".scannerResultName").Text()), " ")
		if sector.HasClass("pvp") && name != orionPrecious {
			return
		}
		if idErr != nil || levelErr != nil || costErr != nil || id < 1 || level < 1 || name == "" {
			return
		}
		target, err := ogame.ParseCoord(strings.TrimSpace(row.Find(".cell a").Text()))
		if err == nil {
			target.Type = ogame.AnomalyType
		}
		deliveries = append(deliveries, OrionDelivery{PvP: sector.HasClass("pvp"), Target: target, EstimatedCargo: orionEstimate(card), ID: id, Name: name, Level: level, RewardLithiumCost: cost})
	})
	return deliveries, nil
}

// GetOrionDeliveries reads discovered deliveries without performing a scan.
func (b *OGame) GetOrionDeliveries(celestialID ogame.CelestialID) ([]OrionDelivery, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetOrionDeliveries")
	defer p.done()
	body, _, err := b.orionTab(celestialID, "scanner", "fetchScanner")
	if err != nil {
		return nil, err
	}
	return parseOrionDeliveries(body)
}

func (b *OGame) orionTab(celestialID ogame.CelestialID, tab, action string) ([]byte, string, error) {
	if celestialID < 1 {
		return nil, "", errors.New("planète Orion invalide")
	}
	cp := strconv.FormatInt(int64(celestialID), 10)
	body, err := b.getPageContent(url.Values{
		"page": {"ingame"}, "component": {"orion"}, "tab": {tab}, "cp": {cp},
	})
	if err != nil {
		return nil, "", err
	}
	token, err := tokenOrion(body)
	if err != nil {
		return nil, "", err
	}
	raw, err := b.postPageContent(url.Values{
		"page": {"ingame"}, "component": {"orion"}, "action": {action}, "ajax": {"1"}, "cp": {cp},
	}, url.Values{"tab": {tab}, "token": {token}}, SkipRetry)
	if err != nil {
		return nil, "", err
	}
	var reply struct {
		Content struct {
			Orion string `json:"orion"`
		} `json:"content"`
		Token string `json:"newAjaxToken"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, "", fmt.Errorf("onglet Orion illisible : %w", err)
	}
	if reply.Content.Orion == "" || reply.Token == "" {
		return nil, "", errors.New("réponse de l’onglet Orion incomplète")
	}
	return []byte(reply.Content.Orion), reply.Token, nil
}

func tokenOrion(body []byte) (string, error) {
	match := orionToken.FindSubmatch(body)
	if match == nil {
		return "", errors.New("jeton Orion introuvable")
	}
	return string(match[1]), nil
}

type orionScanQuote struct {
	Cost    *float64 `json:"scanCost"`
	Lithium *float64 `json:"currentLithium"`
	Token   string   `json:"newAjaxToken"`
}

func (q orionScanQuote) verify(limit int64) error {
	if q.Cost == nil || q.Lithium == nil || q.Token == "" || *q.Cost < 0 || *q.Lithium < 0 {
		return errors.New("devis Orion incomplet")
	}
	if *q.Cost > float64(limit) || *q.Cost > *q.Lithium {
		return errors.New("le coût du scan dépasse le plafond ou le lithium disponible")
	}
	return nil
}

// ScanOrion reads the current maximum level for each scan and checks the live lithium balance.
func (b *OGame) ScanOrion(celestialID ogame.CelestialID, scanRange int, reserve func() int64) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("ScanOrion")
	defer p.done()
	body, token, err := b.orionTab(celestialID, "scanner", "fetchScanner")
	if err != nil {
		return err
	}
	levelText, rangeText, err := orionScanParams(body, scanRange)
	if err != nil {
		return err
	}
	raw, err := b.postOrion(celestialID, "fetchScanCost", url.Values{
		"anomalyQuantity": {levelText}, "scannerRange": {rangeText}, "token": {token},
	})
	if err != nil {
		return err
	}
	var quote orionScanQuote
	if err := json.Unmarshal(raw, &quote); err != nil {
		return fmt.Errorf("devis Orion illisible : %w", err)
	}
	if err := quote.verify(math.MaxInt64); err != nil {
		return err
	}
	if !orionAffordable(*quote.Lithium, *quote.Cost, reserve()) {
		return nil
	}
	return b.orionAction(celestialID, "performScan", url.Values{
		"anomalyQuantity": {levelText}, "range": {rangeText}, "force": {"0"}, "token": {quote.Token},
	})
}

func orionScanParams(body []byte, scanRange int) (string, string, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	if scanRange != 10 && scanRange != 50 && scanRange != 150 {
		return "", "", errors.New("portée du scanner Orion invalide")
	}
	input := doc.Find("#scanner #anomalyLevelInput")
	maxLevel, err := strconv.ParseInt(input.AttrOr("data-max", ""), 10, 64)
	if err != nil || maxLevel <= 0 || input.Length() != 1 {
		return "", "", errors.New("niveau maximum du scanner Orion introuvable")
	}
	return strconv.FormatInt(maxLevel, 10), strconv.Itoa(scanRange), nil
}

// ActivateOrionDelivery checks that the result still identifies a delivery in the expected sector before activating it.
func (b *OGame) ActivateOrionDelivery(celestialID ogame.CelestialID, id, maxRewardCost int64, pvp bool, allowed func(string) bool, reserve func() int64) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("ActivateOrionDelivery")
	defer p.done()
	body, token, err := b.orionTab(celestialID, "scanner", "fetchScanner")
	if err != nil {
		return err
	}
	deliveries, err := parseOrionDeliveries(body)
	if err != nil {
		return err
	}
	for _, delivery := range deliveries {
		if delivery.ID != id || delivery.PvP != pvp || delivery.RewardLithiumCost > maxRewardCost || !allowed(delivery.Name) {
			continue
		}
		// Ne pas engager une mission dont la récompense annoncée
		// serait déjà hors budget au moment de l’activation.
		balance, err := orionBalance(body)
		if err != nil {
			return err
		}
		if !orionAffordable(balance, float64(delivery.RewardLithiumCost), reserve()) {
			return ErrOrionReserve
		}
		return b.orionAction(celestialID, "activateMission", url.Values{
			"anomalyMissionId": {strconv.FormatInt(id, 10)}, "token": {token},
		})
	}
	return errors.New("livraison Orion introuvable ou trop chère")
}

var ErrOrionDispatchUnconfirmed = errors.New("envoi Orion non confirmé")

// SendOrionDelivery sends only cargo ships to an activated delivery for waves not covered by the current fleet.
// spaceObjectID is the ID from the missions overview, distinct from the scan result ID.
func (b *OGame) SendOrionDelivery(origin ogame.CelestialID, spaceObjectID int64, pvp bool, allowed func(string) bool) (ogame.Fleet, error) {
	if origin < 1 || spaceObjectID < 1 {
		return ogame.Fleet{}, errors.New("origine ou mission Orion invalide")
	}
	p := b.withPriority(taskRunner.Normal)
	p.begin("SendOrionDelivery")
	defer p.done()
	requestedAt := time.Now()
	body, _, err := b.orionTab(origin, "missions", "fetchMissions")
	if err != nil {
		return ogame.Fleet{}, err
	}
	var missionName string
	target, waves, err := orionDeliveryTarget(body, spaceObjectID, pvp, func(name string) bool {
		missionName = name
		return allowed(name)
	})
	if err != nil {
		return ogame.Fleet{}, err
	}
	required, err := orionCargoRequired(body, spaceObjectID)
	if err != nil {
		return ogame.Fleet{}, err
	}
	plan, err := b.orionDeparture(origin, target, required, waves)
	if err != nil {
		return ogame.Fleet{}, err
	}
	if err := verifyOrionArrival(requestedAt, waves.first, plan.duration); err != nil {
		return ogame.Fleet{}, fmt.Errorf("%w : %v", ErrOrionDeparture, err)
	}
	if !allowed(missionName) {
		return ogame.Fleet{}, errors.New("autorisation Orion retirée avant le départ")
	}
	submitted := false
	fleet, err := b.sendFleetChecked(origin, plan.ships, ogame.HundredPercent,
		target, ogame.VisitAnomaly, ogame.Resources{}, plan.hours, 0, true, false, func() error {
			if !allowed(missionName) {
				return errors.New("autorisation Orion retirée avant l’envoi")
			}
			if err := verifyOrionArrival(requestedAt, waves.first, plan.duration); err != nil {
				return err
			}
			submitted = true
			return nil
		})
	if submitted && err != nil {
		return fleet, errors.Join(ErrOrionDispatchUnconfirmed, err)
	}
	return fleet, err
}

func verifyOrionArrival(requestedAt time.Time, secondsUntilWave, secondsInFlight int64) error {
	if secondsUntilWave <= 0 || secondsInFlight <= 0 ||
		time.Since(requestedAt)+time.Duration(secondsInFlight)*time.Second >= time.Duration(secondsUntilWave)*time.Second {
		return errors.New("le transporteur ne peut pas arriver avant la vague Orion")
	}
	return nil
}

func verifyOrionFleetOrigin(body []byte, expected ogame.Coordinate) error {
	page := parseFleetDispatchPage(body)
	if !page.HasCurrentPlanet {
		return errors.New("la page de flotte ne permet pas de vérifier le départ Orion")
	}
	if !page.CurrentPlanet.Equal(expected) {
		return fmt.Errorf("départ Orion différent de celui demandé : %s au lieu de %s", page.CurrentPlanet, expected)
	}
	return nil
}

const orionPrecious = "Livraison précieuse"

// The active card has two icons, one for the sector and one for the mission type.
func orionDeliveryCard(row *goquery.Selection, pvp bool) bool {
	if row.Length() != 1 || row.Is(".pve") == pvp || row.Is(".pvp") != pvp {
		return false
	}
	icon := row.Find(".titleTypeIcon.delivery")
	if icon.Length() != 1 || icon.Is(".pvp,.pve") {
		return false
	}
	if !pvp {
		return true
	}
	return row.Find(".titleTypeIcon").Length() == 2 &&
		row.Find(".missionDetailsTitle .titleTypeIcon.pvp").Length() == 1 &&
		row.Find(".missionDetailsTitle .missionNameText").Length() == 1 &&
		orionMissionName(row) == orionPrecious
}

func orionMissionName(row *goquery.Selection) string {
	icon := row.Find(".titleTypeIcon.delivery")
	if icon.Length() != 1 {
		return ""
	}
	if name := row.Find(".missionDetailsTitle .missionNameText"); name.Length() == 1 {
		return strings.Join(strings.Fields(name.Text()), " ")
	}
	title := icon.Parent().Clone()
	title.Find(".titleTypeIcon").Remove()
	return strings.Join(strings.Fields(title.Text()), " ")
}

type orionWaves struct{ first, last int64 }

func orionDeliveryTarget(body []byte, spaceObjectID int64, pvp bool, allowed func(string) bool) (ogame.Coordinate, orionWaves, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return ogame.Coordinate{}, orionWaves{}, err
	}
	mission := doc.Find(fmt.Sprintf(`.anomalyMission[data-space-object-id="%d"]`, spaceObjectID))
	if !orionDeliveryCard(mission, pvp) {
		return ogame.Coordinate{}, orionWaves{}, errors.New("livraison Orion indisponible pour l’envoi")
	}
	if !allowed(orionMissionName(mission)) {
		return ogame.Coordinate{}, orionWaves{}, errors.New("livraison Orion non autorisée ou nom inconnu")
	}
	waves, err := orionSchedule(mission)
	if err != nil {
		return ogame.Coordinate{}, orionWaves{}, err
	}
	if waves.first == 0 {
		return ogame.Coordinate{}, orionWaves{}, errors.New("toutes les vagues Orion sont déjà couvertes")
	}
	button := mission.Find("button.primaryAction").Not(":disabled, .disabled, [aria-disabled=true]")
	link := orionFleetLink.FindStringSubmatch(strings.TrimSpace(button.AttrOr("onclick", "")))
	if button.Length() != 1 || link == nil {
		return ogame.Coordinate{}, orionWaves{}, errors.New("bouton d’envoi Orion introuvable")
	}
	targetURL, err := url.Parse(link[1])
	if err != nil {
		return ogame.Coordinate{}, orionWaves{}, err
	}
	params := targetURL.Query()
	if params.Get("component") != "fleetdispatch" || params.Get("type") != "4" || params.Get("mission") != "14" {
		return ogame.Coordinate{}, orionWaves{}, errors.New("le bouton Orion ne cible pas une visite d’anomalie")
	}
	target, err := ogame.ParseCoord(strings.Join([]string{params.Get("galaxy"), params.Get("system"), params.Get("position")}, ":"))
	if err != nil || target.Galaxy < 1 || target.System < 1 || target.Position < 1 {
		return ogame.Coordinate{}, orionWaves{}, errors.New("coordonnées Orion invalides")
	}
	target.Type = ogame.AnomalyType
	return target, waves, nil
}

func (b *OGame) postOrion(celestialID ogame.CelestialID, action string, payload url.Values) ([]byte, error) {
	return b.postPageContent(url.Values{
		"page": {"ingame"}, "component": {"orion"}, "action": {action}, "asJson": {"1"},
		"cp": {strconv.FormatInt(int64(celestialID), 10)},
	}, payload, SkipRetry)
}

func (b *OGame) orionAction(celestialID ogame.CelestialID, action string, payload url.Values) error {
	raw, err := b.postOrion(celestialID, action, payload)
	if err != nil {
		return fmt.Errorf("résultat Orion inconnu, consulter le jeu avant de réessayer : %w", err)
	}
	var response reponseConstruction
	if err := json.Unmarshal(raw, &response); err != nil {
		return fmt.Errorf("réponse Orion illisible, consulter le jeu avant de réessayer : %w", err)
	}
	if reason := response.refus(); reason != "" {
		return fmt.Errorf("le jeu a refusé l’action Orion : %s", reason)
	}
	return nil
}

// Delivery fleets need 10% more than the largest wave's base cargo capacity.
func orionCargoRequired(body []byte, id int64) (int64, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	var largest int64
	var invalid bool
	mission := doc.Find(fmt.Sprintf(`.anomalyMission[data-space-object-id="%d"]`, id))
	mission.Find(".fleetTooltip").FilterFunction(func(_ int, tip *goquery.Selection) bool {
		return tip.Closest(".fleetEventRow.own,.ownFleet").Length() == 0
	}).Each(func(_ int, tooltip *goquery.Selection) {
		var cargo int64
		tooltip.Find(".fleetTooltipRow").Each(func(_ int, row *goquery.Selection) {
			var capacity int64
			switch strings.ToLower(strings.TrimSpace(row.Find(".fleetTooltipName").Text())) {
			case "petit transporteur", "small cargo":
				capacity = 5000
			case "grand transporteur", "large cargo":
				capacity = 25000
			default:
				return
			}
			raw := strings.TrimSpace(row.Find(".fleetTooltipCount").Text())
			if !orionLithiumAmount.MatchString(raw) {
				invalid = true
				return
			}
			count, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(raw), 10, 64)
			if err == nil && count <= (math.MaxInt64-cargo)/capacity {
				cargo += count * capacity
			} else {
				invalid = true
			}
		})
		largest = max(largest, cargo)
	})
	if invalid || largest <= 0 {
		return 0, errors.New("capacité des vagues Orion introuvable")
	}
	margin := (largest-1)/10 + 1
	if largest > math.MaxInt64-margin {
		return 0, errors.New("capacité Orion trop élevée avec la marge de 10 %")
	}
	return largest + margin, nil
}

func orionCargoFleet(required int64, available ogame.ShipsInfos, largeCapacity, smallCapacity int64) (ogame.ShipsInfos, error) {
	if required <= 0 || (available.LargeCargo > 0 && largeCapacity <= 0) {
		return ogame.ShipsInfos{}, errors.New("soute Orion inconnue")
	}
	var large int64
	if available.LargeCargo > 0 {
		large = min(available.LargeCargo, (required-1)/largeCapacity+1)
	}
	remaining := required - large*largeCapacity
	var small int64
	if remaining > 0 {
		if smallCapacity <= 0 {
			return ogame.ShipsInfos{}, errors.New("soute PT Orion indisponible")
		}
		small = (remaining-1)/smallCapacity + 1
	}
	if small > available.SmallCargo {
		return ogame.ShipsInfos{}, errors.New("transporteurs insuffisants pour la livraison Orion")
	}
	return ogame.ShipsInfos{SmallCargo: small, LargeCargo: large}, nil
}
