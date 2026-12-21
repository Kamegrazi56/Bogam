package farm

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif   bool
	entiers map[string]int
	textes  map[string]string
	grands  bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }
func (p *param) Booleen(_, cle string) bool { return cle == CleGrandsCargos && p.grands }

type envoi struct {
	dest ogame.Coordinate
	n    int64
}

// jeuFaux : aucune requête réelle ; garde les envois demandés.
type jeuFaux struct {
	planetes   []Planete
	etat       Etat
	navires    Navires
	deut       int64
	capacite   int64
	inactifs   map[[2]int64][]Cible
	lectures   [][2]int64
	resumes    []RapportResume
	rapports   map[int64]Rapport
	supprimes  []int64
	refus      map[[3]int64]bool
	secs, fuel int64
	sondes     []envoi
	attaques   []envoi
	errGalaxie error
}

func (j *jeuFaux) Planetes() ([]Planete, error)      { return j.planetes, nil }
func (j *jeuFaux) Etat() (Etat, error)               { return j.etat, nil }
func (j *jeuFaux) Navires(Planete) (Navires, error)  { return j.navires, nil }
func (j *jeuFaux) Deuterium(Planete) (int64, error)  { return j.deut, nil }
func (j *jeuFaux) Univers() (int64, int64)           { return 4, 499 }
func (j *jeuFaux) Resumes() ([]RapportResume, error) { return j.resumes, nil }
func (j *jeuFaux) Capacite(bool) (int64, error)      { return j.capacite, nil }
func (j *jeuFaux) Supprimer(id int64) error          { j.supprimes = append(j.supprimes, id); return nil }
func (j *jeuFaux) Rapport(id int64) (Rapport, error) { return j.rapports[id], nil }
func (j *jeuFaux) Inactifs(g, s int64) ([]Cible, error) {
	j.lectures = append(j.lectures, [2]int64{g, s})
	if j.errGalaxie != nil {
		return nil, j.errGalaxie
	}
	return j.inactifs[[2]int64{g, s}], nil
}
func (j *jeuFaux) Vol(_, _ ogame.Coordinate, _ bool, _ int64, _ ogame.Speed) (int64, int64) {
	return j.secs, j.fuel
}
func (j *jeuFaux) Espionner(_ Planete, dest ogame.Coordinate, n int64) error {
	if j.refus[cle(dest)] {
		return errors.New("refusé")
	}
	j.sondes = append(j.sondes, envoi{dest, n})
	return nil
}
func (j *jeuFaux) Attaquer(_ Planete, dest ogame.Coordinate, _ bool, n int64, _ ogame.Speed) error {
	if j.refus[cle(dest)] {
		return errors.New("refusé")
	}
	j.attaques = append(j.attaques, envoi{dest, n})
	return nil
}

func co(g, s, p int64) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}
}

var debut = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// nouveau : tâche allumée, départ 1:100:8, portée 1:100-101, 10 sondes, butin minimum 1000,
// 100 emplacements dont 1 libre ; la planète de départ a 50 sondes et 200 cargos de capacité 1000.
func nouveau() (*Tache, *param, *jeuFaux, *time.Time) {
	p := &param{actif: true, grands: true,
		entiers: map[string]int{CleSondes: 10, CleCiblesParPassage: 30, CleGarderRapport: 180, CleRessourcesMin: 1000, CleRangMax: 500,
			CleDureeVolMax: 120, CleVitesse: 100, CleCargosMin: 25, CleSurplus: 10, CleMaxSlots: 18, CleSlotsLibres: 1,
			CleIntervalleMin: 30, CleIntervalleMax: 60},
		textes: map[string]string{CleOrigine: "1:100:8", ClePortee: "1:100-101"}}
	j := &jeuFaux{
		planetes: []Planete{{ID: 1, Coord: co(1, 100, 8)}},
		etat:     Etat{Utilises: 0, Total: 10},
		navires:  Navires{Sondes: 50, GrandsCargos: 200}, deut: 100000, capacite: 1000, secs: 1800, fuel: 500,
		inactifs: map[[2]int64][]Cible{}, rapports: map[int64]Rapport{}, refus: map[[3]int64]bool{},
	}
	now := debut
	t := New(p, func() Jeu { return j }, nil)
	t.local = func() time.Time { return now }
	t.pause = func(time.Duration) {}
	return t, p, j, &now
}

func TestEteinteOuSansReglagesNEnvoieRien(t *testing.T) {
	tache, p, j, _ := nouveau()
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3)}}
	p.actif = false
	tache.Controler()
	p.actif = true
	p.textes[CleOrigine] = ""
	tache.Controler()
	p.textes[CleOrigine] = "1:100:8"
	p.textes[ClePortee] = ""
	tache.Controler()
	p.textes[ClePortee] = "n'importe quoi"
	tache.Controler()
	p.textes[ClePortee] = "1:100"
	p.textes[CleExclure] = "pas bon"
	tache.Controler()
	p.textes[CleExclure] = ""
	p.textes[CleOrigine] = "pas bon"
	tache.Controler()
	if len(j.sondes) != 0 || len(j.attaques) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : sondes %v attaques %v lectures %v", j.sondes, j.attaques, j.lectures)
	}
}

func TestSommeilEtJeuDeconnecteNEnvoientRien(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3)}}
	tache.dort = func() bool { return true }
	tache.Controler()
	tache.dort = func() bool { return false }
	tache.jeu = func() Jeu { return nil }
	tache.Controler()
	if len(j.sondes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("envoi pendant le sommeil ou sans jeu : %v", j.sondes)
	}
}

func TestLaPlaneteDeDepartDoitEtreAuJoueur(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.textes[CleOrigine] = "1:100:9"
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3)}}
	tache.Controler()
	if len(j.sondes) != 0 || len(j.lectures) != 0 {
		t.Fatalf("rien ne devait partir : %v", j.sondes)
	}
}

func TestEspionneLesInactifsEnRespectantLesFiltres(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.textes[CleExclure] = "1:101, 1:100:5"
	p.entiers[CleRangMax] = 100
	j.inactifs[[2]int64{1, 100}] = []Cible{
		{Coord: co(1, 100, 3), Rang: 50},
		{Coord: co(1, 100, 5), Rang: 10},  // planète exclue
		{Coord: co(1, 100, 6), Rang: 101}, // rang trop mauvais
		{Coord: co(1, 100, 7), Rang: 0},   // rang inconnu : accepté
	}
	j.inactifs[[2]int64{1, 101}] = []Cible{{Coord: co(1, 101, 2), Rang: 1}} // système exclu
	tache.Controler()
	if len(j.sondes) != 2 || j.sondes[0] != (envoi{co(1, 100, 3), 10}) || j.sondes[1] != (envoi{co(1, 100, 7), 10}) {
		t.Fatalf("sondes inattendues : %v", j.sondes)
	}
	for _, l := range j.lectures {
		if l == [2]int64{1, 101} {
			t.Error("le système exclu ne doit pas être lu")
		}
	}
	if len(j.attaques) != 0 {
		t.Errorf("aucune attaque sans rapport : %v", j.attaques)
	}
}

func TestEmplacementsLibresEtPlafondLimitentLesSondes(t *testing.T) {
	tache, p, j, _ := nouveau()
	for i := int64(1); i <= 5; i++ {
		j.inactifs[[2]int64{1, 100}] = append(j.inactifs[[2]int64{1, 100}], Cible{Coord: co(1, 100, i)})
	}
	j.etat = Etat{Utilises: 6, Total: 10} // 4 libres, 1 à laisser libre : 3 sondes possibles
	tache.Controler()
	if len(j.sondes) != 3 {
		t.Fatalf("%d envois, 3 attendus : %v", len(j.sondes), j.sondes)
	}
	// Plafond de cibles par passage.
	tache2, p2, j2, _ := nouveau()
	p2.entiers[CleCiblesParPassage] = 2
	j2.inactifs = j.inactifs
	tache2.Controler()
	if len(j2.sondes) != 2 {
		t.Fatalf("%d envois, 2 attendus", len(j2.sondes))
	}
	_ = p
}

func TestPasAssezDeSondesNeFaitRienPartir(t *testing.T) {
	tache, _, j, _ := nouveau()
	j.navires.Sondes = 9
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3)}}
	tache.Controler()
	if len(j.sondes) != 0 {
		t.Fatalf("envoi sans assez de sondes : %v", j.sondes)
	}
}

func TestLesRefusDuJeuArretentLePassage(t *testing.T) {
	tache, _, j, _ := nouveau()
	for i := int64(1); i <= 8; i++ {
		j.inactifs[[2]int64{1, 100}] = append(j.inactifs[[2]int64{1, 100}], Cible{Coord: co(1, 100, i)})
		j.refus[[3]int64{1, 100, i}] = i <= 4
	}
	tache.Controler()
	// 3 refus (positions 1 à 3) puis arrêt : la position 4 refusée n'est pas essayée, aucune sonde ne part.
	if len(j.sondes) != 0 {
		t.Fatalf("sondes envoyées malgré les refus : %v", j.sondes)
	}
}

// avance l'horloge et refait un passage.
func suivant(tache *Tache, now *time.Time, d time.Duration) {
	*now = now.Add(d)
	tache.Controler()
}

func rapportOK(id int64, date time.Time, metal int64) Rapport {
	return Rapport{ID: id, Date: date, Butin: ogame.Resources{Metal: metal}, InfoFlotte: true, InfoDefense: true, SansDefense: true, Inactif: true}
}

// premierPassage : une cible 1:100:3 est espionnée ; les sondes sont ensuite arrivées (plus en vol).
func premierPassage(t *testing.T) (*Tache, *param, *jeuFaux, *time.Time) {
	tache, p, j, now := nouveau()
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3), Rang: 5}}
	tache.Controler()
	if len(j.sondes) != 1 {
		t.Fatalf("une sonde attendue : %v", j.sondes)
	}
	return tache, p, j, now
}

func TestAttaqueUneCibleSansDefense(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}, {ID: 3, Coord: co(1, 100, 3)}}
	j.rapports[7] = rapportOK(7, debut.Add(3*time.Minute), 10500)
	j.rapports[3] = rapportOK(3, debut.Add(-time.Hour), 99999)
	suivant(tache, now, 5*time.Minute)
	if len(j.attaques) != 1 || j.attaques[0].dest != co(1, 100, 3) {
		t.Fatalf("attaque attendue : %v", j.attaques)
	}
	// 10500 / 1000 = 11 cargos, plus 10 % (2 en arrondi par excès) = 13.
	if j.attaques[0].n != 13 {
		t.Errorf("%d cargos, 13 attendus", j.attaques[0].n)
	}
	if len(j.supprimes) != 1 || j.supprimes[0] != 7 {
		t.Errorf("seul le rapport lu doit être supprimé : %v", j.supprimes)
	}
}

func TestAttaqueLesPlusRichesDAbord(t *testing.T) {
	tache, _, j, now := nouveau()
	j.inactifs[[2]int64{1, 100}] = []Cible{{Coord: co(1, 100, 3)}, {Coord: co(1, 100, 4)}}
	tache.Controler()
	j.resumes = []RapportResume{{ID: 1, Coord: co(1, 100, 3)}, {ID: 2, Coord: co(1, 100, 4)}}
	j.rapports[1] = rapportOK(1, debut.Add(3*time.Minute), 5000)
	j.rapports[2] = rapportOK(2, debut.Add(3*time.Minute), 9000)
	suivant(tache, now, 5*time.Minute)
	if len(j.attaques) != 2 || j.attaques[0].dest != co(1, 100, 4) || j.attaques[1].dest != co(1, 100, 3) {
		t.Fatalf("ordre inattendu : %v", j.attaques)
	}
}

func TestPasDAttaqueSiRapportNEstPasBon(t *testing.T) {
	cas := map[string]func(r *Rapport){
		"butin trop faible":  func(r *Rapport) { r.Butin.Metal = 1000 },
		"défenses présentes": func(r *Rapport) { r.SansDefense = false },
		"plus inactif":       func(r *Rapport) { r.Inactif = false },
		"rapport incomplet":  func(r *Rapport) { r.InfoDefense = false },
		"rapport trop vieux": func(r *Rapport) { r.Date = debut.Add(-5 * time.Hour) },
	}
	for nom, modif := range cas {
		t.Run(nom, func(t *testing.T) {
			tache, _, j, now := premierPassage(t)
			r := rapportOK(7, debut.Add(3*time.Minute), 10500)
			modif(&r)
			j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}}
			j.rapports[7] = r
			suivant(tache, now, 5*time.Minute)
			if len(j.attaques) != 0 {
				t.Fatalf("attaque malgré « %s » : %v", nom, j.attaques)
			}
		})
	}
}

func TestRapportIncompletRefaitAvecPlusDeSondes(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	r := rapportOK(7, debut.Add(3*time.Minute), 10500)
	r.InfoFlotte = false
	j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}}
	j.rapports[7] = r
	suivant(tache, now, 5*time.Minute)
	// Le passage suivant (même système relu) renvoie 30 sondes (3 fois 10).
	if len(j.sondes) != 2 || j.sondes[1] != (envoi{co(1, 100, 3), 30}) {
		t.Fatalf("sondes inattendues : %v", j.sondes)
	}
}

func TestCibleDejaConnueNEstPasReespionnee(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	j.etat.Espions = []Vol{{Dest: co(1, 100, 3), Arrivee: 10 * time.Minute}}
	suivant(tache, now, time.Hour)
	if len(j.sondes) != 1 {
		t.Fatalf("la cible déjà espionnée ne doit pas l'être de nouveau : %v", j.sondes)
	}
}

func TestLimitesDAttaque(t *testing.T) {
	cas := map[string]func(p *param, j *jeuFaux){
		"vol trop long":          func(p *param, j *jeuFaux) { j.secs = 3 * 3600 },
		"pas assez de cargos":    func(p *param, j *jeuFaux) { j.navires.GrandsCargos = 24; j.capacite = 100 },
		"cargos à garder":        func(p *param, j *jeuFaux) { p.entiers[CleCargosGarder] = 190 },
		"pas assez de deutérium": func(p *param, j *jeuFaux) { j.deut = 100 },
		"attaques au maximum": func(p *param, j *jeuFaux) {
			p.entiers[CleMaxSlots] = 1
			j.etat.Attaques = []Vol{{Dest: co(2, 2, 2), Retour: true}}
		},
		"emplacements pris":     func(p *param, j *jeuFaux) { j.etat.Utilises = 9 },
		"attaque déjà en route": func(p *param, j *jeuFaux) { j.etat.Attaques = []Vol{{Dest: co(1, 100, 3)}} },
		"cible refusée":         func(p *param, j *jeuFaux) { j.refus[[3]int64{1, 100, 3}] = true },
	}
	for nom, modif := range cas {
		t.Run(nom, func(t *testing.T) {
			tache, p, j, now := premierPassage(t)
			j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}}
			j.rapports[7] = rapportOK(7, debut.Add(3*time.Minute), 10500)
			modif(p, j)
			suivant(tache, now, 5*time.Minute)
			if len(j.attaques) != 0 {
				t.Fatalf("attaque malgré « %s » : %v", nom, j.attaques)
			}
		})
	}
}

func TestEnvoiPartielSiAssezDeCargosMinimum(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	j.navires.GrandsCargos = 30 // il en faut 13 : peu importe ici ; on met le butin à 100000 (110 cargos)
	j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}}
	j.rapports[7] = rapportOK(7, debut.Add(3*time.Minute), 100000)
	suivant(tache, now, 5*time.Minute)
	if len(j.attaques) != 1 || j.attaques[0].n != 30 {
		t.Fatalf("les 30 cargos disponibles devaient partir : %v", j.attaques)
	}
}

func TestLaCibleAttaqueeNEstPasReattaqueeAuMemePassage(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	j.resumes = []RapportResume{{ID: 7, Coord: co(1, 100, 3)}}
	j.rapports[7] = rapportOK(7, debut.Add(3*time.Minute), 10500)
	suivant(tache, now, 5*time.Minute)
	j.etat.Attaques = []Vol{{Dest: co(1, 100, 3)}}
	j.resumes = nil
	suivant(tache, now, time.Hour)
	if len(j.attaques) != 1 {
		t.Fatalf("une seule attaque attendue : %v", j.attaques)
	}
}

func TestRapportAbsentEstOublieApresLeDelai(t *testing.T) {
	tache, _, j, now := premierPassage(t)
	suivant(tache, now, 5*time.Minute) // sondes arrivées, pas de rapport
	if len(tache.cibles) != 1 {
		t.Fatalf("la cible doit encore être attendue : %d", len(tache.cibles))
	}
	suivant(tache, now, time.Hour)
	if len(j.attaques) != 0 {
		t.Fatalf("attaque sans rapport : %v", j.attaques)
	}
	// Oubliée puis espionnée de nouveau au même passage.
	if len(j.sondes) != 2 {
		t.Fatalf("la cible devait être espionnée de nouveau : %v", j.sondes)
	}
}

func TestSystemesDeLaPortee(t *testing.T) {
	l := systemes([]Plage{{1, 5, 7}, {2, 6, 6}, {1, 6, 8}, {9, 1, 2}, {1, 498, 600}}, 4, 499)
	want := [][2]int64{{1, 5}, {1, 6}, {1, 7}, {2, 6}, {1, 8}, {1, 498}, {1, 499}}
	if len(l) != len(want) {
		t.Fatalf("%v", l)
	}
	for i := range want {
		if l[i] != want[i] {
			t.Fatalf("%v", l)
		}
	}
}

func TestSlotsEspionnage(t *testing.T) {
	tache, p, j, _ := nouveau()
	p.entiers["espionnage"] = 2
	j.etat = Etat{Total: 10, Utilises: 1, SlotsOccupes: 1}
	for i := int64(1); i <= 5; i++ {
		j.inactifs[[2]int64{1, 100}] = append(j.inactifs[[2]int64{1, 100}], Cible{Coord: co(1, 100, i)})
	}
	tache.Controler()
	if len(j.sondes) != 1 {
		t.Fatal(j.sondes)
	}
}
