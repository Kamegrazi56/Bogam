// Package sommeil : tâche « Sommeil » de Bogam, sur le modèle de la section SleepMode de TBot.
// Le robot est éveillé pendant les plages d'heures réglées pour chaque jour de la semaine
// (heure du serveur de jeu, avec une variation au hasard de quelques minutes : voir horaire.go)
// et « endormi » le reste du temps : les autres tâches doivent lui demander Dort() et ne rien
// faire s'il dort.
// Si l'option « ne pas dormir si des flottes sont en vol » est allumée, le robot attend
// le retour des flottes qui rentreraient pendant le sommeil avant de s'endormir.
//
// Le gardien lit l'heure du serveur et la liste des flottes
// puis peut déclencher un dernier passage avant le coucher. La tâche est éteinte tant que l'interrupteur « Actif » de l'onglet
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
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/labstack/echo/v4"
)

// Clés de la section dans l'onglet Réglage (voir pkg/reglage/catalogue.go).
const (
	Section      = "sommeil"
	ClePasSiVols = "pas_si_flottes"
)

// Parametres : ce que le Gardien lit dans les réglages (satisfait par *reglage.Reglages).
type Parametres interface {
	Actif(section string) bool
	Texte(section, cle string) string
	Booleen(section, cle string) bool
	Entier(section, cle string) int
}

// Jeu : ce que le Gardien lit dans le jeu (lecture seule).
type Jeu interface {
	HeureServeur() (time.Time, error)
	Flottes() ([]ogame.Fleet, error)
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

type horlogeServeur struct {
	decalage time.Duration
	lieu     *time.Location
}

// Gardien décide si le robot dort. Il se lance avec Lancer.
type Gardien struct {
	// AvantSommeil est appelé une fois par coucher, après l'attente des flottes.
	// À configurer avant Lancer.
	AvantSommeil func()
	controleMu   sync.Mutex
	param        Parametres
	jeu          func() Jeu // nil tant que le jeu n'est pas connecté
	local        func() time.Time

	Suivi   passage.Suivi
	endormi atomic.Bool

	mu           sync.Mutex
	horloge      atomic.Pointer[horlogeServeur]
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
func (g *Gardien) Lancer(done, manuel <-chan struct{}) {
	// Un contrôle manuel ne décale pas le rythme du minuteur.
	origine := time.Now()
	passage.Boucle(done, manuel, nil, intervalle, func(force bool) {
		g.controlerPassage(force)
		prochaine := origine.Add(time.Since(origine).Truncate(intervalle) + intervalle)
		g.Suivi.Fin(&prochaine)
	})
}

// Controler fait un tour de surveillance.
func (g *Gardien) Controler() { defer g.Suivi.Fin(nil); g.controlerPassage(false) }

func (g *Gardien) controlerPassage(force bool) {
	g.controleMu.Lock()
	defer g.controleMu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.param.Actif(Section) {
		g.reveiller("Tâche Sommeil éteinte : le robot ne dort plus.", "Tâche éteinte.")
		g.retarde = false
		return
	}
	horaire, err := LireHoraire(g.param)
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
	g.Suivi.Debut()
	now, ok := g.heureServeur(jeu)
	if !ok {
		return
	}
	if !horaire.Dort(now) {
		g.retarde = false
		g.reveiller("Sommeil : réveil du robot ("+now.Format("15:04")+", heure du serveur).",
			"Éveillé. Prochain coucher à "+horaire.ProchainCoucher(now).Format("15:04")+".")
		return
	}
	reveil := horaire.ProchainReveil(now)
	texte := "Endormi jusqu'à " + reveil.Format("15:04") + "."
	if horaire.Vide() {
		texte = "Endormi : aucune plage d'éveil n'est réglée dans la semaine."
	}
	if g.endormi.Load() {
		g.message = texte
		return
	}
	// Dans la plage, pas encore endormi : on peut devoir attendre les flottes.
	if g.param.Booleen(Section, ClePasSiVols) {
		if now2 := g.local(); !force && now2.Before(g.flottesApres) {
			return
		}
		flottes, err := jeu.Flottes()
		if err != nil {
			g.erreur("flottes", "Sommeil : lecture des flottes impossible ("+err.Error()+"). Le robot reste éveillé.")
			g.flottesApres = g.local().Add(attenteMin)
			g.message = "Éveillé : flottes illisibles, nouvel essai bientôt."
			return
		}
		if n, attente := FlottesBloquantes(flottes, horaire.SecondesAvantReveil(now)); n > 0 {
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
	if g.AvantSommeil != nil {
		// Laisser l'état consultable pendant les appels au jeu.
		g.message = "Éveillé : préparation du coucher."
		func() {
			g.mu.Unlock()
			defer g.mu.Lock()
			g.AvantSommeil()
		}()
	}
	g.endormi.Store(true)
	g.message = texte
	if horaire.Vide() {
		log.Printf("Sommeil : le robot s'endort (%s, heure du serveur) : aucune plage d'éveil n'est réglée.", now.Format("15:04"))
	} else {
		log.Printf("Sommeil : le robot s'endort (%s, heure du serveur), réveil à %s.", now.Format("15:04"), reveil.Format("15:04"))
	}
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
	horloge := g.horloge.Load()
	if horloge == nil || loc.Sub(g.synchroLe) > resynchro {
		t, err := jeu.HeureServeur()
		if err != nil {
			g.erreur("heure", "Sommeil : heure du serveur illisible ("+err.Error()+").")
			g.message = "Heure du serveur illisible."
			if horloge == nil {
				return time.Time{}, false
			}
			g.synchroLe = loc.Add(-resynchro + attenteMin) // nouvel essai dans une minute
		} else {
			horloge = &horlogeServeur{t.Sub(loc), t.Location()}
			g.horloge.Store(horloge)
			g.synchroLe = loc
		}
	}
	return loc.Add(horloge.decalage).In(horloge.lieu), true
}

// SommeilPrevu utilise l'heure déjà synchronisée, sans attendre le verrou
// du gardien depuis une opération du jeu. Sans heure fiable, différer le départ.
func (g *Gardien) SommeilPrevu(delai time.Duration) bool {
	if delai <= 0 || !g.param.Actif(Section) {
		return false
	}
	horloge := g.horloge.Load()
	h, err := LireHoraire(g.param)
	if horloge == nil || err != nil {
		return true
	}
	now := g.local().Add(horloge.decalage).In(horloge.lieu)
	return h.sommeilDans(now, delai)
}

func (g *Gardien) erreur(cle, msg string) {
	if t, ok := g.derniereErr[cle]; ok && g.local().Sub(t) < delaiErreurs {
		return
	}
	g.derniereErr[cle] = g.local()
	log.Println(msg)
}

// Resume donne l'état du sommeil (lecture seule) : tâche allumée, robot endormi, dernier message.
func (g *Gardien) Resume() (actif, endormi bool, message string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.param.Actif(Section), g.endormi.Load(), g.message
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
