package recherches

import "time"

// ConfigurerTest règle l'horloge et la pause entre planètes pour les tests d'intégration externes.
func ConfigurerTest(t *Tache, local func() time.Time, pause func(time.Duration)) {
	t.local = local
	t.pause = pause
}
