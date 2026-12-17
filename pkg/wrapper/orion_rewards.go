package wrapper

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// OrionMission summarizes an activated delivery associated with the selected origin.
type OrionMission struct {
	ID         int64
	Level      int64
	CanSend    bool
	CanCollect bool
}

func (b *OGame) orionMissions(origin ogame.CelestialID) ([]byte, error) {
	return b.getPageContent(url.Values{
		"page": {"ingame"}, "component": {"orion"}, "tab": {"missions"},
		"cp": {strconv.FormatInt(int64(origin), 10)},
	})
}

// GetOrionMissions reads activated PvE deliveries shown on the departure planet.
func (b *OGame) GetOrionMissions(origin ogame.CelestialID) ([]OrionMission, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetOrionMissions")
	defer p.done()
	body, err := b.orionMissions(origin)
	if err != nil {
		return nil, err
	}
	celestial, err := b.getCachedCelestial(origin)
	if err != nil || celestial == nil {
		return nil, errors.New("planète Orion inconnue")
	}
	return parseOrionMissions(body, celestial.GetCoordinate())
}

func parseOrionMissions(body []byte, origin ogame.Coordinate) ([]OrionMission, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	root := doc.Find("#orion")
	if root.Length() != 1 {
		return nil, errors.New("aperçu Orion introuvable")
	}
	var missions []OrionMission
	root.Find(".anomalyMission.pve").Each(func(_ int, row *goquery.Selection) {
		if row.Find(".titleTypeIcon.delivery").Length() != 1 {
			return
		}
		coord := strings.TrimSpace(row.Find(".missionRouteLabels .nodeCoords").First().Text())
		got, err := ogame.ParseCoord(coord)
		belongsToOrigin := err == nil && got.Equal(origin)
		id, err := strconv.ParseInt(row.AttrOr("data-space-object-id", ""), 10, 64)
		if err != nil || id < 1 {
			return
		}
		send := row.Find("button.primaryAction").Not(":disabled, .disabled, [aria-disabled=true]")
		canSend := row.Find(".ownFleet").Length() == 0 &&
			orionFleetLink.MatchString(strings.TrimSpace(send.AttrOr("onclick", "")))
		levelText := strings.Fields(row.Find(".missionLevel").Text())
		var level int64
		if len(levelText) > 0 {
			level, _ = strconv.ParseInt(levelText[len(levelText)-1], 10, 64)
		}
		if !belongsToOrigin && !canSend {
			return
		}
		collect := row.Find("button.collectRewards").Not(":disabled, .disabled, [aria-disabled=true]")
		missions = append(missions, OrionMission{ID: id, Level: level, CanSend: canSend, CanCollect: belongsToOrigin && collect.Length() == 1})
	})
	return missions, nil
}

var orionRewardTotal = regexp.MustCompile(`(?i)(?:co[uû]t total|total cost)\s*:\s*([0-9][0-9., \x{00a0}\x{202f}]*)`)
var orionPremiumText = regexp.MustCompile(`(?i)antimati[eè]re|dark matter`)

func parseOrionRewardCost(body []byte, id int64) (int64, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	offer := doc.Find(fmt.Sprintf(`.orionCollectRewards[data-space-object-id="%d"]`, id))
	button := offer.Find("button.orionCollectConfirm").Not(":disabled, .disabled, [aria-disabled=true]")
	if offer.Length() != 1 || button.Length() != 1 || orionPremiumText.MatchString(offer.Text()) {
		return 0, errors.New("devis de récompense Orion indisponible en lithium seul")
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

// CollectOrionDelivery rechecks the mission and its live quote before spending lithium.
func (b *OGame) CollectOrionDelivery(origin ogame.CelestialID, id, maxLithium int64) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("CollectOrionDelivery")
	defer p.done()

	body, err := b.orionMissions(origin)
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
		if mission.ID == id && mission.CanCollect {
			return b.collectOrionReward(origin, id, maxLithium, body)
		}
	}
	return errors.New("aucune récompense disponible pour cette livraison JcE")
}

func (b *OGame) collectOrionReward(origin ogame.CelestialID, id, maxLithium int64, missions []byte) error {
	token, err := tokenOrion(missions)
	if err != nil {
		return err
	}
	idText := strconv.FormatInt(id, 10)
	body, err := b.getPageContent(url.Values{
		"page": {"componentOnly"}, "component": {"orion"}, "action": {"fetchCollectRewardsOverlay"},
		"ajax": {"1"}, "spaceObjectId": {idText}, "cp": {strconv.FormatInt(int64(origin), 10)},
	})
	if err != nil {
		return err
	}
	cost, err := parseOrionRewardCost(body, id)
	if err != nil {
		return err
	}
	if cost > maxLithium {
		return errors.New("le coût du retrait Orion dépasse le plafond")
	}
	return b.orionAction(origin, "collectRewards", url.Values{"spaceObjectId": {idText}, "token": {token}})
}
