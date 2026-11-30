package ecran

import (
	"encoding/json"
	"strings"
)

// Ce que la page envoie au navigateur : clic, molette, touche, collage.
type saisie struct {
	T      string  `json:"t"` // mouse | wheel | key | paste
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Button string  `json:"button"`
	Clics  int     `json:"clicks"`
	DX     float64 `json:"dx"`
	DY     float64 `json:"dy"`
	Key    string  `json:"key"`
	Code   string  `json:"code"`
	Mods   int     `json:"mods"` // alt=1 ctrl=2 meta=4 shift=8
	Text   string  `json:"text"`
}

const (
	largeur = 1280
	hauteur = 720
)

var codesTouches = map[string]int{
	"Backspace": 8, "Tab": 9, "Enter": 13, "Escape": 27, " ": 32, "PageUp": 33, "PageDown": 34,
	"End": 35, "Home": 36, "ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40,
	"Delete": 46,
}

var boutons = map[string]bool{"left": true, "middle": true, "right": true, "none": true}

func borne(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// versCommande traduit une saisie en commande Chromium. ok=false : saisie ignorée.
func (s saisie) versCommande() (method string, params map[string]any, ok bool) {
	mods := s.Mods & 15
	switch s.T {
	case "mouse":
		types := map[string]string{"mousePressed": "mousePressed", "mouseReleased": "mouseReleased", "mouseMoved": "mouseMoved"}
		t, bon := types[s.Type]
		if !bon || !boutons[s.Button] {
			return "", nil, false
		}
		clics := s.Clics
		if clics < 0 || clics > 3 {
			clics = 1
		}
		return "Input.dispatchMouseEvent", map[string]any{
			"type": t, "x": borne(s.X, 0, largeur), "y": borne(s.Y, 0, hauteur),
			"button": s.Button, "clickCount": clics, "modifiers": mods,
		}, true
	case "wheel":
		return "Input.dispatchMouseEvent", map[string]any{
			"type": "mouseWheel", "x": borne(s.X, 0, largeur), "y": borne(s.Y, 0, hauteur),
			"deltaX": borne(s.DX, -2000, 2000), "deltaY": borne(s.DY, -2000, 2000), "modifiers": mods,
		}, true
	case "key":
		if (s.Type != "keyDown" && s.Type != "keyUp") || s.Key == "" || len(s.Key) > 32 || len(s.Code) > 32 {
			return "", nil, false
		}
		p := map[string]any{"key": s.Key, "code": s.Code, "modifiers": mods}
		vk, special := codesTouches[s.Key]
		if !special && len([]rune(s.Key)) == 1 {
			r := []rune(strings.ToUpper(s.Key))[0]
			if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				vk = int(r)
			}
		}
		if vk != 0 {
			p["windowsVirtualKeyCode"] = vk
		}
		printable := len([]rune(s.Key)) == 1 && mods&(1|2|4) == 0 // sans Alt/Ctrl/Méta
		switch {
		case s.Type == "keyUp":
			p["type"] = "keyUp"
		case printable:
			p["type"], p["text"] = "keyDown", s.Key
		case s.Key == "Enter" && mods&(1|2|4) == 0:
			p["type"], p["text"] = "keyDown", "\r"
		default:
			p["type"] = "rawKeyDown"
		}
		if s.Type == "keyDown" && mods&(2|4) != 0 && strings.EqualFold(s.Key, "a") {
			p["commands"] = []string{"selectAll"}
		}
		return "Input.dispatchKeyEvent", p, true
	case "paste":
		if s.Text == "" || len(s.Text) > 4096 {
			return "", nil, false
		}
		return "Input.insertText", map[string]any{"text": s.Text}, true
	}
	return "", nil, false
}

func decoderSaisie(b []byte) (saisie, bool) {
	var s saisie
	if len(b) > 8192 || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	return s, true
}
