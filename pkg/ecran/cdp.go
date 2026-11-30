package ecran

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// cdp est un petit client du protocole de pilotage de Chromium (DevTools) sur une page.
type cdp struct {
	conn    *websocket.Conn
	wmu     sync.Mutex
	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan reponse
	onEvent func(method string, params json.RawMessage)
	done    chan struct{}
}

type reponse struct {
	Result json.RawMessage
	Err    error
}

type message struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func ouvrirCDP(ctx context.Context, url string, onEvent func(string, json.RawMessage)) (*cdp, error) {
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := d.DialContext(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(64 << 20) // une image peut peser plusieurs Mo
	c := &cdp{conn: conn, pending: map[int64]chan reponse{}, onEvent: onEvent, done: make(chan struct{})}
	go c.lire()
	return c, nil
}

func (c *cdp) lire() {
	defer close(c.done)
	for {
		var m message
		if err := c.conn.ReadJSON(&m); err != nil {
			c.mu.Lock()
			for id, ch := range c.pending {
				ch <- reponse{Err: errors.New("connexion au navigateur perdue")}
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		if m.ID == 0 {
			if c.onEvent != nil && m.Method != "" {
				c.onEvent(m.Method, m.Params)
			}
			continue
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Error != nil {
			ch <- reponse{Err: fmt.Errorf("%s", m.Error.Message)}
		} else {
			ch <- reponse{Result: m.Result}
		}
	}
}

// appeler envoie une commande et attend sa réponse.
func (c *cdp) appeler(method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan reponse, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	c.wmu.Lock()
	err := c.conn.WriteJSON(map[string]any{"id": id, "method": method, "params": params})
	c.wmu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case r := <-ch:
		return r.Result, r.Err
	case <-time.After(15 * time.Second):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, errors.New("le navigateur ne répond pas")
	case <-c.done:
		return nil, errors.New("connexion au navigateur perdue")
	}
}

func (c *cdp) fermer() { _ = c.conn.Close() }
