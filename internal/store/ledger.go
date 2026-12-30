package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	ledgerRetentionDays = 30
	ledgerMinChartDays  = 7
	ledgerFlushDebounce = 5 * time.Second
	ledgerDateLayout    = "2006-01-02"
)

type agentLedgerWatermark struct {
	Tokens      int64   `json:"tokens"`
	CacheRead   int64   `json:"cache_read"`
	CostUSD     float64 `json:"cost_usd"`
	FilesEdited int     `json:"files_edited"`
	LastDay     string  `json:"last_day,omitempty"`
}

type ledgerDiskState struct {
	Version int                              `json:"version"`
	Days    map[string]model.DailySpendPoint `json:"days"`
	Agents  map[string]agentLedgerWatermark  `json:"agents,omitempty"`
}

// SpendLedger tracks daily cumulative fleet spend, tokens, cache reads, errors, and edited files
// over a rolling 30-day window with optional debounced atomic JSON persistence.
type SpendLedger struct {
	mu           sync.Mutex
	days         map[string]model.DailySpendPoint
	watermarks   map[string]agentLedgerWatermark
	seenErrIDs   map[string]string // eventID -> YYYY-MM-DD
	filePath     string
	dirty        bool
	lastWrite    time.Time
	flushTimer   *time.Timer
	debounceDur  time.Duration
}

func newSpendLedger() *SpendLedger {
	return &SpendLedger{
		days:        make(map[string]model.DailySpendPoint),
		watermarks:  make(map[string]agentLedgerWatermark),
		seenErrIDs:  make(map[string]string),
		debounceDur: ledgerFlushDebounce,
	}
}

// SetFile configures optional JSON persistence for the spend ledger.
// If the file already exists, historical daily spend and agent watermarks are loaded immediately.
func (l *SpendLedger) SetFile(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.flushTimer != nil {
		l.flushTimer.Stop()
		l.flushTimer = nil
	}
	l.filePath = path
	if path == "" {
		return nil
	}

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(raw) == 0 {
		return nil
	}

	var disk ledgerDiskState
	if err := json.Unmarshal(raw, &disk); err != nil {
		return err
	}
	for k, pt := range disk.Days {
		if pt.Date == "" {
			pt.Date = k
		}
		if existing, ok := l.days[pt.Date]; ok {
			existing.Tokens += pt.Tokens
			existing.CacheRead += pt.CacheRead
			existing.CostUSD += pt.CostUSD
			existing.ErrorCount += pt.ErrorCount
			existing.FilesEdited += pt.FilesEdited
			l.days[pt.Date] = existing
		} else {
			l.days[pt.Date] = pt
		}
	}
	for id, wm := range disk.Agents {
		prev := l.watermarks[id]
		if wm.Tokens > prev.Tokens {
			prev.Tokens = wm.Tokens
		}
		if wm.CacheRead > prev.CacheRead {
			prev.CacheRead = wm.CacheRead
		}
		if wm.CostUSD > prev.CostUSD {
			prev.CostUSD = wm.CostUSD
		}
		if wm.FilesEdited > prev.FilesEdited {
			prev.FilesEdited = wm.FilesEdited
		}
		if wm.LastDay > prev.LastDay {
			prev.LastDay = wm.LastDay
		}
		l.watermarks[id] = prev
	}

	l.pruneOldLocked(time.Now())
	return nil
}

// Observe records cumulative per-agent deltas and unique error events from a FleetSnapshot.
// Demo agents and demo events are excluded from spend persistence.
func (l *SpendLedger) Observe(snap model.FleetSnapshot) {
	now := snap.Timestamp
	if now.IsZero() {
		now = time.Now()
	}
	todayKey := now.Format(ledgerDateLayout)

	l.mu.Lock()
	defer l.mu.Unlock()

	demoAgents := make(map[string]struct{})
	changed := false

	for _, ag := range snap.Agents {
		if ag.Demo || ag.Source == "demo" {
			demoAgents[ag.ID] = struct{}{}
			continue
		}
		if ag.ID == "" {
			continue
		}
		wm := l.watermarks[ag.ID]
		curTok := ag.Tokens.Total()
		curCache := ag.Tokens.CacheRead
		curCost := ag.EstimatedCost
		curFiles := len(ag.TouchedFiles)

		var dTok, dCache int64
		var dCost float64
		var dFiles int

		if curTok > wm.Tokens {
			dTok = curTok - wm.Tokens
			wm.Tokens = curTok
		}
		if curCache > wm.CacheRead {
			dCache = curCache - wm.CacheRead
			wm.CacheRead = curCache
		}
		if curCost > wm.CostUSD {
			dCost = curCost - wm.CostUSD
			wm.CostUSD = curCost
		}
		if curFiles > wm.FilesEdited {
			dFiles = curFiles - wm.FilesEdited
			wm.FilesEdited = curFiles
		}

		if dTok > 0 || dCache > 0 || dCost > 0 || dFiles > 0 {
			wm.LastDay = todayKey
			l.watermarks[ag.ID] = wm

			pt := l.days[todayKey]
			pt.Date = todayKey
			pt.Tokens += dTok
			pt.CacheRead += dCache
			pt.CostUSD += dCost
			pt.FilesEdited += dFiles
			l.days[todayKey] = pt
			changed = true
		}
	}

	cutoffKey := dayStart(now).AddDate(0, 0, -(ledgerRetentionDays - 1)).Format(ledgerDateLayout)
	for _, ev := range snap.Events {
		if ev.Source == "demo" {
			continue
		}
		if _, isDemo := demoAgents[ev.AgentID]; isDemo {
			continue
		}
		isErr := ev.Type == "error" || (ev.ExitCode != nil && *ev.ExitCode != 0)
		if !isErr || ev.ID == "" {
			continue
		}
		if _, seen := l.seenErrIDs[ev.ID]; seen {
			continue
		}
		evDay := todayKey
		if !ev.Timestamp.IsZero() {
			evDay = ev.Timestamp.Format(ledgerDateLayout)
		}
		if evDay < cutoffKey {
			continue
		}
		l.seenErrIDs[ev.ID] = evDay
		pt := l.days[evDay]
		pt.Date = evDay
		pt.ErrorCount++
		l.days[evDay] = pt
		changed = true
	}

	if l.pruneOldLocked(now) {
		changed = true
	}

	if changed && l.filePath != "" {
		l.dirty = true
		l.scheduleOrFlushLocked(time.Now())
	}
}

// Digest returns aggregated today, 7-day, and 30-day spend totals plus an ordered daily series
// covering at least the last 7 calendar days (with zeros for empty days).
func (l *SpendLedger) Digest() model.SpendDigest {
	return l.digestAt(time.Now())
}

func (l *SpendLedger) digestAt(now time.Time) model.SpendDigest {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.pruneOldLocked(now)

	today := dayStart(now)
	todayKey := today.Format(ledgerDateLayout)
	day7Cutoff := today.AddDate(0, 0, -(ledgerMinChartDays - 1))
	day30Cutoff := today.AddDate(0, 0, -(ledgerRetentionDays - 1))
	day7Key := day7Cutoff.Format(ledgerDateLayout)
	day30Key := day30Cutoff.Format(ledgerDateLayout)

	var digest model.SpendDigest
	earliest := day7Cutoff

	for k, pt := range l.days {
		if k < day30Key || k > todayKey {
			continue
		}
		digest.Last30dUSD += pt.CostUSD
		digest.Last30dTok += pt.Tokens
		if k >= day7Key {
			digest.Last7dUSD += pt.CostUSD
			digest.Last7dTok += pt.Tokens
		}
		if k == todayKey {
			digest.TodayUSD = pt.CostUSD
			digest.TodayTok = pt.Tokens
		}
		if parsed, err := time.ParseInLocation(ledgerDateLayout, k, today.Location()); err == nil {
			if parsed.Before(earliest) {
				earliest = parsed
			}
		}
	}

	if earliest.Before(day30Cutoff) {
		earliest = day30Cutoff
	}

	var days []model.DailySpendPoint
	for cur := earliest; !cur.After(today); cur = cur.AddDate(0, 0, 1) {
		key := cur.Format(ledgerDateLayout)
		if pt, ok := l.days[key]; ok {
			pt.Date = key
			days = append(days, pt)
		} else {
			days = append(days, model.DailySpendPoint{Date: key})
		}
	}
	digest.Days = days
	return digest
}

// Flush immediately persists any pending ledger updates to disk if a ledger file is configured.
func (l *SpendLedger) Flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.flushTimer != nil {
		l.flushTimer.Stop()
		l.flushTimer = nil
	}
	if l.filePath == "" {
		return nil
	}
	err := l.writeFileLocked()
	if err == nil {
		l.dirty = false
		l.lastWrite = time.Now()
	}
	return err
}

func (l *SpendLedger) scheduleOrFlushLocked(wallNow time.Time) {
	if l.lastWrite.IsZero() || wallNow.Sub(l.lastWrite) >= l.debounceDur {
		if l.flushTimer != nil {
			l.flushTimer.Stop()
			l.flushTimer = nil
		}
		if err := l.writeFileLocked(); err == nil {
			l.dirty = false
			l.lastWrite = wallNow
		}
		return
	}
	if l.flushTimer == nil {
		wait := l.debounceDur - wallNow.Sub(l.lastWrite)
		if wait < 10*time.Millisecond {
			wait = 10 * time.Millisecond
		}
		l.flushTimer = time.AfterFunc(wait, l.flushIfDirty)
	}
}

func (l *SpendLedger) flushIfDirty() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushTimer = nil
	if !l.dirty || l.filePath == "" {
		return
	}
	if err := l.writeFileLocked(); err == nil {
		l.dirty = false
		l.lastWrite = time.Now()
	}
}

func (l *SpendLedger) writeFileLocked() error {
	state := ledgerDiskState{
		Version: 1,
		Days:    l.days,
		Agents:  l.watermarks,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpPath := l.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, l.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (l *SpendLedger) pruneOldLocked(now time.Time) bool {
	cutoffKey := dayStart(now).AddDate(0, 0, -(ledgerRetentionDays - 1)).Format(ledgerDateLayout)
	pruned := false
	for k := range l.days {
		if k < cutoffKey {
			delete(l.days, k)
			pruned = true
		}
	}
	for id, wm := range l.watermarks {
		if wm.LastDay != "" && wm.LastDay < cutoffKey {
			delete(l.watermarks, id)
		}
	}
	for evID, dayKey := range l.seenErrIDs {
		if dayKey < cutoffKey {
			delete(l.seenErrIDs, evID)
		}
	}
	return pruned
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// SetLedgerFile enables optional JSON file persistence for the daily spend ledger.
func (s *Store) SetLedgerFile(path string) error {
	return s.ledger.SetFile(path)
}

// SpendDigest returns the rolling today/7d/30d spend and token digest with daily chart points.
func (s *Store) SpendDigest() model.SpendDigest {
	return s.ledger.Digest()
}
