package wrapper

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type fleetDispatchShipData struct {
	ID                  int64   `json:"id"`
	BaseCargoCapacity   float64 `json:"baseCargoCapacity"`
	BaseFuelCapacity    float64 `json:"baseFuelCapacity"`
	BaseFuelConsumption float64 `json:"baseFuelConsumption"`
	FuelConsumption     float64 `json:"fuelConsumption"`
	Speed               float64 `json:"speed"`
}

func (d fleetDispatchShipData) fuelPerShip(deutSaveFactor float64) float64 {
	if d.FuelConsumption > 0 {
		return d.FuelConsumption
	}
	if d.BaseFuelConsumption > 0 {
		if deutSaveFactor <= 0 {
			deutSaveFactor = 1
		}
		return max(math.Floor(d.BaseFuelConsumption*deutSaveFactor), 1)
	}
	return 1
}

type fleetDispatchPlanet struct {
	Galaxy   int64 `json:"galaxy"`
	System   int64 `json:"system"`
	Position int64 `json:"position"`
	Type     int64 `json:"type"`
}

// fleetDispatchPage holds the live variables embedded by OGame in the fleetdispatch HTML page.
type fleetDispatchPage struct {
	ShipsData          map[ogame.ID]fleetDispatchShipData
	HasResources       bool
	Resources          ogame.Resources
	HasCurrentPlanet   bool
	CurrentPlanet      ogame.Coordinate
	DeutSaveFactor     float64
	HasDonutGalaxy     bool
	DonutGalaxy        bool
	HasDonutSystem     bool
	DonutSystem        bool
	MaxGalaxy          int64
	MaxSystem          int64
	SpeedFleet         int64
	SpeedFleetPeaceful int64
	SpeedFleetWar      int64
	SpeedFleetHolding  int64
}

var (
	reFleetMetal       = regexp.MustCompile(`\bmetalOnPlanet\s*=\s*([0-9]+(?:\.[0-9]+)?)`)
	reFleetCrystal     = regexp.MustCompile(`\bcrystalOnPlanet\s*=\s*([0-9]+(?:\.[0-9]+)?)`)
	reFleetDeuterium   = regexp.MustCompile(`\bdeuteriumOnPlanet\s*=\s*([0-9]+(?:\.[0-9]+)?)`)
	reFleetDeutFactor  = regexp.MustCompile(`\bFLEET_DEUTERIUM_SAVE_FACTOR\s*=\s*([0-9]+(?:\.[0-9]+)?)`)
	reFleetDonutGalaxy = regexp.MustCompile(`\bDONUT_GALAXY\s*=\s*([0-9]+|true|false)`)
	reFleetDonutSystem = regexp.MustCompile(`\bDONUT_SYSTEM\s*=\s*([0-9]+|true|false)`)
	reFleetMaxGalaxy   = regexp.MustCompile(`\bMAX_GALAXY\s*=\s*([0-9]+)`)
	reFleetMaxSystem   = regexp.MustCompile(`\bMAX_SYSTEM\s*=\s*([0-9]+)`)
	reFleetSpeedLegacy = regexp.MustCompile(`\bSPEEDFAKTOR_FLEET\s*=\s*([0-9]+)`)
	reFleetSpeedPeace  = regexp.MustCompile(`\bSPEEDFAKTOR_FLEET_PEACEFUL\s*=\s*([0-9]+)`)
	reFleetSpeedWar    = regexp.MustCompile(`\bSPEEDFAKTOR_FLEET_WAR\s*=\s*([0-9]+)`)
	reFleetSpeedHold   = regexp.MustCompile(`\bSPEEDFAKTOR_FLEET_HOLDING\s*=\s*([0-9]+)`)
	reShipsDataDecl    = regexp.MustCompile(`\bshipsData\s*=\s*\{`)
	reCurrentPlanet    = regexp.MustCompile(`\bcurrentPlanet\s*=\s*\{`)
)

func parseFleetDispatchPage(pageHTML []byte) fleetDispatchPage {
	var out fleetDispatchPage

	if m, okM := extractJSFloorInt(pageHTML, reFleetMetal); okM {
		if c, okC := extractJSFloorInt(pageHTML, reFleetCrystal); okC {
			if d, okD := extractJSFloorInt(pageHTML, reFleetDeuterium); okD {
				out.HasResources = true
				out.Resources = ogame.Resources{Metal: m, Crystal: c, Deuterium: d}
			}
		}
	}

	if v, ok := extractJSFloat(pageHTML, reFleetDeutFactor); ok {
		out.DeutSaveFactor = v
	}
	if v, ok := extractJSBool(pageHTML, reFleetDonutGalaxy); ok {
		out.HasDonutGalaxy = true
		out.DonutGalaxy = v
	}
	if v, ok := extractJSBool(pageHTML, reFleetDonutSystem); ok {
		out.HasDonutSystem = true
		out.DonutSystem = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetMaxGalaxy); ok {
		out.MaxGalaxy = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetMaxSystem); ok {
		out.MaxSystem = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetSpeedLegacy); ok {
		out.SpeedFleet = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetSpeedPeace); ok {
		out.SpeedFleetPeaceful = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetSpeedWar); ok {
		out.SpeedFleetWar = v
	}
	if v, ok := extractJSFloorInt(pageHTML, reFleetSpeedHold); ok {
		out.SpeedFleetHolding = v
	}

	if raw := extractJSObject(pageHTML, reShipsDataDecl); len(raw) > 0 {
		var parsed map[string]fleetDispatchShipData
		if err := json.Unmarshal(raw, &parsed); err == nil && len(parsed) > 0 {
			out.ShipsData = make(map[ogame.ID]fleetDispatchShipData, len(parsed))
			for k, v := range parsed {
				id := v.ID
				if id == 0 {
					if n, err := strconv.ParseInt(k, 10, 64); err == nil {
						id = n
					}
				}
				if id > 0 {
					out.ShipsData[ogame.ID(id)] = v
				}
			}
		}
	}

	if raw := extractJSObject(pageHTML, reCurrentPlanet); len(raw) > 0 {
		var cp fleetDispatchPlanet
		if err := json.Unmarshal(raw, &cp); err == nil && cp.Galaxy > 0 && cp.System > 0 && cp.Position > 0 {
			out.HasCurrentPlanet = true
			out.CurrentPlanet = ogame.Coordinate{
				Galaxy:   cp.Galaxy,
				System:   cp.System,
				Position: cp.Position,
				Type:     ogame.CelestialType(cp.Type),
			}
		}
	}

	return out
}

func extractJSFloat(data []byte, re *regexp.Regexp) (float64, bool) {
	m := re.FindSubmatch(data)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func extractJSFloorInt(data []byte, re *regexp.Regexp) (int64, bool) {
	v, ok := extractJSFloat(data, re)
	if !ok {
		return 0, false
	}
	return int64(math.Floor(v)), true
}

func extractJSBool(data []byte, re *regexp.Regexp) (bool, bool) {
	m := re.FindSubmatch(data)
	if len(m) < 2 {
		return false, false
	}
	s := string(m[1])
	switch s {
	case "1", "true":
		return true, true
	case "0", "false":
		return false, true
	default:
		return false, false
	}
}

// extractJSObject extracts the balanced JSON object `{...}` whose opening `{` ends `decl`.
func extractJSObject(data []byte, decl *regexp.Regexp) []byte {
	loc := decl.FindIndex(data)
	if loc == nil {
		return nil
	}
	rest := data[loc[1]-1:]
	if len(rest) == 0 || rest[0] != '{' {
		return nil
	}
	depth := 0
	inString := false
	escaped := false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return rest[:i+1]
			}
		}
	}
	return nil
}

func fleetSpeedFromPage(page fleetDispatchPage, missionID ogame.MissionID, serverData ServerData) int64 {
	switch missionID {
	case ogame.ParkInThatAlly:
		if page.SpeedFleetHolding > 0 {
			return page.SpeedFleetHolding
		}
	case ogame.VisitAnomaly, ogame.Attack, ogame.GroupedAttack, ogame.Destroy, ogame.MissileAttack, ogame.RecycleDebrisField, ogame.Spy:
		if page.SpeedFleetWar > 0 {
			return page.SpeedFleetWar
		}
	default:
		if page.SpeedFleetPeaceful > 0 {
			return page.SpeedFleetPeaceful
		}
	}
	if page.SpeedFleet > 0 {
		return page.SpeedFleet
	}
	return GetFleetSpeedForMission(serverData, missionID)
}

// calcFleetDispatchCargoAndFuel computes exact cargo capacity and fuel consumption directly from the
// server-computed shipsData embedded in OGame's fleetdispatch page and the checkTarget systems skip.
func calcFleetDispatchCargoAndFuel(page fleetDispatchPage, origin, dest ogame.Coordinate, speed ogame.Speed,
	ships ogame.ShipsInfos, missionID ogame.MissionID, holdingTime, systemsSkip int64, serverData ServerData) (cargo, fuel int64, ok bool) {
	cargo, fuel, _, ok = fleetDispatchStats(page, origin, dest, speed, ships, missionID, holdingTime, systemsSkip, serverData)
	return
}

func fleetDispatchStats(page fleetDispatchPage, origin, dest ogame.Coordinate, speed ogame.Speed,
	ships ogame.ShipsInfos, missionID ogame.MissionID, holdingTime, systemsSkip int64, serverData ServerData) (cargo, fuel, duration int64, ok bool) {
	if len(page.ShipsData) == 0 || !ships.HasFlyableShips() || speed <= 0 {
		return 0, 0, 0, false
	}

	galaxies := page.MaxGalaxy
	if galaxies <= 0 {
		galaxies = serverData.Galaxies
	}
	systems := page.MaxSystem
	if systems <= 0 {
		systems = serverData.Systems
	}
	donutGalaxy := serverData.DonutGalaxy
	if page.HasDonutGalaxy {
		donutGalaxy = page.DonutGalaxy
	}
	donutSystem := serverData.DonutSystem
	if page.HasDonutSystem {
		donutSystem = page.DonutSystem
	}
	deutSaveFactor := page.DeutSaveFactor
	if deutSaveFactor <= 0 {
		deutSaveFactor = serverData.GlobalDeuteriumSaveFactor
	}
	universeSpeedFleet := fleetSpeedFromPage(page, missionID, serverData)
	if galaxies <= 0 || systems <= 0 || universeSpeedFleet <= 0 {
		return 0, 0, 0, false
	}

	minSpeed := math.MaxFloat64
	cargoTotal := 0.0
	for shipID, nb := range ships.IterFlyable() {
		sd, found := page.ShipsData[shipID]
		if !found || sd.Speed <= 0 {
			return 0, 0, 0, false
		}
		if sd.Speed < minSpeed {
			minSpeed = sd.Speed
		}
		cargoTotal += float64(nb) * sd.BaseCargoCapacity
	}

	dist := Distance(origin, dest, galaxies, systems, systemsSkip, donutGalaxy, donutSystem)
	speedRatio := float64(speed) / 10.0
	duration = int64(math.Round(((3_500/speedRatio)*math.Sqrt(float64(dist)*10/minSpeed) + 10) / float64(universeSpeedFleet)))

	var holdingCosts float64
	tmpFuel := 0.0
	for shipID, nb := range ships.IterFlyable() {
		sd := page.ShipsData[shipID]
		shipFuel := sd.fuelPerShip(deutSaveFactor)
		holdingCosts += shipFuel * float64(nb) * float64(holdingTime)
		shipSpeedValue := (35_000 / max(0.5, float64(duration)*float64(universeSpeedFleet)-10)) * math.Sqrt(float64(dist)*10/sd.Speed)
		tmpFuel += max(shipFuel*float64(nb)*float64(dist)/35_000*math.Pow(shipSpeedValue/10+1, 2), 1)
	}
	fuel = int64(1 + math.Round(tmpFuel))
	if holdingTime > 0 {
		fuel += max(int64(holdingCosts/10.0), 1)
	}
	cargo = int64(math.Floor(cargoTotal))
	return cargo, fuel, duration, true
}

// computeAllResourcesLoad computes the exact maximum resources ("Tout emporter") for a fleet once
// destination and speed (and therefore fuel) are known.
func computeAllResourcesLoad(res ogame.Resources, cargo, fuel int64) (ogame.Resources, error) {
	if res.Deuterium < fuel {
		return ogame.Resources{}, fmt.Errorf("%w (carburant %d, disponible %d)", ogame.ErrNotEnoughDeuterium, fuel, res.Deuterium)
	}
	deutDispo := max(res.Deuterium-fuel, 0)
	crystal := max(res.Crystal, 0)
	metal := max(res.Metal, 0)
	place := cargo - fuel
	if place <= 0 {
		return ogame.Resources{}, nil
	}
	var load ogame.Resources
	load.Deuterium = min(deutDispo, place)
	place -= load.Deuterium
	load.Crystal = min(crystal, place)
	place -= load.Crystal
	load.Metal = min(metal, place)
	return load, nil
}
