package wrapper

import "github.com/PuerkitoBio/goquery"

// OrionResources identifies the resources advertised together for a delivery.
// Zero means that the list could not be established.
type OrionResources uint8

const (
	OrionMetal OrionResources = 1 << iota
	OrionCrystal
	OrionDeuterium
	OrionAllResources = OrionMetal | OrionCrystal | OrionDeuterium
)

func orionResources(card *goquery.Selection) OrionResources {
	var resources OrionResources
	for _, line := range card.Find(".scannerResultRewards .rewardLine, .possibleRewardsList .rewardLine").EachIter() {
		icon := line.Find("resource-icon")
		if icon.Length() != 1 {
			return 0
		}
		var kind OrionResources
		if icon.HasClass("metal") {
			kind |= OrionMetal
		}
		if icon.HasClass("crystal") {
			kind |= OrionCrystal
		}
		if icon.HasClass("deuterium") {
			kind |= OrionDeuterium
		}
		if kind == 0 || kind&(kind-1) != 0 {
			return 0
		}
		resources |= kind
	}
	return resources
}
