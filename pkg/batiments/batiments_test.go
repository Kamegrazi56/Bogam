package batiments

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func etatDe(niv map[ogame.ID]int64) Etat {
	return Etat{Niveaux: niv, Recherches: map[ogame.ID]int64{}, ChampsLibres: 100}
}

func TestToutAZeroNeConstruitRien(t *testing.T) {
	if id, ok := Prochain(etatDe(nil), Maxima{}, false); ok {
		t.Errorf("rien ne devrait être choisi, obtenu %s", Nom(id))
	}
	if id, ok := Prochain(etatDe(nil), Maxima{}, true); ok {
		t.Errorf("rien ne devrait être choisi sur la lune, obtenu %s", Nom(id))
	}
}

func TestMoinsCherDAbord(t *testing.T) {
	// Mine de métal niveau 20 (très chère) : la mine de cristal niveau 1 est moins chère.
	e := etatDe(map[ogame.ID]int64{ogame.MetalMineID: 20, ogame.CrystalMineID: 0})
	id, ok := Prochain(e, Maxima{ogame.MetalMineID: 30, ogame.CrystalMineID: 30}, false)
	if !ok || id != ogame.CrystalMineID {
		t.Errorf("attendu la mine de cristal, obtenu %v %v", id, ok)
	}
}

func TestNiveauMaxRespecte(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{ogame.MetalMineID: 10})
	if _, ok := Prochain(e, Maxima{ogame.MetalMineID: 10}, false); ok {
		t.Error("la mine est déjà au niveau maximum")
	}
	if id, ok := Prochain(e, Maxima{ogame.MetalMineID: 11}, false); !ok || id != ogame.MetalMineID {
		t.Errorf("la mine doit monter, obtenu %v %v", id, ok)
	}
}

func TestEnergieNegative(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{})
	e.Energie = -50
	max := Maxima{ogame.MetalMineID: 10, ogame.SolarPlantID: 5}
	if id, _ := Prochain(e, max, false); id != ogame.SolarPlantID {
		t.Errorf("énergie négative : centrale solaire attendue, obtenu %v", id)
	}
	// centrale solaire au maximum et sans fusion autorisée : on construit autre chose.
	e.Niveaux[ogame.SolarPlantID] = 5
	if id, _ := Prochain(e, max, false); id != ogame.MetalMineID {
		t.Errorf("attendu la mine de métal, obtenu %v", id)
	}
}

func TestHangarsSansSeuilDeRemplissage(t *testing.T) {
	for _, id := range []ogame.ID{ogame.MetalStorageID, ogame.CrystalStorageID, ogame.DeuteriumTankID} {
		t.Run(Nom(id), func(t *testing.T) {
			e := etatDe(map[ogame.ID]int64{id: 4})
			e.Capacite = ogame.Resources{Metal: 100, Crystal: 100, Deuterium: 100}
			max := Maxima{id: 5, ogame.MetalMineID: 10}
			for _, n := range []int64{0, 50, 89, 90, 100} {
				e.Dispo = ogame.Resources{Metal: n, Crystal: n, Deuterium: n}
				if got, ok := Prochain(e, max, false); !ok || got != id {
					t.Errorf("remplissage %d %% : attendu %v, obtenu %v", n, id, got)
				}
			}
			e.Niveaux[id] = 5
			if got, _ := Prochain(e, max, false); got != ogame.MetalMineID {
				t.Errorf("plafond atteint : mine attendue, obtenu %v", got)
			}
		})
	}
}

func TestHangarsVidesJusquAuxNiveauxDemandes(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{})
	max := Maxima{
		ogame.DeuteriumTankID: 2, ogame.CrystalStorageID: 1,
		ogame.MetalStorageID: 1, ogame.MetalMineID: 1,
	}
	for _, attendu := range []ogame.ID{
		ogame.DeuteriumTankID, ogame.DeuteriumTankID,
		ogame.CrystalStorageID, ogame.MetalStorageID, ogame.MetalMineID,
	} {
		id, ok := Prochain(e, max, false)
		if !ok || id != attendu {
			t.Fatalf("niveaux %v : attendu %v, obtenu %v", e.Niveaux, attendu, id)
		}
		e.Niveaux[id]++
	}
	if id, ok := Prochain(e, max, false); ok {
		t.Fatalf("tous les objectifs sont atteints, choix inattendu : %v", id)
	}
}

func TestPrerequis(t *testing.T) {
	// Le chantier spatial exige l'usine de robots niveau 2.
	e := etatDe(map[ogame.ID]int64{ogame.RoboticsFactoryID: 1})
	if _, ok := Prochain(e, Maxima{ogame.ShipyardID: 5}, false); ok {
		t.Error("chantier spatial impossible sans usine de robots niveau 2")
	}
	e.Niveaux[ogame.RoboticsFactoryID] = 2
	if id, ok := Prochain(e, Maxima{ogame.ShipyardID: 5}, false); !ok || id != ogame.ShipyardID {
		t.Errorf("chantier spatial attendu, obtenu %v %v", id, ok)
	}
	// L'usine de nanites exige la technologie Ordinateur niveau 10 (usine de robots 10 aussi).
	e = etatDe(map[ogame.ID]int64{ogame.RoboticsFactoryID: 10})
	if _, ok := Prochain(e, Maxima{ogame.NaniteFactoryID: 2}, false); ok {
		t.Error("nanites impossibles sans technologie Ordinateur")
	}
	e.Recherches[ogame.ComputerTechnologyID] = 10
	if id, ok := Prochain(e, Maxima{ogame.NaniteFactoryID: 2}, false); !ok || id != ogame.NaniteFactoryID {
		t.Errorf("nanites attendues, obtenu %v %v", id, ok)
	}
}

func TestLaboratoireBloqueParUneRecherche(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{})
	e.RechercheEnCours = true
	if _, ok := Prochain(e, Maxima{ogame.ResearchLabID: 5}, false); ok {
		t.Error("le laboratoire ne peut pas monter pendant une recherche")
	}
}

func TestChampsPleins(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{})
	e.ChampsLibres = 0
	if _, ok := Prochain(e, Maxima{ogame.MetalMineID: 10}, false); ok {
		t.Error("aucun champ libre : rien à construire")
	}
}

func TestOrdreLune(t *testing.T) {
	max := Maxima{ogame.LunarBaseID: 3, ogame.RoboticsFactoryID: 3, ogame.SensorPhalanxID: 3}
	e := etatDe(map[ogame.ID]int64{})
	if id, _ := Prochain(e, max, true); id != ogame.LunarBaseID {
		t.Errorf("base lunaire d'abord, obtenu %v", id)
	}
	e.Niveaux[ogame.LunarBaseID] = 3
	if id, _ := Prochain(e, max, true); id != ogame.RoboticsFactoryID {
		t.Errorf("usine de robots ensuite, obtenu %v", id)
	}
	e.Niveaux[ogame.RoboticsFactoryID] = 3
	if id, _ := Prochain(e, max, true); id != ogame.SensorPhalanxID {
		t.Errorf("phalange ensuite, obtenu %v", id)
	}
}

func TestExclusions(t *testing.T) {
	m, err := ParserExclusions("3:333:15, 2:100:4;[1:1:1]")
	if err != nil || len(m) != 3 || !m[[3]int64{3, 333, 15}] || !m[[3]int64{1, 1, 1}] {
		t.Errorf("exclusions mal lues : %v %v", m, err)
	}
	if m, err := ParserExclusions(""); err != nil || len(m) != 0 {
		t.Errorf("texte vide : %v %v", m, err)
	}
	for _, mauvais := range []string{"3:333", "a:b:c", "3:333:15:1", "0:1:1"} {
		if _, err := ParserExclusions(mauvais); err == nil {
			t.Errorf("%q devrait être refusé", mauvais)
		}
	}
}

// Les clés de la table Niveaux et celles du catalogue de l'onglet Réglage doivent être les mêmes,
// et tout doit être à 0 par défaut (rien ne se construit tant que l'utilisateur ne choisit pas).
func TestCatalogueCoherent(t *testing.T) {
	var champs map[string]reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle != Section {
			continue
		}
		if !s.Disponible {
			t.Fatal("la section doit être disponible")
		}
		champs = map[string]reglage.Champ{}
		for _, c := range s.Champs {
			champs[c.Cle] = c
		}
	}
	if champs == nil {
		t.Fatal("section absente du catalogue")
	}
	for _, n := range Niveaux {
		c, ok := champs[n.Cle]
		if !ok {
			t.Errorf("clé %q absente du catalogue", n.Cle)
			continue
		}
		if c.Defaut != 0 {
			t.Errorf("%q : défaut %v, attendu 0", n.Cle, c.Defaut)
		}
		delete(champs, n.Cle)
	}
	for _, k := range []string{CleIntervalleMin, CleIntervalleMax, CleExclure, CleEchangeRessources, ClePrioriteUsines} {
		c, ok := champs[k]
		if !ok {
			t.Errorf("clé %q absente du catalogue", k)
			continue
		}
		if (k == CleEchangeRessources || k == ClePrioriteUsines) && (c.Type != reglage.Booleen || c.Defaut != false) {
			t.Errorf("%q : attendu booléen éteint par défaut, obtenu type=%q défaut=%v", k, c.Type, c.Defaut)
		}
		delete(champs, k)
	}
	for k := range champs {
		t.Errorf("clé %q du catalogue inconnue de la tâche", k)
	}
}

func TestScannerAnomaliesPrerequis(t *testing.T) {
	max := Maxima{ogame.InterstellarAnomalyScannerID: 30}
	e := etatDe(map[ogame.ID]int64{ogame.ShipyardID: 5, ogame.InterstellarAnomalyScannerID: 26})
	e.Recherches[ogame.AstrophysicsID], e.Recherches[ogame.CombustionDriveID] = 5, 1
	if id, ok := Prochain(e, max, false); !ok || id != ogame.InterstellarAnomalyScannerID {
		t.Errorf("le scanner doit monter, obtenu %v %v", id, ok)
	}
	e.Recherches[ogame.AstrophysicsID] = 4
	if _, ok := Prochain(e, max, false); ok {
		t.Error("sans astrophysique 5, le scanner ne doit pas être construit")
	}
	e.Recherches[ogame.AstrophysicsID] = 5
	e.Niveaux[ogame.ShipyardID] = 4
	if _, ok := Prochain(e, max, false); ok {
		t.Error("sans chantier spatial 5, le scanner ne doit pas être construit")
	}
	e.Niveaux[ogame.ShipyardID] = 5
	if _, ok := Prochain(e, Maxima{}, false); ok {
		t.Error("réglé à 0, le scanner ne doit pas être construit")
	}
	if Nom(ogame.InterstellarAnomalyScannerID) != "scanner d'anomalies interstellaire" {
		t.Errorf("nom inattendu : %s", Nom(ogame.InterstellarAnomalyScannerID))
	}
}

func TestPrioriteUsinesOrdre(t *testing.T) {
	e := etatDe(map[ogame.ID]int64{ogame.RoboticsFactoryID: 10})
	e.Recherches[ogame.ComputerTechnologyID] = 10
	max := Maxima{ogame.SolarPlantID: 1, ogame.MetalStorageID: 1, ogame.RoboticsFactoryID: 15, ogame.NaniteFactoryID: 1, ogame.MetalMineID: 1, ogame.LunarBaseID: 1}
	e.Energie = -1
	for _, attendu := range []ogame.ID{ogame.SolarPlantID, ogame.MetalStorageID, ogame.RoboticsFactoryID, ogame.NaniteFactoryID, ogame.RoboticsFactoryID} {
		if id, ok := choisirProchain(e, max, false, true); !ok || id != attendu {
			t.Fatalf("attendu %v, obtenu %v", attendu, id)
		}
		e.Niveaux[attendu]++
	}
	if id, _ := choisirProchain(e, max, true, true); id != ogame.LunarBaseID {
		t.Errorf("base lunaire attendue, obtenu %v", id)
	}
}

func TestPrioriteUsinesEnregistree(t *testing.T) {
	dir := t.TempDir()
	r := reglage.New(dir)
	if err := r.Enregistrer(reglage.Valeurs{Section: {ClePrioriteUsines: true}}); err != nil {
		t.Fatal(err)
	}
	relu := reglage.New(dir)
	if _, err := relu.Charger(); err != nil {
		t.Fatal(err)
	}
	if !relu.Booleen(Section, ClePrioriteUsines) {
		t.Fatal("priorité perdue au rechargement")
	}
}
