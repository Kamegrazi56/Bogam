package wrapper

import (
	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

const enemyTooltip = `<div class="fleetTooltip">
<div class="fleetTooltipRow"><span class="fleetTooltipName">Vaisseaux</span><span class="fleetTooltipCount">49</span></div>
<div class="fleetTooltipRow"><span class="fleetTooltipName">Petit transporteur</span><span class="fleetTooltipCount">49</span></div>
<div class="fleetTooltipRow"><technology-icon weaponstechnology></technology-icon><span class="fleetTooltipName">Technologie Armes</span><span class="fleetTooltipCount">21</span></div>
<div class="fleetTooltipRow"><technology-icon shieldingtechnology></technology-icon><span class="fleetTooltipName">Technologie Bouclier</span><span class="fleetTooltipCount">20</span></div>
<div class="fleetTooltipRow"><technology-icon armortechnology></technology-icon><span class="fleetTooltipName">Technologie Protection</span><span class="fleetTooltipCount">24</span></div></div>`

func TestOrionEnemy(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(enemyTooltip))
	f, e := orionEnemy(doc.Selection)
	require.NoError(t, e)
	require.EqualValues(t, 49, f.Ships.SmallCargo)
	require.EqualValues(t, 24, f.Tech.ArmourTechnology)
	for _, bad := range []string{"49", "armortechnology", "Petit transporteur", "shieldingtechnology", "weaponstechnology"} {
		doc, _ = goquery.NewDocumentFromReader(strings.NewReader(strings.Replace(enemyTooltip, bad, "?", 1)))
		_, e = orionEnemy(doc.Selection)
		require.Error(t, e)
	}
}
