package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	defaultMaxHistoryFrames   = 360
	defaultHistoryMinInterval = 2 * time.Second
	maxHistoryFrameEvents     = 40
	maxHistoryFileLines       = 600
	historyScannerMaxBytes    = 8 * 1024 * 1024
)

// HistoryRecorder captures a rate-limited ring buffer of lean FleetSnapshots
// with optional JSONL persistence for session replay.
type HistoryRecorder struct {
	mu           sync.RWMutex
	frames       []model.FleetSnapshot
	maxFrames    int
	minInterval  time.Duration
	lastRecorded time.Time
	filePath     string
	fileLines    int
}

// newHistoryRecorder creates a HistoryRecorder with default limits.
func newHistoryRecorder() *HistoryRecorder {
	return &HistoryRecorder{
		frames:      make([]model.FleetSnapshot, 0, 64),
		maxFrames:   defaultMaxHistoryFrames,
		minInterval: defaultHistoryMinInterval,
	}
}

// SetFile configures optional JSONL persistence for recorded replay frames.
// If the file already exists, up to the last maxFrames valid snapshots are loaded.
func (h *HistoryRecorder) SetFile(path string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.filePath = path
	h.fileLines = 0
	if path == "" {
		return nil
	}

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	var loaded []model.FleetSnapshot
	totalLines := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), historyScannerMaxBytes)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		totalLines++
		var snap model.FleetSnapshot
		if err := json.Unmarshal(line, &snap); err != nil {
			continue
		}
		loaded = append(loaded, leanSnapshot(snap))
	}
	scanErr := scanner.Err()
	_ = f.Close()
	if scanErr != nil {
		return scanErr
	}

	if len(loaded) > h.maxFrames {
		loaded = loaded[len(loaded)-h.maxFrames:]
	}
	h.frames = loaded
	h.fileLines = totalLines
	if len(h.frames) > 0 {
		h.lastRecorded = h.frames[len(h.frames)-1].Timestamp
	}
	if totalLines > maxHistoryFileLines {
		if err := h.compactFileLocked(); err != nil {
			return err
		}
	}
	return nil
}

// Record stores a lean copy of snap if the sampling interval has elapsed
// (or if it is the first recorded frame containing agents).
func (h *HistoryRecorder) Record(snap model.FleetSnapshot) bool {
	ts := snap.Timestamp
	if ts.IsZero() {
		ts = time.Now()
		snap.Timestamp = ts
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.frames) == 0 {
		if len(snap.Agents) == 0 {
			return false
		}
	} else if !h.lastRecorded.IsZero() && ts.Sub(h.lastRecorded) < h.minInterval {
		return false
	}

	lean := leanSnapshot(snap)
	h.frames = append(h.frames, lean)
	if len(h.frames) > h.maxFrames {
		drop := len(h.frames) - h.maxFrames
		copy(h.frames, h.frames[drop:])
		h.frames = h.frames[:h.maxFrames]
	}
	h.lastRecorded = ts

	if h.filePath != "" {
		_ = h.appendFrameLocked(lean)
	}
	return true
}

// Summaries returns lightweight metadata for all recorded replay frames.
func (h *HistoryRecorder) Summaries() []model.HistoryFrameSummary {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]model.HistoryFrameSummary, len(h.frames))
	for i, snap := range h.frames {
		out[i] = model.HistoryFrameSummary{
			Index:       i,
			Timestamp:   snap.Timestamp,
			TotalAgents: snap.Stats.TotalAgents,
			ActiveCount: snap.Stats.ActiveAgents,
			AlertCount:  len(snap.Alerts),
			CostUSD:     snap.Stats.EstimatedCostUSD,
		}
	}
	return out
}

// Frame returns a deep copy of the historical snapshot at the given index.
func (h *HistoryRecorder) Frame(index int) (model.HistoryFrame, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if index < 0 || index >= len(h.frames) {
		return model.HistoryFrame{}, false
	}
	return model.HistoryFrame{
		Index:    index,
		Snapshot: cloneSnapshot(h.frames[index]),
	}, true
}

// Clear removes all recorded frames from memory and truncates any configured persistence file.
func (h *HistoryRecorder) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.frames = h.frames[:0]
	h.lastRecorded = time.Time{}
	h.fileLines = 0
	if h.filePath != "" {
		_ = os.WriteFile(h.filePath, nil, 0o644)
	}
}

func (h *HistoryRecorder) appendFrameLocked(snap model.FleetSnapshot) error {
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	f, err := os.OpenFile(h.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}

	h.fileLines++
	if h.fileLines > maxHistoryFileLines {
		return h.compactFileLocked()
	}
	return nil
}

func (h *HistoryRecorder) compactFileLocked() error {
	var buf bytes.Buffer
	for _, frame := range h.frames {
		line, err := json.Marshal(frame)
		if err != nil {
			continue
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	tmpPath := h.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, h.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	h.fileLines = len(h.frames)
	return nil
}

// leanSnapshot returns a deep copy of snap with Events capped to keep replay frames small.
func leanSnapshot(snap model.FleetSnapshot) model.FleetSnapshot {
	cp := cloneSnapshot(snap)
	if len(cp.Events) > maxHistoryFrameEvents {
		cp.Events = cp.Events[:maxHistoryFrameEvents]
	}
	return cp
}

func cloneSnapshot(snap model.FleetSnapshot) model.FleetSnapshot {
	cp := snap

	if snap.Agents != nil {
		agents := make([]model.Agent, len(snap.Agents))
		for i, a := range snap.Agents {
			agents[i] = cloneAgent(a)
		}
		cp.Agents = agents
	} else {
		cp.Agents = []model.Agent{}
	}

	if snap.Events != nil {
		events := make([]model.ActivityEvent, len(snap.Events))
		for i, ev := range snap.Events {
			if ev.ExitCode != nil {
				code := *ev.ExitCode
				ev.ExitCode = &code
			}
			events[i] = ev
		}
		cp.Events = events
	} else {
		cp.Events = []model.ActivityEvent{}
	}

	if snap.Conflicts != nil {
		conflicts := make([]model.FileConflict, len(snap.Conflicts))
		for i, c := range snap.Conflicts {
			ids := make([]string, len(c.AgentIDs))
			copy(ids, c.AgentIDs)
			names := make([]string, len(c.AgentNames))
			copy(names, c.AgentNames)
			conflicts[i] = model.FileConflict{
				FilePath:   c.FilePath,
				AgentIDs:   ids,
				AgentNames: names,
			}
		}
		cp.Conflicts = conflicts
	}

	if snap.Alerts != nil {
		alerts := make([]model.Alert, len(snap.Alerts))
		copy(alerts, snap.Alerts)
		cp.Alerts = alerts
	}

	if snap.Analytics.ByModel != nil {
		bm := make([]model.AnalyticsBucket, len(snap.Analytics.ByModel))
		copy(bm, snap.Analytics.ByModel)
		cp.Analytics.ByModel = bm
	}
	if snap.Analytics.ByRepo != nil {
		br := make([]model.AnalyticsBucket, len(snap.Analytics.ByRepo))
		copy(br, snap.Analytics.ByRepo)
		cp.Analytics.ByRepo = br
	}
	if snap.Analytics.ByNode != nil {
		bn := make([]model.AnalyticsBucket, len(snap.Analytics.ByNode))
		copy(bn, snap.Analytics.ByNode)
		cp.Analytics.ByNode = bn
	}

	return cp
}

// SetHistoryFile enables optional JSONL persistence for session replay history.
func (s *Store) SetHistoryFile(path string) error {
	return s.history.SetFile(path)
}

// HistorySummaries returns lightweight summaries of all recorded historical frames.
func (s *Store) HistorySummaries() []model.HistoryFrameSummary {
	return s.history.Summaries()
}

// HistoryFrame returns the recorded FleetSnapshot at the given buffer index.
func (s *Store) HistoryFrame(index int) (model.HistoryFrame, bool) {
	return s.history.Frame(index)
}

// ClearHistory removes all recorded replay frames from memory and disk.
func (s *Store) ClearHistory() {
	s.history.Clear()
}
