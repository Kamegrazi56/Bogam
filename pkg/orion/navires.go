package orion

import "github.com/alaingilbert/ogame/pkg/ogame"

type NavireDefense struct {
	ID       ogame.ID
	Cle, Nom string
}

// NaviresDefense fournit les mêmes clés aux réglages et à la préparation du vol.
// Les quatre clés historiques conservent les quantités déjà enregistrées.
func NaviresDefense(pvp bool) []NavireDefense {
	navires := []NavireDefense{
		{ogame.LightFighterID, "defense_chasseurs_legers", "Chasseurs légers"},
		{ogame.HeavyFighterID, "defense_chasseurs_lourds", "Chasseurs lourds"},
		{ogame.CruiserID, "defense_croiseurs", "Croiseurs"},
		{ogame.BattleshipID, "defense_bataille", "Vaisseaux de bataille"},
		{ogame.BattlecruiserID, "defense_traqueurs", "Traqueurs"},
		{ogame.BomberID, "defense_bombardiers", "Bombardiers"},
		{ogame.DestroyerID, "defense_destructeurs", "Destructeurs"},
		{ogame.DeathstarID, "defense_edlm", "Étoiles de la mort"},
		{ogame.ReaperID, "defense_faucheurs", "Faucheurs"},
		{ogame.PathfinderID, "defense_eclaireurs", "Éclaireurs"},
		{ogame.SmallCargoID, "defense_pt", "Petits transporteurs"},
		{ogame.LargeCargoID, "defense_gt", "Grands transporteurs"},
		{ogame.ColonyShipID, "defense_colonisateurs", "Vaisseaux de colonisation"},
		{ogame.RecyclerID, "defense_recycleurs", "Recycleurs"},
		{ogame.EspionageProbeID, "defense_sondes", "Sondes d’espionnage"},
	}
	if pvp {
		for i := range navires {
			navires[i].Cle = "jcj_" + navires[i].Cle
		}
	}
	return navires
}
