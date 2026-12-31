package construire

// Plan de construction (GRAZI-213) : à partir d'une ligne du classement, le bot prépare la montée de
// l'amélioration sur chaque planète qui n'a pas le niveau, en transportant les ressources entre les
// planètes avec des grands transporteurs.
//
// Règles décidées par l'utilisateur :
//   - recherches ordinaires (Plasma) : une seule recherche pour le compte, sur une seule planète ;
//   - mines, bâtiments et recherches de forme de vie : chaque planète qui n'a pas le niveau monte d'UN
//     niveau (son niveau actuel + 1) ;
//   - toutes les planètes peuvent envoyer, sans réserve à garder ; grands transporteurs uniquement ;
//   - une planète n'est servie que si les ressources encore libres sur l'ensemble des planètes (après
//     celles promises aux planètes précédentes du plan) couvrent tout son coût, carburant compris.
//     Sinon elle est écartée avec la raison, et rien ne part vers elle.
//
// Ce fichier ne fait que des calculs : il n'appelle pas le jeu.

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

// Demande est la ligne du classement sur laquelle l'utilisateur a cliqué « Construire ».
type Demande struct {
	Type    string            `json:"type"`
	ID      ogame.ID          `json:"id"`
	Planete ogame.CelestialID `json:"planete"`
	Niveau  int64             `json:"niveau"` // niveau actuel de la ligne ; le niveau visé est Niveau+1
	Nom     string            `json:"nom"`
}

// Cible donne le niveau visé : les planètes en dessous montent d'un niveau.
func (d Demande) Cible() int64 { return d.Niveau + 1 }

// Recherche dit si l'amélioration est une recherche ordinaire (unique pour le compte).
func (d Demande) Recherche() bool { return d.Type == "plasma" }

// Valider refuse une demande incohérente (type inconnu, identifiant qui ne correspond pas au type).
func (d Demande) Valider() error {
	ok := false
	switch d.Type {
	case "mine":
		ok = d.ID == ogame.MetalMineID || d.ID == ogame.CrystalMineID || d.ID == ogame.DeuteriumSynthesizerID
	case "plasma":
		ok = d.ID == ogame.PlasmaTechnologyID
	case "batiment_lf":
		ok = d.ID.IsLfBuilding()
	case "tech_lf":
		ok = d.ID.IsLfTech()
	}
	if !ok {
		return errors.New("amélioration inconnue : recalculer le classement puis recommencer")
	}
	if d.Niveau < 0 || d.Niveau > 200 {
		return errors.New("niveau invalide")
	}
	return nil
}

// EtatPlanete est ce que le plan lit sur une planète (lecture seule).
type EtatPlanete struct {
	// Concernee : l'amélioration existe sur cette planète (bonne forme de vie, recherche posée dans un
	// emplacement, laboratoire pour une recherche). Sinon Raison dit pourquoi.
	Concernee bool
	Raison    string
	Niveau    int64
	// Occupee : vide si la file de construction concernée est libre, sinon ce qui est en cours.
	Occupee        string
	EnConstruction bool // la file contient précisément cette amélioration
	// ChampsLibres : champs libres de la planète, -1 si sans objet (seules les mines en prennent un).
	ChampsLibres int64
	Ressources   ogame.Resources
	Cargos       int64 // grands transporteurs à quai
	CapCargo     int64 // capacité d'un grand transporteur
	Cout         ogame.Resources
}

// Lu est l'état lu d'une planète, ou l'erreur de lecture.
type Lu struct {
	Planete Planete
	Etat    EtatPlanete
	Err     error
}

// Calculs : ce que le plan demande au jeu sans y agir (carburant et durée des vols).
type Calculs interface {
	Carburant(de, vers ogame.Coordinate, n int64) int64
	Duree(de, vers ogame.Coordinate) time.Duration
}

// États d'une planète du plan.
const (
	CiblePrevue  = "prevue"   // servie par le plan, rien n'est encore fait
	CibleEcartee = "ecartee"  // rien ne part vers elle, voir Message
	CibleAttente = "attente"  // coût pas encore couvert : nouvel essai toutes les RepriseH heures
	CibleEnRoute = "en_route" // ressources envoyées, construction lancée à l'arrivée
	CibleLancee  = "lancee"   // construction lancée dans le jeu
	CibleArretee = "arretee"  // arrêt (plan arrêté ou ressources manquantes à l'arrivée)
	EnvoiPrevu   = "prevu"
	EnvoiParti   = "parti"
	EnvoiRefuse  = "refuse"
	EtapePret    = "pret"     // plan calculé, démarré aussitôt
	EtapeEnCours = "en_cours" // le bot avance
	EtapeFini    = "fini"
	EtapeArrete  = "arrete"
	EtapeCalcul  = "calcul" // lecture des planètes en cours
	EtapeErreur  = "erreur"
	MinCargos    = transport.MinCargos
)

// Envoi est un vol de grands transporteurs d'une planète vers une autre.
type Envoi struct {
	De        Planete         `json:"-"`
	Vers      Planete         `json:"-"`
	DeNom     string          `json:"deNom"`
	VersNom   string          `json:"versNom"`
	N         int64           `json:"n"`
	Charge    ogame.Resources `json:"charge"`
	Carburant int64           `json:"carburant"`
	Duree     time.Duration   `json:"-"`
	DureeS    int64           `json:"dureeS"`
	Etat      string          `json:"etat"`
	Arrivee   time.Time       `json:"arrivee,omitempty"`
}

// CiblePlan est une planète du plan : servie (avec ses envois) ou écartée (avec la raison).
type CiblePlan struct {
	Planete        Planete           `json:"-"`
	ID             ogame.CelestialID `json:"id"`
	Nom            string            `json:"nom"`
	De             int64             `json:"de"`
	Vers           int64             `json:"vers"`
	Cout           ogame.Resources   `json:"cout"`
	Envois         []Envoi           `json:"envois"`
	Etat           string            `json:"etat"`
	Message        string            `json:"message"`
	Atteint        bool              `json:"atteint,omitempty"`
	EnConstruction bool              `json:"enConstruction,omitempty"`
	// Arrivee : arrivée du dernier envoi (zéro sans envoi).
	Arrivee time.Time `json:"arrivee,omitempty"`
}

func (c *CiblePlan) noterNiveau(e EtatPlanete, cible int64) {
	c.Atteint = e.Niveau >= cible
	c.EnConstruction = !c.Atteint && e.Concernee && e.EnConstruction
}

// Plan est le plan complet affiché à l'utilisateur.
type Plan struct {
	Demande   Demande     `json:"demande"`
	Date      time.Time   `json:"date"`
	Etape     string      `json:"etape"`
	Message   string      `json:"message"`
	Cibles    []CiblePlan `json:"cibles"`
	Cargos    int64       `json:"cargos"`    // grands transporteurs utilisés en tout
	Carburant int64       `json:"carburant"` // deutérium de vol en tout
	Lectures  int         `json:"lectures"`  // planètes lues
	// EnvoisArretes : après un refus ou un manque à l'arrivée, plus aucun nouvel envoi.
	EnvoisArretes bool `json:"envoisArretes"`
	// RepriseH : heures entre deux essais pour les planètes en attente de ressources (0 : jamais).
	// ProchainEssai : zéro tant que des planètes sont prévues ou en route.
	RepriseH      int       `json:"repriseH"`
	ProchainEssai time.Time `json:"prochainEssai"`
	// AQuai : ressources présentes sur l'ensemble des planètes lues, à DateScan (dernière lecture).
	AQuai    ogame.Resources `json:"aQuai"`
	DateScan time.Time       `json:"dateScan"`
	// ScanEnCours : scan manuel demandé, pas encore terminé.
	ScanEnCours bool `json:"scanEnCours"`
}

func nomCoord(p Planete) string { return transport.NomCoord(versPlaneteTransport(p)) }

func res3(r ogame.Resources) ogame.Resources { return transport.Res3(r) }

func min64(a, b int64) int64 { return transport.Min64(a, b) }

func positif(r ogame.Resources) bool { return transport.Positif(r) }

func total3(r ogame.Resources) int64 { return transport.Total(r) }

// texteRes écrit des ressources pour un message (seules les non nulles).
func texteRes(r ogame.Resources) string { return transport.TexteRes(r) }

func milliers(v int64) string { return transport.Milliers(v) }

// manque : ce qui manque à dispo pour couvrir besoin (zéro partout si rien ne manque).
func manque(besoin, dispo ogame.Resources) ogame.Resources { return transport.Manque(besoin, dispo) }

func versPlaneteTransport(p Planete) transport.Planete {
	return transport.Planete{ID: p.ID, Nom: p.Nom, Coord: p.Coord}
}

func versPlaneteConstruire(p transport.Planete) Planete {
	return Planete{ID: p.ID, Nom: p.Nom, Coord: p.Coord}
}

func versDonneursTransport(lus []Lu) []transport.Donneur {
	out := make([]transport.Donneur, 0, len(lus))
	for _, l := range lus {
		if l.Err != nil {
			continue
		}
		out = append(out, transport.Donneur{
			Planete:    versPlaneteTransport(l.Planete),
			Ressources: res3(l.Etat.Ressources),
			Cargos:     l.Etat.Cargos,
			CapCargo:   l.Etat.CapCargo,
		})
	}
	return out
}

func versEnvoisTransport(envois []Envoi) []transport.Envoi {
	out := make([]transport.Envoi, 0, len(envois))
	for _, e := range envois {
		out = append(out, transport.Envoi{
			De:        versPlaneteTransport(e.De),
			Vers:      versPlaneteTransport(e.Vers),
			DeNom:     e.DeNom,
			VersNom:   e.VersNom,
			N:         e.N,
			Charge:    e.Charge,
			Carburant: e.Carburant,
			Duree:     e.Duree,
		})
	}
	return out
}

// Planifier prépare le plan à partir de l'état lu de chaque planète. Rien n'est envoyé.
func Planifier(dem Demande, lus []Lu, calc Calculs, maintenant time.Time) Plan {
	return PlanifierAvecCoord(dem, lus, calc, maintenant, nil)
}

// PlanifierAvecCoord prépare le plan en tenant compte des réservations actives éventuelles du
// coordinateur partagé avec Bâtiments. Rien n'est envoyé.
func PlanifierAvecCoord(dem Demande, lus []Lu, calc Calculs, maintenant time.Time, coord *transport.Coordinateur) Plan {
	plan := Plan{Demande: dem, Date: maintenant, Etape: EtapePret, Cibles: []CiblePlan{}}
	plan.Lectures = len(lus)
	plan.noterStock(lus, maintenant)
	cible := dem.Cible()

	libres := map[ogame.CelestialID]ogame.Resources{}
	cargos := map[ogame.CelestialID]int64{}
	var donneurs []Lu
	var candidates []Lu
	for _, l := range lus {
		cp := CiblePlan{Planete: l.Planete, ID: l.Planete.ID, Nom: nomCoord(l.Planete), Etat: CibleEcartee}
		if l.Err != nil {
			cp.Message = "planète illisible (" + l.Err.Error() + ") : ni servie ni donneuse"
			plan.Cibles = append(plan.Cibles, cp)
			continue
		}
		if transport.EstLune(l.Planete.Coord) {
			cp.Message = "lune ignorée : échanges entre planètes uniquement"
			plan.Cibles = append(plan.Cibles, cp)
			continue
		}
		resLibres := res3(l.Etat.Ressources)
		cargosLibres := l.Etat.Cargos
		if coord != nil {
			resLibres = transport.Deduit(resLibres, coord.RessourcesReservees(l.Planete.ID, ""))
			cargosLibres -= coord.CargosReserves(l.Planete.ID, "")
			if cargosLibres < 0 {
				cargosLibres = 0
			}
		}
		libres[l.Planete.ID] = resLibres
		cargos[l.Planete.ID] = cargosLibres
		donneurs = append(donneurs, l)
		e := l.Etat
		cp.noterNiveau(e, cible)
		cp.De, cp.Vers, cp.Cout = e.Niveau, e.Niveau+1, res3(e.Cout)
		switch {
		case !e.Concernee:
			cp.Message = e.Raison
		case !dem.Recherche() && e.Niveau >= cible:
			cp.Message = fmt.Sprintf("a déjà le niveau %d", e.Niveau)
		case dem.Recherche() && e.Niveau >= cible:
			cp.Message = fmt.Sprintf("la recherche est déjà au niveau %d", e.Niveau)
		case e.Occupee != "":
			cp.Message = "file occupée : " + e.Occupee
		case e.ChampsLibres == 0:
			cp.Message = "plus de champ libre"
		case !positif(e.Cout):
			cp.Message = "coût illisible dans le jeu"
		default:
			candidates = append(candidates, l)
			continue
		}
		plan.Cibles = append(plan.Cibles, cp)
	}
	if dem.Recherche() {
		var autres []Lu
		candidates, autres = choisirLabo(candidates, libres)
		for _, l := range autres {
			plan.Cibles = append(plan.Cibles, CiblePlan{Planete: l.Planete, ID: l.Planete.ID, Nom: nomCoord(l.Planete),
				De: l.Etat.Niveau, Vers: l.Etat.Niveau + 1, Cout: res3(l.Etat.Cout), Etat: CibleEcartee,
				Message: "recherche unique pour le compte : lancée sur une autre planète"})
		}
	}
	// Les moins chères d'abord : le plus de planètes possible sont servies.
	sort.SliceStable(candidates, func(i, j int) bool {
		return total3(candidates[i].Etat.Cout) < total3(candidates[j].Etat.Cout)
	})
	for _, l := range candidates {
		cp := servir(l, donneurs, libres, cargos, calc)
		plan.Cibles = append(plan.Cibles, cp)
	}
	// Ordre d'affichage : servies d'abord (dans l'ordre de traitement), puis en attente de
	// ressources, puis écartées.
	sort.SliceStable(plan.Cibles, func(i, j int) bool {
		return rang(plan.Cibles[i].Etat) < rang(plan.Cibles[j].Etat)
	})
	servies := 0
	for _, c := range plan.Cibles {
		if c.Etat == CiblePrevue {
			servies++
		}
	}
	plan.totaux()
	switch {
	case servies == 0:
		plan.Message = "Aucune planète ne peut être servie pour le moment."
	case dem.Recherche():
		plan.Message = "La recherche sera lancée sur une seule planète."
	default:
		plan.Message = fmt.Sprintf("%d planète(s) servie(s) sur %d lue(s).", servies, len(lus))
	}
	return plan
}

// rang donne l'ordre d'affichage des planètes du plan.
func rang(etat string) int {
	switch etat {
	case CibleAttente:
		return 1
	case CibleEcartee:
		return 2
	}
	return 0
}

// noterStock additionne les ressources des planètes lisibles.
func (plan *Plan) noterStock(lus []Lu, quand time.Time) {
	var r ogame.Resources
	for _, l := range lus {
		if l.Err == nil {
			r.Metal += l.Etat.Ressources.Metal
			r.Crystal += l.Etat.Ressources.Crystal
			r.Deuterium += l.Etat.Ressources.Deuterium
		}
	}
	plan.AQuai, plan.DateScan = r, quand
}

// totaux recompte les grands transporteurs et le carburant du plan.
func (plan *Plan) totaux() {
	plan.Cargos, plan.Carburant = 0, 0
	for _, c := range plan.Cibles {
		for _, e := range c.Envois {
			plan.Cargos += e.N
			plan.Carburant += e.Carburant
		}
	}
}

// choisirLabo garde, pour une recherche, une seule planète : celle qui a déjà le plus de ressources
// utiles pour la payer (moins de transport). Les autres sont rendues à part.
func choisirLabo(c []Lu, libres map[ogame.CelestialID]ogame.Resources) ([]Lu, []Lu) {
	if len(c) <= 1 {
		return c, nil
	}
	meilleur, score := 0, int64(-1)
	for i, l := range c {
		r := libres[l.Planete.ID]
		s := min64(r.Metal, l.Etat.Cout.Metal) + min64(r.Crystal, l.Etat.Cout.Crystal) + min64(r.Deuterium, l.Etat.Cout.Deuterium)
		if s > score {
			meilleur, score = i, s
		}
	}
	autres := append(append([]Lu{}, c[:meilleur]...), c[meilleur+1:]...)
	return []Lu{c[meilleur]}, autres
}

// servir essaie de couvrir le coût d'une planète via le moteur partagé pkg/transport : d'abord ses
// propres ressources, puis des envois des autres planètes. Si tout le coût ne peut pas être couvert,
// rien n'est réservé et la planète est mise en attente de ressources.
func servir(l Lu, donneurs []Lu, libres map[ogame.CelestialID]ogame.Resources, cargos map[ogame.CelestialID]int64, calc Calculs) CiblePlan {
	e := l.Etat
	cp := CiblePlan{Planete: l.Planete, ID: l.Planete.ID, Nom: nomCoord(l.Planete), De: e.Niveau, Vers: e.Niveau + 1, Cout: res3(e.Cout), Etat: CibleAttente}
	res := transport.CalculerEnvois(versPlaneteTransport(l.Planete), res3(e.Cout), versDonneursTransport(donneurs), libres, cargos, calc)
	if !res.Couvert {
		cp.Message = res.Raison
		return cp
	}
	if len(res.Envois) > 0 {
		cp.Envois = make([]Envoi, 0, len(res.Envois))
		for _, env := range res.Envois {
			cp.Envois = append(cp.Envois, depuisTransport(env))
		}
	}
	cp.Etat = CiblePrevue
	if len(cp.Envois) == 0 {
		cp.Message = "payée sur place, aucun envoi"
	} else {
		cp.Message = fmt.Sprintf("%d envoi(s), construction lancée à l'arrivée", len(cp.Envois))
	}
	return cp
}

func depuisTransport(env transport.Envoi) Envoi {
	return Envoi{
		De:        versPlaneteConstruire(env.De),
		Vers:      versPlaneteConstruire(env.Vers),
		DeNom:     env.DeNom,
		VersNom:   env.VersNom,
		N:         env.N,
		Charge:    env.Charge,
		Carburant: env.Carburant,
		Duree:     env.Duree,
		DureeS:    int64(env.Duree / time.Second),
		Etat:      EnvoiPrevu,
	}
}
