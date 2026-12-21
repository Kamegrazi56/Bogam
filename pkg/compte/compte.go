// Package compte : page « Compte » de Bogam. Elle permet de saisir le serveur
// (univers), la langue, l'identifiant et le mot de passe Ogame dans des champs,
// les enregistre dans un fichier du dossier de données, puis lance la connexion.
package compte

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

// Config est ce que l'utilisateur remplit dans la page.
type Config struct {
	Universe string `json:"universe"`
	Language string `json:"language"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	// Jeton : session reprise depuis l'onglet Écran. Jamais enregistré ni renvoyé à la page.
	Jeton string `json:"-"`
}

// Factory crée le robot (et tente la connexion) pour un compte donné.
type Factory func(ctx context.Context, cfg Config) (*wrapper.OGame, error)

// États possibles affichés dans la page.
const (
	EtatNonConfigure = "non_configure"
	EtatConnexion    = "connexion"
	EtatConnecte     = "connecte"
	EtatErreur       = "erreur"
)

var (
	reUnivers = regexp.MustCompile(`^[\p{L}\p{N} _.\-]{1,60}$`)
	reLangue  = regexp.MustCompile(`^[a-z]{2,3}$`)
)

// Valider nettoie et contrôle les champs. keepPassword : un mot de passe vide est permis
// (on garde celui déjà enregistré).
func (c *Config) Valider(keepPassword bool) error {
	c.Universe = strings.TrimSpace(c.Universe)
	c.Language = strings.ToLower(strings.TrimSpace(c.Language))
	c.Username = strings.TrimSpace(c.Username)
	if c.Universe == "" {
		return errors.New("Le serveur est obligatoire.")
	}
	if !reUnivers.MatchString(c.Universe) {
		return errors.New("Le nom du serveur contient des caractères non permis.")
	}
	if !reLangue.MatchString(c.Language) {
		return errors.New("La langue doit être un code de 2 ou 3 lettres (par exemple fr).")
	}
	if c.Username == "" {
		return errors.New("L'identifiant (adresse e-mail) est obligatoire.")
	}
	if c.Password == "" && !keepPassword {
		return errors.New("Le mot de passe est obligatoire.")
	}
	return nil
}

// Manager garde le compte enregistré et le robot en cours.
type Manager struct {
	path    string
	parent  context.Context
	factory Factory

	bot atomic.Pointer[wrapper.OGame]

	mu       sync.Mutex
	cfg      Config
	has      bool
	state    string
	errMsg   string
	errCode  string
	gardeMdp bool // le mot de passe vient de l'enregistrement précédent (champ laissé vide)
	gen      int
	cancel   context.CancelFunc
	enPanne  bool
	alerter  func()
}

// SurPanne branche une notification non bloquante, sans accès au gestionnaire.
// Discord peut démarrer après le premier échec de connexion.
func (m *Manager) SurPanne(alerter func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alerter = alerter
	if m.enPanne && alerter != nil && m.parent.Err() == nil {
		alerter()
	}
}

// Connecte tient aussi compte des échecs de reconnexion du robot déjà créé.
func (m *Manager) Connecte() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.bot.Load()
	return b != nil && !m.enPanne && b.IsLoggedIn() && b.IsConnected()
}

func (m *Manager) panneLocked(panne bool) {
	if m.enPanne == panne {
		return
	}
	m.enPanne = panne
	if panne && m.alerter != nil && m.parent.Err() == nil {
		m.alerter()
	}
}

func (m *Manager) surveillerReconnexion(gen int) func(wrapper.LoginFn) error {
	return func(login wrapper.LoginFn) error {
		err := wrapper.DefaultLoginWrapper(login)
		m.mu.Lock()
		defer m.mu.Unlock()
		if gen == m.gen && m.parent.Err() == nil {
			m.panneLocked(err != nil)
		}
		return err
	}
}

// New crée le gestionnaire. dataDir est le dossier de données (ex. /data).
func New(parent context.Context, dataDir string, factory Factory) *Manager {
	return &Manager{
		path:    filepath.Join(dataDir, "compte.json"),
		parent:  parent,
		factory: factory,
		state:   EtatNonConfigure,
	}
}

// Charger lit le compte enregistré. Retourne false s'il n'y en a pas.
func (m *Manager) Charger() (bool, error) {
	b, err := os.ReadFile(m.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return false, err
	}
	if err := c.Valider(false); err != nil {
		return false, err
	}
	m.mu.Lock()
	m.cfg, m.has = c, true
	m.mu.Unlock()
	return true, nil
}

func (m *Manager) enregistrer(c Config) error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

// Bot retourne le robot connecté, ou nil.
func (m *Manager) Bot() *wrapper.OGame { return m.bot.Load() }

// Configure indique si un compte est enregistré.
func (m *Manager) Configure() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.has
}

// Connecter lance la connexion en arrière-plan avec le compte courant.
func (m *Manager) Connecter() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connecterLocked()
}

func (m *Manager) connecterLocked() {
	if m.cancel != nil {
		m.cancel()
	}
	m.bot.Store(nil)
	m.gen++
	gen := m.gen
	ctx, cancel := context.WithCancel(m.parent)
	m.cancel = cancel
	m.state, m.errMsg, m.errCode = EtatConnexion, "", ""
	cfg := m.cfg
	go func() {
		log.Println("Connexion au serveur", cfg.Universe, "("+cfg.Language+") en cours…")
		b, err := m.factory(ctx, cfg)
		m.mu.Lock()
		defer m.mu.Unlock()
		if gen != m.gen { // un autre compte a été saisi entre-temps
			return
		}
		if err != nil {
			ex := Expliquer(err)
			log.Println("Connexion impossible :", ex.Message)
			m.state, m.errMsg, m.errCode = EtatErreur, ex.Message, ex.Code
			m.panneLocked(true)
			return
		}
		b.SetLoginWrapper(m.surveillerReconnexion(gen))
		m.panneLocked(false)
		m.bot.Store(b)
		m.state = EtatConnecte
		log.Println("Connecté au serveur", cfg.Universe+".")
	}()
}

// AttendreSession annonce « connexion en cours » pendant que la session du navigateur est cherchée,
// et rend un numéro à redonner à ConnecterApres. Rend 0 s'il n'y a pas de compte enregistré.
func (m *Manager) AttendreSession() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.has {
		return 0
	}
	m.gen++
	m.state, m.errMsg, m.errCode = EtatConnexion, "", ""
	return m.gen
}

// ConnecterApres lance la connexion une fois la session du navigateur cherchée (jeton vide = pas trouvée :
// connexion par identifiant et mot de passe). Sans effet si le compte a changé ou si une autre connexion
// a été lancée entre-temps (numéro rendu par AttendreSession).
func (m *Manager) ConnecterApres(numero int, jeton string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if numero == 0 || numero != m.gen {
		return
	}
	if jeton != "" {
		m.cfg.Jeton = jeton
	}
	m.connecterLocked()
}

// ConnecterAvecJeton reconnecte le robot avec la session d'un navigateur (onglet Écran),
// pour le compte déjà enregistré. Le jeton n'est gardé qu'en mémoire.
func (m *Manager) ConnecterAvecJeton(jeton string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.has {
		return errors.New("Enregistrez d'abord le serveur et le compte dans la page Compte.")
	}
	if jeton == "" {
		return errors.New("Aucune session à reprendre.")
	}
	m.cfg.Jeton = jeton
	m.connecterLocked()
	return nil
}

// Enregistrer valide, sauvegarde puis lance la connexion.
func (m *Manager) Enregistrer(c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	garde := false
	if c.Password == "" && m.has {
		c.Password = m.cfg.Password
		garde = c.Password != ""
	}
	if err := c.Valider(false); err != nil {
		return err
	}
	if err := m.enregistrer(c); err != nil {
		return errors.New("Impossible d'enregistrer le compte dans le dossier de données.")
	}
	c.Jeton = ""
	if c.Username != m.cfg.Username || c.Universe != m.cfg.Universe || c.Language != m.cfg.Language {
		m.panneLocked(false)
	}
	m.cfg, m.has, m.gardeMdp = c, true, garde
	m.connecterLocked()
	return nil
}

type statut struct {
	Configure   bool        `json:"configured"`
	Universe    string      `json:"universe"`
	Language    string      `json:"language"`
	Username    string      `json:"username"`
	HasPassword bool        `json:"hasPassword"`
	State       string      `json:"state"`
	Error       string      `json:"error,omitempty"`
	ErrorCode   string      `json:"errorCode,omitempty"`
	Diagnostic  *Diagnostic `json:"diagnostic,omitempty"`
}

func (m *Manager) statut() statut {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := statut{Configure: m.has, State: m.state, Error: m.errMsg, ErrorCode: m.errCode}
	if m.has {
		s.Universe, s.Language, s.Username = m.cfg.Universe, m.cfg.Language, m.cfg.Username
		s.HasPassword = m.cfg.Password != ""
		d := diagnostiquer(m.cfg, m.gardeMdp)
		s.Diagnostic = &d
	}
	return s
}

// Routes ajoute les routes de la page.
func (m *Manager) Routes(e *echo.Echo) {
	e.GET("/compte", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTMLBlob(http.StatusOK, pageHTML)
	})
	e.GET("/compte/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, m.statut())
	})
	e.POST("/compte/api", func(c echo.Context) error {
		var in Config
		if err := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 8<<10)).Decode(&in); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Données illisibles."})
		}
		if err := m.Enregistrer(in); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, m.statut())
	})
}

// Middleware : passe le robot aux routes du jeu, ou répond « pas de compte » tant
// qu'il n'est pas connecté. Le navigateur qui ouvre « / » est envoyé vers la page.
func (m *Manager) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			p := c.Request().URL.Path
			if p == "/compte" || strings.HasPrefix(p, "/compte/") || p == "/ecran" || strings.HasPrefix(p, "/ecran/") || p == "/jeu" || strings.HasPrefix(p, "/jeu/") || p == "/journal" || strings.HasPrefix(p, "/journal/") || p == "/construire" || strings.HasPrefix(p, "/construire/") || p == "/reglage" || strings.HasPrefix(p, "/reglage/") || strings.HasPrefix(p, "/habillage/") {
				return next(c)
			}
			if b := m.Bot(); b != nil {
				c.Set("bot", b)
				return next(c)
			}
			if p == "/" {
				if strings.Contains(c.Request().Header.Get("Accept"), "text/html") && !m.Configure() {
					return c.Redirect(http.StatusFound, "/compte")
				}
				return next(c)
			}
			msg := "Aucun compte enregistré : ouvrir la page /compte."
			if m.Configure() {
				msg = "Le robot n'est pas connecté (voir la page /compte)."
			}
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": msg})
		}
	}
}

// DossierDonnees est le dossier où le compte est enregistré (BOGAM_DATA_DIR, sinon /data).
func DossierDonnees() string {
	if d := os.Getenv("BOGAM_DATA_DIR"); d != "" {
		return d
	}
	return "/data"
}

// UtiliserSansEnregistrer connecte un compte venu des variables d'environnement,
// sans l'écrire dans le dossier de données.
func (m *Manager) UtiliserSansEnregistrer(c Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg, m.has = c, true
	m.connecterLocked()
}
