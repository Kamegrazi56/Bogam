package wrapper

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var orionUsage = regexp.MustCompile(`([0-9]+)[\s\p{Zs}]*/[\s\p{Zs}]*([0-9]+)$`)

// Count even unsupported and manually started missions. Never infer free
// capacity from the subset of mission cards understood by Bogam.
func orionOverviewFree(doc *goquery.Document) bool {
	limit := doc.Find("#orionMissionMenuTitle .missionLimit")
	if limit.Length() != 1 {
		return false
	}
	m := orionUsage.FindStringSubmatch(strings.TrimSpace(limit.Text()))
	if m == nil {
		return false
	}
	used, e1 := strconv.Atoi(m[1])
	total, e2 := strconv.Atoi(m[2])
	return e1 == nil && e2 == nil && used < total
}

// Recheck the live scanner before spending lithium or activating a result.
// The scanner result count is unrelated to the discovery limit.
func checkOrionCapacity(body []byte) error {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	usage := doc.Find("#scanner #anomalyDiscoveryUsage")
	capacity := doc.Find("#scanner #anomalyDiscoveryCapacity")
	used, e1 := strconv.Atoi(strings.TrimSpace(usage.Text()))
	total, e2 := strconv.Atoi(strings.TrimSpace(capacity.Text()))
	if usage.Length() != 1 || capacity.Length() != 1 || e1 != nil || e2 != nil || used < 0 || total <= 0 ||
		usage.AttrOr("data-value", "") != strconv.Itoa(used) || usage.AttrOr("data-capacity", "") != strconv.Itoa(total) {
		return errors.New("compteur de découvertes Orion incohérent ou absent")
	}
	if used >= total {
		return errors.New("limite de découvertes Orion atteinte")
	}
	return nil
}
