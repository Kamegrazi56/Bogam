package discord

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/labstack/echo/v4"
)

// Config est privée au service. Ne jamais la renvoyer en réponse HTTP.
type Config struct {
	Actif          bool   `json:"actif"`
	Token          string `json:"token"`
	SalonID        string `json:"salon"`
	ProprietaireID string `json:"proprietaire"`
}

var identifiant = regexp.MustCompile(`^[1-9][0-9]{16,19}$`)

func (cfg Config) valide() bool {
	return identifiant.MatchString(cfg.SalonID) && identifiant.MatchString(cfg.ProprietaireID) &&
		cfg.Token != "" && len(cfg.Token) <= 512 && !strings.ContainsAny(cfg.Token, " \t\r\n")
}

func sauver(chemin string, cfg Config) error {
	dir := filepath.Dir(chemin)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".discord-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	if fermeture := f.Close(); err == nil {
		err = fermeture
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), chemin)
}

// Reglages recharge et applique les réglages au démarrage puis après chaque
// écriture réussie. Le verrou sérialise les changements de session Discord.
func Reglages(e *echo.Echo, dir string, appliquer func(Config) func() string) {
	var mu sync.Mutex
	var cfg Config
	var etat func() string
	chemin := filepath.Join(dir, "discord.json")
	donnees, err := os.ReadFile(chemin)
	illisible := false
	if !errors.Is(err, os.ErrNotExist) {
		if err != nil || json.Unmarshal(donnees, &cfg) != nil || !cfg.valide() {
			log.Println("Discord désactivé. Configuration illisible.")
			cfg = Config{}
			illisible = true
		} else {
			etat = appliquer(cfg)
		}
	}
	handler := func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		r := c.Request()
		refuser := func(code int, msg string) error { return c.JSON(code, map[string]string{"error": msg}) }
		// Le serveur peut autoriser CORS pour d'autres routes.
		if origine := r.Header.Get("Origin"); origine != "" {
			u, err := url.Parse(origine)
			if err != nil || !strings.EqualFold(u.Host, r.Host) || (u.Scheme != "http" && u.Scheme != "https") {
				return refuser(403, "Origine refusée.")
			}
		}
		if r.Header.Get("X-Bogam") != "1" {
			return refuser(403, "Requête refusée.")
		}
		var suivant Config
		if r.Method == http.MethodPost {
			b, err := io.ReadAll(http.MaxBytesReader(c.Response(), r.Body, 4096))
			if err != nil || json.Unmarshal(b, &suivant) != nil {
				return refuser(400, "Données illisibles.")
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPost {
			suivant.Token = strings.TrimSpace(suivant.Token)
			suivant.SalonID = strings.TrimSpace(suivant.SalonID)
			suivant.ProprietaireID = strings.TrimSpace(suivant.ProprietaireID)
			if suivant.Token == "" {
				if cfg.Token != "" && (cfg.SalonID != suivant.SalonID || cfg.ProprietaireID != suivant.ProprietaireID) {
					return refuser(400, "Saisissez le jeton pour changer de salon ou de propriétaire.")
				}
				suivant.Token = cfg.Token
			}
			if !suivant.valide() {
				return refuser(400, "Vérifiez le jeton et les deux identifiants numériques Discord.")
			}
			if suivant != cfg {
				if sauver(chemin, suivant) != nil {
					return refuser(500, "Enregistrement Discord impossible. Les réglages précédents sont conservés.")
				}
				cfg = suivant
				illisible = false
				etat = appliquer(cfg)
			}
		}
		statut := "Non configuré"
		if illisible {
			statut = "Configuration illisible"
		} else if etat != nil {
			statut = etat()
		} else if cfg.Token != "" {
			statut = "Désactivé"
		}
		return c.JSON(200, map[string]any{"actif": cfg.Actif, "salon": cfg.SalonID, "proprietaire": cfg.ProprietaireID, "jetonEnregistre": cfg.Token != "", "etat": statut})
	}
	e.GET("/compte/discord", handler)
	e.POST("/compte/discord", handler)
}
