package passage

import (
	"testing"
	"time"
)

func TestPassageUnique(t *testing.T) {
	done, manuel, reveil := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(done)
	controles := make(chan bool)
	go Boucle(done, manuel, reveil, time.Hour, func(force bool) {
		select {
		case controles <- force:
		case <-done:
		}
	})
	attendre := func(force bool) {
		t.Helper()
		select {
		case v := <-controles:
			if v != force {
				t.Fatalf("force = %v", v)
			}
		case <-time.After(time.Second):
			t.Fatal("contrôle absent")
		}
	}
	attendre(false)
	manuel <- struct{}{}
	select {
	case manuel <- struct{}{}:
		t.Fatal("second passage accepté pendant le premier")
	default:
	}
	attendre(true)
	reveil <- struct{}{}
	attendre(false)
}
