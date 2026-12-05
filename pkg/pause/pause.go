// Package pause : interrupteur « pause » du robot Bogam. Quand il est en pause, les tâches ne
// lancent plus rien de nouveau (comme pendant le sommeil) ; la surveillance des attaques de la
// tâche Défense continue. L'état est gardé dans le dossier de données (pause.json) : une pause
// reste en place après un redémarrage du conteneur, jusqu'à la reprise.
//
// Ce paquet ne fait rien dans le jeu.
package pause

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type fichier struct {
	EnPause bool      `json:"enPause"`
	Depuis  time.Time `json:"depuis,omitempty"`
	Par     string    `json:"par,omitempty"`
}

// Pause garde l'état de pause.
type Pause struct {
	mu   sync.RWMutex
	etat fichier
	path string
	now  func() time.Time
}

// New crée l'interrupteur (hors pause). dataDir est le dossier de données.
func New(dataDir string) *Pause {
	return &Pause{path: filepath.Join(dataDir, "pause.json"), now: time.Now}
}

// Charger relit l'état enregistré. Un fichier absent n'est pas une erreur (pas de pause).
func (p *Pause) Charger() error {
	b, err := os.ReadFile(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f fichier
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	p.mu.Lock()
	p.etat = f
	p.mu.Unlock()
	return nil
}

// EnPause dit si le robot est en pause.
func (p *Pause) EnPause() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.etat.EnPause
}

// Etat renvoie la pause, depuis quand et à la demande de qui (« par » est vide après un redémarrage
// sans pause enregistrée).
func (p *Pause) Etat() (enPause bool, depuis time.Time, par string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.etat.EnPause, p.etat.Depuis, p.etat.Par
}

// Mettre allume ou éteint la pause et l'enregistre. Il renvoie false si l'état était déjà celui
// demandé (rien n'est alors réécrit). Si l'enregistrement échoue, l'état en mémoire change quand
// même (la pause doit s'appliquer tout de suite) et l'erreur est renvoyée.
func (p *Pause) Mettre(pause bool, par string) (changed bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.etat.EnPause == pause {
		return false, nil
	}
	p.etat = fichier{EnPause: pause}
	if pause {
		p.etat.Depuis = p.now()
		p.etat.Par = par
	}
	b, err := json.MarshalIndent(p.etat, "", "  ")
	if err != nil {
		return true, err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return true, err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return true, err
	}
	return true, os.Rename(tmp, p.path)
}

// OuDort renvoie une fonction vraie quand le robot est en pause ou quand dort() l'est : c'est ce
// qu'on donne aux tâches à la place de la seule fonction du sommeil.
func (p *Pause) OuDort(dort func() bool) func() bool {
	return func() bool { return p.EnPause() || (dort != nil && dort()) }
}
