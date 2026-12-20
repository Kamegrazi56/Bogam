// Package journal : onglet « Journal » de Bogam. Il garde en mémoire les dernières lignes
// que le robot écrit (celles qu'on voyait dans un terminal) et les montre dans une page.
// Les lignes sont aussi écrites telles quelles sur la sortie du conteneur.
// Les mots de passe et jetons de session sont masqués avant d'être gardés.
package journal

import (
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

// MaxLignes : nombre de lignes gardées en mémoire (les plus anciennes sont oubliées).
const MaxLignes = 2000

// Ligne est une ligne du journal.
type Ligne struct {
	N     int       `json:"n"`
	Heure time.Time `json:"heure"`
	Texte string    `json:"texte"`
}

// Journal garde les dernières lignes. Il se branche comme un io.Writer.
type Journal struct {
	mu      sync.Mutex
	lignes  []Ligne // plus ancienne en premier
	suivant int     // numéro de la prochaine ligne
	reste   []byte  // début de ligne pas encore terminée
	secrets []string
	max     int
}

// New crée un journal vide.
func New() *Journal { return &Journal{max: MaxLignes, suivant: 1} }

var (
	reANSI = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	// Valeurs sensibles repérées par leur forme, au cas où le robot les écrirait.
	reSecret = regexp.MustCompile(`(?i)((?:password|passwd|mot de passe|bearer|authorization|gf-token-production|token|jeton)["']?\s*[:=]?\s*["']?(?:bearer\s+)?)[^\s"',;&]+`)
	reJWT    = regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]*`)
)

// MasquerValeur demande de cacher cette valeur (mot de passe, jeton) partout dans le journal.
// Les valeurs trop courtes sont ignorées pour ne pas masquer des mots courants.
func (j *Journal) MasquerValeur(v string) {
	if len(v) < 6 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, s := range j.secrets {
		if s == v {
			return
		}
	}
	j.secrets = append(j.secrets, v)
}

func (j *Journal) nettoyer(s string) string {
	s = reANSI.ReplaceAllString(s, "")
	s = strings.TrimRight(s, "\r")
	for _, v := range j.secrets {
		s = strings.ReplaceAll(s, v, "••••")
	}
	s = reJWT.ReplaceAllString(s, "••••")
	s = reSecret.ReplaceAllString(s, "${1}••••")
	return s
}

// Write garde les lignes complètes reçues. Ne renvoie jamais d'erreur.
func (j *Journal) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.reste = append(j.reste, p...)
	for {
		i := bytes.IndexByte(j.reste, '\n')
		if i < 0 {
			break
		}
		j.ajouterLocked(string(j.reste[:i]))
		j.reste = j.reste[i+1:]
	}
	if len(j.reste) > 16<<10 { // ligne sans fin : on la coupe
		j.ajouterLocked(string(j.reste))
		j.reste = nil
	}
	return len(p), nil
}

func (j *Journal) ajouterLocked(t string) {
	t = j.nettoyer(t)
	if strings.TrimSpace(t) == "" {
		return
	}
	if len(t) > 4000 {
		t = t[:4000] + "…"
	}
	j.lignes = append(j.lignes, Ligne{N: j.suivant, Heure: time.Now(), Texte: t})
	j.suivant++
	if len(j.lignes) > j.max {
		j.lignes = append([]Ligne(nil), j.lignes[len(j.lignes)-j.max:]...)
	}
}

// Depuis renvoie les lignes de numéro > n (toutes si n = 0).
func (j *Journal) Depuis(n int) []Ligne {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := []Ligne{}
	for _, l := range j.lignes {
		if l.N > n {
			out = append(out, l)
		}
	}
	return out
}

// Vider efface les lignes gardées (la numérotation continue).
func (j *Journal) Vider() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.lignes = nil
}

// Sortie renvoie un writer qui écrit à la fois dans w (le terminal du conteneur) et dans le journal.
func (j *Journal) Sortie(w io.Writer) io.Writer { return io.MultiWriter(w, j) }

type reponse struct {
	Lignes  []Ligne `json:"lignes"`
	Dernier int     `json:"dernier"`
}

// Routes ajoute les routes de l'onglet.
func (j *Journal) Routes(e *echo.Echo) {
	e.GET("/journal", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTMLBlob(http.StatusOK, pageHTML)
	})
	e.GET("/journal/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		n, _ := strconv.Atoi(c.QueryParam("depuis"))
		l := j.Depuis(n)
		d := n
		if len(l) > 0 {
			d = l[len(l)-1].N
		}
		return c.JSON(http.StatusOK, reponse{Lignes: l, Dernier: d})
	})
	e.POST("/journal/api/vider", func(c echo.Context) error {
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		j.Vider()
		return c.JSON(http.StatusOK, map[string]bool{"ok": true})
	})
}

// Dernieres copie uniquement la fin du journal déjà filtré, du plus récent au plus ancien.
func (j *Journal) Dernieres(n int) []Ligne {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Ligne, min(max(n, 0), len(j.lignes)))
	for i := range out {
		out[i] = j.lignes[len(j.lignes)-1-i]
	}
	return out
}
