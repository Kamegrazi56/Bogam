package ogame

// interstellarAnomalyScanner : « Scanner d'anomalies interstellaire » (id 45), installation de planète.
// Coût et prérequis relevés dans le jeu (page Installations, technologydetails et arbre technologique) :
// niveau 1 = 90 métal, 45 cristal, 15 deutérium, puis ×1,5 à chaque niveau, sans énergie.
type interstellarAnomalyScanner struct {
	BaseBuilding
}

func newInterstellarAnomalyScanner() *interstellarAnomalyScanner {
	b := new(interstellarAnomalyScanner)
	b.Name = "interstellar anomaly scanner"
	b.ID = InterstellarAnomalyScannerID
	b.IncreaseFactor = 1.5
	b.BaseCost = Resources{Metal: 90, Crystal: 45, Deuterium: 15}
	b.Requirements = map[ID]int64{ShipyardID: 5, AstrophysicsID: 5, CombustionDriveID: 1}
	return b
}
