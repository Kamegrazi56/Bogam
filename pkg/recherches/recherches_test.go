package recherches

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func etatDe(labo int64, niv map[ogame.ID]int64) Etat {
	if niv == nil {
		niv = map[ogame.ID]int64{}
	}
	return Etat{Recherches: niv, Laboratoire: labo}
}

func TestToutAZeroNeLanceRien(t *testing.T) {
	if id, ok := Prochain(etatDe(20, nil), Maxima{}); ok {
		t.Errorf("rien ne devrait être choisi, obtenu %s", Nom(id))
	}
	if !(Maxima{}).AucunMaximum() || !(Maxima{ogame.EnergyTechnologyID: 0}).AucunMaximum() || (Maxima{ogame.EnergyTechnologyID: 1}).AucunMaximum() {
		t.Error("AucunMaximum incorrect")
	}
}

func TestPrerequisDuLaboratoire(t *testing.T) {
	max := Maxima{ogame.EspionageTechnologyID: 5}
	if _, ok := Prochain(etatDe(2, nil), max); ok {
		t.Error("espionnage demande un laboratoire niveau 3")
	}
	if id, ok := Prochain(etatDe(3, nil), max); !ok || id != ogame.EspionageTechnologyID {
		t.Errorf("attendu espionnage, obtenu %v %v", id, ok)
	}
}

func TestPrerequisDesAutresRecherches(t *testing.T) {
	max := Maxima{ogame.LaserTechnologyID: 5}
	if _, ok := Prochain(etatDe(10, nil), max); ok {
		t.Error("laser demande énergie 2")
	}
	if id, ok := Prochain(etatDe(10, map[ogame.ID]int64{ogame.EnergyTechnologyID: 2}), max); !ok || id != ogame.LaserTechnologyID {
		t.Errorf("attendu laser, obtenu %v %v", id, ok)
	}
}

func TestNiveauMaximumAtteint(t *testing.T) {
	max := Maxima{ogame.EnergyTechnologyID: 4}
	if _, ok := Prochain(etatDe(10, map[ogame.ID]int64{ogame.EnergyTechnologyID: 4}), max); ok {
		t.Error("niveau maximum atteint : rien à lancer")
	}
	if id, ok := Prochain(etatDe(10, map[ogame.ID]int64{ogame.EnergyTechnologyID: 3}), max); !ok || id != ogame.EnergyTechnologyID {
		t.Errorf("attendu énergie, obtenu %v %v", id, ok)
	}
}

func TestMoinsCherDAbord(t *testing.T) {
	// Énergie niveau 10 (chère) contre ordinateur niveau 0 (bon marché).
	e := etatDe(10, map[ogame.ID]int64{ogame.EnergyTechnologyID: 10})
	id, ok := Prochain(e, Maxima{ogame.EnergyTechnologyID: 20, ogame.ComputerTechnologyID: 20})
	if !ok || id != ogame.ComputerTechnologyID {
		t.Errorf("attendu ordinateur, obtenu %v %v", id, ok)
	}
}

func TestParserPlanete(t *testing.T) {
	if c, ok, err := ParserPlanete(" 3:333:15 "); err != nil || !ok || c != [3]int64{3, 333, 15} {
		t.Errorf("3:333:15 : %v %v %v", c, ok, err)
	}
	if c, ok, err := ParserPlanete("[2:100:4]"); err != nil || !ok || c != [3]int64{2, 100, 4} {
		t.Errorf("[2:100:4] : %v %v %v", c, ok, err)
	}
	if _, ok, err := ParserPlanete(""); err != nil || ok {
		t.Errorf("vide : ok=%v err=%v", ok, err)
	}
	for _, mauvais := range []string{"3:333", "a:b:c", "0:1:1", "1:2:3:4"} {
		if _, _, err := ParserPlanete(mauvais); err == nil {
			t.Errorf("%q accepté", mauvais)
		}
	}
}

// Les clés de la table Niveaux et celles du catalogue de l'onglet Réglage doivent être les mêmes,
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
	for _, n := range Niveaux {
		c, ok := champs[n.Cle]
		if !ok {
			t.Errorf("clé %q absente du catalogue", n.Cle)
			continue
		}
		if c.Defaut != 0 {
			t.Errorf("%q : défaut %v, attendu 0", n.Cle, c.Defaut)
		}
		if ogame.Objs.ByID(n.ID) == nil || !n.ID.IsTech() {
			t.Errorf("%q : identifiant %v n'est pas une recherche connue", n.Cle, n.ID)
		}
		delete(champs, n.Cle)
	}
	for _, k := range []string{CleIntervalleMin, CleIntervalleMax, ClePlanete} {
		if _, ok := champs[k]; !ok {
			t.Errorf("clé %q absente du catalogue", k)
		}
		delete(champs, k)
	}
	c, ok := champs[CleEchangeRessources]
	if !ok {
		t.Errorf("clé %q absente du catalogue", CleEchangeRessources)
	} else if c.Defaut != false {
		t.Errorf("%q : défaut %v, attendu false", CleEchangeRessources, c.Defaut)
	}
	delete(champs, CleEchangeRessources)
	if len(champs) != 0 {
		t.Errorf("clés du catalogue inconnues de la tâche : %v", champs)
	}
}
