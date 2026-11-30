package formesdevie

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func maxB(t ogame.LifeformType, valeurs map[int]int64) Maxima {
	m := Maxima{}
	for i, v := range valeurs {
		m[IDBatiment(t, i)] = v
	}
	return m
}

func TestIdentifiants(t *testing.T) {
	if IDBatiment(ogame.Humans, 1) != ogame.ResidentialSectorID || IDBatiment(ogame.Kaelesh, 12) != ogame.SupraRefractorID {
		t.Error("identifiants de bâtiments inattendus")
	}
	if IDBatiment(ogame.Rocktal, 3) != ogame.RuneTechnologiumID || IDBatiment(ogame.Mechas, 3) != ogame.RoboticsResearchCentreID {
		t.Error("bâtiment de technologie inattendu")
	}
	if IDBatiment(ogame.NoneLfType, 1) != 0 || IDBatiment(ogame.Humans, 13) != 0 {
		t.Error("identifiant hors limites accepté")
	}
	for _, id := range []ogame.ID{ogame.IntergalacticEnvoysID, ogame.VolcanicBatteriesID, ogame.CatalyserTechnologyID, ogame.HeatRecoveryID} {
		if indexRecherche(id) != 1 {
			t.Errorf("%v : la première recherche de chaque forme de vie a le numéro 1", id)
		}
	}
	if CleRecherche(1) != "tech_11" || CleRecherche(6) != "tech_16" || CleRecherche(7) != "tech_21" || CleRecherche(18) != "tech_36" {
		t.Error("clés de recherche inattendues (même format que TBot : MaxTechs11 à MaxTechs36)")
	}
}

// Tous les bâtiments et recherches de chaque forme de vie existent dans le robot, et les prérequis
// d'un bâtiment sont d'autres bâtiments de forme de vie ou des recherches (sinon requisOK se trompe).
func TestObjetsConnus(t *testing.T) {
	for lf := ogame.Humans; lf <= ogame.Kaelesh; lf++ {
		for i := 1; i <= NbBatiments; i++ {
			id := IDBatiment(lf, i)
			o := ogame.Objs.ByID(id)
			if o == nil || !id.IsLfBuilding() {
				t.Fatalf("bâtiment %d inconnu", id)
			}
			for rid := range o.GetRequirements() {
				if !rid.IsLfBuilding() && !rid.IsTech() {
					t.Errorf("%s : prérequis %v ni bâtiment de forme de vie ni recherche", o.GetName(), rid)
				}
			}
		}
	}
	for _, ids := range [][]ogame.ID{ogame.HumansTechnologiesIDs, ogame.RocktalTechnologiesIDs, ogame.MechasTechnologiesIDs, ogame.KaeleshTechnologiesIDs} {
		if len(ids) != NbRecherches {
			t.Errorf("%d recherches, attendu %d", len(ids), NbRecherches)
		}
		for n, id := range ids {
			if indexRecherche(id) != n+1 {
				t.Errorf("%v : numéro %d attendu %d", id, indexRecherche(id), n+1)
			}
			if ogame.Objs.ByID(id) == nil {
				t.Errorf("recherche %d inconnue", id)
			}
		}
	}
}

func TestToutAZeroNeLanceRien(t *testing.T) {
	e := Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{}, Techs: map[ogame.ID]int64{ogame.IntergalacticEnvoysID: 1}, Population: 1e9}
	if id, ok := ProchainBatiment(e, Maxima{}); ok {
		t.Errorf("rien à construire, obtenu %v", id)
	}
	if id, ok := ProchaineRecherche(e, MaximaRecherches{}); ok {
		t.Errorf("rien à rechercher, obtenu %v", id)
	}
}

func TestBatimentMoinsCherEtNiveauMax(t *testing.T) {
	e := Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{ogame.ResidentialSectorID: 5}, Population: 1e9}
	// Secteur résidentiel (7 métal de base) plus cher au niveau 6 que la ferme biosphère niveau 1 ?
	id, ok := ProchainBatiment(e, maxB(ogame.Humans, map[int]int64{1: 10, 2: 10}))
	if !ok {
		t.Fatal("un bâtiment attendu")
	}
	moins := ogame.ResidentialSectorID
	if valeur(prix(ogame.BiosphereFarmID, 1)) < valeur(prix(ogame.ResidentialSectorID, 6)) {
		moins = ogame.BiosphereFarmID
	}
	if id != moins {
		t.Errorf("le moins cher attendu (%v), obtenu %v", moins, id)
	}
	// Au niveau maximum : plus rien pour ce bâtiment.
	e.Batiments[ogame.ResidentialSectorID] = 10
	e.Batiments[ogame.BiosphereFarmID] = 10
	if id, ok := ProchainBatiment(e, maxB(ogame.Humans, map[int]int64{1: 10, 2: 10})); ok {
		t.Errorf("niveaux maximum atteints, obtenu %v", id)
	}
}

func TestPrerequisEtPopulation(t *testing.T) {
	// Centre de recherche : demande secteur résidentiel 21 et ferme 22.
	e := Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{ogame.ResidentialSectorID: 20, ogame.BiosphereFarmID: 22}, Population: 1e9}
	max := maxB(ogame.Humans, map[int]int64{3: 5})
	if _, ok := ProchainBatiment(e, max); ok {
		t.Error("prérequis manquants : rien à construire")
	}
	e.Batiments[ogame.ResidentialSectorID] = 21
	if id, ok := ProchainBatiment(e, max); !ok || id != ogame.ResearchCentreID {
		t.Errorf("centre de recherche attendu, obtenu %v", id)
	}
	// Académie des sciences : coûte de la population.
	e = Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{ogame.ResidentialSectorID: 41}, Population: 1000}
	max = maxB(ogame.Humans, map[int]int64{4: 3})
	if _, ok := ProchainBatiment(e, max); ok {
		t.Error("population insuffisante : rien à construire")
	}
	e.Population = 1e12
	if id, ok := ProchainBatiment(e, max); !ok || id != ogame.AcademyOfSciencesID {
		t.Errorf("académie des sciences attendue, obtenu %v", id)
	}
}

func TestBatimentTechnoAttendLaRecherche(t *testing.T) {
	e := Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{ogame.ResidentialSectorID: 21, ogame.BiosphereFarmID: 22}, Population: 1e9, RechercheLf: ogame.IntergalacticEnvoysID}
	if _, ok := ProchainBatiment(e, maxB(ogame.Humans, map[int]int64{3: 5})); ok {
		t.Error("une recherche de forme de vie est en cours : le bâtiment de technologie attend")
	}
}

func TestRecherchesDesEmplacementsSeulement(t *testing.T) {
	e := Etat{Type: ogame.Humans, Techs: map[ogame.ID]int64{
		ogame.IntergalacticEnvoysID:       3,  // numéro 1
		ogame.VolcanicBatteriesID:         3,  // numéro 1 aussi (autre forme de vie, même numéro)
		ogame.HighPerformanceExtractorsID: 10, // numéro 2
	}}
	max := MaximaRecherches{1: 4, 2: 10}
	id, ok := ProchaineRecherche(e, max)
	if !ok || (id != ogame.IntergalacticEnvoysID && id != ogame.VolcanicBatteriesID) {
		t.Fatalf("une recherche de numéro 1 attendue, obtenu %v", id)
	}
	e.Techs[ogame.IntergalacticEnvoysID], e.Techs[ogame.VolcanicBatteriesID] = 4, 4
	if id, ok := ProchaineRecherche(e, max); ok {
		t.Errorf("niveaux maximum atteints (le numéro 2 est à son maximum), obtenu %v", id)
	}
}

// Les clés de la tâche et celles du catalogue de l'onglet Réglage doivent être les mêmes,
// et tout doit être à 0 par défaut (rien ne se lance tant que l'utilisateur ne choisit pas).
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
	for _, k := range append(clesBatiments(), clesRecherches()...) {
		c, ok := champs[k]
		if !ok {
			t.Errorf("clé %q absente du catalogue", k)
			continue
		}
		if c.Defaut != 0 {
			t.Errorf("%q : défaut %v, attendu 0", k, c.Defaut)
		}
		delete(champs, k)
	}
	for _, k := range []string{CleIntervalleMin, CleIntervalleMax, CleExclure} {
		if _, ok := champs[k]; !ok {
			t.Errorf("clé %q absente du catalogue", k)
		}
		delete(champs, k)
	}
	for k := range champs {
		t.Errorf("clé %q du catalogue inconnue de la tâche", k)
	}
	r := reglage.New(t.TempDir())
	if r.Actif(Section) {
		t.Error("tâche active par défaut")
	}
}
