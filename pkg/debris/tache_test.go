package debris

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

type param struct {
	actif   bool
	entiers map[string]int
	bools   map[string]bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Booleen(_, cle string) bool { return p.bools[cle] }

type envoi struct {
	depart  Corps
	dest    ogame.Coordinate
	profond bool
	n       int64
}

// jeuFaux : aucune requête réelle ; enregistre les envois demandés.
type jeuFaux struct {
	corps    []Corps
	etat     Etat
	systemes map[[2]int64]Systeme
	navires  map[Corps]Navires
	refus    bool
	envoyes  []envoi
	lectures [][2]int64
	errEtat  error
}

func (j *jeuFaux) Corps() ([]Corps, error) { return j.corps, nil }
func (j *jeuFaux) Etat() (Etat, error)     { return j.etat, j.errEtat }
func (j *jeuFaux) Systeme(g, s int64) (Systeme, error) {
	j.lectures = append(j.lectures, [2]int64{g, s})
	return j.systemes[[2]int64{g, s}], nil
}
func (j *jeuFaux) Vaisseaux(c Corps) (Navires, error) { return j.navires[c], nil }
func (j *jeuFaux) Envoyer(c Corps, dest ogame.Coordinate, profond bool, n int64) error {
	if j.refus {
		return errors.New("refusé")
	}
	j.envoyes = append(j.envoyes, envoi{c, dest, profond, n})
	return nil
}

func planete(id int64, g, s, p int64) Corps {
	return Corps{ID: ogame.CelestialID(id), Coord: ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}}
}
func lune(id int64, g, s, p int64) Corps {
	return Corps{ID: ogame.CelestialID(id), Coord: ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.MoonType}, Lune: true}
}

// nouveau : tâche allumée, les deux types de champs, seuils 300 / 50000, une planète 1:100:8 avec une lune.
func nouveau() (*Tache, *param, *jeuFaux) {
	p := &param{actif: true,
		entiers: map[string]int{CleMinPropres: 300, CleMinProfond: 50000, CleSlotsLibres: 1, CleIntervalleMin: 30, CleIntervalleMax: 60},
		bools:   map[string]bool{ClePropres: true, CleEspaceProfond: true}}
	pl, lu := planete(1, 1, 100, 8), lune(2, 1, 100, 8)
	j := &jeuFaux{
		corps:    []Corps{pl, lu},
		etat:     Etat{Utilises: 0, Total: 10},
		systemes: map[[2]int64]Systeme{{1, 100}: {Champs: map[int64]Champ{}}},
		navires:  map[Corps]Navires{pl: {Recycleurs: 10, Eclaireurs: 10}, lu: {}},
	}
	t := New(p, func() Jeu { return j }, nil)
	t.pause = func(time.Duration) {}
	return t, p, j
}

func TestEteinteSommeilEtJeuDeconnecteNEnvoientRien(t *testing.T) {
	tache, p, j := nouveau()
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 1}}}
	p.actif = false
	tache.Controler()
	p.actif = true
	tache.dort = func() bool { return true }
	tache.Controler()
	tache.dort = func() bool { return false }
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	tache.jeu = func() Jeu { return j }
	p.bools[ClePropres], p.bools[CleEspaceProfond] = false, false
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : %v, lectures %v", j.envoyes, j.lectures)
	}
}

func TestRecolteSeulementAuDessusDuSeuil(t *testing.T) {
	tache, _, j := nouveau()
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 100, Cristal: 100, Requis: 1}}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("champ de 200 sous le seuil de 300 : %v", j.envoyes)
	}
	tache2, _, j2 := nouveau()
	j2.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 200, Cristal: 100, Requis: 3}}}
	tache2.Controler()
	if len(j2.envoyes) != 1 || j2.envoyes[0].n != 3 || j2.envoyes[0].profond || j2.envoyes[0].dest.Type != ogame.DebrisType || j2.envoyes[0].dest.Position != 8 {
		t.Fatalf("une récolte de 3 recycleurs attendue : %+v", j2.envoyes)
	}
}

func TestEspaceProfondUtiliseLesEclaireursEtSonSeuil(t *testing.T) {
	tache, _, j := nouveau()
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{}, Profond: Champ{Metal: 30000, Cristal: 10000, Requis: 17}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("40000 sous le seuil de 50000 : %v", j.envoyes)
	}
	tache2, _, j2 := nouveau()
	j2.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{}, Profond: Champ{Metal: 30000, Cristal: 25000, Requis: 17}}
	tache2.Controler()
	if len(j2.envoyes) != 1 || !j2.envoyes[0].profond || j2.envoyes[0].n != 10 || j2.envoyes[0].dest.Position != 16 || j2.envoyes[0].dest.Type != ogame.DebrisType {
		t.Fatalf("10 éclaireurs (tout ce qui est disponible) vers la position 16 attendus : %+v", j2.envoyes)
	}
}

func TestChoixDesTypesDeChamps(t *testing.T) {
	tache, p, j := nouveau()
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 5000, Requis: 1}}, Profond: Champ{Metal: 90000, Requis: 5}}
	p.bools[ClePropres] = false
	tache.Controler()
	if len(j.envoyes) != 1 || !j.envoyes[0].profond {
		t.Fatalf("seul l'espace profond attendu : %+v", j.envoyes)
	}
	tache2, p2, j2 := nouveau()
	j2.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 5000, Requis: 1}}, Profond: Champ{Metal: 90000, Requis: 5}}
	p2.bools[CleEspaceProfond] = false
	tache2.Controler()
	if len(j2.envoyes) != 1 || j2.envoyes[0].profond {
		t.Fatalf("seul le champ de la planète attendu : %+v", j2.envoyes)
	}
}

func TestLaLunePartEnPremierSiElleAAssezDeVaisseaux(t *testing.T) {
	tache, _, j := nouveau()
	pl, lu := j.corps[0], j.corps[1]
	j.navires[lu] = Navires{Recycleurs: 5}
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 4}}}
	tache.Controler()
	if len(j.envoyes) != 1 || !j.envoyes[0].depart.Lune || j.envoyes[0].n != 4 {
		t.Fatalf("la lune devait envoyer 4 recycleurs : %+v", j.envoyes)
	}
	// Lune insuffisante, planète suffisante : la planète part.
	tache2, _, j2 := nouveau()
	j2.navires[lu] = Navires{Recycleurs: 2}
	j2.navires[pl] = Navires{Recycleurs: 9}
	j2.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 4}}}
	tache2.Controler()
	if len(j2.envoyes) != 1 || j2.envoyes[0].depart.Lune || j2.envoyes[0].n != 4 {
		t.Fatalf("la planète devait envoyer 4 recycleurs : %+v", j2.envoyes)
	}
	// Aucune des deux n'en a assez : la lune envoie ce qu'elle a.
	tache3, _, j3 := nouveau()
	j3.navires[lu] = Navires{Recycleurs: 2}
	j3.navires[pl] = Navires{Recycleurs: 3}
	j3.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 4}}}
	tache3.Controler()
	if len(j3.envoyes) != 1 || !j3.envoyes[0].depart.Lune || j3.envoyes[0].n != 2 {
		t.Fatalf("la lune devait envoyer ses 2 recycleurs : %+v", j3.envoyes)
	}
}

func TestSansVaisseauRienNeParTEtRienNEstConstruit(t *testing.T) {
	tache, _, j := nouveau()
	j.navires[j.corps[0]] = Navires{Eclaireurs: 9}
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 4}}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("pas de recycleur : rien ne devait partir : %+v", j.envoyes)
	}
}

func TestChampDejaEnRouteOuSansNombreRequisEstIgnore(t *testing.T) {
	tache, _, j := nouveau()
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 4}}, Profond: Champ{Metal: 90000, Requis: 0}}
	j.etat.Recoltes = []ogame.Coordinate{{Galaxy: 1, System: 100, Position: 8, Type: ogame.DebrisType}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("champ déjà visé / nombre inconnu : %+v", j.envoyes)
	}
}

func TestEmplacementsLibresEtOrdreDesPlusGros(t *testing.T) {
	tache, _, j := nouveau()
	pl2 := planete(3, 1, 100, 5)
	j.corps = append(j.corps, pl2)
	j.navires[pl2] = Navires{Recycleurs: 10}
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 1}, 5: {Metal: 9000, Requis: 2}}}
	j.etat = Etat{Utilises: 8, Total: 10} // 2 libres, 1 à laisser : une seule récolte
	tache.Controler()
	if len(j.envoyes) != 1 || j.envoyes[0].dest.Position != 5 {
		t.Fatalf("une seule récolte, la plus grosse (position 5) : %+v", j.envoyes)
	}
	tache2, _, j2 := nouveau()
	j2.etat = Etat{Utilises: 9, Total: 10}
	j2.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 1}}}
	tache2.Controler()
	if len(j2.envoyes) != 0 || len(j2.lectures) != 0 {
		t.Fatalf("aucun emplacement libre : rien ne doit partir ni être lu : %+v %v", j2.envoyes, j2.lectures)
	}
}

func TestRefusDuJeuArreteApresTroisEtRespecteLeDelai(t *testing.T) {
	tache, _, j := nouveau()
	for i := int64(1); i <= 5; i++ {
		c := planete(10+i, 1, 100, i)
		j.corps = append(j.corps, c)
		j.navires[c] = Navires{Recycleurs: 5}
	}
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{1: {Metal: 1000, Requis: 1}, 2: {Metal: 1000, Requis: 1}, 3: {Metal: 1000, Requis: 1}, 4: {Metal: 1000, Requis: 1}, 5: {Metal: 1000, Requis: 1}}}
	j.refus = true
	now := time.Now()
	tache.local = func() time.Time { return now }
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("tout est refusé : %+v", j.envoyes)
	}
	tache.mu.Lock()
	msg := tache.message
	tache.mu.Unlock()
	if want := "Trop de refus"; !strings.Contains(msg, want) {
		t.Fatalf("message %q sans %q", msg, want)
	}
	// Avant l'échéance, aucun nouveau passage.
	j.refus = false
	j.lectures = nil
	now = now.Add(10 * time.Minute)
	tache.Controler()
	if len(j.lectures) != 0 {
		t.Fatalf("passage avant l'intervalle minimum de 30 min : %v", j.lectures)
	}
	now = now.Add(2 * time.Hour)
	tache.Controler()
	if len(j.lectures) == 0 {
		t.Fatal("pas de nouveau passage après l'intervalle")
	}
}

func TestUnSystemeEstLuUneSeuleFoisMemeAvecPlusieursPlanetes(t *testing.T) {
	tache, _, j := nouveau()
	j.corps = append(j.corps, planete(3, 1, 100, 5), planete(4, 1, 101, 2))
	tache.Controler()
	if len(j.lectures) != 2 {
		t.Fatalf("deux systèmes à lire une fois chacun : %v", j.lectures)
	}
}

func TestErreurDeLectureNEnvoieRien(t *testing.T) {
	tache, _, j := nouveau()
	j.errEtat = errors.New("page illisible")
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 1}}}
	tache.Controler()
	if len(j.envoyes) != 0 {
		t.Fatalf("flottes illisibles : rien ne doit partir : %+v", j.envoyes)
	}
}

func TestClesDuCatalogue(t *testing.T) {
	r := reglage.New(t.TempDir())
	for _, s := range reglage.Catalogue() {
		if s.Cle != Section {
			continue
		}
		if !s.Disponible {
			t.Error("section non disponible")
		}
		have := map[string]bool{}
		for _, c := range s.Champs {
			have[c.Cle] = true
		}
		cles := []string{ClePropres, CleEspaceProfond, CleMinPropres, CleMinProfond, CleSlotsLibres, CleIntervalleMin, CleIntervalleMax}
		for _, k := range cles {
			if !have[k] {
				t.Errorf("clé %q absente du catalogue", k)
			}
		}
		if len(have) != len(cles) {
			t.Errorf("%d champs au catalogue, %d attendus", len(have), len(cles))
		}
		if r.Actif(Section) {
			t.Error("active par défaut")
		}
		if !r.Booleen(Section, ClePropres) || !r.Booleen(Section, CleEspaceProfond) || r.Entier(Section, CleMinPropres) != 300 || r.Entier(Section, CleMinProfond) != 50000 ||
			r.Entier(Section, CleSlotsLibres) != 1 || r.Entier(Section, CleIntervalleMin) != 30 || r.Entier(Section, CleIntervalleMax) != 60 {
			t.Errorf("valeurs par défaut inattendues : %+v", r.Valeurs()[Section])
		}
		if err := r.Enregistrer(reglage.Valeurs{Section: {"actif": true, "min_propres": float64(1000), "espace_profond": false}}); err != nil {
			t.Fatal(err)
		}
		if !r.Actif(Section) || r.Entier(Section, CleMinPropres) != 1000 || r.Booleen(Section, CleEspaceProfond) {
			t.Errorf("valeurs non conservées : %+v", r.Valeurs()[Section])
		}
		for _, mauvais := range []map[string]any{{"min_propres": float64(-1)}, {"slots_libres": float64(21)}, {"intervalle_max": float64(0)}} {
			if err := r.Enregistrer(reglage.Valeurs{Section: mauvais}); err == nil {
				t.Errorf("%v accepté", mauvais)
			}
		}
		return
	}
	t.Fatal("section absente du catalogue")
}

func TestSlotsRecolte(t *testing.T) {
	tache, p, j := nouveau()
	p.entiers[Section] = 1
	j.etat.SlotsOccupes = 1
	j.systemes[[2]int64{1, 100}] = Systeme{Champs: map[int64]Champ{8: {Metal: 1000, Requis: 1}}}
	tache.Controler()
	if len(j.envoyes) != 0 || len(j.lectures) != 0 {
		t.Fatal(j.envoyes)
	}
}
