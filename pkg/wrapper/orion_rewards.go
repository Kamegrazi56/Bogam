package wrapper

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/gains"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
	"github.com/dustin/go-humanize"
)

// OrionMission keeps the actual departure even when viewed from another planet.
type OrionMission struct {
	Resources  OrionResources
	WaveTimes  []time.Time
	Defense    bool
	PvP        bool
	Origin     ogame.Coordinate
	Target     ogame.Coordinate
	Name       string
	ID         int64
	CanSend    bool
	CanCollect bool
	HasFleet   bool
	LastWaveIn int64
}

// GetOrionMissions reads activated deliveries and supported combat missions shown on the departure planet.
func (b *OGame) GetOrionMissions(origin ogame.CelestialID) ([]OrionMission, error) {
	missions, _, err := b.GetOrionOverview(origin)
	return missions, err
}

func (b *OGame) GetOrionOverview(origin ogame.CelestialID) ([]OrionMission, bool, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetOrionMissions")
	defer p.done()
	body, _, err := b.orionTab(origin, "missions", "fetchMissions")
	if err != nil {
		return nil, false, err
	}
	celestial, err := b.getCachedCelestial(origin)
	if err != nil || celestial == nil {
		return nil, false, errors.New("planète Orion inconnue")
	}
	return parseOrionOverview(body, celestial.GetCoordinate())
}

func parseOrionMissions(body []byte, origin ogame.Coordinate) ([]OrionMission, error) {
	missions, _, err := parseOrionOverview(body, origin)
	return missions, err
}

func parseOrionOverview(body []byte, origin ogame.Coordinate) ([]OrionMission, bool, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	root := doc.Find("#orionMission")
	if root.Length() != 1 {
		return nil, false, errors.New("aperçu Orion introuvable")
	}
	var missions []OrionMission
	root.Find(".anomalyMission").Each(func(_ int, row *goquery.Selection) {
		pvp := row.Is(".pvp")
		defense := orionCombatCard(row, pvp)
		if !defense && !orionDeliveryCard(row, pvp) {
			return
		}
		coords := row.Find(".missionRouteLabels .nodeCoords")
		coord := strings.TrimSpace(coords.First().Text())
		// Avant le départ JcJ, seule la destination est affichée.
		if (defense || pvp) && coords.Length() < 2 {
			coord = ""
		}
		got, err := ogame.ParseCoord(coord)
		belongsToOrigin := err == nil && got.Equal(origin)
		id, err := strconv.ParseInt(row.AttrOr("data-space-object-id", ""), 10, 64)
		if err != nil || id < 1 {
			return
		}
		fleet := row.Find(".ownFleet,.fleetEventRow.own").Length() > 0
		waves, timingErr := orionMissionSchedule(row, defense)
		collect := row.Find("button.collectRewards").Not(":disabled, .disabled, [aria-disabled=true]")
		var target ogame.Coordinate
		canSend := false
		if timingErr == nil && waves.first > 0 {
			var targetErr error
			target, _, targetErr = orionMissionTarget(body, id, pvp, defense, func(string) bool { return true })
			canSend = targetErr == nil
		}
		var times []time.Time
		if defense && canSend {
			times = orionWaveTimes(row)
		}
		name := orionMissionName(row)
		if defense {
			name = OrionCombatName(pvp)
		}
		missions = append(missions, OrionMission{Resources: orionResources(row), WaveTimes: times, Defense: defense, PvP: pvp, Origin: got, Target: target, ID: id, Name: name, CanSend: canSend, HasFleet: fleet, LastWaveIn: waves.last, CanCollect: !defense && !pvp && belongsToOrigin && collect.Length() == 1 && !orionWavePending(row)})
	})
	return missions, orionOverviewFree(doc), nil
}

var orionRewardTotal = regexp.MustCompile(`(?i)(?:co[uû]t total|total cost)[\s\p{Zs}]*:[\s\p{Zs}]*([0-9][0-9., \x{00a0}\x{202f}]*)`)
var orionPremiumText = regexp.MustCompile(`(?i)antimati[eè]re|dark matter`)

func parseOrionRewardCost(body []byte, id int64, expected ogame.Coordinate) (int64, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	offer := doc.Find(fmt.Sprintf(`.orionCollectRewards[data-space-object-id="%d"]`, id))
	button := offer.Find("button.orionCollectConfirm").Not(":disabled, .disabled, [aria-disabled=true]")
	if offer.Length() != 1 || button.Length() != 1 || orionPremiumText.MatchString(offer.Text()) {
		return 0, errors.New("devis de récompense Orion indisponible en lithium seul")
	}
	if expected.Galaxy > 0 {
		coords := offer.Find(".planetCoods")
		got, err := ogame.ParseCoord(strings.TrimSpace(coords.Text()))
		if coords.Length() != 1 || err != nil || !got.Equal(expected) {
			return 0, errors.New("destination de la récompense Orion différente du départ enregistré")
		}
	}
	match := orionRewardTotal.FindStringSubmatch(offer.Text())
	if match == nil {
		return 0, errors.New("coût total de la récompense Orion introuvable")
	}
	costText := strings.TrimSpace(match[1])
	if !orionLithiumAmount.MatchString(costText) {
		return 0, errors.New("coût de la récompense Orion illisible")
	}
	return strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(costText), 10, 64)
}

// CollectOrionDelivery handles untracked PvE rewards only. Completed PvP
// cards no longer identify the delivery, so require a saved mission and origin.
func (b *OGame) CollectOrionDelivery(origin ogame.CelestialID, id int64, reserve func() int64) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("CollectOrionDelivery")
	defer p.done()

	body, token, err := b.orionTab(origin, "missions", "fetchMissions")
	if err != nil {
		return err
	}
	celestial, err := b.getCachedCelestial(origin)
	if err != nil || celestial == nil {
		return errors.New("planète Orion inconnue")
	}
	missions, err := parseOrionMissions(body, celestial.GetCoordinate())
	if err != nil {
		return err
	}
	for _, mission := range missions {
		if mission.ID == id && !mission.PvP && mission.CanCollect {
			return b.collectOrionReward(origin, id, math.MaxInt64, token, body, reserve, nil)
		}
	}
	return errors.New("aucune récompense disponible pour cette livraison Orion")
}

func (b *OGame) collectOrionReward(origin ogame.CelestialID, id, maxLithium int64, token string, overview []byte, reserve func() int64, beforeSubmit func() error) error {
	idText := strconv.FormatInt(id, 10)
	body, err := b.getPageContent(url.Values{
		"page": {"componentOnly"}, "component": {"orion"}, "action": {"fetchCollectRewardsOverlay"},
		"ajax": {"1"}, "spaceObjectId": {idText}, "cp": {strconv.FormatInt(int64(origin), 10)},
	})
	if err != nil {
		return err
	}
	var expected ogame.Coordinate
	if beforeSubmit != nil {
		planet, err := b.getCachedCelestial(origin)
		if err != nil || planet == nil {
			return errors.New("planète Orion inconnue")
		}
		expected = planet.GetCoordinate()
	}
	cost, err := parseOrionRewardCost(body, id, expected)
	if err != nil {
		return err
	}
	balance, err := orionBalance(overview)
	if err != nil {
		return err
	}
	if !orionAffordable(balance, float64(cost), reserve()) {
		return ErrOrionReserve
	}
	if cost > maxLithium {
		return errors.New("le coût du retrait Orion dépasse le plafond")
	}
	if beforeSubmit != nil {
		if err := beforeSubmit(); err != nil {
			return err
		}
	}
	err = b.orionAction(origin, "collectRewards", url.Values{"spaceObjectId": {idText}, "token": {token}})
	if err != nil {
		return fmt.Errorf("mission %d, retrait non confirmé (devis de %s lithium) : %w", id, orionQuantity(cost), err)
	}
	butin := gains.Butin{}
	resume := lireButinOrion(overview, id, butin)
	if b.historique != nil {
		if len(butin) == 0 {
			log.Printf("Orion : gains illisibles pour la mission %d", id)
		} else if zone := b.zoneGains.Load(); zone != nil {
			recu := gains.Recu{ID: id, Jour: time.Now().In(zone).Format(time.DateOnly), Butin: butin}
			if err := b.historique.Enregistrer(b.AccountKey(), gains.Orion, []gains.Recu{recu}, ""); err != nil {
				log.Printf("Orion : gains de la mission %d non enregistrés : %v", id, err)
			}
		}
	}
	log.Printf("Orion : mission %d, retrait accepté, %s lithium dépensé, livraison attendue : %s.",
		id, orionQuantity(cost), resume)
	return nil
}

// CollectTrackedOrionDelivery checks the completed card and quote in one operation.
// Only a persisted delivery can identify a card without route or type icon.
func (b *OGame) CollectTrackedOrionDelivery(origin ogame.CelestialID, id int64, pvp bool, reserve func() int64, beforeSubmit func() error) (bool, error) {
	return b.CollectTrackedOrionMission(origin, id, pvp, false, reserve, beforeSubmit)
}
func (b *OGame) CollectTrackedOrionMission(origin ogame.CelestialID, id int64, pvp, defense bool, reserve func() int64, beforeSubmit func() error) (bool, error) {
	if origin < 1 || id < 1 || beforeSubmit == nil {
		return false, errors.New("suivi de livraison Orion incomplet")
	}
	p := b.withPriority(taskRunner.Normal)
	p.begin("CollectTrackedOrionDelivery")
	defer p.done()
	body, token, err := b.orionTab(origin, "missions", "fetchMissions")
	if err != nil {
		return false, err
	}
	planet, err := b.getCachedCelestial(origin)
	if err != nil || planet == nil || !planet.GetCoordinate().IsPlanet() || b.cache.planetID != origin {
		return false, errors.New("planète différente du départ Orion enregistré")
	}
	limit, ready, err := trackedMissionReward(body, planet.GetCoordinate(), id, pvp, defense)
	if err != nil || !ready {
		return false, err
	}
	if err = b.collectOrionReward(origin, id, limit, token, body, reserve, beforeSubmit); err != nil {
		return false, err
	}
	return true, nil
}

var orionCardCost = regexp.MustCompile(`(?i)(?:co[uû]t en lithium|lithium cost)[\s\p{Zs}]*:[\s\p{Zs}]*([0-9][0-9., \x{00a0}\x{202f}]*)$`)

func trackedOrionReward(body []byte, origin ogame.Coordinate, id int64, pvp bool) (int64, bool, error) {
	return trackedMissionReward(body, origin, id, pvp, false)
}
func trackedMissionReward(body []byte, origin ogame.Coordinate, id int64, pvp, defense bool) (int64, bool, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return 0, false, err
	}
	root := doc.Find("#orionMission")
	if root.Length() != 1 {
		return 0, false, errors.New("aperçu Orion introuvable")
	}
	row := root.Find(fmt.Sprintf(`.anomalyMission[data-space-object-id="%d"]`, id))
	if row.Length() == 0 {
		return 0, false, nil
	}
	if row.Length() != 1 || row.Is(".pve") == pvp || row.Is(".pvp") != pvp {
		return 0, false, errors.New("mission Orion ambiguë ou secteur différent")
	}
	if orionWavePending(row) || row.Find("button.collectRewards").Not(":disabled, .disabled, [aria-disabled=true]").Length() != 1 {
		return 0, false, nil
	}
	icons := row.Find(".titleTypeIcon")
	if icons.Length() != 0 && ((defense && !orionCombatCard(row, pvp)) || (!defense && !orionDeliveryCard(row, pvp))) {
		return 0, false, errors.New("type de livraison Orion incohérent")
	}
	coords := row.Find(".missionRouteLabels .nodeCoords")
	if coords.Length() > 0 {
		got, err := ogame.ParseCoord(strings.TrimSpace(coords.First().Text()))
		if err != nil || !got.Equal(origin) {
			return 0, false, errors.New("origine de la récompense Orion incohérente")
		}
	}
	completed := row.Find(".missionCompleted")
	if completed.Length() == 0 && icons.Length() == 1 && coords.Length() > 0 {
		return math.MaxInt64, true, nil
	}
	cost := completed.Find(".missionCompletedCost")
	match := orionCardCost.FindStringSubmatch(strings.TrimSpace(cost.Text()))
	if completed.Length() != 1 || cost.Length() != 1 || match == nil || !orionLithiumAmount.MatchString(match[1]) || orionPremiumText.MatchString(row.Text()) {
		return 0, false, errors.New("coût de la livraison Orion terminée illisible")
	}
	amount, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(match[1]), 10, 64)
	return amount, err == nil, err
}

var ErrOrionReserve = errors.New("dépense Orion suspendue pour préserver la réserve de lithium")

func orionAffordable(balance, cost float64, floor int64) bool {
	return floor >= 0 && cost >= 0 && balance < 1<<53 && balance-cost >= float64(floor)
}

func orionBalance(body []byte) (float64, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	bar := doc.Find(".orionLithiumAmount, #lithiumAmount")
	raw := bar.AttrOr("data-value", "")
	balance, err := strconv.ParseFloat(raw, 64)
	if bar.Length() != 1 || err != nil || !orionAffordable(balance, 0, 0) {
		return 0, errors.New("solde de lithium Orion inconnu")
	}
	return balance, nil
}

func orionQuantity(n int64) string {
	return strings.ReplaceAll(humanize.Comma(n), ",", " ")
}

// Noms français du catalogue. Reconnaître uniquement des quantités explicites
// dans le bloc des récompenses, jamais les flottes envoyées ou adverses.
const orionShipNames = `petit transporteur|grand transporteur|chasseur léger|chasseur lourd|croiseur|vaisseau de bataille|vaisseau de colonisation|recycleur|sonde d['’]espionnage|bombardier|satellite solaire|destructeur|étoile de la mort|traqueur|foreuse|faucheur|éclaireur`

var orionResourceLine = regexp.MustCompile(`(?i)(m[eé]tal|cristal|crystal|deut[eé]rium|antimati[eè]re|darkmatter|` + orionShipNames + `) *:? *([0-9][0-9., ]*(?:[kmbt](?: |$))?)`)

// Only read earned rewards, never the estimate in the mission briefing.
// Missing details must not interrupt a withdrawal or cause a second request.
func orionRewardSummary(overview []byte, id int64) string {
	return lireButinOrion(overview, id, gains.Butin{})
}

func lireButinOrion(overview []byte, id int64, butin gains.Butin) string {
	const unknown = "ressources non précisées"
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(overview))
	if err != nil {
		return unknown
	}
	row := doc.Find(fmt.Sprintf(`#orionMission .anomalyMission[data-space-object-id="%d"]`, id))
	if row.Length() != 1 {
		return unknown
	}
	block := row.Find(".missionCompletedRewards")
	if block.Length() > 1 {
		return unknown
	}
	if block.Length() == 0 {
		block = row
	}
	block.Find(".fleetTooltip,.missionDetailsRow").Remove()
	for _, resource := range []string{"metal", "crystal", "deuterium", "darkmatter"} {
		block.Find("resource-icon." + resource).SetText(" " + resource + " ")
	}
	text := strings.Join(strings.Fields(block.Text()), " ")
	if block.Is(".anomalyMission") {
		_, text, _ = strings.Cut(text, "Récompenses de mission")
		text, _, _ = strings.Cut(text, "Flottes")
	}
	labels := strings.NewReplacer("darkmatter", "antimatière", "antimatiere", "antimatière", "metal", "métal", "crystal", "cristal", "deuterium", "deutérium")
	var parts []string
	quantites := gains.Butin{}
	for _, match := range orionResourceLine.FindAllStringSubmatch(text, -1) {
		raw := strings.TrimSpace(match[2])
		if !orionLithiumAmount.MatchString(raw) {
			return unknown
		}
		n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "").Replace(raw), 10, 64)
		if err != nil {
			return unknown
		}
		label := labels.Replace(strings.ToLower(match[1]))
		switch label {
		case "métal":
			quantites["metal"] += n
		case "cristal":
			quantites["crystal"] += n
		case "deutérium":
			quantites["deuterium"] += n
		case "antimatière":
			quantites["darkmatter"] += n
		default:
			id := ogame.ShipName2ID(strings.ReplaceAll(label, "’", "'"))
			if !id.IsShip() {
				continue
			}
			quantites[strconv.FormatInt(int64(id), 10)] += n
		}
		parts = append(parts, orionQuantity(n)+" de "+label)
	}
	if len(parts) == 0 {
		return unknown
	}
	for k, n := range quantites {
		butin[k] = n
	}
	return strings.Join(parts, ", ")
}
