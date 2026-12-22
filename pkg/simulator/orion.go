package simulator

import (
	"fmt"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type OrionFleet struct {
	Ships ogame.ShipsInfos
	Tech  ogame.Researches
}

const OrionTrials = 10

func (f OrionFleet) entity() *entity {
	s := f.Ships
	e := &entity{
		Weapon: int(f.Tech.WeaponsTechnology), Shield: int(f.Tech.ShieldingTechnology), Armour: int(f.Tech.ArmourTechnology),
		SmallCargo: int(s.SmallCargo), LargeCargo: int(s.LargeCargo), LightFighter: int(s.LightFighter), HeavyFighter: int(s.HeavyFighter),
		Cruiser: int(s.Cruiser), Battleship: int(s.Battleship), ColonyShip: int(s.ColonyShip), Recycler: int(s.Recycler),
		EspionageProbe: int(s.EspionageProbe), Bomber: int(s.Bomber), Destroyer: int(s.Destroyer), Deathstar: int(s.Deathstar),
		Battlecruiser: int(s.Battlecruiser), Reaper: int(s.Reaper), Pathfinder: int(s.Pathfinder),
	}
	e.reset()
	e.Units = make([]CombatUnit, e.TotalUnits)
	return e
}

// CheckOrion requires every trial to clear every wave. Fixed seeds prevent
// repeating a failed check each minute until a lucky sample passes.
func CheckOrion(own OrionFleet, waves []OrionFleet) error {
	if len(waves) == 0 || len(waves) > 10 || !own.Ships.HasCombatShips() {
		return fmt.Errorf("flotte de combat ou vagues Orion manquantes")
	}
	// Bound allocations and refuse levels outside the packed combat unit format.
	budget := int64(1000000)
	for _, f := range append([]OrionFleet{own}, waves...) {
		t := f.Tech
		if !f.Ships.HasFlyableShips() || t.WeaponsTechnology < 0 || t.WeaponsTechnology > 100 || t.ShieldingTechnology < 0 || t.ShieldingTechnology > int64(maxShieldLevel) || t.ArmourTechnology < 0 || t.ArmourTechnology > int64(maxArmourLevel) {
			return fmt.Errorf("forces Orion hors limites de simulation")
		}
		for _, n := range f.Ships.Iter() {
			if n > budget {
				return fmt.Errorf("trop de vaisseaux pour la simulation Orion")
			}
			budget -= n
		}
	}
	deadline := time.Now().Add(4 * time.Second)
	cs := newCombatSimulator(&entity{}, own.entity())
	enemies := make([]*entity, len(waves))
	for i, w := range waves {
		enemies[i] = w.entity()
	}
	for trial := 1; trial <= OrionTrials; trial++ {
		cs.rng.Seed(int64(trial))
		cs.Defender.init()
		for i, enemy := range enemies {
			cs.Attacker = *enemy
			cs.Attacker.init()
			// Keep surviving units and hull damage. Shields recharge between
			// rounds, but do not grant an extra recharge at the wave boundary.
			for round := 0; round < cs.MaxRounds; round++ {
				if time.Now().After(deadline) {
					return fmt.Errorf("simulation Orion trop longue, départ suspendu")
				}
				cs.attackerFires()
				cs.defenderFires()
				cs.removeDestroyedUnits()
				if cs.isCombatDone() {
					break
				}
				cs.restoreShields()
			}
			if cs.Attacker.TotalUnits != 0 || cs.Defender.TotalUnits == 0 {
				return fmt.Errorf("départ refusé : victoire non prévue à la vague %d (essai %d/%d)", i+1, trial, OrionTrials)
			}
		}
	}
	return nil
}
