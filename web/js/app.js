import { RobotOffice3D, KIND_THEME, STATE_META, isActiveState, formatCompact } from './studio3d.js';

// --- Cinema-Grade Procedural Studio & Koi Garden Audio Engine (Zero External Files) ---
class SoundEngine {
  constructor() {
    this.enabled = false;
    this.ctx = null;
    this.masterGain = null;
    this.compressor = null;
    this.noiseBuf = null;
    this.lastChimeAt = { waiting: 0, error: 0, complete: 0 };
    this.activeCodingCount = 0;
    this.outdoorMix = 0;
    this.themeMode = 'day';
    this._ambienceTimer = null;
    this._burstTimer = null;
    this._dropletTimer = null;
    this._outdoorNodes = null;
    this._unlockHandler = null;
    try {
      this.enabled = localStorage.getItem('agents-view.audio') === 'true';
    } catch (_) {}
    if (this.enabled) {
      this._armGestureUnlock();
    }
  }

  _armGestureUnlock() {
    if (this._unlockHandler || typeof window === 'undefined') return;
    const unlock = () => {
      window.removeEventListener('pointerdown', unlock);
      window.removeEventListener('keydown', unlock);
      this._unlockHandler = null;
      if (!this.enabled) return;
      const ctx = this._ensureCtx();
      if (ctx) {
        this._syncAmbienceLoop();
        this._syncOutdoorAmbience();
      }
    };
    this._unlockHandler = unlock;
    window.addEventListener('pointerdown', unlock, { once: true, passive: true });
    window.addEventListener('keydown', unlock, { once: true, passive: true });
  }

  _buildPinkNoiseBuffer(ctx) {
    const length = Math.max(1, Math.floor(ctx.sampleRate * 2));
    const buf = ctx.createBuffer(1, length, ctx.sampleRate);
    const data = buf.getChannelData(0);
    let b0 = 0, b1 = 0, b2 = 0, b3 = 0, b4 = 0, b5 = 0, b6 = 0;
    for (let i = 0; i < length; i++) {
      const white = Math.random() * 2 - 1;
      b0 = 0.99886 * b0 + white * 0.0555179;
      b1 = 0.99332 * b1 + white * 0.0750759;
      b2 = 0.96900 * b2 + white * 0.1538520;
      b3 = 0.86650 * b3 + white * 0.3104856;
      b4 = 0.55000 * b4 + white * 0.5329522;
      b5 = -0.7616 * b5 - white * 0.0168980;
      const pink = (b0 + b1 + b2 + b3 + b4 + b5 + b6 + white * 0.5362) * 0.11;
      b6 = white * 0.115926;
      data[i] = Math.max(-0.95, Math.min(0.95, pink));
    }
    return buf;
  }

  _ensureCtx() {
    if (!this.ctx && (window.AudioContext || window.webkitAudioContext)) {
      const AudioCtx = window.AudioContext || window.webkitAudioContext;
      const ctx = new AudioCtx();
      const master = ctx.createGain();
      master.gain.value = 0.88;
      const comp = ctx.createDynamicsCompressor();
      comp.threshold.setValueAtTime(-16, ctx.currentTime);
      comp.knee.setValueAtTime(12, ctx.currentTime);
      comp.ratio.setValueAtTime(4, ctx.currentTime);
      comp.attack.setValueAtTime(0.005, ctx.currentTime);
      comp.release.setValueAtTime(0.16, ctx.currentTime);
      master.connect(comp);
      comp.connect(ctx.destination);
      this.ctx = ctx;
      this.masterGain = master;
      this.compressor = comp;
      this.noiseBuf = this._buildPinkNoiseBuffer(ctx);
      ctx.addEventListener?.('statechange', () => {
        if (ctx.state === 'running') this._syncOutdoorAmbience();
      });
    }
    if (this.ctx && this.ctx.state === 'suspended') {
      this.ctx.resume().then(() => this._syncOutdoorAmbience()).catch(() => {});
    }
    return this.ctx;
  }

  _playKeystroke(scale = 1) {
    const ctx = this._ensureCtx();
    if (!ctx || !this.masterGain || !this.noiseBuf || ctx.state !== 'running') return;
    const now = ctx.currentTime;
    const s = Math.max(0.08, Math.min(1, scale));

    // Tactile bandpass noise transient
    const src = ctx.createBufferSource();
    src.buffer = this.noiseBuf;
    const bp = ctx.createBiquadFilter();
    bp.type = 'bandpass';
    bp.frequency.setValueAtTime(2150 + Math.random() * 950, now);
    bp.Q.setValueAtTime(2.2, now);
    const nGain = ctx.createGain();
    nGain.gain.setValueAtTime(0.0001, now);
    nGain.gain.linearRampToValueAtTime(0.016 * s, now + 0.003);
    nGain.gain.exponentialRampToValueAtTime(0.0001, now + 0.022);
    src.connect(bp);
    bp.connect(nGain);
    nGain.connect(this.masterGain);
    const offset = Math.random() * Math.max(0.1, this.noiseBuf.duration - 0.1);
    src.start(now, offset, 0.03);

    // Damped low-body switch thock
    const osc = ctx.createOscillator();
    const oGain = ctx.createGain();
    osc.type = 'triangle';
    const baseFreq = 210 + Math.random() * 55;
    osc.frequency.setValueAtTime(baseFreq, now);
    osc.frequency.exponentialRampToValueAtTime(92, now + 0.024);
    oGain.gain.setValueAtTime(0.0001, now);
    oGain.gain.linearRampToValueAtTime(0.015 * s, now + 0.002);
    oGain.gain.exponentialRampToValueAtTime(0.0001, now + 0.028);
    osc.connect(oGain);
    oGain.connect(this.masterGain);
    osc.start(now);
    osc.stop(now + 0.032);
  }

  _syncAmbienceLoop() {
    if (this.enabled && !this._ambienceTimer) {
      this._ambienceTimer = setInterval(() => {
        if (!this.enabled || this.activeCodingCount <= 0 || document.visibilityState !== 'visible') return;
        const prob = Math.min(0.68, 0.15 * Math.min(6, this.activeCodingCount));
        if (Math.random() < prob) {
          const indoorScale = Math.max(0.08, 1 - this.outdoorMix * 0.9);
          this._playKeystroke(indoorScale);
          if (Math.random() < 0.48) {
            clearTimeout(this._burstTimer);
            this._burstTimer = setTimeout(() => {
              if (this.enabled && this.activeCodingCount > 0 && document.visibilityState === 'visible') {
                this._playKeystroke(indoorScale * 0.86);
              }
            }, 58 + Math.random() * 56);
          }
        }
      }, 420);
    } else if (!this.enabled && this._ambienceTimer) {
      clearInterval(this._ambienceTimer);
      this._ambienceTimer = null;
      clearTimeout(this._burstTimer);
      this._burstTimer = null;
    }
  }

  _ensureOutdoorNodes() {
    const ctx = this.ctx;
    if (!ctx || !this.masterGain || !this.noiseBuf || this._outdoorNodes) return this._outdoorNodes;

    const pondSrc = ctx.createBufferSource();
    pondSrc.buffer = this.noiseBuf;
    pondSrc.loop = true;
    const pondFilter = ctx.createBiquadFilter();
    pondFilter.type = 'bandpass';
    pondFilter.frequency.setValueAtTime(760, ctx.currentTime);
    pondFilter.Q.setValueAtTime(0.9, ctx.currentTime);
    const pondGain = ctx.createGain();
    pondGain.gain.setValueAtTime(0, ctx.currentTime);
    pondSrc.connect(pondFilter);
    pondFilter.connect(pondGain);
    pondGain.connect(this.masterGain);
    pondSrc.start(0);

    const breezeSrc = ctx.createBufferSource();
    breezeSrc.buffer = this.noiseBuf;
    breezeSrc.loop = true;
    const breezeFilter = ctx.createBiquadFilter();
    breezeFilter.type = 'lowpass';
    breezeFilter.frequency.setValueAtTime(340, ctx.currentTime);
    breezeFilter.Q.setValueAtTime(0.7, ctx.currentTime);
    const breezeGain = ctx.createGain();
    breezeGain.gain.setValueAtTime(0, ctx.currentTime);
    breezeSrc.connect(breezeFilter);
    breezeFilter.connect(breezeGain);
    breezeGain.connect(this.masterGain);
    breezeSrc.start(0, 0.75);

    this._outdoorNodes = { pondSrc, pondFilter, pondGain, breezeSrc, breezeFilter, breezeGain };
    return this._outdoorNodes;
  }

  _scheduleDroplet() {
    if (this._dropletTimer) return;
    const tick = () => {
      this._dropletTimer = null;
      if (!this.enabled || this.outdoorMix <= 0.45 || document.visibilityState !== 'visible') return;
      const ctx = this.ctx;
      if (ctx && this.masterGain && ctx.state === 'running') {
        const now = ctx.currentTime;
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        const startF = 940 + Math.random() * 380;
        osc.type = 'sine';
        osc.frequency.setValueAtTime(startF, now);
        osc.frequency.exponentialRampToValueAtTime(startF * 1.48, now + 0.062);
        gain.gain.setValueAtTime(0.0001, now);
        gain.gain.linearRampToValueAtTime(0.013 * this.outdoorMix, now + 0.007);
        gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.085);
        osc.connect(gain);
        gain.connect(this.masterGain);
        osc.start(now);
        osc.stop(now + 0.095);
      }
      this._dropletTimer = setTimeout(tick, 1450 + Math.random() * 2100);
    };
    this._dropletTimer = setTimeout(tick, 900 + Math.random() * 1400);
  }

  _syncOutdoorAmbience() {
    const active = this.enabled && document.visibilityState === 'visible' && this.ctx && this.ctx.state === 'running';
    if (active && this.outdoorMix > 0.02) {
      const nodes = this._ensureOutdoorNodes();
      if (nodes) {
        const now = this.ctx.currentTime;
        const nightBoost = this.themeMode === 'night' ? 1.12 : 1.0;
        nodes.pondGain.gain.setTargetAtTime(0.028 * this.outdoorMix * nightBoost, now, 0.25);
        nodes.breezeGain.gain.setTargetAtTime(0.036 * this.outdoorMix, now, 0.25);
      }
      if (this.outdoorMix > 0.45) {
        this._scheduleDroplet();
      } else if (this._dropletTimer) {
        clearTimeout(this._dropletTimer);
        this._dropletTimer = null;
      }
    } else {
      if (this._outdoorNodes && this.ctx) {
        const now = this.ctx.currentTime;
        this._outdoorNodes.pondGain.gain.setTargetAtTime(0, now, 0.14);
        this._outdoorNodes.breezeGain.gain.setTargetAtTime(0, now, 0.14);
      }
      if (this._dropletTimer) {
        clearTimeout(this._dropletTimer);
        this._dropletTimer = null;
      }
    }
  }

  setOutdoorMix(mix, themeMode) {
    this.outdoorMix = Math.max(0, Math.min(1, Number(mix) || 0));
    if (themeMode) this.themeMode = themeMode;
    this._syncOutdoorAmbience();
  }

  setActiveCodingCount(n) {
    this.activeCodingCount = n || 0;
    this._syncAmbienceLoop();
  }

  toggle() {
    this.enabled = !this.enabled;
    try { localStorage.setItem('agents-view.audio', String(this.enabled)); } catch (_) {}
    if (this.enabled) {
      this._ensureCtx();
      this._playTone(784, 0.0, 0.08, 0.04, 'sine', 2600);
    }
    this._syncAmbienceLoop();
    this._syncOutdoorAmbience();
    return this.enabled;
  }

  playWaiting() {
    if (!this.enabled || Date.now() - this.lastChimeAt.waiting < 2500) return;
    this.lastChimeAt.waiting = Date.now();
    this._playTone(659.25, 0.0, 0.40, 0.06, 'sine', 2400);
    this._playTone(987.77, 0.11, 0.44, 0.055, 'sine', 2400);
  }

  playError() {
    if (!this.enabled || Date.now() - this.lastChimeAt.error < 2500) return;
    this.lastChimeAt.error = Date.now();
    this._playTone(587.33, 0.0, 0.34, 0.07, 'triangle', 1600);
    this._playTone(493.88, 0.13, 0.38, 0.065, 'triangle', 1600);
  }

  playComplete() {
    if (!this.enabled || Date.now() - this.lastChimeAt.complete < 2200) return;
    this.lastChimeAt.complete = Date.now();
    // Uplifting major-9th chime: C5 -> E5 -> G5 -> D6
    this._playTone(523.25, 0.0, 0.36, 0.045, 'sine', 3200);
    this._playTone(659.25, 0.065, 0.38, 0.042, 'sine', 3200);
    this._playTone(783.99, 0.13, 0.42, 0.04, 'sine', 3400);
    this._playTone(1174.66, 0.20, 0.50, 0.036, 'sine', 3600);
  }

  playProp(type, on) {
    if (!this.enabled) return;
    const ctx = this._ensureCtx();
    if (!ctx || !this.masterGain) return;
    const now = ctx.currentTime;

    if (type === 'lamp') {
      // Brass micro-switch click
      if (this.noiseBuf) {
        const src = ctx.createBufferSource();
        src.buffer = this.noiseBuf;
        const bp = ctx.createBiquadFilter();
        bp.type = 'bandpass';
        bp.frequency.setValueAtTime(on ? 3500 : 2800, now);
        bp.Q.setValueAtTime(3.0, now);
        const g = ctx.createGain();
        g.gain.setValueAtTime(0.0001, now);
        g.gain.linearRampToValueAtTime(0.038, now + 0.002);
        g.gain.exponentialRampToValueAtTime(0.0001, now + 0.022);
        src.connect(bp);
        bp.connect(g);
        g.connect(this.masterGain);
        src.start(now, 0.1, 0.03);
      }
      this._playTone(on ? 1140 : 780, 0, 0.048, 0.034, 'triangle', 3200);
    } else if (type === 'holo') {
      // Shimmering glass-resonator fifth/ninth chord
      this._playTone(523.25, 0.0, 0.42, 0.042, 'sine', 3200);
      this._playTone(783.99, 0.055, 0.46, 0.038, 'sine', 3400);
      this._playTone(1174.66, 0.11, 0.52, 0.032, 'sine', 3800);
      this._playTone(1179.5, 0.12, 0.50, 0.016, 'sine', 3800);
    } else if (type === 'espresso') {
      // Ceramic cup clink + filtered pink-noise steam hiss
      this._playTone(2180, 0.0, 0.11, 0.028, 'sine', 4200);
      this._playTone(3260, 0.035, 0.12, 0.022, 'sine', 4600);
      if (this.noiseBuf) {
        const src = ctx.createBufferSource();
        src.buffer = this.noiseBuf;
        const bp = ctx.createBiquadFilter();
        bp.type = 'bandpass';
        bp.frequency.setValueAtTime(3800, now + 0.06);
        bp.Q.setValueAtTime(1.4, now + 0.06);
        const g = ctx.createGain();
        g.gain.setValueAtTime(0.0001, now + 0.06);
        g.gain.linearRampToValueAtTime(0.026, now + 0.11);
        g.gain.exponentialRampToValueAtTime(0.0001, now + 0.36);
        src.connect(bp);
        bp.connect(g);
        g.connect(this.masterGain);
        src.start(now + 0.06, 0.2, 0.34);
      }
    }
  }

  _playTone(freq, delay, dur, gainPeak, type, cutoff) {
    const ctx = this._ensureCtx();
    if (!ctx || !this.masterGain) return;
    const now = ctx.currentTime + delay;
    const osc = ctx.createOscillator();
    const filter = ctx.createBiquadFilter();
    const gain = ctx.createGain();
    osc.type = type;
    osc.frequency.setValueAtTime(freq, now);
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(cutoff, now);
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.linearRampToValueAtTime(gainPeak, now + 0.012);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + dur);
    osc.connect(filter);
    filter.connect(gain);
    gain.connect(this.masterGain);
    osc.start(now);
    osc.stop(now + dur + 0.02);
  }
}

// --- Rolling 90-Second Token Throughput Ring Buffer ---
class ThroughputTracker {
  constructor() {
    this.bucketMs = 3000;
    this.maxBuckets = 30;
    this.fleet = { lastTotal: null, buckets: new Array(30).fill(0) };
    this.byAgent = new Map();
    this.lastBucketStep = Math.floor(Date.now() / this.bucketMs);
  }

  advanceBuckets() {
    const step = Math.floor(Date.now() / this.bucketMs);
    const shift = Math.min(this.maxBuckets, step - this.lastBucketStep);
    if (shift <= 0) return false;
    this.lastBucketStep = step;
    const roll = (arr) => {
      for (let i = 0; i < shift; i++) {
        arr.shift();
        arr.push(0);
      }
    };
    roll(this.fleet.buckets);
    for (const rec of this.byAgent.values()) roll(rec.buckets);
    return true;
  }

  ingest(snap) {
    this.advanceBuckets();
    const agents = snap.agents || [];
    const seen = new Set();
    let fleetDelta = 0;

    for (const a of agents) {
      seen.add(a.id);
      const tot = (a.tokens?.input || 0) + (a.tokens?.output || 0);
      let rec = this.byAgent.get(a.id);
      if (!rec) {
        rec = { lastTotal: tot, buckets: new Array(this.maxBuckets).fill(0) };
        this.byAgent.set(a.id, rec);
      } else {
        if (tot > rec.lastTotal) {
          const delta = tot - rec.lastTotal;
          rec.buckets[this.maxBuckets - 1] += delta;
          fleetDelta += delta;
        }
        rec.lastTotal = tot;
      }
    }
    if (fleetDelta > 0) this.fleet.buckets[this.maxBuckets - 1] += fleetDelta;
    for (const id of this.byAgent.keys()) {
      if (!seen.has(id)) this.byAgent.delete(id);
    }
  }

  getSeries(agentId) {
    const buckets = agentId ? (this.byAgent.get(agentId)?.buckets || new Array(30).fill(0)) : this.fleet.buckets;
    const recent = buckets.slice(-4).reduce((s, v) => s + v, 0);
    return { buckets, perMin: recent * 5 };
  }
}

const sound = new SoundEngine();
const throughput = new ThroughputTracker();

const state = {
  snapshot: null,
  liveSnapshot: null,
  lastSnapTs: null,
  hasHydrated: false,
  prevAgentStates: new Map(),
  seenEventIds: new Set(),
  seenAlertIds: new Set(),
  seenApprovalIds: new Set(),
  approvalInFlight: new Set(),
  selectedAgentId: null,
  headerModeKey: null,
  filter: 'all',
  hideIdleSubs: false,
  labelMode: 'auto',
  backdropMode: 'studio',
  stageHiddenCount: 0,
  stageHiddenIdleSubs: 0,
  expandedIdleSubLeads: new Set(),
  expandedHierarchyLeads: new Set(),
  activeTab: 'activity',
  rosterQuery: '',
  connected: false,
  drawerOpen: false,
  moreOpen: false,
  demoInFlight: false,
  pruneInFlight: false,
  eventSource: null,
  reconnectAttempt: 0,
  reconnectTimer: null,
  lastMessageAt: 0,
  dirtyTabs: { activity: true, log: true, tools: true, roster: true },
  modalOpener: null,
  cmdPaletteOpen: false,
  cmdPaletteOpener: null,
  cmdPaletteActiveIdx: 0,
  cmdPaletteItems: [],
  toastTimer: null,
  viewMode: '3d',
  fleetView: 'swarms',
  fleetFilter: 'all',
  fleetQuery: '',
  focusedSquadId: null,
  demoScale: 0,
  spawnModalOpen: false,
  spawnModalOpener: null,
  spawnInFlight: false,
  managedRuns: [],
  _runsFetchedAt: 0,
  _runsInFlight: false,
  runOutputCache: new Map(),
  _runPollTimer: null,
  _runOutputReqToken: null,
  _runActionInFlight: new Set(),
  runCIStatus: new Map(),
  runPRUrls: new Map(),
  readOnly: false,
  playbooksModalOpen: false,
  playbooksModalOpener: null,
  playbookTemplates: [],
  playbookRuns: [],
  _playbooksPollTimer: null,
  _playbookLaunchInFlight: false,
  _playbookCancelInFlight: new Set(),
  automationRules: [],
  automationEvents: [],
  _autoInFlight: false,
  replayMode: false,
  replayPlaying: false,
  replaySpeed: 1,
  replayFrames: [],
  replayIndex: 0,
  replayTimer: null,
  replaySnapshotCache: new Map(),
  _replayReqToken: null,
  osNotifyEnabled: false,
  stopConfirmAgentId: null,
  stopConfirmTimer: null,
  opsModalOpen: false,
  opsModalOpener: null,
  opsActiveTab: 'alerts',
  diffModalOpen: false,
  diffModalOpener: null,
  diffCurrentFile: null,
  diffCurrentAgentId: null,
  _diffReqToken: null,
  transcriptCache: new Map(),
  transcriptAgentId: null,
  transcriptLoading: false,
  _transcriptReqToken: null,
  _lastTranscriptFetchAt: 0,
  spendDigest: null,
  _spendDigestFetchedAt: 0,
  _spendDigestInFlight: false,
  _fleetRenderTimer: null,
  _lastFleetRenderAt: 0,
  _inspectorRenderTimer: null,
  _lastInspectorRenderAt: 0,
};

try {
  state.drawerOpen = localStorage.getItem('agents-view.drawer') === 'true';
  state.hideIdleSubs = localStorage.getItem('agents-view.hideIdleSubs') === 'true';
  state.labelMode = localStorage.getItem('agents-view.labels') === 'all' ? 'all' : 'auto';
  state.backdropMode = localStorage.getItem('agents-view.backdrop') === 'campus' ? 'campus' : 'studio';
  state.osNotifyEnabled = localStorage.getItem('agents-view.osNotify') === 'true';
} catch (_) {}

const els = {
  canvas: document.getElementById('officeCanvas'),
  robotTethers: document.getElementById('robotTethers'),
  robotLabels: document.getElementById('robotLabels'),
  workspaceGrid: document.getElementById('workspaceGrid'),
  inspectorPanel: document.getElementById('inspectorPanel'),
  connectionDot: document.getElementById('connectionDot'),
  connectionLabel: document.getElementById('connectionLabel'),
  readOnlyBadge: document.getElementById('readOnlyBadge'),
  hostLabel: document.getElementById('hostLabel'),
  kpiActive: document.getElementById('kpiActive'),
  kpiLeads: document.getElementById('kpiLeads'),
  kpiSubs: document.getElementById('kpiSubs'),
  kpiTokens: document.getElementById('kpiTokens'),
  kpiCost: document.getElementById('kpiCost'),
  kpiConflictPill: document.getElementById('kpiConflictPill'),
  kpiConflicts: document.getElementById('kpiConflicts'),
  kpiAlertPill: document.getElementById('kpiAlertPill'),
  kpiAlerts: document.getElementById('kpiAlerts'),
  replayToggleBtn: document.getElementById('replayToggleBtn'),
  opsModalBtn: document.getElementById('opsModalBtn'),
  replayBar: document.getElementById('replayBar'),
  replayPlayBtn: document.getElementById('replayPlayBtn'),
  replaySpeedBtn: document.getElementById('replaySpeedBtn'),
  replaySlider: document.getElementById('replaySlider'),
  replayTimestamp: document.getElementById('replayTimestamp'),
  replayMeta: document.getElementById('replayMeta'),
  replayLiveBtn: document.getElementById('replayLiveBtn'),
  diffModal: document.getElementById('diffModal'),
  diffModalTitle: document.getElementById('diffModalTitle'),
  diffModalMeta: document.getElementById('diffModalMeta'),
  diffOpenEditorBtn: document.getElementById('diffOpenEditorBtn'),
  closeDiffModal: document.getElementById('closeDiffModal'),
  diffCodeView: document.getElementById('diffCodeView'),
  opsModal: document.getElementById('opsModal'),
  closeOpsModal: document.getElementById('closeOpsModal'),
  opsAlertCount: document.getElementById('opsAlertCount'),
  opsAlertsList: document.getElementById('opsAlertsList'),
  grFleetBudget: document.getElementById('grFleetBudget'),
  grAgentBudget: document.getElementById('grAgentBudget'),
  grContextWarn: document.getElementById('grContextWarn'),
  grLoopThresh: document.getElementById('grLoopThresh'),
  grAutoStopLoop: document.getElementById('grAutoStopLoop'),
  grAutoStopBudget: document.getElementById('grAutoStopBudget'),
  grSaveBtn: document.getElementById('grSaveBtn'),
  grNotifyBtn: document.getElementById('grNotifyBtn'),
  grNotifyLabel: document.getElementById('grNotifyLabel'),
  grStatus: document.getElementById('grStatus'),
  opsAnalyticsBody: document.getElementById('opsAnalyticsBody'),
  installHooksSnippet: document.getElementById('installHooksSnippet'),
  otlpSnippet: document.getElementById('otlpSnippet'),
  relaySnippet: document.getElementById('relaySnippet'),
  opsAutoCount: document.getElementById('opsAutoCount'),
  autoRulesList: document.getElementById('autoRulesList'),
  autoRuleName: document.getElementById('autoRuleName'),
  autoRuleTrigger: document.getElementById('autoRuleTrigger'),
  autoRuleAction: document.getElementById('autoRuleAction'),
  autoRuleTarget: document.getElementById('autoRuleTarget'),
  autoRuleAddBtn: document.getElementById('autoRuleAddBtn'),
  autoRuleStatus: document.getElementById('autoRuleStatus'),
  autoEventsList: document.getElementById('autoEventsList'),
  cmdPaletteBtn: document.getElementById('cmdPaletteBtn'),
  audioToggleBtn: document.getElementById('audioToggleBtn'),
  audioIconOff: document.getElementById('audioIconOff'),
  audioIconOn: document.getElementById('audioIconOn'),
  moodCycleBtn: document.getElementById('moodCycleBtn'),
  moodIconNight: document.getElementById('moodIconNight'),
  moodIconSunset: document.getElementById('moodIconSunset'),
  moodIconDay: document.getElementById('moodIconDay'),
  moodSwitcher: document.getElementById('moodSwitcher'),
  moreControlsBtn: document.getElementById('moreControlsBtn'),
  morePopover: document.getElementById('morePopover'),
  backdropToggleBtn: document.getElementById('backdropToggleBtn'),
  backdropToggleLabel: document.getElementById('backdropToggleLabel'),
  labelsToggleBtn: document.getElementById('labelsToggleBtn'),
  labelsToggleLabel: document.getElementById('labelsToggleLabel'),
  zoomOutBtn: document.getElementById('zoomOutBtn'),
  zoomFitBtn: document.getElementById('zoomFitBtn'),
  zoomInBtn: document.getElementById('zoomInBtn'),
  demoToggleBtn: document.getElementById('demoToggleBtn'),
  demoToggleLabel: document.getElementById('demoToggleLabel'),
  drawerToggleBtn: document.getElementById('drawerToggleBtn'),
  hooksModalBtn: document.getElementById('hooksModalBtn'),
  directorBtn: document.getElementById('directorBtn'),
  autoOrbitBtn: document.getElementById('autoOrbitBtn'),
  hideIdleSubsBtn: document.getElementById('hideIdleSubsBtn'),
  stageOverflowBadge: document.getElementById('stageOverflowBadge'),
  stageOverflowText: document.getElementById('stageOverflowText'),
  followStagePill: document.getElementById('followStagePill'),
  followStageText: document.getElementById('followStageText'),
  povStagePill: document.getElementById('povStagePill'),
  povStageText: document.getElementById('povStageText'),
  shutterFlash: document.getElementById('shutterFlash'),
  snapshotBtn: document.getElementById('snapshotBtn'),
  snapIconCam: document.getElementById('snapIconCam'),
  snapIconOk: document.getElementById('snapIconOk'),
  liveTicker: document.getElementById('liveTicker'),
  tickerBadge: document.getElementById('tickerBadge'),
  tickerAgent: document.getElementById('tickerAgent'),
  tickerSummary: document.getElementById('tickerSummary'),
  tickerTime: document.getElementById('tickerTime'),
  cameraToast: document.getElementById('cameraToast'),
  appToast: document.getElementById('appToast'),
  approvalBanner: document.getElementById('approvalBanner'),
  approvalAgentName: document.getElementById('approvalAgentName'),
  approvalSummary: document.getElementById('approvalSummary'),
  approvalMoreCount: document.getElementById('approvalMoreCount'),
  approvalAllowBtn: document.getElementById('approvalAllowBtn'),
  approvalDenyBtn: document.getElementById('approvalDenyBtn'),
  filterEmptyPill: document.getElementById('filterEmptyPill'),
  filterEmptyText: document.getElementById('filterEmptyText'),
  filterShowAllBtn: document.getElementById('filterShowAllBtn'),
  cntAll: document.getElementById('cntAll'),
  cntActive: document.getElementById('cntActive'),
  cntSubs: document.getElementById('cntSubs'),
  cntIdle: document.getElementById('cntIdle'),
  shortcutsBtn: document.getElementById('shortcutsBtn'),
  shortcutsPopover: document.getElementById('shortcutsPopover'),
  emptyState: document.getElementById('emptyState'),
  emptyDemoBtn: document.getElementById('emptyDemoBtn'),
  emptyHooksBtn: document.getElementById('emptyHooksBtn'),
  conflictBanner: document.getElementById('conflictBanner'),
  inspectorHeader: document.getElementById('inspectorHeader'),
  tabActivity: document.getElementById('tab-activity'),
  tabLog: document.getElementById('tab-log'),
  tabTools: document.getElementById('tab-tools'),
  rosterList: document.getElementById('rosterList'),
  rosterSearch: document.getElementById('rosterSearch'),
  btnPruneIdle: document.getElementById('btnPruneIdle'),
  rosterHygieneBar: document.getElementById('rosterHygieneBar'),
  tabActivityCount: document.getElementById('tabActivityCount'),
  tabRosterCount: document.getElementById('tabRosterCount'),
  hooksModal: document.getElementById('hooksModal'),
  closeHooksModal: document.getElementById('closeHooksModal'),
  claudeSnippet: document.getElementById('claudeSnippet'),
  curlSnippet: document.getElementById('curlSnippet'),
  testEventResult: document.getElementById('testEventResult'),
  cmdPaletteBackdrop: document.getElementById('cmdPaletteBackdrop'),
  cmdPaletteModal: document.getElementById('cmdPaletteModal'),
  cmdPaletteInput: document.getElementById('cmdPaletteInput'),
  cmdPaletteList: document.getElementById('cmdPaletteList'),
  viewModeToggleBtn: document.getElementById('viewModeToggleBtn'),
  fleetTotalBadge: document.getElementById('fleetTotalBadge'),
  squadFocusPill: document.getElementById('squadFocusPill'),
  squadFocusText: document.getElementById('squadFocusText'),
  demoStudio9Btn: document.getElementById('demoStudio9Btn'),
  demoSwarm100Btn: document.getElementById('demoSwarm100Btn'),
  fleetMatrixView: document.getElementById('fleetMatrixView'),
  fleetSummaryLine: document.getElementById('fleetSummaryLine'),
  fleetDemo9Btn: document.getElementById('fleetDemo9Btn'),
  fleetDemo100Btn: document.getElementById('fleetDemo100Btn'),
  fleetBack3DBtn: document.getElementById('fleetBack3DBtn'),
  fleetSearch: document.getElementById('fleetSearch'),
  fleetAttentionBar: document.getElementById('fleetAttentionBar'),
  fleetSwarmGrid: document.getElementById('fleetSwarmGrid'),
  fleetTopologyView: document.getElementById('fleetTopologyView'),
  fleetSpawnBtn: document.getElementById('fleetSpawnBtn'),
  fleetPlaybooksBtn: document.getElementById('fleetPlaybooksBtn'),
  spawnAgentBtn: document.getElementById('spawnAgentBtn'),
  playbooksBtn: document.getElementById('playbooksBtn'),
  spawnModal: document.getElementById('spawnModal'),
  closeSpawnModal: document.getElementById('closeSpawnModal'),
  spawnForm: document.getElementById('spawnForm'),
  spawnKind: document.getElementById('spawnKind'),
  spawnRepo: document.getElementById('spawnRepo'),
  spawnBranch: document.getElementById('spawnBranch'),
  spawnModel: document.getElementById('spawnModel'),
  spawnPrompt: document.getElementById('spawnPrompt'),
  spawnWorktree: document.getElementById('spawnWorktree'),
  spawnUsePTY: document.getElementById('spawnUsePTY'),
  spawnSubmitBtn: document.getElementById('spawnSubmitBtn'),
  spawnResult: document.getElementById('spawnResult'),
  playbooksModal: document.getElementById('playbooksModal'),
  closePlaybooksModal: document.getElementById('closePlaybooksModal'),
  pbRepo: document.getElementById('pbRepo'),
  pbAgentOverride: document.getElementById('pbAgentOverride'),
  pbGoal: document.getElementById('pbGoal'),
  pbLaunchStatus: document.getElementById('pbLaunchStatus'),
  pbTemplatesList: document.getElementById('pbTemplatesList'),
  pbRunsList: document.getElementById('pbRunsList'),
  fcAll: document.getElementById('fcAll'),
  fcAttn: document.getElementById('fcAttn'),
  fcActive: document.getElementById('fcActive'),
  fcSubs: document.getElementById('fcSubs'),
  fcIdle: document.getElementById('fcIdle'),
};

let office3D;
try {
  office3D = new RobotOffice3D(els.canvas, els.robotLabels, els.robotTethers, {
    onSelectAgent: (agentId) => {
      state.selectedAgentId = agentId;
      office3D.setSelected(agentId);
      if (agentId) syncPresetButtons(null);
      if (agentId && !state.drawerOpen) setDrawerOpen(true);
      syncCameraModesUI();
      markAllTabsDirty();
      renderInspector();
      if (state.viewMode === 'fleet' && state.snapshot) {
        scheduleFleetRender(state.snapshot, true);
      }
    },
    onCameraManual: () => {
      fadeOnboardingToast();
      syncPresetButtons(null);
      syncCameraModesUI();
    },
    onCameraModeChange: () => {
      syncCameraModesUI();
    },
    onBackdropModeChange: (mode) => {
      state.backdropMode = mode === 'campus' ? 'campus' : 'studio';
      syncBackdropUI();
    },
    onPropInteract: (type, on) => {
      sound.playProp(type, on);
    },
    onStageSummary: (summary) => {
      state.stageHiddenCount = Number(summary?.capHidden ?? summary?.hiddenCount ?? summary?.hidden ?? summary?.offStageCount ?? 0);
      state.stageHiddenIdleSubs = Number(summary?.hiddenIdleSubs ?? 0);
      renderOverflowBadge();
    },
    onCameraZoneChange: (outdoorMix, themeMode) => {
      sound.setOutdoorMix(outdoorMix, themeMode);
    },
  });
} catch (err) {
  console.error('WebGL 3D initialization failed:', err);
  office3D = {
    autoOrbit: false,
    followMode: false,
    povMode: false,
    directorTour: false,
    robots: new Map(),
    setAgents() {}, setSelected() {}, focusAgent() {}, setCameraPreset() {},
    setAutoOrbit() {}, setFollowMode: () => false, setPovMode: () => false, setDirectorTour: () => false,
    setHideIdleSubs() {}, setLabelMode: (m) => m, setBackdropMode: (m) => m,
    setFocusedSquad() {},
    setConflicts() {}, triggerAgentEvent() {}, updateWallBoard() {}, captureSnapshot: () => null,
    zoomBy() {}, resetCamera() {}, setTheme: (m) => m,
    cycleTheme: () => {
      const order = ['day', 'night', 'sunset'];
      const cur = document.documentElement.dataset.theme || 'day';
      return order[(order.indexOf(cur) + 1) % order.length];
    },
    toggleTheme() { return this.cycleTheme(); },
  };
}

office3D?.setHideIdleSubs?.(state.hideIdleSubs);
office3D?.setLabelMode?.(state.labelMode);
office3D?.setBackdropMode?.(state.backdropMode);

function fadeOnboardingToast() {
  if (els.cameraToast) els.cameraToast.classList.add('faded');
}
setTimeout(fadeOnboardingToast, 7500);

// --- Resilient SSE Stream Manager with Exponential Backoff ---

function connectStream() {
  if (state.reconnectTimer) {
    clearTimeout(state.reconnectTimer);
    state.reconnectTimer = null;
  }
  if (state.eventSource) {
    state.eventSource.close();
    state.eventSource = null;
  }
  const es = new EventSource('/api/stream');
  state.eventSource = es;

  es.addEventListener('open', () => {
    if (state.eventSource !== es) return;
    state.connected = true;
    state.reconnectAttempt = 0;
    state.lastMessageAt = Date.now();
    updateConnectionUI();
  });

  es.addEventListener('snapshot', (e) => {
    if (state.eventSource !== es) return;
    state.lastMessageAt = Date.now();
    try {
      applySnapshot(JSON.parse(e.data));
    } catch (err) {
      console.error('Failed to parse snapshot:', err);
    }
  });

  es.addEventListener('error', () => {
    if (state.eventSource !== es) return;
    state.connected = false;
    updateConnectionUI();
    if (es.readyState === EventSource.CLOSED) scheduleReconnect();
  });
}

function scheduleReconnect() {
  if (state.reconnectTimer) return;
  const base = Math.min(15000, 1000 * Math.pow(2, state.reconnectAttempt));
  const delay = base + Math.random() * 400;
  state.reconnectAttempt = Math.min(6, state.reconnectAttempt + 1);
  state.reconnectTimer = setTimeout(() => {
    state.reconnectTimer = null;
    connectStream();
  }, delay);
}

async function fetchInitialSnapshot() {
  try {
    const res = await fetch('/api/snapshot');
    if (res.ok) applySnapshot(await res.json());
  } catch (_) {}
}

function applySnapshot(snap) {
  if (!snap) return;
  state.liveSnapshot = snap;
  const nextReadOnly = Boolean(snap.read_only);
  state.readOnly = nextReadOnly;
  document.documentElement.dataset.readonly = nextReadOnly ? 'true' : 'false';
  els.readOnlyBadge?.classList.toggle('hidden', !nextReadOnly);
  if (state.replayMode) {
    checkCriticalAlerts(snap, !state.hasHydrated);
    checkPendingApprovals(snap, !state.hasHydrated);
    return;
  }
  if (snap.timestamp && snap.timestamp === state.lastSnapTs) return;
  state.lastSnapTs = snap.timestamp;
  state.snapshot = snap;

  const wasHydrated = state.hasHydrated;
  const agents = snap.agents || [];
  let codingCount = 0;
  if (wasHydrated) {
    for (const a of agents) {
      if (a.state === 'coding') codingCount++;
      const prev = state.prevAgentStates.get(a.id);
      if (prev && prev !== a.state) {
        if (a.state === 'waiting') sound.playWaiting();
        else if (a.state === 'error') sound.playError();
        else if (a.state === 'idle' && (prev === 'coding' || prev === 'running_cmd' || prev === 'thinking')) {
          sound.playComplete();
        }
      }
    }
  } else {
    for (const a of agents) if (a.state === 'coding') codingCount++;
  }
  sound.setActiveCodingCount(codingCount);

  state.prevAgentStates.clear();
  for (const a of agents) state.prevAgentStates.set(a.id, a.state);
  state.hasHydrated = true;

  throughput.ingest(snap);
  checkCriticalAlerts(snap, !wasHydrated);
  checkPendingApprovals(snap, !wasHydrated);

  if (state.selectedAgentId && !agents.some((a) => a.id === state.selectedAgentId)) {
    state.selectedAgentId = null;
    office3D.setSelected(null);
  }
  if (state.focusedSquadId && !agents.some((a) => a.id === state.focusedSquadId)) {
    setFocusedSquad(null);
  }

  markAllTabsDirty();
  renderHeaderKPIs();
  renderStage();
  scheduleFleetRender(snap, false);
  office3D.setConflicts(snap.conflicts || []);
  office3D.updateWallBoard(snap);

  const evs = snap.events || [];
  if (!wasHydrated) {
    for (const ev of evs) state.seenEventIds.add(ev.id);
  } else {
    let bursts = 0;
    for (const ev of evs) {
      if (!state.seenEventIds.has(ev.id)) {
        state.seenEventIds.add(ev.id);
        if (bursts < 4) {
          office3D.triggerAgentEvent(ev.agent_id, ev.type, ev);
          bursts++;
        }
      }
    }
    if (state.seenEventIds.size > 400) {
      state.seenEventIds = new Set(evs.map((e) => e.id));
    }
  }

  renderLiveTicker(snap);
  renderPendingApprovals(snap);
  renderOverflowBadge();
  syncCameraModesUI();
  scheduleInspectorRender(agents.length);
  if (state.opsModalOpen) renderOpsModal(snap);
  if (state.cmdPaletteOpen) renderCommandPalette();
}

function markAllTabsDirty() {
  state.dirtyTabs.activity = true;
  state.dirtyTabs.log = true;
  state.dirtyTabs.tools = true;
  state.dirtyTabs.roster = true;
}

function isSubagent(a) {
  return Boolean(a && (a.is_subagent || a.parent_id));
}

function getFilteredAgents() {
  const agents = state.snapshot?.agents || [];
  if (state.filter === 'active') return agents.filter((a) => isActiveState(a.state) || a.state === 'error');
  if (state.filter === 'subagents') return agents.filter((a) => isSubagent(a));
  if (state.filter === 'idle') return agents.filter((a) => !isActiveState(a.state) && a.state !== 'error');
  return agents;
}

// --- UI Renderers ---

function updateConnectionUI() {
  els.connectionDot?.classList.toggle('connected', state.connected && !state.replayMode);
  els.connectionDot?.classList.toggle('replay', state.replayMode);
  if (els.connectionLabel) {
    els.connectionLabel.textContent = state.replayMode ? 'REPLAY' : (state.connected ? 'LIVE' : 'OFFLINE');
  }
}

function renderHeaderKPIs() {
  const snap = state.snapshot;
  if (!snap) return;

  const agents = snap.agents || [];
  const leads = snap.stats?.lead_agents ?? agents.filter((a) => !isSubagent(a)).length;
  const subs = snap.stats?.subagents ?? agents.filter((a) => isSubagent(a)).length;

  if (els.hostLabel) els.hostLabel.textContent = snap.hostname || 'localhost';
  if (els.kpiActive) els.kpiActive.textContent = String(snap.stats?.active_agents || 0);
  if (els.kpiLeads) els.kpiLeads.textContent = String(leads);
  if (els.kpiSubs) els.kpiSubs.textContent = String(subs);
  const totalTok = (snap.stats?.tokens?.input || 0) + (snap.stats?.tokens?.output || 0);
  if (els.kpiTokens) els.kpiTokens.textContent = formatCompact(totalTok);
  if (els.kpiCost) els.kpiCost.textContent = formatUSD(snap.stats?.estimated_cost_usd || 0);

  const conflicts = snap.conflicts || [];
  els.kpiConflictPill?.classList.toggle('hidden', conflicts.length === 0);
  if (els.kpiConflicts) els.kpiConflicts.textContent = String(conflicts.length);

  const alerts = (snap.alerts || []).filter((a) => a && (a.severity === 'critical' || a.severity === 'warning'));
  els.kpiAlertPill?.classList.toggle('hidden', alerts.length === 0);
  els.kpiAlertPill?.classList.toggle('critical', alerts.some((a) => a.severity === 'critical'));
  if (els.kpiAlerts) els.kpiAlerts.textContent = String(alerts.length);

  if (snap.demo_mode && snap.demo_scale) {
    state.demoScale = snap.demo_scale;
  } else if (snap.demo_mode && !state.demoScale) {
    state.demoScale = agents.length >= 50 ? 100 : 9;
  }
  els.demoToggleBtn?.classList.toggle('active', Boolean(snap.demo_mode));
  els.demoToggleBtn?.setAttribute('aria-pressed', snap.demo_mode ? 'true' : 'false');
  if (els.demoToggleLabel) els.demoToggleLabel.textContent = snap.demo_mode ? 'Demo On' : 'Demo';
  const isDemo9 = Boolean(snap.demo_mode) && state.demoScale > 0 && state.demoScale < 50;
  const isDemo100 = Boolean(snap.demo_mode) && state.demoScale >= 50;
  els.demoStudio9Btn?.classList.toggle('active', isDemo9);
  els.demoSwarm100Btn?.classList.toggle('active', isDemo100);
  els.fleetDemo9Btn?.classList.toggle('active', isDemo9);
  els.fleetDemo100Btn?.classList.toggle('active', isDemo100);

  const working = agents.filter((a) => isActiveState(a.state) || a.state === 'error').length;
  if (els.cntAll) els.cntAll.textContent = String(agents.length);
  if (els.cntActive) els.cntActive.textContent = String(working);
  if (els.cntSubs) els.cntSubs.textContent = String(subs);
  if (els.cntIdle) els.cntIdle.textContent = String(agents.length - working);
  updateFleetTotalBadge(agents);
}

function updateFleetTotalBadge(agents) {
  if (!els.fleetTotalBadge) return;
  const count = agents?.length || 0;
  els.fleetTotalBadge.textContent = String(count);
  els.fleetTotalBadge.classList.toggle('hidden', count === 0);
}

function scheduleFleetRender(snap, immediate = false) {
  const agents = snap?.agents || [];
  updateFleetTotalBadge(agents);
  if (state.viewMode !== 'fleet') {
    if (state._fleetRenderTimer) {
      clearTimeout(state._fleetRenderTimer);
      state._fleetRenderTimer = null;
    }
    return;
  }
  if (immediate) {
    if (state._fleetRenderTimer) {
      clearTimeout(state._fleetRenderTimer);
      state._fleetRenderTimer = null;
    }
    renderFleetMatrix(snap);
    return;
  }
  const elapsed = Date.now() - (state._lastFleetRenderAt || 0);
  if (elapsed >= 220 && !state._fleetRenderTimer) {
    renderFleetMatrix(snap);
    return;
  }
  if (!state._fleetRenderTimer) {
    const wait = Math.max(40, 220 - elapsed);
    state._fleetRenderTimer = setTimeout(() => {
      state._fleetRenderTimer = null;
      if (state.viewMode === 'fleet' && state.snapshot) {
        renderFleetMatrix(state.snapshot);
      }
    }, wait);
  }
}

function scheduleInspectorRender(agentsCount) {
  if (agentsCount <= 30) {
    if (state._inspectorRenderTimer) {
      clearTimeout(state._inspectorRenderTimer);
      state._inspectorRenderTimer = null;
    }
    renderInspector();
    return;
  }
  if (!state.drawerOpen) {
    if (els.conflictBanner && state.snapshot) {
      const conflicts = state.snapshot.conflicts || [];
      els.conflictBanner.classList.toggle('hidden', conflicts.length === 0);
    }
    return;
  }
  const elapsed = Date.now() - (state._lastInspectorRenderAt || 0);
  if (elapsed >= 200 && !state._inspectorRenderTimer) {
    renderInspector();
    return;
  }
  if (!state._inspectorRenderTimer) {
    const wait = Math.max(40, 200 - elapsed);
    state._inspectorRenderTimer = setTimeout(() => {
      state._inspectorRenderTimer = null;
      if (state.snapshot) renderInspector();
    }, wait);
  }
}

function formatAgentLiveLine(agent) {
  if (!agent) return 'Standby';
  const tool = (agent.current_tool || '').trim();
  const file = (agent.current_file || '').trim();
  let shortFile = file;
  if (file) {
    const segs = file.split('/').filter(Boolean);
    shortFile = segs.length > 3 ? segs.slice(-3).join('/') : file;
  }
  if (tool && shortFile) return `${tool} · ${shortFile}`;
  if (shortFile) return shortFile;
  if (tool && agent.current_action) return `${tool} · ${agent.current_action}`;
  if (tool) return tool;
  return agent.current_action || 'Standby';
}

function renderFleetMatrix(snap) {
  state._lastFleetRenderAt = Date.now();
  const rawAgents = snap?.agents || [];
  const agents = rawAgents.filter((a) => !a.archived && a.state !== 'archived');
  updateFleetTotalBadge(agents);

  if (state.viewMode !== 'fleet') return;

  const conflicts = snap?.conflicts || [];
  const conflictAgentIds = new Set();
  for (const c of conflicts) {
    for (const id of (c.agent_ids || [])) conflictAgentIds.add(id);
  }

  const isWorking = (a) => isActiveState(a.state) || a.state === 'error';
  const needsAttention = (a) => a.state === 'error' || a.state === 'waiting' || conflictAgentIds.has(a.id);

  // Group into Lead -> Subagent clusters
  const leads = [];
  const subsByParent = new Map();
  const orphanSubs = [];
  const leadIds = new Set(agents.filter((a) => !isSubagent(a)).map((a) => a.id));

  for (const a of agents) {
    if (!isSubagent(a)) {
      leads.push(a);
    } else if (a.parent_id && leadIds.has(a.parent_id)) {
      if (!subsByParent.has(a.parent_id)) subsByParent.set(a.parent_id, []);
      subsByParent.get(a.parent_id).push(a);
    } else {
      orphanSubs.push(a);
    }
  }

  const activeCount = snap?.stats?.active_agents ?? agents.filter((a) => isActiveState(a.state)).length;
  const workingCount = agents.filter(isWorking).length;
  const attnCount = agents.filter(needsAttention).length;
  const subsCount = agents.filter(isSubagent).length;
  const idleCount = Math.max(0, agents.length - workingCount);
  const cost = snap?.stats?.estimated_cost_usd ?? agents.reduce((s, a) => s + (a.estimated_cost_usd || 0), 0);
  const swarmCount = leads.length + (orphanSubs.length > 0 ? 1 : 0);

  if (els.fleetSummaryLine) {
    els.fleetSummaryLine.textContent = `${agents.length} agents · ${swarmCount} swarms · ${activeCount} active · ${formatUSD(cost)}`;
  }
  if (els.fcAll) els.fcAll.textContent = String(agents.length);
  if (els.fcAttn) els.fcAttn.textContent = String(attnCount);
  if (els.fcActive) els.fcActive.textContent = String(workingCount);
  if (els.fcSubs) els.fcSubs.textContent = String(subsCount);
  if (els.fcIdle) els.fcIdle.textContent = String(idleCount);

  // Pinned Attention Bar
  if (els.fleetAttentionBar) {
    const chips = [];
    for (const a of agents) {
      if (a.state === 'error') {
        const shortName = (a.role || (a.name || a.id).split('·')[0]).trim();
        chips.push(`<button type="button" class="fleet-attn-chip attn-chip attn-error" data-select-agent="${esc(a.id)}">⚠ Error: ${esc(shortName)}</button>`);
      }
    }
    for (const c of conflicts) {
      const base = (c.file_path || 'file').split('/').pop() || 'file';
      const targetId = c.agent_ids?.[0] || '';
      chips.push(`<button type="button" class="fleet-attn-chip attn-chip attn-conflict" data-select-agent="${esc(targetId)}">⚡ Conflict: ${esc(base)}</button>`);
    }
    for (const a of agents) {
      if (a.state === 'waiting') {
        const shortName = (a.role || (a.name || a.id).split('·')[0]).trim();
        chips.push(`<button type="button" class="fleet-attn-chip attn-chip attn-waiting" data-select-agent="${esc(a.id)}">? Waiting: ${esc(shortName)}</button>`);
      }
    }
    if (chips.length > 0) {
      const capped = chips.length > 18 ? `${chips.slice(0, 18).join('')}<span class="fleet-attn-more">+${chips.length - 18} more</span>` : chips.join('');
      els.fleetAttentionBar.innerHTML = capped;
      els.fleetAttentionBar.classList.remove('hidden');
    } else {
      els.fleetAttentionBar.classList.add('hidden');
      els.fleetAttentionBar.innerHTML = '';
    }
  }

  if (state.fleetView === 'topology') {
    els.fleetSwarmGrid?.classList.add('hidden');
    els.fleetTopologyView?.classList.remove('hidden');
    renderFleetTopology(snap);
    return;
  }

  els.fleetTopologyView?.classList.add('hidden');
  els.fleetSwarmGrid?.classList.remove('hidden');

  if (!els.fleetSwarmGrid) return;

  const q = state.fleetQuery.trim().toLowerCase();
  const matchesQuery = (a) => {
    if (!q) return true;
    return (
      (a.name || '').toLowerCase().includes(q) ||
      (a.id || '').toLowerCase().includes(q) ||
      (a.kind || '').toLowerCase().includes(q) ||
      (a.role || '').toLowerCase().includes(q) ||
      (a.workspace || '').toLowerCase().includes(q) ||
      (a.project || '').toLowerCase().includes(q) ||
      (a.git_branch || '').toLowerCase().includes(q) ||
      (a.current_file || '').toLowerCase().includes(q) ||
      (a.current_tool || '').toLowerCase().includes(q) ||
      (a.current_action || '').toLowerCase().includes(q)
    );
  };

  const clusters = leads.map((lead) => ({
    lead,
    subs: subsByParent.get(lead.id) || [],
    isOrphanGroup: false,
  }));
  if (orphanSubs.length > 0) {
    const first = orphanSubs[0];
    clusters.push({
      lead: {
        id: first.id,
        name: 'Standalone Subagents',
        kind: first.kind || 'custom',
        state: orphanSubs.some((s) => s.state === 'error')
          ? 'error'
          : (orphanSubs.some((s) => s.state === 'waiting')
            ? 'waiting'
            : (orphanSubs.some((s) => isActiveState(s.state)) ? 'coding' : 'idle')),
        workspace: first.workspace || '',
        project: first.project || '',
        git_branch: first.git_branch || '',
        current_tool: first.current_tool || '',
        current_file: first.current_file || '',
        current_action: `${orphanSubs.length} detached subagent${orphanSubs.length === 1 ? '' : 's'}`,
        tokens: { input: 0, output: 0 },
        estimated_cost_usd: 0,
      },
      subs: orphanSubs,
      isOrphanGroup: true,
    });
  }

  const filteredClusters = [];
  for (const cl of clusters) {
    const members = cl.isOrphanGroup ? cl.subs : [cl.lead, ...cl.subs];
    if (q && !members.some(matchesQuery)) continue;

    if (state.fleetFilter === 'attention' && !members.some(needsAttention)) continue;
    if (state.fleetFilter === 'active' && !members.some(isWorking)) continue;
    if (state.fleetFilter === 'subagents' && cl.subs.length === 0) continue;
    if (state.fleetFilter === 'idle' && !members.some((m) => !isWorking(m))) continue;

    const hasError = members.some((m) => m.state === 'error' || conflictAgentIds.has(m.id));
    const hasWaiting = members.some((m) => m.state === 'waiting');
    const hasAlert = hasError || hasWaiting;
    const activeMembers = members.filter(isWorking).length;
    filteredClusters.push({ ...cl, hasAlert, alertRank: hasError ? 2 : (hasWaiting ? 1 : 0), activeMembers });
  }

  filteredClusters.sort((a, b) => {
    if (a.hasAlert !== b.hasAlert) return a.hasAlert ? -1 : 1;
    if (a.alertRank !== b.alertRank) return b.alertRank - a.alertRank;
    if (a.activeMembers !== b.activeMembers) return b.activeMembers - a.activeMembers;
    return (a.lead.name || a.lead.id || '').localeCompare(b.lead.name || b.lead.id || '');
  });

  if (filteredClusters.length === 0) {
    els.fleetSwarmGrid.innerHTML = `<div class="fleet-empty">${agents.length === 0 ? 'No active agents detected. Launch Studio 9 or Swarm 100 to preview the Spatial Fleet Matrix.' : 'No swarms match this filter.'}</div>`;
    return;
  }

  const subPriority = (s) => {
    if (s.state === 'error') return 0;
    if (conflictAgentIds.has(s.id)) return 1;
    if (s.state === 'waiting') return 2;
    if (isActiveState(s.state)) return 3;
    return 4;
  };

  const cardsHtml = filteredClusters.map((cl) => {
    const { lead, subs, hasAlert, isOrphanGroup } = cl;
    const theme = KIND_THEME[lead.kind] || KIND_THEME.custom;
    const isLeadSelected = !isOrphanGroup && lead.id === state.selectedAgentId;
    const isSquadFocused = !isOrphanGroup && lead.id === state.focusedSquadId;

    const wsName = (lead.workspace || lead.project || '').split('/').filter(Boolean).pop() || '';
    const metaParts = [];
    if (wsName) metaParts.push(wsName);
    if (lead.git_branch) metaParts.push(`⎇ ${lead.git_branch}`);
    if (!metaParts.length) metaParts.push(lead.model || theme.name);
    const metaText = metaParts.join(' · ');
    const leadZone = getAgentZoneLabel(lead);
    const liveText = formatAgentLiveLine(lead);

    const leadUsed = (lead.tokens?.input || 0) + (lead.tokens?.output || 0);
    const leadLimit = getContextLimit(lead.model, lead.kind);
    const rawCtxPct = (leadUsed / leadLimit) * 100;
    const ctxPctLabel = rawCtxPct >= 100 ? `${(leadUsed / leadLimit).toFixed(1)}×` : `${Math.round(rawCtxPct)}%`;

    let clusterTok = isOrphanGroup ? 0 : leadUsed;
    let clusterCost = isOrphanGroup ? 0 : (lead.estimated_cost_usd || 0);
    for (const s of subs) {
      clusterTok += (s.tokens?.input || 0) + (s.tokens?.output || 0);
      clusterCost += (s.estimated_cost_usd || 0);
    }

    let subGridHtml = '';
    if (subs.length > 0) {
      const sortedSubs = [...subs].sort((a, b) => {
        const pa = subPriority(a);
        const pb = subPriority(b);
        if (pa !== pb) return pa - pb;
        if (q) {
          const ma = matchesQuery(a) ? 0 : 1;
          const mb = matchesQuery(b) ? 0 : 1;
          if (ma !== mb) return ma - mb;
        }
        return (a.role || a.name || a.id).localeCompare(b.role || b.name || b.id);
      });
      const maxVisible = 16;
      const visibleSubs = sortedSubs.slice(0, maxVisible);
      const overflowSubs = sortedSubs.slice(maxVisible);
      const tiles = visibleSubs.map((sub) => {
        const sm = STATE_META[sub.state] || STATE_META.idle;
        const subName = sub.role || (sub.name || sub.id).split('·')[0].trim();
        const subSel = sub.id === state.selectedAgentId ? ' selected' : '';
        const subTip = `${sub.name || sub.id} · ${sm.label} · ${formatAgentLiveLine(sub)}`;
        return `<button type="button" class="swarm-sub-tile${subSel}" data-select-agent="${esc(sub.id)}" data-state="${esc(sub.state)}" title="${esc(subTip)}"><i class="dot state-${esc(sub.state)}"></i><span class="sub-tile-name">${esc(subName)}</span><span class="sub-tile-state">${esc(sm.short || sm.label)}</span></button>`;
      });
      if (overflowSubs.length > 0) {
        const overflowIdle = overflowSubs.filter((s) => !isWorking(s)).length;
        const moreLabel = overflowIdle === overflowSubs.length
          ? `+${overflowSubs.length} idle`
          : `+${overflowSubs.length} more`;
        tiles.push(`<div class="swarm-sub-tile swarm-sub-more" title="${overflowSubs.length} additional subagents">${esc(moreLabel)}</div>`);
      }
      subGridHtml = `<div class="swarm-sub-grid">${tiles.join('')}</div>`;
    }

    const focusBtnHtml = isOrphanGroup
      ? ''
      : `<button type="button" class="swarm-3d-btn${isSquadFocused ? ' active' : ''}" data-focus-squad="${esc(lead.id)}" title="Focus this squad in 3D Studio">3D Bay</button>`;

    return `
      <article class="swarm-card${hasAlert ? ' has-alert' : ''}${isLeadSelected ? ' selected' : ''}">
        <div class="swarm-head">
          <button type="button" class="swarm-lead-btn" data-select-agent="${esc(lead.id)}">
            <div class="kind-avatar" data-kind="${esc(lead.kind)}">${esc(isOrphanGroup ? 'SUB' : theme.label)}</div>
            <div class="swarm-lead-info">
              <div class="swarm-lead-name">${esc(lead.name || lead.id)}</div>
              <div class="swarm-lead-meta">
                <span>${esc(metaText)}</span>
                <span class="swarm-zone-tag"><i class="dot state-${esc(lead.state)}"></i>${esc(leadZone)}</span>
              </div>
            </div>
          </button>
          ${focusBtnHtml}
        </div>
        <div class="swarm-live" title="${esc(liveText)}">${esc(liveText)}</div>
        <div class="swarm-stats">
          <span>${formatCompact(clusterTok)} tok</span>
          <span>Ctx ${esc(ctxPctLabel)}</span>
          <span>${formatUSD(clusterCost)}</span>
          ${subs.length > 0 ? `<span>${subs.length} sub${subs.length === 1 ? '' : 's'}</span>` : ''}
        </div>
        ${subGridHtml}
      </article>
    `;
  }).join('');

  els.fleetSwarmGrid.innerHTML = cardsHtml;
}

function renderFleetTopology(snap) {
  if (!els.fleetTopologyView) return;
  const agents = snap?.agents || [];
  const an = snap?.analytics || {};
  const q = state.fleetQuery.trim().toLowerCase();
  const agentById = new Map(agents.map((a) => [a.id, a]));
  const conflicts = snap?.conflicts || [];
  const conflictFileSet = new Set(conflicts.map((c) => String(c.file_path || '')));

  // 1. Package Overlaps
  const rawOverlaps = Array.isArray(an.package_overlaps) ? an.package_overlaps : [];
  const overlaps = rawOverlaps.filter((o) => {
    if (!o) return false;
    if (!q) return true;
    const dir = String(o.directory || o.package || o.dir || o.path || '').toLowerCase();
    const names = (o.agent_names || o.agents || []).map((x) => (typeof x === 'string' ? x : (x?.name || x?.id || ''))).join(' ').toLowerCase();
    const files = (o.files || []).join(' ').toLowerCase();
    return dir.includes(q) || names.includes(q) || files.includes(q);
  });

  const overlapsHtml = overlaps.length
    ? `<div class="topo-overlap-grid">${overlaps.map((o) => {
        const dir = String(o.directory || o.package || o.dir || o.path || '.');
        const ids = Array.isArray(o.agent_ids) ? o.agent_ids : [];
        const names = Array.isArray(o.agent_names) ? o.agent_names : [];
        const agentObjs = Array.isArray(o.agents) ? o.agents : [];
        const pills = [];
        if (ids.length) {
          ids.forEach((id, idx) => {
            const ag = agentById.get(id);
            const label = (names[idx] || ag?.name || id).split('·')[0].trim();
            const st = ag?.state || 'coding';
            pills.push(`<button type="button" class="topo-agent-pill" data-select-agent="${esc(id)}"><i class="dot state-${esc(st)}"></i>${esc(label)}</button>`);
          });
        } else if (agentObjs.length) {
          agentObjs.forEach((item) => {
            const id = typeof item === 'string' ? item : (item?.id || item?.agent_id || '');
            const ag = id ? agentById.get(id) : null;
            const label = (typeof item === 'string' ? (ag?.name || item) : (item?.name || ag?.name || id)).split('·')[0].trim();
            const st = ag?.state || 'coding';
            if (id) {
              pills.push(`<button type="button" class="topo-agent-pill" data-select-agent="${esc(id)}"><i class="dot state-${esc(st)}"></i>${esc(label)}</button>`);
            } else if (label) {
              pills.push(`<span class="topo-agent-pill">${esc(label)}</span>`);
            }
          });
        }
        const files = Array.isArray(o.files) ? o.files : [];
        const fileCount = Number(o.file_count ?? files.length) || 0;
        const agentCount = Number(o.agent_count ?? (ids.length || agentObjs.length)) || 0;
        const isCritical = String(o.severity || '').toLowerCase() === 'critical' ||
          String(o.severity || '').toLowerCase() === 'high' ||
          agentCount >= 3 ||
          files.some((fp) => conflictFileSet.has(fp));
        const filesPreview = files.length
          ? `<div class="topo-overlap-files" title="${esc(files.join(', '))}">${esc(files.slice(0, 4).map((fp) => fp.split('/').pop()).join(', '))}${files.length > 4 ? ` +${files.length - 4}` : ''}</div>`
          : '';
        return `
          <div class="topo-overlap-card${isCritical ? ' is-critical' : ''}">
            <div class="topo-overlap-head">
              <span class="topo-overlap-dir" title="${esc(dir)}">${esc(dir)}</span>
              <span class="topo-overlap-count">${agentCount} agents${fileCount ? ` · ${fileCount} file${fileCount === 1 ? '' : 's'}` : ''}</span>
            </div>
            <div class="topo-agent-pills">${pills.join('')}</div>
            ${filesPreview}
          </div>
        `;
      }).join('')}</div>`
    : `<div class="topo-empty-inline"><span>${q ? 'No package overlaps match this filter.' : 'No concurrent package overlaps — agents are working in cleanly separated directories.'}</span></div>`;

  // 2. File Hotspots
  const rawHotspots = Array.isArray(an.file_hotspots) ? an.file_hotspots : [];
  const hotspots = rawHotspots.filter((h) => {
    if (!h) return false;
    if (!q) return true;
    const fp = String(h.file_path || h.path || h.file || '').toLowerCase();
    const names = (h.agent_names || h.agent_ids || []).join(' ').toLowerCase();
    return fp.includes(q) || names.includes(q);
  });

  const hotspotsHtml = hotspots.length
    ? `<div class="topo-hotspot-list">${hotspots.slice(0, 30).map((h) => {
        const fp = String(h.file_path || h.path || h.file || '');
        const parts = fp.split('/');
        const base = parts.pop() || fp;
        const dir = parts.join('/') || '/';
        const touches = Number(h.edit_count ?? h.touches ?? h.count ?? h.edits ?? 0) || 0;
        const agentIds = Array.isArray(h.agent_ids) ? h.agent_ids : [];
        const agentCount = Number(h.agent_count ?? agentIds.length) || 0;
        const primaryAgentId = agentIds[0] || h.agent_id || '';
        const isConflict = Boolean(h.has_conflict || h.conflict || conflictFileSet.has(fp));
        const isHot = touches >= 4 || agentCount >= 2;
        const badgeCls = isConflict ? ' is-conflict' : (isHot ? ' is-hot' : '');
        const countParts = [];
        if (touches > 0) countParts.push(`${touches} edit${touches === 1 ? '' : 's'}`);
        if (agentCount > 0) countParts.push(`${agentCount} ag`);
        if (isConflict) countParts.push('conflict');
        return `
          <div class="topo-hotspot-row" role="button" tabindex="0" data-open-diff="${esc(fp)}" data-diff-agent="${esc(primaryAgentId)}" title="${esc(fp)}">
            <div class="topo-hotspot-main">
              <div class="topo-hotspot-file">${esc(base)}</div>
              <div class="topo-hotspot-dir">${esc(dir)}</div>
            </div>
            <div class="topo-hotspot-right">
              ${countParts.length ? `<span class="topo-hotspot-badge${badgeCls}">${esc(countParts.join(' · '))}</span>` : ''}
              <span class="file-diff-hint">Diff ↗</span>
              <button type="button" class="file-open-btn" data-open-editor="${esc(fp)}" data-editor-agent="${esc(primaryAgentId)}" title="Open file in VS Code / Cursor">Open ↗</button>
            </div>
          </div>
        `;
      }).join('')}</div>`
    : `<div class="topo-empty-inline"><span>${q ? 'No file hotspots match this filter.' : 'No file edit hotspots recorded yet.'}</span></div>`;

  // 3. Managed Isolated Worktrees
  const rawRuns = Array.isArray(state.managedRuns) ? state.managedRuns : [];
  const runs = rawRuns.filter((r) => {
    if (!r) return false;
    if (!q) return true;
    const hay = [r.id, r.agent_id, r.agent_kind, r.branch, r.branch_name, r.worktree_path, r.repo_path, r.status, r.prompt].join(' ').toLowerCase();
    return hay.includes(q);
  });

  const runsHtml = runs.length
    ? `<div class="topo-worktree-list">${runs.map((r) => {
        const st = normalizeRunStatus(r);
        const running = st === 'running';
        const merged = Boolean(r.merged || st === 'merged');
        const cleaned = Boolean(r.cleaned || st === 'cleaned');
        const hasWorktree = Boolean(r.worktree_path || r.use_worktree);
        const branch = r.branch || r.branch_name || 'detached';
        const hasBranch = Boolean((r.branch || r.branch_name || '').trim() && branch !== 'detached');
        const wtPath = r.worktree_path || r.repo_path || '';
        const wtBase = wtPath.split('/').filter(Boolean).pop() || wtPath || 'workspace';
        const kindKey = r.agent_kind || 'custom';
        const theme = KIND_THEME[kindKey] || KIND_THEME.custom;
        const busy = state._runActionInFlight.has(r.id);
        const ciInfo = state.runCIStatus.get(r.id) || null;
        const prUrl = state.runPRUrls.get(r.id) || r.pr_url || '';
        const ciClass = ciInfo?.state === 'passing' ? ' is-pass' : (ciInfo?.state === 'failing' ? ' is-fail' : '');
        const fixAlertClass = ciInfo?.state === 'failing' ? ' is-alert' : '';
        const inspectBtn = r.agent_id
          ? `<button type="button" class="pty-action-btn" data-inspect-run-agent="${esc(r.agent_id)}">Inspect Terminal</button>`
          : '';
        const stopBtn = running
          ? `<button type="button" class="pty-action-btn danger" data-run-stop="${esc(r.id)}"${busy ? ' disabled' : ''}>Stop</button>`
          : '';
        const mergeBtn = !running && !merged && hasWorktree
          ? `<button type="button" class="pty-action-btn merge" data-run-merge="${esc(r.id)}"${busy ? ' disabled' : ''}>Merge</button>`
          : '';
        const prBtn = hasBranch && !running
          ? `<button type="button" class="pty-action-btn pr" data-run-pr="${esc(r.id)}"${busy ? ' disabled' : ''}>Create PR</button>`
          : '';
        const ciBtn = hasBranch && !running
          ? `<button type="button" class="pty-action-btn ci${ciClass}" data-run-ci="${esc(r.id)}"${busy ? ' disabled' : ''}>CI</button>`
          : '';
        const fixCiBtn = hasBranch && !running
          ? `<button type="button" class="pty-action-btn fix-ci${fixAlertClass}" data-run-fix-ci="${esc(r.id)}"${busy ? ' disabled' : ''}>Fix CI</button>`
          : '';
        const cleanBtn = !running && !cleaned && hasWorktree
          ? `<button type="button" class="pty-action-btn" data-run-cleanup="${esc(r.id)}"${busy ? ' disabled' : ''}>Clean Worktree</button>`
          : '';
        const ciStrip = (ciInfo || prUrl)
          ? `<div class="pty-ci-strip${ciClass}">
               <span>${esc(ciInfo?.summary || 'PR ready')}</span>
               ${prUrl ? `<a class="pty-pr-link" href="${esc(prUrl)}" target="_blank" rel="noopener noreferrer">Open PR ↗</a>` : ''}
             </div>`
          : '';
        return `
          <article class="topo-worktree-card">
            <div class="topo-wt-head">
              <div class="topo-wt-title">
                <div class="kind-avatar" data-kind="${esc(kindKey)}">${esc(theme.label)}</div>
                <span class="topo-wt-title-text" title="${esc(branch)}">⎇ ${esc(branch)}</span>
              </div>
              <span class="pty-status-pill" data-status="${esc(st)}">${esc(st)}</span>
            </div>
            <div class="topo-wt-path" title="${esc(wtPath)}">${esc(wtBase)}${r.started_at ? ` · ${esc(timeAgo(r.started_at))}` : ''}</div>
            ${r.prompt ? `<div class="topo-wt-prompt" title="${esc(r.prompt)}">${esc(r.prompt)}</div>` : ''}
            ${ciStrip}
            <div class="topo-wt-actions">
              ${inspectBtn}
              ${stopBtn}
              ${mergeBtn}
              ${prBtn}
              ${ciBtn}
              ${fixCiBtn}
              ${cleanBtn}
            </div>
          </article>
        `;
      }).join('')}</div>`
    : `<div class="topo-empty-inline">
        <span>${q ? 'No managed worktrees match this filter.' : 'No managed worktree agents launched yet. Spawn an isolated agent to prevent file conflicts.'}</span>
        <button type="button" class="btn btn-primary" data-open-spawn="1">+ Spawn Agent</button>
      </div>`;

  els.fleetTopologyView.innerHTML = `
    <section class="topo-section">
      <div class="topo-section-head">
        <span class="topo-section-title">Package Overlaps</span>
        <span class="topo-section-meta">${overlaps.length} concurrent director${overlaps.length === 1 ? 'y' : 'ies'}</span>
      </div>
      <div class="topo-section-body">${overlapsHtml}</div>
    </section>

    <section class="topo-section">
      <div class="topo-section-head">
        <span class="topo-section-title">File Hotspots</span>
        <span class="topo-section-meta">${hotspots.length} active file${hotspots.length === 1 ? '' : 's'}</span>
      </div>
      <div class="topo-section-body">${hotspotsHtml}</div>
    </section>

    <section class="topo-section">
      <div class="topo-section-head">
        <span class="topo-section-title">Managed Isolated Worktrees</span>
        <span class="topo-section-meta">${runs.length} run${runs.length === 1 ? '' : 's'}</span>
      </div>
      <div class="topo-section-body">${runsHtml}</div>
    </section>
  `;
}

function setFleetView(view) {
  state.fleetView = view === 'topology' ? 'topology' : 'swarms';
  document.querySelectorAll('.fleet-subview-btn[data-fleet-view]').forEach((b) => {
    const act = b.dataset.fleetView === state.fleetView;
    b.classList.toggle('active', act);
    b.setAttribute('aria-pressed', act ? 'true' : 'false');
  });
  if (state.fleetView === 'topology') {
    fetchManagedRuns(false);
  }
  if (state.viewMode === 'fleet') {
    renderFleetMatrix(state.snapshot || { agents: [], conflicts: [], stats: {}, analytics: {} });
  }
}

function setViewMode(mode) {
  const next = mode === 'fleet' ? 'fleet' : '3d';
  state.viewMode = next;
  const isFleet = next === 'fleet';
  els.fleetMatrixView?.classList.toggle('hidden', !isFleet);
  els.viewModeToggleBtn?.classList.toggle('active', isFleet);
  els.viewModeToggleBtn?.setAttribute('aria-pressed', isFleet ? 'true' : 'false');
  if (isFleet) {
    setMorePopoverOpen(false);
    if (state.fleetView === 'topology') fetchManagedRuns(false);
    scheduleFleetRender(state.snapshot || { agents: [], conflicts: [], stats: {} }, true);
  } else if (state._fleetRenderTimer) {
    clearTimeout(state._fleetRenderTimer);
    state._fleetRenderTimer = null;
  }
}

function setFleetFilter(mode) {
  state.fleetFilter = mode || 'all';
  document.querySelectorAll('[data-fleet-filter]').forEach((b) => {
    const act = (b.dataset.fleetFilter || 'all') === state.fleetFilter;
    b.classList.toggle('active', act);
    b.setAttribute('aria-pressed', act ? 'true' : 'false');
  });
  if (state.snapshot) scheduleFleetRender(state.snapshot, true);
}

function setFocusedSquad(leadId) {
  state.focusedSquadId = leadId || null;
  office3D?.setFocusedSquad?.(state.focusedSquadId);
  if (state.focusedSquadId) {
    setViewMode('3d');
    const lead = (state.snapshot?.agents || []).find((a) => a.id === state.focusedSquadId);
    const label = lead ? (lead.name || lead.id) : state.focusedSquadId;
    if (els.squadFocusText) els.squadFocusText.textContent = `Squad: ${label}`;
    els.squadFocusPill?.classList.remove('hidden');
  } else {
    els.squadFocusPill?.classList.add('hidden');
  }
}

function renderStage() {
  const agents = state.snapshot?.agents || [];
  const filtered = getFilteredAgents();
  office3D.setAgents(filtered);
  office3D.setSelected(state.selectedAgentId);

  const hasAny = agents.length > 0;
  els.emptyState?.classList.toggle('hidden', hasAny);
  const filterEmpty = hasAny && filtered.length === 0;
  els.filterEmptyPill?.classList.toggle('hidden', !filterEmpty);
  if (filterEmpty && els.filterEmptyText) {
    els.filterEmptyText.textContent = state.filter === 'subagents'
      ? 'No subagents active in Pod Lab'
      : (state.filter === 'idle' ? 'No robots relaxing in Lounge' : 'No robots currently working');
  }
}

function renderInspector() {
  state._lastInspectorRenderAt = Date.now();
  const snap = state.snapshot;
  if (!snap) return;

  const conflicts = snap.conflicts || [];
  if (els.conflictBanner) {
    if (conflicts.length > 0) {
      const c = conflicts[0] || {};
      const base = (c.file_path || 'file').split('/').pop();
      const extra = conflicts.length > 1 ? ` (+${conflicts.length - 1} more)` : '';
      els.conflictBanner.classList.remove('hidden');
      els.conflictBanner.dataset.agentId = c.agent_ids?.[0] || '';
      els.conflictBanner.textContent = `⚠ Collision on ${base}: ${(c.agent_names || []).join(' + ')}${extra}`;
    } else {
      els.conflictBanner.classList.add('hidden');
    }
  }

  const agents = snap.agents || [];
  const selected = agents.find((a) => a.id === state.selectedAgentId) || null;
  renderInspectorHeader(selected, snap);

  const filteredEvs = selected ? (snap.events || []).filter((e) => e.agent_id === selected.id) : (snap.events || []);
  if (els.tabActivityCount) els.tabActivityCount.textContent = String(filteredEvs.length);
  if (els.tabRosterCount) els.tabRosterCount.textContent = String(agents.length);

  if (state.activeTab === 'activity' && state.dirtyTabs.activity) {
    renderActivityTab(filteredEvs);
    state.dirtyTabs.activity = false;
  } else if (state.activeTab === 'log' && state.dirtyTabs.log) {
    renderLogTab(selected, false);
    state.dirtyTabs.log = false;
  } else if (state.activeTab === 'tools' && state.dirtyTabs.tools) {
    renderToolsTab(selected, agents);
    state.dirtyTabs.tools = false;
  } else if (state.activeTab === 'roster' && state.dirtyTabs.roster) {
    renderRosterTab(agents);
    state.dirtyTabs.roster = false;
  }
}

let _sparkSeq = 0;
function computeSparklineGeometry(buckets, w = 104, h = 18) {
  const max = Math.max(100, ...buckets);
  const padR = 3;
  const padY = 2.5;
  const plotW = Math.max(1, w - padR);
  const plotH = Math.max(2, h - padY * 2);
  const pts = buckets.map((v, i) => {
    const x = (i / Math.max(1, buckets.length - 1)) * plotW;
    const y = h - padY - (v / max) * plotH;
    return [x, y];
  });
  const lineD = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
  const areaD = `${lineD} L${plotW.toFixed(1)},${h} L0,${h} Z`;
  const last = pts[pts.length - 1] || [0, h - padY];
  return { w, h, plotW, padY, lineD, areaD, last };
}

function buildSparklineSVG(buckets, strokeVar, w = 104, h = 18) {
  const { plotW, padY, lineD, areaD, last } = computeSparklineGeometry(buckets, w, h);
  const gradId = `spkGrad_${++_sparkSeq}`;

  return `
    <svg viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" class="sparkline-svg" aria-hidden="true">
      <defs>
        <linearGradient id="${gradId}" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="var(${strokeVar})" stop-opacity="0.22"/>
          <stop offset="100%" stop-color="var(${strokeVar})" stop-opacity="0"/>
        </linearGradient>
      </defs>
      <line x1="0" y1="${(h - padY).toFixed(1)}" x2="${plotW.toFixed(1)}" y2="${(h - padY).toFixed(1)}" stroke="var(--border)" stroke-dasharray="2 2" stroke-width="0.75"/>
      <path class="spk-area" d="${areaD}" fill="url(#${gradId})"/>
      <path class="spk-line" d="${lineD}" fill="none" stroke="var(${strokeVar})" stroke-width="1.35" stroke-linejoin="round" stroke-linecap="round"/>
      <circle class="spk-dot" cx="${last[0].toFixed(1)}" cy="${last[1].toFixed(1)}" r="2" fill="var(${strokeVar})"/>
    </svg>
  `;
}

function patchSparklineInPlace(slotEl, buckets) {
  if (!slotEl) return;
  const area = slotEl.querySelector('.spk-area');
  const line = slotEl.querySelector('.spk-line');
  const dot = slotEl.querySelector('.spk-dot');
  if (!area || !line || !dot) return;
  const w = Number(slotEl.dataset.w) || 104;
  const h = Number(slotEl.dataset.h) || 18;
  const { lineD, areaD, last } = computeSparklineGeometry(buckets, w, h);
  area.setAttribute('d', areaD);
  line.setAttribute('d', lineD);
  dot.setAttribute('cx', last[0].toFixed(1));
  dot.setAttribute('cy', last[1].toFixed(1));
}

function getContextLimit(model, kind) {
  const m = (model || '').toLowerCase();
  const k = (kind || '').toLowerCase();

  if (m.includes('gemini')) {
    if (m.includes('gemini-3') || m.includes('2m') || m.includes('gemini-1.5-pro')) return 2_000_000;
    return 1_000_000;
  }
  if (m.includes('claude') || m.includes('opus') || m.includes('sonnet') || m.includes('haiku')) {
    if (m.includes('1m')) return 1_000_000;
    return 200_000;
  }
  if (m.includes('gpt-4.1')) return 1_000_000;
  if (m.includes('gpt-5')) return 400_000;
  if (m.includes('codex')) return 400_000;
  if (m.includes('o3') || m.includes('o4') || m.includes('o1')) return 200_000;
  if (m.includes('gpt-4o') || m.includes('deepseek') || m.includes('qwen')) return 128_000;

  if (k === 'gemini' || k === 'antigravity') return 1_000_000;
  if (k === 'codex') return 400_000;
  return 200_000;
}

function refreshSparklineOnly() {
  const slotEl = document.getElementById('sparklineSlot');
  if (!slotEl) return;
  const agentId = state.selectedAgentId || null;
  const series = throughput.getSeries(agentId);
  const rateEl = document.getElementById('throughputRate');
  if (rateEl) rateEl.textContent = `${formatCompact(series.perMin)}/m`;
  patchSparklineInPlace(slotEl, series.buckets);
}

function renderLiveTicker(snap) {
  if (!els.liveTicker) return;
  const latest = snap?.events?.[0];
  if (!latest) {
    els.liveTicker.classList.add('hidden');
    els.cameraToast?.classList.remove('lift-over-ticker');
    return;
  }
  els.liveTicker.classList.remove('hidden');
  els.cameraToast?.classList.add('lift-over-ticker');
  els.liveTicker.dataset.agentId = latest.agent_id || '';
  const type = latest.type || 'status';
  if (els.tickerBadge) {
    els.tickerBadge.className = `ev-type-badge ev-${type}`;
    els.tickerBadge.textContent = formatEventType(type);
  }
  const shortName = (latest.agent_name || latest.agent_id || 'Agent').split('·')[0].trim();
  if (els.tickerAgent) els.tickerAgent.textContent = shortName;
  if (els.tickerSummary) els.tickerSummary.textContent = latest.summary || latest.tool || 'Active';
  if (els.tickerTime) {
    els.tickerTime.dataset.ts = latest.timestamp || '';
    els.tickerTime.textContent = timeAgo(latest.timestamp);
  }
}

function getAgentZoneLabel(a) {
  const sm = STATE_META[a?.state] || STATE_META.idle;
  const inPodLab = isSubagent(a) && (a.state === 'coding' || a.state === 'thinking' || a.state === 'waiting' || a.state === 'error');
  return inPodLab ? 'Pod Lab' : sm.zone;
}

// Detached Slide-Over Editorial Inspector Header (Zero-Jank Persistent Patching)
function renderInspectorHeader(agent, snap) {
  if (!els.inspectorHeader) return;
  const isSubNow = isSubagent(agent);
  const modeKey = agent ? `agent:${agent.id}:${isSubNow ? 'sub' : 'lead'}` : 'fleet';
  const agents = snap.agents || [];

  if (!agent) {
    const activeCount = snap.stats?.active_agents || 0;
    const leads = snap.stats?.lead_agents ?? agents.filter((a) => !isSubagent(a)).length;
    const subs = snap.stats?.subagents ?? agents.filter((a) => isSubagent(a)).length;
    const series = throughput.getSeries(null);
    const inTok = snap.stats?.tokens?.input || 0;
    const outTok = snap.stats?.tokens?.output || 0;
    const totalTok = inTok + outTok;
    const cacheTok = snap.stats?.tokens?.cache_read || 0;
    const cachePct = (inTok + cacheTok) > 0 ? Math.round((cacheTok / (inTok + cacheTok)) * 100) : 0;

    const zCounts = { desks: 0, pods: 0, server: 0, holo: 0, archive: 0, lounge: 0 };
    for (const a of agents) {
      if (isSubagent(a) && (a.state === 'coding' || a.state === 'thinking' || a.state === 'waiting' || a.state === 'error')) {
        zCounts.pods++;
      } else if (a.state === 'coding' || a.state === 'waiting' || a.state === 'error') {
        zCounts.desks++;
      } else if (a.state === 'running_cmd') {
        zCounts.server++;
      } else if (a.state === 'thinking') {
        zCounts.holo++;
      } else if (a.state === 'reading') {
        zCounts.archive++;
      } else {
        zCounts.lounge++;
      }
    }

    if (state.headerModeKey !== modeKey) {
      state.headerModeKey = modeKey;
      els.inspectorHeader.innerHTML = `
        <div class="insp-head">
          <div class="insp-title-row">
            <div class="agent-title-wrap">
              <div class="kind-avatar" data-kind="hq">HQ</div>
              <div class="agent-name-block">
                <div class="agent-name">Campus Overview</div>
                <div id="hdrFleetSub" class="agent-meta-line">${leads} lead${leads === 1 ? '' : 's'} · ${subs} subagent${subs === 1 ? '' : 's'}</div>
              </div>
            </div>
            <button id="inspectorCloseBtn" type="button" class="insp-close-btn" data-close-inspector="1" aria-label="Close inspector" title="Close Inspector (I)">✕</button>
          </div>
        </div>

        <div class="insp-kpi-strip">
          <div class="insp-kpi-cell">
            <div class="insp-kpi-label">ACTIVE</div>
            <div id="hdrFleetActive" class="insp-kpi-val">${activeCount}</div>
            <div id="sparklineSlot" class="insp-mini-spark" data-w="100" data-h="18">${buildSparklineSVG(series.buckets, '--text-1', 100, 18)}</div>
            <div id="throughputRate" class="insp-kpi-sub">${formatCompact(series.perMin)}/m</div>
          </div>
          <div class="insp-kpi-cell">
            <div class="insp-kpi-label">TOKENS</div>
            <div id="hdrFleetTokens" class="insp-kpi-val">${formatCompact(totalTok)}</div>
            <div id="hdrCacheBadge" class="insp-kpi-sub hidden"></div>
          </div>
          <div class="insp-kpi-cell">
            <div class="insp-kpi-label">SPEND</div>
            <div id="hdrFleetCost" class="insp-kpi-val">${formatUSD(snap.stats?.estimated_cost_usd || 0)}</div>
            <div id="hdrFleetStandby" class="insp-kpi-sub">${activeCount > 0 ? 'Live' : 'Standby'}</div>
          </div>
        </div>

        <div class="insp-rooms-section">
          <div class="insp-rooms-head">
            <span class="insp-kpi-label">CAMPUS ROOMS</span>
            <span id="hdrRobotCount" class="insp-kpi-sub">${agents.length} total</span>
          </div>
          <div class="zone-grid">
            <button type="button" class="zone-chip empty" data-zone-jump="desks" data-zchip="desks"><span class="zone-chip-l"><i class="dot state-coding"></i>Desks</span><span class="zone-chip-n">0</span></button>
            <button type="button" class="zone-chip empty" data-zone-jump="pods" data-zchip="pods"><span class="zone-chip-l"><i class="dot state-sub"></i>Pod Lab</span><span class="zone-chip-n">0</span></button>
            <button type="button" class="zone-chip empty" data-zone-jump="server" data-zchip="server"><span class="zone-chip-l"><i class="dot state-running_cmd"></i>Vault</span><span class="zone-chip-n">0</span></button>
            <button type="button" class="zone-chip empty" data-zone-jump="holo" data-zchip="holo"><span class="zone-chip-l"><i class="dot state-thinking"></i>Holo</span><span class="zone-chip-n">0</span></button>
            <button type="button" class="zone-chip empty" data-zone-jump="archive" data-zchip="archive"><span class="zone-chip-l"><i class="dot state-reading"></i>Archive</span><span class="zone-chip-n">0</span></button>
            <button type="button" class="zone-chip empty" data-zone-jump="lounge" data-zchip="lounge"><span class="zone-chip-l"><i class="dot state-idle"></i>Lounge</span><span class="zone-chip-n">0</span></button>
          </div>
        </div>
      `;
    }

    const subEl = document.getElementById('hdrFleetSub');
    if (subEl) subEl.textContent = `${leads} lead${leads === 1 ? '' : 's'} · ${subs} subagent${subs === 1 ? '' : 's'}`;
    const actEl = document.getElementById('hdrFleetActive');
    if (actEl) actEl.textContent = String(activeCount);
    const tokEl = document.getElementById('hdrFleetTokens');
    if (tokEl) tokEl.textContent = formatCompact(totalTok);
    const cb = document.getElementById('hdrCacheBadge');
    if (cb) {
      cb.classList.toggle('hidden', cachePct <= 0);
      cb.textContent = `Cache ${cachePct}%`;
    }
    const costEl = document.getElementById('hdrFleetCost');
    if (costEl) costEl.textContent = formatUSD(snap.stats?.estimated_cost_usd || 0);
    const stbyEl = document.getElementById('hdrFleetStandby');
    if (stbyEl) stbyEl.textContent = activeCount > 0 ? 'Live' : 'Standby';
    const rate = document.getElementById('throughputRate');
    if (rate) rate.textContent = `${formatCompact(series.perMin)}/m`;
    patchSparklineInPlace(document.getElementById('sparklineSlot'), series.buckets);
    const rc = document.getElementById('hdrRobotCount');
    if (rc) rc.textContent = `${agents.length} robot${agents.length === 1 ? '' : 's'}`;

    for (const [key, n] of Object.entries(zCounts)) {
      const chip = els.inspectorHeader.querySelector(`[data-zchip="${key}"]`);
      if (chip) {
        chip.classList.toggle('empty', n === 0);
        const num = chip.querySelector('.zone-chip-n');
        if (num) num.textContent = String(n);
      }
    }
    return;
  }

  const theme = KIND_THEME[agent.kind] || KIND_THEME.custom;
  const sm = STATE_META[agent.state] || STATE_META.idle;
  const isSub = isSubagent(agent);
  const inTok = agent.tokens?.input || 0;
  const outTok = agent.tokens?.output || 0;
  const cacheTok = agent.tokens?.cache_read || 0;
  const used = inTok + outTok;
  const limit = getContextLimit(agent.model, agent.kind);
  const rawPct = (used / limit) * 100;
  const inPct = Math.min(100, (inTok / limit) * 100);
  const outPct = Math.min(100 - inPct, (outTok / limit) * 100);
  const pressureClass = rawPct >= 88 ? 'crit' : (rawPct >= 70 ? 'warn' : '');
  const pctLabel = rawPct >= 100 ? `${(used / limit).toFixed(1)}×` : `${Math.round(rawPct)}%`;
  const series = throughput.getSeries(agent.id);
  const agentEvs = (snap.events || []).filter((e) => e.agent_id === agent.id).slice(0, 20).reverse();

  if (state.headerModeKey !== modeKey) {
    state.headerModeKey = modeKey;
    clearStopConfirm();
    const ribbonSlots = Array.from({ length: 20 }, (_, i) =>
      `<button type="button" class="ribbon-seg" data-ridx="${i}" disabled></button>`
    ).join('');

    els.inspectorHeader.innerHTML = `
      <div class="insp-head">
        <div class="insp-title-row">
          <div class="agent-title-wrap">
            <div class="kind-avatar" data-kind="${esc(agent.kind)}">${esc(isSub ? 'SUB' : theme.label)}</div>
            <div class="agent-name-block">
              <div class="agent-name" id="hdrAgentName">${esc(agent.name || agent.id)}</div>
              <div class="agent-meta-line" id="hdrAgentMeta"></div>
            </div>
          </div>
          <button id="inspectorCloseBtn" type="button" class="insp-close-btn" data-close-inspector="1" aria-label="Close inspector" title="Close Inspector (I)">✕</button>
        </div>

        <div class="insp-action-row">
          <span id="hdrStatusPill" class="state-pill"><i class="dot state-${esc(agent.state)}"></i><span>${esc(sm.label)}</span></span>
          <button id="hdrFollowBtn" type="button" data-toggle-follow="1" class="insp-chip-btn" aria-pressed="false" title="Follow robot (F)">Follow</button>
          <button id="hdrPovBtn" type="button" data-toggle-pov="1" class="insp-chip-btn" aria-pressed="false" title="Robot POV camera (V)">POV</button>
          <button id="hdrFocusTermBtn" type="button" data-focus-term="1" class="insp-chip-btn insp-ctrl-btn hidden" title="Focus terminal / tmux pane">Terminal</button>
          <button id="hdrStopBtn" type="button" data-stop-agent="1" class="insp-chip-btn insp-ctrl-btn danger hidden" title="Send graceful SIGTERM to process">Stop</button>
          <button type="button" data-back-office="1" class="insp-chip-btn" title="Back to Campus Overview">← Fleet</button>
        </div>
      </div>

      <div id="hdrLiveLine" class="insp-live-line"></div>
      <div id="hdrAlertStrip" class="insp-alert-strip hidden"></div>
      <div id="hdrApprovalCard" class="insp-approval-card hidden"></div>
      <div id="hdrNudgeBar" class="insp-nudge-bar hidden">
        <input id="hdrNudgeInput" type="text" placeholder="Reply to waiting agent…" autocomplete="off" />
        <button id="hdrNudgeSendBtn" type="button" data-nudge-send="1" class="insp-chip-btn">Send</button>
        <button type="button" data-nudge-quick="yes" class="insp-chip-btn insp-nudge-approve">Approve</button>
      </div>

      <div class="insp-kpi-strip">
        <div id="hdrTokensCell" class="insp-kpi-cell">
          <div class="insp-kpi-label">TOKENS</div>
          <div id="hdrTokensVal" class="insp-kpi-val">0</div>
          <div id="sparklineSlot" class="insp-mini-spark" data-w="100" data-h="18">${buildSparklineSVG(series.buckets, '--text-1', 100, 18)}</div>
          <div id="throughputRate" class="insp-kpi-sub">${formatCompact(series.perMin)}/m</div>
        </div>
        <div id="hdrCtxCell" class="insp-kpi-cell">
          <div class="insp-kpi-label">CONTEXT</div>
          <div id="hdrCtxPct" class="insp-kpi-val">0%</div>
          <div id="hdrCtxTrack" class="ctx-track">
            <span id="hdrCtxIn" class="ctx-seg-in" style="width:0%"></span>
            <span id="hdrCtxOut" class="ctx-seg-out" style="width:0%"></span>
          </div>
        </div>
        <div id="hdrSysBox" class="insp-kpi-cell">
          <div class="insp-kpi-label">COST</div>
          <div id="hdrCostVal" class="insp-kpi-val">$0.00</div>
          <div id="hdrSysVal" class="insp-kpi-sub">—</div>
        </div>
      </div>

      <div id="hdrHierarchyBar" class="insp-hierarchy hidden"></div>

      <div class="insp-ribbon-strip">
        <div class="insp-ribbon-head">
          <span class="insp-kpi-label">ACTIVITY</span>
          <span id="hdrRibbonCount" class="insp-kpi-sub">0 recent</span>
        </div>
        <div id="hdrRibbon" class="activity-ribbon" role="group" aria-label="Recent 20 events">${ribbonSlots}</div>
      </div>
    `;
  }

  const nameEl = document.getElementById('hdrAgentName');
  if (nameEl) {
    nameEl.textContent = agent.name || agent.id;
    nameEl.title = agent.name || agent.id;
  }
  const metaEl = document.getElementById('hdrAgentMeta');
  if (metaEl) {
    const parts = [agent.role || agent.model || theme.name];
    if (agent.git_branch) parts.push(`⎇ ${agent.git_branch}`);
    parts.push(getAgentZoneLabel(agent));
    const nodeHtml = agent.node ? ` <span class="insp-node-badge">${esc(agent.node)}</span>` : '';
    metaEl.innerHTML = `${esc(parts.join(' · '))}${nodeHtml}`;
  }

  const statusPill = document.getElementById('hdrStatusPill');
  if (statusPill) {
    statusPill.innerHTML = `<i class="dot state-${esc(agent.state)}"></i><span>${esc(sm.label)}</span>`;
  }

  const followBtn = document.getElementById('hdrFollowBtn');
  if (followBtn) {
    const isF = office3D.followMode && state.selectedAgentId === agent.id;
    followBtn.classList.toggle('active', isF);
    followBtn.setAttribute('aria-pressed', isF ? 'true' : 'false');
    followBtn.textContent = isF ? 'Following' : 'Follow';
  }
  const povBtn = document.getElementById('hdrPovBtn');
  if (povBtn) {
    const isP = office3D.povMode && state.selectedAgentId === agent.id;
    povBtn.classList.toggle('active', isP);
    povBtn.setAttribute('aria-pressed', isP ? 'true' : 'false');
  }
  const focusTermBtn = document.getElementById('hdrFocusTermBtn');
  if (focusTermBtn) {
    const showTerm = Boolean((agent.pid || agent.workspace) && !state.replayMode);
    focusTermBtn.classList.toggle('hidden', !showTerm);
  }
  const stopBtn = document.getElementById('hdrStopBtn');
  if (stopBtn) {
    const showStop = Boolean(agent.pid && !agent.demo && !state.replayMode);
    stopBtn.classList.toggle('hidden', !showStop);
    const isConfirming = state.stopConfirmAgentId === agent.id;
    stopBtn.classList.toggle('confirming', isConfirming);
    stopBtn.textContent = isConfirming ? 'Confirm?' : 'Stop';
  }

  const liveLineEl = document.getElementById('hdrLiveLine');
  if (liveLineEl) {
    const tool = (agent.current_tool || '').trim();
    const file = (agent.current_file || '').trim();
    const wsRaw = (agent.workspace || agent.project || '').trim();
    let shortFile = file;
    if (file) {
      const segs = file.split('/').filter(Boolean);
      shortFile = segs.length > 3 ? segs.slice(-3).join('/') : file;
    }
    let display = '';
    if (tool && shortFile) display = `${tool}  ·  ${shortFile}`;
    else if (shortFile) display = shortFile;
    else if (tool && agent.current_action) display = `${tool}  ·  ${agent.current_action}`;
    else if (tool) display = tool;
    else display = agent.current_action || 'Relaxing in Lounge';
    liveLineEl.textContent = display;
    const tipParts = [tool, file || agent.current_action, wsRaw].filter(Boolean);
    liveLineEl.title = tipParts.join(' · ') || display;
  }

  const alertStrip = document.getElementById('hdrAlertStrip');
  if (alertStrip) {
    const agentAlerts = (snap.alerts || []).filter((al) => al && al.agent_id === agent.id);
    if (agentAlerts.length > 0) {
      const top = agentAlerts.find((al) => al.severity === 'critical') || agentAlerts[0];
      const sev = top.severity === 'critical' ? 'critical' : 'warning';
      const label = top.title || formatAlertKind(top.kind || top.type);
      const msg = top.message || top.summary || '';
      const extra = agentAlerts.length > 1 ? ` (+${agentAlerts.length - 1})` : '';
      const alertKey = `${sev}:${label}:${msg}:${extra}`;
      if (alertStrip.dataset.akey !== alertKey) {
        alertStrip.dataset.akey = alertKey;
        alertStrip.className = `insp-alert-strip${sev === 'critical' ? ' critical' : ''}`;
        alertStrip.dataset.severity = sev;
        alertStrip.innerHTML = `<span class="insp-alert-text"><strong>${esc(label)}</strong>${msg ? ` · ${esc(msg)}` : ''}${esc(extra)}</span>`;
      }
      alertStrip.classList.remove('hidden');
    } else {
      alertStrip.classList.add('hidden');
      alertStrip.dataset.akey = '';
      delete alertStrip.dataset.severity;
    }
  }

  const approvalCard = document.getElementById('hdrApprovalCard');
  if (approvalCard) {
    const agentPending = state.replayMode ? [] : getAgentPendingApprovals(snap, agent);
    if (agentPending.length > 0) {
      const top = agentPending[0];
      const summaryText = formatApprovalSummary(top);
      const extra = agentPending.length > 1 ? `+${agentPending.length - 1} more` : '';
      const busy = state.approvalInFlight.has(top.id);
      const apKey = `${top.id}:${summaryText}:${extra}:${busy ? 1 : 0}`;
      if (approvalCard.dataset.apkey !== apKey) {
        approvalCard.dataset.apkey = apKey;
        approvalCard.innerHTML = `
          <div class="insp-approval-head">
            <span class="approval-pill-tag">APPROVAL NEEDED</span>
            ${extra ? `<span class="approval-more">${esc(extra)}</span>` : ''}
          </div>
          <div class="insp-approval-tool" title="${esc(summaryText)}">${esc(summaryText)}</div>
          <div class="insp-approval-btns">
            <button type="button" class="approval-btn approval-allow" data-approval-decide="allow" data-approval-id="${esc(top.id)}"${busy ? ' disabled' : ''}>Approve</button>
            <button type="button" class="approval-btn approval-deny" data-approval-decide="deny" data-approval-id="${esc(top.id)}"${busy ? ' disabled' : ''}>Deny</button>
          </div>
        `;
      }
      approvalCard.classList.remove('hidden');
    } else {
      approvalCard.classList.add('hidden');
      approvalCard.dataset.apkey = '';
    }
  }

  const nudgeBar = document.getElementById('hdrNudgeBar');
  if (nudgeBar) {
    const showNudge = agent.state === 'waiting' && !state.replayMode;
    nudgeBar.classList.toggle('hidden', !showNudge);
  }

  const tokVal = document.getElementById('hdrTokensVal');
  if (tokVal) tokVal.textContent = formatCompact(used);
  const tokCell = document.getElementById('hdrTokensCell');
  if (tokCell) tokCell.title = `Tokens: ${formatCompact(used)} (${formatCompact(series.perMin)}/m)`;
  const rate = document.getElementById('throughputRate');
  if (rate) rate.textContent = `${formatCompact(series.perMin)}/m`;
  patchSparklineInPlace(document.getElementById('sparklineSlot'), series.buckets);

  const ctxPct = document.getElementById('hdrCtxPct');
  const ctxTrack = document.getElementById('hdrCtxTrack');
  const ctxIn = document.getElementById('hdrCtxIn');
  const ctxOut = document.getElementById('hdrCtxOut');
  const ctxCell = document.getElementById('hdrCtxCell');
  if (ctxPct) ctxPct.textContent = pctLabel;
  if (ctxTrack) ctxTrack.className = `ctx-track ${pressureClass}`;
  if (ctxIn) ctxIn.style.width = `${inPct.toFixed(1)}%`;
  if (ctxOut) ctxOut.style.width = `${outPct.toFixed(1)}%`;
  if (ctxCell) {
    ctxCell.title = `In ${formatCompact(inTok)} · Out ${formatCompact(outTok)} · Cache ${formatCompact(cacheTok)} · ${formatCompact(limit)} win`;
  }

  const costVal = document.getElementById('hdrCostVal');
  if (costVal) costVal.textContent = formatUSD(agent.estimated_cost_usd || 0);
  const sysBox = document.getElementById('hdrSysBox');
  const sysVal = document.getElementById('hdrSysVal');
  if (sysVal) {
    if (agent.pid) {
      delete sysVal.dataset.started;
      const cpuStr = `${(agent.cpu_percent || 0).toFixed(1)}%`;
      const memStr = `${(agent.mem_percent || 0).toFixed(1)}%`;
      sysVal.textContent = `${cpuStr} · ${memStr}`;
      if (sysBox) sysBox.title = `PID #${agent.pid} · CPU ${cpuStr} · MEM ${memStr}`;
    } else {
      sysVal.dataset.started = agent.started_at || '';
      sysVal.textContent = formatDuration(agent.started_at);
      if (sysBox) sysBox.title = 'Estimated spend & session uptime';
    }
  }

  // Hierarchy rows (Subagent -> Parent Lead OR Lead -> Spawned Subagents)
  const hBar = document.getElementById('hdrHierarchyBar');
  if (hBar) {
    if (isSub && agent.parent_id) {
      const parent = agents.find((a) => a.id === agent.parent_id);
      const pName = (parent?.name || agent.parent_name || agent.parent_id).split('·')[0].trim();
      const pZone = parent ? getAgentZoneLabel(parent) : 'Offline';
      const key = `p:${agent.parent_id}:${pName}:${pZone}:${Boolean(parent)}`;
      if (hBar.dataset.hkey !== key) {
        hBar.dataset.hkey = key;
        if (parent) {
          hBar.innerHTML = `<button type="button" class="hierarchy-row" data-select-agent="${esc(agent.parent_id)}"><span class="hier-left"><span class="hier-arrow">←</span> Parent · ${esc(pName)}</span><span class="hier-zone">${esc(pZone)}</span></button>`;
        } else {
          hBar.innerHTML = `<button type="button" class="hierarchy-row" disabled><span class="hier-left"><span class="hier-arrow">←</span> Parent · ${esc(pName)}</span><span class="hier-zone">Offline</span></button>`;
        }
      }
      hBar.classList.remove('hidden');
    } else if (!isSub) {
      const children = agents.filter((a) => a.parent_id === agent.id);
      if (children.length > 0) {
        const isExpanded = state.expandedHierarchyLeads.has(agent.id);
        const key = `c:${isExpanded ? 1 : 0}:${children.map((c) => `${c.id}:${c.state}:${c.role || ''}:${c.name || ''}`).join(',')}`;
        if (hBar.dataset.hkey !== key) {
          hBar.dataset.hkey = key;
          const activeChildren = children.filter((c) => isActiveState(c.state) || c.state === 'error');
          const idleChildren = children.filter((c) => !isActiveState(c.state) && c.state !== 'error');
          const orderedChildren = [...activeChildren, ...idleChildren];
          const visibleChildren = (children.length > 5 && !isExpanded)
            ? orderedChildren.slice(0, 5)
            : orderedChildren;
          const rowsHtml = visibleChildren.map((c) => {
            const cLbl = c.role || (c.name || c.id).split('·')[0].trim();
            const cZone = getAgentZoneLabel(c);
            return `<button type="button" class="hierarchy-row" data-select-agent="${esc(c.id)}"><span class="hier-left"><span class="hier-arrow">↳</span> <i class="dot state-${esc(c.state)}"></i>${esc(cLbl)}</span><span class="hier-zone">${esc(cZone)}</span></button>`;
          }).join('');
          const hiddenCount = children.length - visibleChildren.length;
          const toggleRow = children.length > 5
            ? `<button type="button" class="hierarchy-row hierarchy-more-row" data-toggle-hmore="${esc(agent.id)}"><span class="hier-left">${isExpanded ? 'Show fewer' : `+${hiddenCount} more`}</span><span class="hier-zone">${children.length} subs</span></button>`
            : '';
          hBar.innerHTML = `${rowsHtml}${toggleRow}`;
        }
        hBar.classList.remove('hidden');
      } else {
        hBar.classList.add('hidden');
      }
    } else {
      hBar.classList.add('hidden');
    }
  }

  const ribCount = document.getElementById('hdrRibbonCount');
  if (ribCount) ribCount.textContent = agentEvs.length ? `${agentEvs.length} recent` : 'Idle';
  const rib = document.getElementById('hdrRibbon');
  if (rib) {
    const offset = 20 - agentEvs.length;
    const segs = rib.children;
    for (let i = 0; i < 20; i++) {
      const btn = segs[i];
      if (!btn) continue;
      const ev = i >= offset ? agentEvs[i - offset] : null;
      if (ev) {
        const tip = `${formatEventVerb(ev.type)} · ${ev.summary || ev.tool || ''} (${timeAgo(ev.timestamp)})`;
        btn.disabled = false;
        btn.classList.add('filled');
        btn.dataset.evType = ev.type || 'status';
        btn.dataset.jumpEvId = ev.id || '';
        btn.dataset.ribSummary = `${formatEventVerb(ev.type)} · ${ev.summary || ev.tool || ''}`;
        btn.dataset.ribTs = ev.timestamp || '';
        btn.title = tip;
        btn.setAttribute('aria-label', tip);
      } else {
        btn.disabled = true;
        btn.classList.remove('filled');
        delete btn.dataset.evType;
        delete btn.dataset.jumpEvId;
        delete btn.dataset.ribSummary;
        delete btn.dataset.ribTs;
        btn.title = '';
        btn.removeAttribute('aria-label');
      }
    }
  }
}

function renderActivityTab(events) {
  if (!els.tabActivity) return;
  if (events.length === 0) {
    els.tabActivity.innerHTML = `<div class="muted-empty">No activity captured yet.<br/>Click <strong>Demo</strong> to watch Lead &amp; Subagent robots roam the 3D campus.</div>`;
    return;
  }

  const isFleetView = !state.selectedAgentId;
  const rows = events.slice(0, 80).map((ev) => {
    const evType = ev.type || 'status';
    const verb = formatEventVerb(evType);
    const clockText = formatClockTime(ev.timestamp) || timeAgo(ev.timestamp);
    const shortAgent = (ev.agent_name || ev.agent_id || '').split('·')[0].trim();
    const agentLinkHtml = isFleetView && ev.agent_id
      ? `<button type="button" class="ev-agent-link" data-select-agent="${esc(ev.agent_id)}">${esc(shortAgent)}</button>`
      : '';
    const exitHtml = ev.exit_code !== undefined && ev.exit_code !== null
      ? `<span class="ev-exit ${ev.exit_code === 0 ? 'ok' : 'err'}">exit ${esc(ev.exit_code)}</span>`
      : '';
    const shortFile = ev.file_path ? ev.file_path.split('/').slice(-2).join('/') : '';
    const mainText = ev.summary || shortFile || ev.tool || 'Activity';
    const fileHtml = ev.file_path && !mainText.includes(shortFile)
      ? `<div class="ev-file" title="${esc(ev.file_path)}">${esc(ev.file_path)}</div>`
      : '';
    return `
      <div class="event-row" data-ev-id="${esc(ev.id)}">
        <span class="ev-time" data-ts="${esc(ev.timestamp || '')}" data-ts-mode="clock" title="${esc(timeAgo(ev.timestamp))}">${esc(clockText)}</span>
        <span class="ev-verb ev-verb-${esc(evType)}">${esc(verb)}</span>
        <div class="ev-body">
          ${agentLinkHtml}
          <span class="ev-summary">${esc(mainText)}</span>${exitHtml}
          ${fileHtml}
        </div>
      </div>
    `;
  }).join('');

  els.tabActivity.innerHTML = `<div class="event-list">${rows}</div>`;
}

function normalizeLogRole(entry) {
  const raw = String(entry?.role || entry?.kind || entry?.type || 'output').toLowerCase().trim();
  if (raw === 'assistant' || raw === 'model' || raw === 'message' || raw === 'text') return 'assistant';
  if (raw === 'tool' || raw === 'tool_use' || raw === 'tool_call' || raw === 'command') return 'tool';
  if (raw === 'error' || raw === 'err' || raw === 'stderr') return 'error';
  if (raw === 'thinking' || raw === 'thought' || raw === 'reasoning') return 'thinking';
  if (raw === 'user' || raw === 'human' || raw === 'prompt') return 'user';
  return 'output';
}

function renderLogTabContents(selected) {
  if (!els.tabLog) return;
  if (!selected) {
    els.tabLog.innerHTML = `<div class="muted-empty">Select any robot to inspect its live conversation &amp; command output stream.</div>`;
    return;
  }

  const cached = state.transcriptCache.get(selected.id);
  const shortName = (selected.name || selected.id).split('·')[0].trim();
  const entries = cached?.entries || [];
  const metaText = !cached && state.transcriptLoading
    ? `${shortName} · Loading stream…`
    : (cached?.error
      ? `${shortName} · ${cached.error}`
      : `${shortName} · ${entries.length} ${entries.length === 1 ? 'entry' : 'entries'}`);

  const toolbarHtml = `
    <div class="log-toolbar">
      <span class="log-toolbar-meta" title="${esc(metaText)}">${esc(metaText)}</span>
      <button type="button" class="log-refresh-btn" data-refresh-log="1"${state.transcriptLoading ? ' disabled' : ''}>Refresh</button>
    </div>
  `;

  if (!cached && state.transcriptLoading) {
    els.tabLog.innerHTML = `${toolbarHtml}<div class="muted-empty">Loading live transcript &amp; output stream…</div>`;
    return;
  }

  if (cached?.error && entries.length === 0) {
    els.tabLog.innerHTML = `${toolbarHtml}<div class="muted-empty">${esc(cached.error)}</div>`;
    return;
  }

  if (entries.length === 0) {
    const emptyMsg = cached?.message || 'No live conversation or command output entries captured yet for this agent.';
    els.tabLog.innerHTML = `${toolbarHtml}<div class="muted-empty">${esc(emptyMsg)}</div>`;
    return;
  }

  const rowsHtml = entries.slice(-120).map((entry) => {
    const role = normalizeLogRole(entry);
    const title = entry.title || entry.tool || entry.tool_name || entry.name || '';
    const ts = entry.timestamp || entry.ts || entry.time || '';
    const clockText = formatClockTime(ts) || timeAgo(ts);
    const hasExit = entry.exit_code !== undefined && entry.exit_code !== null;
    const exitHtml = hasExit
      ? `<span class="log-exit ${Number(entry.exit_code) === 0 ? 'ok' : 'err'}">exit ${esc(entry.exit_code)}</span>`
      : '';
    const rawContent = entry.content ?? entry.text ?? entry.output ?? entry.detail ?? entry.summary ?? '';
    const contentStr = typeof rawContent === 'string' ? rawContent : JSON.stringify(rawContent, null, 2);
    const clipped = contentStr.length > 4000 ? `${contentStr.slice(0, 4000)}\n…` : contentStr;
    const contentHtml = clipped.trim()
      ? `<pre class="log-content">${esc(clipped)}</pre>`
      : '';
    return `
      <div class="log-entry" data-role="${esc(role)}">
        <div class="log-entry-head">
          <span class="log-role-badge log-role-${esc(role)}">${esc(role)}</span>
          ${title ? `<span class="log-title" title="${esc(title)}">${esc(title)}</span>` : ''}
          ${exitHtml}
          ${clockText ? `<span class="log-time" data-ts="${esc(ts)}" data-ts-mode="clock" title="${esc(timeAgo(ts))}">${esc(clockText)}</span>` : ''}
        </div>
        ${contentHtml}
      </div>
    `;
  }).join('');

  els.tabLog.innerHTML = `${toolbarHtml}<div class="log-stream">${rowsHtml}</div>`;
}

async function fetchAgentTranscript(agentId, force = false) {
  if (!agentId) return;
  const now = Date.now();
  if (!force && state.transcriptAgentId === agentId && now - state._lastTranscriptFetchAt < 2500) {
    return;
  }

  state.transcriptAgentId = agentId;
  state._lastTranscriptFetchAt = now;
  state.transcriptLoading = true;
  const reqToken = Symbol('transcriptReq');
  state._transcriptReqToken = reqToken;

  const selectedNow = (state.snapshot?.agents || []).find((a) => a.id === agentId) || null;
  if (state.activeTab === 'log' && state.selectedAgentId === agentId) {
    renderLogTabContents(selectedNow);
  }

  try {
    const res = await fetch(`/api/agents/${encodeURIComponent(agentId)}/transcript`);
    if (state._transcriptReqToken !== reqToken) return;
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok) {
      const errMsg = data?.error || data?.message || `Transcript unavailable (HTTP ${res.status})`;
      state.transcriptCache.set(agentId, { entries: [], fetchedAt: Date.now(), error: errMsg });
      return;
    }
    const rawEntries = Array.isArray(data)
      ? data
      : (data?.entries || data?.transcript || data?.messages || data?.items || data?.lines || []);
    const entries = Array.isArray(rawEntries) ? rawEntries.filter(Boolean) : [];
    state.transcriptCache.set(agentId, {
      entries,
      fetchedAt: Date.now(),
      error: null,
      message: data?.message || '',
    });
    if (state.transcriptCache.size > 40) {
      const oldestKey = state.transcriptCache.keys().next().value;
      if (oldestKey !== undefined && oldestKey !== agentId) state.transcriptCache.delete(oldestKey);
    }
  } catch (err) {
    if (state._transcriptReqToken !== reqToken) return;
    const prev = state.transcriptCache.get(agentId);
    state.transcriptCache.set(agentId, {
      entries: prev?.entries || [],
      fetchedAt: Date.now(),
      error: `Failed to load log: ${err.message}`,
    });
  } finally {
    if (state._transcriptReqToken === reqToken) {
      state.transcriptLoading = false;
      if (state.activeTab === 'log' && state.selectedAgentId === agentId) {
        const cur = (state.snapshot?.agents || []).find((a) => a.id === agentId) || null;
        renderLogTabContents(cur);
      }
    }
  }
}

function normalizeRunStatus(run) {
  const raw = String(run?.status || '').toLowerCase().trim();
  if (raw) return raw;
  return 'running';
}

function isRunRunning(run) {
  return normalizeRunStatus(run) === 'running';
}

function getManagedRunForAgent(agentId) {
  if (!agentId || !Array.isArray(state.managedRuns) || !state.managedRuns.length) return null;
  const matches = state.managedRuns.filter((r) => r && r.agent_id === agentId);
  if (!matches.length) return null;
  return matches.find((r) => isRunRunning(r)) || matches[0];
}

function stripAnsiCodes(str) {
  return String(str ?? '').replace(/\u001b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\u0007\u001b]*(?:\u0007|\u001b\\))/g, '');
}

const ANSI_FG_CLASS = {
  30: 'ansi-gray',
  31: 'ansi-red',
  32: 'ansi-green',
  33: 'ansi-yellow',
  34: 'ansi-blue',
  35: 'ansi-magenta',
  36: 'ansi-cyan',
  37: '',
  90: 'ansi-gray',
  91: 'ansi-red',
  92: 'ansi-green',
  93: 'ansi-yellow',
  94: 'ansi-blue',
  95: 'ansi-magenta',
  96: 'ansi-cyan',
  97: '',
};

function renderAnsiLine(raw) {
  // 1. HTML-escape first so untrusted terminal bytes can never inject markup
  let safe = esc(String(raw ?? ''));
  // 2. Strip OSC sequences (\x1b]...\x07 or \x1b]...\x1b\\) and carriage returns
  safe = safe
    .replace(/\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)/g, '')
    .replace(/\r/g, '');

  const csiRe = /\u001b\[([0-9;?]*)([ -/]*[@-~])/g;
  let out = '';
  let lastIdx = 0;
  let bold = false;
  let dim = false;
  let fg = '';
  let openSpan = false;

  const sanitizeChunk = (s) => s.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, '');

  const syncSpan = () => {
    const classes = [];
    if (bold) classes.push('ansi-bold');
    if (dim) classes.push('ansi-dim');
    if (fg) classes.push(fg);
    const nextClass = classes.join(' ');
    if (openSpan) {
      out += '</span>';
      openSpan = false;
    }
    if (nextClass) {
      out += `<span class="${nextClass}">`;
      openSpan = true;
    }
  };

  let match;
  while ((match = csiRe.exec(safe)) !== null) {
    if (match.index > lastIdx) {
      out += sanitizeChunk(safe.slice(lastIdx, match.index));
    }
    lastIdx = csiRe.lastIndex;

    const paramsRaw = match[1] || '';
    const finalSeq = match[2] || '';
    if (finalSeq !== 'm' || paramsRaw.includes('?')) {
      continue;
    }

    const parts = paramsRaw === '' ? [0] : paramsRaw.split(';').map((p) => (p === '' ? 0 : Number(p)));
    for (let i = 0; i < parts.length; i++) {
      const code = parts[i];
      if (!Number.isFinite(code)) continue;
      if (code === 0) {
        bold = false;
        dim = false;
        fg = '';
      } else if (code === 1) {
        bold = true;
      } else if (code === 2) {
        dim = true;
      } else if (code === 22) {
        bold = false;
        dim = false;
      } else if (code === 39) {
        fg = '';
      } else if (code === 38 || code === 48) {
        // Skip 256-color (38;5;n) or 24-bit RGB (38;2;r;g;b) arguments cleanly
        const mode = parts[i + 1];
        if (mode === 5) i += 2;
        else if (mode === 2) i += 4;
      } else if (Object.prototype.hasOwnProperty.call(ANSI_FG_CLASS, code)) {
        fg = ANSI_FG_CLASS[code];
      }
    }
    syncSpan();
  }

  if (lastIdx < safe.length) {
    out += sanitizeChunk(safe.slice(lastIdx));
  }
  if (openSpan) {
    out += '</span>';
  }
  return out;
}

function renderAnsiOutput(rawText) {
  return String(rawText ?? '')
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((line) => renderAnsiLine(line))
    .join('\n');
}

function stopRunOutputPolling() {
  if (state._runPollTimer) {
    clearTimeout(state._runPollTimer);
    state._runPollTimer = null;
  }
}

async function fetchManagedRuns(force = false) {
  if (state._runsInFlight) return state.managedRuns;
  if (!force && Date.now() - state._runsFetchedAt < 4000) return state.managedRuns;
  state._runsInFlight = true;
  try {
    const res = await fetch('/api/runs');
    if (!res.ok) return state.managedRuns;
    const data = await res.json();
    const list = Array.isArray(data) ? data : (Array.isArray(data?.runs) ? data.runs : []);
    state.managedRuns = list.filter(Boolean);
    state._runsFetchedAt = Date.now();
    if (state.drawerOpen && state.activeTab === 'log') {
      const sel = (state.snapshot?.agents || []).find((a) => a.id === state.selectedAgentId) || null;
      if (sel && getManagedRunForAgent(sel.id)) {
        renderLogTab(sel, false);
      }
    }
    if (state.viewMode === 'fleet' && state.fleetView === 'topology') {
      renderFleetTopology(state.snapshot || { agents: [], conflicts: [], analytics: {} });
    }
  } catch (_) {
  } finally {
    state._runsInFlight = false;
  }
  return state.managedRuns;
}

function extractRunOutputText(data) {
  if (typeof data === 'string') return data;
  if (Array.isArray(data)) {
    return data.map((item) => (typeof item === 'string' ? item : (item?.text ?? item?.line ?? item?.data ?? ''))).join('\n');
  }
  if (!data || typeof data !== 'object') return '';
  if (typeof data.output === 'string') return data.output;
  if (typeof data.text === 'string') return data.text;
  if (typeof data.data === 'string') return data.data;
  const arr = data.lines || data.chunks || data.items;
  if (Array.isArray(arr)) {
    const mapped = arr.map((item) => (typeof item === 'string' ? item : (item?.text ?? item?.line ?? item?.data ?? '')));
    const hasNewlines = mapped.some((s) => s.includes('\n'));
    return mapped.join(hasNewlines ? '' : '\n');
  }
  return '';
}

function buildManagedTerminalMarkup(run) {
  const st = normalizeRunStatus(run);
  const running = st === 'running';
  const merged = Boolean(run.merged || st === 'merged');
  const cleaned = Boolean(run.cleaned || st === 'cleaned');
  const hasWorktree = Boolean(run.worktree_path || run.use_worktree);
  const branch = run.branch || run.branch_name || 'detached';
  const hasBranch = Boolean((run.branch || run.branch_name || '').trim() && branch !== 'detached');
  const wtFull = run.worktree_path || run.repo_path || '';
  const wtBase = wtFull.split('/').filter(Boolean).pop() || wtFull || 'worktree';
  const busy = state._runActionInFlight.has(run.id);
  const ciInfo = state.runCIStatus.get(run.id) || null;
  const prUrl = state.runPRUrls.get(run.id) || run.pr_url || '';
  const ciClass = ciInfo?.state === 'passing' ? ' is-pass' : (ciInfo?.state === 'failing' ? ' is-fail' : '');
  const fixAlertClass = ciInfo?.state === 'failing' ? ' is-alert' : '';
  const metaKey = `${ciInfo?.state || ''}|${ciInfo?.summary || ''}|${prUrl}`;
  const cached = state.runOutputCache.get(run.id);
  const outputText = cached?.error && !cached?.text
    ? cached.error
    : (cached?.text || (cached?.loading ? 'Connecting to managed agent terminal…' : 'Waiting for terminal output…'));

  const stopBtn = running
    ? `<button type="button" class="pty-action-btn danger" data-run-stop="${esc(run.id)}"${busy ? ' disabled' : ''}>Stop</button>`
    : '';
  const mergeBtn = !running && !merged && hasWorktree
    ? `<button type="button" class="pty-action-btn merge" data-run-merge="${esc(run.id)}"${busy ? ' disabled' : ''}>Merge</button>`
    : '';
  const prBtn = hasBranch && !running
    ? `<button type="button" class="pty-action-btn pr" data-run-pr="${esc(run.id)}"${busy ? ' disabled' : ''}>Create PR</button>`
    : '';
  const ciBtn = hasBranch && !running
    ? `<button type="button" class="pty-action-btn ci${ciClass}" data-run-ci="${esc(run.id)}"${busy ? ' disabled' : ''}>CI</button>`
    : '';
  const fixCiBtn = hasBranch && !running
    ? `<button type="button" class="pty-action-btn fix-ci${fixAlertClass}" data-run-fix-ci="${esc(run.id)}"${busy ? ' disabled' : ''}>Fix CI</button>`
    : '';
  const cleanBtn = !running && !cleaned && hasWorktree
    ? `<button type="button" class="pty-action-btn" data-run-cleanup="${esc(run.id)}"${busy ? ' disabled' : ''}>Clean Worktree</button>`
    : '';
  const ciStrip = (ciInfo || prUrl)
    ? `<div class="pty-ci-strip${ciClass}">
         <span>${esc(ciInfo?.summary || 'PR ready')}</span>
         ${prUrl ? `<a class="pty-pr-link" href="${esc(prUrl)}" target="_blank" rel="noopener noreferrer">Open PR ↗</a>` : ''}
       </div>`
    : '';
  const inputHtml = running
    ? `<div class="pty-input-bar">
         <input id="ptyInput" class="pty-input" type="text" data-pty-run-id="${esc(run.id)}" placeholder="Send input to live terminal… (Enter)" autocomplete="off" />
         <button id="ptySendBtn" type="button" class="pty-send-btn" data-pty-send="${esc(run.id)}">Send</button>
       </div>`
    : '';

  return `
    <div class="pty-shell" data-pty-run="${esc(run.id)}" data-pty-status="${esc(st)}" data-pty-busy="${busy ? '1' : '0'}" data-pty-meta="${esc(metaKey)}">
      <div class="pty-worktree-bar">
        <div class="pty-wt-top">
          <div class="pty-wt-meta" title="${esc(`${branch} · ${wtFull}`)}">
            <span class="pty-wt-branch">⎇ ${esc(branch)}</span>
            <span class="pty-wt-dir">· ${esc(wtBase)}</span>
          </div>
          <span class="pty-status-pill" data-status="${esc(st)}">${esc(st)}</span>
        </div>
        ${ciStrip}
        <div class="pty-wt-actions">
          ${stopBtn}
          ${mergeBtn}
          ${prBtn}
          ${ciBtn}
          ${fixCiBtn}
          ${cleanBtn}
          <button type="button" class="pty-action-btn" data-refresh-run="${esc(run.id)}">Refresh</button>
        </div>
      </div>
      <pre id="ptyOutput" class="pty-output">${renderAnsiOutput(outputText)}</pre>
      ${inputHtml}
    </div>
  `;
}

function renderManagedTerminal(run) {
  if (!els.tabLog || !run) return;
  const st = normalizeRunStatus(run);
  const busyKey = state._runActionInFlight.has(run.id) ? '1' : '0';
  const ciInfo = state.runCIStatus.get(run.id) || null;
  const prUrl = state.runPRUrls.get(run.id) || run.pr_url || '';
  const metaKey = `${ciInfo?.state || ''}|${ciInfo?.summary || ''}|${prUrl}`;
  const existingShell = els.tabLog.querySelector('.pty-shell');
  const cached = state.runOutputCache.get(run.id);

  if (
    existingShell &&
    existingShell.dataset.ptyRun === run.id &&
    existingShell.dataset.ptyStatus === st &&
    existingShell.dataset.ptyBusy === busyKey &&
    existingShell.dataset.ptyMeta === metaKey
  ) {
    const outEl = document.getElementById('ptyOutput');
    if (outEl) {
      const nearBottom = outEl.scrollHeight - outEl.scrollTop - outEl.clientHeight < 48;
      const nextText = cached?.error && !cached?.text
        ? cached.error
        : (cached?.text || (cached?.loading ? 'Connecting to managed agent terminal…' : 'Waiting for terminal output…'));
      if (outEl._lastRawAnsiText !== nextText) {
        outEl._lastRawAnsiText = nextText;
        outEl.innerHTML = renderAnsiOutput(nextText);
        if (nearBottom) {
          outEl.scrollTop = outEl.scrollHeight;
        }
      }
    }
    return;
  }

  const prevInputVal = existingShell?.dataset.ptyRun === run.id
    ? (document.getElementById('ptyInput')?.value || '')
    : '';
  const hadInputFocus = document.activeElement?.id === 'ptyInput';

  els.tabLog.innerHTML = buildManagedTerminalMarkup(run);
  const outEl = document.getElementById('ptyOutput');
  if (outEl) {
    outEl._lastRawAnsiText = cached?.error && !cached?.text
      ? cached.error
      : (cached?.text || (cached?.loading ? 'Connecting to managed agent terminal…' : 'Waiting for terminal output…'));
    outEl.scrollTop = outEl.scrollHeight;
  }

  const newInput = document.getElementById('ptyInput');
  if (newInput && prevInputVal) {
    newInput.value = prevInputVal;
  }
  if (newInput && hadInputFocus) {
    newInput.focus();
  }
}

function scheduleRunOutputPoll(runId) {
  stopRunOutputPolling();
  if (!state.drawerOpen || state.activeTab !== 'log' || !state.selectedAgentId) return;
  const curRun = getManagedRunForAgent(state.selectedAgentId);
  if (!curRun || curRun.id !== runId || !isRunRunning(curRun)) return;
  state._runPollTimer = setTimeout(() => {
    state._runPollTimer = null;
    if (!state.drawerOpen || state.activeTab !== 'log' || !state.selectedAgentId) return;
    const activeRun = getManagedRunForAgent(state.selectedAgentId);
    if (!activeRun || activeRun.id !== runId || !isRunRunning(activeRun)) return;
    fetchManagedRunOutput(activeRun, false);
  }, 1200);
}

async function fetchManagedRunOutput(run, force = false) {
  if (!run || !run.id) return;
  const runId = run.id;
  const prev = state.runOutputCache.get(runId);
  if (!prev) {
    state.runOutputCache.set(runId, { text: '', loading: true, error: null, fetchedAt: 0 });
  }
  const reqToken = Symbol('runOutputReq');
  state._runOutputReqToken = reqToken;

  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/output?since=0`);
    if (state._runOutputReqToken !== reqToken) return;
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok) {
      const errMsg = data?.error || data?.message || `Terminal output unavailable (HTTP ${res.status})`;
      state.runOutputCache.set(runId, {
        text: prev?.text || '',
        loading: false,
        error: errMsg,
        fetchedAt: Date.now(),
      });
    } else {
      const text = extractRunOutputText(data);
      state.runOutputCache.set(runId, {
        text,
        loading: false,
        error: null,
        fetchedAt: Date.now(),
      });
      if (data?.status && String(data.status).toLowerCase() !== normalizeRunStatus(run)) {
        run.status = String(data.status).toLowerCase();
        if (!isRunRunning(run)) {
          stopRunOutputPolling();
          fetchManagedRuns(true);
          if (!state.replayMode) fetchInitialSnapshot();
        }
      }
    }
  } catch (err) {
    if (state._runOutputReqToken !== reqToken) return;
    state.runOutputCache.set(runId, {
      text: prev?.text || '',
      loading: false,
      error: `Output fetch failed: ${err.message}`,
      fetchedAt: Date.now(),
    });
  } finally {
    if (state._runOutputReqToken === reqToken) {
      const curRun = state.selectedAgentId ? getManagedRunForAgent(state.selectedAgentId) : null;
      if (state.drawerOpen && state.activeTab === 'log' && curRun && curRun.id === runId) {
        renderManagedTerminal(curRun);
        if (isRunRunning(curRun)) {
          scheduleRunOutputPoll(runId);
        } else {
          stopRunOutputPolling();
        }
      }
    }
  }
}

async function sendManagedRunInput(runId, rawText) {
  if (state.readOnly) {
    showToast('Read-only mode — terminal input disabled', true);
    return;
  }
  const clean = String(rawText ?? '');
  if (!runId || !clean.trim()) {
    document.getElementById('ptyInput')?.focus();
    return;
  }
  const sendBtn = document.getElementById('ptySendBtn');
  if (sendBtn) sendBtn.disabled = true;
  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/input`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text: clean }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const input = document.getElementById('ptyInput');
    if (input) {
      input.value = '';
      input.focus();
    }
    const run = state.managedRuns.find((r) => r.id === runId);
    if (run) fetchManagedRunOutput(run, true);
  } catch (err) {
    showToast(`Terminal input failed: ${err.message}`, true);
  } finally {
    const btnNow = document.getElementById('ptySendBtn');
    if (btnNow) btnNow.disabled = false;
  }
}

async function runLifecycleAction(runId, action) {
  if (state.readOnly) {
    showToast('Read-only mode — action disabled', true);
    return;
  }
  if (!runId || !action || state._runActionInFlight.has(runId)) return;
  state._runActionInFlight.add(runId);
  const selNow = (state.snapshot?.agents || []).find((a) => a.id === state.selectedAgentId) || null;
  if (state.drawerOpen && state.activeTab === 'log' && selNow) {
    const runNow = getManagedRunForAgent(selNow.id);
    if (runNow && runNow.id === runId) renderManagedTerminal(runNow);
  }
  if (state.viewMode === 'fleet' && state.fleetView === 'topology') {
    renderFleetTopology(state.snapshot || { agents: [], conflicts: [], analytics: {} });
  }

  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/${action}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({}),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const labels = {
      stop: 'Stopped managed agent',
      merge: 'Merged isolated worktree branch',
      cleanup: 'Cleaned up isolated worktree',
    };
    showToast(data?.message || labels[action] || `Run ${action} completed`);
    if (action === 'stop') stopRunOutputPolling();
    await Promise.all([fetchManagedRuns(true), state.replayMode ? Promise.resolve() : fetchInitialSnapshot()]);
  } catch (err) {
    showToast(`Run ${action} failed: ${err.message}`, true);
  } finally {
    state._runActionInFlight.delete(runId);
    const selAfter = (state.snapshot?.agents || []).find((a) => a.id === state.selectedAgentId) || null;
    if (state.drawerOpen && state.activeTab === 'log' && selAfter) {
      const runAfter = getManagedRunForAgent(selAfter.id);
      if (runAfter) {
        renderManagedTerminal(runAfter);
        if (runAfter.id === runId) fetchManagedRunOutput(runAfter, true);
      }
    }
    if (state.viewMode === 'fleet' && state.fleetView === 'topology') {
      renderFleetTopology(state.snapshot || { agents: [], conflicts: [], analytics: {} });
    }
  }
}

function refreshRunViewsAfterMetaChange(runId) {
  const selNow = (state.snapshot?.agents || []).find((a) => a.id === state.selectedAgentId) || null;
  if (state.drawerOpen && state.activeTab === 'log' && selNow) {
    const runNow = getManagedRunForAgent(selNow.id);
    if (runNow && (!runId || runNow.id === runId)) renderManagedTerminal(runNow);
  }
  if (state.viewMode === 'fleet' && state.fleetView === 'topology') {
    renderFleetTopology(state.snapshot || { agents: [], conflicts: [], analytics: {} });
  }
}

async function createRunPR(runId) {
  if (state.readOnly) {
    showToast('Read-only mode — creating PRs is disabled', true);
    return;
  }
  if (!runId || state._runActionInFlight.has(runId)) return;
  state._runActionInFlight.add(runId);
  refreshRunViewsAfterMetaChange(runId);
  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/pr`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({}),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    const prUrl = data?.pr_url || data?.url || '';
    const ghCmd = data?.command || data?.gh_command || data?.suggested_command || '';
    if (prUrl) {
      state.runPRUrls.set(runId, prUrl);
      await copyText(prUrl);
      showToast(`PR created & copied: ${prUrl}`);
      return;
    }
    if (ghCmd) {
      await copyText(ghCmd);
      showToast(`Copied gh command: ${ghCmd}`);
      return;
    }
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    showToast(data?.message || 'Pull request created');
  } catch (err) {
    showToast(`Create PR failed: ${err.message}`, true);
  } finally {
    state._runActionInFlight.delete(runId);
    refreshRunViewsAfterMetaChange(runId);
  }
}

async function checkRunCI(runId) {
  if (!runId || state._runActionInFlight.has(runId)) return;
  state._runActionInFlight.add(runId);
  refreshRunViewsAfterMetaChange(runId);
  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/ci`);
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok && !data?.status && !data?.checks) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const rawStatus = String(data?.status || data?.state || '').toLowerCase().trim();
    const checks = Array.isArray(data?.checks) ? data.checks : [];
    const failedCount = Number(data?.failed ?? checks.filter((c) => /fail|err|cancel/i.test(String(c?.status || c?.conclusion || c?.state || ''))).length) || 0;
    const passedCount = Number(data?.passed ?? checks.filter((c) => /pass|succ|ok/i.test(String(c?.status || c?.conclusion || c?.state || ''))).length) || 0;
    const totalCount = Number(data?.total ?? checks.length) || 0;
    const normState = (rawStatus === 'failing' || rawStatus === 'failed' || rawStatus === 'failure' || failedCount > 0)
      ? 'failing'
      : ((rawStatus === 'passing' || rawStatus === 'passed' || rawStatus === 'success')
        ? 'passing'
        : ((rawStatus === 'pending' || rawStatus === 'running') ? 'pending' : 'unavailable'));

    let summary = data?.summary || data?.message || '';
    if (!summary) {
      if (normState === 'passing') summary = totalCount ? `CI passing (${passedCount}/${totalCount})` : 'CI checks passing';
      else if (normState === 'failing') summary = failedCount ? `CI failing (${failedCount} failed)` : 'CI checks failing';
      else if (normState === 'pending') summary = 'CI checks running';
      else summary = 'CI checks unavailable';
    }
    state.runCIStatus.set(runId, { state: normState, summary, checks });
    if (normState === 'failing') {
      showToast(`${summary} — click Fix CI to spawn repair agent`, true);
    } else {
      showToast(summary);
    }
  } catch (err) {
    state.runCIStatus.set(runId, { state: 'unavailable', summary: `CI unavailable: ${err.message}`, checks: [] });
    showToast(`CI check unavailable: ${err.message}`, true);
  } finally {
    state._runActionInFlight.delete(runId);
    refreshRunViewsAfterMetaChange(runId);
  }
}

async function fixRunCI(runId) {
  if (state.readOnly) {
    showToast('Read-only mode — Fix CI is disabled', true);
    return;
  }
  if (!runId || state._runActionInFlight.has(runId)) return;
  state._runActionInFlight.add(runId);
  refreshRunViewsAfterMetaChange(runId);
  try {
    const res = await fetch(`/api/runs/${encodeURIComponent(runId)}/fix-ci`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({}),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const targetAgentId = data?.agent_id || data?.run?.agent_id || data?.fix_run?.agent_id || '';
    await Promise.all([fetchManagedRuns(true), state.replayMode ? Promise.resolve() : fetchInitialSnapshot()]);
    if (targetAgentId) {
      if (state.viewMode === 'fleet') setViewMode('3d');
      const existsInSnap = (state.snapshot?.agents || []).some((a) => a.id === targetAgentId);
      if (existsInSnap) {
        selectAndFocus(targetAgentId, { openDrawer: true });
      } else {
        state.selectedAgentId = targetAgentId;
        office3D.setSelected(targetAgentId);
        if (!state.drawerOpen) setDrawerOpen(true);
      }
      setInspectorTab('log');
    }
    showToast(data?.message || 'Spawned CI auto-fix agent in worktree');
  } catch (err) {
    showToast(`Fix CI failed: ${err.message}`, true);
  } finally {
    state._runActionInFlight.delete(runId);
    refreshRunViewsAfterMetaChange(runId);
  }
}

function renderLogTab(selected, forceFetch = false) {
  if (!els.tabLog) return;
  if (!selected) {
    stopRunOutputPolling();
    state.transcriptAgentId = null;
    state._transcriptReqToken = null;
    state.transcriptLoading = false;
    renderLogTabContents(null);
    return;
  }

  const managedRun = getManagedRunForAgent(selected.id);
  if (managedRun) {
    state.transcriptAgentId = null;
    state._transcriptReqToken = null;
    state.transcriptLoading = false;
    renderManagedTerminal(managedRun);
    fetchManagedRunOutput(managedRun, forceFetch);
    fetchManagedRuns(false);
    return;
  }

  stopRunOutputPolling();
  const switched = state.transcriptAgentId !== selected.id;
  if (switched) {
    state.transcriptAgentId = selected.id;
    state._lastTranscriptFetchAt = 0;
  }
  renderLogTabContents(selected);
  if (forceFetch || switched || (Date.now() - state._lastTranscriptFetchAt >= 2500)) {
    fetchAgentTranscript(selected.id, forceFetch || switched);
  }
}

function renderToolsTab(selected, agents) {
  if (!els.tabTools) return;
  const toolTotals = {};
  const fileToAgent = new Map();
  const sourceList = selected ? [selected] : agents;

  for (const a of sourceList) {
    if (a.tool_counts) {
      for (const [k, v] of Object.entries(a.tool_counts)) toolTotals[k] = (toolTotals[k] || 0) + v;
    }
    if (a.touched_files) {
      for (const f of a.touched_files) {
        if (!fileToAgent.has(f)) fileToAgent.set(f, a.id);
      }
    }
  }

  const files = Array.from(fileToAgent.keys()).slice(0, 20);
  const filesHtml = files.length
    ? files.map((fp) => {
        const parts = fp.split('/');
        const base = parts.pop() || fp;
        const diffAgent = selected?.id || fileToAgent.get(fp) || '';
        return `<div class="file-item clickable" role="button" tabindex="0" data-open-diff="${esc(fp)}" data-diff-agent="${esc(diffAgent)}" title="${esc(fp)}"><div class="file-item-main"><div class="file-base">${esc(base)}</div><div class="file-dir">${esc(parts.join('/') || '/')}</div></div><div class="file-item-actions"><span class="file-diff-hint">Diff ↗</span><button type="button" class="file-open-btn" data-open-editor="${esc(fp)}" data-editor-agent="${esc(diffAgent)}" title="Open file in VS Code / Cursor">Open ↗</button></div></div>`;
      }).join('')
    : `<div class="muted-empty">No touched files yet.</div>`;

  const sortedTools = Object.entries(toolTotals).sort((a, b) => b[1] - a[1]).slice(0, 12);
  const maxCount = sortedTools.length ? Math.max(1, sortedTools[0][1]) : 1;

  const toolsHtml = sortedTools.length
    ? sortedTools.map(([tool, count]) => `
        <div class="tool-row">
          <div class="tool-row-head"><span>${esc(tool)}</span><span>${count}</span></div>
          <div class="tool-track"><div class="tool-fill" style="width:${Math.max(8, Math.round((count / maxCount) * 100))}%"></div></div>
        </div>
      `).join('')
    : `<div class="muted-empty">No tool calls recorded yet.</div>`;

  els.tabTools.innerHTML = `
    <div class="section-label">Recently Touched Files</div>
    <div class="file-list">${filesHtml}</div>
    <div class="section-label">Tool Invocations</div>
    <div class="tool-bar-list">${toolsHtml}</div>
  `;
}

// Hierarchical Lead -> Indented Subagents Robots Roster Tree (with Collapsible Idle Subagent Groups)
function renderRosterCard(a, indented, subCnt) {
  const isSelected = a.id === state.selectedAgentId;
  const isSub = isSubagent(a);
  const theme = KIND_THEME[a.kind] || KIND_THEME.custom;
  const tok = (a.tokens?.input || 0) + (a.tokens?.output || 0);
  const zoneLabel = getAgentZoneLabel(a);
  const displayName = isSub ? (a.role || (a.name || a.id).split('·')[0].trim()) : (a.name || a.id);
  const subCountHtml = !isSub && subCnt > 0 ? `<span class="roster-sub-count">+${subCnt}</span>` : '';
  const leadArrow = indented ? `<span class="hier-arrow">↳</span>` : '';

  return `
    <button type="button" class="roster-card ${isSelected ? 'selected' : ''} ${indented ? 'roster-sub-card' : ''}" data-roster-id="${esc(a.id)}">
      <div class="roster-top">
        <span class="roster-name">${leadArrow}<i class="dot state-${esc(a.state)}"></i><span class="roster-name-text">${esc(displayName)}</span>${subCountHtml}</span>
        <span class="ev-time">${esc(zoneLabel)}</span>
      </div>
      <div class="roster-action">${esc(a.current_action || 'Idle')}</div>
      <div class="roster-foot">
        <span>${esc(a.role || a.model || theme.name)}</span>
        <span>${formatCompact(tok)} · ${formatUSD(a.estimated_cost_usd || 0)}</span>
      </div>
    </button>
  `;
}

function renderRosterTab(agents) {
  if (!els.rosterList) return;
  const q = state.rosterQuery.trim().toLowerCase();
  const matches = (a) => !q ||
    (a.name || '').toLowerCase().includes(q) ||
    (a.kind || '').toLowerCase().includes(q) ||
    (a.model || '').toLowerCase().includes(q) ||
    (a.workspace || '').toLowerCase().includes(q) ||
    (a.project || '').toLowerCase().includes(q) ||
    (a.role || '').toLowerCase().includes(q) ||
    (a.current_file || '').toLowerCase().includes(q) ||
    (a.current_tool || '').toLowerCase().includes(q) ||
    (a.parent_name || '').toLowerCase().includes(q);

  const leads = [];
  const subsByParent = new Map();
  const orphanSubs = [];
  const leadIds = new Set(agents.filter((a) => !isSubagent(a)).map((a) => a.id));

  for (const a of agents) {
    if (!isSubagent(a)) {
      leads.push(a);
    } else if (a.parent_id && leadIds.has(a.parent_id)) {
      if (!subsByParent.has(a.parent_id)) subsByParent.set(a.parent_id, []);
      subsByParent.get(a.parent_id).push(a);
    } else {
      orphanSubs.push(a);
    }
  }

  const archivedSubs = state.snapshot?.stats?.archived_subagents || 0;
  let hiddenIdleSubsCount = 0;
  const rows = [];

  if (q) {
    for (const a of agents) {
      if (matches(a)) {
        const subCnt = isSubagent(a) ? 0 : (subsByParent.get(a.id)?.length || 0);
        rows.push(renderRosterCard(a, isSubagent(a), subCnt));
      }
    }
  } else {
    for (const l of leads) {
      const children = subsByParent.get(l.id) || [];
      rows.push(renderRosterCard(l, false, children.length));

      const activeSubs = children.filter((c) => isActiveState(c.state) || c.state === 'error');
      const idleSubs = children.filter((c) => !isActiveState(c.state) && c.state !== 'error');

      for (const c of activeSubs) {
        rows.push(renderRosterCard(c, true, 0));
      }

      if (state.hideIdleSubs) {
        hiddenIdleSubsCount += idleSubs.length;
      } else if (idleSubs.length >= 2) {
        const expanded = state.expandedIdleSubLeads.has(l.id);
        rows.push(`
          <button type="button" class="roster-idle-toggle" data-toggle-idle-lead="${esc(l.id)}" aria-expanded="${expanded ? 'true' : 'false'}">
            <span>+${idleSubs.length} idle subagents</span>
            <span class="roster-idle-toggle-action">${expanded ? 'Hide' : 'Show'}</span>
          </button>
        `);
        if (expanded) {
          for (const c of idleSubs) rows.push(renderRosterCard(c, true, 0));
        }
      } else {
        for (const c of idleSubs) rows.push(renderRosterCard(c, true, 0));
      }
    }

    for (const o of orphanSubs) {
      const isIdle = !isActiveState(o.state) && o.state !== 'error';
      if (state.hideIdleSubs && isIdle) {
        hiddenIdleSubsCount++;
        continue;
      }
      rows.push(renderRosterCard(o, false, 0));
    }
  }

  if (els.rosterHygieneBar) {
    const parts = [];
    if (hiddenIdleSubsCount > 0) parts.push(`${hiddenIdleSubsCount} idle subagent${hiddenIdleSubsCount === 1 ? '' : 's'} hidden`);
    if (archivedSubs > 0) parts.push(`${archivedSubs} archived`);
    if (parts.length > 0) {
      els.rosterHygieneBar.innerHTML = `
        <span>${esc(parts.join(' · '))}</span>
        ${hiddenIdleSubsCount > 0 ? `<button type="button" class="roster-hygiene-link" data-show-idle-subs="1">Show idle</button>` : ''}
      `;
      els.rosterHygieneBar.classList.remove('hidden');
    } else {
      els.rosterHygieneBar.classList.add('hidden');
      els.rosterHygieneBar.innerHTML = '';
    }
  }

  if (rows.length === 0) {
    els.rosterList.innerHTML = `<div class="muted-empty">${q ? 'No matching robots.' : 'No visible robots (idle subagents hidden).'}</div>`;
    return;
  }

  const activeRosterId = document.activeElement?.closest?.('[data-roster-id]')?.dataset?.rosterId || null;
  const activeToggleLeadId = document.activeElement?.closest?.('[data-toggle-idle-lead]')?.dataset?.toggleIdleLead || null;

  els.rosterList.innerHTML = rows.join('');

  if (activeRosterId) {
    els.rosterList.querySelector(`[data-roster-id="${CSS.escape(activeRosterId)}"]`)?.focus({ preventScroll: true });
  } else if (activeToggleLeadId) {
    els.rosterList.querySelector(`[data-toggle-idle-lead="${CSS.escape(activeToggleLeadId)}"]`)?.focus({ preventScroll: true });
  }
}

function refreshRelativeTimes() {
  document.querySelectorAll('[data-ts]').forEach((el) => {
    if (el.dataset.tsMode === 'clock') {
      el.textContent = formatClockTime(el.dataset.ts) || timeAgo(el.dataset.ts);
      el.title = timeAgo(el.dataset.ts);
    } else {
      el.textContent = timeAgo(el.dataset.ts);
    }
  });
  document.querySelectorAll('[data-started]').forEach((el) => { el.textContent = formatDuration(el.dataset.started); });
  document.querySelectorAll('[data-rib-ts]').forEach((el) => {
    const tip = `${el.dataset.ribSummary || ''} (${timeAgo(el.dataset.ribTs)})`;
    el.title = tip;
    el.setAttribute('aria-label', tip);
  });
}

function syncHideIdleSubsUI() {
  if (els.hideIdleSubsBtn) {
    els.hideIdleSubsBtn.classList.toggle('active', state.hideIdleSubs);
    els.hideIdleSubsBtn.setAttribute('aria-pressed', state.hideIdleSubs ? 'true' : 'false');
  }
}

function setHideIdleSubs(next) {
  state.hideIdleSubs = Boolean(next);
  try { localStorage.setItem('agents-view.hideIdleSubs', String(state.hideIdleSubs)); } catch (_) {}
  syncHideIdleSubsUI();
  office3D?.setHideIdleSubs?.(state.hideIdleSubs);
  renderOverflowBadge();
  state.dirtyTabs.roster = true;
  if (state.activeTab === 'roster' && state.snapshot) {
    renderRosterTab(state.snapshot.agents || []);
    state.dirtyTabs.roster = false;
  }
}

function renderOverflowBadge() {
  if (!els.stageOverflowBadge || !els.stageOverflowText) return;
  const capHidden = state.stageHiddenCount || 0;
  const hiddenIdleSubs = state.stageHiddenIdleSubs || 0;
  const archivedSubs = state.snapshot?.stats?.archived_subagents || 0;
  const parts = [];
  if (capHidden > 0) parts.push(`+${capHidden} off-stage`);
  if (hiddenIdleSubs > 0) parts.push(`${hiddenIdleSubs} idle subs hidden`);
  if (archivedSubs > 0) parts.push(`${archivedSubs} archived`);
  if (parts.length === 0) {
    els.stageOverflowBadge.classList.add('hidden');
    return;
  }
  els.stageOverflowText.textContent = `${parts.join(' · ')} · ⌘K`;
  els.stageOverflowBadge.classList.remove('hidden');
}

function showToast(message, isError = false) {
  if (!els.appToast) return;
  clearTimeout(state.toastTimer);
  els.appToast.textContent = message;
  els.appToast.classList.toggle('error', Boolean(isError));
  els.appToast.classList.remove('hidden');
  state.toastTimer = setTimeout(() => {
    els.appToast.classList.add('hidden');
  }, 3200);
}

async function pruneIdleSubagents() {
  if (state.pruneInFlight) return;
  state.pruneInFlight = true;
  if (els.btnPruneIdle) els.btnPruneIdle.disabled = true;
  try {
    const res = await fetch('/api/prune-idle', { method: 'POST' });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    let data = {};
    try { data = await res.json(); } catch (_) {}
    const count = Number(data?.pruned ?? data?.removed ?? data?.count ?? 0);
    showToast(count > 0 ? `Pruned ${count} idle subagent${count === 1 ? '' : 's'}` : 'No idle subagents to prune');
    await fetchInitialSnapshot();
  } catch (err) {
    showToast(`Prune failed: ${err.message}`, true);
  } finally {
    state.pruneInFlight = false;
    if (els.btnPruneIdle) els.btnPruneIdle.disabled = false;
  }
}

// --- Instant Command Palette / Quick-Jump (⌘K or /) ---
function fuzzyScore(query, target) {
  if (!query) return 1;
  const q = query.toLowerCase();
  const t = String(target || '').toLowerCase();
  if (!t) return 0;
  const idx = t.indexOf(q);
  if (idx !== -1) {
    const boundary = idx === 0 || /[\s/_\-.·]/.test(t[idx - 1]);
    return 120 - Math.min(idx, 60) + (boundary ? 35 : 0);
  }
  let qi = 0;
  let score = 0;
  let streak = 0;
  for (let ti = 0; ti < t.length && qi < q.length; ti++) {
    if (t[ti] === q[qi]) {
      streak++;
      score += 4 + streak * 2;
      qi++;
    } else {
      streak = 0;
    }
  }
  return qi === q.length ? score : 0;
}

function getPaletteQuickActions() {
  const curTheme = document.documentElement.dataset.theme || 'day';
  const curIdle = state.hideIdleSubs ? 'On' : 'Off';
  const curAudio = sound.enabled ? 'On' : 'Off';
  const curDemo = state.snapshot?.demo_mode ? 'On' : 'Off';
  const curBackdrop = state.backdropMode === 'campus' ? 'Campus' : 'Studio';
  const curLabels = state.labelMode === 'all' ? 'All' : 'Auto';
  const curInspector = state.drawerOpen ? 'Open' : 'Closed';
  const curDirector = office3D.directorTour ? 'On' : 'Off';
  const curOrbit = office3D.autoOrbit ? 'On' : 'Off';
  const curView = state.viewMode === 'fleet' ? 'Fleet Matrix' : '3D Studio';
  const curReplay = state.replayMode ? 'Active' : 'Live';
  const allActions = [
    ...(state.readOnly ? [] : [
      { id: 'act:spawn', title: 'Spawn Worktree-Isolated Agent', sub: 'Launch a parallel coding agent in an isolated git worktree · Key Shift+N', tag: 'SPAWN', search: 'spawn launch parallel agent worktree isolated terminal claude codex gemini aider opencode shift n', run: () => openSpawnModal(document.activeElement) },
      { id: 'act:playbooks', title: 'Open Swarm Playbooks (P)', sub: 'Launch parallel review squads or multi-stage agent DAG pipelines · Key P', tag: 'SWARM', search: 'swarm playbooks parallel squad pipeline dag multi agent template launch p', run: () => openPlaybooksModal(document.activeElement) },
    ]),
    { id: 'act:view-fleet', title: 'Toggle Fleet Matrix (100+ Agents)', sub: `Current: ${curView} · Switch between 3D Studio & Spatial Fleet Matrix · Key G / Tab`, tag: 'VIEW', search: 'toggle fleet matrix 100 agents spatial swarm grid 3d studio g tab', run: () => setViewMode(state.viewMode === 'fleet' ? '3d' : 'fleet') },
    { id: 'act:replay', title: 'Session Replay Scrubber (Y)', sub: `Current: ${curReplay} · Scrub recorded fleet history timelapse · Key Y`, tag: 'OPS', search: 'session replay timelapse scrubber history playback timeline y', run: () => toggleReplayMode() },
    { id: 'act:ops-alerts', title: 'Alerts & Spend Guardrails (A)', sub: 'Inspect stuck-loop alerts, budget caps & desktop notifications · Key A', tag: 'OPS', search: 'alerts spend guardrails budget stuck loop notifications ops a', run: () => openOpsModal('alerts', document.activeElement) },
    { id: 'act:ops-analytics', title: 'Cost Analytics (Model & Repo)', sub: 'Breakdown of spend by model, repo, cache hit rate & connected nodes', tag: 'OPS', search: 'cost analytics spend model repo cache hit nodes breakdown', run: () => openOpsModal('analytics', document.activeElement) },
    { id: 'act:ops-otlp', title: 'OTLP Traces & Remote Relay', sub: 'OpenTelemetry OTLP endpoints, install-hooks CLI & remote devbox relay', tag: 'OPS', search: 'otlp traces remote relay install hooks opentelemetry telemetry ssh', run: () => openOpsModal('otlp', document.activeElement) },
    { id: 'act:ops-automation', title: 'Event Automation Rules (IFTTT)', sub: 'Configure webhooks, shell commands & alerts triggered on agent events', tag: 'OPS', search: 'automation rules ifttt webhook trigger command notify event ops', run: () => openOpsModal('automation', document.activeElement) },
    ...(state.readOnly ? [] : [
      { id: 'act:demo-9', title: 'Demo: 9-Agent Studio', sub: 'Launch 9-agent architectural studio simulation (5 leads + 4 subs)', tag: 'DEMO', search: 'demo studio 9 agent simulate sample fleet', run: () => startDemoScale(9) },
      { id: 'act:demo-100', title: 'Demo: 100-Agent Parallel Swarm', sub: 'Launch 100-agent parallel swarm stress demo across studio bays', tag: 'DEMO', search: 'demo swarm 100 agents parallel stress scale fleet', run: () => startDemoScale(100) },
    ]),
    { id: 'act:cam-overview', title: 'Camera: Overview (Campus)', sub: 'Full 3D campus overview · Key 1', tag: 'CAM', search: 'camera overview campus 1', run: () => jumpToPreset('overview') },
    { id: 'act:cam-desks', title: 'Camera: Studio Coding Desks', sub: 'Lead engineering desks · Key 2', tag: 'CAM', search: 'camera studio desks coding 2', run: () => jumpToPreset('desks') },
    { id: 'act:cam-pods', title: 'Camera: Subagent Pod Lab', sub: 'Micro-drone pod bay · Key 6', tag: 'CAM', search: 'camera pod lab subagent 6', run: () => jumpToPreset('pods') },
    { id: 'act:cam-server', title: 'Camera: Server Vault', sub: 'Glass server racks · Key 3', tag: 'CAM', search: 'camera server vault 3', run: () => jumpToPreset('server') },
    { id: 'act:cam-holo', title: 'Camera: Hologram War Room', sub: 'Architecture holo table · Key 4', tag: 'CAM', search: 'camera holo war room 4', run: () => jumpToPreset('holo') },
    { id: 'act:cam-lounge', title: 'Camera: Espresso Lounge', sub: 'Idle & standby lounge · Key 5', tag: 'CAM', search: 'camera lounge espresso 5', run: () => jumpToPreset('lounge') },
    { id: 'act:cam-terrace', title: 'Camera: Outdoor Terrace', sub: 'Pergola & patio · Key 7', tag: 'CAM', search: 'camera terrace outdoor patio 7', run: () => jumpToPreset('terrace') },
    { id: 'act:cam-garden', title: 'Camera: Koi Garden', sub: 'Landscape, trees & koi pond · Key 8', tag: 'CAM', search: 'camera koi garden pond 8', run: () => jumpToPreset('garden') },
    { id: 'act:cam-archive', title: 'Camera: Archive Gallery', sub: 'Reading room & document vault · Key 9', tag: 'CAM', search: 'camera archive gallery vault 9', run: () => jumpToPreset('archive') },
    { id: 'act:cam-follow', title: 'Camera: Follow Selected Robot', sub: 'Toggle follow tracking · Key F', tag: 'CAM', search: 'camera follow track robot f', run: () => toggleFollowSelected() },
    { id: 'act:director', title: `Director Tour (Currently: ${curDirector})`, sub: 'Autonomous cinematic camera tour · Key D / T', tag: 'CAM', search: 'director tour cinematic auto camera d t', run: () => toggleDirectorTour() },
    { id: 'act:orbit', title: `Auto-Orbit (Currently: ${curOrbit})`, sub: 'Slow architectural studio orbit · Key O', tag: 'CAM', search: 'auto orbit turntable rotate camera o', run: () => toggleAutoOrbit() },
    { id: 'act:inspector', title: `Toggle Inspector (Currently: ${curInspector})`, sub: 'Open or close slide-over telemetry inspector · Key I', tag: 'UI', search: 'toggle inspector drawer panel sidebar telemetry i', run: () => { setDrawerOpen(!state.drawerOpen); syncCameraModesUI(); } },
    { id: 'act:backdrop', title: 'Toggle Backdrop (Studio / Campus)', sub: `Current: ${curBackdrop} · Switch between Studio Diorama & Full Campus · Key B`, tag: 'VIEW', search: 'toggle backdrop studio diorama full campus background b', run: () => toggleBackdropMode() },
    { id: 'act:labels', title: 'Toggle Labels (Auto / All)', sub: `Current: ${curLabels} · Switch clean auto labels vs all robot tags · Key N`, tag: 'VIEW', search: 'toggle labels tags auto all clean declutter n', run: () => toggleLabelMode() },
    { id: 'act:demo', title: `Demo Fleet (Currently: ${curDemo})`, sub: 'Toggle simulated multi-agent studio fleet', tag: 'ACTION', search: 'demo fleet simulate sample robots', run: () => toggleDemo() },
    { id: 'act:hooks', title: 'Connect Hooks', sub: 'Configure Claude Code, Codex, & curl event hooks', tag: 'ACTION', search: 'connect hooks setup integration claude curl api events', run: () => openHooksModal(document.activeElement) },
    { id: 'act:snapshot', title: 'Capture PNG Snapshot', sub: 'Download high-res 3D studio frame · Key S', tag: 'ACTION', search: 'capture png snapshot screenshot photo camera s', run: () => captureStudioPNG() },
    { id: 'act:theme', title: `Toggle Theme (Current: ${curTheme})`, sub: 'Cycle Day / Night / Sunset · Key L', tag: 'ACTION', search: 'toggle theme mood day night sunset lighting l', run: () => toggleStudioTheme() },
    { id: 'act:audio', title: `Toggle Studio Audio (Currently: ${curAudio})`, sub: 'Studio foley, chimes & koi ambience · Key M', tag: 'ACTION', search: 'toggle audio sound mute ambience m', run: () => { sound.toggle(); syncAudioUI(); } },
    { id: 'act:hide-idle', title: `Toggle Hide Idle Subs (Currently: ${curIdle})`, sub: 'Declutter idle subagents from stage & roster · Key H', tag: 'ACTION', search: 'toggle hide idle subagents subs crowd hygiene h', run: () => setHideIdleSubs(!state.hideIdleSubs) },
    ...(state.readOnly ? [] : [
      { id: 'act:prune', title: 'Prune Idle Subagents', sub: 'Archive idle subagents via POST /api/prune-idle', tag: 'ACTION', search: 'prune idle subagents clean archive', run: () => pruneIdleSubagents() },
    ]),
  ];
  return state.readOnly ? allActions.filter((a) => a.id !== 'act:demo') : allActions;
}

function buildCommandPaletteItems(query) {
  const q = (query || '').trim();
  const agents = state.snapshot?.agents || [];

  const scoredAgents = [];
  for (const a of agents) {
    const sm = STATE_META[a.state] || STATE_META.idle;
    const fields = [
      a.name,
      a.kind,
      a.role,
      a.workspace,
      a.project,
      a.state,
      sm.label,
      a.current_file,
      a.current_tool,
      a.current_action,
      a.parent_name,
    ];
    let best = q ? 0 : (isActiveState(a.state) || a.state === 'error' ? 100 : 40) + (isSubagent(a) ? 0 : 20);
    if (q) {
      for (const f of fields) {
        const s = fuzzyScore(q, f);
        if (s > best) best = s;
      }
    }
    if (best > 0) {
      const ws = (a.workspace || a.project || '').split('/').filter(Boolean).pop() || '';
      const fileBase = a.current_file ? a.current_file.split('/').pop() : '';
      const subParts = [sm.label, a.current_tool, fileBase, ws, a.role].filter(Boolean);
      scoredAgents.push({
        group: 'Agents',
        id: `agent:${a.id}`,
        agentId: a.id,
        score: best,
        isAgent: true,
        agent: a,
        title: a.name || a.id,
        sub: subParts.join(' · ') || a.kind,
        right: isSubagent(a) ? 'SUB' : 'LEAD',
      });
    }
  }
  scoredAgents.sort((x, y) => y.score - x.score);

  const actions = getPaletteQuickActions();
  const scoredActions = [];
  for (const act of actions) {
    const score = q ? Math.max(fuzzyScore(q, act.title), fuzzyScore(q, act.search), fuzzyScore(q, act.sub)) : 10;
    if (score > 0) {
      scoredActions.push({
        group: 'Quick Actions',
        id: act.id,
        score,
        isAgent: false,
        title: act.title,
        sub: act.sub,
        right: act.tag,
        run: act.run,
      });
    }
  }
  if (q) scoredActions.sort((x, y) => y.score - x.score);

  const items = q
    ? [...scoredAgents.slice(0, 14), ...scoredActions.slice(0, 8)]
    : [...scoredAgents.slice(0, 10), ...scoredActions];

  return items;
}

function renderCommandPalette() {
  if (!els.cmdPaletteList || !els.cmdPaletteInput) return;
  const items = buildCommandPaletteItems(els.cmdPaletteInput.value);
  state.cmdPaletteItems = items;
  if (state.cmdPaletteActiveIdx >= items.length) state.cmdPaletteActiveIdx = Math.max(0, items.length - 1);

  if (items.length === 0) {
    els.cmdPaletteList.innerHTML = `<div class="cmd-empty">No matching agents, files, or commands.</div>`;
    els.cmdPaletteInput.setAttribute('aria-activedescendant', '');
    return;
  }

  let html = '';
  let lastGroup = '';
  items.forEach((item, idx) => {
    if (item.group !== lastGroup) {
      lastGroup = item.group;
      html += `<div class="cmd-group-label">${esc(item.group)}</div>`;
    }
    const isAct = idx === state.cmdPaletteActiveIdx;
    const domId = `cmdOpt_${idx}`;
    const dotHtml = item.isAgent
      ? `<i class="dot state-${esc(item.agent.state)}"></i><span class="${isSubagent(item.agent) ? 'role-pill-sub' : 'role-pill-lead'}">${esc(item.right)}</span>`
      : `<span class="ev-type-badge">${esc(item.right)}</span>`;
    html += `
      <button id="${domId}" type="button" role="option" aria-selected="${isAct ? 'true' : 'false'}" class="cmd-item ${isAct ? 'active' : ''}" data-cmd-idx="${idx}">
        <span class="cmd-item-left">
          ${dotHtml}
          <span class="cmd-item-main">
            <span class="cmd-item-title">${esc(item.title)}</span>
            <span class="cmd-item-sub">${esc(item.sub)}</span>
          </span>
        </span>
        <span class="cmd-item-right">${item.isAgent ? esc((STATE_META[item.agent.state] || STATE_META.idle).zone) : '↵'}</span>
      </button>
    `;
  });

  els.cmdPaletteList.innerHTML = html;
  const activeEl = els.cmdPaletteList.querySelector(`[data-cmd-idx="${state.cmdPaletteActiveIdx}"]`);
  if (activeEl) {
    els.cmdPaletteInput.setAttribute('aria-activedescendant', activeEl.id);
    activeEl.scrollIntoView({ block: 'nearest' });
  }
}

function updateCommandPaletteSelection(nextIdx) {
  const len = state.cmdPaletteItems.length;
  if (!len) return;
  state.cmdPaletteActiveIdx = ((nextIdx % len) + len) % len;
  const nodes = els.cmdPaletteList?.querySelectorAll('.cmd-item[data-cmd-idx]');
  if (!nodes) return;
  nodes.forEach((el) => {
    const idx = Number(el.dataset.cmdIdx);
    const active = idx === state.cmdPaletteActiveIdx;
    el.classList.toggle('active', active);
    el.setAttribute('aria-selected', active ? 'true' : 'false');
    if (active) {
      els.cmdPaletteInput?.setAttribute('aria-activedescendant', el.id);
      el.scrollIntoView({ block: 'nearest' });
    }
  });
}

function executeCommandItem(idx) {
  const item = state.cmdPaletteItems[idx];
  if (!item) return;
  closeCommandPalette(false);
  if (item.isAgent) {
    selectAndFocus(item.agentId);
  } else if (typeof item.run === 'function') {
    item.run();
  }
}

function openCommandPalette(opener) {
  if (!els.cmdPaletteBackdrop || !els.cmdPaletteInput) return;
  setMorePopoverOpen(false);
  if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
    els.shortcutsPopover.classList.add('hidden');
    els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
  }
  state.cmdPaletteOpener = opener || document.activeElement;
  state.cmdPaletteOpen = true;
  state.cmdPaletteActiveIdx = 0;
  els.cmdPaletteInput.value = '';
  els.cmdPaletteBackdrop.classList.remove('hidden');
  renderCommandPalette();
  els.cmdPaletteInput.focus();
}

function closeCommandPalette(restoreFocus = true) {
  if (!els.cmdPaletteBackdrop) return;
  state.cmdPaletteOpen = false;
  els.cmdPaletteBackdrop.classList.add('hidden');
  if (restoreFocus && state.cmdPaletteOpener && state.cmdPaletteOpener.offsetParent !== null && typeof state.cmdPaletteOpener.focus === 'function') {
    state.cmdPaletteOpener.focus();
  }
  state.cmdPaletteOpener = null;
}

function selectAndFocus(agentId, opts = {}) {
  const { openDrawer = true } = opts;
  const targetAgent = agentId ? (state.snapshot?.agents || []).find((a) => a.id === agentId) : null;
  if (!targetAgent) return;
  if (state.hideIdleSubs && isSubagent(targetAgent) && !isActiveState(targetAgent.state) && targetAgent.state !== 'error') {
    setHideIdleSubs(false);
  }
  state.selectedAgentId = agentId;
  office3D.setSelected(agentId);
  const visible = getFilteredAgents();
  if (!visible.some((a) => a.id === agentId)) {
    setFilter('all');
  } else if (!office3D.robots?.has?.(agentId)) {
    renderStage();
  }
  office3D.focusAgent(agentId);
  syncPresetButtons(null);
  syncCameraModesUI();
  if (openDrawer && !state.drawerOpen) setDrawerOpen(true);
  markAllTabsDirty();
  renderInspector();
  if (state.viewMode === 'fleet' && state.snapshot) {
    scheduleFleetRender(state.snapshot, true);
  }
}

function setFilter(mode) {
  state.filter = mode;
  document.querySelectorAll('[data-filter]').forEach((b) => {
    const act = b.dataset.filter === mode;
    b.classList.toggle('active', act);
    b.setAttribute('aria-pressed', act ? 'true' : 'false');
  });
  renderStage();
  syncCameraModesUI();
}

function setDrawerOpen(open) {
  state.drawerOpen = Boolean(open);
  document.documentElement.dataset.drawer = state.drawerOpen ? 'open' : 'closed';
  els.workspaceGrid?.classList.toggle('drawer-collapsed', !state.drawerOpen);
  const panel = els.inspectorPanel || document.getElementById('inspectorPanel');
  if (panel) {
    panel.inert = !state.drawerOpen;
    panel.setAttribute('aria-hidden', state.drawerOpen ? 'false' : 'true');
  }
  els.drawerToggleBtn?.classList.toggle('active', state.drawerOpen);
  els.drawerToggleBtn?.setAttribute('aria-pressed', state.drawerOpen ? 'true' : 'false');
  try { localStorage.setItem('agents-view.drawer', String(state.drawerOpen)); } catch (_) {}
  if (state.drawerOpen && state.snapshot) {
    if (state._inspectorRenderTimer) {
      clearTimeout(state._inspectorRenderTimer);
      state._inspectorRenderTimer = null;
    }
    if (state.activeTab === 'log') state.dirtyTabs.log = true;
    renderInspector();
  } else if (!state.drawerOpen) {
    stopRunOutputPolling();
  }
}

function setMorePopoverOpen(open) {
  state.moreOpen = Boolean(open);
  if (els.morePopover) {
    els.morePopover.classList.toggle('hidden', !state.moreOpen);
  }
  els.moreControlsBtn?.classList.toggle('active', state.moreOpen);
  els.moreControlsBtn?.setAttribute('aria-expanded', state.moreOpen ? 'true' : 'false');
}

function syncThemeUI() {
  const cur = document.documentElement.dataset.theme || 'day';
  els.moodSwitcher?.querySelectorAll('.mood-btn').forEach((btn) => {
    const active = btn.dataset.mood === cur;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', active ? 'true' : 'false');
    btn.tabIndex = active ? 0 : -1;
  });
  els.moodIconNight?.classList.toggle('hidden', cur !== 'night');
  els.moodIconSunset?.classList.toggle('hidden', cur !== 'sunset');
  els.moodIconDay?.classList.toggle('hidden', cur !== 'day');
  if (els.moodCycleBtn) {
    const labels = { night: 'Night Studio', sunset: 'Golden Sunset', day: 'Daylight' };
    els.moodCycleBtn.title = `Lighting: ${labels[cur] || cur} — Click to cycle (L)`;
    els.moodCycleBtn.setAttribute('aria-label', `Cycle lighting mood (currently ${labels[cur] || cur})`);
  }
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', cur === 'day' ? '#EAE6DF' : (cur === 'sunset' ? '#17120F' : '#111110'));
}

function syncAudioUI() {
  els.audioToggleBtn?.classList.toggle('active', sound.enabled);
  els.audioToggleBtn?.setAttribute('aria-pressed', sound.enabled ? 'true' : 'false');
  els.audioIconOn?.classList.toggle('hidden', !sound.enabled);
  els.audioIconOff?.classList.toggle('hidden', sound.enabled);
}

function syncBackdropUI() {
  const isCampus = state.backdropMode === 'campus';
  els.backdropToggleBtn?.classList.toggle('active', isCampus);
  els.backdropToggleBtn?.setAttribute('aria-pressed', isCampus ? 'true' : 'false');
  if (els.backdropToggleLabel) {
    els.backdropToggleLabel.textContent = isCampus ? 'Campus' : 'Studio';
  }
}

function setBackdropMode(mode, notify = false) {
  const next = mode === 'campus' ? 'campus' : 'studio';
  const applied = office3D?.setBackdropMode?.(next) || next;
  state.backdropMode = applied === 'campus' ? 'campus' : 'studio';
  try { localStorage.setItem('agents-view.backdrop', state.backdropMode); } catch (_) {}
  syncBackdropUI();
  if (notify) {
    showToast(state.backdropMode === 'campus' ? 'Backdrop: Full Campus' : 'Backdrop: Studio Diorama');
  }
}

function toggleBackdropMode() {
  setBackdropMode(state.backdropMode === 'campus' ? 'studio' : 'campus', true);
}

function syncLabelsUI() {
  const isAll = state.labelMode === 'all';
  els.labelsToggleBtn?.classList.toggle('active', isAll);
  els.labelsToggleBtn?.setAttribute('aria-pressed', isAll ? 'true' : 'false');
  if (els.labelsToggleLabel) {
    els.labelsToggleLabel.textContent = isAll ? 'All' : 'Auto';
  }
}

function setLabelMode(mode, notify = false) {
  const next = mode === 'all' ? 'all' : 'auto';
  const applied = office3D?.setLabelMode?.(next) || next;
  state.labelMode = applied === 'all' ? 'all' : 'auto';
  try { localStorage.setItem('agents-view.labels', state.labelMode); } catch (_) {}
  syncLabelsUI();
  if (notify) {
    showToast(state.labelMode === 'all' ? 'Labels: All' : 'Labels: Auto (clean)');
  }
}

function toggleLabelMode() {
  setLabelMode(state.labelMode === 'all' ? 'auto' : 'all', true);
}

function toggleDirectorTour() {
  fadeOnboardingToast();
  office3D.setDirectorTour(!office3D.directorTour);
  if (office3D.directorTour) syncPresetButtons(null);
  syncCameraModesUI();
}

function toggleAutoOrbit() {
  fadeOnboardingToast();
  office3D.setAutoOrbit(!office3D.autoOrbit);
  if (office3D.autoOrbit) syncPresetButtons(null);
  syncCameraModesUI();
}

function syncPresetButtons(activeName) {
  document.querySelectorAll('.cam-btn[data-preset]').forEach((b) => {
    const act = b.dataset.preset === activeName;
    b.classList.toggle('active', act);
    b.setAttribute('aria-pressed', act ? 'true' : 'false');
  });
}

function syncCameraModesUI() {
  els.autoOrbitBtn?.classList.toggle('active', office3D.autoOrbit);
  els.autoOrbitBtn?.setAttribute('aria-pressed', office3D.autoOrbit ? 'true' : 'false');
  if (els.directorBtn) {
    els.directorBtn.classList.toggle('active', office3D.directorTour);
    els.directorBtn.setAttribute('aria-pressed', office3D.directorTour ? 'true' : 'false');
  }

  const sel = (state.snapshot?.agents || []).find((a) => a.id === state.selectedAgentId);
  const onStage = Boolean(sel) && Boolean(office3D.robots?.has?.(sel.id));
  const shortName = sel ? (sel.role || (sel.name || sel.id).split('·')[0].trim()) : '';
  const noEmpty = !els.filterEmptyPill || els.filterEmptyPill.classList.contains('hidden');

  if (els.followStagePill) {
    const showFollow = onStage && (office3D.followMode || !state.drawerOpen) && noEmpty;
    els.followStagePill.classList.toggle('hidden', !showFollow);
    els.followStagePill.classList.toggle('active', onStage && office3D.followMode);
    els.followStagePill.setAttribute('aria-pressed', (onStage && office3D.followMode) ? 'true' : 'false');
    if (sel && els.followStageText) {
      els.followStageText.textContent = office3D.followMode ? `Following ${shortName}` : `Follow ${shortName}`;
    }
  }

  if (els.povStagePill) {
    const showPov = onStage && (office3D.povMode || !state.drawerOpen) && noEmpty;
    els.povStagePill.classList.toggle('hidden', !showPov);
    els.povStagePill.classList.toggle('active', onStage && office3D.povMode);
    els.povStagePill.setAttribute('aria-pressed', (onStage && office3D.povMode) ? 'true' : 'false');
    if (sel && els.povStageText) {
      els.povStageText.textContent = office3D.povMode ? `POV · ${shortName}` : 'POV Cam';
    }
  }

  const hdrFollow = document.getElementById('hdrFollowBtn');
  if (hdrFollow) {
    const isF = onStage && office3D.followMode;
    hdrFollow.classList.toggle('active', isF);
    hdrFollow.setAttribute('aria-pressed', isF ? 'true' : 'false');
    hdrFollow.textContent = isF ? 'Following' : 'Follow';
  }
  const hdrPov = document.getElementById('hdrPovBtn');
  if (hdrPov) {
    const isP = onStage && office3D.povMode;
    hdrPov.classList.toggle('active', isP);
    hdrPov.setAttribute('aria-pressed', isP ? 'true' : 'false');
  }
}

function ensureSelectedForCam() {
  if (!state.selectedAgentId) {
    const first = (state.snapshot?.agents || []).find((a) => isActiveState(a.state)) || state.snapshot?.agents?.[0];
    if (!first) return false;
    selectAndFocus(first.id, { openDrawer: state.drawerOpen });
    return true;
  }
  if (!office3D.robots?.has?.(state.selectedAgentId)) {
    selectAndFocus(state.selectedAgentId, { openDrawer: state.drawerOpen });
  }
  return true;
}

function toggleFollowSelected() {
  fadeOnboardingToast();
  if (!ensureSelectedForCam()) return;
  office3D.setFollowMode(!office3D.followMode);
}

function togglePovSelected() {
  fadeOnboardingToast();
  if (!ensureSelectedForCam()) return;
  office3D.setPovMode(!office3D.povMode);
}

let _snapTimer = null;
function captureStudioPNG() {
  const dataUrl = office3D.captureSnapshot();
  if (!dataUrl) return;

  if (els.shutterFlash) {
    els.shutterFlash.classList.remove('flash');
    void els.shutterFlash.offsetWidth;
    els.shutterFlash.classList.add('flash');
  }

  const now = new Date();
  const stamp = now.toISOString().replace(/[-:]/g, '').replace('T', '-').slice(0, 15);
  const a = document.createElement('a');
  a.href = dataUrl;
  a.download = `agents-view-campus-${stamp}.png`;
  document.body.appendChild(a);
  a.click();
  a.remove();

  if (els.snapshotBtn && els.snapIconCam && els.snapIconOk) {
    clearTimeout(_snapTimer);
    els.snapshotBtn.classList.add('snap-ok');
    els.snapIconCam.classList.add('hidden');
    els.snapIconOk.classList.remove('hidden');
    _snapTimer = setTimeout(() => {
      els.snapshotBtn.classList.remove('snap-ok');
      els.snapIconCam.classList.remove('hidden');
      els.snapIconOk.classList.add('hidden');
    }, 1200);
  }
}

function jumpToActivityEvent(evId) {
  if (!evId) return;
  if (state.activeTab !== 'activity') {
    document.querySelector('.tab-btn[data-tab="activity"]')?.click();
  }
  const target = els.tabActivity?.querySelector(`[data-ev-id="${CSS.escape(evId)}"]`);
  if (!target) return;
  target.scrollIntoView({ behavior: 'smooth', block: 'center' });
  clearTimeout(target._flashTimer);
  target.classList.add('flash-highlight');
  target._flashTimer = setTimeout(() => target.classList.remove('flash-highlight'), 1400);
}

function jumpToPreset(name) {
  fadeOnboardingToast();
  office3D.setCameraPreset(name);
  syncPresetButtons(name);
  syncCameraModesUI();
}

function setStudioTheme(mode) {
  const applied = office3D.setTheme(mode);
  document.documentElement.dataset.theme = applied;
  try { localStorage.setItem('agents-view.theme', applied); } catch (_) {}
  syncThemeUI();
}

function toggleStudioTheme() {
  const next = office3D.cycleTheme();
  document.documentElement.dataset.theme = next;
  try { localStorage.setItem('agents-view.theme', next); } catch (_) {}
  syncThemeUI();
}

function setDemoButtonsDisabled(disabled) {
  const btns = [
    els.demoToggleBtn,
    els.emptyDemoBtn,
    els.demoStudio9Btn,
    els.demoSwarm100Btn,
    els.fleetDemo9Btn,
    els.fleetDemo100Btn,
  ];
  for (const b of btns) {
    if (b) b.disabled = disabled;
  }
}

async function startDemoScale(scale = 9) {
  if (state.demoInFlight) return;
  state.demoInFlight = true;
  setDemoButtonsDisabled(true);
  try {
    const res = await fetch('/api/demo', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled: true, scale }),
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    state.demoScale = scale;
    await fetchInitialSnapshot();
    showToast(scale >= 50 ? `${scale}-Agent Parallel Swarm active` : `${scale}-Agent Studio Demo active`);
  } catch (err) {
    console.error('Demo scale failed:', err);
    showToast(`Demo launch failed: ${err.message}`, true);
  } finally {
    state.demoInFlight = false;
    setDemoButtonsDisabled(false);
  }
}

async function toggleDemo() {
  if (state.demoInFlight) return;
  state.demoInFlight = true;
  setDemoButtonsDisabled(true);
  const next = !state.snapshot?.demo_mode;
  const scale = state.demoScale || 9;
  try {
    const payload = next ? { enabled: true, scale } : { enabled: false };
    const res = await fetch('/api/demo', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    if (next) state.demoScale = scale;
    await fetchInitialSnapshot();
    if (next) {
      showToast(scale >= 50 ? `${scale}-Agent Parallel Swarm active` : `${scale}-Agent Studio Demo active`);
    } else {
      showToast('Demo fleet stopped');
    }
  } catch (err) {
    console.error('Demo toggle failed:', err);
    showToast(`Demo toggle failed: ${err.message}`, true);
  } finally {
    state.demoInFlight = false;
    setDemoButtonsDisabled(false);
  }
}

function populateHookSnippets() {
  const origin = window.location.origin;
  if (els.claudeSnippet) {
    els.claudeSnippet.textContent = JSON.stringify({
      hooks: {
        PreToolUse: [
          {
            matcher: '.*',
            hooks: [{ type: 'command', command: `curl -sS -X POST ${origin}/api/events -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true` }],
          },
        ],
        Stop: [
          {
            hooks: [{ type: 'command', command: `curl -sS -X POST ${origin}/api/events -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true` }],
          },
        ],
      },
    }, null, 2);
  }

  if (els.curlSnippet) {
    els.curlSnippet.textContent = `curl -X POST ${origin}/api/events \\
  -H "Content-Type: application/json" \\
  -d '{
    "agent_id": "sub-profiler-1",
    "agent_name": "Subagent · Profiler",
    "agent_kind": "claude",
    "is_subagent": true,
    "parent_id": "demo-claude-1",
    "role": "Profiler",
    "state": "coding",
    "tool": "Edit",
    "summary": "Optimizing query hotpath"
  }'`;
  }
}

const TEST_PRESETS = {
  'claude-edit': {
    agent_id: 'hook-claude-live',
    agent_name: 'Claude Code · live-hook',
    agent_kind: 'claude',
    state: 'coding',
    model: 'claude-sonnet-4-6',
    workspace: '/workspace/agents-view',
    git_branch: 'main',
    tool: 'Edit',
    summary: 'Editing scene_env.js outdoor skyline',
    file_path: '/workspace/agents-view/web/js/scene_env.js',
  },
  'subagent-pod': {
    agent_id: 'hook-sub-profiler',
    agent_name: 'Subagent · Profiler',
    agent_kind: 'claude',
    is_subagent: true,
    parent_id: 'demo-claude-1',
    parent_name: 'Claude Code · payments-api',
    role: 'Profiler',
    state: 'coding',
    model: 'claude-haiku-4-5',
    workspace: '/workspace/agents-view',
    git_branch: 'main',
    tool: 'Edit',
    summary: 'Profiling WebGL instanced skyline draw calls',
    file_path: '/workspace/agents-view/web/js/robots.js',
  },
  'codex-cmd': {
    agent_id: 'hook-codex-live',
    agent_name: 'Codex CLI · live-hook',
    agent_kind: 'codex',
    state: 'running_cmd',
    model: 'gpt-5-codex',
    workspace: '/workspace/agents-view',
    git_branch: 'main',
    tool: 'shell',
    summary: 'Running go test -count=1 ./...',
    exit_code: 0,
  },
  'agy-think': {
    agent_id: 'hook-agy-live',
    agent_name: 'Antigravity · live-hook',
    agent_kind: 'antigravity',
    state: 'thinking',
    model: 'gemini-2.5-pro',
    workspace: '/workspace/agents-view',
    git_branch: 'feat/campus-3d',
    type: 'thinking',
    summary: 'Architecting multi-room Pod Lab routing',
  },
  'aider-wait': {
    agent_id: 'hook-aider-live',
    agent_name: 'Aider · live-hook',
    agent_kind: 'aider',
    state: 'waiting',
    model: 'deepseek-r1',
    workspace: '/workspace/payments-api',
    git_branch: 'docs/api',
    type: 'status',
    summary: 'Waiting for commit approval',
  },
  'opencode-read': {
    agent_id: 'hook-opencode-live',
    agent_name: 'OpenCode · live-hook',
    agent_kind: 'opencode',
    state: 'reading',
    model: 'claude-3-7-sonnet',
    workspace: '/workspace/design-system',
    git_branch: 'main',
    tool: 'read_file',
    summary: 'Scanning design tokens',
    file_path: '/workspace/design-system/tokens/palette.json',
  },
  'custom-err': {
    agent_id: 'hook-custom-live',
    agent_name: 'Custom Bot · live-hook',
    agent_kind: 'custom',
    state: 'error',
    workspace: '/workspace/payments-api',
    type: 'error',
    tool: 'bash',
    summary: 'Build failed in handler_test.go (exit 1)',
    exit_code: 1,
  },
  'conflict-demo': [
    {
      agent_id: 'demo-claude-1',
      agent_name: 'Claude Code · payments-api',
      agent_kind: 'claude',
      state: 'coding',
      tool: 'Edit',
      type: 'file_edit',
      summary: 'Editing shared auth_middleware.go',
      file_path: '/workspace/payments-api/internal/auth_middleware.go',
    },
    {
      agent_id: 'demo-codex-1',
      agent_name: 'Codex CLI · billing-worker',
      agent_kind: 'codex',
      state: 'coding',
      tool: 'apply_patch',
      type: 'file_edit',
      summary: 'Patching shared auth_middleware.go',
      file_path: '/workspace/payments-api/internal/auth_middleware.go',
    },
  ],
};

function openHooksModal(opener) {
  if (!els.hooksModal) return;
  setMorePopoverOpen(false);
  state.modalOpener = opener || document.activeElement;
  populateHookSnippets();
  if (els.testEventResult) {
    els.testEventResult.textContent = '';
    els.testEventResult.classList.remove('error');
  }
  els.hooksModal.classList.remove('hidden');
  els.closeHooksModal?.focus();
}

function closeHooksModal() {
  if (!els.hooksModal) return;
  els.hooksModal.classList.add('hidden');
  if (state.modalOpener && state.modalOpener.offsetParent !== null && typeof state.modalOpener.focus === 'function') {
    state.modalOpener.focus();
  } else {
    els.hooksModalBtn?.focus();
  }
}

// --- Spawn Worktree-Isolated Parallel Agent Modal ---

function setInspectorTab(tabName) {
  const target = String(tabName || 'activity');
  document.querySelectorAll('.tab-btn').forEach((b) => {
    const act = b.dataset.tab === target;
    b.classList.toggle('active', act);
    b.setAttribute('aria-selected', act ? 'true' : 'false');
    b.tabIndex = act ? 0 : -1;
  });
  document.querySelectorAll('.tab-pane').forEach((p) => p.classList.remove('active'));
  document.getElementById(`tab-${target}`)?.classList.add('active');
  state.activeTab = target;
  if (target === 'log') {
    state.dirtyTabs.log = true;
    state._lastTranscriptFetchAt = 0;
    fetchManagedRuns(false);
  } else {
    stopRunOutputPolling();
  }
  renderInspector();
}

function getDefaultSpawnRepoPath() {
  const agents = state.snapshot?.agents || [];
  const activeWithWs = agents.find((a) => isActiveState(a.state) && (a.workspace || '').trim());
  if (activeWithWs) return activeWithWs.workspace.trim();
  const anyWithWs = agents.find((a) => (a.workspace || '').trim());
  return anyWithWs ? anyWithWs.workspace.trim() : '';
}

function openSpawnModal(opener = null) {
  if (state.readOnly) {
    showToast('Read-only mode — spawning agents is disabled', true);
    return;
  }
  if (!els.spawnModal) return;
  setMorePopoverOpen(false);
  if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
    els.shortcutsPopover.classList.add('hidden');
    els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
  }
  state.spawnModalOpener = opener || document.activeElement;
  state.spawnModalOpen = true;
  if (els.spawnRepo && !els.spawnRepo.value.trim()) {
    const fallbackRepo = getDefaultSpawnRepoPath();
    if (fallbackRepo) els.spawnRepo.value = fallbackRepo;
  }
  if (els.spawnResult) {
    els.spawnResult.textContent = '';
    els.spawnResult.classList.remove('error');
  }
  els.spawnModal.classList.remove('hidden');
  if (els.spawnRepo && !els.spawnRepo.value.trim()) {
    els.spawnRepo.focus();
  } else {
    els.spawnPrompt?.focus();
  }
}

function closeSpawnModal(restoreFocus = true) {
  if (!els.spawnModal) return;
  state.spawnModalOpen = false;
  els.spawnModal.classList.add('hidden');
  if (restoreFocus && state.spawnModalOpener && state.spawnModalOpener.offsetParent !== null && typeof state.spawnModalOpener.focus === 'function') {
    state.spawnModalOpener.focus();
  }
  state.spawnModalOpener = null;
}

async function submitSpawnAgent(e) {
  e?.preventDefault?.();
  if (state.readOnly) {
    showToast('Read-only mode — spawning agents is disabled', true);
    return;
  }
  if (state.spawnInFlight) return;
  const agentKind = String(els.spawnKind?.value || 'claude').trim();
  const repoPath = String(els.spawnRepo?.value || '').trim();
  const branchName = String(els.spawnBranch?.value || '').trim();
  const model = String(els.spawnModel?.value || '').trim();
  const prompt = String(els.spawnPrompt?.value || '').trim();
  const useWorktree = Boolean(els.spawnWorktree?.checked);
  const usePTY = Boolean(els.spawnUsePTY?.checked);

  if (!repoPath) {
    if (els.spawnResult) {
      els.spawnResult.classList.add('error');
      els.spawnResult.textContent = '✕ Repository path is required';
    }
    els.spawnRepo?.focus();
    return;
  }

  state.spawnInFlight = true;
  if (els.spawnSubmitBtn) {
    els.spawnSubmitBtn.disabled = true;
    els.spawnSubmitBtn.textContent = 'Launching…';
  }
  if (els.spawnResult) {
    els.spawnResult.classList.remove('error');
    els.spawnResult.textContent = 'Preparing isolated worktree & starting process…';
  }

  try {
    const res = await fetch('/api/spawn', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        agent_kind: agentKind,
        repo_path: repoPath,
        prompt,
        branch_name: branchName,
        model,
        use_worktree: useWorktree,
        use_pty: usePTY,
      }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }

    const run = data?.run || data || {};
    const targetAgentId = data?.agent_id || run?.agent_id || '';
    const launchedBranch = data?.branch || run?.branch || branchName;

    await Promise.all([fetchManagedRuns(true), state.replayMode ? Promise.resolve() : fetchInitialSnapshot()]);
    closeSpawnModal(false);
    if (els.spawnPrompt) els.spawnPrompt.value = '';
    if (els.spawnBranch) els.spawnBranch.value = '';

    if (targetAgentId) {
      if (state.viewMode === 'fleet') setViewMode('3d');
      const existsInSnap = (state.snapshot?.agents || []).some((a) => a.id === targetAgentId);
      if (existsInSnap) {
        selectAndFocus(targetAgentId, { openDrawer: true });
      } else {
        state.selectedAgentId = targetAgentId;
        office3D.setSelected(targetAgentId);
        if (!state.drawerOpen) setDrawerOpen(true);
      }
      setInspectorTab('log');
    }

    const kindLabel = KIND_THEME[agentKind]?.name || agentKind;
    showToast(`Spawned ${kindLabel}${launchedBranch ? ` on ⎇ ${launchedBranch}` : ''}`);
  } catch (err) {
    if (els.spawnResult) {
      els.spawnResult.classList.add('error');
      els.spawnResult.textContent = `✕ ${err.message}`;
    }
    showToast(`Spawn failed: ${err.message}`, true);
  } finally {
    state.spawnInFlight = false;
    if (els.spawnSubmitBtn) {
      els.spawnSubmitBtn.disabled = false;
      els.spawnSubmitBtn.textContent = 'Launch Agent';
    }
  }
}

// --- Swarm Playbooks Modal (Parallel Squads & Sequential DAG Pipelines · Key P) ---

function stopPlaybooksPolling() {
  if (state._playbooksPollTimer) {
    clearTimeout(state._playbooksPollTimer);
    state._playbooksPollTimer = null;
  }
}

function schedulePlaybooksPoll() {
  stopPlaybooksPolling();
  if (!state.playbooksModalOpen) return;
  state._playbooksPollTimer = setTimeout(async () => {
    state._playbooksPollTimer = null;
    if (!state.playbooksModalOpen) return;
    await fetchPlaybookRuns();
    schedulePlaybooksPoll();
  }, 2500);
}

function openPlaybooksModal(opener = null) {
  if (!els.playbooksModal) return;
  setMorePopoverOpen(false);
  if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
    els.shortcutsPopover.classList.add('hidden');
    els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
  }
  state.playbooksModalOpener = opener || document.activeElement;
  state.playbooksModalOpen = true;
  if (els.pbRepo && !els.pbRepo.value.trim()) {
    const fallbackRepo = getDefaultSpawnRepoPath();
    if (fallbackRepo) els.pbRepo.value = fallbackRepo;
  }
  if (els.pbLaunchStatus) {
    els.pbLaunchStatus.textContent = '';
    els.pbLaunchStatus.classList.remove('error');
  }
  els.playbooksModal.classList.remove('hidden');
  renderPlaybookTemplates();
  renderPlaybookRuns();
  Promise.all([fetchPlaybookTemplates(), fetchPlaybookRuns()]).then(() => {
    if (state.playbooksModalOpen) schedulePlaybooksPoll();
  });
  if (els.pbRepo && !els.pbRepo.value.trim()) {
    els.pbRepo.focus();
  } else {
    els.pbGoal?.focus();
  }
}

function closePlaybooksModal(restoreFocus = true) {
  if (!els.playbooksModal) return;
  state.playbooksModalOpen = false;
  stopPlaybooksPolling();
  els.playbooksModal.classList.add('hidden');
  if (restoreFocus && state.playbooksModalOpener && state.playbooksModalOpener.offsetParent !== null && typeof state.playbooksModalOpener.focus === 'function') {
    state.playbooksModalOpener.focus();
  }
  state.playbooksModalOpener = null;
}

async function fetchPlaybookTemplates() {
  try {
    const res = await fetch('/api/playbooks');
    if (!res.ok) return;
    const data = await res.json();
    const list = Array.isArray(data)
      ? data
      : (Array.isArray(data?.playbooks) ? data.playbooks : (Array.isArray(data?.templates) ? data.templates : []));
    state.playbookTemplates = list.filter(Boolean);
    renderPlaybookTemplates();
  } catch (_) {}
}

async function fetchPlaybookRuns() {
  try {
    const res = await fetch('/api/playbooks/runs');
    if (!res.ok) return;
    const data = await res.json();
    const list = Array.isArray(data)
      ? data
      : (Array.isArray(data?.runs) ? data.runs : (Array.isArray(data?.executions) ? data.executions : []));
    state.playbookRuns = list.filter(Boolean);
    renderPlaybookRuns();
  } catch (_) {}
}

function renderPlaybookTemplates() {
  if (!els.pbTemplatesList) return;
  const templates = state.playbookTemplates || [];
  if (!templates.length) {
    els.pbTemplatesList.innerHTML = `<div class="muted-empty" style="grid-column: 1 / -1;">Loading Swarm Playbook templates…</div>`;
    return;
  }

  els.pbTemplatesList.innerHTML = templates.map((t) => {
    const rawMode = String(t.mode || 'parallel').toLowerCase();
    const isPipeline = rawMode === 'pipeline' || rawMode === 'sequential' || rawMode === 'dag';
    const modeLabel = isPipeline ? 'PIPELINE' : 'PARALLEL';
    const modeKey = isPipeline ? 'pipeline' : 'parallel';
    const steps = Array.isArray(t.steps) ? t.steps : [];
    const sep = isPipeline ? '→' : '∥';
    const chainHtml = steps.length
      ? `<div class="pb-steps-chain">${steps.map((s, idx) => {
          const label = s?.name || s?.role || s?.id || `Step ${idx + 1}`;
          return `${idx > 0 ? `<span class="pb-chain-sep" aria-hidden="true">${sep}</span>` : ''}<span class="pb-chain-node">${esc(label)}</span>`;
        }).join('')}</div>`
      : '';
    return `
      <article class="pb-template-card">
        <div class="pb-tpl-head">
          <div class="pb-tpl-name">${esc(t.name || t.id)}</div>
          <span class="pb-mode-badge" data-mode="${esc(modeKey)}">${esc(modeLabel)}</span>
        </div>
        ${t.description ? `<div class="pb-tpl-desc">${esc(t.description)}</div>` : ''}
        ${chainHtml}
        <div class="pb-tpl-foot">
          <span class="pb-tpl-meta">${steps.length} agent step${steps.length === 1 ? '' : 's'}</span>
          <button type="button" class="btn btn-primary pb-launch-btn" data-launch-playbook="${esc(t.id)}"${state._playbookLaunchInFlight ? ' disabled' : ''}>Launch</button>
        </div>
      </article>
    `;
  }).join('');
}

function renderPlaybookRuns() {
  if (!els.pbRunsList) return;
  const runs = state.playbookRuns || [];
  if (!runs.length) {
    els.pbRunsList.innerHTML = `<div class="muted-empty">No playbook executions yet. Enter a repository + goal above and launch any squad or DAG pipeline.</div>`;
    return;
  }

  els.pbRunsList.innerHTML = runs.slice(0, 20).map((ex) => {
    const rawStatus = String(ex.status || 'running').toLowerCase();
    const isRunning = rawStatus === 'running' || rawStatus === 'pending';
    const rawMode = String(ex.mode || 'parallel').toLowerCase();
    const modeKey = (rawMode === 'pipeline' || rawMode === 'sequential' || rawMode === 'dag') ? 'pipeline' : 'parallel';
    const modeLabel = modeKey === 'pipeline' ? 'PIPELINE' : 'PARALLEL';
    const title = ex.playbook_name || ex.name || ex.playbook_id || ex.id;
    const steps = Array.isArray(ex.steps) ? ex.steps : [];
    const cancelling = state._playbookCancelInFlight.has(ex.id);
    const stepsHtml = steps.map((s, idx) => {
      const sst = String(s?.status || 'pending').toLowerCase();
      const label = s?.name || s?.role || s?.id || `Step ${idx + 1}`;
      const aid = s?.agent_id || '';
      if (aid) {
        return `<button type="button" class="pb-step-pill is-clickable" data-select-agent="${esc(aid)}" data-step-status="${esc(sst)}" title="Inspect ${esc(label)} (${esc(sst)})"><span class="pb-step-dot" aria-hidden="true"></span><span>${esc(label)}</span><span>· ${esc(sst)}</span></button>`;
      }
      return `<span class="pb-step-pill" data-step-status="${esc(sst)}" title="${esc(s?.error || sst)}"><span class="pb-step-dot" aria-hidden="true"></span><span>${esc(label)}</span><span>· ${esc(sst)}</span></span>`;
    }).join('');

    const cancelBtn = isRunning
      ? `<button type="button" class="pty-action-btn danger pb-cancel-btn" data-cancel-playbook="${esc(ex.id)}"${cancelling ? ' disabled' : ''}>Cancel</button>`
      : '';

    return `
      <article class="pb-run-card">
        <div class="pb-run-head">
          <div class="pb-run-title-wrap">
            <span class="pb-run-title" title="${esc(title)}">${esc(title)}</span>
            <span class="pb-mode-badge" data-mode="${esc(modeKey)}">${esc(modeLabel)}</span>
            <span class="pty-status-pill" data-status="${esc(rawStatus)}">${esc(rawStatus)}</span>
          </div>
          <div class="pb-run-right">
            ${ex.started_at ? `<span class="pb-run-meta">${esc(timeAgo(ex.started_at))}</span>` : ''}
            ${cancelBtn}
          </div>
        </div>
        ${ex.goal ? `<div class="pb-run-goal" title="${esc(ex.goal)}">${esc(ex.goal)}</div>` : ''}
        ${stepsHtml ? `<div class="pb-run-steps">${stepsHtml}</div>` : ''}
      </article>
    `;
  }).join('');
}

async function launchPlaybook(templateId) {
  if (state.readOnly) {
    showToast('Read-only mode — launching playbooks is disabled', true);
    return;
  }
  if (!templateId || state._playbookLaunchInFlight) return;
  const repoPath = String(els.pbRepo?.value || '').trim();
  const goal = String(els.pbGoal?.value || '').trim();
  const agentOverride = String(els.pbAgentOverride?.value || '').trim();

  if (!repoPath) {
    if (els.pbLaunchStatus) {
      els.pbLaunchStatus.classList.add('error');
      els.pbLaunchStatus.textContent = '✕ Repository path is required to launch a playbook';
    }
    els.pbRepo?.focus();
    return;
  }

  state._playbookLaunchInFlight = true;
  renderPlaybookTemplates();
  if (els.pbLaunchStatus) {
    els.pbLaunchStatus.classList.remove('error');
    els.pbLaunchStatus.textContent = 'Launching Swarm Playbook agents…';
  }

  try {
    const res = await fetch('/api/playbooks/launch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        playbook_id: templateId,
        template_id: templateId,
        repo_path: repoPath,
        goal,
        prompt: goal,
        agent_kind: agentOverride,
        agent_override: agentOverride,
      }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    if (els.pbLaunchStatus) {
      els.pbLaunchStatus.classList.remove('error');
      els.pbLaunchStatus.textContent = `✓ Launched playbook "${data?.playbook_name || data?.name || templateId}"`;
    }
    showToast(`Launched Swarm Playbook: ${data?.playbook_name || data?.name || templateId}`);
    await Promise.all([
      fetchPlaybookRuns(),
      fetchManagedRuns(true),
      state.replayMode ? Promise.resolve() : fetchInitialSnapshot(),
    ]);
  } catch (err) {
    if (els.pbLaunchStatus) {
      els.pbLaunchStatus.classList.add('error');
      els.pbLaunchStatus.textContent = `✕ ${err.message}`;
    }
    showToast(`Playbook launch failed: ${err.message}`, true);
  } finally {
    state._playbookLaunchInFlight = false;
    renderPlaybookTemplates();
  }
}

async function cancelPlaybookRun(runId) {
  if (state.readOnly) {
    showToast('Read-only mode — cancelling playbooks is disabled', true);
    return;
  }
  if (!runId || state._playbookCancelInFlight.has(runId)) return;
  state._playbookCancelInFlight.add(runId);
  renderPlaybookRuns();
  try {
    const res = await fetch(`/api/playbooks/runs/${encodeURIComponent(runId)}/cancel`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({}),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    showToast(data?.message || 'Cancelled playbook execution');
    await Promise.all([
      fetchPlaybookRuns(),
      fetchManagedRuns(true),
      state.replayMode ? Promise.resolve() : fetchInitialSnapshot(),
    ]);
  } catch (err) {
    showToast(`Cancel playbook failed: ${err.message}`, true);
  } finally {
    state._playbookCancelInFlight.delete(runId);
    renderPlaybookRuns();
  }
}

// --- Mission Control: Terminal Focus, Safe Stop & Interactive Nudge ---

function clearStopConfirm() {
  if (state.stopConfirmTimer) {
    clearTimeout(state.stopConfirmTimer);
    state.stopConfirmTimer = null;
  }
  state.stopConfirmAgentId = null;
  const stopBtn = document.getElementById('hdrStopBtn');
  if (stopBtn) {
    stopBtn.classList.remove('confirming');
    stopBtn.textContent = 'Stop';
  }
}

async function focusAgentTerminal(agentId) {
  if (!agentId) return;
  const btn = document.getElementById('hdrFocusTermBtn');
  if (btn) btn.disabled = true;
  try {
    const res = await fetch(`/api/agents/${encodeURIComponent(agentId)}/focus`, { method: 'POST' });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    showToast(data?.message || 'Focused agent terminal');
  } catch (err) {
    showToast(`Terminal focus failed: ${err.message}`, true);
  } finally {
    if (btn) btn.disabled = false;
  }
}

async function stopAgentProcess(agentId) {
  if (!agentId) return;
  const btn = document.getElementById('hdrStopBtn');
  if (btn) btn.disabled = true;
  try {
    const res = await fetch(`/api/agents/${encodeURIComponent(agentId)}/stop`, { method: 'POST' });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    showToast(data?.message || 'Sent graceful SIGTERM');
    if (!state.replayMode) await fetchInitialSnapshot();
  } catch (err) {
    showToast(`Stop failed: ${err.message}`, true);
  } finally {
    if (btn) btn.disabled = false;
  }
}

function handleStopAgentClick(agentId) {
  if (!agentId) return;
  if (state.stopConfirmAgentId === agentId) {
    clearStopConfirm();
    stopAgentProcess(agentId);
    return;
  }
  clearStopConfirm();
  state.stopConfirmAgentId = agentId;
  const stopBtn = document.getElementById('hdrStopBtn');
  if (stopBtn) {
    stopBtn.classList.add('confirming');
    stopBtn.textContent = 'Confirm?';
  }
  state.stopConfirmTimer = setTimeout(() => {
    clearStopConfirm();
  }, 4000);
}

async function nudgeAgent(agentId, text) {
  const clean = String(text ?? '').trim();
  if (!agentId) return;
  if (!clean) {
    const input = document.getElementById('hdrNudgeInput');
    input?.focus();
    showToast('Enter a reply to send', true);
    return;
  }
  const sendBtn = document.getElementById('hdrNudgeSendBtn');
  if (sendBtn) sendBtn.disabled = true;
  try {
    const res = await fetch(`/api/agents/${encodeURIComponent(agentId)}/nudge`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text: clean }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const input = document.getElementById('hdrNudgeInput');
    if (input) input.value = '';
    showToast(data?.message || `Sent "${clean}" to agent`);
    if (!state.replayMode) await fetchInitialSnapshot();
  } catch (err) {
    showToast(`Nudge failed: ${err.message}`, true);
  } finally {
    if (sendBtn) sendBtn.disabled = false;
  }
}

// --- Mission Control: Interactive Pending Approvals (Claude Code PermissionRequest) ---

function getPendingApprovals(snap) {
  const list = snap?.pending_approvals;
  return Array.isArray(list) ? list.filter((item) => item && item.id) : [];
}

function getAgentPendingApprovals(snap, agent) {
  if (!agent) return [];
  const pending = getPendingApprovals(snap);
  return pending.filter((p) => {
    if (p.agent_id && p.agent_id === agent.id) return true;
    if (agent.session_id && p.session_id && p.session_id === agent.session_id) return true;
    return false;
  });
}

function resolveApprovalAgentName(item, snap) {
  if (item?.agent_name) return item.agent_name.split('·')[0].trim();
  if (item?.agent_id) {
    const found = (snap?.agents || []).find((a) => a.id === item.agent_id);
    if (found?.name) return found.name.split('·')[0].trim();
    return item.agent_id;
  }
  return 'Agent';
}

function formatApprovalSummary(item) {
  if (!item) return 'Permission requested';
  const tool = String(item.tool || item.tool_name || '').trim();
  const detail = String(item.summary || item.command || item.description || item.file_path || '').trim();
  if (tool && detail && !detail.toLowerCase().startsWith(tool.toLowerCase())) {
    return `${tool} · ${detail}`;
  }
  return detail || tool || 'Permission requested';
}

function renderPendingApprovals(snap) {
  if (!els.approvalBanner) return;
  const pending = state.replayMode ? [] : getPendingApprovals(snap);
  if (pending.length === 0) {
    els.approvalBanner.classList.add('hidden');
    delete els.approvalBanner.dataset.approvalId;
    delete els.approvalBanner.dataset.agentId;
    return;
  }

  const top = pending[0];
  const agentName = resolveApprovalAgentName(top, snap);
  const summaryText = formatApprovalSummary(top);
  const busy = state.approvalInFlight.has(top.id);

  els.approvalBanner.dataset.approvalId = top.id;
  els.approvalBanner.dataset.agentId = top.agent_id || '';
  if (els.approvalAgentName) els.approvalAgentName.textContent = agentName;
  if (els.approvalSummary) {
    els.approvalSummary.textContent = summaryText;
    els.approvalSummary.title = summaryText;
  }
  if (els.approvalMoreCount) {
    const extra = pending.length - 1;
    els.approvalMoreCount.classList.toggle('hidden', extra <= 0);
    if (extra > 0) els.approvalMoreCount.textContent = `+${extra} more`;
  }
  if (els.approvalAllowBtn) {
    els.approvalAllowBtn.dataset.approvalId = top.id;
    els.approvalAllowBtn.disabled = busy;
  }
  if (els.approvalDenyBtn) {
    els.approvalDenyBtn.dataset.approvalId = top.id;
    els.approvalDenyBtn.disabled = busy;
  }
  els.approvalBanner.classList.remove('hidden');
}

function checkPendingApprovals(snap, seedOnly = false) {
  const pending = getPendingApprovals(snap);
  const canNotify = !seedOnly && state.osNotifyEnabled &&
    typeof window !== 'undefined' && 'Notification' in window &&
    Notification.permission === 'granted';

  let playedChime = false;
  for (const item of pending) {
    if (state.seenApprovalIds.has(item.id)) continue;
    state.seenApprovalIds.add(item.id);
    if (!seedOnly) {
      if (!playedChime) {
        sound.playWaiting();
        playedChime = true;
      }
      if (canNotify) {
        try {
          const agentName = resolveApprovalAgentName(item, snap);
          const summaryText = formatApprovalSummary(item);
          const note = new Notification('Agents View · Approval Needed', {
            body: `${agentName} — ${summaryText}`,
            tag: `approval:${item.id}`,
          });
          note.onclick = () => {
            window.focus?.();
            if (item.agent_id) selectAndFocus(item.agent_id);
          };
        } catch (_) {}
      }
    }
  }
  if (state.seenApprovalIds.size > 300) {
    state.seenApprovalIds = new Set(pending.map((p) => p.id));
  }
}

async function decideApproval(approvalId, decision) {
  const id = String(approvalId || '').trim();
  const choice = decision === 'deny' ? 'deny' : 'allow';
  if (!id || state.approvalInFlight.has(id)) return;

  state.approvalInFlight.add(id);
  renderPendingApprovals(state.snapshot);
  renderInspector();

  try {
    const res = await fetch(`/api/approvals/${encodeURIComponent(id)}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ decision: choice }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    showToast(data?.message || (choice === 'allow' ? 'Approved tool request' : 'Denied tool request'));
    if (!state.replayMode) await fetchInitialSnapshot();
  } catch (err) {
    showToast(`Approval failed: ${err.message}`, true);
  } finally {
    state.approvalInFlight.delete(id);
    renderPendingApprovals(state.snapshot);
    renderInspector();
  }
}

// --- Mission Control: 1-Click Open in Editor & Live Git Diff Modal ---

async function openFileInEditor(agentId, filePath, btnEl = null) {
  const cleanFile = String(filePath || '').trim();
  if (!cleanFile) return;
  if (btnEl) btnEl.disabled = true;
  try {
    const agent = agentId ? (state.snapshot?.agents || []).find((a) => a.id === agentId) : null;
    const res = await fetch('/api/open-file', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        agent_id: agentId || '',
        workspace: agent?.workspace || '',
        file: cleanFile,
        file_path: cleanFile,
      }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    const base = cleanFile.split('/').pop() || cleanFile;
    showToast(data?.message || `Opened ${base} in editor`);
  } catch (err) {
    showToast(`Open in editor failed: ${err.message}`, true);
  } finally {
    if (btnEl) btnEl.disabled = false;
  }
}

function renderDiffLines(diffText) {
  const lines = String(diffText || '').replace(/\r\n/g, '\n').split('\n');
  let added = 0;
  let removed = 0;
  const html = lines.map((line) => {
    let cls = 'diff-ctx';
    if (line.startsWith('@@')) {
      cls = 'diff-hunk';
    } else if (line.startsWith('+++') || line.startsWith('---') || line.startsWith('diff --git') || line.startsWith('index ')) {
      cls = 'diff-ctx diff-meta';
    } else if (line.startsWith('+')) {
      cls = 'diff-add';
      added++;
    } else if (line.startsWith('-')) {
      cls = 'diff-del';
      removed++;
    }
    return `<div class="diff-line ${cls}">${esc(line || ' ')}</div>`;
  }).join('');
  return { html, added, removed };
}

async function openFileDiff(agentId, filePath) {
  if (!filePath) return;
  if (!els.diffModal) {
    showToast('Diff viewer unavailable', true);
    return;
  }
  setMorePopoverOpen(false);
  state.diffModalOpener = document.activeElement;
  state.diffModalOpen = true;
  state.diffCurrentFile = filePath;
  state.diffCurrentAgentId = agentId || state.selectedAgentId || '';
  if (els.diffOpenEditorBtn) els.diffOpenEditorBtn.disabled = false;

  const base = filePath.split('/').pop() || filePath;
  if (els.diffModalTitle) els.diffModalTitle.textContent = base;
  if (els.diffModalMeta) els.diffModalMeta.textContent = `${filePath} · Loading diff…`;
  if (els.diffCodeView) {
    els.diffCodeView.innerHTML = `<div class="diff-empty">Loading live git diff…</div>`;
  }
  els.diffModal.classList.remove('hidden');
  els.closeDiffModal?.focus();

  const reqToken = Symbol('diffReq');
  state._diffReqToken = reqToken;

  try {
    const params = new URLSearchParams();
    if (agentId) params.set('agent_id', agentId);
    params.set('file', filePath);
    const res = await fetch(`/api/diff?${params.toString()}`);
    if (state._diffReqToken !== reqToken || !state.diffModalOpen) return;

    let data = {};
    try { data = await res.json(); } catch (_) {}

    if (!res.ok) {
      const errMsg = data?.error || data?.message || `HTTP ${res.status}`;
      if (els.diffModalMeta) els.diffModalMeta.textContent = `${filePath} · unavailable`;
      if (els.diffCodeView) {
        els.diffCodeView.innerHTML = `<div class="diff-empty">${esc(errMsg)}</div>`;
      }
      return;
    }

    const status = String(data.status || '').toLowerCase();
    const relPath = data.rel_path || data.file_path || data.file || filePath;
    const branch = data.branch || data.git_branch || '';
    const diffText = data.diff ?? data.patch ?? '';

    if (status === 'unavailable' || status === 'error') {
      const metaParts = [relPath, branch ? `⎇ ${branch}` : '', status].filter(Boolean);
      if (els.diffModalMeta) els.diffModalMeta.textContent = metaParts.join(' · ');
      const msg = data.message || data.reason || data.error || 'Git diff is unavailable for this workspace or file.';
      if (els.diffCodeView) {
        els.diffCodeView.innerHTML = `<div class="diff-empty">${esc(msg)}</div>`;
      }
      return;
    }

    if (status === 'clean' || !String(diffText).trim()) {
      const metaParts = [relPath, branch ? `⎇ ${branch}` : '', status || 'clean'].filter(Boolean);
      if (els.diffModalMeta) els.diffModalMeta.textContent = metaParts.join(' · ');
      const msg = data.message || 'Working tree is clean — no uncommitted changes for this file.';
      if (els.diffCodeView) {
        els.diffCodeView.innerHTML = `<div class="diff-empty">${esc(msg)}</div>`;
      }
      return;
    }

    const parsed = renderDiffLines(diffText);
    const rawAdded = data.added ?? data.additions;
    const rawRemoved = data.removed ?? data.deletions;
    const added = rawAdded !== undefined && rawAdded !== null && Number.isFinite(Number(rawAdded)) ? Number(rawAdded) : parsed.added;
    const removed = rawRemoved !== undefined && rawRemoved !== null && Number.isFinite(Number(rawRemoved)) ? Number(rawRemoved) : parsed.removed;

    const metaParts = [relPath];
    if (branch) metaParts.push(`⎇ ${branch}`);
    metaParts.push(`+${added} / -${removed}`);
    if (els.diffModalMeta) els.diffModalMeta.textContent = metaParts.join(' · ');
    if (els.diffCodeView) els.diffCodeView.innerHTML = parsed.html;
  } catch (err) {
    if (state._diffReqToken !== reqToken || !state.diffModalOpen) return;
    if (els.diffModalMeta) els.diffModalMeta.textContent = `${filePath} · error`;
    if (els.diffCodeView) {
      els.diffCodeView.innerHTML = `<div class="diff-empty">Failed to load diff: ${esc(err.message)}</div>`;
    }
  }
}

function closeDiffModal() {
  if (!els.diffModal) return;
  state.diffModalOpen = false;
  state.diffCurrentFile = null;
  state.diffCurrentAgentId = null;
  state._diffReqToken = null;
  els.diffModal.classList.add('hidden');
  if (state.diffModalOpener && state.diffModalOpener.offsetParent !== null && typeof state.diffModalOpener.focus === 'function') {
    state.diffModalOpener.focus();
  }
  state.diffModalOpener = null;
}

// --- Mission Control: Session Replay Timelapse Scrubber ---

function stopReplayTimer() {
  if (state.replayTimer) {
    clearTimeout(state.replayTimer);
    state.replayTimer = null;
  }
}

function syncReplayControlsUI() {
  els.replayToggleBtn?.classList.toggle('active', state.replayMode);
  els.replayToggleBtn?.setAttribute('aria-pressed', state.replayMode ? 'true' : 'false');
  if (els.replayPlayBtn) {
    els.replayPlayBtn.classList.toggle('playing', state.replayPlaying);
    els.replayPlayBtn.classList.toggle('active', state.replayPlaying);
    els.replayPlayBtn.setAttribute('aria-pressed', state.replayPlaying ? 'true' : 'false');
    els.replayPlayBtn.textContent = state.replayPlaying ? '⏸' : '▶';
    els.replayPlayBtn.title = state.replayPlaying ? 'Pause timelapse' : 'Play timelapse';
    els.replayPlayBtn.setAttribute('aria-label', state.replayPlaying ? 'Pause timelapse' : 'Play timelapse');
  }
  if (els.replaySpeedBtn) {
    els.replaySpeedBtn.textContent = `${state.replaySpeed}×`;
    els.replaySpeedBtn.title = `Playback speed: ${state.replaySpeed}× (click to cycle)`;
  }
}

function renderReplaySnapshot(snap, idx) {
  if (!snap || !state.replayMode) return;
  state.snapshot = snap;
  const agents = snap.agents || [];
  if (state.selectedAgentId && !agents.some((a) => a.id === state.selectedAgentId)) {
    state.selectedAgentId = null;
    office3D.setSelected(null);
  }
  if (state.focusedSquadId && !agents.some((a) => a.id === state.focusedSquadId)) {
    setFocusedSquad(null);
  }

  const frameMeta = state.replayFrames[idx] || {};
  const ts = snap.timestamp || frameMeta.timestamp || frameMeta.ts || '';
  if (els.replayTimestamp) {
    els.replayTimestamp.textContent = formatClockSeconds(ts) || '—';
  }
  if (els.replayMeta) {
    els.replayMeta.textContent = `${idx + 1} / ${state.replayFrames.length}`;
  }

  markAllTabsDirty();
  renderHeaderKPIs();
  renderStage();
  scheduleFleetRender(snap, true);
  office3D.setConflicts(snap.conflicts || []);
  office3D.updateWallBoard(snap);
  renderLiveTicker(snap);
  renderPendingApprovals(snap);
  renderOverflowBadge();
  syncCameraModesUI();
  renderInspector();
  if (state.opsModalOpen) renderOpsModal(snap);
}

async function loadReplayFrame(index) {
  if (!state.replayMode || state.replayFrames.length === 0) return;
  const total = state.replayFrames.length;
  const idx = Math.max(0, Math.min(total - 1, Math.round(Number(index) || 0)));
  state.replayIndex = idx;
  if (els.replaySlider) els.replaySlider.value = String(idx);
  if (els.replayMeta) els.replayMeta.textContent = `${idx + 1} / ${total}`;

  const frameMeta = state.replayFrames[idx] || {};
  const prelimTs = frameMeta.timestamp || frameMeta.ts || '';
  if (els.replayTimestamp && prelimTs) {
    els.replayTimestamp.textContent = formatClockSeconds(prelimTs) || '—';
  }

  const cached = state.replaySnapshotCache.get(idx);
  if (cached) {
    renderReplaySnapshot(cached, idx);
    return;
  }

  const reqToken = Symbol('replayReq');
  state._replayReqToken = reqToken;

  try {
    const res = await fetch(`/api/history/${idx}`);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const raw = await res.json();
    if (state._replayReqToken !== reqToken || !state.replayMode) return;
    const snap = raw?.snapshot || raw;
    if (snap && typeof snap === 'object') {
      if (state.replaySnapshotCache.size >= 120) {
        const oldestKey = state.replaySnapshotCache.keys().next().value;
        if (oldestKey !== undefined) state.replaySnapshotCache.delete(oldestKey);
      }
      state.replaySnapshotCache.set(idx, snap);
      renderReplaySnapshot(snap, idx);
    }
  } catch (err) {
    if (state._replayReqToken !== reqToken || !state.replayMode) return;
    showToast(`Failed to load replay frame: ${err.message}`, true);
    if (state.replayPlaying) {
      stopReplayTimer();
      state.replayPlaying = false;
      syncReplayControlsUI();
    }
  }
}

function scheduleReplayTick() {
  stopReplayTimer();
  if (!state.replayMode || !state.replayPlaying) return;
  const delay = Math.max(180, Math.round(900 / Math.max(1, state.replaySpeed)));
  state.replayTimer = setTimeout(async () => {
    state.replayTimer = null;
    if (!state.replayMode || !state.replayPlaying) return;
    const nextIdx = state.replayIndex + 1;
    if (nextIdx >= state.replayFrames.length) {
      state.replayPlaying = false;
      syncReplayControlsUI();
      return;
    }
    await loadReplayFrame(nextIdx);
    if (state.replayMode && state.replayPlaying) {
      scheduleReplayTick();
    }
  }, delay);
}

function toggleReplayPlay() {
  if (!state.replayMode || state.replayFrames.length <= 1) return;
  if (state.replayPlaying) {
    stopReplayTimer();
    state.replayPlaying = false;
    syncReplayControlsUI();
    return;
  }
  if (state.replayIndex >= state.replayFrames.length - 1) {
    state.replayIndex = 0;
    loadReplayFrame(0);
  }
  state.replayPlaying = true;
  syncReplayControlsUI();
  scheduleReplayTick();
}

function cycleReplaySpeed() {
  const speeds = [1, 2, 4];
  const curIdx = speeds.indexOf(state.replaySpeed);
  state.replaySpeed = speeds[(curIdx + 1) % speeds.length];
  syncReplayControlsUI();
  if (state.replayPlaying) scheduleReplayTick();
}

async function enterReplayMode(startAtFirst = false) {
  setMorePopoverOpen(false);
  try {
    const res = await fetch('/api/history');
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    const frames = Array.isArray(data) ? data : (data?.frames || data?.history || data?.items || []);
    if (!frames.length) {
      showToast('No replay history recorded yet — wait a few seconds for snapshots');
      return;
    }
    stopReplayTimer();
    state.replayMode = true;
    state.replayPlaying = false;
    state.replayFrames = frames;
    state.replaySnapshotCache.clear();
    const startIdx = startAtFirst ? 0 : Math.max(0, frames.length - 1);
    state.replayIndex = startIdx;

    if (els.replaySlider) {
      els.replaySlider.min = '0';
      els.replaySlider.max = String(Math.max(0, frames.length - 1));
      els.replaySlider.value = String(startIdx);
    }
    els.replayBar?.classList.remove('hidden');
    updateConnectionUI();
    syncReplayControlsUI();
    await loadReplayFrame(startIdx);
  } catch (err) {
    showToast(`Replay unavailable: ${err.message}`, true);
  }
}

function exitReplayMode() {
  if (!state.replayMode) return;
  stopReplayTimer();
  state.replayPlaying = false;
  state.replayMode = false;
  state._replayReqToken = null;
  els.replayBar?.classList.add('hidden');
  updateConnectionUI();
  syncReplayControlsUI();
  state.lastSnapTs = null;
  if (state.liveSnapshot) {
    applySnapshot(state.liveSnapshot);
  } else {
    fetchInitialSnapshot();
  }
}

function toggleReplayMode() {
  if (state.replayMode) exitReplayMode();
  else enterReplayMode(false);
}

// --- Mission Control: Alerts, Guardrails, Cost Analytics & OTLP/Relay Modal ---

function checkCriticalAlerts(snap, seedOnly = false) {
  const alerts = snap?.alerts || [];
  const canNotify = !seedOnly && state.osNotifyEnabled &&
    typeof window !== 'undefined' && 'Notification' in window &&
    Notification.permission === 'granted';
  const alertKeyOf = (al) => al?.id || `${al?.kind || al?.type || 'alert'}:${al?.agent_id || 'fleet'}:${al?.title || al?.message || ''}`;

  for (const al of alerts) {
    if (!al) continue;
    const aid = alertKeyOf(al);
    if (state.seenAlertIds.has(aid)) continue;
    state.seenAlertIds.add(aid);
    if (canNotify && al.severity === 'critical') {
      try {
        const title = `Agents View · ${al.title || formatAlertKind(al.kind || al.type)}`;
        const body = [al.agent_name || al.agent_id, al.message || al.summary].filter(Boolean).join(' — ');
        const note = new Notification(title, { body: body || 'Critical fleet alert detected', tag: aid });
        note.onclick = () => {
          window.focus?.();
          if (al.agent_id) selectAndFocus(al.agent_id);
          else openOpsModal('alerts');
        };
      } catch (_) {}
    }
  }
  if (state.seenAlertIds.size > 300) {
    state.seenAlertIds = new Set(alerts.filter(Boolean).map(alertKeyOf));
  }
}

function syncOsNotifyUI() {
  const supported = typeof window !== 'undefined' && 'Notification' in window;
  const granted = supported && Notification.permission === 'granted';
  const active = state.osNotifyEnabled && granted;
  els.grNotifyBtn?.classList.toggle('active', active);
  els.grNotifyBtn?.setAttribute('aria-pressed', active ? 'true' : 'false');
  if (els.grNotifyLabel) {
    if (!supported) els.grNotifyLabel.textContent = 'OS Alerts: Unsupported';
    else if (Notification.permission === 'denied') els.grNotifyLabel.textContent = 'OS Alerts: Blocked';
    else els.grNotifyLabel.textContent = active ? 'OS Alerts: On' : 'OS Alerts: Off';
  }
}

async function toggleOsNotifications() {
  if (typeof window === 'undefined' || !('Notification' in window)) {
    showToast('Desktop notifications are not supported in this browser', true);
    return;
  }
  if (!state.osNotifyEnabled) {
    let perm = Notification.permission;
    if (perm === 'default') {
      try {
        perm = await Notification.requestPermission();
      } catch (_) {
        perm = 'denied';
      }
    }
    if (perm !== 'granted') {
      state.osNotifyEnabled = false;
      try { localStorage.setItem('agents-view.osNotify', 'false'); } catch (_) {}
      syncOsNotifyUI();
      showToast('Notification permission denied', true);
      return;
    }
    state.osNotifyEnabled = true;
  } else {
    state.osNotifyEnabled = false;
  }
  try { localStorage.setItem('agents-view.osNotify', String(state.osNotifyEnabled)); } catch (_) {}
  syncOsNotifyUI();
  showToast(state.osNotifyEnabled ? 'Desktop critical alerts enabled' : 'Desktop critical alerts muted');
}

function populateOpsSnippets() {
  const origin = window.location.origin;
  if (els.installHooksSnippet) {
    els.installHooksSnippet.textContent = `# Install live hooks automatically for Claude Code & Codex\nagents-view install-hooks --url ${origin}\n\n# Enable interactive Approve / Deny hooks for Claude Code PermissionRequest\nagents-view install-hooks --approvals --url ${origin}\n\n# Preview changes first without writing files\nagents-view install-hooks --dry-run --url ${origin}`;
  }
  if (els.otlpSnippet) {
    els.otlpSnippet.textContent = `# Stream OpenTelemetry traces & metrics into Agents View\nexport OTEL_EXPORTER_OTLP_ENDPOINT="${origin}"\nexport OTEL_EXPORTER_OTLP_TRACES_ENDPOINT="${origin}/v1/traces"\nexport OTEL_EXPORTER_OTLP_METRICS_ENDPOINT="${origin}/v1/metrics"\nexport OTEL_EXPORTER_OTLP_PROTOCOL="http/json"`;
  }
  if (els.relaySnippet) {
    els.relaySnippet.textContent = `# Relay remote devbox / SSH / CI agents to this Agents View host\nagents-view relay --to ${origin} --node "$(hostname)"\n\n# Or push a remote snapshot batch directly\ncurl -X POST ${origin}/api/relay \\\n  -H "Content-Type: application/json" \\\n  -d '{"node":"devbox-1","agents":[]}'`;
  }
}

async function fetchGuardrails() {
  try {
    const res = await fetch('/api/guardrails');
    if (!res.ok) return;
    const data = await res.json();
    const cfg = data?.guardrails || data || {};
    if (els.grFleetBudget && cfg.fleet_budget_usd !== undefined) els.grFleetBudget.value = String(cfg.fleet_budget_usd);
    if (els.grAgentBudget && cfg.agent_budget_usd !== undefined) els.grAgentBudget.value = String(cfg.agent_budget_usd);
    if (els.grContextWarn && cfg.context_warn_pct !== undefined) els.grContextWarn.value = String(cfg.context_warn_pct);
    if (els.grLoopThresh && cfg.loop_threshold !== undefined) els.grLoopThresh.value = String(cfg.loop_threshold);
    const autoLoop = cfg.auto_stop_on_loop ?? cfg.auto_stop_loop;
    const autoBudget = cfg.auto_stop_on_budget ?? cfg.auto_stop_budget;
    if (els.grAutoStopLoop && autoLoop !== undefined) els.grAutoStopLoop.checked = Boolean(autoLoop);
    if (els.grAutoStopBudget && autoBudget !== undefined) els.grAutoStopBudget.checked = Boolean(autoBudget);
  } catch (_) {}
}

async function saveGuardrails() {
  if (state.readOnly) {
    showToast('Read-only mode — guardrails cannot be modified', true);
    return;
  }
  if (!els.grSaveBtn) return;
  const autoLoop = Boolean(els.grAutoStopLoop?.checked);
  const autoBudget = Boolean(els.grAutoStopBudget?.checked);
  const payload = {
    fleet_budget_usd: Math.max(0, Number(els.grFleetBudget?.value) || 0),
    agent_budget_usd: Math.max(0, Number(els.grAgentBudget?.value) || 0),
    context_warn_pct: Math.max(0, Math.min(100, Number(els.grContextWarn?.value) || 0)),
    loop_threshold: Math.max(0, Math.round(Number(els.grLoopThresh?.value) || 0)),
    auto_stop_on_loop: autoLoop,
    auto_stop_on_budget: autoBudget,
    auto_stop_loop: autoLoop,
    auto_stop_budget: autoBudget,
  };
  els.grSaveBtn.disabled = true;
  try {
    const res = await fetch('/api/guardrails', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    if (els.grStatus) {
      els.grStatus.classList.remove('error');
      els.grStatus.textContent = '✓ Guardrails saved';
    }
    showToast('Guardrails saved');
    if (!state.replayMode) await fetchInitialSnapshot();
  } catch (err) {
    if (els.grStatus) {
      els.grStatus.classList.add('error');
      els.grStatus.textContent = `✕ Save failed: ${err.message}`;
    }
    showToast(`Guardrails save failed: ${err.message}`, true);
  } finally {
    els.grSaveBtn.disabled = false;
  }
}

function getOpsTabKey(btn) {
  return btn?.dataset?.otab || btn?.dataset?.opstab || btn?.dataset?.opsTab || btn?.dataset?.tab || '';
}

function setOpsTab(requestedTab) {
  if (!els.opsModal) return;
  const tabs = Array.from(els.opsModal.querySelectorAll('.ops-tab'));
  if (!tabs.length) return;

  const target = String(requestedTab || 'alerts').toLowerCase();
  const aliasGroups = [
    ['otlp', 'ingest', 'relay', 'connect', 'integrations', 'setup', 'hooks', 'telemetry'],
    ['alerts', 'guardrails'],
    ['analytics', 'costs', 'spend'],
    ['automation', 'rules', 'webhooks', 'ifttt'],
  ];
  let match = tabs.find((b) => getOpsTabKey(b).toLowerCase() === target);
  if (!match) {
    const group = aliasGroups.find((g) => g.includes(target));
    if (group) {
      match = tabs.find((b) => group.includes(getOpsTabKey(b).toLowerCase()));
    }
  }
  if (!match) match = tabs[0];

  const activeKey = getOpsTabKey(match);
  state.opsActiveTab = activeKey;

  tabs.forEach((b) => {
    const isAct = b === match;
    b.classList.toggle('active', isAct);
    b.setAttribute('aria-selected', isAct ? 'true' : 'false');
    b.tabIndex = isAct ? 0 : -1;
  });

  const panes = els.opsModal.querySelectorAll('.ops-pane, .ops-tab-pane, .otab-pane, [role="tabpanel"]');
  panes.forEach((p) => p.classList.remove('active'));

  const ctrlId = match.getAttribute('aria-controls');
  const pane = (ctrlId ? document.getElementById(ctrlId) : null) ||
    document.getElementById(`otab-${activeKey}`) ||
    document.getElementById(`opstab-${activeKey}`) ||
    document.getElementById(`ops-${activeKey}`) ||
    document.getElementById(`opsTab-${activeKey}`);
  pane?.classList.add('active');
}

function renderOpsAlerts(snap) {
  const alerts = [...(snap?.alerts || [])].filter(Boolean);
  const sevRank = (s) => (s === 'critical' ? 0 : (s === 'warning' ? 1 : 2));
  alerts.sort((a, b) => sevRank(a.severity) - sevRank(b.severity));

  if (els.opsAlertCount) els.opsAlertCount.textContent = String(alerts.length);
  if (!els.opsAlertsList) return;

  if (alerts.length === 0) {
    els.opsAlertsList.innerHTML = `<div class="muted-empty">All guardrails nominal — no active alerts or stuck loops.</div>`;
    return;
  }

  els.opsAlertsList.innerHTML = alerts.map((al) => {
    const sev = al.severity === 'critical' ? 'critical' : (al.severity === 'warning' ? 'warning' : 'info');
    const title = al.title || formatAlertKind(al.kind || al.type);
    const msg = al.message || al.summary || '';
    const agentLabel = al.agent_name || al.agent_id || '';
    const ts = al.timestamp ? timeAgo(al.timestamp) : '';
    const metaParts = [sev.toUpperCase(), agentLabel, ts].filter(Boolean);
    const focusBtn = al.agent_id
      ? `<button type="button" class="ops-alert-jump" data-select-agent="${esc(al.agent_id)}">Inspect →</button>`
      : '';
    return `
      <div class="ops-alert-row${sev === 'critical' ? ' critical' : ''}" data-severity="${esc(sev)}">
        <div class="ops-alert-main">
          <div class="ops-alert-title">${esc(title)}${msg ? ` · ${esc(msg)}` : ''}</div>
          <div class="ops-alert-meta">${esc(metaParts.join(' · '))}</div>
        </div>
        ${focusBtn}
      </div>
    `;
  }).join('');
}

function normalizeAnalyticsRows(source, nameKeys) {
  if (!source) return [];
  if (Array.isArray(source)) {
    return source.map((item) => {
      if (!item || typeof item !== 'object') return null;
      let name = '';
      for (const k of nameKeys) {
        if (item[k]) { name = String(item[k]); break; }
      }
      return {
        name: name || 'unknown',
        cost: Number(item.cost_usd ?? item.estimated_cost_usd ?? item.spend_usd ?? item.cost ?? 0) || 0,
        tokens: Number(item.tokens ?? item.total_tokens ?? 0) || 0,
        agents: Number(item.agents ?? item.agent_count ?? item.count ?? 0) || 0,
        active: Number(item.active ?? item.active_agents ?? 0) || 0,
      };
    }).filter(Boolean);
  }
  if (typeof source === 'object') {
    return Object.entries(source).map(([k, v]) => {
      if (typeof v === 'number') {
        return { name: k, cost: v, tokens: 0, agents: 0, active: 0 };
      }
      if (v && typeof v === 'object') {
        return {
          name: k,
          cost: Number(v.cost_usd ?? v.estimated_cost_usd ?? v.spend_usd ?? v.cost ?? 0) || 0,
          tokens: Number(v.tokens ?? v.total_tokens ?? 0) || 0,
          agents: Number(v.agents ?? v.agent_count ?? v.count ?? 0) || 0,
          active: Number(v.active ?? v.active_agents ?? 0) || 0,
        };
      }
      return null;
    }).filter(Boolean);
  }
  return [];
}

async function fetchSpendDigest(force = false) {
  if (state._spendDigestInFlight) return;
  if (!force && state.spendDigest && Date.now() - state._spendDigestFetchedAt < 10000) return;
  state._spendDigestInFlight = true;
  try {
    const res = await fetch('/api/spend-digest');
    if (!res.ok) return;
    const data = await res.json();
    state.spendDigest = data;
    state._spendDigestFetchedAt = Date.now();
    if (state.opsModalOpen) {
      renderOpsAnalytics(state.snapshot);
    }
  } catch (_) {
  } finally {
    state._spendDigestInFlight = false;
  }
}

function buildSpendDigestSection(digest, liveSpend) {
  const d = digest && typeof digest === 'object' ? digest : null;
  const rawDaily = Array.isArray(d?.daily)
    ? d.daily
    : (Array.isArray(d?.days)
      ? d.days
      : (Array.isArray(d?.last_7_days)
        ? d.last_7_days
        : (Array.isArray(d?.series) ? d.series : [])));

  const numOf = (...vals) => {
    for (const v of vals) {
      if (v !== undefined && v !== null && typeof v !== 'object' && Number.isFinite(Number(v))) {
        return Number(v);
      }
    }
    return null;
  };

  const dailyNorm = rawDaily.filter(Boolean).map((entry) => {
    const rawDate = String(entry.date || entry.day || entry.label || '');
    const cost = numOf(entry.cost_usd, entry.spend_usd, entry.estimated_cost_usd, entry.usd, entry.cost) || 0;
    const tokens = numOf(entry.tokens, entry.total_tokens) || 0;
    let shortLabel = rawDate;
    if (/^\d{4}-\d{2}-\d{2}/.test(rawDate)) {
      const parsed = new Date(`${rawDate.slice(0, 10)}T12:00:00`);
      if (Number.isFinite(parsed.getTime())) {
        shortLabel = parsed.toLocaleDateString(undefined, { weekday: 'short' }).slice(0, 3);
      } else {
        shortLabel = rawDate.slice(5, 10);
      }
    }
    return { date: rawDate, label: shortLabel || '—', cost, tokens };
  });

  // Build clean 7-day bar buckets (pad trailing dates if backend returns fewer than 7 days)
  let bars7 = dailyNorm.slice(-7);
  if (bars7.length < 7) {
    const byIso = new Map(dailyNorm.filter((r) => /^\d{4}-\d{2}-\d{2}/.test(r.date)).map((r) => [r.date.slice(0, 10), r]));
    const padded = [];
    for (let i = 6; i >= 0; i--) {
      const dt = new Date(Date.now() - i * 86400000);
      const iso = dt.toISOString().slice(0, 10);
      const existing = byIso.get(iso);
      if (existing) {
        padded.push(existing);
      } else {
        const lbl = dt.toLocaleDateString(undefined, { weekday: 'short' }).slice(0, 3);
        padded.push({ date: iso, label: lbl, cost: i === 0 ? liveSpend : 0, tokens: 0 });
      }
    }
    bars7 = padded;
  }

  const sum7FromBars = bars7.reduce((s, r) => s + r.cost, 0);
  const sum30FromDaily = dailyNorm.slice(-30).reduce((s, r) => s + r.cost, 0);

  const todayUsd = numOf(
    d?.today_usd,
    d?.today?.cost_usd,
    d?.today?.spend_usd,
    d?.today,
    bars7[bars7.length - 1]?.cost
  ) ?? liveSpend;
  const weekUsd = numOf(
    d?.last_7d_usd,
    d?.week_usd,
    d?.seven_day_usd,
    d?.days_7_usd,
    d?.d7_usd,
    d?.last_7_days_usd,
    d?.week?.cost_usd,
    d?.['7d']?.cost_usd,
    d?.['7d']
  ) ?? Math.max(todayUsd, sum7FromBars);
  const monthUsd = numOf(
    d?.last_30d_usd,
    d?.month_usd,
    d?.thirty_day_usd,
    d?.days_30_usd,
    d?.d30_usd,
    d?.last_30_days_usd,
    d?.month?.cost_usd,
    d?.['30d']?.cost_usd,
    d?.['30d']
  ) ?? Math.max(weekUsd, sum30FromDaily);

  const todayTok = numOf(d?.today_tokens, d?.today?.tokens);
  const weekTok = numOf(d?.last_7d_tokens, d?.week_tokens, d?.week?.tokens, d?.['7d']?.tokens);
  const monthTok = numOf(d?.last_30d_tokens, d?.month_tokens, d?.month?.tokens, d?.['30d']?.tokens);

  const maxDayCost = Math.max(0.01, ...bars7.map((b) => b.cost));
  const barsHtml = bars7.map((b, idx) => {
    const isToday = idx === bars7.length - 1;
    const isZero = b.cost <= 0.0001;
    const pct = isZero ? 6 : Math.max(12, Math.min(100, Math.round((b.cost / maxDayCost) * 100)));
    const tip = `${b.date || b.label}: ${formatUSD(b.cost)}${b.tokens > 0 ? ` · ${formatCompact(b.tokens)} tok` : ''}`;
    return `
      <div class="digest-bar-col" title="${esc(tip)}">
        <div class="digest-bar-wrap">
          <div class="digest-bar${isToday ? ' is-today' : ''}${isZero ? ' is-zero' : ''}" style="height:${pct}%"></div>
        </div>
        <span class="digest-day">${esc(isToday ? 'Now' : b.label)}</span>
      </div>
    `;
  }).join('');

  return `
    <div>
      <div class="section-label">Spend History</div>
      <div class="digest-card">
        <div class="digest-strip">
          <div class="digest-cell">
            <div class="digest-label">Today</div>
            <div class="digest-val">${formatUSD(todayUsd)}</div>
            ${todayTok ? `<div class="digest-sub">${formatCompact(todayTok)} tok</div>` : ''}
          </div>
          <div class="digest-cell">
            <div class="digest-label">7 Days</div>
            <div class="digest-val">${formatUSD(weekUsd)}</div>
            ${weekTok ? `<div class="digest-sub">${formatCompact(weekTok)} tok</div>` : ''}
          </div>
          <div class="digest-cell">
            <div class="digest-label">30 Days</div>
            <div class="digest-val">${formatUSD(monthUsd)}</div>
            ${monthTok ? `<div class="digest-sub">${formatCompact(monthTok)} tok</div>` : ''}
          </div>
        </div>
        <div class="digest-chart" aria-label="Last 7 days spend chart">${barsHtml}</div>
      </div>
    </div>
  `;
}

function buildAnalyticsInsightsSection(snap) {
  const insights = Array.isArray(snap?.analytics?.insights) ? snap.analytics.insights.filter(Boolean) : [];
  if (!insights.length) {
    return `
      <div>
        <div class="section-label">Cost &amp; Efficiency Insights</div>
        <div class="muted-empty">Fleet efficiency looks nominal — no actionable cost or cache recommendations right now.</div>
      </div>
    `;
  }
  const rowsHtml = insights.map((ins) => {
    const sevRaw = String(ins.severity || ins.level || 'info').toLowerCase();
    const sev = (sevRaw === 'critical' || sevRaw === 'error')
      ? 'critical'
      : (sevRaw === 'warning' || sevRaw === 'warn'
        ? 'warning'
        : (sevRaw === 'positive' || sevRaw === 'ok' ? 'positive' : 'info'));
    const title = ins.title || ins.label || ins.kind || 'Efficiency Insight';
    const detail = ins.detail || ins.message || ins.description || '';
    const actionHint = ins.action || ins.recommendation || ins.hint || '';
    const jumpBtn = ins.agent_id
      ? `<button type="button" class="ops-alert-jump" data-select-agent="${esc(ins.agent_id)}">Inspect →</button>`
      : '';
    return `
      <div class="insight-row" data-severity="${esc(sev)}">
        <div class="insight-left">
          <span class="insight-dot" aria-hidden="true"></span>
          <div class="insight-main">
            <div class="insight-title">${esc(title)}</div>
            ${detail ? `<div class="insight-detail">${esc(detail)}</div>` : ''}
            ${actionHint ? `<div class="insight-action">→ ${esc(actionHint)}</div>` : ''}
          </div>
        </div>
        ${jumpBtn}
      </div>
    `;
  }).join('');

  return `
    <div>
      <div class="section-label">Cost &amp; Efficiency Insights</div>
      <div class="insights-list">${rowsHtml}</div>
    </div>
  `;
}

function renderOpsAnalytics(snap) {
  if (!els.opsAnalyticsBody) return;
  const agents = snap?.agents || [];
  const an = snap?.analytics || {};

  // 1. Spend by Model
  let modelRows = normalizeAnalyticsRows(an.by_model || an.spend_by_model || an.models, ['model', 'name', 'label', 'key']);
  if (!modelRows.length && agents.length) {
    const map = new Map();
    for (const a of agents) {
      const key = a.model || KIND_THEME[a.kind]?.name || a.kind || 'unknown';
      const rec = map.get(key) || { name: key, cost: 0, tokens: 0, agents: 0, active: 0 };
      rec.cost += Number(a.estimated_cost_usd || 0);
      rec.tokens += (a.tokens?.input || 0) + (a.tokens?.output || 0);
      rec.agents += 1;
      if (isActiveState(a.state)) rec.active += 1;
      map.set(key, rec);
    }
    modelRows = Array.from(map.values());
  }
  modelRows.sort((a, b) => (b.cost - a.cost) || (b.tokens - a.tokens));

  // 2. Spend by Repo
  let repoRows = normalizeAnalyticsRows(an.by_repo || an.spend_by_repo || an.repos, ['repo', 'workspace', 'name', 'label', 'key']);
  if (!repoRows.length && agents.length) {
    const map = new Map();
    for (const a of agents) {
      const raw = (a.workspace || a.project || '').trim();
      const key = raw ? (raw.split('/').filter(Boolean).pop() || raw) : 'unassigned';
      const rec = map.get(key) || { name: key, cost: 0, tokens: 0, agents: 0, active: 0 };
      rec.cost += Number(a.estimated_cost_usd || 0);
      rec.tokens += (a.tokens?.input || 0) + (a.tokens?.output || 0);
      rec.agents += 1;
      if (isActiveState(a.state)) rec.active += 1;
      map.set(key, rec);
    }
    repoRows = Array.from(map.values());
  }
  repoRows.sort((a, b) => (b.cost - a.cost) || (b.tokens - a.tokens));

  // 3. Cache Hit %
  let inTok = Number(snap?.stats?.tokens?.input || 0);
  let outTok = Number(snap?.stats?.tokens?.output || 0);
  let cacheTok = Number(an.cache_read_tokens ?? an.cache_tokens ?? snap?.stats?.tokens?.cache_read ?? 0);
  if (!inTok && !cacheTok && agents.length) {
    for (const a of agents) {
      inTok += a.tokens?.input || 0;
      outTok += a.tokens?.output || 0;
      cacheTok += a.tokens?.cache_read || 0;
    }
  }
  let cachePct = Number(an.cache_hit_pct ?? an.cache_hit_percent ?? NaN);
  if (!Number.isFinite(cachePct)) {
    if (Number.isFinite(Number(an.cache_hit_ratio))) {
      const ratio = Number(an.cache_hit_ratio);
      cachePct = ratio <= 1 ? ratio * 100 : ratio;
    } else {
      cachePct = (inTok + cacheTok) > 0 ? (cacheTok / (inTok + cacheTok)) * 100 : 0;
    }
  }
  cachePct = Math.max(0, Math.min(100, cachePct));

  // 4. Connected Nodes
  const defaultHost = snap?.hostname || 'localhost';
  const activeByNode = new Map();
  for (const a of agents) {
    if (isActiveState(a.state)) {
      const nk = a.node || defaultHost;
      activeByNode.set(nk, (activeByNode.get(nk) || 0) + 1);
    }
  }
  let nodeRows = normalizeAnalyticsRows(an.nodes || an.by_node || an.connected_nodes || snap?.nodes, ['node', 'hostname', 'name', 'label', 'key']);
  if (!nodeRows.length && (agents.length || snap?.hostname)) {
    const map = new Map();
    for (const a of agents) {
      const key = a.node || defaultHost;
      const rec = map.get(key) || { name: key, cost: 0, tokens: 0, agents: 0, active: 0 };
      rec.cost += Number(a.estimated_cost_usd || 0);
      rec.tokens += (a.tokens?.input || 0) + (a.tokens?.output || 0);
      rec.agents += 1;
      if (isActiveState(a.state)) rec.active += 1;
      map.set(key, rec);
    }
    if (!map.size) {
      map.set(defaultHost, { name: defaultHost, cost: 0, tokens: 0, agents: 0, active: 0 });
    }
    nodeRows = Array.from(map.values());
  } else {
    for (const n of nodeRows) {
      if (!n.active && activeByNode.has(n.name)) {
        n.active = activeByNode.get(n.name);
      }
    }
  }
  nodeRows.sort((a, b) => (b.active - a.active) || (b.agents - a.agents) || (b.cost - a.cost));

  const totalSpend = Number(snap?.stats?.estimated_cost_usd ?? agents.reduce((s, a) => s + Number(a.estimated_cost_usd || 0), 0)) || 0;

  const renderBarRows = (rows, emptyMsg) => {
    if (!rows.length) return `<div class="muted-empty">${esc(emptyMsg)}</div>`;
    const topRows = rows.slice(0, 8);
    const useCost = topRows.some((r) => r.cost > 0);
    const maxVal = Math.max(0.0001, ...topRows.map((r) => (useCost ? r.cost : Math.max(r.tokens, r.agents, 1))));
    return `<div class="analytics-bars">${topRows.map((r) => {
      const val = useCost ? r.cost : Math.max(r.tokens, r.agents, 0);
      const pct = Math.max(4, Math.min(100, Math.round((val / maxVal) * 100)));
      const rightMeta = [
        formatUSD(r.cost),
        r.tokens > 0 ? `${formatCompact(r.tokens)} tok` : '',
        r.agents > 0 ? `${r.agents} ag` : '',
      ].filter(Boolean).join(' · ');
      return `
        <div class="analytics-bar-row">
          <div class="analytics-bar-head">
            <span class="analytics-bar-name" title="${esc(r.name)}">${esc(r.name)}</span>
            <span class="analytics-bar-val">${esc(rightMeta)}</span>
          </div>
          <div class="analytics-bar-track"><div class="analytics-bar-fill" style="width:${pct}%"></div></div>
        </div>
      `;
    }).join('')}</div>`;
  };

  const nodesHtml = nodeRows.length
    ? `<div class="analytics-nodes">${nodeRows.map((n) => `
        <span class="analytics-node-pill" title="${esc(n.name)} · ${n.active}/${n.agents} active · ${formatUSD(n.cost)}">
          <i class="dot ${n.active > 0 ? 'state-coding' : 'state-idle'}"></i>
          <span>${esc(n.name)}</span>
          <span>${n.active}/${n.agents}</span>
        </span>
      `).join('')}</div>`
    : `<div class="muted-empty">No connected nodes reported yet.</div>`;

  els.opsAnalyticsBody.innerHTML = `
    <div class="analytics-grid">
      <div class="analytics-stat">
        <div class="analytics-stat-label">Fleet Spend</div>
        <div class="analytics-stat-val">${formatUSD(totalSpend)}</div>
        <div class="analytics-stat-sub">${formatCompact(inTok + outTok)} io tok</div>
      </div>
      <div class="analytics-stat">
        <div class="analytics-stat-label">Cache Hit %</div>
        <div class="analytics-stat-val">${cachePct.toFixed(1)}%</div>
        <div class="analytics-stat-sub">${formatCompact(cacheTok)} cached</div>
      </div>
      <div class="analytics-stat">
        <div class="analytics-stat-label">Connected Nodes</div>
        <div class="analytics-stat-val">${nodeRows.length}</div>
        <div class="analytics-stat-sub">${agents.length} agent${agents.length === 1 ? '' : 's'}</div>
      </div>
    </div>

    ${buildSpendDigestSection(state.spendDigest, totalSpend)}

    ${buildAnalyticsInsightsSection(snap)}

    <div>
      <div class="section-label">Spend by Model</div>
      ${renderBarRows(modelRows, 'No model spend recorded yet.')}
    </div>

    <div>
      <div class="section-label">Spend by Repo</div>
      ${renderBarRows(repoRows, 'No repository spend recorded yet.')}
    </div>

    <div>
      <div class="section-label">Connected Nodes</div>
      ${nodesHtml}
    </div>
  `;
}

function renderOpsModal(snap) {
  const s = snap || state.snapshot || {};
  renderOpsAlerts(s);
  renderOpsAnalytics(s);
  renderAutomationTab();
  syncOsNotifyUI();
}

// --- Event Automation Rules Tab (#opsModal -> Automation) ---

async function fetchAutomation() {
  try {
    const [rulesRes, eventsRes] = await Promise.all([
      fetch('/api/automation/rules').catch(() => null),
      fetch('/api/automation/events').catch(() => null),
    ]);
    if (rulesRes && rulesRes.ok) {
      const data = await rulesRes.json();
      const list = Array.isArray(data) ? data : (Array.isArray(data?.rules) ? data.rules : []);
      state.automationRules = list.filter(Boolean);
    }
    if (eventsRes && eventsRes.ok) {
      const data = await eventsRes.json();
      const list = Array.isArray(data) ? data : (Array.isArray(data?.events) ? data.events : []);
      state.automationEvents = list.filter(Boolean);
    }
    renderAutomationTab();
  } catch (_) {}
}

function renderAutomationTab() {
  const rules = state.automationRules || [];
  const events = state.automationEvents || [];
  if (els.opsAutoCount) els.opsAutoCount.textContent = String(rules.length);

  if (els.autoRulesList) {
    if (!rules.length) {
      els.autoRulesList.innerHTML = `<div class="muted-empty">No event automation rules configured yet. Add a webhook, command, or notify rule below.</div>`;
    } else {
      els.autoRulesList.innerHTML = rules.map((r) => {
        const enabled = r.enabled !== false;
        const trigger = r.trigger || r.event || 'on_error';
        const action = r.action || r.action_type || 'webhook';
        const target = r.target || r.url || r.command || '';
        return `
          <div class="auto-rule-row${enabled ? '' : ' is-disabled'}">
            <div class="auto-rule-left">
              <input type="checkbox" class="auto-rule-toggle" data-toggle-auto-rule="${esc(r.id)}"${enabled ? ' checked' : ''}${state.readOnly ? ' disabled' : ''} aria-label="Toggle rule ${esc(r.name || r.id)}" />
              <div class="auto-rule-main">
                <div class="auto-rule-name">${esc(r.name || r.id)}</div>
                <div class="auto-rule-meta">
                  <span class="auto-pill trigger">${esc(trigger)}</span>
                  <span class="auto-pill action">${esc(action)}</span>
                  ${target ? `<span class="auto-rule-target" title="${esc(target)}">${esc(target)}</span>` : ''}
                </div>
              </div>
            </div>
            <button type="button" class="pty-action-btn danger auto-rule-del" data-delete-auto-rule="${esc(r.id)}" title="Delete automation rule">Delete</button>
          </div>
        `;
      }).join('');
    }
  }

  if (els.autoEventsList) {
    if (!events.length) {
      els.autoEventsList.innerHTML = `<div class="muted-empty">No automation rules have fired yet.</div>`;
    } else {
      els.autoEventsList.innerHTML = events.slice(0, 30).map((ev) => {
        const ok = ev.ok !== false && !ev.error && String(ev.status || '').toLowerCase() !== 'error' && String(ev.status || '').toLowerCase() !== 'failed';
        const statusLabel = ok ? 'OK' : 'ERR';
        const ruleName = ev.rule_name || ev.rule_id || 'Rule';
        const trigger = ev.trigger || ev.event || '';
        const detail = ev.error || ev.detail || ev.summary || ev.message || ev.agent_name || '';
        const ts = ev.timestamp || ev.triggered_at || ev.time || '';
        const textParts = [ruleName, trigger ? `(${trigger})` : '', detail ? `· ${detail}` : ''].filter(Boolean).join(' ');
        return `
          <div class="auto-event-row">
            <div class="auto-event-main">
              <span class="auto-event-status${ok ? '' : ' is-err'}">${esc(statusLabel)}</span>
              <span class="auto-event-text" title="${esc(textParts)}">${esc(textParts)}</span>
            </div>
            ${ts ? `<span class="auto-event-ts">${esc(timeAgo(ts) || formatClockTime(ts))}</span>` : ''}
          </div>
        `;
      }).join('');
    }
  }
}

async function addAutomationRule() {
  if (state.readOnly) {
    showToast('Read-only mode — automation rules cannot be modified', true);
    return;
  }
  if (state._autoInFlight) return;
  const name = String(els.autoRuleName?.value || '').trim();
  const trigger = String(els.autoRuleTrigger?.value || 'on_error').trim();
  const action = String(els.autoRuleAction?.value || 'webhook').trim();
  const target = String(els.autoRuleTarget?.value || '').trim();

  if (!name) {
    if (els.autoRuleStatus) {
      els.autoRuleStatus.classList.add('error');
      els.autoRuleStatus.textContent = '✕ Rule name is required';
    }
    els.autoRuleName?.focus();
    return;
  }
  if (action !== 'notify' && !target) {
    if (els.autoRuleStatus) {
      els.autoRuleStatus.classList.add('error');
      els.autoRuleStatus.textContent = action === 'webhook' ? '✕ Webhook URL is required' : '✕ Shell command is required';
    }
    els.autoRuleTarget?.focus();
    return;
  }

  state._autoInFlight = true;
  if (els.autoRuleAddBtn) els.autoRuleAddBtn.disabled = true;
  try {
    const res = await fetch('/api/automation/rules', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, trigger, action, target, enabled: true }),
    });
    let data = {};
    try { data = await res.json(); } catch (_) {}
    if (!res.ok || data?.ok === false) {
      throw new Error(data?.error || data?.message || `HTTP ${res.status}`);
    }
    if (els.autoRuleName) els.autoRuleName.value = '';
    if (els.autoRuleTarget) els.autoRuleTarget.value = '';
    if (els.autoRuleStatus) {
      els.autoRuleStatus.classList.remove('error');
      els.autoRuleStatus.textContent = `✓ Added rule "${name}"`;
    }
    showToast(`Added automation rule: ${name}`);
    await fetchAutomation();
  } catch (err) {
    if (els.autoRuleStatus) {
      els.autoRuleStatus.classList.add('error');
      els.autoRuleStatus.textContent = `✕ ${err.message}`;
    }
    showToast(`Add rule failed: ${err.message}`, true);
  } finally {
    state._autoInFlight = false;
    if (els.autoRuleAddBtn) els.autoRuleAddBtn.disabled = false;
  }
}

async function toggleAutomationRule(ruleId, enabled) {
  if (state.readOnly || !ruleId) return;
  const existing = (state.automationRules || []).find((r) => r.id === ruleId);
  if (!existing) return;
  try {
    const res = await fetch('/api/automation/rules', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...existing, enabled: Boolean(enabled) }),
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    await fetchAutomation();
    showToast(`${existing.name || 'Rule'} ${enabled ? 'enabled' : 'disabled'}`);
  } catch (err) {
    showToast(`Toggle rule failed: ${err.message}`, true);
    await fetchAutomation();
  }
}

async function deleteAutomationRule(ruleId) {
  if (state.readOnly || !ruleId) return;
  try {
    const res = await fetch(`/api/automation/rules/${encodeURIComponent(ruleId)}`, {
      method: 'DELETE',
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    showToast('Deleted automation rule');
    await fetchAutomation();
  } catch (err) {
    showToast(`Delete rule failed: ${err.message}`, true);
  }
}

function openOpsModal(tab = 'alerts', opener = null) {
  if (!els.opsModal) return;
  setMorePopoverOpen(false);
  if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
    els.shortcutsPopover.classList.add('hidden');
    els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
  }
  state.opsModalOpener = opener || document.activeElement;
  state.opsModalOpen = true;
  if (els.grStatus) {
    els.grStatus.textContent = '';
    els.grStatus.classList.remove('error');
  }
  if (els.autoRuleStatus) {
    els.autoRuleStatus.textContent = '';
    els.autoRuleStatus.classList.remove('error');
  }
  populateOpsSnippets();
  fetchGuardrails();
  fetchSpendDigest(true);
  fetchAutomation();
  renderOpsModal(state.snapshot);
  setOpsTab(tab);
  els.opsModal.classList.remove('hidden');
  els.closeOpsModal?.focus();
}

function closeOpsModal() {
  if (!els.opsModal) return;
  state.opsModalOpen = false;
  els.opsModal.classList.add('hidden');
  if (state.opsModalOpener && state.opsModalOpener.offsetParent !== null && typeof state.opsModalOpener.focus === 'function') {
    state.opsModalOpener.focus();
  } else {
    els.opsModalBtn?.focus();
  }
  state.opsModalOpener = null;
}

function trapModalTab(e, modalEl) {
  if (e.key !== 'Tab' || !modalEl) return;
  const focusables = Array.from(
    modalEl.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])')
  ).filter((el) => el.offsetParent !== null);
  if (!focusables.length) return;
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault();
    last.focus();
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault();
    first.focus();
  }
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (_) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    ta.remove();
    return ok;
  }
}

function bindUI() {
  syncThemeUI();
  syncAudioUI();
  syncHideIdleSubsUI();
  syncBackdropUI();
  syncLabelsUI();
  syncReplayControlsUI();
  syncOsNotifyUI();
  setDrawerOpen(state.drawerOpen);

  els.kpiAlertPill?.addEventListener('click', () => openOpsModal('alerts', els.kpiAlertPill));
  els.opsModalBtn?.addEventListener('click', () => {
    setMorePopoverOpen(false);
    openOpsModal('alerts', els.opsModalBtn);
  });
  els.replayToggleBtn?.addEventListener('click', () => {
    setMorePopoverOpen(false);
    toggleReplayMode();
  });
  els.replayPlayBtn?.addEventListener('click', toggleReplayPlay);
  els.replaySpeedBtn?.addEventListener('click', cycleReplaySpeed);
  els.replayLiveBtn?.addEventListener('click', exitReplayMode);
  els.replaySlider?.addEventListener('input', (e) => {
    if (state.replayPlaying) {
      stopReplayTimer();
      state.replayPlaying = false;
      syncReplayControlsUI();
    }
    loadReplayFrame(Number(e.target.value));
  });

  els.closeDiffModal?.addEventListener('click', closeDiffModal);
  els.diffOpenEditorBtn?.addEventListener('click', () => {
    if (state.diffCurrentFile) {
      openFileInEditor(state.diffCurrentAgentId || state.selectedAgentId || '', state.diffCurrentFile, els.diffOpenEditorBtn);
    }
  });
  els.diffModal?.addEventListener('click', (e) => {
    if (e.target === els.diffModal) closeDiffModal();
  });

  els.approvalAllowBtn?.addEventListener('click', (e) => {
    e.stopPropagation();
    const id = els.approvalAllowBtn.dataset.approvalId || els.approvalBanner?.dataset.approvalId;
    if (id) decideApproval(id, 'allow');
  });
  els.approvalDenyBtn?.addEventListener('click', (e) => {
    e.stopPropagation();
    const id = els.approvalDenyBtn.dataset.approvalId || els.approvalBanner?.dataset.approvalId;
    if (id) decideApproval(id, 'deny');
  });
  els.approvalBanner?.addEventListener('click', (e) => {
    if (e.target.closest('button')) return;
    const aid = els.approvalBanner.dataset.agentId;
    if (aid) selectAndFocus(aid);
  });

  els.closeOpsModal?.addEventListener('click', closeOpsModal);
  els.opsModal?.addEventListener('click', (e) => {
    if (e.target === els.opsModal) closeOpsModal();
  });
  els.opsModal?.querySelectorAll('.ops-tab').forEach((btn) => {
    btn.addEventListener('click', () => {
      const tabKey = getOpsTabKey(btn);
      setOpsTab(tabKey);
      const low = String(tabKey).toLowerCase();
      if (low === 'analytics') fetchSpendDigest(false);
      else if (low === 'automation') fetchAutomation();
    });
  });
  els.grSaveBtn?.addEventListener('click', saveGuardrails);
  els.grNotifyBtn?.addEventListener('click', toggleOsNotifications);
  els.autoRuleAddBtn?.addEventListener('click', addAutomationRule);
  els.autoRuleTarget?.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      addAutomationRule();
    }
  });
  els.autoRulesList?.addEventListener('change', (e) => {
    const chk = e.target.closest('[data-toggle-auto-rule]');
    if (chk && chk.dataset.toggleAutoRule) {
      toggleAutomationRule(chk.dataset.toggleAutoRule, chk.checked);
    }
  });
  els.autoRulesList?.addEventListener('click', (e) => {
    const delBtn = e.target.closest('[data-delete-auto-rule]');
    if (delBtn && delBtn.dataset.deleteAutoRule) {
      deleteAutomationRule(delBtn.dataset.deleteAutoRule);
    }
  });
  els.opsAlertsList?.addEventListener('click', (e) => {
    const selBtn = e.target.closest('[data-select-agent]');
    if (!selBtn || !selBtn.dataset.selectAgent) return;
    const targetId = selBtn.dataset.selectAgent;
    closeOpsModal();
    selectAndFocus(targetId);
  });
  els.opsAnalyticsBody?.addEventListener('click', (e) => {
    const selBtn = e.target.closest('[data-select-agent]');
    if (!selBtn || !selBtn.dataset.selectAgent) return;
    const targetId = selBtn.dataset.selectAgent;
    closeOpsModal();
    selectAndFocus(targetId);
  });

  els.spawnAgentBtn?.addEventListener('click', () => openSpawnModal(els.spawnAgentBtn));
  els.fleetSpawnBtn?.addEventListener('click', () => openSpawnModal(els.fleetSpawnBtn));
  els.playbooksBtn?.addEventListener('click', () => openPlaybooksModal(els.playbooksBtn));
  els.fleetPlaybooksBtn?.addEventListener('click', () => openPlaybooksModal(els.fleetPlaybooksBtn));
  els.closePlaybooksModal?.addEventListener('click', () => closePlaybooksModal(true));
  els.playbooksModal?.addEventListener('click', (e) => {
    if (e.target === els.playbooksModal) closePlaybooksModal(true);
  });
  els.pbTemplatesList?.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-launch-playbook]');
    if (btn && btn.dataset.launchPlaybook) {
      launchPlaybook(btn.dataset.launchPlaybook);
    }
  });
  els.pbRunsList?.addEventListener('click', (e) => {
    const cancelBtn = e.target.closest('[data-cancel-playbook]');
    if (cancelBtn && cancelBtn.dataset.cancelPlaybook) {
      cancelPlaybookRun(cancelBtn.dataset.cancelPlaybook);
      return;
    }
    const selBtn = e.target.closest('[data-select-agent]');
    if (selBtn && selBtn.dataset.selectAgent) {
      const aid = selBtn.dataset.selectAgent;
      closePlaybooksModal(false);
      if (state.viewMode === 'fleet') setViewMode('3d');
      selectAndFocus(aid, { openDrawer: true });
      setInspectorTab('log');
    }
  });
  els.closeSpawnModal?.addEventListener('click', () => closeSpawnModal(true));
  els.spawnModal?.addEventListener('click', (e) => {
    if (e.target === els.spawnModal) closeSpawnModal(true);
  });
  els.spawnForm?.addEventListener('submit', submitSpawnAgent);

  els.cmdPaletteBtn?.addEventListener('click', () => openCommandPalette(els.cmdPaletteBtn));
  els.stageOverflowBadge?.addEventListener('click', () => openCommandPalette(els.stageOverflowBadge));
  els.hideIdleSubsBtn?.addEventListener('click', () => {
    setHideIdleSubs(!state.hideIdleSubs);
    setMorePopoverOpen(false);
  });
  els.btnPruneIdle?.addEventListener('click', pruneIdleSubagents);

  els.moreControlsBtn?.addEventListener('click', (e) => {
    e.stopPropagation();
    const next = els.morePopover ? els.morePopover.classList.contains('hidden') : !state.moreOpen;
    if (next && els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
      els.shortcutsPopover.classList.add('hidden');
      els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
    }
    setMorePopoverOpen(next);
  });

  els.backdropToggleBtn?.addEventListener('click', () => {
    toggleBackdropMode();
    setMorePopoverOpen(false);
  });
  els.labelsToggleBtn?.addEventListener('click', () => {
    toggleLabelMode();
    setMorePopoverOpen(false);
  });

  els.cmdPaletteBackdrop?.addEventListener('click', (e) => {
    if (e.target === els.cmdPaletteBackdrop) closeCommandPalette(true);
  });
  els.cmdPaletteInput?.addEventListener('input', () => {
    state.cmdPaletteActiveIdx = 0;
    renderCommandPalette();
  });
  els.cmdPaletteList?.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-cmd-idx]');
    if (btn) executeCommandItem(Number(btn.dataset.cmdIdx));
  });
  els.cmdPaletteList?.addEventListener('mousemove', (e) => {
    const btn = e.target.closest('[data-cmd-idx]');
    if (!btn) return;
    const idx = Number(btn.dataset.cmdIdx);
    if (idx !== state.cmdPaletteActiveIdx) updateCommandPaletteSelection(idx);
  });

  els.audioToggleBtn?.addEventListener('click', () => {
    sound.toggle();
    syncAudioUI();
    setMorePopoverOpen(false);
  });
  els.moodCycleBtn?.addEventListener('click', () => {
    toggleStudioTheme();
  });
  els.moodSwitcher?.addEventListener('click', (e) => {
    const btn = e.target.closest('.mood-btn[data-mood]');
    if (btn) {
      setStudioTheme(btn.dataset.mood);
      setMorePopoverOpen(false);
    }
  });
  els.moodSwitcher?.addEventListener('keydown', (e) => {
    const keys = ['ArrowRight', 'ArrowDown', 'ArrowLeft', 'ArrowUp'];
    if (!keys.includes(e.key)) return;
    e.preventDefault();
    const btns = Array.from(els.moodSwitcher.querySelectorAll('.mood-btn[data-mood]'));
    const curIdx = btns.findIndex((b) => b.classList.contains('active'));
    const delta = (e.key === 'ArrowRight' || e.key === 'ArrowDown') ? 1 : -1;
    const nextBtn = btns[(curIdx + delta + btns.length) % btns.length];
    if (nextBtn) {
      setStudioTheme(nextBtn.dataset.mood);
      nextBtn.focus();
    }
  });
  els.demoToggleBtn?.addEventListener('click', toggleDemo);
  els.emptyDemoBtn?.addEventListener('click', toggleDemo);
  els.demoStudio9Btn?.addEventListener('click', () => {
    startDemoScale(9);
    setMorePopoverOpen(false);
  });
  els.demoSwarm100Btn?.addEventListener('click', () => {
    startDemoScale(100);
    setMorePopoverOpen(false);
  });
  els.fleetDemo9Btn?.addEventListener('click', () => startDemoScale(9));
  els.fleetDemo100Btn?.addEventListener('click', () => startDemoScale(100));
  els.viewModeToggleBtn?.addEventListener('click', () => {
    setViewMode(state.viewMode === 'fleet' ? '3d' : 'fleet');
  });
  els.fleetBack3DBtn?.addEventListener('click', () => setViewMode('3d'));
  els.squadFocusPill?.addEventListener('click', () => setFocusedSquad(null));
  els.fleetSearch?.addEventListener('input', (e) => {
    state.fleetQuery = e.target.value;
    scheduleFleetRender(state.snapshot || { agents: [], conflicts: [], stats: {} }, true);
  });
  document.querySelectorAll('[data-fleet-filter]').forEach((btn) => {
    btn.addEventListener('click', () => setFleetFilter(btn.dataset.fleetFilter || 'all'));
  });
  document.querySelectorAll('.fleet-subview-btn[data-fleet-view]').forEach((btn) => {
    btn.addEventListener('click', () => setFleetView(btn.dataset.fleetView || 'swarms'));
  });
  const handleFleetGridClick = (e) => {
    const focusBtn = e.target.closest('[data-focus-squad]');
    if (focusBtn && focusBtn.dataset.focusSquad) {
      e.stopPropagation();
      setFocusedSquad(focusBtn.dataset.focusSquad);
      return;
    }
    const selEl = e.target.closest('[data-select-agent]');
    if (selEl && selEl.dataset.selectAgent) {
      selectAndFocus(selEl.dataset.selectAgent);
    }
  };
  els.fleetSwarmGrid?.addEventListener('click', handleFleetGridClick);
  els.fleetAttentionBar?.addEventListener('click', handleFleetGridClick);
  els.fleetTopologyView?.addEventListener('click', (e) => {
    const spawnBtn = e.target.closest('[data-open-spawn]');
    if (spawnBtn) {
      openSpawnModal(spawnBtn);
      return;
    }
    const stopBtn = e.target.closest('[data-run-stop]');
    if (stopBtn && stopBtn.dataset.runStop) {
      runLifecycleAction(stopBtn.dataset.runStop, 'stop');
      return;
    }
    const mergeBtn = e.target.closest('[data-run-merge]');
    if (mergeBtn && mergeBtn.dataset.runMerge) {
      runLifecycleAction(mergeBtn.dataset.runMerge, 'merge');
      return;
    }
    const prBtn = e.target.closest('[data-run-pr]');
    if (prBtn && prBtn.dataset.runPr) {
      createRunPR(prBtn.dataset.runPr);
      return;
    }
    const ciBtn = e.target.closest('[data-run-ci]');
    if (ciBtn && ciBtn.dataset.runCi) {
      checkRunCI(ciBtn.dataset.runCi);
      return;
    }
    const fixCiBtn = e.target.closest('[data-run-fix-ci]');
    if (fixCiBtn && fixCiBtn.dataset.runFixCi) {
      fixRunCI(fixCiBtn.dataset.runFixCi);
      return;
    }
    const cleanBtn = e.target.closest('[data-run-cleanup]');
    if (cleanBtn && cleanBtn.dataset.runCleanup) {
      runLifecycleAction(cleanBtn.dataset.runCleanup, 'cleanup');
      return;
    }
    const inspectBtn = e.target.closest('[data-inspect-run-agent]');
    if (inspectBtn && inspectBtn.dataset.inspectRunAgent) {
      const aid = inspectBtn.dataset.inspectRunAgent;
      selectAndFocus(aid, { openDrawer: true });
      setInspectorTab('log');
      return;
    }
    const editorBtn = e.target.closest('[data-open-editor]');
    if (editorBtn) {
      e.stopPropagation();
      openFileInEditor(editorBtn.dataset.editorAgent || '', editorBtn.dataset.openEditor || '', editorBtn);
      return;
    }
    const diffRow = e.target.closest('[data-open-diff]');
    if (diffRow && diffRow.dataset.openDiff) {
      openFileDiff(diffRow.dataset.diffAgent || '', diffRow.dataset.openDiff);
      return;
    }
    const selEl = e.target.closest('[data-select-agent]');
    if (selEl && selEl.dataset.selectAgent) {
      selectAndFocus(selEl.dataset.selectAgent);
    }
  });
  els.fleetTopologyView?.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    if (e.target.closest('button')) return;
    const diffRow = e.target.closest('[data-open-diff]');
    if (!diffRow || !diffRow.dataset.openDiff) return;
    e.preventDefault();
    openFileDiff(diffRow.dataset.diffAgent || '', diffRow.dataset.openDiff);
  });
  els.drawerToggleBtn?.addEventListener('click', () => {
    setDrawerOpen(!state.drawerOpen);
    syncCameraModesUI();
  });
  els.filterShowAllBtn?.addEventListener('click', () => setFilter('all'));

  els.followStagePill?.addEventListener('click', toggleFollowSelected);
  els.povStagePill?.addEventListener('click', togglePovSelected);
  els.snapshotBtn?.addEventListener('click', () => {
    captureStudioPNG();
    setMorePopoverOpen(false);
  });
  els.liveTicker?.addEventListener('click', () => {
    const id = els.liveTicker.dataset.agentId;
    if (id) selectAndFocus(id, { openDrawer: false });
  });

  els.kpiConflictPill?.addEventListener('click', () => {
    const first = state.snapshot?.conflicts?.[0]?.agent_ids?.[0];
    if (first) selectAndFocus(first);
  });
  els.conflictBanner?.addEventListener('click', () => {
    if (els.conflictBanner.dataset.agentId) selectAndFocus(els.conflictBanner.dataset.agentId);
  });

  els.inspectorPanel?.addEventListener('click', (e) => {
    if (e.target.closest('[data-close-inspector], #inspectorCloseBtn')) {
      setDrawerOpen(false);
      syncCameraModesUI();
    }
  });

  els.inspectorHeader?.addEventListener('click', (e) => {
    if (e.target.closest('[data-close-inspector], #inspectorCloseBtn')) {
      e.stopPropagation();
      setDrawerOpen(false);
      syncCameraModesUI();
      return;
    }
    const hMoreBtn = e.target.closest('[data-toggle-hmore]');
    if (hMoreBtn) {
      const leadId = hMoreBtn.dataset.toggleHmore;
      if (state.expandedHierarchyLeads.has(leadId)) state.expandedHierarchyLeads.delete(leadId);
      else state.expandedHierarchyLeads.add(leadId);
      renderInspector();
      return;
    }
    const selLink = e.target.closest('[data-select-agent]');
    if (selLink) {
      selectAndFocus(selLink.dataset.selectAgent);
      return;
    }
    const povBtn = e.target.closest('[data-toggle-pov]');
    if (povBtn) {
      togglePovSelected();
      return;
    }
    const followBtn = e.target.closest('[data-toggle-follow]');
    if (followBtn) {
      toggleFollowSelected();
      return;
    }
    const focusTermBtn = e.target.closest('[data-focus-term]');
    if (focusTermBtn && state.selectedAgentId) {
      focusAgentTerminal(state.selectedAgentId);
      return;
    }
    const stopBtn = e.target.closest('[data-stop-agent]');
    if (stopBtn && state.selectedAgentId) {
      handleStopAgentClick(state.selectedAgentId);
      return;
    }
    const approvalBtn = e.target.closest('[data-approval-decide]');
    if (approvalBtn && approvalBtn.dataset.approvalId) {
      decideApproval(approvalBtn.dataset.approvalId, approvalBtn.dataset.approvalDecide);
      return;
    }
    const nudgeSendBtn = e.target.closest('[data-nudge-send]');
    if (nudgeSendBtn && state.selectedAgentId) {
      const input = document.getElementById('hdrNudgeInput');
      nudgeAgent(state.selectedAgentId, input?.value || '');
      return;
    }
    const nudgeQuickBtn = e.target.closest('[data-nudge-quick]');
    if (nudgeQuickBtn && state.selectedAgentId) {
      nudgeAgent(state.selectedAgentId, nudgeQuickBtn.dataset.nudgeQuick || 'yes');
      return;
    }
    const ribBtn = e.target.closest('[data-jump-ev-id]');
    if (ribBtn && ribBtn.dataset.jumpEvId) {
      jumpToActivityEvent(ribBtn.dataset.jumpEvId);
      return;
    }
    const back = e.target.closest('[data-back-office]');
    if (back) {
      state.selectedAgentId = null;
      office3D.setSelected(null);
      jumpToPreset('overview');
      markAllTabsDirty();
      renderInspector();
      return;
    }
    const zBtn = e.target.closest('[data-zone-jump]');
    if (zBtn) jumpToPreset(zBtn.dataset.zoneJump);
  });

  els.inspectorHeader?.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && e.target?.id === 'hdrNudgeInput' && state.selectedAgentId) {
      e.preventDefault();
      nudgeAgent(state.selectedAgentId, e.target.value || '');
    }
  });

  els.tabActivity?.addEventListener('click', (e) => {
    const link = e.target.closest('[data-select-agent]');
    if (link) selectAndFocus(link.dataset.selectAgent);
  });

  els.tabLog?.addEventListener('click', (e) => {
    const sendBtn = e.target.closest('[data-pty-send]');
    if (sendBtn && sendBtn.dataset.ptySend) {
      const input = document.getElementById('ptyInput');
      sendManagedRunInput(sendBtn.dataset.ptySend, input?.value || '');
      return;
    }
    const stopBtn = e.target.closest('[data-run-stop]');
    if (stopBtn && stopBtn.dataset.runStop) {
      runLifecycleAction(stopBtn.dataset.runStop, 'stop');
      return;
    }
    const mergeBtn = e.target.closest('[data-run-merge]');
    if (mergeBtn && mergeBtn.dataset.runMerge) {
      runLifecycleAction(mergeBtn.dataset.runMerge, 'merge');
      return;
    }
    const prBtn = e.target.closest('[data-run-pr]');
    if (prBtn && prBtn.dataset.runPr) {
      createRunPR(prBtn.dataset.runPr);
      return;
    }
    const ciBtn = e.target.closest('[data-run-ci]');
    if (ciBtn && ciBtn.dataset.runCi) {
      checkRunCI(ciBtn.dataset.runCi);
      return;
    }
    const fixCiBtn = e.target.closest('[data-run-fix-ci]');
    if (fixCiBtn && fixCiBtn.dataset.runFixCi) {
      fixRunCI(fixCiBtn.dataset.runFixCi);
      return;
    }
    const cleanBtn = e.target.closest('[data-run-cleanup]');
    if (cleanBtn && cleanBtn.dataset.runCleanup) {
      runLifecycleAction(cleanBtn.dataset.runCleanup, 'cleanup');
      return;
    }
    const refreshRunBtn = e.target.closest('[data-refresh-run]');
    if (refreshRunBtn && refreshRunBtn.dataset.refreshRun) {
      const run = state.managedRuns.find((r) => r.id === refreshRunBtn.dataset.refreshRun);
      if (run) fetchManagedRunOutput(run, true);
      fetchManagedRuns(true);
      return;
    }
    const refreshBtn = e.target.closest('[data-refresh-log]');
    if (refreshBtn && state.selectedAgentId) {
      fetchAgentTranscript(state.selectedAgentId, true);
    }
  });
  els.tabLog?.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && e.target?.id === 'ptyInput') {
      e.preventDefault();
      const runId = e.target.dataset.ptyRunId || els.tabLog.querySelector('.pty-shell')?.dataset?.ptyRun;
      if (runId) sendManagedRunInput(runId, e.target.value || '');
    }
  });

  els.tabTools?.addEventListener('click', (e) => {
    const editorBtn = e.target.closest('[data-open-editor]');
    if (editorBtn) {
      e.stopPropagation();
      openFileInEditor(editorBtn.dataset.editorAgent || state.selectedAgentId || '', editorBtn.dataset.openEditor || '', editorBtn);
      return;
    }
    const item = e.target.closest('[data-open-diff]');
    if (!item) return;
    openFileDiff(item.dataset.diffAgent || state.selectedAgentId || '', item.dataset.openDiff || '');
  });
  els.tabTools?.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    if (e.target.closest('[data-open-editor]')) return;
    const item = e.target.closest('[data-open-diff]');
    if (!item) return;
    e.preventDefault();
    openFileDiff(item.dataset.diffAgent || state.selectedAgentId || '', item.dataset.openDiff || '');
  });

  els.rosterList?.addEventListener('click', (e) => {
    const toggleBtn = e.target.closest('[data-toggle-idle-lead]');
    if (toggleBtn) {
      const leadId = toggleBtn.dataset.toggleIdleLead;
      if (state.expandedIdleSubLeads.has(leadId)) state.expandedIdleSubLeads.delete(leadId);
      else state.expandedIdleSubLeads.add(leadId);
      state.dirtyTabs.roster = true;
      renderRosterTab(state.snapshot?.agents || []);
      state.dirtyTabs.roster = false;
      return;
    }
    const card = e.target.closest('[data-roster-id]');
    if (card) selectAndFocus(card.dataset.rosterId);
  });
  els.rosterHygieneBar?.addEventListener('click', (e) => {
    if (e.target.closest('[data-show-idle-subs]')) setHideIdleSubs(false);
  });

  document.querySelectorAll('[data-filter]').forEach((btn) => {
    btn.addEventListener('click', () => {
      setFilter(btn.dataset.filter);
      if (els.morePopover?.contains(btn)) setMorePopoverOpen(false);
    });
  });

  document.querySelectorAll('.cam-btn[data-preset]').forEach((btn) => {
    btn.addEventListener('click', () => {
      jumpToPreset(btn.dataset.preset);
      if (els.morePopover?.contains(btn)) setMorePopoverOpen(false);
    });
  });

  document.querySelectorAll('[data-zone-preset]').forEach((btn) => {
    btn.addEventListener('click', () => {
      jumpToPreset(btn.dataset.zonePreset);
      if (els.morePopover?.contains(btn)) setMorePopoverOpen(false);
    });
  });

  els.directorBtn?.addEventListener('click', () => {
    toggleDirectorTour();
    setMorePopoverOpen(false);
  });

  els.autoOrbitBtn?.addEventListener('click', () => {
    toggleAutoOrbit();
    setMorePopoverOpen(false);
  });

  els.zoomInBtn?.addEventListener('click', () => office3D.zoomBy(0.84));
  els.zoomOutBtn?.addEventListener('click', () => office3D.zoomBy(1.18));
  els.zoomFitBtn?.addEventListener('click', () => {
    jumpToPreset('overview');
    setMorePopoverOpen(false);
  });

  els.shortcutsBtn?.addEventListener('click', (e) => {
    e.stopPropagation();
    setMorePopoverOpen(false);
    if (!els.shortcutsPopover) return;
    const isNowHidden = els.shortcutsPopover.classList.toggle('hidden');
    els.shortcutsBtn.setAttribute('aria-expanded', isNowHidden ? 'false' : 'true');
  });
  document.addEventListener('click', (e) => {
    if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden') &&
        !els.shortcutsPopover.contains(e.target) && !els.shortcutsBtn?.contains(e.target)) {
      els.shortcutsPopover.classList.add('hidden');
      els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
    }
    if (els.morePopover && !els.morePopover.classList.contains('hidden') &&
        !els.morePopover.contains(e.target) && !els.moreControlsBtn?.contains(e.target)) {
      setMorePopoverOpen(false);
    }
  });

  window.addEventListener('keydown', (e) => {
    if (state.cmdPaletteOpen) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeCommandPalette(true);
      } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        closeCommandPalette(true);
      } else if (e.key === 'ArrowDown') {
        e.preventDefault();
        updateCommandPaletteSelection(state.cmdPaletteActiveIdx + 1);
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        updateCommandPaletteSelection(state.cmdPaletteActiveIdx - 1);
      } else if (e.key === 'Enter') {
        e.preventDefault();
        executeCommandItem(state.cmdPaletteActiveIdx);
      } else if (e.key === 'Tab') {
        e.preventDefault();
        els.cmdPaletteInput?.focus();
      }
      return;
    }

    if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      if (els.hooksModal && !els.hooksModal.classList.contains('hidden')) closeHooksModal();
      if (state.diffModalOpen || (els.diffModal && !els.diffModal.classList.contains('hidden'))) closeDiffModal();
      if (state.opsModalOpen || (els.opsModal && !els.opsModal.classList.contains('hidden'))) closeOpsModal();
      if (state.spawnModalOpen || (els.spawnModal && !els.spawnModal.classList.contains('hidden'))) closeSpawnModal(false);
      if (state.playbooksModalOpen || (els.playbooksModal && !els.playbooksModal.classList.contains('hidden'))) closePlaybooksModal(false);
      openCommandPalette(document.activeElement);
      return;
    }

    if (state.playbooksModalOpen || (els.playbooksModal && !els.playbooksModal.classList.contains('hidden'))) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closePlaybooksModal(true);
        return;
      }
      trapModalTab(e, els.playbooksModal);
      return;
    }

    if (state.spawnModalOpen || (els.spawnModal && !els.spawnModal.classList.contains('hidden'))) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeSpawnModal(true);
        return;
      }
      trapModalTab(e, els.spawnModal);
      return;
    }

    if (state.diffModalOpen || (els.diffModal && !els.diffModal.classList.contains('hidden'))) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeDiffModal();
        return;
      }
      trapModalTab(e, els.diffModal);
      return;
    }

    if (state.opsModalOpen || (els.opsModal && !els.opsModal.classList.contains('hidden'))) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeOpsModal();
        return;
      }
      trapModalTab(e, els.opsModal);
      return;
    }

    if (els.hooksModal && !els.hooksModal.classList.contains('hidden')) {
      if (e.key === 'Escape') {
        closeHooksModal();
        return;
      }
      trapModalTab(e, els.hooksModal);
      return;
    }

    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === 'Escape' && e.target === els.replaySlider && state.replayMode) {
      e.preventDefault();
      exitReplayMode();
      return;
    }
    if (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.tagName === 'SELECT' || e.target.isContentEditable) return;

    if (e.key === '/') {
      e.preventDefault();
      openCommandPalette(document.activeElement);
      return;
    }

    if (e.key === 'Tab') {
      e.preventDefault();
      if (!e.repeat) setViewMode(state.viewMode === 'fleet' ? '3d' : 'fleet');
      return;
    }

    if (e.key === 'Escape') {
      if (els.morePopover && !els.morePopover.classList.contains('hidden')) {
        setMorePopoverOpen(false);
      } else if (els.shortcutsPopover && !els.shortcutsPopover.classList.contains('hidden')) {
        els.shortcutsPopover.classList.add('hidden');
        els.shortcutsBtn?.setAttribute('aria-expanded', 'false');
      } else if (state.replayMode) {
        exitReplayMode();
      } else if (office3D.povMode) {
        office3D.setPovMode(false);
      } else if (state.focusedSquadId) {
        setFocusedSquad(null);
      } else if (state.selectedAgentId) {
        state.selectedAgentId = null;
        office3D.setSelected(null);
        if (state.viewMode === 'fleet' && state.snapshot) {
          scheduleFleetRender(state.snapshot, true);
        } else {
          jumpToPreset('overview');
        }
        markAllTabsDirty();
        renderInspector();
      } else if (state.viewMode === 'fleet') {
        setViewMode('3d');
      }
      return;
    }

    if (e.repeat) return;
    const k = e.key.toLowerCase();
    if (k === 'r' || k === '1') jumpToPreset('overview');
    else if (k === '2') jumpToPreset('desks');
    else if (k === '3') jumpToPreset('server');
    else if (k === '4') jumpToPreset('holo');
    else if (k === '5') jumpToPreset('lounge');
    else if (k === '6') jumpToPreset('pods');
    else if (k === '7') jumpToPreset('terrace');
    else if (k === '8') jumpToPreset('garden');
    else if (k === '9') jumpToPreset('archive');
    else if (k === 'g') setViewMode(state.viewMode === 'fleet' ? '3d' : 'fleet');
    else if (k === 'h') setHideIdleSubs(!state.hideIdleSubs);
    else if (k === 'v') togglePovSelected();
    else if (k === 'l') toggleStudioTheme();
    else if (e.shiftKey && k === 'n') { e.preventDefault(); openSpawnModal(document.activeElement); }
    else if (k === 'p') openPlaybooksModal(document.activeElement);
    else if (k === 'n') toggleLabelMode();
    else if (k === 'b') toggleBackdropMode();
    else if (k === 'd' || k === 't') toggleDirectorTour();
    else if (k === 'f') toggleFollowSelected();
    else if (k === 's') captureStudioPNG();
    else if (k === 'o') toggleAutoOrbit();
    else if (k === 'y') toggleReplayMode();
    else if (k === 'a') openOpsModal('alerts', document.activeElement);
    else if (k === 'm') { sound.toggle(); syncAudioUI(); }
    else if (k === 'i' || k === ']') { setDrawerOpen(!state.drawerOpen); syncCameraModesUI(); }
    else if (e.key === '?') els.shortcutsBtn?.click();
  });

  const wireTablistKeys = (containerSel, btnSel) => {
    document.querySelectorAll(containerSel).forEach((container) => {
      container.addEventListener('keydown', (e) => {
        if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
        e.preventDefault();
        const btns = Array.from(container.querySelectorAll(btnSel));
        if (!btns.length) return;
        const idx = btns.findIndex((b) => b.classList.contains('active'));
        const next = btns[(idx + (e.key === 'ArrowRight' ? 1 : -1) + btns.length) % btns.length];
        if (next) {
          next.click();
          next.focus();
        }
      });
    });
  };
  wireTablistKeys('.inspector-tabs', '.tab-btn');
  wireTablistKeys('#hooksModal .modal-tabs', '.modal-tab');
  wireTablistKeys('#opsModal .modal-tabs, #opsModal .ops-tabs', '.ops-tab');

  document.querySelectorAll('.tab-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      setInspectorTab(btn.dataset.tab || 'activity');
    });
  });

  els.rosterSearch?.addEventListener('input', (e) => {
    state.rosterQuery = e.target.value;
    state.dirtyTabs.roster = true;
    renderRosterTab(state.snapshot?.agents || []);
  });

  els.hooksModalBtn?.addEventListener('click', () => openHooksModal(els.hooksModalBtn));
  els.emptyHooksBtn?.addEventListener('click', () => openHooksModal(els.emptyHooksBtn));
  els.closeHooksModal?.addEventListener('click', closeHooksModal);
  els.hooksModal?.addEventListener('click', (e) => {
    if (e.target === els.hooksModal) closeHooksModal();
  });

  els.hooksModal?.querySelectorAll('.modal-tab').forEach((btn) => {
    btn.addEventListener('click', () => {
      els.hooksModal.querySelectorAll('.modal-tab').forEach((b) => {
        b.classList.remove('active');
        b.setAttribute('aria-selected', 'false');
        b.tabIndex = -1;
      });
      els.hooksModal.querySelectorAll('.mtab-pane').forEach((p) => p.classList.remove('active'));
      btn.classList.add('active');
      btn.setAttribute('aria-selected', 'true');
      btn.tabIndex = 0;
      document.getElementById(`mtab-${btn.dataset.mtab}`)?.classList.add('active');
    });
  });

  document.querySelectorAll('.copy-btn, [data-copy]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const target = document.getElementById(btn.dataset.copy);
      if (!target) return;
      if (!btn.dataset.origLabel) btn.dataset.origLabel = btn.textContent;
      clearTimeout(btn._copyTimer);
      const ok = await copyText(target.textContent);
      btn.textContent = ok ? 'Copied ✓' : 'Copy failed';
      btn._copyTimer = setTimeout(() => { btn.textContent = btn.dataset.origLabel; }, 1400);
    });
  });

  document.querySelectorAll('.test-event-btn').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const spec = TEST_PRESETS[btn.dataset.testPreset];
      if (!spec || btn.disabled) return;
      const payloads = Array.isArray(spec) ? spec : [spec];
      btn.disabled = true;
      try {
        for (const payload of payloads) {
          const res = await fetch('/api/events', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload),
          });
          if (!res.ok) throw new Error(`HTTP ${res.status}`);
        }
        const first = payloads[0];
        if (els.testEventResult) {
          els.testEventResult.classList.remove('error');
          els.testEventResult.textContent = payloads.length > 1
            ? `✓ Dispatched ${payloads.length} colliding edits → 3D Conflict Lightning Arc active!`
            : `✓ Moved ${first.agent_name} → ${first.is_subagent ? 'Subagent Pod Lab' : (STATE_META[first.state]?.zone || first.state)}`;
        }
      } catch (err) {
        if (els.testEventResult) {
          els.testEventResult.classList.add('error');
          els.testEventResult.textContent = `✕ ${err.message}`;
        }
      } finally {
        btn.disabled = false;
      }
    });
  });

  document.addEventListener('visibilitychange', () => {
    sound._syncOutdoorAmbience();
    if (document.visibilityState === 'visible') {
      fetchInitialSnapshot();
      if (!state.connected || state.eventSource?.readyState === EventSource.CLOSED) {
        connectStream();
      }
    }
  });
  window.addEventListener('beforeunload', () => {
    if (state.eventSource) state.eventSource.close();
  });
}

// --- Utils ---

function esc(str) {
  return String(str ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function formatUSD(v) {
  if (!v || v < 0.005) return '$0.00';
  return `$${v.toFixed(2)}`;
}

function formatEventType(t) {
  switch (t) {
    case 'file_edit': return 'EDIT';
    case 'file_read': return 'READ';
    case 'command':   return 'CMD';
    case 'thinking':  return 'THINK';
    case 'error':     return 'ERR';
    case 'tool_call': return 'TOOL';
    default:          return 'INFO';
  }
}

function formatEventVerb(t) {
  switch (t) {
    case 'file_edit': return 'Edit';
    case 'file_read': return 'Read';
    case 'command':   return 'Run';
    case 'thinking':  return 'Think';
    case 'error':     return 'Error';
    case 'tool_call': return 'Tool';
    default:          return 'Info';
  }
}

function formatAlertKind(kind) {
  switch (String(kind || '').toLowerCase()) {
    case 'stuck_loop': return 'Stuck Loop';
    case 'agent_budget': return 'Agent Budget';
    case 'fleet_budget':
    case 'budget_exceeded': return 'Budget Cap';
    case 'context_high': return 'High Context';
    case 'conflict':
    case 'file_conflict': return 'File Collision';
    case 'waiting': return 'Waiting for Input';
    case 'error': return 'Agent Error';
    default: return kind ? String(kind).replaceAll('_', ' ') : 'Alert';
  }
}

function formatClockTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  const ts = d.getTime();
  if (!Number.isFinite(ts) || ts <= 0) return '';
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  return `${hh}:${mm}`;
}

function formatClockSeconds(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  const ts = d.getTime();
  if (!Number.isFinite(ts) || ts <= 0) return '';
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss}`;
}

function timeAgo(iso) {
  if (!iso) return '';
  const ts = new Date(iso).getTime();
  if (!Number.isFinite(ts) || ts <= 0) return '';
  const diff = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diff < 5) return 'just now';
  if (diff < 60) return `${diff}s ago`;
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  return `${Math.floor(diff / 3600)}h ago`;
}

function formatDuration(iso) {
  if (!iso) return '—';
  const ts = new Date(iso).getTime();
  if (!Number.isFinite(ts) || ts <= 0) return '—';
  const sec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  const m = Math.floor(sec / 60);
  const h = Math.floor(m / 60);
  if (h > 0) return `${h}h ${m % 60}m`;
  if (m > 0) return `${m}m ${sec % 60}s`;
  return `${sec}s`;
}

// Boot
bindUI();
connectStream();
fetchManagedRuns(true);
setTimeout(() => {
  if (!state.snapshot) fetchInitialSnapshot();
}, 600);

setInterval(() => {
  if (state.snapshot) {
    if (throughput.advanceBuckets()) refreshSparklineOnly();
    refreshRelativeTimes();
  }
}, 3000);
