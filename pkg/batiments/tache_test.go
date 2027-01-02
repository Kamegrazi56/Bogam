package batiments

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif          bool
	echange        bool
	prioriteUsines bool
	entiers        map[string]int
	exclure        string
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Booleen(_, cle string) bool {
	if cle == ClePrioriteUsines {
		return p.prioriteUsines
	}
	if cle == CleEchangeRessources {
		return p.echange
	}
	return false
}
func (p *param) Entier(_, cle string) int {
	return p.entiers[cle]
}
func (p *param) Texte(_, cle string) string {
	if cle == CleExclure {
		return p.exclure
	}
	return ""
}

type jeuFaux struct {
	cibles    []Cible
	etat      Etat
	cout      ogame.Resources
	erreurCst error
	appels    []ogame.ID // bâtiments dont la construction a été demandée
	etats     int
}

func (j *jeuFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuFaux) Etat(Cible) (Etat, error) { j.etats++; return j.etat, nil }
func (j *jeuFaux) Cout(Cible, ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.cout, 5 * time.Minute, nil
}
func (j *jeuFaux) Construire(_ Cible, id ogame.ID) error {
	j.appels = append(j.appels, id)
	return j.erreurCst
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return t, &now
}

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true, entiers: map[string]int{"mine_metal": 10, CleIntervalleMin: 10, CleIntervalleMax: 10}}
	j := &jeuFaux{
		cibles: []Cible{{ID: 1, Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 3, Type: ogame.PlanetType}}},
		etat: Etat{Niveaux: map[ogame.ID]int64{ogame.MetalMineID: 3}, Recherches: map[ogame.ID]int64{},
			ChampsLibres: 50, Dispo: ogame.Resources{Metal: 1000, Crystal: 1000, Deuterium: 1000}},
		cout: ogame.Resources{Metal: 500, Crystal: 100},
	}
	dort := false
	return p, j, &dort
}

func TestEteinteNeFaitRien(t *testing.T) {
	p, j, dort := base()
	p.actif = false
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("tâche éteinte : aucun appel au jeu attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestConstruitLeBatimentChoisi(t *testing.T) {
	p, j, dort := base()
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != ogame.MetalMineID {
		t.Fatalf("une construction de mine de métal attendue, obtenu %v", j.appels)
	}
	// Juste après : prochain contrôle pas encore arrivé, on ne refait rien.
	tache.Controler()
	if len(j.appels) != 1 {
		t.Errorf("pas de deuxième construction avant la fin : %v", j.appels)
	}
	// Après la durée de la construction (5 min + marge) : nouveau contrôle.
	*now = now.Add(6 * time.Minute)
	tache.Controler()
	if len(j.appels) != 2 {
		t.Errorf("après la durée, un nouveau contrôle est attendu : %v", j.appels)
	}
}

func TestPasAssezDeRessources(t *testing.T) {
	p, j, dort := base()
	j.cout = ogame.Resources{Metal: 5000}
	j.etat.Production = ogame.Resources{Metal: 600} // 5000-1000 = 4000 → ~6,7 h : borné à 10 min
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Errorf("pas assez de ressources : aucune construction, obtenu %v", j.appels)
	}
	if d := tache.prochaine[1].Sub(tache.local()); d != 10*time.Minute {
		t.Errorf("attente bornée à l'intervalle maximum, obtenu %v", d)
	}
}

func TestAttenteCourteSiRessourcesBientot(t *testing.T) {
	p, j, dort := base()
	j.cout = ogame.Resources{Metal: 1100}
	j.etat.Production = ogame.Resources{Metal: 3600} // 100 de plus à 1/s → 100 s + 30 s
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if d := tache.prochaine[1].Sub(tache.local()); d != 130*time.Second {
		t.Errorf("attendu 130 s, obtenu %v", d)
	}
}

func TestSommeilBloque(t *testing.T) {
	p, j, dort := base()
	*dort = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Error("le robot dort : aucun appel attendu")
	}
	*dort = false
	tache.Controler()
	if len(j.appels) != 1 {
		t.Error("au réveil, la construction doit partir")
	}
}

func TestConstructionDejaEnCours(t *testing.T) {
	p, j, dort := base()
	j.etat.Construction = ogame.SolarPlantID
	j.etat.ResteConstruct = 120
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("une construction est déjà en cours")
	}
	if d := tache.prochaine[1].Sub(tache.local()); d != 120*time.Second+margeFin {
		t.Errorf("attente jusqu'à la fin de la construction, obtenu %v", d)
	}
}

func TestPlaneteExclue(t *testing.T) {
	p, j, dort := base()
	p.exclure = "1:2:3"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Error("planète exclue : aucun appel attendu")
	}
}

func TestExclusionInvalideBloqueTout(t *testing.T) {
	p, j, dort := base()
	p.exclure = "n'importe quoi"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("liste d'exclusions invalide : rien ne doit être construit")
	}
}

func TestRefusDuJeu(t *testing.T) {
	p, j, dort := base()
	j.erreurCst = errors.New("non")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 {
		t.Fatalf("une tentative attendue, obtenu %v", j.appels)
	}
	// pas de nouvelle tentative immédiate
	tache.Controler()
	if len(j.appels) != 1 {
		t.Error("après un refus, attendre l'intervalle avant de réessayer")
	}
}

func TestLuneUtiliseLesMaximaDeLaLune(t *testing.T) {
	p, j, dort := base()
	p.entiers = map[string]int{"lune_base": 2, "mine_metal": 50, CleIntervalleMin: 10, CleIntervalleMax: 10}
	j.cibles = []Cible{{ID: 7, Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 3, Type: ogame.MoonType}, Lune: true}}
	j.etat.Niveaux = map[ogame.ID]int64{}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != ogame.LunarBaseID {
		t.Errorf("base lunaire attendue, obtenu %v", j.appels)
	}
}

func TestSuiviTableauBatiments(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	tache.Controler()
	cours, date := tache.Suivi.Lire()
	if cours || date.IsZero() || !date.Equal(tache.prochaine[1]) {
		t.Fatal(cours, date)
	}
}

func TestDepensesBatiments(t *testing.T) {
	for _, tc := range []struct {
		maximum         int
		manque, attente bool
	}{{3, false, false}, {4, true, true}, {4, false, false}, {5, false, true}} {
		p, j, dort := base()
		p.entiers["mine_metal"] = tc.maximum
		if tc.manque {
			j.cout.Metal = 5000
		}
		tache, _ := nouvelle(p, j, dort)
		tache.Controler()
		if a, i := tache.Suivi.BilanDepenses(); a != tc.attente || i {
			t.Errorf("%+v : attente %v, incomplet %v", tc, a, i)
		}
	}
}

func TestDepensesNiveauxRestants(t *testing.T) {
	p, j, dort := base()
	p.entiers["mine_metal"] = 6
	p.entiers["mine_cristal"] = 3
	j.etat.Construction = ogame.MetalMineID
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	_, _, liste := tache.Suivi.DetailDepenses()
	if len(liste) != 2 || liste[0].Acquis != 4 || liste[0].File != 1 || liste[0].Cible != 6 || liste[1].Cible != 3 || liste[1].Motif == "" || len(j.appels) > 0 {
		t.Fatal(liste)
	}
}

func TestDepensesRefus(t *testing.T) {
	p, j, dort := base()
	j.erreurCst = errors.New("refus")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	_, _, liste := tache.Suivi.DetailDepenses()
	if len(liste) != 1 || liste[0].Acquis != 3 || liste[0].Financable || liste[0].Motif != "Lancement refusé" {
		t.Fatal(liste)
	}
}

func TestPrioriteUsines(t *testing.T) {
	for _, cas := range []struct {
		nom                         string
		actif                       bool
		robots, ordinateur, nanites int64
		attendu                     ogame.ID
	}{
		{"désactivée", false, 0, 0, 0, ogame.MetalMineID},
		{"colonie", true, 0, 0, 0, ogame.RoboticsFactoryID},
		{"ordinateur insuffisant", true, 10, 9, 0, ogame.MetalMineID},
		{"nanites accessibles", true, 10, 10, 0, ogame.NaniteFactoryID},
		{"objectifs atteints", true, 10, 10, 1, ogame.MetalMineID},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			p, j, dort := base()
			p.prioriteUsines = cas.actif
			p.entiers["usine_robots"] = 10
			p.entiers["usine_nanites"] = 1
			j.etat.Niveaux[ogame.RoboticsFactoryID] = cas.robots
			j.etat.Niveaux[ogame.NaniteFactoryID] = cas.nanites
			j.etat.Recherches[ogame.ComputerTechnologyID] = cas.ordinateur
			tache, _ := nouvelle(p, j, dort)
			tache.Controler()
			if len(j.appels) != 1 || j.appels[0] != cas.attendu {
				t.Fatalf("attendu %v, obtenu %v", cas.attendu, j.appels)
			}
		})
	}
}
