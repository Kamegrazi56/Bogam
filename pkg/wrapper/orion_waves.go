package wrapper

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var errOrionTiming = errors.New("horaires de la livraison Orion incomplets")
var orionClock = regexp.MustCompile(`\b[0-9]{2}:[0-9]{2}:[0-9]{2}\b`)

// Ancrer les heures affichées sur le compte à rebours du jeu, sans
// dépendre du fuseau horaire de la machine qui exécute Bogam.
func orionClockDelay(npc, row *goquery.Selection) (int64, error) {
	left, err := orionSeconds(npc.Find(".missionCountdown"))
	if err != nil || npc.Length() != 1 {
		return 0, errOrionTiming
	}
	start, err := time.Parse("15:04:05", orionClock.FindString(npc.Find(".feClock").Text()))
	if err != nil {
		return 0, errOrionTiming
	}
	clocks := orionClock.FindAllString(row.Text(), 2)
	if len(clocks) != 1 {
		return 0, errOrionTiming
	}
	end, err := time.Parse("15:04:05", clocks[0])
	if err != nil {
		return 0, errOrionTiming
	}
	return left + (int64(end.Sub(start)/time.Second)+86400)%86400, nil
}

func orionSeconds(timer *goquery.Selection) (int64, error) {
	n, err := strconv.ParseInt(timer.AttrOr("data-seconds", ""), 10, 64)
	if timer.Length() != 1 || err != nil || n <= 0 || n > 365*86400 {
		return 0, errOrionTiming
	}
	return n, nil
}

// Les événements de flotte ne contiennent que la vague en approche.
// Le tableau détaillé contient aussi les suivantes. Les deux peuvent
// mentionner la même vague. Seules les bornes du vol nous intéressent.
func orionSchedule(m *goquery.Selection) (orionWaves, error) {
	var w orionWaves
	own := m.Find(".fleetEventRow.own")
	hold := own.Filter(".holding")
	var until int64
	if hold.Length() > 0 {
		// Un renfort déjà en route rendrait l’attribution des horaires ambiguë.
		if hold.Length() != 1 || own.Filter(".flying").Length() > 1 {
			return w, errOrionTiming
		}
		var err error
		until, err = orionSeconds(hold.Find(".missionCountdown"))
		if err != nil {
			return w, err
		}
	} else if own.Not(".returning").Length() > 0 || (own.Length() == 0 && m.Find(".ownFleet").Length() > 0) {
		return w, errOrionTiming
	}
	timers := m.Find(".fleetEventRow.npc .missionCountdown, .missionDetailsRow:not(.header) .missionCountdown").FilterFunction(func(_ int, t *goquery.Selection) bool {
		return t.Closest(".fleetEventRow").Not(".npc").Length() == 0
	})
	include := func(seconds int64) {
		w.last = max(w.last, seconds)
		if seconds >= until && (w.first == 0 || seconds < w.first) {
			w.first = seconds
		}
	}
	for _, row := range m.Find(".missionDetailsRow:not(.header)").EachIter() {
		if row.Find(".waveApiButton,.waveSimButton,.waveMissionIcon").Length() == 0 {
			continue
		}
		switch row.Find(".missionCountdown").Length() {
		case 1:
			continue
		case 0:
			seconds, err := orionClockDelay(m.Find(".fleetEventRow.npc"), row)
			if err != nil {
				return orionWaves{}, err
			}
			include(seconds)
		default:
			return orionWaves{}, errOrionTiming
		}
	}
	if timers.Length() == 0 {
		timers = m.Find(".targetNode .missionCountdown")
		if timers.Length() == 0 && m.Find(".missionCountdown").Length() == 1 && own.Length() == 0 {
			timers = m.Find(".missionCountdown").Not(".missionCompletedTimer")
		}
	}
	for _, timer := range timers.EachIter() {
		seconds, err := orionSeconds(timer)
		if err != nil {
			return orionWaves{}, err
		}
		include(seconds)
	}
	if w.last == 0 {
		return w, errOrionTiming
	}
	return w, nil
}

// Un seul retrait pour toutes les vagues, même après un redémarrage.
func orionWavePending(row *goquery.Selection) bool {
	return row.Find(".missionCompleted").Length() == 0 && row.Find(".fleetEventRow.npc, .targetNode .missionCountdown, .missionDetailsRow .missionCountdown, .waveApiButton, .waveSimButton").Length() > 0
}

// Pour une défense, compter uniquement les assauts. Le compteur de disparition
// de la mission peut dépasser de plusieurs secondes la dernière vague.
var firstDefenseWave = regexp.MustCompile(`^\s*Vague\s*:\s*1\s*/\s*([1-9][0-9]*)\s*$`)

func orionMissionSchedule(m *goquery.Selection, defense bool) (orionWaves, error) {
	if !defense {
		return orionSchedule(m)
	}
	var w orionWaves
	label := m.Find(".nodeWave")
	count := firstDefenseWave.FindStringSubmatch(label.Text())
	icons := m.Find(".missionDetailsRow:not(.header) .waveMissionIcon")
	if label.Length() != 1 || count == nil || strconv.Itoa(icons.Length()) != count[1] || icons.Not(".combat").Length() != 0 {
		return w, errOrionTiming
	}
	for _, icon := range icons.EachIter() {
		seconds, err := orionSeconds(icon.Closest(".missionDetailsRow").Find(".missionCountdown"))
		if err != nil || seconds <= w.last {
			return orionWaves{}, errOrionTiming
		}
		if w.first == 0 {
			w.first = seconds
		}
		w.last = seconds
	}
	return w, nil
}
