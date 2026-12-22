package wrapper

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/simulator"
)

var errWaveIntel = errors.New("composition ou technologies de la vague Orion incomplètes")

func orionEnemy(row *goquery.Selection) (simulator.OrionFleet, error) {
	var f simulator.OrionFleet
	tip := row.Find(".fleetTooltip")
	if tip.Length() != 1 {
		return f, errWaveIntel
	}
	total := int64(-1)
	seen := map[*int64]bool{}
	for _, line := range tip.Find(".fleetTooltipRow").EachIter() {
		name, count := line.Find(".fleetTooltipName"), line.Find(".fleetTooltipCount")
		raw := strings.TrimSpace(count.Text())
		if name.Length() != 1 || count.Length() != 1 || !orionLithiumAmount.MatchString(raw) {
			return f, errWaveIntel
		}
		n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "", "\u00a0", "", "\u202f", "").Replace(raw), 10, 32)
		if err != nil {
			return f, errWaveIntel
		}
		label := strings.TrimSpace(name.Text())
		var dest *int64
		switch {
		case label == "Vaisseaux":
			dest = &total
		case line.Find("[weaponstechnology]").Length() == 1:
			dest = &f.Tech.WeaponsTechnology
		case line.Find("[shieldingtechnology]").Length() == 1:
			dest = &f.Tech.ShieldingTechnology
		case line.Find("[armortechnology],[armourtechnology]").Length() == 1:
			dest = &f.Tech.ArmourTechnology
		default:
			id := ogame.ShipName2ID(label)
			if !id.IsFlyableShip() || n <= 0 || f.Ships.ByID(id) != 0 {
				return f, errWaveIntel
			}
			f.Ships.Set(id, n)
			continue
		}
		if seen[dest] {
			return f, errWaveIntel
		}
		seen[dest] = true
		*dest = n
	}
	if len(seen) != 4 || total <= 0 || total != f.Ships.CountShips() {
		return f, errWaveIntel
	}
	return f, nil
}

// Use the same freshly fetched mission card as the destination and timers.
func orionEnemies(body []byte, id int64) ([]simulator.OrionFleet, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	card := doc.Find(fmt.Sprintf(`.anomalyMission[data-space-object-id="%d"]`, id))
	var waves []simulator.OrionFleet
	for i, icon := range card.Find(".missionDetailsRow:not(.header) .waveMissionIcon").EachIter() {
		enemy, e := orionEnemy(icon.Closest(".missionDetailsRow"))
		if e != nil {
			return nil, fmt.Errorf("vague %d : %w", i+1, e)
		}
		waves = append(waves, enemy)
	}
	if len(waves) == 0 || len(waves) > 10 {
		return nil, errWaveIntel
	}
	return waves, nil
}

func (b *OGame) chooseOrionCombat(waves []simulator.OrionFleet, id int64, target ogame.Coordinate, plans []orionPlan, check func(orionPlan) error) (orionPlan, error) {
	if b.cache.researches == nil {
		if _, err := b.getResearch(); err != nil {
			return orionPlan{}, err
		}
	}
	tech := b.getCachedResearch()
	if tech.WeaponsTechnology == 0 && tech.ShieldingTechnology == 0 && tech.ArmourTechnology == 0 {
		return orionPlan{}, errors.New("technologies de combat du joueur indisponibles")
	}
	// Only combat research affects these trials or the cache identity.
	tech = ogame.Researches{WeaponsTechnology: tech.WeaponsTechnology, ShieldingTechnology: tech.ShieldingTechnology, ArmourTechnology: tech.ArmourTechnology}
	var failure error
	for _, plan := range plans {
		own := simulator.OrionFleet{Ships: plan.ships, Tech: tech}
		if err := simulator.CheckOrion(own, waves); err != nil {
			failure = err
			continue
		}
		// Local trials carry hull damage across waves. Official reports expose
		// survivor counts only, so each official check covers one wave.
		for i, enemy := range waves {
			if err := check(plan); err != nil {
				return orionPlan{}, err
			}
			duel := orionDuel{id, i, target, enemy, own}
			survivors, err := b.officialOrion(duel)
			if err != nil {
				return orionPlan{}, fmt.Errorf("vague %d : %w", i+1, err)
			}
			if !survivors.HasFlyableShips() {
				failure = fmt.Errorf("victoire OGame non obtenue à la vague %d", i+1)
				break
			}
			own.Ships = survivors
			if i == len(waves)-1 {
				return plan, nil
			}
		}
	}
	return orionPlan{}, fmt.Errorf("%w : aucune composition validée (%v)", ErrOrionDeparture, failure)
}

func orionWaveTimes(row *goquery.Selection) []time.Time {
	now := time.Now()
	var times []time.Time
	for _, icon := range row.Find(".missionDetailsRow:not(.header) .waveMissionIcon").EachIter() {
		seconds, err := orionSeconds(icon.Closest(".missionDetailsRow").Find(".missionCountdown"))
		if err != nil {
			return nil
		}
		times = append(times, now.Add(time.Duration(seconds)*time.Second))
	}
	return times
}
