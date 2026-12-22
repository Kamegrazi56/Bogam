package wrapper

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/simulator"
)

type orionDuel struct {
	mission    int64
	wave       int
	target     ogame.Coordinate
	enemy, own simulator.OrionFleet
}

type orionVerdict struct {
	expires   time.Time
	simID     string
	complete  bool
	survivors ogame.ShipsInfos
	err       error
}

var errOfficial = errors.New("simulation OGame indisponible ou incohérente, départ suspendu")
var simToken = regexp.MustCompile(`\b(?:var|let|const)\s+token\s*=\s*['"]([a-fA-F0-9]{32})['"]`)
var simReport = regexp.MustCompile(`\bcombatData\s*=\s*JSON\.parse\('([^']+)'\)`)

// Keep the result across scheduler passes. Never repeat a POST after an
// ambiguous response. A pending simulation may only be read again by ID.
func (b *OGame) officialOrion(key orionDuel) (ogame.ShipsInfos, error) {
	if b.orionChecks == nil {
		b.orionChecks = make(map[orionDuel]*orionVerdict)
	}
	now := time.Now()
	for k, v := range b.orionChecks {
		if now.After(v.expires) {
			delete(b.orionChecks, k)
		}
	}
	v := b.orionChecks[key]
	if v == nil {
		v = &orionVerdict{expires: now.Add(24 * time.Hour)}
		b.orionChecks[key] = v
		v.simID, v.err = b.startOrionSimulation(key)
	}
	if v.err != nil || v.complete {
		return v.survivors, v.err
	}
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			if err := applyDelay(b, time.Second); err != nil {
				return ogame.ShipsInfos{}, err
			}
		}
		body, err := b.getPageContent(url.Values{"page": {"ajax"}, "component": {"combatsimresult"}, "id": {v.simID}}, SkipRetry, SkipCacheFullPage)
		if err != nil {
			return ogame.ShipsInfos{}, errOfficial
		}
		match := simReport.FindSubmatch(body)
		if match == nil {
			continue
		}
		v.survivors, v.err = readOrionReport(match[1], key)
		v.complete = true
		return v.survivors, v.err
	}
	return ogame.ShipsInfos{}, errOfficial
}

// Match the local model: one participant per side, no stationary defenses,
// class or lifeform modifiers. Coordinates only place the two simulated fleets.
func simParticipant(f simulator.OrionFleet, coord ogame.Coordinate, defender bool) map[string]any {
	t := f.Tech
	research := map[int]int64{109: t.WeaponsTechnology, 110: t.ShieldingTechnology, 111: t.ArmourTechnology, 114: t.HyperspaceTechnology, 115: t.CombustionDrive, 117: t.ImpulseDrive, 118: t.HyperspaceDrive}
	ships := map[int64]map[string]int64{}
	for _, ship := range ogame.Ships {
		id := ship.GetID()
		if id.IsFlyableShip() {
			ships[int64(id)] = map[string]int64{"amount": f.Ships.ByID(id), "weapon": 0, "shield": 0, "armor": 0, "speed": 0, "cargo": 0, "fuel": 0}
		}
	}
	bonuses := map[string]any{"characterClassBooster": map[int]int{1: 0, 2: 0, 3: 0}, "spaceDockExtender": 0}
	participant := map[string]any{
		"resources": map[string]int{}, "researches": research, "ships": ships, "defenses": map[int]int{}, "missiles": map[int]int{},
		"bonuses": bonuses, "fleetspeed": 10, "allianceClassId": 0, "characterClassId": 0, "buildings": map[int]int{36: 0},
		"coords": map[string]string{"galaxy": fmt.Sprint(coord.Galaxy), "system": fmt.Sprint(coord.System), "position": fmt.Sprint(coord.Position)},
	}
	if defender {
		participant["resources"] = map[string]int{"metal": 0, "crystal": 0, "deuterium": 0, "food": 0}
		defenses := map[int]map[string]int{}
		for i := 401; i <= 408; i++ {
			defenses[i] = map[string]int{"amount": 0, "weapon": 0, "shield": 0, "armor": 0}
		}
		participant["defenses"] = defenses
		participant["missiles"] = map[int]map[string]int{502: {"amount": 0}}
		participant["engineerActive"] = false
		participant["lootFood"] = false
		participant["lootModifier"] = "0.5"
		bonuses["denCapacity"] = map[string]int{"metal": 0, "crystal": 0, "deuterium": 0}
		bonuses["lifeformProtection"] = 0
		bonuses["recycleAttackerFleet"] = 0
		bonuses["moonChanceIncrease"] = 0
	}
	return map[string]any{"0": participant}
}

type simReply struct {
	Status       string
	Success      bool
	NewAjaxToken string
	SimData      struct{ SimID json.Number }
	SimID        json.Number
}

func (b *OGame) simAction(action string, form url.Values) (simReply, error) {
	var response simReply
	body, err := b.postPageContent(url.Values{"page": {"componentOnly"}, "component": {"combatsim"}, "asJson": {"1"}, "action": {action}}, form, SkipRetry)
	if err != nil || json.Unmarshal(body, &response) != nil || response.Status != "success" || !response.Success {
		return simReply{}, errOfficial
	}
	return response, nil
}

func (b *OGame) startOrionSimulation(key orionDuel) (string, error) {
	body, err := b.getPageContent(url.Values{"page": {"standalone"}, "component": {"combatsim"}}, SkipRetry, SkipCacheFullPage)
	if err != nil {
		return "", errOfficial
	}
	token := simToken.FindSubmatch(body)
	if token == nil {
		return "", errOfficial
	}
	from := key.target
	from.Position = from.Position%15 + 1
	participants, err := json.Marshal(map[string]any{"attacker": simParticipant(key.enemy, from, false), "defender": simParticipant(key.own, key.target, true)})
	if err != nil {
		return "", err
	}
	saved, err := b.simAction("saveSim", url.Values{"token": {string(token[1])}, "simId": {"0"}, "participants": {string(participants)}})
	if err != nil {
		return "", err
	}
	id, err := saved.SimData.SimID.Int64()
	if err != nil || id < 1 || saved.NewAjaxToken == "" {
		return "", errOfficial
	}
	sid := strconv.FormatInt(id, 10)
	started, err := b.simAction("startSim", url.Values{"token": {saved.NewAjaxToken}, "simId": {sid}})
	if err != nil || started.SimID.String() != sid {
		return "", errOfficial
	}
	return sid, nil
}

type simSide struct {
	WeaponPercentage, ShieldPercentage, ArmorPercentage *int64
	CharacterClassID, AllianceClassID                   int
}

func (s simSide) matches(t ogame.Researches) bool {
	return s.CharacterClassID == 0 && s.AllianceClassID == 0 && s.WeaponPercentage != nil && *s.WeaponPercentage == 10*t.WeaponsTechnology && s.ShieldPercentage != nil && *s.ShieldPercentage == 10*t.ShieldingTechnology && s.ArmorPercentage != nil && *s.ArmorPercentage == 10*t.ArmourTechnology
}

type simCounts []map[int64]*int64

func (c simCounts) remaining(previous ogame.ShipsInfos) (ogame.ShipsInfos, bool) {
	var ships ogame.ShipsInfos
	if len(c) != 1 || len(c[0]) == 0 {
		return ships, false
	}
	for id := range previous.IterFlyable() {
		if c[0][int64(id)] == nil {
			return ships, false
		}
	}
	for id, n := range c[0] {
		if n == nil || *n < 0 || (*n > 0 && (!ogame.ID(id).IsFlyableShip() || *n > previous.ByID(ogame.ID(id)))) {
			return ships, false
		}
		if *n > 0 {
			ships.Set(ogame.ID(id), *n)
		}
	}
	return ships, true
}

func readOrionReport(data []byte, key orionDuel) (ogame.ShipsInfos, error) {
	var report struct {
		Result             string
		Attacker, Defender []simSide
		CombatRounds       []struct{ AttackerShips, DefenderShips simCounts }
	}
	var empty ogame.ShipsInfos
	if json.Unmarshal(data, &report) != nil || len(report.Attacker) != 1 || len(report.Defender) != 1 ||
		!report.Attacker[0].matches(key.enemy.Tech) || !report.Defender[0].matches(key.own.Tech) ||
		len(report.CombatRounds) < 2 || len(report.CombatRounds) > 7 {
		return empty, errOfficial
	}
	enemy, own := key.enemy.Ships, key.own.Ships
	for i, r := range report.CombatRounds {
		a, okA := r.AttackerShips.remaining(enemy)
		d, okD := r.DefenderShips.remaining(own)
		if !okA || !okD || (i == 0 && (a != enemy || d != own)) {
			return empty, errOfficial
		}
		enemy, own = a, d
	}
	switch report.Result {
	case "defender":
		if enemy == empty && own != empty {
			return own, nil
		}
	case "attacker":
		if enemy != empty && own == empty {
			return empty, nil
		}
	case "draw":
		if (enemy == empty) == (own == empty) {
			return empty, nil
		}
	}
	return empty, errOfficial
}
