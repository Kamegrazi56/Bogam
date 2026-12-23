package wrapper

import (
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestOrionCapacite(t *testing.T) {
	for _, c := range []struct {
		text string
		free bool
	}{{"1 / 3", true}, {"3 / 3", false}, {"0 / 0", false}, {"", false}, {"2 / 5", true}} {
		_, free, err := parseOrionOverview([]byte(`<div id="orionMission"><div id="orionMissionMenuTitle"><span class="missionLimit">Mission d’anomalie: `+c.text+`</span></div></div>`), ogame.Coordinate{})
		require.NoError(t, err)
		require.Equal(t, c.free, free)
	}
	html := `<div id="scanner"><span id="anomalyDiscoveryUsage" data-value="1" data-capacity="3">1</span>/<span id="anomalyDiscoveryCapacity">3</span></div>`
	require.NoError(t, checkOrionCapacity([]byte(html)))
	for _, bad := range []string{"", strings.ReplaceAll(html, "1", "3"), strings.Replace(html, "3", "4", 1), strings.Replace(html, "1", "0", 1)} {
		require.Error(t, checkOrionCapacity([]byte(bad)))
	}
}
