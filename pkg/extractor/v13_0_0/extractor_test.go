package v13_0_0

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/stretchr/testify/assert"
)

func TestExtractLfBonusesV13(t *testing.T) {
	pageHTML := []byte(`
<bonus-item-content data-toggable-target="ships"><bonus-item-content-holder>
  <inner-bonus-item-heading data-toggable="202"><bonus-items>
    <bonus-item>-</bonus-item><bonus-item>-</bonus-item><bonus-item>-</bonus-item>
    <bonus-item>3.04%</bonus-item><bonus-item>4.87%</bonus-item><bonus-item>-0.13%</bonus-item>
  </bonus-items></inner-bonus-item-heading>
</bonus-item-content-holder></bonus-item-content>
<bonus-item-content data-toggable-target="costreduction"><bonus-item-content-holder>
  <inner-bonus-item-heading data-toggable="114"><bonus-items>
    <bonus-item>-</bonus-item><bonus-item>1.11%</bonus-item>
  </bonus-items></inner-bonus-item-heading>
</bonus-item-content-holder></bonus-item-content>
<bonus-item-content data-toggable-target="expedition"><bonus-item-content-holder>
  <inner-bonus-item-heading data-toggable="ResultBooster"><div class="subCategoryBonus">2.23%</div></inner-bonus-item-heading>
</bonus-item-content-holder></bonus-item-content>
<bonus-item-content data-toggable-target="characterclasses"><bonus-item-content-holder>
  <inner-bonus-item-heading data-toggable="603"><div class="subCategoryBonus">Total: 1.5%</div></inner-bonus-item-heading>
</bonus-item-content-holder></bonus-item-content>`)

	bonuses, err := NewExtractor().ExtractLfBonuses(pageHTML)
	assert.NoError(t, err)
	assert.Equal(t, 0.0304, bonuses.LfShipBonuses[ogame.SmallCargoID].Speed)
	assert.Equal(t, 0.0487, bonuses.LfShipBonuses[ogame.SmallCargoID].CargoCapacity)
	assert.Equal(t, -0.0013, bonuses.LfShipBonuses[ogame.SmallCargoID].FuelConsumption)
	assert.Equal(t, 0.0111, bonuses.CostTimeBonuses[ogame.HyperspaceTechnologyID].Duration)
	assert.Equal(t, 0.0223, bonuses.LfResourceBonuses.ResourcesExpedition)
	assert.Equal(t, 0.015, bonuses.CharacterClassesBonuses.Characterclasses3)
}
