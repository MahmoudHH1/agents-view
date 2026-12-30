package control

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	defaultApprovalTimeout = 90 * time.Second
	minApprovalTimeout     = 5 * time.Second
	maxApprovalTimeout     = 300 * time.Second
)

// ApprovalItem represents a pending interactive tool approval request from a coding agent.
type ApprovalItem struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	Tool      string    `json:"tool"`
	Summary   string    `json:"summary"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ApprovalDecision represents the outcome of an interactive approval request.
type ApprovalDecision struct {
	ID       string `json:"id"`
	Decision string `json:"decision"` // "allow", "deny", "timeout"
	Message  string `json:"message,omitempty"`
}

type pendingApproval struct {
	item ApprovalItem
	ch   chan ApprovalDecision
}

// ApprovalBroker coordinates interactive PermissionRequest hook calls with UI/API decisions.
type ApprovalBroker struct {
	mu       sync.Mutex
	seq      uint64
	pending  map[string]*pendingApproval
	onChange func([]ApprovalItem)
}

// NewApprovalBroker creates an ApprovalBroker that invokes onChange whenever the pending set changes.
func NewApprovalBroker(onChange func([]ApprovalItem)) *ApprovalBroker {
	return &ApprovalBroker{
		pending:  make(map[string]*pendingApproval),
		onChange: onChange,
	}
}

// Request registers an approval request and blocks until Resolve is called, timeout expires,
// or ctx is cancelled. It always removes the request and notifies onChange before returning.
func (b *ApprovalBroker) Request(ctx context.Context, item ApprovalItem, timeout time.Duration) ApprovalDecision {
	if ctx == nil {
		ctx = context.Background()
	}

	timeout = clampApprovalTimeout(timeout)
	now := time.Now().UTC()
	item.CreatedAt = now
	item.ExpiresAt = now.Add(timeout)

	pa := &pendingApproval{
		ch: make(chan ApprovalDecision, 1),
	}

	b.mu.Lock()
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		item.ID = b.nextIDLocked(now)
	} else if _, exists := b.pending[item.ID]; exists {
		item.ID = fmt.Sprintf("%s-%s", item.ID, b.nextIDLocked(now))
	}
	pa.item = item
	b.pending[item.ID] = pa
	snapshot := b.snapshotLocked()
	b.mu.Unlock()

	b.notify(snapshot)

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var timeoutDecision ApprovalDecision
	select {
	case dec := <-pa.ch:
		return dec
	case <-timer.C:
		timeoutDecision = ApprovalDecision{
			ID:       item.ID,
			Decision: "timeout",
			Message:  "Approval request timed out",
		}
	case <-ctx.Done():
		timeoutDecision = ApprovalDecision{
			ID:       item.ID,
			Decision: "timeout",
			Message:  "Approval request cancelled",
		}
	}

	// Clean up if not already resolved concurrently.
	b.mu.Lock()
	if cur, exists := b.pending[item.ID]; exists && cur == pa {
		delete(b.pending, item.ID)
		snapshot = b.snapshotLocked()
		b.mu.Unlock()
		b.notify(snapshot)
		return timeoutDecision
	}
	b.mu.Unlock()

	// Resolve already removed the entry and queued a decision on pa.ch.
	select {
	case dec := <-pa.ch:
		return dec
	default:
		return timeoutDecision
	}
}

// Resolve delivers an "allow" or "deny" decision to a waiting Request, removes it from the
// pending set, and notifies onChange. Returns (decision, true) if the ID was pending.
func (b *ApprovalBroker) Resolve(id, decision, message string) (ApprovalDecision, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ApprovalDecision{}, false
	}

	norm := normalizeApprovalDecision(decision)
	dec := ApprovalDecision{
		ID:       id,
		Decision: norm,
		Message:  strings.TrimSpace(message),
	}

	b.mu.Lock()
	pa, exists := b.pending[id]
	if !exists {
		b.mu.Unlock()
		return ApprovalDecision{}, false
	}
	delete(b.pending, id)
	pa.ch <- dec
	snapshot := b.snapshotLocked()
	b.mu.Unlock()

	b.notify(snapshot)
	return dec, true
}

// Pending returns a copy of all active pending approvals sorted oldest first.
func (b *ApprovalBroker) Pending() []ApprovalItem {
	b.mu.Lock()
	snapshot := b.snapshotLocked()
	b.mu.Unlock()
	return snapshot
}

func (b *ApprovalBroker) nextIDLocked(now time.Time) string {
	for {
		b.seq++
		id := fmt.Sprintf("apr-%d-%d", now.UnixMilli(), b.seq)
		if _, exists := b.pending[id]; !exists {
			return id
		}
	}
}

func (b *ApprovalBroker) snapshotLocked() []ApprovalItem {
	items := make([]ApprovalItem, 0, len(b.pending))
	for _, pa := range b.pending {
		items = append(items, pa.item)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		return items[i].ID < items[j].ID
	})
	return items
}

func (b *ApprovalBroker) notify(items []ApprovalItem) {
	if b.onChange != nil {
		b.onChange(items)
	}
}

func clampApprovalTimeout(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultApprovalTimeout
	}
	if d < minApprovalTimeout {
		return minApprovalTimeout
	}
	if d > maxApprovalTimeout {
		return maxApprovalTimeout
	}
	return d
}

func normalizeApprovalDecision(decision string) string {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "allow", "approve", "approved", "yes", "true":
		return "allow"
	default:
		return "deny"
	}
}
