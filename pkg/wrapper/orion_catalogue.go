package wrapper

import (
	"bytes"
	"errors"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// OrionOffer is a display-only classification. It cannot activate a mission.
type OrionOffer struct {
	Name  string `json:"nom"`
	Group string `json:"groupe"`
}

// The title identifies the sector. The row icon "pvp" means combat even in PvE.
func parseOrionOffers(body []byte) ([]OrionOffer, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	scanner := doc.Find("#scanner")
	if scanner.Length() != 1 {
		return nil, errors.New("scanner Orion introuvable")
	}
	offers := []OrionOffer{}
	seen := map[OrionOffer]bool{}
	scanner.Find(".scannerResultCard").Each(func(_ int, c *goquery.Selection) {
		title := c.Find(".scannerResultTitle")
		sector := title.Find(".scannerResultTypeIcon")
		name := title.Find(".scannerResultName")
		kind := c.Find(".scannerResultRow:not(.header) .titleTypeIcon")
		if sector.Length() != 1 || name.Length() != 1 || kind.Length() != 1 ||
			sector.HasClass("pve") == sector.HasClass("pvp") || kind.HasClass("delivery") == kind.HasClass("pvp") {
			return
		}
		group := "livraisons_jce"
		if kind.HasClass("delivery") {
			if sector.HasClass("pvp") {
				group = "livraisons_jcj"
			}
		} else if sector.HasClass("pvp") {
			group = "combats_jcj"
		} else {
			group = "combats_jce"
		}
		n := strings.Join(strings.Fields(name.Text()), " ")
		if n == "" || n == "*" || strings.Contains(n, ";") {
			return
		}
		o := OrionOffer{Name: n, Group: group}
		if !seen[o] {
			seen[o] = true
			offers = append(offers, o)
		}
	})
	return offers, nil
}

func (b *OGame) GetOrionOffers(id ogame.CelestialID) ([]OrionOffer, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetOrionOffers")
	defer p.done()
	body, _, err := b.orionTab(id, "scanner", "fetchScanner")
	if err != nil {
		return nil, err
	}
	return parseOrionOffers(body)
}
