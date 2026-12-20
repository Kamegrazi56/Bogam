// Package passage sérialise les contrôles périodiques et les demandes des réglages.
package passage

import "time"

// Boucle garde la cadence automatique et les réveils du coordinateur.
// Seul un clic accepté pendant l'attente avance le contrôle. Aucun clic
// n'est mis en file pendant une action, même si celle-ci prend du temps.
func Boucle(done, manuel, reveil <-chan struct{}, intervalle time.Duration, controler func(bool)) {
	tick := time.NewTicker(intervalle)
	defer tick.Stop()
	force := false
	for {
		select {
		case <-done:
			return
		default:
		}
		controler(force)
		force = false
		select {
		case <-done:
			return
		case <-manuel:
			force = true
		case <-tick.C:
		case <-reveil:
		}
	}
}
