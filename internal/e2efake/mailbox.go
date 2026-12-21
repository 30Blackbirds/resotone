package e2efake

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Mail is one received message, decoded.
type Mail struct {
	To       string    `json:"to"`
	Subject  string    `json:"subject"`
	Body     string    `json:"body"`
	Links    []string  `json:"links"`
	Received time.Time `json:"received"`
}

// Mailbox keeps every mail the sink received, in order of arrival.
type Mailbox struct {
	mu    sync.Mutex
	mails []Mail
	now   func() time.Time
}

// NewMailbox returns an empty mailbox.
func NewMailbox() *Mailbox { return &Mailbox{now: time.Now} }

var linkPattern = regexp.MustCompile(`https?://[^\s<>"]+`)

// Add stores a mail, with the links its body holds.
func (b *Mailbox) Add(to, subject, body string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.mails = append(b.mails, Mail{
		To:       strings.ToLower(to),
		Subject:  subject,
		Body:     body,
		Links:    linkPattern.FindAllString(body, -1),
		Received: b.now(),
	})
}

// For returns the mails sent to an address, oldest first.
func (b *Mailbox) For(to string) []Mail {
	to = strings.ToLower(to)
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Mail{}
	for _, m := range b.mails {
		if m.To == to {
			out = append(out, m)
		}
	}
	return out
}

// ServeHTTP answers GET /mail?to=<address> with that address's mails as JSON.
func (b *Mailbox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	to := r.URL.Query().Get("to")
	if r.Method != http.MethodGet || to == "" {
		http.Error(w, "GET /mail?to=<address>", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(b.For(to))
}
