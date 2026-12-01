package v7

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
)

// Extrait réel de la page Installations (classe « iaScanner », niveau dans data-value).
func TestExtractFacilitiesAnomalyScanner(t *testing.T) {
	html := `<ul><li class="technology iaScanner hasDetails" data-technology="45"><span class="icon sprite sprite_medium medium iaScanner "><span class="level" data-value="26" data-bonus="0"><span class="stockAmount">26</span></span></span></li></ul>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	assert.NoError(t, err)
	f, err := ExtractFacilitiesFromDoc(doc)
	assert.NoError(t, err)
	assert.Equal(t, int64(26), f.InterstellarAnomalyScanner)
}
