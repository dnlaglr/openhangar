package pty

import (
	"crypto/rand"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const ticketTTL = 30 * time.Second

type Service struct {
	mu      sync.Mutex
	tickets map[string]ticket
}

type ticket struct {
	terminalID string
	expires    time.Time
}

func NewService() *Service {
	return &Service{tickets: map[string]ticket{}}
}

func (s *Service) Open() (terminalID, secret string) {
	terminalID, secret = rand.Text(), rand.Text()
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	for k, t := range s.tickets {
		if now.After(t.expires) {
			delete(s.tickets, k)
		}
	}
	s.tickets[secret] = ticket{terminalID: terminalID, expires: now.Add(ticketTTL)}

	return terminalID, secret
}

func (s *Service) redeem(secret, terminalID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.tickets[secret]
	delete(s.tickets, secret)

	return ok && t.terminalID == terminalID && time.Now().Before(t.expires)
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.redeem(r.URL.Query().Get("ticket"), r.PathValue("id")) {
		http.Error(w, "invalid ticket", http.StatusUnauthorized)
		return
	}

	// Origin is enforced by the API CORS middleware
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()

	// TODO: Replace the echo with a real PTY in the Windows runtime spike
	ctx := r.Context()
	for {
		typ, msg, err := conn.Read(ctx)
		if err != nil {
			return
		}

		if err := conn.Write(ctx, typ, msg); err != nil {
			return
		}
	}
}
