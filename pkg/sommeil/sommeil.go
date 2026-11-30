// Package sommeil : tâche « Sommeil » de Bogam, sur le modèle de la section SleepMode de TBot.
// Entre l'heure du coucher et l'heure du réveil (heure du serveur de jeu), le robot est
// « endormi » : les autres tâches doivent lui demander Dort() et ne rien faire s'il dort.
// Si l'option « ne pas dormir si des flottes sont en vol » est allumée, le robot attend
// le retour des flottes qui rentreraient pendant le sommeil avant de s'endormir.
//
// Ce paquet ne fait rien dans le jeu : il lit l'heure du serveur et la liste des flottes
// (lecture seule). La tâche est éteinte tant que l'interrupteur « Actif » de l'onglet
// Réglage ne l'allume pas.
package sommeil

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/labstack/echo/v4"
)

// Clés de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section      = "sommeil"
	CleCoucher   = "coucher"
	CleReveil    = "reveil"
	ClePasSiVols = "pas_si_flottes"
)

// Parametres : ce que le Gardien lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Texte(section, cle string) string
	Booleen(section, cle string) bool
}

// Jeu : ce que le Gardien lit dans le jeu (lecture seule).
type Jeu interface {
	HeureServeur() (time.Time, error)
	Flottes() ([]ogame.Fleet, error)
}

// Plage est la période de sommeil, en minutes depuis minuit.
type Plage struct{ Coucher, Reveil int }

// LirePlage transforme deux heures « HH:MM » en plage. Les deux heures doivent être différentes.
func LirePlage(coucher, reveil string) (Plage, error) {
	c, err := minutes(coucher)
	if err != nil {
		return Plage{}, fmt.Errorf("heure du coucher invalide : %q", coucher)
	}
	r, err := minutes(reveil)
	if err != nil {
		return Plage{}, fmt.Errorf("heure du réveil invalide : %q", reveil)
	}
	if c == r {
		return Plage{}, fmt.Errorf("le coucher et le réveil doivent être à des heures différentes (%s)", coucher)
	}
	return Plage{c, r}, nil
}

func minutes(hhmm string) (int, error) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0, err
	}
	return t.Hour()*60 + t.Minute(), nil
}

func minutesDe(t time.Time) int { return t.Hour()*60 + t.Minute() }

// Dans dit si l'heure donnée tombe dans la période de sommeil (coucher inclus, réveil exclu).
// La plage peut passer minuit (par exemple 23:15 -> 07:05).
func (p Plage) Dans(t time.Time) bool {
	m := minutesDe(t)
	if p.Coucher < p.Reveil {
		return m >= p.Coucher && m < p.Reveil
	}
	return m >= p.Coucher || m < p.Reveil
}

// SecondesAvantReveil : secondes entre t et le prochain réveil.
func (p Plage) SecondesAvantReveil(t time.Time) int64 {
	reste := p.Reveil - minutesDe(t)
	if reste <= 0 {
		reste += 24 * 60
	}
	return int64(reste)*60 - int64(t.Second())
}

// FlottesBloquantes compte les flottes qui seraient de retour (ou arrivées, pour Stationner)
// avant le réveil. Les découvertes sont ignorées : elles durent plusieurs jours (comme TBot).
// attente est le délai en secondes avant la dernière de ces flottes.
func FlottesBloquantes(flottes []ogame.Fleet, avantReveil int64) (nombre int, attente int64) {
	for _, f := range flottes {
		if f.Mission == ogame.SearchForLifeforms {
			continue
		}
		delai := f.BackIn
		if f.Mission == ogame.Park { // Stationner : pas de retour, on attend l'arrivée
			delai = f.ArriveIn
		}
		if delai > avantReveil {
			continue
		}
		nombre++
		if delai > attente {
			attente = delai
		}
	}
	return
}

const (
	intervalle    = 30 * time.Second // lecture des réglages (locale, sans appel au jeu)
	resynchro     = 30 * time.Minute // relecture de l'heure du serveur
	attenteMin    = time.Minute      // délai minimal entre deux lectures des flottes
	attenteMax    = 30 * time.Minute // délai maximal entre deux lectures des flottes
	delaiErreurs  = 5 * time.Minute  // un même message d'erreur n'est répété qu'après ce délai
	decalageFlots = 5 * time.Second  // marge après le retour d'une flotte
)

// Gardien décide si le robot dort. Il se lance avec Lancer.
type Gardien struct {
	param Parametres
	jeu   func() Jeu // nil tant que le jeu n'est pas connecté
	local func() time.Time

	endormi atomic.Bool

	mu           sync.Mutex
	decalage     time.Duration // heure serveur - heure locale
	lieu         *time.Location
	synchroLe    time.Time
	flottesApres time.Time // pas de lecture des flottes avant cette heure
	retarde      bool
	derniereErr  map[string]time.Time
	message      string
}

// New crée le gardien. jeu renvoie le jeu connecté, ou nil.
func New(param Parametres, jeu func() Jeu) *Gardien {
	return &Gardien{param: param, jeu: jeu, local: time.Now, derniereErr: map[string]time.Time{}}
}

// Dort dit si le robot est endormi. Les autres tâches ne doivent rien faire quand c'est vrai.
func (g *Gardien) Dort() bool { return g.endormi.Load() }

// Lancer surveille l'heure jusqu'à l'arrêt de done.
func (g *Gardien) Lancer(done <-chan struct{}) {
	t := time.NewTicker(intervalle)
	defer t.Stop()
	for {
		g.Controler()
		select {
		case <-done:
			return
		case <-t.C:
		}
	}
}

// Controler fait un tour de surveillance.
func (g *Gardien) Controler() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.param.Actif(Section) {
		g.reveiller("Tâche Sommeil éteinte : le robot ne dort plus.", "Tâche éteinte.")
		g.retarde = false
		return
	}
	plage, err := LirePlage(g.param.Texte(Section, CleCoucher), g.param.Texte(Section, CleReveil))
	if err != nil {
		g.erreur("plage", "Sommeil : "+err.Error()+". Le sommeil est désactivé.")
		g.reveiller("", "Réglage invalide : "+err.Error()+".")
		return
	}
	jeu := g.jeu()
	if jeu == nil {
		g.message = "En attente de la connexion au jeu."
		return
	}
	now, ok := g.heureServeur(jeu)
	if !ok {
		return
	}
	if !plage.Dans(now) {
		g.retarde = false
		g.reveiller("Sommeil : réveil du robot ("+now.Format("15:04")+", heure du serveur).",
			"Éveillé. Prochain coucher à "+g.param.Texte(Section, CleCoucher)+".")
		return
	}
	if g.endormi.Load() {
		g.message = "Endormi jusqu'à " + g.param.Texte(Section, CleReveil) + "."
		return
	}
	// Dans la plage, pas encore endormi : on peut devoir attendre les flottes.
	if g.param.Booleen(Section, ClePasSiVols) {
		if now2 := g.local(); now2.Before(g.flottesApres) {
			return
		}
		flottes, err := jeu.Flottes()
		if err != nil {
			g.erreur("flottes", "Sommeil : lecture des flottes impossible ("+err.Error()+"). Le robot reste éveillé.")
			g.flottesApres = g.local().Add(attenteMin)
			g.message = "Éveillé : flottes illisibles, nouvel essai bientôt."
			return
		}
		if n, attente := FlottesBloquantes(flottes, plage.SecondesAvantReveil(now)); n > 0 {
			d := time.Duration(attente)*time.Second + decalageFlots
			if d < attenteMin {
				d = attenteMin
			}
			if d > attenteMax {
				d = attenteMax
			}
			g.flottesApres = g.local().Add(d)
			if !g.retarde {
				log.Printf("Sommeil : %d flotte(s) en vol reviennent avant le réveil. Le coucher est retardé.", n)
			}
			g.retarde = true
			g.message = fmt.Sprintf("Éveillé : %d flotte(s) en vol, coucher retardé.", n)
			return
		}
	}
	g.retarde = false
	g.endormi.Store(true)
	g.message = "Endormi jusqu'à " + g.param.Texte(Section, CleReveil) + "."
	log.Printf("Sommeil : le robot s'endort (%s, heure du serveur), réveil à %s.", now.Format("15:04"), g.param.Texte(Section, CleReveil))
}

// reveiller remet le robot éveillé et journalise le changement.
func (g *Gardien) reveiller(msgLog, msg string) {
	g.message = msg
	if g.endormi.Swap(false) && msgLog != "" {
		log.Println(msgLog)
	}
}

// heureServeur donne l'heure du serveur, relue de temps en temps (une lecture = une page du jeu).
func (g *Gardien) heureServeur(jeu Jeu) (time.Time, bool) {
	loc := g.local()
	if g.lieu == nil || loc.Sub(g.synchroLe) > resynchro {
		t, err := jeu.HeureServeur()
		if err != nil {
			g.erreur("heure", "Sommeil : heure du serveur illisible ("+err.Error()+").")
			g.message = "Heure du serveur illisible."
			if g.lieu == nil {
				return time.Time{}, false
			}
			g.synchroLe = loc.Add(-resynchro + attenteMin) // nouvel essai dans une minute
		} else {
			g.decalage = t.Sub(loc)
			g.lieu = t.Location()
			g.synchroLe = loc
		}
	}
	return loc.Add(g.decalage).In(g.lieu), true
}

func (g *Gardien) erreur(cle, msg string) {
	if t, ok := g.derniereErr[cle]; ok && g.local().Sub(t) < delaiErreurs {
		return
	}
	g.derniereErr[cle] = g.local()
	log.Println(msg)
}

type etat struct {
	Actif   bool   `json:"actif"`
	Endormi bool   `json:"endormi"`
	Message string `json:"message"`
}

// Routes ajoute GET /sommeil/api : l'état du sommeil (lecture seule).
func (g *Gardien) Routes(e *echo.Echo) {
	e.GET("/sommeil/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		g.mu.Lock()
		s := etat{Actif: g.param.Actif(Section), Endormi: g.endormi.Load(), Message: g.message}
		g.mu.Unlock()
		return c.JSON(http.StatusOK, s)
	})
}
