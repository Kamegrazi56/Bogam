// Package pause : interrupteur « pause » du robot Bogam. Quand il est en pause, les tâches ne
// lancent plus rien de nouveau (comme pendant le sommeil) ; la surveillance des attaques de la
// tâche Défense continue. L'état est gardé dans le dossier de données (pause.json) : une pause
// reste en place après un redémarrage du conteneur, jusqu'à la reprise.
//
// Une pause peut avoir une durée : elle se termine alors toute seule (voir Lancer). Sans durée,
// elle dure jusqu'à la reprise.
//
// Ce paquet ne fait rien dans le jeu.
package pause

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type fichier struct {
	EnPause bool      `json:"enPause"`
	Depuis  time.Time `json:"depuis,omitempty"`
	Par     string    `json:"par,omitempty"`
	// Jusqua : fin de la pause (heure locale du conteneur). Zéro = pas de fin, jusqu'à la reprise.
	Jusqua time.Time `json:"jusqua,omitempty"`
}

// expiree dit si la pause avait une fin et que cette fin est passée.
func (f fichier) expiree(now time.Time) bool {
	return f.EnPause && !f.Jusqua.IsZero() && !now.Before(f.Jusqua)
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

// Lancer termine les pauses avec durée à l'heure dite, jusqu'à l'arrêt de done. Sans lui, EnPause
// rend déjà la bonne réponse ; Lancer met à jour le fichier et écrit la ligne du journal.
func (p *Pause) Lancer(done <-chan struct{}) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		p.Controler()
		select {
		case <-done:
			return
		case <-t.C:
		}
	}
}

// Controler termine la pause si sa durée est écoulée.
func (p *Pause) Controler() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.etat.expiree(p.now()) {
		return
	}
	p.etat = fichier{}
	if err := p.ecrire(); err != nil {
		log.Println("Pause : fin de la pause non enregistrée :", err)
	}
	log.Println("Pause : la durée est écoulée, le robot repart.")
}

// EnPause dit si le robot est en pause (une pause dont la durée est écoulée ne compte plus).
func (p *Pause) EnPause() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.etat.EnPause && !p.etat.expiree(p.now())
}

// Etat renvoie la pause, depuis quand et à la demande de qui (« par » est vide après un redémarrage
// sans pause enregistrée).
func (p *Pause) Etat() (enPause bool, depuis time.Time, par string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.etat.EnPause && !p.etat.expiree(p.now()), p.etat.Depuis, p.etat.Par
}

// Fin donne l'heure où la pause en cours se termine toute seule ; zéro si elle n'a pas de fin
// (ou s'il n'y a pas de pause).
func (p *Pause) Fin() time.Time {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.etat.EnPause || p.etat.expiree(p.now()) {
		return time.Time{}
	}
	return p.etat.Jusqua
}

// Mettre allume ou éteint la pause et l'enregistre. duree > 0 donne une pause qui se termine
// toute seule ; 0 = jusqu'à la reprise (la durée est ignorée quand pause est faux). Un nouvel appel
// remplace la pause en cours. Il renvoie false seulement si l'état était déjà celui demandé : pas de
// pause quand il n'y en a pas, ou pause sans fin quand il y en a déjà une. Si l'enregistrement
// échoue, l'état en mémoire change quand même (la pause doit s'appliquer tout de suite) et l'erreur
// est renvoyée.
func (p *Pause) Mettre(pause bool, par string, duree time.Duration) (changed bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	actuelle := p.etat.EnPause && !p.etat.expiree(now)
	if !pause {
		if !actuelle {
			p.etat = fichier{} // une pause terminée mais pas encore nettoyée disparaît
			return false, nil
		}
		p.etat = fichier{}
		return true, p.ecrire()
	}
	if duree <= 0 && actuelle && p.etat.Jusqua.IsZero() {
		return false, nil
	}
	p.etat = fichier{EnPause: true, Depuis: now, Par: par}
	if duree > 0 {
		p.etat.Jusqua = now.Add(duree)
	}
	return true, p.ecrire()
}

// ecrire enregistre l'état (le verrou est tenu par l'appelant).
func (p *Pause) ecrire() error {
	b, err := json.MarshalIndent(p.etat, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

// OuDort renvoie une fonction vraie quand le robot est en pause ou quand dort() l'est : c'est ce
// qu'on donne aux tâches à la place de la seule fonction du sommeil.
func (p *Pause) OuDort(dort func() bool) func() bool {
	return func() bool { return p.EnPause() || (dort != nil && dort()) }
}
