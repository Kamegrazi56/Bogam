package ogame

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Valeurs relevées dans le jeu (coût « nécessaire pour le niveau N », technologydetails).
func TestInterstellarAnomalyScannerGetPrice(t *testing.T) {
	s := newInterstellarAnomalyScanner()
	assert.Equal(t, Resources{Metal: 90, Crystal: 45, Deuterium: 15}, s.GetPrice(1, LfBonuses{}))
	assert.Equal(t, Resources{Metal: 455, Crystal: 227, Deuterium: 75}, s.GetPrice(5, LfBonuses{}))
	assert.Equal(t, Resources{Metal: 673364, Crystal: 336682, Deuterium: 112227}, s.GetPrice(23, LfBonuses{}))
	assert.Equal(t, Resources{Metal: 3408907, Crystal: 1704453, Deuterium: 568151}, s.GetPrice(27, LfBonuses{}))
}

func TestInterstellarAnomalyScannerRequirementsAndID(t *testing.T) {
	s := newInterstellarAnomalyScanner()
	assert.Equal(t, map[ID]int64{ShipyardID: 5, AstrophysicsID: 5, CombustionDriveID: 1}, s.GetRequirements())
	assert.Equal(t, ID(45), InterstellarAnomalyScannerID)
	assert.True(t, InterstellarAnomalyScannerID.IsFacility())
	assert.True(t, InterstellarAnomalyScannerID.IsBuilding())
	assert.True(t, InterstellarAnomalyScannerID.IsValid())
	assert.Equal(t, "InterstellarAnomalyScanner", InterstellarAnomalyScannerID.String())
	assert.Equal(t, s, Objs.ByID(InterstellarAnomalyScannerID))
	assert.Equal(t, int64(26), Facilities{InterstellarAnomalyScanner: 26}.ByID(InterstellarAnomalyScannerID))
}
