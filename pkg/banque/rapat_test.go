package banque

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	coordination "github.com/alaingilbert/ogame/pkg/transport"
)

// --- calculs ---------------------------------------------------------------------------------------

func TestSeuilsDepasse(t *testing.T) {
	s := Seuils{Metal: 100, Deuterium: 50}
	if s.Depasse(ogame.Resources{Metal: 100, Crystal: 9999, Deuterium: 50}) {
		t.Error("égal au seuil ne dépasse pas ; un cristal sans seuil ne déclenche rien")
	}
	if !s.Depasse(ogame.Resources{Metal: 101}) || !s.Depasse(ogame.Resources{Deuterium: 51}) {
		t.Error("une seule ressource au-dessus suffit")
	}
}

func dureeFixe(d time.Duration) func(ogame.Speed) time.Duration {
	return func(v ogame.Speed) time.Duration { return d * time.Duration(11-int(v)) / 1 } // 100 % = d, 10 % = 10 d
}

func TestVitesseEtape1(t *testing.T) {
	marge, avance := 30*time.Second, 30*time.Minute
	duree := dureeFixe(2 * time.Minute) // 100 % = 2 min, 90 % = 4 min, 80 % = 6 min (jamais moins de 80 %)
	// 60 min avant : même à 80 % (6 min) l'avance serait de 54 min : trop tôt. Attente = 54 - 30 = 24 min.
	if _, _, w, r := VitesseEtape1(60*time.Minute, duree, marge, avance); r != CalageTropTot || w != 24*time.Minute {
		t.Errorf("trop tôt attendu avec 24 min d'attente, obtenu %d (attente %v)", r, w)
	}
	// 35 min avant : à 80 % (6 min) -> 29 min d'avance : c'est bon, et jamais une vitesse plus lente.
	v, a, _, r := VitesseEtape1(35*time.Minute, duree, marge, avance)
	if r != CalageOK || v != ogame.EightyPercent || a != 29*time.Minute {
		t.Errorf("vitesse %v, avance %v, raison %d", v, a, r)
	}
	// 25 min avant : 80 % (6 min) -> 19 min ; 90 % (4 min) -> 21 min ; 100 % -> 23 min : le plus petit écart gagne (80 %).
	v, a, _, r = VitesseEtape1(25*time.Minute, duree, marge, avance)
	if r != CalageOK || v != ogame.EightyPercent || a != 19*time.Minute {
		t.Errorf("vitesse %v, avance %v, raison %d", v, a, r)
	}
	// Même à 100 % (2 min), il ne reste que 2 min 10 : l'avance est de 10 s < 30 s -> trop tard.
	if _, _, _, r := VitesseEtape1(2*time.Minute+10*time.Second, duree, marge, avance); r != CalageTropTard {
		t.Errorf("trop tard attendu, obtenu %d", r)
	}
	// Jamais en dessous de 80 % : à 7 min restantes, 70 % (8 min) arriverait trop tard de toute façon ; mais
	// à 6 min 40 s, 80 % (6 min) arrive 40 s avant : on prend 80 %, pas une vitesse plus lente.
	v, _, _, r = VitesseEtape1(6*time.Minute+40*time.Second, duree, marge, avance)
	if r != CalageOK || v != ogame.EightyPercent {
		t.Errorf("vitesse %v, raison %d", v, r)
	}
}

func TestPlanCargosPrioriteDeuteriumCristalMetal(t *testing.T) {
	const cap = 1000
	fuel := func(n int64) int64 { return 100 }
	// 5 cargos disponibles (5000), 8000 de ressources : tout ne tient pas. Carburant 100 pris sur le deutérium.
	res := ogame.Resources{Metal: 4000, Crystal: 2500, Deuterium: 1500}
	n, ch, ok, raison := PlanCargos(res, 5, cap, fuel)
	if !ok {
		t.Fatal(raison)
	}
	if n != 5 {
		t.Errorf("cargos : %d", n)
	}
	// place = 5*1000 - 100 = 4900 ; deut = 1400 ; cristal = 2500 ; métal = 1000.
	if ch.Deuterium != 1400 || ch.Crystal != 2500 || ch.Metal != 1000 {
		t.Errorf("charge : %v", ch)
	}
	// Le deutérium passe avant le cristal, qui passe avant le métal.
	res = ogame.Resources{Metal: 9000, Crystal: 9000, Deuterium: 900}
	_, ch, _, _ = PlanCargos(res, 2, cap, fuel)
	if ch.Deuterium != 800 || ch.Crystal != 1100 || ch.Metal != 0 {
		t.Errorf("priorité : %v", ch)
	}
	// Tout tient : pas plus de cargos que nécessaire.
	n, ch, ok, _ = PlanCargos(ogame.Resources{Metal: 1500, Deuterium: 500}, 50, cap, fuel)
	if !ok || n != 2 || ch.Metal != 1500 || ch.Deuterium != 400 {
		t.Errorf("tout tient : %d %v %v", n, ch, ok)
	}
	if _, _, ok, _ := PlanCargos(ogame.Resources{Metal: 1500, Deuterium: 50}, 5, cap, fuel); ok {
		t.Error("pas assez de deutérium pour le vol")
	}
	if _, _, ok, _ := PlanCargos(res, 0, cap, fuel); ok {
		t.Error("aucun cargo")
	}
	// Le jeu ne propose Transporter qu'à partir de 2 grands transporteurs : 2 au minimum, même pour peu de ressources.
	n, ch, ok, _ = PlanCargos(ogame.Resources{Metal: 300, Deuterium: 1500}, 10, cap, fuel)
	if !ok || n != MinCargos || ch.Metal != 300 || ch.Deuterium != 1400 {
		t.Errorf("minimum de cargos : %d %v %v", n, ch, ok)
	}
	if _, _, ok, raison := PlanCargos(ogame.Resources{Metal: 300, Deuterium: 1500}, 1, cap, fuel); ok || !strings.Contains(raison, "au moins 2") {
		t.Errorf("un seul cargo sur place : ok=%v raison=%q", ok, raison)
	}
}

func TestResteAEnvoyer(t *testing.T) {
	if ResteAEnvoyer(ogame.Resources{Metal: 999_999, Crystal: 10, Deuterium: 0}, 1_000_000) {
		t.Error("moins d'un million de chaque : on s'arrête")
	}
	if !ResteAEnvoyer(ogame.Resources{Metal: 10, Crystal: 1_000_000}, 1_000_000) {
		t.Error("une ressource au niveau du seuil : on continue")
	}
}

// --- tâche : faux jeu -------------------------------------------------------------------------------

type transport struct {
	de      Planete
	vers    ogame.Coordinate
	n       int64
	charge  ogame.Resources
	vitesse ogame.Speed
}

type jeuRapatFaux struct {
	planetes   []Planete
	etat       Etat
	stocks     map[ogame.CelestialID]Stock
	duree      func(de, vers ogame.Coordinate, v ogame.Speed) time.Duration
	carburant  int64
	refuser    bool
	transports []transport
	lectures   int
	etats      int
}

func (j *jeuRapatFaux) Planetes() ([]Planete, error) { return j.planetes, nil }
func (j *jeuRapatFaux) Etat() (Etat, error)          { j.etats++; return j.etat, nil }
func (j *jeuRapatFaux) Stock(p Planete) (Stock, error) {
	j.lectures++
	return j.stocks[p.ID], nil
}
func (j *jeuRapatFaux) Duree(de, vers ogame.Coordinate, v ogame.Speed) time.Duration {
	return j.duree(de, vers, v)
}
func (j *jeuRapatFaux) DureeExacte(de, vers ogame.Coordinate, v ogame.Speed) time.Duration {
	return j.duree(de, vers, v)
}
func (j *jeuRapatFaux) Carburant(_, _ ogame.Coordinate, _ int64, _ ogame.Speed) int64 {
	return j.carburant
}
func (j *jeuRapatFaux) Transporter(p Planete, vers ogame.Coordinate, n int64, charge ogame.Resources, v ogame.Speed) error {
	if j.refuser {
		return errors.New("refusé")
	}
	j.transports = append(j.transports, transport{p, vers, n, charge, v})
	return nil
}

func planete(id int, s int64) Planete {
	c := lune(3, s, 8)
	c.Type = ogame.PlanetType
	return Planete{ID: ogame.CelestialID(id), Coord: c}
}

const capaciteCargo = 1_000_000

// nouveauRapat : trois planètes (3:100, 3:200, 3:300) et leurs lunes ; la banque arrive sur la lune 3:300
// dans 1 h ; la planète 3:200 a des seuils et beaucoup de ressources. Les vols entre planètes durent
// de 2 min (100 %) à 20 min (10 %, jamais utilisé : le rapatriement vole à 80 % au minimum) ; planète <-> lune du même emplacement : 1 minute à 100 %, jamais plus.
func nouveauRapat() (*Rapatriement, *param, *jeuRapatFaux) {
	p := &param{actif: true,
		entiers: map[string]int{CleRapatSeuilMetal: 5_000_000, CleRapatFenetre: 5, CleRapatMarge: 30, CleRapatAvanceMax: 30, CleRapatMargePose: 20, CleRapatLaisser: 1_000_000, CleRapatSlots: 1},
		textes: map[string]string{
			CleLunes: "3:100:8 lune ; 3:200:8 lune ; 3:300:8 lune",
		},
		booleens: map[string]bool{CleRapatActif: true, CleSommeil: true}}
	j := &jeuRapatFaux{
		planetes: []Planete{planete(1, 100), planete(2, 200), planete(3, 300)},
		etat: Etat{Utilises: 2, Total: 10,
			Vols: []Vol{{Origine: lune(3, 100, 8), Destination: lune(3, 300, 8), Dans: time.Hour}}},
		stocks: map[ogame.CelestialID]Stock{
			2: {Cargos: 100, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 20_000_000, Crystal: 3_000_000, Deuterium: 2_000_000}},
			3: {Cargos: 50, Capacite: capaciteCargo},
		},
		carburant: 1000,
		duree: func(de, vers ogame.Coordinate, v ogame.Speed) time.Duration {
			if MemeLune(de, vers) {
				return time.Minute * time.Duration(1+(10-int(v))/10)
			}
			return 2 * time.Minute * time.Duration(11-int(v))
		},
	}
	t := NewRapatriement(p, func() JeuRapat { return j }, nil, nil)
	t.tirer = func(int) int { return 0 }
	t.local = func() time.Time { return lundi10h }
	t.pause = nil
	return t, p, j
}

func avancerRapat(t *Rapatriement, j *jeuRapatFaux, d time.Duration) {
	h := t.local().Add(d)
	t.local = func() time.Time { return h }
	// la banque se rapproche : on recalcule le temps restant
	for i := range j.etat.Vols {
		j.etat.Vols[i].Dans -= d
	}
}

func TestRapatEteintNeFaitRien(t *testing.T) {
	for nom, regler := range map[string]func(*param){
		"banque éteinte":      func(p *param) { p.actif = false },
		"rapatriement éteint": func(p *param) { p.booleens[CleRapatActif] = false },
		"aucune lune":         func(p *param) { p.textes[CleLunes] = "" },
		"aucun seuil":         func(p *param) { p.entiers[CleRapatSeuilMetal] = 0 },
	} {
		tache, p, j := nouveauRapat()
		regler(p)
		tache.Controler()
		if j.etats != 0 || j.lectures != 0 || len(j.transports) != 0 {
			t.Errorf("%s : la tâche a agi", nom)
		}
	}
}

func TestRapatSansBanqueEnVolNeFaitRien(t *testing.T) {
	tache, _, j := nouveauRapat()
	j.etat.Vols = nil
	tache.Controler()
	if j.lectures != 0 || len(j.transports) != 0 {
		t.Fatal("rien ne doit partir sans banque en vol")
	}
	if !strings.Contains(tache.message, "Aucune banque en vol") {
		t.Errorf("message : %q", tache.message)
	}
}

func TestRapatPendantLeSommeilSelonLeReglage(t *testing.T) {
	tache, p, j := nouveauRapat()
	tache.dort = func() bool { return true }
	p.booleens[CleSommeil] = false
	tache.Controler()
	if j.etats != 0 {
		t.Fatal("le robot dort et la banque n'agit pas la nuit : rien à faire")
	}
	p.booleens[CleSommeil] = true
	tache.Controler()
	if j.etats == 0 {
		t.Fatal("la banque agit la nuit : le rapatriement aussi")
	}
}

// Étape 1 : la planète au-dessus de son seuil envoie tout vers la planète liée à la lune d'arrivée, à la
// vitesse qui arrive au plus près du début du transfert, mais avant.
func TestRapatEtape1EnvoieVersLaPlaneteLiee(t *testing.T) {
	tache, _, j := nouveauRapat()
	// Pose dans 1 h, transfert dès pose-5 min = dans 55 min. Vol de 3:200 vers 3:300 : 6 min à 80 % (la vitesse la plus basse permise).
	// 55 min - 6 min = 49 min d'avance > 30 min : trop tôt, même à 80 %. Il faut attendre (jamais ralentir).
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatal("trop tôt : rien ne doit partir")
	}
	if j.lectures != 0 {
		t.Error("la planète n'est pas lue avant que sa fenêtre soit ouverte")
	}
	if !tache.prochaine.After(tache.local()) || !strings.Contains(tache.message, "en attente du bon moment") {
		t.Errorf("l'attente doit être mémorisée (prochain regard %v, message %q)", tache.prochaine, tache.message)
	}
	// 20 min plus tard : 35 min restent, 80 % (6 min) -> avance 29 min : c'est bon.
	avancerRapat(tache, j, 20*time.Minute)
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un envoi attendu, obtenu %d (%s)", len(j.transports), tache.message)
	}
	e := j.transports[0]
	if e.de.ID != 2 || !MemeLune(e.vers, lune(3, 300, 8)) || e.vers.Type != ogame.PlanetType {
		t.Errorf("envoi de %v vers %v", e.de, e.vers)
	}
	if e.vitesse != ogame.EightyPercent {
		t.Errorf("vitesse : %v (jamais moins de 80 %%)", e.vitesse)
	}
	// 25 000 000 de ressources ne tiennent pas dans 100 cargos de 1 000 000 : le deutérium passe d'abord, puis le cristal.
	if e.n != 25 || e.charge.Deuterium != 2_000_000-1000 || e.charge.Crystal != 3_000_000 || e.charge.Metal != 20_000_000 {
		t.Errorf("envoi : %d cargos, %v", e.n, e.charge)
	}
	// Un seul envoi par banque : un nouveau passage ne renvoie rien.
	avancerRapat(tache, j, time.Minute)
	j.etat.TransportsPlanete = []Vol{{Origine: lune(3, 200, 8), Destination: planete(3, 300).Coord, Dans: 18 * time.Minute}}
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un seul envoi par banque, obtenu %d", len(j.transports))
	}
}

func TestRapatEtape1SousLeSeuilNeFaitRien(t *testing.T) {
	tache, _, j := nouveauRapat()
	j.stocks[2] = Stock{Cargos: 100, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 5_000_000, Crystal: 99_000_000}}
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatal("au seuil (et le cristal n'a pas de seuil) : rien ne part")
	}
	if j.lectures != 2 {
		t.Errorf("les deux autres planètes sont lues une fois chacune : %d", j.lectures)
	}
	// Une planète regardée sous son seuil n'est pas relue pour la même banque.
	avancerRapat(tache, j, time.Minute)
	tache.prochaine = time.Time{}
	tache.Controler()
	if j.lectures != 2 {
		t.Errorf("planète relue pour la même banque : %d lectures", j.lectures)
	}
}

func TestRapatEtape1TropTardAttendLaBanqueSuivante(t *testing.T) {
	tache, _, j := nouveauRapat()
	avancerRapat(tache, j, 53*time.Minute) // transfert dans 2 min : même à 100 % (2 min), il n'y a pas 30 s de marge
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatal("trop tard : rien ne part")
	}
	if !strings.Contains(tache.message, "trop tard") {
		t.Errorf("message : %q", tache.message)
	}
}

func TestRapatSansEmplacementLibre(t *testing.T) {
	tache, _, j := nouveauRapat()
	j.etat.Utilises = 9 // 10 au total, 1 à laisser libre
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 || !strings.Contains(tache.message, "sans emplacement") {
		t.Fatalf("aucun envoi sans emplacement : %d %q", len(j.transports), tache.message)
	}
}

func TestRapatRefusDuJeu(t *testing.T) {
	tache, _, j := nouveauRapat()
	j.refuser = true
	avancerRapat(tache, j, 10*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 || tache.cycle.etape1[Pos3{3, 200, 8}] {
		t.Fatal("un envoi refusé n'est pas compté")
	}
}

func TestRapatLesLunesNEnvoientJamais(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 1
	// La planète 3:100 est celle d'une lune du trajet : on ne regarde que des planètes.
	j.planetes = []Planete{planete(1, 100), planete(3, 300)}
	j.stocks[1] = Stock{Cargos: 10, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 9_000_000, Deuterium: 10_000}}
	avancerRapat(tache, j, 10*time.Minute)
	tache.Controler()
	for _, e := range j.transports {
		if e.de.Coord.Type == ogame.MoonType {
			t.Fatal("une lune a envoyé des ressources")
		}
	}
}

// Étape 2 : à partir de pose - fenêtre, la planète liée envoie ses ressources vers la lune, autant
// d'allers-retours que nécessaire, jusqu'à moins de 1 M de chaque ressource. Ici la planète liée a elle-même
// un seuil qu'elle dépasse (aucun envoi de l'étape 1).
func TestRapatEtape2AllersRetoursJusquAMoinsDUnMillion(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 2_000_000
	p.entiers[CleRapatFenetre] = 40
	j.stocks[3] = Stock{Cargos: 2, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 2_900_000, Crystal: 500_000, Deuterium: 200_000}}
	// Pose dans 35 min : le transfert (40 min avant la pose) a commencé.
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un aller attendu, obtenu %d (%s)", len(j.transports), tache.message)
	}
	e := j.transports[0]
	if e.de.ID != 3 || !MemeLune(e.vers, lune(3, 300, 8)) || e.vers.Type != ogame.MoonType || e.vitesse != ogame.HundredPercent {
		t.Errorf("aller : %+v", e)
	}
	// 2 cargos = 2 M de place - 1000 de carburant : deutérium 199 000, cristal 500 000, métal 1 300 000 (le reste de la soute).
	if e.charge.Deuterium != 199_000 || e.charge.Crystal != 500_000 || e.charge.Metal != 1_300_000 {
		t.Errorf("charge : %v", e.charge)
	}
	// Les cargos ne sont pas de retour (aller 1 min, retour 2 min en tout) : pas de nouvel aller.
	j.stocks[3] = Stock{Cargos: 0, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 2_600_000, Deuterium: 5_000}}
	avancerRapat(tache, j, 30*time.Second)
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("les cargos ne sont pas revenus : %d envois", len(j.transports))
	}
	// De retour : second aller avec ce qui reste (plus d'un million de métal).
	avancerRapat(tache, j, 3*time.Minute)
	j.stocks[3] = Stock{Cargos: 2, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 2_600_000, Deuterium: 5_000}}
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 2 {
		t.Fatalf("second aller attendu : %d (%s)", len(j.transports), tache.message)
	}
	// Il reste moins d'un million de chaque ressource : on s'arrête.
	avancerRapat(tache, j, 3*time.Minute)
	j.stocks[3] = Stock{Cargos: 2, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 999_000, Crystal: 400_000, Deuterium: 5_000}}
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 2 || !tache.cycle.fini {
		t.Fatalf("moins d'un million de chaque : arrêt attendu (%d envois, fini=%v, %q)", len(j.transports), tache.cycle.fini, tache.message)
	}
}

// La planète liée sous son propre seuil, et rien venu d'ailleurs : elle n'envoie rien vers la lune.
func TestRapatEtape2PlaneteLieeSousSonSeuil(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 5_000_000
	p.entiers[CleRapatFenetre] = 40
	j.stocks[3] = Stock{Cargos: 1, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 2_900_000, Deuterium: 200_000}}
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatalf("la planète liée n'est pas au-dessus de son seuil : %d envois", len(j.transports))
	}
}

// Le dernier aller n'est lancé que s'il arrive avant la pose de la banque.
func TestRapatEtape2PasUnAllerQuiArriveApresLaPose(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 1
	j.stocks[3] = Stock{Cargos: 5, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 4_000_000, Deuterium: 5_000}}
	avancerRapat(tache, j, 59*time.Minute+50*time.Second) // pose dans 10 s : l'aller (1 min) n'arrive pas avant
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatalf("aucun aller ne doit partir : %d", len(j.transports))
	}
	if !tache.cycle.fini {
		t.Error("l'étape 2 est terminée pour cette banque")
	}
}

// Après l'étape 1 (cargos arrivés sur la planète liée), la planète liée transfère tout vers la lune
// sans avoir besoin de dépasser son propre seuil.
func TestRapatEtape2SuitLEtape1(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatFenetre] = 40
	j.stocks[3] = Stock{Cargos: 20, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 12_000_000, Crystal: 1_000_000, Deuterium: 3_000}}
	avancerRapat(tache, j, 25*time.Minute) // pose dans 35 min : le transfert a commencé
	tache.cycle = cycleRapat{actif: true, dest: lune(3, 300, 8), dock: tache.local().Add(35 * time.Minute),
		etape1: map[Pos3]bool{{3, 200, 8}: true}, verifie: map[Pos3]bool{}, declenche: true}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un aller attendu : %d (%s)", len(j.transports), tache.message)
	}
	e := j.transports[0]
	// 13 002 000 de ressources : 14 cargos (13 ne portent que 12 999 000 une fois le carburant retiré) ; carburant 1000 pris sur le deutérium.
	if e.n != 14 || e.charge.Metal != 12_000_000 || e.charge.Crystal != 1_000_000 || e.charge.Deuterium != 2_000 {
		t.Errorf("aller : %d cargos, %v", e.n, e.charge)
	}
}

// Les clés du rapatriement concordent avec celles de la banque (un seul jeu de clés dans le catalogue).
func TestClesRapatDansCles(t *testing.T) {
	dans := map[string]bool{}
	for _, k := range Cles() {
		dans[k] = true
	}
	for _, k := range ClesRapat() {
		if !dans[k] {
			t.Errorf("clé %q absente de Cles()", k)
		}
	}
}

// Le seuil est le même pour toutes les planètes : chaque planète au-dessus envoie, celle en dessous non.
func TestRapatSeuilIdentiquePourToutesLesPlanetes(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 0
	p.entiers[CleRapatSeuilCristal] = 2_000_000 // seul le cristal déclenche
	j.planetes = append(j.planetes, planete(4, 400))
	j.stocks[1] = Stock{Cargos: 10, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 90_000_000, Crystal: 2_500_000, Deuterium: 50_000}}
	j.stocks[2] = Stock{Cargos: 10, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 90_000_000, Crystal: 3_000_000, Deuterium: 50_000}}
	j.stocks[4] = Stock{Cargos: 10, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 90_000_000, Crystal: 1_999_999, Deuterium: 50_000}}
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	var de []int
	for _, e := range j.transports {
		de = append(de, int(e.de.ID))
	}
	if len(de) != 2 || de[0] != 1 || de[1] != 2 {
		t.Fatalf("les planètes 1 et 2 dépassent le seuil de cristal, pas la 4 : envois depuis %v (%s)", de, tache.message)
	}
}

// --- GRAZI-274 : ne pas prélever ce qu'une construction attend ---------------------------------------

// Une livraison de Construire est arrivée sur la planète 3:200 mais la construction n'est pas encore
// lancée : la réservation couvre le coût, le rapatriement ne doit rien prélever de ces ressources.
func TestRapatEtape1GardeLesRessourcesReserveesParConstruire(t *testing.T) {
	tache, _, j := nouveauRapat()
	coord := coordination.NewCoordinateur()
	tache.Coordonner(coord)
	// Coût de la construction = la moitié du métal et tout le cristal de la planète 2 (10 M de métal restent libres).
	coord.Reserver(coordination.Reservation{
		ID: "construire:2", Source: coordination.SourceConstruire, CibleID: 2,
		Ressources: map[ogame.CelestialID]ogame.Resources{2: {Metal: 10_000_000, Crystal: 3_000_000}},
	})
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un envoi attendu (le métal en trop part), obtenu %d (%s)", len(j.transports), tache.message)
	}
	e := j.transports[0]
	if e.charge.Metal != 10_000_000 || e.charge.Crystal != 0 {
		t.Errorf("les ressources réservées ne doivent pas partir : %v", e.charge)
	}
	if coord.EnvoiEnCours() != "" {
		t.Error("le verrou d'envoi doit être relâché")
	}
}

// Quand seul ce qui est réservé fait dépasser le seuil, rien ne part, la planète n'est pas écartée pour
// la banque (la construction peut se lancer) et elle est relue plus tard.
func TestRapatEtape1RienNeSortSiToutEstReserve(t *testing.T) {
	tache, _, j := nouveauRapat()
	coord := coordination.NewCoordinateur()
	tache.Coordonner(coord)
	coord.Reserver(coordination.Reservation{
		ID: "construire:2", Source: coordination.SourceConstruire, CibleID: 2,
		Ressources: map[ogame.CelestialID]ogame.Resources{2: {Metal: 20_000_000, Crystal: 3_000_000, Deuterium: 2_000_000}},
	})
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatalf("tout est gardé pour la construction : rien ne part (%v)", j.transports)
	}
	if tache.cycle.verifie[Position(planete(2, 200).Coord)] {
		t.Error("la planète ne doit pas être écartée pour cette banque : la réservation peut tomber")
	}
	// La construction est lancée : la réservation tombe, les ressources restantes (au-dessus du seuil) partent.
	coord.Liberer("construire:2")
	j.stocks[2] = Stock{Cargos: 100, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 9_000_000, Deuterium: 10_000}}
	avancerRapat(tache, j, 30*time.Second)
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("réservation tombée : un envoi attendu, obtenu %d (%s)", len(j.transports), tache.message)
	}
}

// Une construction en attente de ressources ne bloque pas le rapatriement.
func TestRapatEtape1IgnoreLeCoutDUneConstructionEnAttente(t *testing.T) {
	tache, _, j := nouveauRapat()
	coord := coordination.NewCoordinateur()
	tache.Coordonner(coord)
	coord.DefinirIntentions(coordination.SourceConstruire, []coordination.Intention{{
		ID: "construire:2", Source: coordination.SourceConstruire, Nom: "Mine de métal",
		Planete: coordination.Planete{ID: 2, Coord: planete(2, 200).Coord},
		Cout:    ogame.Resources{Metal: 12_000_000},
	}})
	if r := coord.RessourcesProtegees(2); r.Metal != 0 {
		t.Fatalf("protégé : %v", r)
	}
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("un envoi attendu, obtenu %d (%s)", len(j.transports), tache.message)
	}
	if m := j.transports[0].charge.Metal; m != 20_000_000 {
		t.Errorf("les 20 000 000 de métal sont libres, %d envoyés", m)
	}
}

// Pendant qu'une autre tâche tient le verrou d'envoi, le rapatriement ne lit ni n'envoie rien.
func TestRapatAttendLeVerrouDEnvoiDesAutresTaches(t *testing.T) {
	tache, _, j := nouveauRapat()
	coord := coordination.NewCoordinateur()
	tache.Coordonner(coord)
	if !coord.AcquerirEnvoi(coordination.SourceConstruire) {
		t.Fatal("verrou")
	}
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 || j.lectures != 0 {
		t.Fatalf("verrou pris par Construire : ni lecture ni envoi (%d lectures, %d envois)", j.lectures, len(j.transports))
	}
	coord.LibererEnvoi(coordination.SourceConstruire)
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.transports) != 1 {
		t.Fatalf("verrou libéré : un envoi attendu, obtenu %d (%s)", len(j.transports), tache.message)
	}
}

// Étape 2 : la planète liée ne passe pas à la lune ce qu'une construction attend.
func TestRapatEtape2GardeLesRessourcesReserveesSurLaPlaneteLiee(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.entiers[CleRapatSeuilMetal] = 2_000_000
	p.entiers[CleRapatFenetre] = 40
	coord := coordination.NewCoordinateur()
	tache.Coordonner(coord)
	j.stocks[3] = Stock{Cargos: 10, Capacite: capaciteCargo, Ressources: ogame.Resources{Metal: 2_900_000}}
	coord.Reserver(coordination.Reservation{
		ID: "construire:3", Source: coordination.SourceConstruire, CibleID: 3,
		Ressources: map[ogame.CelestialID]ogame.Resources{3: {Metal: 2_500_000}},
	})
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatalf("seuls 400 000 de métal sont libres (< 1 million laissé sur place) : rien ne part (%v)", j.transports)
	}
}

func TestSlotsRapat(t *testing.T) {
	tache, _, j := nouveauRapat()
	j.etat.PlacesFonction = func(int64) int64 { return 0 }
	avancerRapat(tache, j, 25*time.Minute)
	tache.Controler()
	if len(j.transports) != 0 {
		t.Fatal(j.transports)
	}
}
