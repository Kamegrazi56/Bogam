// Package jeu : onglet « Jeu » de Bogam. Il permet de jouer au vrai jeu depuis son propre navigateur
// en passant par la session déjà ouverte du robot : aucune seconde connexion n'est créée, donc la
// session du robot n'est jamais fermée. Le « mode manuel » met les tâches du robot en attente
// pendant qu'on joue (comme dans Tbot) et les laisse reprendre toutes seules après un temps sans action.
package jeu

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

// DelaiManuel : sans aucune action dans le jeu pendant ce temps, le mode manuel s'éteint seul.
const DelaiManuel = 60 * time.Second

// Bot est ce dont l'onglet a besoin du robot (wrapper.OGame convient).
type Bot interface {
	ServerURL() string
	GetPageContent(url.Values) ([]byte, error)
	PostPageContent(url.Values, url.Values) ([]byte, error)
	BeginNamed(name string) wrapper.Prioritizable
}

// session est une transaction de mode manuel. n compte les demandes de page en cours qui s'en servent :
// la transaction n'est rendue au robot qu'une fois la dernière terminée (jamais utilisée après sa fin).
type session struct {
	tx     wrapper.Prioritizable
	n      int
	fermee bool
}

// finir rend la transaction au robot si elle est fermée et qu'aucune demande ne s'en sert plus (mu tenu).
func (s *session) finir() {
	if s.fermee && s.n == 0 {
		s.tx.Done()
	}
}

// Manager gère le relais du jeu et le mode manuel.
type Manager struct {
	bot   func() Bot
	delai time.Duration

	mu    sync.RWMutex // protège sess et chien ; JAMAIS tenu pendant un appel au jeu (blocage mutuel sinon)
	sess  *session
	chien *time.Timer
}

// New crée le gestionnaire. bot rend le robot connecté, ou nil.
func New(bot func() Bot) *Manager { return &Manager{bot: bot, delai: DelaiManuel} }

// Actif dit si le mode manuel est allumé.
func (m *Manager) Actif() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sess != nil
}

// Activer allume le mode manuel : les tâches du robot attendent la fin de la transaction.
// Peut attendre qu'une tâche en cours se termine.
func (m *Manager) Activer() bool {
	if m.Actif() {
		m.tenir()
		return true
	}
	b := m.bot()
	if b == nil {
		return false
	}
	tx := b.BeginNamed("mode manuel")
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sess != nil { // allumé entre-temps par une autre demande
		tx.Done()
		return true
	}
	m.sess = &session{tx: tx}
	m.chien = time.AfterFunc(m.delai, func() { m.Desactiver() })
	return true
}

// Desactiver éteint le mode manuel et rend la main au robot (dès que les demandes en cours sont finies).
func (m *Manager) Desactiver() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sess == nil {
		return
	}
	if m.chien != nil {
		m.chien.Stop()
		m.chien = nil
	}
	s := m.sess
	m.sess = nil
	s.fermee = true
	s.finir()
}

// tenir repousse l'arrêt automatique : une action vient d'avoir lieu dans le jeu.
func (m *Manager) tenir() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.chien != nil {
		m.chien.Reset(m.delai)
	}
}

type lecteur interface {
	GetPageContent(url.Values) ([]byte, error)
	PostPageContent(url.Values, url.Values) ([]byte, error)
}

// demander lit ou envoie une page du jeu : dans la transaction du mode manuel si elle existe
// (sinon la demande attendrait la fin de cette transaction), sinon par la file normale du robot.
// Le verrou du gestionnaire n'est JAMAIS tenu pendant l'appel au jeu : une demande en attente du
// robot (verrouillé par le mode manuel) bloquerait sinon l'allumage du mode manuel, qui attend ce
// même verrou : le robot et toutes les pages de Bogam restaient figés.
func (m *Manager) demander(b Bot, post bool, vals, corps url.Values) ([]byte, error) {
	var l lecteur = b
	m.mu.Lock()
	s := m.sess
	if s != nil {
		s.n++
		l = s.tx
		if m.chien != nil {
			m.chien.Reset(m.delai)
		}
	}
	m.mu.Unlock()
	if s != nil {
		defer func() {
			m.mu.Lock()
			s.n--
			s.finir()
			m.mu.Unlock()
		}()
	}
	if post {
		return l.PostPageContent(vals, corps)
	}
	return l.GetPageContent(vals)
}

// origine donne l'adresse par laquelle le navigateur a joint Bogam (http://hôte:port).
func origine(r *http.Request) string {
	schema := "http"
	if r.TLS != nil {
		schema = "https"
	}
	if p := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); p == "http" || p == "https" {
		schema = p
	}
	return schema + "://" + r.Host
}

// reecrire remplace l'adresse du serveur de jeu par celle de Bogam (sous trois écritures : simple,
// avec \/ et avec \\\/) pour que le navigateur reste sur Bogam et n'ouvre pas de seconde session.
func reecrire(page []byte, serveur, orig string) []byte {
	if serveur == "" || orig == "" {
		return page
	}
	page = bytes.ReplaceAll(page, []byte(serveur), []byte(orig))
	page = bytes.ReplaceAll(page, []byte(strings.ReplaceAll(serveur, "/", `\/`)), []byte(strings.ReplaceAll(orig, "/", `\/`)))
	page = bytes.ReplaceAll(page, []byte(strings.ReplaceAll(serveur, "/", `\\\/`)), []byte(strings.ReplaceAll(orig, "/", `\\\/`)))
	return page
}

func retirerBandeauCookies(page []byte) []byte {
	for _, u := range []string{"https://consent.gameforge.com/cookiebanner.js", "https://consent-sandbox.gameforge.com/cookiebanner.js"} {
		page = bytes.ReplaceAll(page, []byte(u), nil)
	}
	return page
}

// pagePleine : une page complète du jeu (et non un morceau de réponse Ajax).
func pagePleine(page []byte) bool {
	return bytes.Contains(page, []byte("<html")) && bytes.Contains(page, []byte("</body>"))
}

// ajouterBouton place le bouton « Mode manuel » dans une page complète du jeu.
func ajouterBouton(page []byte, actif bool) []byte {
	if !pagePleine(page) {
		return page
	}
	etat := "false"
	if actif {
		etat = "true"
	}
	script := strings.Replace(boutonJS, "__ETAT__", etat, 1)
	i := bytes.LastIndex(page, []byte("</body>"))
	return append(append(append([]byte{}, page[:i]...), []byte(script)...), page[i:]...)
}

// ErreurJeu est le texte renvoyé quand le jeu ne répond pas (sans détail technique).
const erreurJeu = "Le jeu n'a pas répondu. Vérifiez que le robot est connecté (page Compte)."

func (m *Manager) relais(post bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		b := m.bot()
		if b == nil {
			return c.String(http.StatusServiceUnavailable, "Le robot n'est pas connecté : ouvrez la page Compte.")
		}
		vals := url.Values{"page": {"ingame"}, "component": {"overview"}}
		if len(c.QueryParams()) > 0 {
			vals = c.QueryParams()
		}
		if vals.Get("page") == wrapper.LogoutPageName {
			// Se déconnecter fermerait la session du robot : c'est justement ce qu'on veut éviter.
			return c.String(http.StatusForbidden, "Déconnexion bloquée : elle fermerait la session du robot.")
		}
		var corps url.Values
		if post {
			corps, _ = c.FormParams()
		}
		page, err := m.demander(b, post, vals, corps)
		if err != nil {
			log.Println("Jeu : la page demandée n'a pas pu être lue :", err)
			return c.String(http.StatusBadGateway, erreurJeu)
		}
		page = reecrire(page, b.ServerURL(), origine(c.Request()))
		page = retirerBandeauCookies(page)
		page = ajouterBouton(page, m.Actif())
		// Toujours en « texte » : c'est ainsi que le serveur du jeu répond, et le jeu décode lui-même les données
		// (déclarées en JSON, elles seraient déjà décodées et le jeu planterait, par exemple sur la Galaxie).
		return c.Blob(http.StatusOK, echo.MIMETextHTMLCharsetUTF8, page)
	}
}

// Routes ajoute les routes : la page /jeu, son état, le mode manuel et le relais /game/index.php.
func (m *Manager) Routes(e *echo.Echo) {
	e.GET("/jeu", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTMLBlob(http.StatusOK, []byte(page))
	})
	e.GET("/jeu/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, m.statut())
	})
	e.POST("/jeu/api/manuel", func(c echo.Context) error {
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		var corps struct {
			Actif bool `json:"actif"`
		}
		if err := json.NewDecoder(io.LimitReader(c.Request().Body, 1024)).Decode(&corps); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Demande illisible."})
		}
		if corps.Actif {
			if !m.Activer() {
				return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Le robot n'est pas connecté : ouvrez la page Compte."})
			}
		} else {
			m.Desactiver()
		}
		return c.JSON(http.StatusOK, m.statut())
	})
	e.GET("/game/index.php", m.relais(false))
	e.POST("/game/index.php", m.relais(true))
}

type statut struct {
	Connecte bool `json:"connecte"`
	Manuel   bool `json:"manuel"`
	Delai    int  `json:"delai"` // secondes sans action avant l'arrêt du mode manuel
}

func (m *Manager) statut() statut {
	return statut{Connecte: m.bot() != nil, Manuel: m.Actif(), Delai: int(m.delai / time.Second)}
}
