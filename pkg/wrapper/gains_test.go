package wrapper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/gains"
	"github.com/stretchr/testify/require"
)

func avecGains(t *testing.T, b *OGame) {
	b.historique = gains.Nouveau(t.TempDir())
	cle := "jeu/42"
	b.accountKey.Store(&cle)
	b.zoneGains.Store(time.FixedZone("OGT", 3600))
}

func TestGainsExpeditionsHTTP(t *testing.T) {
	brut := `<div class="rawMessageData" data-raw-technologiesgained='{"202":{"amount":21},"203":{"amount":42},"1":{"amount":99}}' data-raw-resourcesgained='{"darkMatter":53,"metal":468}'></div>`
	page1 := pageMessagesExpe(t, 2, messageExpe("01.03.2024 00:01:00", butinExpe("metal", "468", "darkmatter", "53")+brut))
	page2 := pageMessagesExpe(t, 2, strings.Replace(messageExpe("29.02.2024 23:59:59", butinExpe("crystal", "71", "deuterium", "9")), `data-msg-id="1"`, `data-msg-id="2"`, 1))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("action") != "getMessagesList" || r.FormValue("activeSubTab") != "22" {
			t.Error("lecture inattendue")
			return
		}
		if r.FormValue("messagePage") == "1" {
			w.Write(page1)
		} else {
			w.Write(page2)
		}
	}))
	defer srv.Close()
	b := newTestBotForHTTP(t, srv.URL)
	avecGains(t, b)
	require.NoError(t, b.ActualiserGains())
	require.NoError(t, b.ActualiserGains())
	v, err := b.VueGains()
	require.NoError(t, err)
	require.Equal(t, gains.Butin{"metal": 468, "darkmatter": 53, "202": 21, "203": 42}, v.Jours["2024-03-01"][0])
	require.Equal(t, gains.Butin{"crystal": 71, "deuterium": 9}, v.Jours["2024-02-29"][0])
}

func TestGainsOrionRecompensesSeules(t *testing.T) {
	carte := func(texte string) []byte {
		return []byte(`<div id="orionMission"><div class="anomalyMission" data-space-object-id="123">Métal 99<div class="missionCompletedRewards">` + texte + `</div>Flottes Croiseur 77</div></div>`)
	}
	butin := gains.Butin{}
	lireButinOrion(carte("Cristal 5.410 Antimatière 753 Grand transporteur : 212 Éclaireur 3"), 123, butin)
	require.Equal(t, gains.Butin{"crystal": 5410, "darkmatter": 753, "203": 212, "219": 3}, butin)
	butin = gains.Butin{}
	lireButinOrion(carte("Cristal 233 Métal 3.1M"), 123, butin)
	require.Empty(t, butin)
}
