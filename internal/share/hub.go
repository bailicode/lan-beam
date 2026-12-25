package share

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// PeerInfo describes a connected browser client.
type PeerInfo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	IP          string    `json:"ip"`
	ConnectedAt time.Time `json:"connectedAt"`
}

// Client represents a single SSE subscriber.
type Client struct {
	Info       PeerInfo
	ch         chan []byte
	isLoopback bool
	isHost     bool
}

// Events returns the read-only SSE event channel.
func (c *Client) Events() <-chan []byte {
	return c.ch
}

// Hub manages SSE subscribers and broadcasts real-time events.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client
	closed  bool
}

// NewHub constructs an empty Hub.
func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*Client),
	}
}

func randomID(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Register adds a new non-host SSE client and returns it.
func (h *Hub) Register(name, ip string) *Client {
	return h.RegisterWithRole(name, ip, false)
}

// RegisterWithRole adds a new SSE client marked as host or remote and returns it.
func (h *Hub) RegisterWithRole(name, ip string, isHost bool) *Client {
	if name == "" {
		name = "Device"
	}
	parsedIP := net.ParseIP(strings.TrimSpace(ip))
	c := &Client{
		Info: PeerInfo{
			ID:          randomID(8),
			Name:        name,
			IP:          ip,
			ConnectedAt: time.Now(),
		},
		ch:         make(chan []byte, 64),
		isLoopback: parsedIP != nil && parsedIP.IsLoopback(),
		isHost:     isHost,
	}
	h.mu.Lock()
	if h.closed {
		close(c.ch)
	} else {
		h.clients[c.Info.ID] = c
	}
	h.mu.Unlock()
	return c
}

// Unregister removes and closes a client channel.
func (h *Hub) Unregister(id string) {
	h.mu.Lock()
	c, ok := h.clients[id]
	if ok {
		delete(h.clients, id)
		close(c.ch)
	}
	h.mu.Unlock()
}

// Rename updates a connected peer's display name.
func (h *Hub) Rename(id, name string) bool {
	if name == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.clients[id]
	if !ok {
		return false
	}
	c.Info.Name = name
	return true
}

// Peers returns a snapshot of connected peers sorted by connection time.
func (h *Hub) Peers() []PeerInfo {
	h.mu.RLock()
	peers := make([]PeerInfo, 0, len(h.clients))
	for _, c := range h.clients {
		peers = append(peers, c.Info)
	}
	h.mu.RUnlock()
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].ConnectedAt.Before(peers[j].ConnectedAt)
	})
	return peers
}

// Broadcast sends an SSE event to all connected clients without blocking on slow receivers.
func (h *Hub) Broadcast(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	h.mu.RLock()
	for _, c := range h.clients {
		select {
		case c.ch <- frame:
		default:
			// Drop frame for slow client so others stay real-time
		}
	}
	h.mu.RUnlock()
}

// BroadcastHostOnly sends an SSE event exclusively to authorized host clients.
func (h *Hub) BroadcastHostOnly(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	h.mu.RLock()
	for _, c := range h.clients {
		if !c.isHost {
			continue
		}
		select {
		case c.ch <- frame:
		default:
		}
	}
	h.mu.RUnlock()
}

// PeerByID looks up an active SSE peer by ID.
func (h *Hub) PeerByID(id string) (PeerInfo, bool) {
	if id == "" {
		return PeerInfo{}, false
	}
	h.mu.RLock()
	c, ok := h.clients[id]
	var info PeerInfo
	if ok {
		info = c.Info
	}
	h.mu.RUnlock()
	return info, ok
}

// SendToPeer delivers an SSE event strictly to one target peer ID.
// Returns false if the target peer is offline or the hub is closed.
func (h *Hub) SendToPeer(targetID, event string, payload any) bool {
	if targetID == "" {
		return false
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return false
	}
	c, ok := h.clients[targetID]
	if !ok {
		return false
	}
	select {
	case c.ch <- frame:
		return true
	default:
		return false
	}
}

// PeerNameByIP returns the display name of the most recently connected peer with ip.
func (h *Hub) PeerNameByIP(ip string) string {
	target := strings.TrimSpace(ip)
	if target == "" {
		return ""
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	var latest time.Time
	name := ""
	for _, c := range h.clients {
		if c.Info.IP == target && strings.TrimSpace(c.Info.Name) != "" {
			if name == "" || c.Info.ConnectedAt.After(latest) {
				latest = c.Info.ConnectedAt
				name = c.Info.Name
			}
		}
	}
	return name
}

// BroadcastAndDisconnectRemote delivers an SSE event to all connected clients,
// disconnecting non-loopback clients after enqueueing while keeping loopback host clients
// and the Hub itself open for future reconnects.
func (h *Hub) BroadcastAndDisconnectRemote(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	for id, c := range h.clients {
		if !c.isLoopback {
			select {
			case c.ch <- frame:
			default:
				select {
				case <-c.ch:
				default:
				}
				select {
				case c.ch <- frame:
				default:
				}
			}
			close(c.ch)
			delete(h.clients, id)
		} else {
			select {
			case c.ch <- frame:
			default:
			}
		}
	}
	h.mu.Unlock()
	h.Broadcast("peers", h.Peers())
}

// Close disconnects all active SSE clients.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	for id, c := range h.clients {
		close(c.ch)
		delete(h.clients, id)
	}
	h.mu.Unlock()
}
