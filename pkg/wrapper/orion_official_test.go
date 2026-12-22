package wrapper

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/simulator"
	"github.com/stretchr/testify/require"
)

func officialFixture(result string, battleships, cargo, attackLeft, battleshipsLeft, cargoLeft int) string {
	return fmt.Sprintf(`<script>var combatData = JSON.parse('{"result":"%s",
 "attacker":[{"weaponPercentage":210,"shieldPercentage":200,"armorPercentage":240}],
 "defender":[{"weaponPercentage":150,"shieldPercentage":150,"armorPercentage":150}],
 "combatRounds":[{"attackerShips":[{"202":49}],"defenderShips":[{"207":%d,"203":%d}]},
 {"attackerShips":[{"202":%d}],"defenderShips":[{"207":%d,"203":%d}]}]}');</script>`, result, battleships, cargo, attackLeft, battleshipsLeft, cargoLeft)
}
func TestOrionOfficialReport(t *testing.T) {
	key := orionDuel{
		enemy: simulator.OrionFleet{Ships: ogame.ShipsInfos{SmallCargo: 49}, Tech: ogame.Researches{WeaponsTechnology: 21, ShieldingTechnology: 20, ArmourTechnology: 24}},
		own:   simulator.OrionFleet{Ships: ogame.ShipsInfos{Battleship: 38, LargeCargo: 6}, Tech: ogame.Researches{WeaponsTechnology: 15, ShieldingTechnology: 15, ArmourTechnology: 15}}}
	valid := officialFixture("defender", 38, 6, 0, 37, 2)
	parse := func(s string) (ogame.ShipsInfos, error) {
		return readOrionReport(simReport.FindSubmatch([]byte(s))[1], key)
	}
	got, err := parse(valid)
	require.NoError(t, err)
	require.Equal(t, ogame.ShipsInfos{Battleship: 37, LargeCargo: 2}, got)
	for _, bad := range []string{
		officialFixture("defender", 38, 6, 1, 37, 2),
		officialFixture("defender", 38, 7, 0, 37, 2),
		officialFixture("defender", 38, 6, 0, 39, 2),
		officialFixture("defender", 38, 6, 0, 0, 0),
		officialFixture("unknown", 38, 6, 0, 37, 2),
		strings.Replace(valid, "210", "211", 1),
		strings.Replace(valid, `"202":49`, `"202":48`, 1),
		strings.Replace(valid, `"203":2`, `"203":null`, 1),
		strings.Replace(valid, `"202":0`, `"204":0`, 1),
	} {
		_, err := parse(bad)
		require.ErrorIs(t, err, errOfficial)
	}
}
func TestOrionOfficialUncertain(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts++
			fmt.Fprint(w, `{"status":"success","success":true}`)
			return
		}
		fmt.Fprintf(w, "let token = '%032x';", 5)
	}))
	defer srv.Close()
	b := newTestBotForHTTP(t, srv.URL)
	for range 2 {
		_, err := b.officialOrion(orionDuel{mission: 1})
		require.ErrorIs(t, err, errOfficial)
	}
	require.Equal(t, 1, posts)
}
func TestOrionCandidates(t *testing.T) {
	limit := ogame.ShipsInfos{Cruiser: 100, LargeCargo: 1}
	stock := ogame.ShipsInfos{Cruiser: 3, LargeCargo: 100, Deathstar: 5}
	options := orionCandidates(limit, stock)
	require.Len(t, options, 4)
	for _, fleet := range options {
		require.True(t, stock.Has(fleet) && limit.Has(fleet) && fleet.HasCombatShips())
	}
	require.Empty(t, orionCandidates(limit, ogame.ShipsInfos{LargeCargo: 2}))
	require.Equal(t, 10, simulator.OrionTrials)
}
