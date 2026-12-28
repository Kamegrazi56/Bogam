package gains

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGainsHistorique(t *testing.T) {
	dir := t.TempDir()
	h := Nouveau(dir)
	d := "2028-02-29"
	lot := []Recu{{1, d, Butin{"metal": 100, "202": 1}}, {2, d, Butin{"metal": 15}}, {3, "2028-03-01", Butin{"darkmatter": 55}}}
	require.NoError(t, h.Enregistrer("A", Expedition, lot, "2028-03-01 01:00:00"))
	h = Nouveau(dir)
	require.NoError(t, h.Enregistrer("A", Expedition, lot, ""))
	avant, err := h.Vue("A", time.Now())
	require.NoError(t, err)
	require.NoError(t, h.Enregistrer("A", Orion, []Recu{{1, d, Butin{"metal": 41}}, {1, "2028-03-01", Butin{"metal": 41}}}, ""))
	require.Nil(t, avant.Jours[d][Orion])
	autre, err := h.Vue("B", time.Now())
	require.NoError(t, err)
	require.Empty(t, autre.Jours)
	v, err := h.Vue("A", time.Now())
	require.NoError(t, err)
	require.Equal(t, "2028-03-01 01:00:00", v.Lecture)
	require.Equal(t, Jour{{"metal": 115, "202": 1}, {"metal": 41}}, v.Jours[d])
	require.Equal(t, Jour{{"darkmatter": 55}, nil}, v.Jours["2028-03-01"])
	fichiers, _ := filepath.Glob(filepath.Join(dir, "gains", "*.json"))
	require.Len(t, fichiers, 1)
	require.NoError(t, os.WriteFile(fichiers[0], []byte("{"), 0600))
	require.Error(t, Nouveau(dir).Enregistrer("A", Expedition, lot, ""))
	contenu, err := os.ReadFile(fichiers[0])
	require.NoError(t, err)
	require.Equal(t, "{", string(contenu))
}

func TestGainsCollectesSimultanees(t *testing.T) {
	h := Nouveau(t.TempDir())
	const jour = "2028-03-01"
	resultats := make(chan error, 2)
	for _, source := range []int{Orion, Expedition} {
		go func() {
			for id := int64(1); id <= 5; id++ {
				if err := h.Enregistrer("A", source, []Recu{{id, jour, Butin{"metal": 10}}}, ""); err != nil {
					resultats <- err
					return
				}
				v, err := h.Vue("A", time.Now())
				if err == nil {
					_, err = json.Marshal(v)
				}
				if err != nil {
					resultats <- err
					return
				}
			}
			resultats <- nil
		}()
	}
	for range 2 {
		require.NoError(t, <-resultats)
	}
	v, err := h.Vue("A", time.Now())
	require.NoError(t, err)
	require.Equal(t, Jour{{"metal": 50}, {"metal": 50}}, v.Jours[jour])
}
