import * as THREE from '../vendor/three.module.min.js';

// ============================================================================
// Agents View — 6-Room Architectural Isometric 3D Studio Engine
// Dieter Rams Chalk Ivory / Warm Obsidian / Warm Espresso + Panoramic Garden
// Scales smoothly from 1 to 260 simultaneous agents at 60 FPS (GPU-instanced)
// ============================================================================

export const KIND_THEME = {
  claude:      { label: 'CLD', name: 'Claude Code', color: '#d06b4b', hex: 0xd06b4b, accentHex: 0xe88b65, bg: 'rgba(208,107,75,0.14)' },
  codex:       { label: 'CDX', name: 'Codex CLI',   color: '#7e9c8b', hex: 0x7e9c8b, accentHex: 0x5ca68c, bg: 'rgba(126,156,139,0.14)' },
  antigravity: { label: 'AGY', name: 'Antigravity', color: '#5c7fa8', hex: 0x5c7fa8, accentHex: 0x4cc9ff, bg: 'rgba(92,127,168,0.18)' },
  gemini:      { label: 'GEM', name: 'Gemini CLI',  color: '#8e84c2', hex: 0x8e84c2, accentHex: 0x9c90e0, bg: 'rgba(142,132,194,0.16)' },
  opencode:    { label: 'OPC', name: 'OpenCode',    color: '#c99242', hex: 0xc99242, accentHex: 0xe8ad44, bg: 'rgba(201,146,66,0.16)' },
  aider:       { label: 'AID', name: 'Aider',       color: '#559194', hex: 0x559194, accentHex: 0x2bb6b0, bg: 'rgba(85,145,148,0.15)' },
  cursor:      { label: 'CUR', name: 'Cursor',      color: '#484e58', hex: 0x484e58, accentHex: 0x60a5fa, bg: 'rgba(72,78,88,0.20)' },
  windsurf:    { label: 'WND', name: 'Windsurf',    color: '#6ba897', hex: 0x6ba897, accentHex: 0x10b981, bg: 'rgba(107,168,151,0.15)' },
  copilot:     { label: 'CPL', name: 'Copilot CLI', color: '#b57482', hex: 0xb57482, accentHex: 0xf43f5e, bg: 'rgba(181,116,130,0.16)' },
  custom:      { label: 'AGT', name: 'Custom',      color: '#7b96a6', hex: 0x7b96a6, accentHex: 0x56b4b8, bg: 'rgba(123,150,166,0.15)' },
};

export const STATE_META = {
  coding:      { label: 'Coding',      short: 'CODING', color: '#6ba3f7', hex: 0x6ba3f7, eyeHex: 0xfffdf8, zone: 'Coding Studio',   preset: 'desks' },
  running_cmd: { label: 'Running Cmd', short: 'EXEC',   color: '#4db896', hex: 0x4db896, eyeHex: 0x4ade80, zone: 'Server Vault',    preset: 'server' },
  thinking:    { label: 'Thinking',    short: 'THINK',  color: '#a389e0', hex: 0xa389e0, eyeHex: 0xc4b5fd, zone: 'Hologram Room',   preset: 'holo' },
  reading:     { label: 'Reading',     short: 'READ',   color: '#67c3d6', hex: 0x67c3d6, eyeHex: 0x7dd3fc, zone: 'Archive Gallery', preset: 'archive' },
  waiting:     { label: 'Waiting',     short: 'WAIT',   color: '#e5a93c', hex: 0xe5a93c, eyeHex: 0xf59e0b, zone: 'Needs Input',     preset: 'desks' },
  error:       { label: 'Error',       short: 'ERROR',  color: '#e06c75', hex: 0xe06c75, eyeHex: 0xef4444, zone: 'Alert',           preset: 'desks' },
  idle:        { label: 'Idle',        short: 'IDLE',   color: '#7f8c9f', hex: 0x7f8c9f, eyeHex: 0x7d8594, zone: 'Espresso Lounge', preset: 'lounge' },
};

export function isActiveState(state) {
  return state === 'coding' || state === 'running_cmd' || state === 'thinking' || state === 'reading' || state === 'waiting';
}

export function formatCompact(n) {
  if (!n || n < 0) return '0';
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + 'M';
  if (n >= 1_000) return (n / 1_000).toFixed(1) + 'k';
  return String(n);
}

// True Architectural Isometric Camera Presets (Calibrated to each of the 6 rooms + Courtyard Garden)
export const CAMERA_PRESETS = {
  overview: { theta: 0.25 * Math.PI, phi: 0.305 * Math.PI, frustum: 13.8, lookAt: [ 0.0,  0.75, -0.30 ] },
  desks:    { theta: 0.25 * Math.PI, phi: 0.312 * Math.PI, frustum:  7.4, lookAt: [ 0.4,  0.75,  3.40 ] },
  pods:     { theta: 0.24 * Math.PI, phi: 0.305 * Math.PI, frustum:  7.2, lookAt: [ 5.2,  1.05,  2.50 ] },
  server:   { theta: 0.27 * Math.PI, phi: 0.312 * Math.PI, frustum:  6.8, lookAt: [-5.0,  0.95, -3.80 ] },
  holo:     { theta: 0.25 * Math.PI, phi: 0.295 * Math.PI, frustum:  6.4, lookAt: [ 0.1,  0.95, -1.35 ] },
  lounge:   { theta: 0.26 * Math.PI, phi: 0.315 * Math.PI, frustum:  6.8, lookAt: [-5.0,  0.80,  3.60 ] },
  archive:  { theta: 0.23 * Math.PI, phi: 0.312 * Math.PI, frustum:  6.8, lookAt: [ 5.1,  0.95, -4.00 ] },
  terrace:  { theta: 0.24 * Math.PI, phi: 0.315 * Math.PI, frustum:  7.4, lookAt: [ 0.4,  0.70, -7.20 ] },
  garden:   { theta: 0.25 * Math.PI, phi: 0.312 * Math.PI, frustum:  7.4, lookAt: [ 0.4,  0.70, -7.20 ] },
};

const SVG_NS = 'http://www.w3.org/2000/svg';
const MAX_INSTANCES = 260;
const MAX_ARCS = 260;
const ARC_SEGMENTS = 24;
const MAX_CONFLICTS = 32;
const CONFLICT_SEGMENTS = 20;
const CAM_DIST = 54;
const PLINTH_H = 0.28;
const WALL_H = 2.65;
const WALL_THICK = 0.26;
const BAY_SIZE = 4.8;

// Core 6-Room Cutaway HQ Footprint (14.4m x 12.8m; x in [-7.2, +7.2], z in [-6.4, +6.4])
const HQ_W = 14.4;
const HQ_D = 12.8;
const HQ_HALF_W = HQ_W * 0.5; // 7.2
const HQ_HALF_D = HQ_D * 0.5; // 6.4

// Room 3 — Coding Studio Wing: 8 Hero Lead Desk Slots (x: -2.2 .. +3.0, z: +1.2 .. +6.0)
// Clean 2x2 central collaborative island + 4 symmetrical perimeter/alcove desks
const HQ_DESK_SLOTS = [
  // Central 2x2 collaborative island (Hero foreground)
  { x: -0.15, z: 2.38, yaw:  Math.PI * 0.5, plant: false, bay: 0 }, // 0: Hero Lead
  { x: -0.15, z: 3.74, yaw:  Math.PI * 0.5, plant: true,  bay: 0 }, // 1: Front-left island
  { x:  0.55, z: 3.74, yaw: -Math.PI * 0.5, plant: false, bay: 0 }, // 2: Front-right island
  { x:  0.55, z: 2.38, yaw: -Math.PI * 0.5, plant: true,  bay: 0 }, // 3: Mid-right island
  // East perimeter desks along Pod Lab glass screen
  { x:  2.70, z: 2.38, yaw:  Math.PI * 0.5, plant: false, bay: 0 }, // 4: East north desk
  { x:  2.70, z: 3.74, yaw:  Math.PI * 0.5, plant: true,  bay: 0 }, // 5: East south desk
  // South studio row facing inward (-Z)
  { x: -0.75, z: 5.22, yaw:  Math.PI,       plant: false, bay: 0 }, // 6: South-west desk
  { x:  1.15, z: 5.22, yaw:  Math.PI,       plant: true,  bay: 0 }, // 7: South-east desk
];

// Room 1 — Glass Server Vault standing spots (running_cmd)
const SERVER_SPOTS = [
  { x: -5.25, z: -5.1, yaw: -Math.PI * 0.5 },
  { x: -5.25, z: -3.9, yaw: -Math.PI * 0.5 },
  { x: -5.25, z: -2.7, yaw: -Math.PI * 0.5 },
  { x: -4.20, z: -4.5, yaw: -Math.PI * 0.5 },
];

// Room 2 — Central Hologram Briefing Room standing spots (thinking)
const HOLO_CENTER = { x: 0.1, z: -1.35 };
const HOLO_SPOTS = [-2.42, -1.16, 0.10, 1.38, 2.66].map((ang) => {
  const x = HOLO_CENTER.x + Math.cos(ang) * 1.52;
  const z = HOLO_CENTER.z + Math.sin(ang) * 1.52;
  return { x, z, yaw: Math.atan2(HOLO_CENTER.x - x, HOLO_CENTER.z - z) };
});

// Room 5 — Archive Gallery standing spots (reading)
const ARCHIVE_SPOTS = [
  { x: 3.9, z: -4.5, yaw: Math.PI },
  { x: 4.9, z: -4.5, yaw: Math.PI },
  { x: 5.9, z: -4.5, yaw: Math.PI },
  { x: 5.0, z: -3.3, yaw: Math.PI },
];

// Room 6 — Espresso Lounge relaxing spots (idle)
const LOUNGE_SPOTS = [
  { x: -4.2, z: 4.5, yaw: -Math.PI * 0.62 },
  { x: -5.5, z: 3.4, yaw:  Math.PI * 0.18 },
  { x: -4.4, z: 2.5, yaw: -Math.PI * 0.72 },
  { x: -5.2, z: 1.8, yaw: -Math.PI * 0.50 },
];

// Room 4 — Subagent Pod Lab docking bay coordinates (facing -X out of the 4 docking pods)
const POD_Z_SLOTS = [0.2, 1.75, 3.3, 4.85];

// Grounded Subagent Pod Lab floor stations (12 collision-free spots facing -X out of the 4 pods)
const POD_LAB_STATIONS = [
  // Column 1: 4 front-of-pod docking stations
  { x: 5.35, z: 0.20, yaw: -Math.PI * 0.5 },
  { x: 5.35, z: 1.75, yaw: -Math.PI * 0.5 },
  { x: 5.35, z: 3.30, yaw: -Math.PI * 0.5 },
  { x: 5.35, z: 4.85, yaw: -Math.PI * 0.5 },
  // Column 2: 4 parallel inner Pod Lab stations
  { x: 4.35, z: 0.20, yaw: -Math.PI * 0.5 },
  { x: 4.35, z: 1.75, yaw: -Math.PI * 0.5 },
  { x: 4.35, z: 3.30, yaw: -Math.PI * 0.5 },
  { x: 4.35, z: 4.85, yaw: -Math.PI * 0.5 },
  // North & South Pod Lab staging row
  { x: 4.85, z: -0.65, yaw: -Math.PI * 0.5 },
  { x: 4.85, z:  5.55, yaw: -Math.PI * 0.5 },
  { x: 3.95, z: -0.65, yaw: -Math.PI * 0.5 },
  { x: 3.95, z:  5.55, yaw: -Math.PI * 0.5 },
];

// 6 Architectural Room Status Annotations anchored to verified 6-Room HQ coordinates
const ROOM_TAG_DEFS = [
  { id: 'server',  name: 'Server Vault',     status: 'Running Cmd', state: 'running_cmd', preset: 'server',  pos: [-5.0, PLINTH_H + 2.35, -5.65] },
  { id: 'holo',    name: 'Hologram Room',    status: 'Thinking',    state: 'thinking',    preset: 'holo',    pos: [ 0.1, PLINTH_H + 2.25, -2.55] },
  { id: 'desks',   name: 'Coding Studio',    status: 'Coding',      state: 'coding',      preset: 'desks',   pos: [ 0.4, PLINTH_H + 0.12,  5.85] },
  { id: 'pods',    name: 'Subagent Pod Lab', status: 'Subagents',   state: 'sub',         preset: 'pods',    pos: [ 5.3, PLINTH_H + 2.20,  5.55] },
  { id: 'archive', name: 'Archive Gallery',  status: 'Reading',     state: 'reading',     preset: 'archive', pos: [ 5.1, PLINTH_H + 2.35, -5.65] },
  { id: 'lounge',  name: 'Espresso Lounge',  status: 'Idle',        state: 'idle',        preset: 'lounge',  pos: [-5.0, PLINTH_H + 0.12,  5.85] },
];

const ROOM_SPOTS = {
  server: SERVER_SPOTS,
  holo: HOLO_SPOTS,
  archive: ARCHIVE_SPOTS,
  lounge: LOUNGE_SPOTS,
};

function desiredRoomForState(state) {
  if (state === 'running_cmd') return 'server';
  if (state === 'thinking') return 'holo';
  if (state === 'reading') return 'archive';
  if (state === 'idle') return 'lounge';
  return 'desk';
}

// Theme color palettes (Day Chalk Ivory is default!)
const STUDIO_THEMES = {
  day: {
    bg: 0xeae6df,
    backdropFloor: 0xeae6df,
    wall: 0xf1ede6,
    wallCap: 0xf8f6f2,
    plinthRim: 0xede9e1,
    oakTint: 0xffffff,
    keyColor: 0xfff8ee,
    keyInt: 1.88,
    hemiSky: 0xffffff,
    hemiGround: 0xd8cbb8,
    hemiInt: 1.18,
    fillColor: 0xf5f0e8,
    fillInt: 0.36,
    exposure: 1.04,
    envInt: 0.62,
    mullionOpacity: 0.22,
    shadowOpacity: 0.28,
    arcCore: 0xf5a680,
    arcEdge: 0xd96e49,
    arcDim: 0xe8a88b,
    campusStone: 0xe1dcd2,
    campusPath: 0xd6cfc3,
    campusPool: 0xb7ccd0,
    campusFoliage: 0x7e9682,
    // Architectural Room Furniture Palette (Chalk Ivory Daylight)
    bronzeFrame: 0x3b3834,
    frostedGlass: 0xe8eef0,
    frostedOpacity: 0.34,
    windowGlass: 0xdbe9ee,
    windowOpacity: 0.16,
    serverChassis: 0x2c3037,
    serverTrim: 0x414752,
    holoTable: 0x473e37,
    holoTableTop: 0x2e2b29,
    holoWire: 0xd67e49,
    holoCore: 0xe8a268,
    podShell: 0x32363e,
    podCradle: 0xeae5dc,
    podStrip: 0xd9734a,
    terrazzo: 0xe4e0d8,
    rugIvory: 0xf2ede4,
    sofaBoucle: 0xf4efe7,
    sofaCushionA: 0xcf7454,
    sofaCushionB: 0x7b9682,
    oakShelf: 0xd4b68c,
    espressoCounter: 0x5c4a3b,
    gardenGravel: 0xdfd9ce,
    gardenStone: 0x8e8a83,
    gardenMoss: 0x738c6d,
    gardenWater: 0x8eaeb4,
    mapleFoliage: 0x6f8d6a,
    mapleAccent: 0x8ba57b,
    lampGlow: 0xffe8c4,
  },
  night: {
    bg: 0x141413,
    backdropFloor: 0x161615,
    wall: 0x292826,
    wallCap: 0x373532,
    plinthRim: 0x262523,
    oakTint: 0xae9070,
    keyColor: 0xffd7ad,
    keyInt: 1.56,
    hemiSky: 0x9aa8bd,
    hemiGround: 0x2e261f,
    hemiInt: 0.74,
    fillColor: 0x6c88b0,
    fillInt: 0.44,
    exposure: 1.02,
    envInt: 0.52,
    mullionOpacity: 0.05,
    shadowOpacity: 0.42,
    arcCore: 0xffb38a,
    arcEdge: 0xe0714a,
    arcDim: 0x8f4e39,
    campusStone: 0x1d1d1b,
    campusPath: 0x262522,
    campusPool: 0x1f343c,
    campusFoliage: 0x364d3e,
    // Architectural Room Furniture Palette (Warm Obsidian Night)
    bronzeFrame: 0x1d1c1b,
    frostedGlass: 0x6f7d87,
    frostedOpacity: 0.24,
    windowGlass: 0x455866,
    windowOpacity: 0.14,
    serverChassis: 0x22252b,
    serverTrim: 0x343a44,
    holoTable: 0x262321,
    holoTableTop: 0x1b1918,
    holoWire: 0xf2a76b,
    holoCore: 0xf09b54,
    podShell: 0x21242a,
    podCradle: 0x343230,
    podStrip: 0xf08456,
    terrazzo: 0x242423,
    rugIvory: 0x33302c,
    sofaBoucle: 0x4f4a43,
    sofaCushionA: 0xb86246,
    sofaCushionB: 0x5c7564,
    oakShelf: 0x8f7354,
    espressoCounter: 0x332a23,
    gardenGravel: 0x2e2c28,
    gardenStone: 0x4c4a46,
    gardenMoss: 0x41573f,
    gardenWater: 0x263f4a,
    mapleFoliage: 0x435e46,
    mapleAccent: 0x557354,
    lampGlow: 0xffd599,
  },
  sunset: {
    bg: 0x1d1815,
    backdropFloor: 0x211b17,
    wall: 0x3b322b,
    wallCap: 0x4d4138,
    plinthRim: 0x352c26,
    oakTint: 0xc99c72,
    keyColor: 0xffba74,
    keyInt: 1.76,
    hemiSky: 0xf0c29e,
    hemiGround: 0x3a2a22,
    hemiInt: 0.82,
    fillColor: 0x8a7599,
    fillInt: 0.38,
    exposure: 1.04,
    envInt: 0.56,
    mullionOpacity: 0.14,
    shadowOpacity: 0.36,
    arcCore: 0xffbc8c,
    arcEdge: 0xe47a50,
    arcDim: 0x9c563d,
    campusStone: 0x27211d,
    campusPath: 0x332b25,
    campusPool: 0x39454c,
    campusFoliage: 0x5a684e,
    // Architectural Room Furniture Palette (Warm Espresso Sunset)
    bronzeFrame: 0x2e2520,
    frostedGlass: 0x9e8c80,
    frostedOpacity: 0.26,
    windowGlass: 0x857165,
    windowOpacity: 0.15,
    serverChassis: 0x2a2524,
    serverTrim: 0x3e3735,
    holoTable: 0x362b24,
    holoTableTop: 0x251f1c,
    holoWire: 0xf59d5e,
    holoCore: 0xeb8d4c,
    podShell: 0x2c2725,
    podCradle: 0x473e37,
    podStrip: 0xf28752,
    terrazzo: 0x312a25,
    rugIvory: 0x453b34,
    sofaBoucle: 0x625449,
    sofaCushionA: 0xc96b48,
    sofaCushionB: 0x6c8064,
    oakShelf: 0xa6815c,
    espressoCounter: 0x423328,
    gardenGravel: 0x3d352e,
    gardenStone: 0x5c524a,
    gardenMoss: 0x5a684a,
    gardenWater: 0x3b4d54,
    mapleFoliage: 0x876a4d,
    mapleAccent: 0xa67c52,
    lampGlow: 0xffd296,
  },
};

const THEME_ORDER = ['day', 'night', 'sunset'];

// --- Reusable Zero-GC Math Helpers ---
const _mat4 = new THREE.Matrix4();
const _mat4B = new THREE.Matrix4();
const _mat4C = new THREE.Matrix4();
const _pos = new THREE.Vector3();
const _quat = new THREE.Quaternion();
const _scale = new THREE.Vector3();
const _euler = new THREE.Euler(0, 0, 0, 'YXZ');
const _colA = new THREE.Color();
const _colB = new THREE.Color();
const _colC = new THREE.Color();

function shortestAngleDelta(from, to) {
  let d = (to - from) % (Math.PI * 2);
  if (d > Math.PI) d -= Math.PI * 2;
  if (d < -Math.PI) d += Math.PI * 2;
  return d;
}

function dampScalar(obj, valKey, velKey, target, omega, dt) {
  const exp = Math.exp(-omega * dt);
  const d = obj[valKey] - target;
  const v = obj[velKey];
  const temp = (v + omega * d) * dt;
  obj[valKey] = target + (d + temp) * exp;
  obj[velKey] = (v - omega * temp) * exp;
}

function dampVec3(cur, target, vel, omega, dt) {
  const exp = Math.exp(-omega * dt);
  let d = cur.x - target.x;
  let temp = (vel.x + omega * d) * dt;
  cur.x = target.x + (d + temp) * exp;
  vel.x = (vel.x - omega * temp) * exp;

  d = cur.y - target.y;
  temp = (vel.y + omega * d) * dt;
  cur.y = target.y + (d + temp) * exp;
  vel.y = (vel.y - omega * temp) * exp;

  d = cur.z - target.z;
  temp = (vel.z + omega * d) * dt;
  cur.z = target.z + (d + temp) * exp;
  vel.z = (vel.z - omega * temp) * exp;
}

function stableHashInt(str) {
  let h = 2166136261;
  const s = String(str || '');
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

function escapeHtml(s) {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function truncate(s, max) {
  const str = String(s || '');
  return str.length > max ? str.slice(0, max - 1) + '…' : str;
}

// --- Clean Non-Indexed BufferGeometry Merger (zero external imports) ---
function mergeGeometries(geos) {
  const normalized = geos.map((g) => {
    const src = g.index ? g.toNonIndexed() : g.clone();
    if (!src.attributes.normal) src.computeVertexNormals();
    if (!src.attributes.uv) {
      const count = src.attributes.position.count;
      src.setAttribute('uv', new THREE.BufferAttribute(new Float32Array(count * 2), 2));
    }
    return src;
  });

  let totalVerts = 0;
  for (const g of normalized) totalVerts += g.attributes.position.count;

  const positions = new Float32Array(totalVerts * 3);
  const normals = new Float32Array(totalVerts * 3);
  const uvs = new Float32Array(totalVerts * 2);

  let offset = 0;
  for (const g of normalized) {
    const pos = g.attributes.position.array;
    const norm = g.attributes.normal.array;
    const uv = g.attributes.uv.array;
    positions.set(pos, offset * 3);
    normals.set(norm, offset * 3);
    uvs.set(uv, offset * 2);
    offset += g.attributes.position.count;
    g.dispose();
  }

  const out = new THREE.BufferGeometry();
  out.setAttribute('position', new THREE.BufferAttribute(positions, 3));
  out.setAttribute('normal', new THREE.BufferAttribute(normals, 3));
  out.setAttribute('uv', new THREE.BufferAttribute(uvs, 2));
  out.computeBoundingSphere();
  return out;
}

function transformedGeo(geo, tx = 0, ty = 0, tz = 0, rx = 0, ry = 0, rz = 0, sx = 1, sy = 1, sz = 1) {
  const m = new THREE.Matrix4().compose(
    new THREE.Vector3(tx, ty, tz),
    new THREE.Quaternion().setFromEuler(new THREE.Euler(rx, ry, rz, 'YXZ')),
    new THREE.Vector3(sx, sy, sz),
  );
  geo.applyMatrix4(m);
  return geo;
}

// Smooth beveled rounded box matching Dieter Rams industrial design language
function createRoundedBoxGeo(w, h, d, r = 0.04, segs = 3) {
  const rr = Math.min(r, w * 0.44, h * 0.44, d * 0.44);
  const bs = rr * 0.52;
  const cr = Math.max(0.002, rr - bs);
  const hw = Math.max(0.002, w / 2 - rr);
  const hh = Math.max(0.002, h / 2 - rr);
  const shape = new THREE.Shape();
  shape.moveTo(-hw, -hh - cr);
  shape.lineTo(hw, -hh - cr);
  shape.quadraticCurveTo(hw + cr, -hh - cr, hw + cr, -hh);
  shape.lineTo(hw + cr, hh);
  shape.quadraticCurveTo(hw + cr, hh + cr, hw, hh + cr);
  shape.lineTo(-hw, hh + cr);
  shape.quadraticCurveTo(-hw - cr, hh + cr, -hw - cr, hh);
  shape.lineTo(-hw - cr, -hh);
  shape.quadraticCurveTo(-hw - cr, -hh - cr, -hw, -hh - cr);

  const extrudeDepth = Math.max(0.004, d - bs * 2);
  const geo = new THREE.ExtrudeGeometry(shape, {
    depth: extrudeDepth,
    bevelEnabled: true,
    bevelSegments: segs,
    steps: 1,
    bevelSize: bs,
    bevelThickness: bs,
    curveSegments: segs + 2,
  });
  geo.center();
  return geo;
}

// ============================================================================
// Procedural Architectural Textures (Zero external image files!)
// ============================================================================

function createOakFloorTexture(repeatX = 1, repeatY = 1, withWallAO = true) {
  const size = 1024;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');

  // Warm sunlit natural European white-oak base
  ctx.fillStyle = '#d9be98';
  ctx.fillRect(0, 0, size, size);

  const plankCols = 16;
  const plankW = size / plankCols;
  const rng = (seed) => {
    const x = Math.sin(seed * 127.1 + 311.7) * 43758.5453;
    return x - Math.floor(x);
  };

  for (let c = 0; c < plankCols; c++) {
    const x0 = c * plankW;
    let y = -Math.floor(rng(c + 11) * 180);
    let rowIdx = 0;
    while (y < size) {
      const h = 210 + Math.floor(rng(c * 31 + rowIdx * 17) * 190);
      const tone = (rng(c * 53 + rowIdx * 29) - 0.5) * 18;
      const r = Math.min(242, Math.max(182, Math.round(218 + tone)));
      const g = Math.min(218, Math.max(154, Math.round(189 + tone * 0.88)));
      const b = Math.min(182, Math.max(122, Math.round(150 + tone * 0.72)));

      ctx.fillStyle = `rgb(${r},${g},${b})`;
      ctx.fillRect(x0, y, plankW, h);

      // Subtle wood grain fibers along plank length
      for (let f = 0; f < 10; f++) {
        const fx = x0 + 3 + rng(c * 71 + rowIdx * 19 + f) * (plankW - 6);
        const alpha = 0.04 + rng(f * 13 + c) * 0.055;
        ctx.strokeStyle = f % 2 === 0 ? `rgba(128,94,58,${alpha})` : `rgba(248,236,216,${alpha * 0.7})`;
        ctx.lineWidth = 1 + rng(f + c) * 1.4;
        ctx.beginPath();
        ctx.moveTo(fx, Math.max(0, y));
        ctx.bezierCurveTo(
          fx + (rng(f + 3) - 0.5) * 3.5, y + h * 0.33,
          fx + (rng(f + 7) - 0.5) * 3.5, y + h * 0.66,
          fx, Math.min(size, y + h),
        );
        ctx.stroke();
      }

      // Crisp hairline plank seams
      ctx.strokeStyle = 'rgba(116, 86, 54, 0.22)';
      ctx.lineWidth = 1.2;
      ctx.strokeRect(x0 + 0.5, y + 0.5, plankW - 1, h - 1);

      y += h;
      rowIdx++;
    }
  }

  // Baked architectural wall-edge soft ambient occlusion along -X (left) and -Z (top) walls
  if (withWallAO) {
    const aoLeft = ctx.createLinearGradient(0, 0, size * 0.11, 0);
    aoLeft.addColorStop(0, 'rgba(64, 46, 30, 0.30)');
    aoLeft.addColorStop(0.35, 'rgba(64, 46, 30, 0.09)');
    aoLeft.addColorStop(1, 'rgba(64, 46, 30, 0.0)');
    ctx.fillStyle = aoLeft;
    ctx.fillRect(0, 0, size * 0.13, size);

    const aoTop = ctx.createLinearGradient(0, 0, 0, size * 0.11);
    aoTop.addColorStop(0, 'rgba(64, 46, 30, 0.26)');
    aoTop.addColorStop(0.35, 'rgba(64, 46, 30, 0.08)');
    aoTop.addColorStop(1, 'rgba(64, 46, 30, 0.0)');
    ctx.fillStyle = aoTop;
    ctx.fillRect(0, 0, size, size * 0.13);
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.wrapS = THREE.RepeatWrapping;
  tex.wrapT = THREE.RepeatWrapping;
  tex.repeat.set(repeatX, repeatY);
  tex.anisotropy = 8;
  return tex;
}

function createDeskOakTexture() {
  const canvas = document.createElement('canvas');
  canvas.width = 256;
  canvas.height = 128;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#d7ba92';
  ctx.fillRect(0, 0, 256, 128);
  for (let i = 0; i < 48; i++) {
    const y = (i / 48) * 128;
    ctx.fillStyle = i % 3 === 0 ? 'rgba(130,96,60,0.06)' : 'rgba(255,244,225,0.05)';
    ctx.fillRect(0, y, 256, 1.8);
  }
  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

function createZenGravelTexture() {
  const size = 512;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');

  ctx.fillStyle = '#e2dcd2';
  ctx.fillRect(0, 0, size, size);

  // Serene parallel zen rake grooves
  for (let y = 0; y < size; y += 10) {
    ctx.fillStyle = 'rgba(110, 102, 92, 0.09)';
    ctx.fillRect(0, y, size, 3);
    ctx.fillStyle = 'rgba(255, 252, 246, 0.14)';
    ctx.fillRect(0, y + 3, size, 2.5);
  }

  // Fine mineral gravel grain speckles
  const rng = (s) => {
    const v = Math.sin(s * 91.7 + 17.3) * 43758.5453;
    return v - Math.floor(v);
  };
  for (let i = 0; i < 2400; i++) {
    const gx = rng(i * 3.1) * size;
    const gy = rng(i * 5.7) * size;
    const r = 0.8 + rng(i * 9.3) * 1.4;
    ctx.fillStyle = i % 3 === 0 ? 'rgba(120, 112, 102, 0.14)' : 'rgba(250, 246, 238, 0.16)';
    ctx.fillRect(gx, gy, r, r);
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.wrapS = THREE.RepeatWrapping;
  tex.wrapT = THREE.RepeatWrapping;
  tex.repeat.set(2, 1.2);
  tex.anisotropy = 4;
  return tex;
}

function createCodeMonitorTexture() {
  const canvas = document.createElement('canvas');
  canvas.width = 256;
  canvas.height = 160;
  const ctx = canvas.getContext('2d');

  ctx.fillStyle = '#181c24';
  ctx.fillRect(0, 0, 256, 160);
  ctx.fillStyle = '#1f242f';
  ctx.fillRect(0, 0, 256, 18);
  ctx.fillStyle = '#141820';
  ctx.fillRect(0, 18, 36, 142);

  ctx.fillStyle = '#d06b4b';
  ctx.beginPath(); ctx.arc(10, 9, 2.5, 0, Math.PI * 2); ctx.fill();
  ctx.fillStyle = '#d99b38';
  ctx.beginPath(); ctx.arc(19, 9, 2.5, 0, Math.PI * 2); ctx.fill();
  ctx.fillStyle = '#6f9686';
  ctx.beginPath(); ctx.arc(28, 9, 2.5, 0, Math.PI * 2); ctx.fill();

  for (let i = 0; i < 9; i++) {
    ctx.fillStyle = i === 2 ? 'rgba(208,107,75,0.55)' : 'rgba(148,163,184,0.22)';
    ctx.fillRect(6, 28 + i * 12, 16 + ((i * 7) % 10), 4);
  }

  const palette = ['#e88b65', '#7dd3fc', '#c4b5fd', '#86efac', '#e2e8f0', '#fcd34d'];
  for (let line = 0; line < 13; line++) {
    const y = 27 + line * 9.5;
    const indent = ((line === 1 || line === 2 || line === 3 || line === 6 || line === 7 || line === 10) ? 14 : 0)
      + ((line === 2 || line === 7) ? 12 : 0);
    let x = 46 + indent;
    const segs = 2 + (line % 3);
    for (let s = 0; s < segs; s++) {
      const w = 16 + ((line * 19 + s * 23) % 38);
      if (x + w > 244) break;
      ctx.fillStyle = palette[(line + s * 2) % palette.length];
      ctx.globalAlpha = s === 0 ? 0.85 : 0.62;
      ctx.fillRect(x, y, w, 3.6);
      x += w + 6;
    }
  }
  ctx.globalAlpha = 1;

  ctx.fillStyle = '#252c3a';
  ctx.fillRect(0, 148, 256, 12);
  ctx.fillStyle = '#d06b4b';
  ctx.fillRect(0, 148, 42, 12);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

// Soft radial ambient monitor light wash cast onto oak desktop surface
function createDeskWashTexture() {
  const size = 128;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');

  ctx.clearRect(0, 0, size, size);
  const grad = ctx.createRadialGradient(size * 0.5, size * 0.62, size * 0.04, size * 0.5, size * 0.54, size * 0.48);
  grad.addColorStop(0.0, 'rgba(255,255,255,1.0)');
  grad.addColorStop(0.42, 'rgba(255,255,255,0.58)');
  grad.addColorStop(0.76, 'rgba(255,255,255,0.16)');
  grad.addColorStop(1.0, 'rgba(255,255,255,0.0)');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, size, size);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

// Soft diagonal sunlit window-mullion pattern cast across outer studio floor
function createWindowMullionTexture() {
  const size = 1024;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');

  ctx.clearRect(0, 0, size, size);
  ctx.save();
  ctx.translate(size * 0.5, size * 0.5);
  ctx.rotate(-0.62);
  ctx.translate(-size * 0.5, -size * 0.5);

  const bands = [
    { x: -120, w: 190, alpha: 0.42 },
    { x: 185,  w: 115, alpha: 0.34 },
    { x: 430,  w: 200, alpha: 0.38 },
    { x: 750,  w: 130, alpha: 0.32 },
    { x: 980,  w: 170, alpha: 0.28 },
  ];
  for (const b of bands) {
    const grad = ctx.createLinearGradient(b.x, 0, b.x + b.w, 0);
    grad.addColorStop(0.0, 'rgba(130, 118, 104, 0)');
    grad.addColorStop(0.22, `rgba(130, 118, 104, ${b.alpha})`);
    grad.addColorStop(0.78, `rgba(130, 118, 104, ${b.alpha})`);
    grad.addColorStop(1.0, 'rgba(130, 118, 104, 0)');
    ctx.fillStyle = grad;
    ctx.fillRect(b.x, -300, b.w, size + 600);
  }

  const crossGrad = ctx.createLinearGradient(0, 320, 0, 440);
  crossGrad.addColorStop(0, 'rgba(130, 118, 104, 0)');
  crossGrad.addColorStop(0.3, 'rgba(130, 118, 104, 0.28)');
  crossGrad.addColorStop(0.7, 'rgba(130, 118, 104, 0.28)');
  crossGrad.addColorStop(1, 'rgba(130, 118, 104, 0)');
  ctx.fillStyle = crossGrad;
  ctx.fillRect(-300, 320, size + 600, 120);
  ctx.restore();

  ctx.globalCompositeOperation = 'destination-in';
  const rad = ctx.createRadialGradient(size * 0.36, size * 0.42, size * 0.08, size * 0.5, size * 0.5, size * 0.50);
  rad.addColorStop(0, 'rgba(255,255,255,1)');
  rad.addColorStop(0.68, 'rgba(255,255,255,0.65)');
  rad.addColorStop(1, 'rgba(255,255,255,0)');
  ctx.fillStyle = rad;
  ctx.fillRect(0, 0, size, size);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

// Soft feathered contact shadow under the elevated studio plinth
function createPlinthShadowTexture() {
  const size = 512;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');

  ctx.clearRect(0, 0, size, size);
  const drawRoundedRect = (x, y, w, h, r) => {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.lineTo(x + w - r, y);
    ctx.quadraticCurveTo(x + w, y, x + w, y + r);
    ctx.lineTo(x + w, y + h - r);
    ctx.quadraticCurveTo(x + w, y + h, x + w - r, y + h);
    ctx.lineTo(x + r, y + h);
    ctx.quadraticCurveTo(x, y + h, x, y + h - r);
    ctx.lineTo(x, y + r);
    ctx.quadraticCurveTo(x, y, x + r, y);
    ctx.closePath();
  };

  const layers = [
    { inset: 46, blur: 32, alpha: 0.14 },
    { inset: 58, blur: 20, alpha: 0.18 },
    { inset: 70, blur: 10, alpha: 0.22 },
  ];
  for (const l of layers) {
    ctx.save();
    ctx.filter = `blur(${l.blur}px)`;
    ctx.fillStyle = `rgba(60, 48, 36, ${l.alpha})`;
    drawRoundedRect(l.inset, l.inset, size - l.inset * 2, size - l.inset * 2, 16);
    ctx.fill();
    ctx.restore();
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

// Procedural softbox studio PMREM environment map
function buildStudioEnvMap(renderer) {
  const pmrem = new THREE.PMREMGenerator(renderer);
  const envScene = new THREE.Scene();
  envScene.background = new THREE.Color(0xeae5dc);

  const panelGeo = new THREE.PlaneGeometry(14, 10);
  const topPanel = new THREE.Mesh(panelGeo, new THREE.MeshBasicMaterial({ color: 0xffffff, side: THREE.DoubleSide }));
  topPanel.position.set(0, 9, 0);
  topPanel.rotation.x = Math.PI / 2;
  envScene.add(topPanel);

  const keyPanel = new THREE.Mesh(panelGeo, new THREE.MeshBasicMaterial({ color: 0xfff5e4, side: THREE.DoubleSide }));
  keyPanel.position.set(-10, 5, 4);
  keyPanel.lookAt(0, 0, 0);
  envScene.add(keyPanel);

  const fillPanel = new THREE.Mesh(panelGeo, new THREE.MeshBasicMaterial({ color: 0xe6edf5, side: THREE.DoubleSide }));
  fillPanel.position.set(10, 4, -6);
  fillPanel.lookAt(0, 0, 0);
  envScene.add(fillPanel);

  const bouncePanel = new THREE.Mesh(new THREE.PlaneGeometry(24, 24), new THREE.MeshBasicMaterial({ color: 0xd9c7b0, side: THREE.DoubleSide }));
  bouncePanel.position.set(0, -6, 0);
  bouncePanel.rotation.x = -Math.PI / 2;
  envScene.add(bouncePanel);

  const rt = pmrem.fromScene(envScene, 0.04);
  panelGeo.dispose();
  bouncePanel.geometry.dispose();
  topPanel.material.dispose();
  keyPanel.material.dispose();
  fillPanel.material.dispose();
  bouncePanel.material.dispose();
  pmrem.dispose();
  return rt;
}

// ============================================================================
// Modular Instanced Geometry Builders (Dieter Rams Robots, Desks, Chairs, Drones)
// ============================================================================

function buildStudioGeometries() {
  // 1. Minimalist Oak Desk (origin at floor center beneath desk, desk faces +Z)
  const deskTopGeo = transformedGeo(createRoundedBoxGeo(1.16, 0.044, 0.58, 0.012, 2), 0, 0.72, 0);

  const deskMetalGeo = mergeGeometries([
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.013, 0.70, 10), -0.52, 0.35, -0.23),
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.013, 0.70, 10),  0.52, 0.35, -0.23),
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.013, 0.70, 10), -0.52, 0.35,  0.23),
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.013, 0.70, 10),  0.52, 0.35,  0.23),
    transformedGeo(createRoundedBoxGeo(0.18, 0.012, 0.13, 0.005, 1), 0, 0.748, 0.14),
    transformedGeo(new THREE.BoxGeometry(0.045, 0.16, 0.018), 0, 0.83, 0.18, -0.14),
  ]);

  const deskHardwareGeo = mergeGeometries([
    transformedGeo(createRoundedBoxGeo(0.56, 0.34, 0.024, 0.008, 2), 0, 1.00, 0.16, 0.05),
    transformedGeo(createRoundedBoxGeo(0.30, 0.012, 0.11, 0.004, 1), -0.04, 0.748, -0.11),
    transformedGeo(createRoundedBoxGeo(0.055, 0.014, 0.085, 0.006, 1), 0.19, 0.749, -0.11),
  ]);

  const monitorScreenGeo = transformedGeo(new THREE.PlaneGeometry(0.525, 0.305), 0, 1.00, 0.1465, -0.05, Math.PI, 0);

  // Reactive top status accent strip flush across monitor screen header + tiny bottom-bezel LED + subtle top-rim pip
  const monitorStatusBarGeo = transformedGeo(
    mergeGeometries([
      transformedGeo(new THREE.PlaneGeometry(0.525, 0.018), 0, 0.1435, 0.0014),
      transformedGeo(new THREE.PlaneGeometry(0.056, 0.007), 0, -0.1615, 0.0012),
      transformedGeo(new THREE.BoxGeometry(0.32, 0.006, 0.009), 0, 0.170, -0.0135),
    ]),
    0, 1.00, 0.1465, -0.05, Math.PI, 0,
  );

  // Subtle ambient monitor status wash resting flush on the oak desktop right in front of the monitor
  const deskStatusWashGeo = transformedGeo(new THREE.PlaneGeometry(0.68, 0.36), 0, 0.7438, -0.01, -Math.PI / 2, 0, 0);

  const plantPotGeo = transformedGeo(new THREE.CylinderGeometry(0.055, 0.042, 0.095, 12), 0.44, 0.79, 0.14);
  const plantFoliageGeo = mergeGeometries([
    transformedGeo(new THREE.SphereGeometry(0.055, 10, 8), 0.44, 0.86, 0.14, 0, 0, 0, 1.0, 1.15, 1.0),
    transformedGeo(new THREE.SphereGeometry(0.042, 8, 8),  0.40, 0.84, 0.16, 0, 0, 0, 1.0, 0.95, 1.0),
    transformedGeo(new THREE.SphereGeometry(0.040, 8, 8),  0.48, 0.85, 0.12, 0, 0, 0, 1.0, 1.05, 1.0),
  ]);

  // 2. Sculpted Matte-Ivory Swivel Chair
  const chairShellGeo = mergeGeometries([
    transformedGeo(createRoundedBoxGeo(0.42, 0.055, 0.40, 0.022, 2), 0, 0.43, 0.01),
    transformedGeo(createRoundedBoxGeo(0.39, 0.33, 0.055, 0.024, 2), 0, 0.64, -0.19, -0.10),
    transformedGeo(new THREE.BoxGeometry(0.11, 0.12, 0.036), 0, 0.47, -0.17, 0.18),
  ]);

  const chairBaseParts = [
    transformedGeo(new THREE.CylinderGeometry(0.022, 0.022, 0.34, 10), 0, 0.24, 0),
    transformedGeo(new THREE.CylinderGeometry(0.042, 0.048, 0.04, 10), 0, 0.08, 0),
  ];
  for (let i = 0; i < 5; i++) {
    const ang = (i / 5) * Math.PI * 2;
    const lx = Math.sin(ang) * 0.13;
    const lz = Math.cos(ang) * 0.13;
    chairBaseParts.push(
      transformedGeo(new THREE.BoxGeometry(0.024, 0.020, 0.24), lx, 0.065, lz, 0, ang, 0),
      transformedGeo(new THREE.CylinderGeometry(0.020, 0.020, 0.018, 8), Math.sin(ang) * 0.23, 0.022, Math.cos(ang) * 0.23, 0, 0, Math.PI / 2),
    );
  }
  const chairBaseGeo = mergeGeometries(chairBaseParts);

  // ==========================================================================
  // 3. Precision Industrial Mechanical Lead Robot Assemblies (faces +Z)
  //    4-Layer CMF: Brand Ceramic Shell / Warm Porcelain Cowl /
  //    Dark Gunmetal Endoskeleton / Brushed Champagne-Brass Servo Hardware
  // ==========================================================================

  // --- 3A. Shared Torso + Dorsal Compute Backpack (origin y=0 floor ref, torso y~0.49..0.89) ---
  const robotTorsoShellGeo = mergeGeometries([
    // Tapered sculpted armored chest cuirass (broad upper chest, slimmer angled abdomen)
    transformedGeo(createRoundedBoxGeo(0.30, 0.22, 0.20, 0.048, 2), 0, 0.76, 0.005),
    transformedGeo(createRoundedBoxGeo(0.21, 0.13, 0.16, 0.036, 2), 0, 0.61, 0.012, 0.06, 0, 0),
    // Beveled shoulder armor pauldrons (±0.165)
    transformedGeo(createRoundedBoxGeo(0.078, 0.095, 0.145, 0.024, 2), -0.165, 0.835, 0.0, 0, 0,  0.22),
    transformedGeo(createRoundedBoxGeo(0.078, 0.095, 0.145, 0.024, 2),  0.165, 0.835, 0.0, 0, 0, -0.22),
    // Recessed back frame bezel
    transformedGeo(createRoundedBoxGeo(0.245, 0.245, 0.040, 0.018, 1), 0, 0.74, -0.095),
    // Sculpted pelvis armor guards
    transformedGeo(createRoundedBoxGeo(0.23, 0.088, 0.175, 0.028, 2), 0, 0.495, 0.005),
    transformedGeo(createRoundedBoxGeo(0.032, 0.072, 0.130, 0.012, 1), -0.118, 0.495, 0.005, 0, 0,  0.14),
    transformedGeo(createRoundedBoxGeo(0.032, 0.072, 0.130, 0.012, 1),  0.118, 0.495, 0.005, 0, 0, -0.14),
  ]);

  const robotTorsoCowlGeo = mergeGeometries([
    // Crisp contrasting front sternum chest plate
    transformedGeo(createRoundedBoxGeo(0.19, 0.14, 0.034, 0.018, 2), 0, 0.765, 0.102, -0.06, 0, 0),
    // High ergonomic collar rim + rear collar cowling
    transformedGeo(new THREE.CylinderGeometry(0.088, 0.104, 0.042, 16), 0, 0.878, -0.004),
    transformedGeo(createRoundedBoxGeo(0.16, 0.048, 0.090, 0.018, 2), 0, 0.878, -0.055),
    // Dorsal compute backpack outer housing (0.22 x 0.26 x 0.11 at z = -0.145, y = 0.72)
    transformedGeo(createRoundedBoxGeo(0.22, 0.26, 0.11, 0.024, 2), 0, 0.72, -0.145),
    // Circular turbine shroud ring on backpack rear face
    transformedGeo(new THREE.TorusGeometry(0.064, 0.013, 10, 22), 0, 0.72, -0.200),
    // Subtle lower pelvis porcelain apron
    transformedGeo(createRoundedBoxGeo(0.128, 0.052, 0.024, 0.010, 1), 0, 0.502, 0.090),
  ]);

  const torsoFrameParts = [
    // Articulated waist spinal column + vertebral discs
    transformedGeo(new THREE.CylinderGeometry(0.046, 0.052, 0.145, 12), 0, 0.560, -0.008),
    transformedGeo(new THREE.CylinderGeometry(0.068, 0.068, 0.020, 12), 0, 0.568, -0.008),
    transformedGeo(new THREE.CylinderGeometry(0.062, 0.062, 0.018, 12), 0, 0.536, -0.008),
    // 2 angled lateral hydraulic waist piston outer barrels linking torso to pelvis
    transformedGeo(new THREE.CylinderGeometry(0.017, 0.017, 0.072, 8), -0.084, 0.600, 0.014, 0, 0,  0.18),
    transformedGeo(new THREE.CylinderGeometry(0.017, 0.017, 0.072, 8),  0.084, 0.600, 0.014, 0, 0, -0.18),
    // Rear waist stabilizer struts
    transformedGeo(new THREE.CylinderGeometry(0.012, 0.012, 0.128, 8), -0.064, 0.575, -0.064, -0.12, 0,  0.12),
    transformedGeo(new THREE.CylinderGeometry(0.012, 0.012, 0.128, 8),  0.064, 0.575, -0.064, -0.12, 0, -0.12),
    // Exposed shoulder gimbal sockets (±0.165, y = 0.81)
    transformedGeo(new THREE.CylinderGeometry(0.044, 0.044, 0.062, 12), -0.155, 0.81, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.044, 0.044, 0.062, 12),  0.155, 0.81, 0, 0, 0, Math.PI / 2),
    // Hip mechanical axle + socket housings (y = 0.49)
    transformedGeo(new THREE.CylinderGeometry(0.025, 0.025, 0.205, 12), 0, 0.49, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.038, 0.038, 0.040, 12), -0.080, 0.49, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.038, 0.038, 0.040, 12),  0.080, 0.49, 0, 0, 0, Math.PI / 2),
    // Recessed dark dorsal turbine chamber
    transformedGeo(new THREE.CylinderGeometry(0.060, 0.060, 0.016, 18), 0, 0.72, -0.196, Math.PI / 2),
  ];
  // 6 CNC dorsal heatsink cooling fins stacked cleanly across upper backpack crown
  for (let i = 0; i < 6; i++) {
    const fx = -0.068 + i * 0.0272;
    torsoFrameParts.push(
      transformedGeo(new THREE.BoxGeometry(0.007, 0.036, 0.088), fx, 0.858, -0.146),
    );
  }
  // Twin braided curved conduit tubes routing from top of backpack toward neck
  for (const s of [-1, 1]) {
    const curve = new THREE.CatmullRomCurve3([
      new THREE.Vector3(s * 0.062, 0.835, -0.145),
      new THREE.Vector3(s * 0.068, 0.902, -0.118),
      new THREE.Vector3(s * 0.056, 0.910, -0.068),
      new THREE.Vector3(s * 0.046, 0.884, -0.024),
    ]);
    torsoFrameParts.push(new THREE.TubeGeometry(curve, 10, 0.011, 7, false));
  }
  const robotTorsoFrameGeo = mergeGeometries(torsoFrameParts);

  const robotTorsoHardwareGeo = mergeGeometries([
    // Exposed rotary servo actuator drums at both shoulders (±0.17, y = 0.81)
    transformedGeo(new THREE.CylinderGeometry(0.034, 0.034, 0.026, 14), -0.172, 0.81, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.016, 0.016, 0.036, 10), -0.174, 0.81, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.034, 0.034, 0.026, 14),  0.172, 0.81, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.016, 0.016, 0.036, 10),  0.174, 0.81, 0, 0, 0, Math.PI / 2),
    // Exposed rotary servo actuator drums at both hips (±0.095, y = 0.49)
    transformedGeo(new THREE.CylinderGeometry(0.030, 0.030, 0.028, 14), -0.096, 0.49, 0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.030, 0.030, 0.028, 14),  0.096, 0.49, 0, 0, 0, Math.PI / 2),
    // Waist tension ring + lower hydraulic piston rods
    transformedGeo(new THREE.TorusGeometry(0.072, 0.008, 8, 20), 0, 0.568, -0.006, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.009, 0.009, 0.072, 8), -0.094, 0.544, 0.014, 0, 0,  0.18),
    transformedGeo(new THREE.CylinderGeometry(0.009, 0.009, 0.072, 8),  0.094, 0.544, 0.014, 0, 0, -0.18),
    // Neck collar brass trim ring
    transformedGeo(new THREE.TorusGeometry(0.082, 0.006, 8, 20), 0, 0.896, -0.004, Math.PI / 2),
    // Dorsal backpack retaining hex bolts (4 corners)
    transformedGeo(new THREE.CylinderGeometry(0.010, 0.010, 0.014, 6), -0.082, 0.822, -0.200, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.010, 0.010, 0.014, 6),  0.082, 0.822, -0.200, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.010, 0.010, 0.014, 6), -0.082, 0.618, -0.200, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.010, 0.010, 0.014, 6),  0.082, 0.618, -0.200, Math.PI / 2),
    // Chest telemetry bezel frame around sternum LED slot
    transformedGeo(new THREE.BoxGeometry(0.118, 0.006, 0.010), 0, 0.783, 0.118, -0.06, 0, 0),
    transformedGeo(new THREE.BoxGeometry(0.118, 0.006, 0.010), 0, 0.753, 0.120, -0.06, 0, 0),
    transformedGeo(new THREE.BoxGeometry(0.007, 0.034, 0.010), -0.056, 0.768, 0.119, -0.06, 0, 0),
    transformedGeo(new THREE.BoxGeometry(0.007, 0.034, 0.010),  0.056, 0.768, 0.119, -0.06, 0, 0),
  ]);

  const robotTorsoLedGeo = mergeGeometries([
    // Sleek horizontal chest core telemetry status bar inset into sternum plate
    transformedGeo(createRoundedBoxGeo(0.098, 0.017, 0.012, 0.005, 1), 0, 0.768, 0.120, -0.06, 0, 0),
    // Dorsal backpack telemetry bar
    transformedGeo(new THREE.BoxGeometry(0.048, 0.010, 0.008), 0, 0.822, -0.202),
  ]);

  // Animated Spinning Dorsal Cooling Turbine (centered at 0,0,0; spins around local Z)
  const turbineParts = [
    transformedGeo(new THREE.CylinderGeometry(0.017, 0.015, 0.016, 12), 0, 0, 0, Math.PI / 2),
  ];
  for (let i = 0; i < 6; i++) {
    const a = (i / 6) * Math.PI * 2;
    const blade = new THREE.BoxGeometry(0.044, 0.014, 0.004);
    blade.rotateX(0.42);
    blade.translate(0.034, 0, 0);
    blade.rotateZ(a);
    turbineParts.push(blade);
  }
  const robotTurbineGeo = mergeGeometries(turbineParts);

  // --- 3B. Articulated Mechanical Legs: Seated Lower Assembly (origin y=0 floor ref) ---
  const robotSeatedLegsShellGeo = mergeGeometries([
    // Sculpted beveled thigh armor plates (bent cleanly at 90°, knee at z=+0.21, y=0.49)
    transformedGeo(createRoundedBoxGeo(0.082, 0.084, 0.175, 0.022, 2), -0.080, 0.495, 0.110),
    transformedGeo(createRoundedBoxGeo(0.082, 0.084, 0.175, 0.022, 2),  0.080, 0.495, 0.110),
    // Sculpted shin greaves down to y = 0.15
    transformedGeo(createRoundedBoxGeo(0.076, 0.205, 0.082, 0.020, 2), -0.080, 0.315, 0.214),
    transformedGeo(createRoundedBoxGeo(0.076, 0.205, 0.082, 0.020, 2),  0.080, 0.315, 0.214),
  ]);

  const robotSeatedLegsFrameGeo = mergeGeometries([
    // Exposed mechanical knee clevis linkages
    transformedGeo(createRoundedBoxGeo(0.066, 0.072, 0.072, 0.012, 1), -0.080, 0.49, 0.210),
    transformedGeo(createRoundedBoxGeo(0.066, 0.072, 0.072, 0.012, 1),  0.080, 0.49, 0.210),
    // Hydraulic calf damper struts behind shins
    transformedGeo(new THREE.CylinderGeometry(0.014, 0.014, 0.115, 8), -0.080, 0.365, 0.168, 0.08, 0, 0),
    transformedGeo(new THREE.CylinderGeometry(0.014, 0.014, 0.115, 8),  0.080, 0.365, 0.168, 0.08, 0, 0),
    // Ankle joints
    transformedGeo(new THREE.CylinderGeometry(0.026, 0.026, 0.058, 10), -0.080, 0.165, 0.212, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.026, 0.026, 0.058, 10),  0.080, 0.165, 0.212, 0, 0, Math.PI / 2),
    // Dark rubber sole treads
    transformedGeo(createRoundedBoxGeo(0.090, 0.026, 0.152, 0.008, 1), -0.080, 0.118, 0.236),
    transformedGeo(createRoundedBoxGeo(0.090, 0.026, 0.152, 0.008, 1),  0.080, 0.118, 0.236),
  ]);

  const robotSeatedLegsCowlGeo = mergeGeometries([
    // Crisp white ceramic boot-toe fairings (y = 0.14, z = 0.24)
    transformedGeo(createRoundedBoxGeo(0.084, 0.044, 0.125, 0.018, 2), -0.080, 0.146, 0.245),
    transformedGeo(createRoundedBoxGeo(0.084, 0.044, 0.125, 0.018, 2),  0.080, 0.146, 0.245),
    // Porcelain kneecap plates
    transformedGeo(createRoundedBoxGeo(0.058, 0.054, 0.022, 0.010, 1), -0.080, 0.488, 0.248),
    transformedGeo(createRoundedBoxGeo(0.058, 0.054, 0.022, 0.010, 1),  0.080, 0.488, 0.248),
  ]);

  const robotSeatedLegsHardwareGeo = mergeGeometries([
    // Exposed rotary knee servo drums (±0.08, y = 0.49, z = 0.21)
    transformedGeo(new THREE.CylinderGeometry(0.026, 0.026, 0.086, 12), -0.080, 0.49, 0.210, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.026, 0.026, 0.086, 12),  0.080, 0.49, 0.210, 0, 0, Math.PI / 2),
    // Lower calf hydraulic piston inner rods
    transformedGeo(new THREE.CylinderGeometry(0.008, 0.008, 0.115, 8), -0.080, 0.265, 0.175, 0.08, 0, 0),
    transformedGeo(new THREE.CylinderGeometry(0.008, 0.008, 0.115, 8),  0.080, 0.265, 0.175, 0.08, 0, 0),
    // Exposed ankle hinge pins
    transformedGeo(new THREE.CylinderGeometry(0.016, 0.016, 0.082, 10), -0.080, 0.165, 0.212, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.016, 0.016, 0.082, 10),  0.080, 0.165, 0.212, 0, 0, Math.PI / 2),
  ]);

  // --- 3C. Independent Standing/Walking Leg (pivot at hip 0,0,0 -> sole flush at y = -0.49) ---
  const robotLegShellGeo = mergeGeometries([
    // Sculpted thigh armor shell (y = -0.13)
    transformedGeo(createRoundedBoxGeo(0.082, 0.175, 0.088, 0.022, 2), 0, -0.125, 0.004),
    // Sculpted shin greave (y = -0.34)
    transformedGeo(createRoundedBoxGeo(0.076, 0.165, 0.082, 0.020, 2), 0, -0.342, 0.008),
  ]);

  const robotLegFrameGeo = mergeGeometries([
    // Exposed hip-to-knee structural femur shaft
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.022, 0.22, 10), 0, -0.115, 0),
    // Articulated knee joint block (y = -0.24)
    transformedGeo(createRoundedBoxGeo(0.066, 0.068, 0.070, 0.012, 1), 0, -0.240, 0),
    // Lower tibia structural column
    transformedGeo(new THREE.CylinderGeometry(0.020, 0.018, 0.18, 10), 0, -0.345, 0),
    // Upper rear hydraulic calf damper barrel
    transformedGeo(new THREE.CylinderGeometry(0.013, 0.013, 0.105, 8), 0, -0.295, -0.044, 0.08, 0, 0),
    // Ankle clevis (y = -0.44)
    transformedGeo(createRoundedBoxGeo(0.056, 0.044, 0.058, 0.008, 1), 0, -0.442, 0.002),
    // Dark grippy boot sole (bottom flush at -0.478 - 0.012 = -0.490)
    transformedGeo(createRoundedBoxGeo(0.092, 0.024, 0.158, 0.007, 1), 0, -0.478, 0.022),
  ]);

  const robotLegCowlGeo = mergeGeometries([
    // Sleek porcelain boot-toe fairing (y = -0.454, z = +0.028)
    transformedGeo(createRoundedBoxGeo(0.084, 0.040, 0.124, 0.016, 2), 0, -0.454, 0.028),
    // Porcelain kneecap shield
    transformedGeo(createRoundedBoxGeo(0.056, 0.052, 0.020, 0.009, 1), 0, -0.240, 0.040),
  ]);

  const robotLegHardwareGeo = mergeGeometries([
    // Exposed lateral knee rotary servo drum (y = -0.24)
    transformedGeo(new THREE.CylinderGeometry(0.026, 0.026, 0.088, 12), 0, -0.240, 0, 0, 0, Math.PI / 2),
    // Lower calf hydraulic piston inner brass rod
    transformedGeo(new THREE.CylinderGeometry(0.008, 0.008, 0.105, 8), 0, -0.382, -0.037, 0.08, 0, 0),
    // Exposed ankle rotary pin (y = -0.44)
    transformedGeo(new THREE.CylinderGeometry(0.016, 0.016, 0.082, 10), 0, -0.440, 0, 0, 0, Math.PI / 2),
  ]);

  // --- 3D. Sculpted Mechanical Head (origin at head pivot 0,0,0) ---
  const robotHeadShellGeo = mergeGeometries([
    // Sleek sculpted chamfered visor-helmet (0.36 x 0.24 x 0.28)
    transformedGeo(createRoundedBoxGeo(0.355, 0.228, 0.270, 0.056, 3), 0, 0.022, -0.005),
    // Subtle angled brow visor overhang
    transformedGeo(createRoundedBoxGeo(0.320, 0.042, 0.095, 0.016, 2), 0, 0.118, 0.098, 0.18, 0, 0),
    // Sculpted crown ridge
    transformedGeo(createRoundedBoxGeo(0.110, 0.032, 0.205, 0.014, 2), 0, 0.136, -0.018),
    // Tapered side cheek armor fairings
    transformedGeo(createRoundedBoxGeo(0.052, 0.085, 0.175, 0.016, 1), -0.158, -0.038, 0.018, 0.06, 0,  0.12),
    transformedGeo(createRoundedBoxGeo(0.052, 0.085, 0.175, 0.016, 1),  0.158, -0.038, 0.018, 0.06, 0, -0.12),
  ]);

  const robotHeadCowlGeo = mergeGeometries([
    // Crisp wrap-around porcelain face bezel frame
    transformedGeo(createRoundedBoxGeo(0.302, 0.174, 0.036, 0.044, 2), 0, 0.018, 0.118),
    // Rear sensor plate
    transformedGeo(createRoundedBoxGeo(0.210, 0.130, 0.026, 0.022, 2), 0, 0.024, -0.136),
    // Subtle chin-guard porcelain trim
    transformedGeo(createRoundedBoxGeo(0.165, 0.026, 0.060, 0.010, 1), 0, -0.086, 0.088),
  ]);

  const robotHeadFrameGeo = mergeGeometries([
    // Twin-piston articulated neck gimbal (central cervical column + 2 angled flanking hydraulic rods)
    transformedGeo(new THREE.CylinderGeometry(0.042, 0.050, 0.110, 12), 0, -0.120, -0.006),
    transformedGeo(new THREE.CylinderGeometry(0.056, 0.056, 0.018, 12), 0, -0.112, -0.006),
    transformedGeo(new THREE.CylinderGeometry(0.012, 0.012, 0.105, 8), -0.052, -0.116, 0.022, 0.14, 0,  0.20),
    transformedGeo(new THREE.CylinderGeometry(0.012, 0.012, 0.105, 8),  0.052, -0.116, 0.022, 0.14, 0, -0.20),
    // Recessed ear housing rings
    transformedGeo(new THREE.CylinderGeometry(0.056, 0.056, 0.026, 16), -0.176, 0.022, -0.004, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.056, 0.056, 0.026, 16),  0.176, 0.022, -0.004, 0, 0, Math.PI / 2),
    // Rear helmet vent louvers
    transformedGeo(new THREE.BoxGeometry(0.115, 0.009, 0.014), 0, 0.046, -0.148),
    transformedGeo(new THREE.BoxGeometry(0.115, 0.009, 0.014), 0, 0.024, -0.148),
    transformedGeo(new THREE.BoxGeometry(0.115, 0.009, 0.014), 0, 0.002, -0.148),
  ]);

  const robotHeadHardwareGeo = mergeGeometries([
    // Coaxial rotary ear-gimbal servo discs on both sides (±0.186)
    transformedGeo(new THREE.CylinderGeometry(0.042, 0.042, 0.022, 16), -0.186, 0.022, -0.004, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.020, 0.018, 0.032, 12), -0.190, 0.022, -0.004, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.042, 0.042, 0.022, 16),  0.186, 0.022, -0.004, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.020, 0.018, 0.032, 12),  0.190, 0.022, -0.004, 0, 0, Math.PI / 2),
    // Right-side telescoping brass telemetry antenna mast rising cleanly at an angle
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.022, 0.028, 10), 0.116, 0.141, -0.038, -0.12, 0, -0.16),
    transformedGeo(new THREE.CylinderGeometry(0.010, 0.013, 0.068, 8),  0.123, 0.180, -0.042, -0.12, 0, -0.16),
    transformedGeo(new THREE.CylinderGeometry(0.0055, 0.0085, 0.066, 8), 0.132, 0.239, -0.050, -0.12, 0, -0.16),
  ]);

  // Deep inset rounded-stadium curved smoked sapphire visor glass (0.27 x 0.145)
  const robotVisorGeo = transformedGeo(createRoundedBoxGeo(0.270, 0.145, 0.028, 0.048, 3), 0, 0.018, 0.128);

  // Crisp sculpted horizontal rounded-pill eyes (blink symmetrically around y = 0.020)
  const robotEyesGeo = mergeGeometries([
    transformedGeo(new THREE.CapsuleGeometry(0.0155, 0.034, 6, 10), -0.058, 0.020, 0.142, 0, 0, Math.PI / 2, 1.0, 1.0, 0.55),
    transformedGeo(new THREE.CapsuleGeometry(0.0155, 0.034, 6, 10),  0.058, 0.020, 0.142, 0, 0, Math.PI / 2, 1.0, 1.0, 0.55),
  ]);

  // Glowing antenna tip beacon (separate from eyes so it stays rock-solid during eye blinks!)
  const robotHeadBeaconGeo = transformedGeo(new THREE.SphereGeometry(0.015, 10, 8), 0.1385, 0.277, -0.054);

  // --- 3E. Articulated Mechanical Arms (origin at shoulder pivot 0,0,0) ---
  const makeMechanicalArm = (side) => {
    const shell = mergeGeometries([
      // Sculpted beveled upper-arm sleeve
      transformedGeo(createRoundedBoxGeo(0.068, 0.115, 0.072, 0.020, 2), side * 0.012, -0.072, 0.022, 0.28, 0, -side * 0.14),
      // Sculpted tapered forearm gauntlet
      transformedGeo(createRoundedBoxGeo(0.062, 0.135, 0.066, 0.018, 2), 0, -0.145, 0.128, Math.PI * 0.46, -side * 0.20, 0),
    ]);

    const frame = mergeGeometries([
      // Exposed dark shoulder ball-joint
      transformedGeo(new THREE.SphereGeometry(0.038, 10, 8), 0, 0, 0),
      // Mechanical elbow clevis linkage
      transformedGeo(createRoundedBoxGeo(0.052, 0.054, 0.056, 0.010, 1), side * 0.020, -0.135, 0.044),
      // Inner forearm spar
      transformedGeo(new THREE.CylinderGeometry(0.018, 0.016, 0.148, 8), 0, -0.145, 0.128, Math.PI * 0.46, -side * 0.20, 0),
      // Wrist cuff
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.026, 0.028, 10), -side * 0.020, -0.154, 0.204, Math.PI * 0.48, -side * 0.20, 0),
      // 2-finger + thumb precision mechanical gripper hand
      transformedGeo(createRoundedBoxGeo(0.044, 0.030, 0.034, 0.007, 1), -side * 0.026, -0.156, 0.228, 0.08, -side * 0.20, 0),
      transformedGeo(new THREE.BoxGeometry(0.011, 0.012, 0.038), -side * 0.014, -0.150, 0.256,  0.18, -side * 0.26, 0),
      transformedGeo(new THREE.BoxGeometry(0.011, 0.012, 0.038), -side * 0.038, -0.150, 0.258,  0.18, -side * 0.16, 0),
      transformedGeo(new THREE.BoxGeometry(0.012, 0.012, 0.032), -side * 0.038, -0.168, 0.248, -0.14, -side * 0.06, 0),
    ]);

    const hardware = mergeGeometries([
      // Exposed elbow rotary servo drum
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.024, 0.072, 12), side * 0.020, -0.135, 0.044, 0, 0, Math.PI / 2),
      // Wrist actuator collar
      transformedGeo(new THREE.TorusGeometry(0.026, 0.006, 8, 14), -side * 0.020, -0.154, 0.206, 0.06, -side * 0.20, 0),
    ]);

    return { shell, frame, hardware };
  };
  const leftArm = makeMechanicalArm(-1);
  const rightArm = makeMechanicalArm(1);

  const robotHaloGeo = transformedGeo(new THREE.RingGeometry(0.46, 0.54, 32), 0, 0.012, 0, -Math.PI / 2);

  // ==========================================================================
  // 4. Grounded Dieter Rams Mini Companion Bot (0.64x Scale, Flush on y = 0)
  // ==========================================================================
  const subBotBodyGeo = mergeGeometries([
    // Compact twin rubberized roller-tread base resting flush on floor (y = 0 .. 0.088)
    transformedGeo(createRoundedBoxGeo(0.068, 0.088, 0.232, 0.024, 2), -0.112, 0.044, 0.0),
    transformedGeo(createRoundedBoxGeo(0.068, 0.088, 0.232, 0.024, 2),  0.112, 0.044, 0.0),
    // Central undercarriage chassis bridge + articulated suspension waist
    transformedGeo(createRoundedBoxGeo(0.172, 0.056, 0.156, 0.015, 2), 0, 0.076, 0.0),
    transformedGeo(new THREE.CylinderGeometry(0.106, 0.124, 0.064, 18), 0, 0.124, 0.0),
    // Sculpted dome-pill armored body (y: 0.14 .. 0.60) with chamfered shoulder curve
    transformedGeo(new THREE.CylinderGeometry(0.158, 0.144, 0.270, 22), 0, 0.292, 0.0),
    transformedGeo(new THREE.CylinderGeometry(0.150, 0.160, 0.056, 22), 0, 0.448, 0.0),
    transformedGeo(new THREE.SphereGeometry(0.150, 22, 12, 0, Math.PI * 2, 0, Math.PI * 0.52), 0, 0.472, 0.0, 0, 0, 0, 1.0, 0.86, 1.0),
    // Compact rear telemetry backpack module
    transformedGeo(createRoundedBoxGeo(0.142, 0.136, 0.054, 0.016, 2), 0, 0.312, -0.146),
    // Stubby articulated side manipulator pods (left & right shoulders + forearms)
    transformedGeo(createRoundedBoxGeo(0.052, 0.070, 0.068, 0.016, 1), -0.170, 0.344, 0.010),
    transformedGeo(createRoundedBoxGeo(0.052, 0.070, 0.068, 0.016, 1),  0.170, 0.344, 0.010),
    transformedGeo(createRoundedBoxGeo(0.046, 0.114, 0.056, 0.018, 2), -0.194, 0.276, 0.044, -0.32, 0,  0.10),
    transformedGeo(createRoundedBoxGeo(0.046, 0.114, 0.056, 0.018, 2),  0.194, 0.276, 0.044, -0.32, 0, -0.10),
  ]);

  const subBotAccentGeo = mergeGeometries([
    // Crisp anodized equatorial chest collar (per-instance parent-brand color)
    transformedGeo(new THREE.CylinderGeometry(0.165, 0.162, 0.036, 22), 0, 0.264, 0.0),
    // Crown visor trim stripe around dome seam
    transformedGeo(new THREE.TorusGeometry(0.152, 0.011, 10, 24), 0, 0.472, 0.0, Math.PI / 2),
    // Subtle anodized manipulator cuff rings
    transformedGeo(new THREE.TorusGeometry(0.026, 0.0055, 8, 14), -0.196, 0.244, 0.056, Math.PI / 2 - 0.32, 0,  0.10),
    transformedGeo(new THREE.TorusGeometry(0.026, 0.0055, 8, 14),  0.196, 0.244, 0.056, Math.PI / 2 - 0.32, 0, -0.10),
  ]);

  const subBotHardwareGeo = mergeGeometries([
    // Coaxial ear-gimbal servo discs on both sides (brushed champagne-brass)
    transformedGeo(new THREE.CylinderGeometry(0.046, 0.046, 0.022, 16), -0.160, 0.432, 0.0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.046, 0.046, 0.022, 16),  0.160, 0.432, 0.0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.026, 0.036, 14), -0.164, 0.432, 0.0, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.026, 0.036, 14),  0.164, 0.432, 0.0, 0, 0, Math.PI / 2),
    // Roller-base axle hubs (4 brushed brass hubs)
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.024, 0.016, 12), -0.148, 0.044, -0.072, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.024, 0.016, 12), -0.148, 0.044,  0.072, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.024, 0.016, 12),  0.148, 0.044, -0.072, 0, 0, Math.PI / 2),
    transformedGeo(new THREE.CylinderGeometry(0.024, 0.024, 0.016, 12),  0.148, 0.044,  0.072, 0, 0, Math.PI / 2),
    // Angled miniature optical relay dish on upper back
    transformedGeo(new THREE.CylinderGeometry(0.008, 0.011, 0.048, 8), 0, 0.558, -0.104, -0.34, 0, 0),
    transformedGeo(new THREE.CylinderGeometry(0.046, 0.014, 0.016, 16), 0, 0.590, -0.122, -0.78, 0, 0),
    transformedGeo(new THREE.CylinderGeometry(0.005, 0.004, 0.026, 8), 0, 0.602, -0.134, -0.78, 0, 0),
  ]);

  // Smooth inset curved front face visor (deep smoked sapphire)
  const subBotOpticsGeo = mergeGeometries([
    transformedGeo(createRoundedBoxGeo(0.204, 0.096, 0.068, 0.028, 2), 0, 0.416, 0.128),
  ]);

  // 2 crisp luminous pill eyes inside visor + tiny top status pip
  const subBotLedGeo = mergeGeometries([
    transformedGeo(createRoundedBoxGeo(0.044, 0.021, 0.014, 0.008, 1), -0.044, 0.418, 0.162),
    transformedGeo(createRoundedBoxGeo(0.044, 0.021, 0.014, 0.008, 1),  0.044, 0.418, 0.162),
    transformedGeo(new THREE.CylinderGeometry(0.018, 0.022, 0.016, 12), 0.0, 0.604, 0.010),
  ]);

  // ==========================================================================
  // 5. Compact Architectural Squad Status Pip (Condensed Large-Fleet Mode)
  // ==========================================================================
  const subPipBodyGeo = mergeGeometries([
    // Minimal octagonal architectural docking puck (radius 0.085m, height 0.08m, flush on y = 0)
    transformedGeo(new THREE.CylinderGeometry(0.080, 0.086, 0.066, 8), 0, 0.033, 0, 0, Math.PI / 8, 0),
    transformedGeo(new THREE.CylinderGeometry(0.064, 0.080, 0.014, 8), 0, 0.073, 0, 0, Math.PI / 8, 0),
  ]);

  const subPipRimGeo = mergeGeometries([
    // Subtle anodized parent-brand base trim ring (radius 0.095m)
    transformedGeo(new THREE.CylinderGeometry(0.095, 0.096, 0.016, 16), 0, 0.008, 0),
  ]);

  const subPipLedGeo = mergeGeometries([
    // Clean luminous dome status indicator on top (peak centered around y = 0.095m)
    transformedGeo(new THREE.SphereGeometry(0.048, 14, 10, 0, Math.PI * 2, 0, Math.PI * 0.56), 0, 0.078, 0),
  ]);

  const arcPacketGeo = new THREE.SphereGeometry(0.042, 10, 8);

  return {
    deskTopGeo,
    deskMetalGeo,
    deskHardwareGeo,
    monitorScreenGeo,
    monitorStatusBarGeo,
    deskStatusWashGeo,
    plantPotGeo,
    plantFoliageGeo,
    chairShellGeo,
    chairBaseGeo,
    robotTorsoShellGeo,
    robotTorsoCowlGeo,
    robotTorsoFrameGeo,
    robotTorsoHardwareGeo,
    robotTorsoLedGeo,
    robotTurbineGeo,
    robotSeatedLegsShellGeo,
    robotSeatedLegsCowlGeo,
    robotSeatedLegsFrameGeo,
    robotSeatedLegsHardwareGeo,
    robotLegShellGeo,
    robotLegCowlGeo,
    robotLegFrameGeo,
    robotLegHardwareGeo,
    robotHeadShellGeo,
    robotHeadCowlGeo,
    robotHeadFrameGeo,
    robotHeadHardwareGeo,
    robotVisorGeo,
    robotEyesGeo,
    robotHeadBeaconGeo,
    robotLeftArmShellGeo: leftArm.shell,
    robotLeftArmFrameGeo: leftArm.frame,
    robotLeftArmHardwareGeo: leftArm.hardware,
    robotRightArmShellGeo: rightArm.shell,
    robotRightArmFrameGeo: rightArm.frame,
    robotRightArmHardwareGeo: rightArm.hardware,
    robotHaloGeo,
    subBotBodyGeo,
    subBotAccentGeo,
    subBotHardwareGeo,
    subBotOpticsGeo,
    subBotLedGeo,
    subPipBodyGeo,
    subPipRimGeo,
    subPipLedGeo,
    arcPacketGeo,
  };
}

// ============================================================================
// Collision-Free 2D Occupancy NavGrid + Binary-Heap 8-Dir A* + String-Pulling
// ============================================================================

const NAV_CELL = 0.25;
const ROBOT_R = 0.28;
const PLINTH_MARGIN = 0.32;
const STATIC_GUARD_R = 0.24;
const DESK_GUARD_R = 0.22;
const OWN_DESK_GUARD_R = 0.16;

const NAV_DIRS = [
  { dx:  1, dz:  0, cost: 1.0, diag: false },
  { dx: -1, dz:  0, cost: 1.0, diag: false },
  { dx:  0, dz:  1, cost: 1.0, diag: false },
  { dx:  0, dz: -1, cost: 1.0, diag: false },
  { dx:  1, dz:  1, cost: Math.SQRT2, diag: true },
  { dx:  1, dz: -1, cost: Math.SQRT2, diag: true },
  { dx: -1, dz:  1, cost: Math.SQRT2, diag: true },
  { dx: -1, dz: -1, cost: Math.SQRT2, diag: true },
];

function segmentIntersectsBox(x0, z0, x1, z1, minX, maxX, minZ, maxZ) {
  const dx = x1 - x0;
  const dz = z1 - z0;
  let t0 = 0;
  let t1 = 1;

  if (Math.abs(dx) < 1e-8) {
    if (x0 < minX || x0 > maxX) return false;
  } else {
    const inv = 1 / dx;
    let tx0 = (minX - x0) * inv;
    let tx1 = (maxX - x0) * inv;
    if (tx0 > tx1) { const tmp = tx0; tx0 = tx1; tx1 = tmp; }
    if (tx0 > t0) t0 = tx0;
    if (tx1 < t1) t1 = tx1;
    if (t0 > t1) return false;
  }

  if (Math.abs(dz) < 1e-8) {
    if (z0 < minZ || z0 > maxZ) return false;
  } else {
    const inv = 1 / dz;
    let tz0 = (minZ - z0) * inv;
    let tz1 = (maxZ - z0) * inv;
    if (tz0 > tz1) { const tmp = tz0; tz0 = tz1; tz1 = tmp; }
    if (tz0 > t0) t0 = tz0;
    if (tz1 < t1) t1 = tz1;
    if (t0 > t1) return false;
  }

  return t1 >= 0 && t0 <= 1;
}

function pointDistSqToBox(px, pz, minX, maxX, minZ, maxZ) {
  const dx = px < minX ? (minX - px) : (px > maxX ? (px - maxX) : 0);
  const dz = pz < minZ ? (minZ - pz) : (pz > maxZ ? (pz - maxZ) : 0);
  return dx * dx + dz * dz;
}

class StudioNavGrid {
  constructor(cellSize = NAV_CELL) {
    this.cell = cellSize;
    this.xMin = -HQ_HALF_W;
    this.xMax = HQ_HALF_W;
    this.zMin = -HQ_HALF_D;
    this.zMax = HQ_HALF_D;
    this.cols = 1;
    this.rows = 1;
    this.grid = new Uint8Array(1); // 0 = walkable, 1 = static/boundary, 2 = desk

    this.staticObstacles = [];
    this.wallObstacles = [];
    this.deskObstacles = [];

    // Reusable zero-GC A* buffers with O(1) stamp reset
    this._size = 1;
    this._gScore = new Float32Array(1);
    this._cameFrom = new Int32Array(1);
    this._openStamp = new Uint32Array(1);
    this._closedStamp = new Uint32Array(1);
    this._heapNodes = new Int32Array(1);
    this._heapF = new Float32Array(1);
    this._stamp = 0;

    // Reusable result object for zero-GC per-frame collision clamping
    this._resolveOut = { x: 0, z: 0 };
    this.version = 0;
  }

  _ensureBuffers(size) {
    if (size === this._size) return;
    this._size = size;
    this.grid = new Uint8Array(size);
    this._gScore = new Float32Array(size);
    this._cameFrom = new Int32Array(size);
    this._openStamp = new Uint32Array(size);
    this._closedStamp = new Uint32Array(size);
    this._heapNodes = new Int32Array(size * 2 + 16);
    this._heapF = new Float32Array(size * 2 + 16);
    this._stamp = 0;
  }

  rebuild(bounds, staticObstacles, deskObstacles) {
    this.xMin = bounds.xMin;
    this.xMax = bounds.xMax;
    this.zMin = bounds.zMin;
    this.zMax = bounds.zMax;
    this.staticObstacles = staticObstacles || [];
    this.deskObstacles = deskObstacles || [];
    this.wallObstacles = this.staticObstacles.filter((o) => o && o.isWall && o.type === 'box');

    const cell = this.cell;
    this.cols = Math.max(1, Math.ceil((this.xMax - this.xMin) / cell));
    this.rows = Math.max(1, Math.ceil((this.zMax - this.zMin) / cell));
    const total = this.cols * this.rows;
    this._ensureBuffers(total);

    const grid = this.grid;
    grid.fill(0);

    // 1. Mark outer plinth boundary margin (0.32m inset from plinth edge)
    const innerMinX = this.xMin + PLINTH_MARGIN;
    const innerMaxX = this.xMax - PLINTH_MARGIN;
    const innerMinZ = this.zMin + PLINTH_MARGIN;
    const innerMaxZ = this.zMax - PLINTH_MARGIN;

    for (let r = 0; r < this.rows; r++) {
      const wz = this.zMin + (r + 0.5) * cell;
      const zOut = wz < innerMinZ || wz > innerMaxZ;
      const rowOff = r * this.cols;
      if (zOut) {
        grid.fill(1, rowOff, rowOff + this.cols);
        continue;
      }
      for (let c = 0; c < this.cols; c++) {
        const wx = this.xMin + (c + 0.5) * cell;
        if (wx < innerMinX || wx > innerMaxX) {
          grid[rowOff + c] = 1;
        }
      }
    }

    const rSq = ROBOT_R * ROBOT_R;
    const rasterizeBox = (minX, maxX, minZ, maxZ, markVal) => {
      const c0 = Math.max(0, Math.floor((minX - ROBOT_R - this.xMin) / cell));
      const c1 = Math.min(this.cols - 1, Math.floor((maxX + ROBOT_R - this.xMin) / cell));
      const r0 = Math.max(0, Math.floor((minZ - ROBOT_R - this.zMin) / cell));
      const r1 = Math.min(this.rows - 1, Math.floor((maxZ + ROBOT_R - this.zMin) / cell));
      for (let r = r0; r <= r1; r++) {
        const wz = this.zMin + (r + 0.5) * cell;
        const dz = wz < minZ ? (minZ - wz) : (wz > maxZ ? (wz - maxZ) : 0);
        const dz2 = dz * dz;
        if (dz2 >= rSq) continue;
        const rowOff = r * this.cols;
        for (let c = c0; c <= c1; c++) {
          if (grid[rowOff + c] === 1) continue;
          const wx = this.xMin + (c + 0.5) * cell;
          const dx = wx < minX ? (minX - wx) : (wx > maxX ? (wx - maxX) : 0);
          if (dx * dx + dz2 < rSq) {
            grid[rowOff + c] = markVal;
          }
        }
      }
    };

    const rasterizeCircle = (cx, cz, rad, markVal) => {
      const lim = rad + ROBOT_R;
      const limSq = lim * lim;
      const c0 = Math.max(0, Math.floor((cx - lim - this.xMin) / cell));
      const c1 = Math.min(this.cols - 1, Math.floor((cx + lim - this.xMin) / cell));
      const r0 = Math.max(0, Math.floor((cz - lim - this.zMin) / cell));
      const r1 = Math.min(this.rows - 1, Math.floor((cz + lim - this.zMin) / cell));
      for (let r = r0; r <= r1; r++) {
        const wz = this.zMin + (r + 0.5) * cell;
        const dz = wz - cz;
        const dz2 = dz * dz;
        if (dz2 >= limSq) continue;
        const rowOff = r * this.cols;
        for (let c = c0; c <= c1; c++) {
          if (grid[rowOff + c] === 1) continue;
          const wx = this.xMin + (c + 0.5) * cell;
          const dx = wx - cx;
          if (dx * dx + dz2 < limSq) {
            grid[rowOff + c] = markVal;
          }
        }
      }
    };

    // 2. Rasterize static architecture & room furniture obstacles (code = 1)
    for (let i = 0; i < this.staticObstacles.length; i++) {
      const obs = this.staticObstacles[i];
      if (obs.type === 'circle') {
        rasterizeCircle(obs.x, obs.z, obs.r, 1);
      } else {
        rasterizeBox(obs.minX, obs.maxX, obs.minZ, obs.maxZ, 1);
      }
    }

    // 3. Rasterize active desks (code = 2)
    for (let i = 0; i < this.deskObstacles.length; i++) {
      const d = this.deskObstacles[i];
      rasterizeBox(d.minX, d.maxX, d.minZ, d.maxZ, 2);
    }

    this.version++;
  }

  worldToCellX(x) {
    return Math.max(0, Math.min(this.cols - 1, Math.floor((x - this.xMin) / this.cell)));
  }

  worldToCellZ(z) {
    return Math.max(0, Math.min(this.rows - 1, Math.floor((z - this.zMin) / this.cell)));
  }

  cellToWorldX(cx) {
    return this.xMin + (cx + 0.5) * this.cell;
  }

  cellToWorldZ(cz) {
    return this.zMin + (cz + 0.5) * this.cell;
  }

  isCellWalkable(cx, cz) {
    if (cx < 0 || cx >= this.cols || cz < 0 || cz >= this.rows) return false;
    return this.grid[cz * this.cols + cx] === 0;
  }

  isWorldWalkable(x, z) {
    const cx = Math.floor((x - this.xMin) / this.cell);
    const cz = Math.floor((z - this.zMin) / this.cell);
    if (cx < 0 || cx >= this.cols || cz < 0 || cz >= this.rows) return false;
    return this.grid[cz * this.cols + cx] === 0;
  }

  isPointClear(x, z, radius = ROBOT_R - 0.02, ignoreDeskSlot = -1) {
    if (
      x < this.xMin + PLINTH_MARGIN - 0.02 || x > this.xMax - PLINTH_MARGIN + 0.02 ||
      z < this.zMin + PLINTH_MARGIN - 0.02 || z > this.zMax - PLINTH_MARGIN + 0.02
    ) {
      return false;
    }
    const rSq = radius * radius;
    for (let i = 0; i < this.staticObstacles.length; i++) {
      const obs = this.staticObstacles[i];
      if (obs.type === 'circle') {
        const dx = x - obs.x;
        const dz = z - obs.z;
        const lim = obs.r + radius;
        if (dx * dx + dz * dz < lim * lim) return false;
      } else {
        if (pointDistSqToBox(x, z, obs.minX, obs.maxX, obs.minZ, obs.maxZ) < rSq) return false;
      }
    }
    for (let i = 0; i < this.deskObstacles.length; i++) {
      const d = this.deskObstacles[i];
      if (d.slotIndex === ignoreDeskSlot) continue;
      if (pointDistSqToBox(x, z, d.minX, d.maxX, d.minZ, d.maxZ) < rSq) return false;
    }
    return true;
  }

  segmentCrossesWall(x0, z0, x1, z1, pad = 0.14) {
    const walls = this.wallObstacles;
    for (let i = 0; i < walls.length; i++) {
      const w = walls[i];
      if (segmentIntersectsBox(x0, z0, x1, z1, w.minX - pad, w.maxX + pad, w.minZ - pad, w.maxZ + pad)) {
        return true;
      }
    }
    return false;
  }

  isNearWall(x, z, radius = 0.36) {
    const rSq = radius * radius;
    const walls = this.wallObstacles;
    for (let i = 0; i < walls.length; i++) {
      const w = walls[i];
      if (pointDistSqToBox(x, z, w.minX, w.maxX, w.minZ, w.maxZ) < rSq) {
        return true;
      }
    }
    return false;
  }

  hasLineOfSight(x0, z0, x1, z1, ignoreDeskSlot = -1) {
    const dx = x1 - x0;
    const dz = z1 - z0;
    const dist = Math.hypot(dx, dz);
    if (dist < 1e-4) return true;
    const steps = Math.max(1, Math.ceil(dist / 0.08));
    for (let i = 0; i <= steps; i++) {
      const u = i / steps;
      const px = x0 + dx * u;
      const pz = z0 + dz * u;
      if (!this.isWorldWalkable(px, pz) && ignoreDeskSlot < 0) return false;
      if (!this.isPointClear(px, pz, ROBOT_R - 0.02, ignoreDeskSlot)) return false;
    }
    return true;
  }

  findNearestWalkableCell(wx, wz, maxRadius = 6) {
    const cx0 = this.worldToCellX(wx);
    const cz0 = this.worldToCellZ(wz);
    if (this.isCellWalkable(cx0, cz0)) {
      return { cx: cx0, cz: cz0 };
    }

    let bestNoWall = null;
    let bestNoWallD2 = Infinity;
    let bestAny = null;
    let bestAnyD2 = Infinity;

    for (let rad = 1; rad <= maxRadius; rad++) {
      for (let dz = -rad; dz <= rad; dz++) {
        for (let dx = -rad; dx <= rad; dx++) {
          if (Math.abs(dx) !== rad && Math.abs(dz) !== rad) continue;
          const cx = cx0 + dx;
          const cz = cz0 + dz;
          if (!this.isCellWalkable(cx, cz)) continue;
          const tx = this.cellToWorldX(cx);
          const tz = this.cellToWorldZ(cz);
          const d2 = (tx - wx) * (tx - wx) + (tz - wz) * (tz - wz);
          if (d2 < bestAnyD2) {
            bestAnyD2 = d2;
            bestAny = { cx, cz };
          }
          if (d2 < bestNoWallD2 && !this.segmentCrossesWall(wx, wz, tx, tz, 0.05)) {
            bestNoWallD2 = d2;
            bestNoWall = { cx, cz };
          }
        }
      }
      if (bestNoWall) return bestNoWall;
    }
    return bestAny;
  }

  _runAStarCells(scx, scz, gcx, gcz) {
    const cols = this.cols;
    const rows = this.rows;
    const grid = this.grid;
    const startIdx = scz * cols + scx;
    const goalIdx = gcz * cols + gcx;
    if (startIdx === goalIdx) return [{ x: this.cellToWorldX(gcx), z: this.cellToWorldZ(gcz) }];

    this._stamp++;
    if (this._stamp >= 0xfffffff0) {
      this._openStamp.fill(0);
      this._closedStamp.fill(0);
      this._stamp = 1;
    }
    const stamp = this._stamp;
    const gScore = this._gScore;
    const cameFrom = this._cameFrom;
    const openStamp = this._openStamp;
    const closedStamp = this._closedStamp;
    const heapNodes = this._heapNodes;
    const heapF = this._heapF;

    let heapSize = 0;
    const heapPush = (nodeIdx, fVal) => {
      if (heapSize >= heapNodes.length) {
        const nextCap = heapNodes.length * 2;
        const nNodes = new Int32Array(nextCap);
        const nF = new Float32Array(nextCap);
        nNodes.set(heapNodes);
        nF.set(heapF);
        this._heapNodes = nNodes;
        this._heapF = nF;
      }
      let i = heapSize++;
      const hn = this._heapNodes;
      const hf = this._heapF;
      hn[i] = nodeIdx;
      hf[i] = fVal;
      while (i > 0) {
        const parent = (i - 1) >> 1;
        if (hf[parent] <= hf[i]) break;
        const tn = hn[parent]; hn[parent] = hn[i]; hn[i] = tn;
        const tf = hf[parent]; hf[parent] = hf[i]; hf[i] = tf;
        i = parent;
      }
    };

    const heapPop = () => {
      const hn = this._heapNodes;
      const hf = this._heapF;
      const top = hn[0];
      heapSize--;
      if (heapSize > 0) {
        hn[0] = hn[heapSize];
        hf[0] = hf[heapSize];
        let i = 0;
        while (true) {
          const left = (i << 1) + 1;
          const right = left + 1;
          let smallest = i;
          if (left < heapSize && hf[left] < hf[smallest]) smallest = left;
          if (right < heapSize && hf[right] < hf[smallest]) smallest = right;
          if (smallest === i) break;
          const tn = hn[smallest]; hn[smallest] = hn[i]; hn[i] = tn;
          const tf = hf[smallest]; hf[smallest] = hf[i]; hf[i] = tf;
          i = smallest;
        }
      }
      return top;
    };

    const octile = (cx, cz) => {
      const adx = Math.abs(gcx - cx);
      const adz = Math.abs(gcz - cz);
      return (adx + adz) + (Math.SQRT2 - 2) * (adx < adz ? adx : adz);
    };

    openStamp[startIdx] = stamp;
    gScore[startIdx] = 0;
    cameFrom[startIdx] = -1;
    heapPush(startIdx, octile(scx, scz));

    let found = false;
    while (heapSize > 0) {
      const curIdx = heapPop();
      if (closedStamp[curIdx] === stamp) continue;
      closedStamp[curIdx] = stamp;

      if (curIdx === goalIdx) {
        found = true;
        break;
      }

      const cx = curIdx % cols;
      const cz = (curIdx - cx) / cols;
      const curG = gScore[curIdx];

      for (let d = 0; d < 8; d++) {
        const dir = NAV_DIRS[d];
        const nx = cx + dir.dx;
        const nz = cz + dir.dz;
        if (nx < 0 || nx >= cols || nz < 0 || nz >= rows) continue;
        const nIdx = nz * cols + nx;
        if (grid[nIdx] !== 0 || closedStamp[nIdx] === stamp) continue;

        // Strict no-corner-cutting: diagonal step requires BOTH cardinal neighbors walkable
        if (dir.diag) {
          if (grid[cz * cols + nx] !== 0 || grid[nz * cols + cx] !== 0) continue;
        }

        const tentativeG = curG + dir.cost;
        if (openStamp[nIdx] !== stamp || tentativeG < gScore[nIdx]) {
          openStamp[nIdx] = stamp;
          gScore[nIdx] = tentativeG;
          cameFrom[nIdx] = curIdx;
          heapPush(nIdx, tentativeG + octile(nx, nz));
        }
      }
    }

    if (!found) return null;

    // Reconstruct cell centers from start to goal
    const rev = [];
    let cur = goalIdx;
    while (cur !== -1) {
      const cx = cur % cols;
      const cz = (cur - cx) / cols;
      rev.push({ x: this.cellToWorldX(cx), z: this.cellToWorldZ(cz) });
      if (cur === startIdx) break;
      cur = cameFrom[cur];
    }
    rev.reverse();
    return rev;
  }

  _stringPull(pts) {
    if (!pts || pts.length <= 2) return pts || [];
    const out = [pts[0]];
    let anchor = 0;
    const last = pts.length - 1;
    while (anchor < last) {
      let chosen = anchor + 1;
      for (let j = last; j > anchor + 1; j--) {
        if (this.hasLineOfSight(pts[anchor].x, pts[anchor].z, pts[j].x, pts[j].z, -1)) {
          chosen = j;
          break;
        }
      }
      out.push(pts[chosen]);
      anchor = chosen;
    }
    return out;
  }

  findPath(sx, sz, gx, gz, opts = {}) {
    const directDist = Math.hypot(gx - sx, gz - sz);
    if (directDist < 0.06) {
      return [{ x: gx, z: gz }];
    }

    const cfg = (typeof opts === 'number') ? { ignoreDeskSlot: opts } : (opts || {});
    const startUnseat = cfg.startUnseat || null;
    const goalUnseat = cfg.goalUnseat || null;

    // Fast path: completely unobstructed direct line (with full clearance around all obstacles & desks)
    if (!startUnseat && !goalUnseat && this.hasLineOfSight(sx, sz, gx, gz, -1)) {
      return [{ x: gx, z: gz }];
    }

    // Anchor start outside own desk pocket if unseating from a chair
    const anchorStartX = startUnseat ? startUnseat.x : sx;
    const anchorStartZ = startUnseat ? startUnseat.z : sz;
    const anchorGoalX = goalUnseat ? goalUnseat.x : gx;
    const anchorGoalZ = goalUnseat ? goalUnseat.z : gz;

    const startCell = this.findNearestWalkableCell(anchorStartX, anchorStartZ, 8);
    const goalCell = this.findNearestWalkableCell(anchorGoalX, anchorGoalZ, 8);
    if (!startCell || !goalCell) {
      return [{ x: gx, z: gz }];
    }

    const rawCells = this._runAStarCells(startCell.cx, startCell.cz, goalCell.cx, goalCell.cz);
    if (!rawCells || rawCells.length === 0) {
      return [{ x: gx, z: gz }];
    }

    // Build full anchor-to-anchor point list so string-pulling removes jagged start/end cell snaps
    const poly = [];
    if (this.isPointClear(anchorStartX, anchorStartZ, ROBOT_R - 0.02, -1)) {
      poly.push({ x: anchorStartX, z: anchorStartZ });
    }
    for (let i = 0; i < rawCells.length; i++) {
      poly.push(rawCells[i]);
    }
    if (this.isPointClear(anchorGoalX, anchorGoalZ, ROBOT_R - 0.02, -1)) {
      poly.push({ x: anchorGoalX, z: anchorGoalZ });
    }

    const smoothed = this._stringPull(poly);

    // Assemble final waypoints (skipping point 0 if we are already standing right on it)
    const waypoints = [];
    const pushIfFar = (px, pz) => {
      const prev = waypoints.length > 0 ? waypoints[waypoints.length - 1] : { x: sx, z: sz };
      if (Math.hypot(px - prev.x, pz - prev.z) > 0.04) {
        waypoints.push({ x: px, z: pz });
      }
    };

    if (startUnseat && !this.segmentCrossesWall(sx, sz, startUnseat.x, startUnseat.z, 0.06)) {
      pushIfFar(startUnseat.x, startUnseat.z);
    }

    for (let i = 0; i < smoothed.length; i++) {
      const pt = smoothed[i];
      if (i === 0 && Math.hypot(pt.x - sx, pt.z - sz) < 0.10) continue;
      pushIfFar(pt.x, pt.z);
    }

    // Final exact target coordinate (chair seat or standing spot) if reachable without crossing a wall
    const lastPt = waypoints.length > 0 ? waypoints[waypoints.length - 1] : { x: sx, z: sz };
    if (Math.hypot(gx - lastPt.x, gz - lastPt.z) > 0.02) {
      if (!this.segmentCrossesWall(lastPt.x, lastPt.z, gx, gz, 0.06)) {
        waypoints.push({ x: gx, z: gz });
      }
    }

    if (waypoints.length === 0) {
      waypoints.push({ x: gx, z: gz });
    }
    return waypoints;
  }

  resolveStaticCollision(nx, nz, prevX, prevZ, ownDeskSlot = -1) {
    let x = nx;
    let z = nz;

    // 1. Tunneling guard: never step across a solid wall or frosted-glass pane
    if (this.segmentCrossesWall(prevX, prevZ, x, z, 0.16)) {
      // Attempt clean wall-sliding along each axis independently
      if (!this.segmentCrossesWall(prevX, prevZ, x, prevZ, 0.16)) {
        z = prevZ;
      } else if (!this.segmentCrossesWall(prevX, prevZ, prevX, z, 0.16)) {
        x = prevX;
      } else {
        x = prevX;
        z = prevZ;
      }
    }

    const minXBound = this.xMin + 0.28;
    const maxXBound = this.xMax - 0.28;
    const minZBound = this.zMin + 0.28;
    const maxZBound = this.zMax - 0.28;

    // 2. Two-pass push-out against plinth border, static walls/furniture, and desks
    for (let pass = 0; pass < 2; pass++) {
      if (x < minXBound) x = minXBound;
      else if (x > maxXBound) x = maxXBound;
      if (z < minZBound) z = minZBound;
      else if (z > maxZBound) z = maxZBound;

      for (let i = 0; i < this.staticObstacles.length; i++) {
        const obs = this.staticObstacles[i];
        if (obs.type === 'circle') {
          const dx = x - obs.x;
          const dz = z - obs.z;
          const minD = obs.r + STATIC_GUARD_R;
          const d2 = dx * dx + dz * dz;
          if (d2 < minD * minD) {
            if (d2 > 1e-8) {
              const d = Math.sqrt(d2);
              x = obs.x + (dx / d) * minD;
              z = obs.z + (dz / d) * minD;
            } else {
              x = obs.x + minD;
            }
          }
        } else {
          const qx = x < obs.minX ? obs.minX : (x > obs.maxX ? obs.maxX : x);
          const qz = z < obs.minZ ? obs.minZ : (z > obs.maxZ ? obs.maxZ : z);
          const dx = x - qx;
          const dz = z - qz;
          const d2 = dx * dx + dz * dz;
          if (d2 > 1e-8 && d2 < STATIC_GUARD_R * STATIC_GUARD_R) {
            const d = Math.sqrt(d2);
            x = qx + (dx / d) * STATIC_GUARD_R;
            z = qz + (dz / d) * STATIC_GUARD_R;
          } else if (d2 <= 1e-8) {
            const dLeft = x - obs.minX;
            const dRight = obs.maxX - x;
            const dTop = z - obs.minZ;
            const dBot = obs.maxZ - z;
            const m = Math.min(dLeft, dRight, dTop, dBot);
            if (m === dLeft) x = obs.minX - STATIC_GUARD_R;
            else if (m === dRight) x = obs.maxX + STATIC_GUARD_R;
            else if (m === dTop) z = obs.minZ - STATIC_GUARD_R;
            else z = obs.maxZ + STATIC_GUARD_R;
          }
        }
      }

      for (let i = 0; i < this.deskObstacles.length; i++) {
        const desk = this.deskObstacles[i];
        const pad = (desk.slotIndex === ownDeskSlot) ? OWN_DESK_GUARD_R : DESK_GUARD_R;
        const qx = x < desk.minX ? desk.minX : (x > desk.maxX ? desk.maxX : x);
        const qz = z < desk.minZ ? desk.minZ : (z > desk.maxZ ? desk.maxZ : z);
        const dx = x - qx;
        const dz = z - qz;
        const d2 = dx * dx + dz * dz;
        if (d2 > 1e-8 && d2 < pad * pad) {
          const d = Math.sqrt(d2);
          x = qx + (dx / d) * pad;
          z = qz + (dz / d) * pad;
        } else if (d2 <= 1e-8) {
          const dLeft = x - desk.minX;
          const dRight = desk.maxX - x;
          const dTop = z - desk.minZ;
          const dBot = desk.maxZ - z;
          const m = Math.min(dLeft, dRight, dTop, dBot);
          if (m === dLeft) x = desk.minX - pad;
          else if (m === dRight) x = desk.maxX + pad;
          else if (m === dTop) z = desk.minZ - pad;
          else z = desk.maxZ + pad;
        }
      }
    }

    // 3. Final safety check: ensure resolution never jumped across a thin partition
    if (this.segmentCrossesWall(prevX, prevZ, x, z, 0.12)) {
      x = prevX;
      z = prevZ;
    }

    this._resolveOut.x = x;
    this._resolveOut.z = z;
    return this._resolveOut;
  }
}

// ============================================================================
// Main Studio Engine Class (100% Drop-in Replacement for RobotOffice3D)
// ============================================================================

export class RobotOffice3D {
  constructor(canvas, labelsLayer, tethersSvg, callbacks = {}) {
    this.canvas = canvas;
    this.labelsLayer = labelsLayer;
    this.tethersSvg = tethersSvg;

    this.onSelectAgent = callbacks.onSelectAgent || (() => {});
    this.onCameraManual = callbacks.onCameraManual || (() => {});
    this.onCameraModeChange = callbacks.onCameraModeChange || (() => {});
    this.onPropInteract = callbacks.onPropInteract || (() => {});
    this.onCameraZoneChange = callbacks.onCameraZoneChange || (() => {});
    this.onStageSummary = callbacks.onStageSummary || (() => {});
    this.onBackdropModeChange = callbacks.onBackdropModeChange || (() => {});

    // Public state expected by app.js
    this.robots = new Map();
    this.autoOrbit = false;
    this.followMode = false;
    this.povMode = false;
    this.directorTour = false;
    this.themeMode = 'day';       // Default Chalk Ivory!
    this.labelMode = 'auto';      // Progressive whisper labels by default
    this.backdropMode = 'studio'; // Clean sunlit studio backdrop by default
    this.focusedSquadLeadId = null;

    this._rawAgents = [];
    this.agents = [];
    this.conflicts = [];
    this.selectedId = null;
    this.hoveredId = null;
    this.hideIdleSubs = false;
    this.activePreset = 'overview';

    // Dynamic HQ + Modular Wing expansion tracking
    this._archKey = '';
    this._gridMode = 'hq';
    this._extraCols = 0;
    this._extraRows = 0;
    this._gridCols = 3;
    this._gridRows = 2;
    this._plinthW = HQ_W;
    this._plinthD = HQ_D;
    this._plinthXMin = -HQ_HALF_W;
    this._plinthXMax = HQ_HALF_W;
    this._plinthZMin = -HQ_HALF_D;
    this._plinthZMax = HQ_HALF_D;
    this._plinthCenterX = 0;
    this._plinthCenterZ = 0;
    this._bayDeskSlots = HQ_DESK_SLOTS;

    // Animated architectural feature references
    this._holoSpinGroup = null;
    this._serverLedMesh = null;
    this._serverLedMeta = [];

    // Collision-free 2D occupancy navgrid & obstacle colliders
    this._staticObstacles = [];
    this._deskObstacles = [];
    this._navGrid = new StudioNavGrid(NAV_CELL);
    this._navSignature = '';
    this._navVersion = 0;
    this._activeLeads = [];
    this._activeSubBots = [];

    // Stable desk & room spot persistence across snapshots
    this._leadSlotMap = new Map();
    this._roomSpotMap = new Map();
    this._deskSlotOrder = [];
    this._seatedLeadBySlot = new Map();
    this._leadInstanceIds = [];
    this._seatedLeadInstanceIds = [];
    this._standingLegLeadIds = [];
    this._subBotInstanceIds = [];
    this._subPipInstanceIds = [];
    this._lastExpandedParentId = null;
    this._activeArcPairs = [];

    // Smooth critically-damped orthographic isometric camera state
    const ov = CAMERA_PRESETS.overview;
    this.cam = {
      theta: ov.theta,
      phi: ov.phi,
      frustum: ov.frustum,
      lookAt: new THREE.Vector3(...ov.lookAt),
      targetTheta: ov.theta,
      targetPhi: ov.phi,
      targetFrustum: ov.frustum,
      targetLookAt: new THREE.Vector3(...ov.lookAt),
      velTheta: 0,
      velPhi: 0,
      velFrustum: 0,
      velLookAt: new THREE.Vector3(),
    };

    // Director tour state
    this._tourTimer = 0;
    this._tourIndex = 0;

    // Theme interpolation state
    this._themeFrom = 'day';
    this._themeTo = 'day';
    this._themeBlend = 1.0;

    // Input & viewport state
    this.dragState = { active: false, mode: 'orbit', moved: false, x: 0, y: 0 };
    this.pointerNDC = new THREE.Vector2(-9, -9);
    this.raycaster = new THREE.Raycaster();
    this._viewW = 1280;
    this._viewH = 720;
    this._canvasRect = null;
    this._lastHoverAt = 0;
    this._proj = new THREE.Vector3();
    this._panRight = new THREE.Vector3();
    this._panForward = new THREE.Vector3();

    // DOM overlays
    this.tetherNodes = new Map();
    this._roomTags = [];
    this._eventChips = [];
    this._chipCursor = 0;
    this._lastStageSummaryKey = '';

    // Architectural floorplan mini-map state (auto-shown for large fleets > 15 agents)
    this._miniMapCanvas = null;
    this._miniMapCtx = null;
    this._miniMapTimer = 0;
    this._miniMapVisible = false;
    this._miniMapDrag = false;
    this._miniMapTransform = null;
    this._miniMapThemeApplied = '';

    this.clock = new THREE.Clock();
    this.elapsed = 0;
    this._rafId = null;
    this._disposed = false;

    this._initRenderer();
    this._initScene();
    this._initBackdropAndLights();
    this._initInstancedPools();
    this._initArcSystems();
    this._rebuildArchitecture('hq', 0, 0);
    this._initEventChipPool();
    this._initRoomTags();
    this._initMiniMap();
    this._applyThemeImmediate('day');
    this._bindEvents();
    this.resize();
    this._animate();
  }

  // --------------------------------------------------------------------------
  // Initialization
  // --------------------------------------------------------------------------

  _initRenderer() {
    this.renderer = new THREE.WebGLRenderer({
      canvas: this.canvas,
      antialias: true,
      alpha: false,
      powerPreference: 'high-performance',
      preserveDrawingBuffer: true,
    });
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFSoftShadowMap;
    this.renderer.toneMapping = THREE.ACESFilmicToneMapping;
    this.renderer.toneMappingExposure = 1.04;
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
  }

  _initScene() {
    this.scene = new THREE.Scene();
    this.scene.background = new THREE.Color(STUDIO_THEMES.day.bg);

    this.camera = new THREE.OrthographicCamera(-9, 9, 5, -5, -90, 220);
    this._applyCameraTransform();

    this._envRT = buildStudioEnvMap(this.renderer);
    this.scene.environment = this._envRT.texture;
    if ('environmentIntensity' in this.scene) {
      this.scene.environmentIntensity = STUDIO_THEMES.day.envInt;
    }

    this._textures = {
      deskOak: createDeskOakTexture(),
      zenGravel: createZenGravelTexture(),
      codeScreen: createCodeMonitorTexture(),
      deskWash: createDeskWashTexture(),
      mullion: createWindowMullionTexture(),
      plinthShadow: createPlinthShadowTexture(),
      oakFloor: null,
    };

    this._archGroup = new THREE.Group();
    this._campusGroup = new THREE.Group();
    this._campusGroup.visible = false;
    this.scene.add(this._archGroup);
    this.scene.add(this._campusGroup);
  }

  _initBackdropAndLights() {
    const t = STUDIO_THEMES.day;

    this._backdropMat = new THREE.MeshStandardMaterial({
      color: t.backdropFloor,
      roughness: 0.94,
      metalness: 0.0,
    });
    this._backdropFloor = new THREE.Mesh(new THREE.PlaneGeometry(260, 260), this._backdropMat);
    this._backdropFloor.rotation.x = -Math.PI / 2;
    this._backdropFloor.position.y = 0;
    this._backdropFloor.receiveShadow = true;
    this.scene.add(this._backdropFloor);

    this._mullionMat = new THREE.MeshBasicMaterial({
      map: this._textures.mullion,
      transparent: true,
      opacity: t.mullionOpacity,
      depthWrite: false,
    });
    this._mullionPlane = new THREE.Mesh(new THREE.PlaneGeometry(42, 42), this._mullionMat);
    this._mullionPlane.rotation.x = -Math.PI / 2;
    this._mullionPlane.position.set(-4.5, 0.003, -2.5);
    this.scene.add(this._mullionPlane);

    this._plinthShadowMat = new THREE.MeshBasicMaterial({
      map: this._textures.plinthShadow,
      transparent: true,
      opacity: t.shadowOpacity,
      depthWrite: false,
    });
    this._plinthShadowPlane = new THREE.Mesh(new THREE.PlaneGeometry(1, 1), this._plinthShadowMat);
    this._plinthShadowPlane.rotation.x = -Math.PI / 2;
    this._plinthShadowPlane.position.set(0.45, 0.005, 0.12);
    this.scene.add(this._plinthShadowPlane);

    this._hemiLight = new THREE.HemisphereLight(t.hemiSky, t.hemiGround, t.hemiInt);
    this.scene.add(this._hemiLight);

    this._keyLight = new THREE.DirectionalLight(t.keyColor, t.keyInt);
    this._keyLight.position.set(-16, 25, 6);
    this._keyLight.castShadow = true;
    this._keyLight.shadow.mapSize.set(2048, 2048);
    this._keyLight.shadow.camera.near = 2;
    this._keyLight.shadow.camera.far = 90;
    this._keyLight.shadow.bias = -0.00045;
    this._keyLight.shadow.normalBias = 0.026;
    this._keyLight.shadow.radius = 2.6;
    this.scene.add(this._keyLight);
    this.scene.add(this._keyLight.target);

    this._fillLight = new THREE.DirectionalLight(t.fillColor, t.fillInt);
    this._fillLight.position.set(16, 13, -12);
    this.scene.add(this._fillLight);
  }

  _initInstancedPools() {
    this._geos = buildStudioGeometries();
    this._instancedMeshes = [];
    const d = STUDIO_THEMES.day;

    const makeInstanced = (geo, mat, castShadow = true, receiveShadow = true, capacity = MAX_INSTANCES) => {
      const mesh = new THREE.InstancedMesh(geo, mat, capacity);
      mesh.count = 0;
      mesh.castShadow = castShadow;
      mesh.receiveShadow = receiveShadow;
      mesh.frustumCulled = false;
      mesh.boundingSphere = new THREE.Sphere(new THREE.Vector3(0, 1.5, 0), 110);
      mesh.instanceMatrix.setUsage(THREE.DynamicDrawUsage);
      this.scene.add(mesh);
      this._instancedMeshes.push(mesh);
      return mesh;
    };

    // Shared materials (kept clean for instant & blended theme transitions + disposal)
    this._mats = {
      wall: new THREE.MeshStandardMaterial({ color: d.wall, roughness: 0.88, metalness: 0.0 }),
      wallCap: new THREE.MeshStandardMaterial({ color: d.wallCap, roughness: 0.82, metalness: 0.0 }),
      plinthRim: new THREE.MeshStandardMaterial({ color: d.plinthRim, roughness: 0.84, metalness: 0.0 }),
      oakFloor: new THREE.MeshStandardMaterial({ color: d.oakTint, roughness: 0.62, metalness: 0.02 }),

      deskOak: new THREE.MeshStandardMaterial({ map: this._textures.deskOak, roughness: 0.56, metalness: 0.02 }),
      metal: new THREE.MeshStandardMaterial({ color: 0xbec3ca, roughness: 0.34, metalness: 0.68 }),
      charcoal: new THREE.MeshStandardMaterial({ color: 0x262a31, roughness: 0.42, metalness: 0.18 }),
      monitorScreen: new THREE.MeshBasicMaterial({ map: this._textures.codeScreen }),
      monitorStatusBar: new THREE.MeshBasicMaterial({ color: 0xffffff }),
      deskStatusWash: new THREE.MeshBasicMaterial({
        map: this._textures.deskWash,
        color: 0xffffff,
        transparent: true,
        opacity: 0.14,
        depthWrite: false,
      }),
      plantPot: new THREE.MeshStandardMaterial({ color: 0xf4f1eb, roughness: 0.52, metalness: 0.0 }),
      plantFoliage: new THREE.MeshStandardMaterial({ color: 0x6f8e76, roughness: 0.78, metalness: 0.0 }),

      chairShell: new THREE.MeshStandardMaterial({ color: 0xf2efe9, roughness: 0.56, metalness: 0.02 }),
      chairBase: new THREE.MeshStandardMaterial({ color: 0x686e78, roughness: 0.36, metalness: 0.62 }),

      // Architectural Room Furniture & Courtyard Materials
      bronzeFrame: new THREE.MeshStandardMaterial({ color: d.bronzeFrame, roughness: 0.42, metalness: 0.55 }),
      frostedGlass: new THREE.MeshStandardMaterial({
        color: d.frostedGlass, roughness: 0.24, metalness: 0.06,
        transparent: true, opacity: d.frostedOpacity, side: THREE.DoubleSide, depthWrite: false,
      }),
      windowGlass: new THREE.MeshStandardMaterial({
        color: d.windowGlass, roughness: 0.08, metalness: 0.12,
        transparent: true, opacity: d.windowOpacity, side: THREE.DoubleSide, depthWrite: false,
      }),
      serverChassis: new THREE.MeshStandardMaterial({ color: d.serverChassis, roughness: 0.46, metalness: 0.26 }),
      serverTrim: new THREE.MeshStandardMaterial({ color: d.serverTrim, roughness: 0.38, metalness: 0.42 }),
      serverLed: new THREE.MeshBasicMaterial({ color: 0xffffff }),
      holoTable: new THREE.MeshStandardMaterial({ color: d.holoTable, roughness: 0.48, metalness: 0.14 }),
      holoTableTop: new THREE.MeshStandardMaterial({ color: d.holoTableTop, roughness: 0.34, metalness: 0.24 }),
      brassAccent: new THREE.MeshStandardMaterial({ color: 0xc99c62, roughness: 0.30, metalness: 0.72 }),
      holoWire: new THREE.LineBasicMaterial({ color: d.holoWire, transparent: true, opacity: 0.78, depthWrite: false }),
      holoCore: new THREE.MeshBasicMaterial({ color: d.holoCore, transparent: true, opacity: 0.11, side: THREE.DoubleSide, depthWrite: false }),
      podShell: new THREE.MeshStandardMaterial({ color: d.podShell, roughness: 0.44, metalness: 0.22 }),
      podCradle: new THREE.MeshStandardMaterial({ color: d.podCradle, roughness: 0.66, metalness: 0.04 }),
      podStrip: new THREE.MeshBasicMaterial({ color: d.podStrip }),
      terrazzo: new THREE.MeshStandardMaterial({ color: d.terrazzo, roughness: 0.76, metalness: 0.02 }),
      rugIvory: new THREE.MeshStandardMaterial({ color: d.rugIvory, roughness: 0.94, metalness: 0.0 }),
      sofaBoucle: new THREE.MeshStandardMaterial({ color: d.sofaBoucle, roughness: 0.90, metalness: 0.0 }),
      sofaCushionA: new THREE.MeshStandardMaterial({ color: d.sofaCushionA, roughness: 0.84, metalness: 0.0 }),
      sofaCushionB: new THREE.MeshStandardMaterial({ color: d.sofaCushionB, roughness: 0.84, metalness: 0.0 }),
      oakShelf: new THREE.MeshStandardMaterial({ color: d.oakShelf, roughness: 0.56, metalness: 0.02 }),
      espressoCounter: new THREE.MeshStandardMaterial({ color: d.espressoCounter, roughness: 0.52, metalness: 0.06 }),
      bookIvory: new THREE.MeshStandardMaterial({ color: 0xece6db, roughness: 0.72, metalness: 0.0 }),
      bookTerra: new THREE.MeshStandardMaterial({ color: 0xc96f4d, roughness: 0.68, metalness: 0.0 }),
      bookSage: new THREE.MeshStandardMaterial({ color: 0x76927f, roughness: 0.72, metalness: 0.0 }),
      bookCharcoal: new THREE.MeshStandardMaterial({ color: 0x3a3f47, roughness: 0.62, metalness: 0.08 }),
      lampGlow: new THREE.MeshBasicMaterial({ color: d.lampGlow }),
      gardenGravel: new THREE.MeshStandardMaterial({ map: this._textures.zenGravel, color: d.gardenGravel, roughness: 0.94, metalness: 0.0 }),
      gardenStone: new THREE.MeshStandardMaterial({ color: d.gardenStone, roughness: 0.84, metalness: 0.04 }),
      gardenMoss: new THREE.MeshStandardMaterial({ color: d.gardenMoss, roughness: 0.88, metalness: 0.0 }),
      gardenWater: new THREE.MeshStandardMaterial({ color: d.gardenWater, roughness: 0.10, metalness: 0.22 }),
      mapleFoliage: new THREE.MeshStandardMaterial({ color: d.mapleFoliage, roughness: 0.76, metalness: 0.0 }),
      mapleAccent: new THREE.MeshStandardMaterial({ color: d.mapleAccent, roughness: 0.76, metalness: 0.0 }),

      // Multi-material 4-layer industrial CMF for Lead Robots
      robotShell: new THREE.MeshStandardMaterial({ color: 0xffffff, roughness: 0.28, metalness: 0.10 }),
      robotCowl: new THREE.MeshStandardMaterial({ color: 0xf4f0e8, roughness: 0.34, metalness: 0.04 }),
      robotFrame: new THREE.MeshStandardMaterial({ color: 0x242830, roughness: 0.36, metalness: 0.72 }),
      robotHardware: new THREE.MeshStandardMaterial({ color: 0xc8aa74, roughness: 0.26, metalness: 0.84 }),
      robotVisor: new THREE.MeshStandardMaterial({ color: 0x0e1117, roughness: 0.10, metalness: 0.28 }),
      robotEyes: new THREE.MeshBasicMaterial({ color: 0xffffff }),
      robotHalo: new THREE.MeshBasicMaterial({ color: 0xffffff, transparent: true, opacity: 0.78, side: THREE.DoubleSide, depthWrite: false }),

      // Grounded Mini Companion Bot & Compact Squad Status Pip materials
      droneBody: new THREE.MeshStandardMaterial({ color: 0x2a2e36, roughness: 0.36, metalness: 0.56 }),
      droneAccent: new THREE.MeshStandardMaterial({ color: 0xffffff, roughness: 0.32, metalness: 0.36 }),
      droneOptics: new THREE.MeshStandardMaterial({ color: 0x0e1117, roughness: 0.09, metalness: 0.34 }),
      droneLed: new THREE.MeshBasicMaterial({ color: 0xffffff }),

      arcPacket: new THREE.MeshBasicMaterial({ color: 0xffffff }),

      // Campus backdrop materials
      campusStone: new THREE.MeshStandardMaterial({ color: d.campusStone, roughness: 0.90, metalness: 0.0 }),
      campusPath: new THREE.MeshStandardMaterial({ color: d.campusPath, roughness: 0.86, metalness: 0.0 }),
      campusPool: new THREE.MeshStandardMaterial({ color: d.campusPool, roughness: 0.14, metalness: 0.12 }),
      campusFoliage: new THREE.MeshStandardMaterial({ color: d.campusFoliage, roughness: 0.76, metalness: 0.0 }),
      campusTrunk: new THREE.MeshStandardMaterial({ color: 0x7b634e, roughness: 0.85, metalness: 0.0 }),
    };

    // Desk & chair instanced pools
    this.deskTopMesh = makeInstanced(this._geos.deskTopGeo, this._mats.deskOak, true, true);
    this.deskMetalMesh = makeInstanced(this._geos.deskMetalGeo, this._mats.metal, true, true);
    this.deskHardwareMesh = makeInstanced(this._geos.deskHardwareGeo, this._mats.charcoal, true, true);
    this.monitorScreenMesh = makeInstanced(this._geos.monitorScreenGeo, this._mats.monitorScreen, false, false);
    this.monitorStatusBarMesh = makeInstanced(this._geos.monitorStatusBarGeo, this._mats.monitorStatusBar, false, false);
    this.deskStatusWashMesh = makeInstanced(this._geos.deskStatusWashGeo, this._mats.deskStatusWash, false, false);
    this.plantPotMesh = makeInstanced(this._geos.plantPotGeo, this._mats.plantPot, true, true);
    this.plantFoliageMesh = makeInstanced(this._geos.plantFoliageGeo, this._mats.plantFoliage, true, true);

    this.chairShellMesh = makeInstanced(this._geos.chairShellGeo, this._mats.chairShell, true, true);
    this.chairBaseMesh = makeInstanced(this._geos.chairBaseGeo, this._mats.chairBase, true, true);

    // Precision Mechanical Lead Robots — Torso + Dorsal Compute Pack + Spinning Turbine
    this.robotTorsoShellMesh = makeInstanced(this._geos.robotTorsoShellGeo, this._mats.robotShell, true, true);
    this.robotTorsoCowlMesh = makeInstanced(this._geos.robotTorsoCowlGeo, this._mats.robotCowl, true, true);
    this.robotTorsoFrameMesh = makeInstanced(this._geos.robotTorsoFrameGeo, this._mats.robotFrame, true, true);
    this.robotTorsoHardwareMesh = makeInstanced(this._geos.robotTorsoHardwareGeo, this._mats.robotHardware, false, true);
    this.robotTorsoLedMesh = makeInstanced(this._geos.robotTorsoLedGeo, this._mats.robotEyes, false, false);
    this.robotTurbineMesh = makeInstanced(this._geos.robotTurbineGeo, this._mats.robotHardware, false, false);

    // Seated Lower Leg Assembly
    this.robotSeatedLegsShellMesh = makeInstanced(this._geos.robotSeatedLegsShellGeo, this._mats.robotShell, true, true);
    this.robotSeatedLegsCowlMesh = makeInstanced(this._geos.robotSeatedLegsCowlGeo, this._mats.robotCowl, true, true);
    this.robotSeatedLegsFrameMesh = makeInstanced(this._geos.robotSeatedLegsFrameGeo, this._mats.robotFrame, true, true);
    this.robotSeatedLegsHardwareMesh = makeInstanced(this._geos.robotSeatedLegsHardwareGeo, this._mats.robotHardware, false, true);

    // Independent Standing / Bipedal Walking Legs (2 instances per standing robot!)
    this.robotLegShellMesh = makeInstanced(this._geos.robotLegShellGeo, this._mats.robotShell, true, true, MAX_INSTANCES * 2);
    this.robotLegCowlMesh = makeInstanced(this._geos.robotLegCowlGeo, this._mats.robotCowl, true, true, MAX_INSTANCES * 2);
    this.robotLegFrameMesh = makeInstanced(this._geos.robotLegFrameGeo, this._mats.robotFrame, true, true, MAX_INSTANCES * 2);
    this.robotLegHardwareMesh = makeInstanced(this._geos.robotLegHardwareGeo, this._mats.robotHardware, false, true, MAX_INSTANCES * 2);

    // Sculpted Mechanical Head + Visor + Pill Eyes + Antenna Beacon
    this.robotHeadShellMesh = makeInstanced(this._geos.robotHeadShellGeo, this._mats.robotShell, true, true);
    this.robotHeadCowlMesh = makeInstanced(this._geos.robotHeadCowlGeo, this._mats.robotCowl, true, true);
    this.robotHeadFrameMesh = makeInstanced(this._geos.robotHeadFrameGeo, this._mats.robotFrame, true, true);
    this.robotHeadHardwareMesh = makeInstanced(this._geos.robotHeadHardwareGeo, this._mats.robotHardware, false, true);
    this.robotVisorMesh = makeInstanced(this._geos.robotVisorGeo, this._mats.robotVisor, false, false);
    this.robotEyesMesh = makeInstanced(this._geos.robotEyesGeo, this._mats.robotEyes, false, false);
    this.robotHeadBeaconMesh = makeInstanced(this._geos.robotHeadBeaconGeo, this._mats.robotEyes, false, false);

    // Articulated Mechanical Left & Right Arms + Gripper Hands
    this.robotLeftArmShellMesh = makeInstanced(this._geos.robotLeftArmShellGeo, this._mats.robotShell, true, true);
    this.robotLeftArmFrameMesh = makeInstanced(this._geos.robotLeftArmFrameGeo, this._mats.robotFrame, true, true);
    this.robotLeftArmHardwareMesh = makeInstanced(this._geos.robotLeftArmHardwareGeo, this._mats.robotHardware, false, true);
    this.robotRightArmShellMesh = makeInstanced(this._geos.robotRightArmShellGeo, this._mats.robotShell, true, true);
    this.robotRightArmFrameMesh = makeInstanced(this._geos.robotRightArmFrameGeo, this._mats.robotFrame, true, true);
    this.robotRightArmHardwareMesh = makeInstanced(this._geos.robotRightArmHardwareGeo, this._mats.robotHardware, false, true);

    this.robotHaloMesh = makeInstanced(this._geos.robotHaloGeo, this._mats.robotHalo, false, false, MAX_INSTANCES * 2);

    // Grounded Dieter Rams Mini Companion Bots (Full Subagent Mode)
    this.subBotBodyMesh = makeInstanced(this._geos.subBotBodyGeo, this._mats.droneBody, true, true);
    this.subBotAccentMesh = makeInstanced(this._geos.subBotAccentGeo, this._mats.droneAccent, false, true);
    this.subBotHardwareMesh = makeInstanced(this._geos.subBotHardwareGeo, this._mats.robotHardware, false, true);
    this.subBotOpticsMesh = makeInstanced(this._geos.subBotOpticsGeo, this._mats.droneOptics, false, false);
    this.subBotLedMesh = makeInstanced(this._geos.subBotLedGeo, this._mats.droneLed, false, false);

    // Compact Architectural Squad Status Pips (Condensed Large-Fleet Mode)
    this.subPipBodyMesh = makeInstanced(this._geos.subPipBodyGeo, this._mats.droneBody, true, true);
    this.subPipRimMesh = makeInstanced(this._geos.subPipRimGeo, this._mats.droneAccent, false, true);
    this.subPipLedMesh = makeInstanced(this._geos.subPipLedGeo, this._mats.droneLed, false, false);

    // Luminous gliding data-packet orbs along parabolic parent-child arcs
    this.arcPacketMesh = makeInstanced(this._geos.arcPacketGeo, this._mats.arcPacket, false, false);

    // Initialize instanceColor buffers upfront
    const white = new THREE.Color(0xffffff);
    const colorMeshes = [
      this.monitorStatusBarMesh, this.deskStatusWashMesh,
      this.robotTorsoShellMesh, this.robotTorsoLedMesh,
      this.robotSeatedLegsShellMesh, this.robotLegShellMesh,
      this.robotHeadShellMesh, this.robotEyesMesh, this.robotHeadBeaconMesh,
      this.robotLeftArmShellMesh, this.robotRightArmShellMesh,
      this.robotHaloMesh,
      this.subBotAccentMesh, this.subBotLedMesh,
      this.subPipRimMesh, this.subPipLedMesh,
      this.arcPacketMesh,
    ];
    for (const m of colorMeshes) {
      m.setColorAt(0, white);
      if (m.instanceColor) m.instanceColor.setUsage(THREE.DynamicDrawUsage);
    }
  }

  _initArcSystems() {
    const maxVerts = MAX_ARCS * ARC_SEGMENTS * 2;
    this._arcPosArr = new Float32Array(maxVerts * 3);
    this._arcColArr = new Float32Array(maxVerts * 3);
    const arcGeo = new THREE.BufferGeometry();
    arcGeo.setAttribute('position', new THREE.BufferAttribute(this._arcPosArr, 3).setUsage(THREE.DynamicDrawUsage));
    arcGeo.setAttribute('color', new THREE.BufferAttribute(this._arcColArr, 3).setUsage(THREE.DynamicDrawUsage));
    arcGeo.setDrawRange(0, 0);

    this._arcMat = new THREE.LineBasicMaterial({
      vertexColors: true,
      transparent: true,
      opacity: 0.92,
      depthWrite: false,
    });
    this._arcLines = new THREE.LineSegments(arcGeo, this._arcMat);
    this._arcLines.frustumCulled = false;
    this.scene.add(this._arcLines);

    const glowVerts = 48 * ARC_SEGMENTS * 2;
    this._arcGlowPosArr = new Float32Array(glowVerts * 3);
    this._arcGlowColArr = new Float32Array(glowVerts * 3);
    const glowGeo = new THREE.BufferGeometry();
    glowGeo.setAttribute('position', new THREE.BufferAttribute(this._arcGlowPosArr, 3).setUsage(THREE.DynamicDrawUsage));
    glowGeo.setAttribute('color', new THREE.BufferAttribute(this._arcGlowColArr, 3).setUsage(THREE.DynamicDrawUsage));
    glowGeo.setDrawRange(0, 0);

    this._arcGlowMat = new THREE.LineBasicMaterial({
      vertexColors: true,
      transparent: true,
      opacity: 0.42,
      depthWrite: false,
    });
    this._arcGlowLines = new THREE.LineSegments(glowGeo, this._arcGlowMat);
    this._arcGlowLines.frustumCulled = false;
    this.scene.add(this._arcGlowLines);

    const confVerts = MAX_CONFLICTS * CONFLICT_SEGMENTS * 2;
    this._confPosArr = new Float32Array(confVerts * 3);
    const confGeo = new THREE.BufferGeometry();
    confGeo.setAttribute('position', new THREE.BufferAttribute(this._confPosArr, 3).setUsage(THREE.DynamicDrawUsage));
    confGeo.setDrawRange(0, 0);

    this._confMat = new THREE.LineBasicMaterial({
      color: 0xe05263,
      transparent: true,
      opacity: 0.88,
      depthWrite: false,
    });
    this._confLines = new THREE.LineSegments(confGeo, this._confMat);
    this._confLines.frustumCulled = false;
    this.scene.add(this._confLines);
  }

  _initEventChipPool() {
    if (!this.labelsLayer) return;
    // Max 4 concurrent comic-strip micro-chips on screen so it stays calm and editorial
    for (let i = 0; i < 4; i++) {
      const el = document.createElement('div');
      el.className = 'event-micro-chip';
      el.style.opacity = '0';
      el.style.display = 'none';
      this.labelsLayer.appendChild(el);
      this._eventChips.push({
        el,
        active: false,
        age: 0,
        life: 2.35,
        evType: 'status',
        entityId: null,
        worldPos: new THREE.Vector3(),
        entity: null,
        yOffset: 0.44,
      });
    }
  }

  _initRoomTags() {
    if (!this.labelsLayer) return;
    for (const r of ROOM_TAG_DEFS) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'room-tag is-empty';
      btn.dataset.room = r.id;
      btn.dataset.state = r.state;
      btn.style.display = 'none';
      btn.style.zIndex = '2';
      btn.innerHTML = `<i class="dot state-${r.state}"></i><span class="rt-name">${escapeHtml(r.name)}</span><span class="rt-sep">·</span><span class="rt-status">${escapeHtml(r.status)}</span><span class="rt-count">0</span>`;
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        this.setCameraPreset(r.preset);
      });
      this.labelsLayer.appendChild(btn);
      this._roomTags.push({
        def: r,
        el: btn,
        countEl: btn.querySelector('.rt-count'),
        worldPos: new THREE.Vector3(r.pos[0], r.pos[1], r.pos[2]),
        lastCount: -1,
      });
    }
  }

  _updateRoomTagCounts(visibleLeads, visibleSubs) {
    if (!this._roomTags || this._roomTags.length === 0) return;
    const counts = {
      server: 0,
      holo: 0,
      desks: 0,
      pods: visibleSubs.length,
      archive: 0,
      lounge: 0,
    };
    for (let i = 0; i < visibleLeads.length; i++) {
      const st = visibleLeads[i].state || 'idle';
      if (st === 'running_cmd') counts.server++;
      else if (st === 'thinking') counts.holo++;
      else if (st === 'reading') counts.archive++;
      else if (st === 'idle') counts.lounge++;
      else counts.desks++; // coding, waiting, error
    }
    for (let i = 0; i < this._roomTags.length; i++) {
      const tag = this._roomTags[i];
      const count = counts[tag.def.id] || 0;
      if (tag.lastCount !== count) {
        tag.lastCount = count;
        if (tag.countEl) tag.countEl.textContent = String(count);
        tag.el.classList.toggle('is-empty', count === 0);
      }
    }
  }

  // --------------------------------------------------------------------------
  // 100-Agent Architectural Floorplan Mini-Map (Auto-Shown for > 15 Agents)
  // --------------------------------------------------------------------------

  _initMiniMap() {
    const parent = this.canvas?.parentElement;
    if (!parent) return;

    const mm = document.createElement('canvas');
    mm.className = 'studio-minimap hidden';
    mm.width = 328;
    mm.height = 264;
    mm.setAttribute('aria-label', 'Campus floorplan mini-map');
    mm.title = 'Click anywhere on mini-map to jump camera';
    Object.assign(mm.style, {
      position: 'absolute',
      left: '18px',
      bottom: '18px',
      width: '164px',
      height: '132px',
      zIndex: '12',
      borderRadius: '11px',
      cursor: 'crosshair',
      pointerEvents: 'auto',
      userSelect: 'none',
      touchAction: 'none',
      transition: 'border-color 0.18s ease, box-shadow 0.18s ease',
    });

    this._onMiniMapMouseDown = (e) => {
      if (e.button !== 0) return;
      e.stopPropagation();
      e.preventDefault();
      this._miniMapDrag = true;
      this._jumpFromMiniMap(e.clientX, e.clientY);
    };
    this._onMiniMapMouseMove = (e) => {
      if (!this._miniMapDrag) return;
      e.preventDefault();
      this._jumpFromMiniMap(e.clientX, e.clientY);
    };
    this._onMiniMapMouseUp = () => {
      this._miniMapDrag = false;
    };
    this._onMiniMapTouchStart = (e) => {
      if (!e.touches || e.touches.length === 0) return;
      e.stopPropagation();
      e.preventDefault();
      this._miniMapDrag = true;
      this._jumpFromMiniMap(e.touches[0].clientX, e.touches[0].clientY);
    };
    this._onMiniMapTouchMove = (e) => {
      if (!this._miniMapDrag || !e.touches || e.touches.length === 0) return;
      e.stopPropagation();
      e.preventDefault();
      this._jumpFromMiniMap(e.touches[0].clientX, e.touches[0].clientY);
    };
    this._onMiniMapTouchEnd = () => {
      this._miniMapDrag = false;
    };

    mm.addEventListener('mousedown', this._onMiniMapMouseDown);
    window.addEventListener('mousemove', this._onMiniMapMouseMove);
    window.addEventListener('mouseup', this._onMiniMapMouseUp);
    mm.addEventListener('touchstart', this._onMiniMapTouchStart, { passive: false });
    mm.addEventListener('touchmove', this._onMiniMapTouchMove, { passive: false });
    mm.addEventListener('touchend', this._onMiniMapTouchEnd, { passive: true });

    parent.appendChild(mm);
    this._miniMapCanvas = mm;
    this._miniMapCtx = mm.getContext('2d');
  }

  _computeMiniMapTransform() {
    const xMin = this._plinthXMin;
    const xMax = this._plinthXMax;
    const zMin = this._plinthZMin;
    const zMax = this._plinthZMax;
    const worldW = Math.max(1, xMax - xMin);
    const worldD = Math.max(1, zMax - zMin);

    const mapLeft = 18;
    const mapTop = 36;
    const availW = 328 - 36;
    const availH = 264 - 54;
    const scale = Math.min(availW / worldW, availH / worldD);
    const drawW = worldW * scale;
    const drawD = worldD * scale;
    const originX = mapLeft + (availW - drawW) * 0.5;
    const originZ = mapTop + (availH - drawD) * 0.5;

    this._miniMapTransform = { xMin, xMax, zMin, zMax, originX, originZ, drawW, drawD, scale };
    return this._miniMapTransform;
  }

  _jumpFromMiniMap(clientX, clientY) {
    const mm = this._miniMapCanvas;
    if (!mm) return;
    const rect = mm.getBoundingClientRect();
    if (!rect || !rect.width || !rect.height) return;
    const tf = this._miniMapTransform || this._computeMiniMapTransform();
    const cx = ((clientX - rect.left) / rect.width) * mm.width;
    const cy = ((clientY - rect.top) / rect.height) * mm.height;
    const wx = THREE.MathUtils.clamp(tf.xMin + (cx - tf.originX) / tf.scale, tf.xMin - 1.5, tf.xMax + 1.5);
    const wz = THREE.MathUtils.clamp(tf.zMin + (cy - tf.originZ) / tf.scale, tf.zMin - 2.0, tf.zMax + 1.5);

    this._cancelAutoModes();
    this.cam.targetLookAt.set(wx, 0.75, wz);
    this._miniMapTimer = 0.10;
  }

  _updateMiniMap(t, dt) {
    const mm = this._miniMapCanvas;
    const ctx = this._miniMapCtx;
    if (!mm || !ctx) return;

    const shouldShow = !this.povMode && (this._gridMode === 'expanded' || this.agents.length > 15);
    if (shouldShow !== this._miniMapVisible) {
      this._miniMapVisible = shouldShow;
      mm.classList.toggle('hidden', !shouldShow);
      if (shouldShow) this._miniMapTimer = 0.12;
    }
    if (!shouldShow) return;

    const themeKey = this.themeMode || 'day';
    if (this._miniMapThemeApplied !== themeKey) {
      this._miniMapThemeApplied = themeKey;
      if (themeKey === 'night') {
        mm.style.border = '1px solid rgba(82, 78, 72, 0.72)';
        mm.style.boxShadow = '0 10px 26px rgba(0, 0, 0, 0.48), 0 1px 3px rgba(0, 0, 0, 0.35)';
      } else if (themeKey === 'sunset') {
        mm.style.border = '1px solid rgba(105, 86, 72, 0.68)';
        mm.style.boxShadow = '0 10px 26px rgba(12, 8, 5, 0.46), 0 1px 3px rgba(12, 8, 5, 0.32)';
      } else {
        mm.style.border = '1px solid rgba(168, 158, 142, 0.58)';
        mm.style.boxShadow = '0 8px 24px rgba(42, 34, 24, 0.10), 0 1px 3px rgba(42, 34, 24, 0.06)';
      }
      this._miniMapTimer = 0.12;
    }

    this._miniMapTimer += dt;
    if (this._miniMapTimer < 0.10) return;
    this._miniMapTimer = 0;

    const pal = themeKey === 'night'
      ? {
          cardBg: '#191917',
          plinthFill: '#21201E',
          hqFill: '#262522',
          wall: '#35332F',
          wallStrong: '#524F49',
          bayGrid: '#35332F',
          headerText: '#9C968D',
          roomLabel: '#67625B',
          terracotta: '#E27A56',
          dotIdle: '#6B707B',
          dotCoding: '#6BA3F7',
          dotExec: '#4DB896',
          dotThink: '#A389E0',
          dotRead: '#67C3D6',
          dotWait: '#F59E0B',
          dotError: '#EF4444',
          outline: 'rgba(18,18,16,0.75)',
        }
      : themeKey === 'sunset'
        ? {
            cardBg: '#221B17',
            plinthFill: '#2B221D',
            hqFill: '#322721',
            wall: '#473B33',
            wallStrong: '#69584C',
            bayGrid: '#473B33',
            headerText: '#B7A494',
            roomLabel: '#7E6A5C',
            terracotta: '#E88358',
            dotIdle: '#7F756D',
            dotCoding: '#6BA3F7',
            dotExec: '#4DB896',
            dotThink: '#A88EE6',
            dotRead: '#67C3D6',
            dotWait: '#F5A623',
            dotError: '#F05A68',
            outline: 'rgba(26,18,14,0.75)',
          }
        : {
            cardBg: '#F8F6F1',
            plinthFill: '#EFECE4',
            hqFill: '#E8E3D9',
            wall: '#DFD9CE',
            wallStrong: '#BDB4A4',
            bayGrid: '#DFD9CE',
            headerText: '#6F695F',
            roomLabel: '#999082',
            terracotta: '#D06B4B',
            dotIdle: '#9A968D',
            dotCoding: '#548DE2',
            dotExec: '#3FA785',
            dotThink: '#8E74CE',
            dotRead: '#44A9BC',
            dotWait: '#E59A1A',
            dotError: '#DF4B5B',
            outline: 'rgba(248,246,241,0.85)',
          };

    const W = mm.width;
    const H = mm.height;
    const tf = this._computeMiniMapTransform();
    const toX = (wx) => tf.originX + (wx - tf.xMin) * tf.scale;
    const toY = (wz) => tf.originZ + (wz - tf.zMin) * tf.scale;

    // 1. Editorial card background
    ctx.clearRect(0, 0, W, H);
    ctx.fillStyle = pal.cardBg;
    ctx.fillRect(0, 0, W, H);

    // Architectural mini header bar
    ctx.font = '600 15px ui-monospace, SFMono-Regular, Menlo, monospace';
    ctx.textBaseline = 'middle';
    ctx.fillStyle = pal.headerText;
    ctx.textAlign = 'left';
    ctx.fillText('FLOORPLAN', 16, 18);
    ctx.textAlign = 'right';
    ctx.fillText(`${this.agents.length} AGENTS`, W - 16, 18);

    ctx.strokeStyle = pal.wall;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(14, 29.5);
    ctx.lineTo(W - 14, 29.5);
    ctx.stroke();

    // 2. Plinth footprint & Core 6-Room HQ floor
    ctx.fillStyle = pal.plinthFill;
    ctx.fillRect(tf.originX, tf.originZ, tf.drawW, tf.drawD);

    const hqX0 = toX(-HQ_HALF_W);
    const hqX1 = toX(HQ_HALF_W);
    const hqZ0 = toY(-HQ_HALF_D);
    const hqZ1 = toY(HQ_HALF_D);
    ctx.fillStyle = pal.hqFill;
    ctx.fillRect(hqX0, hqZ0, hqX1 - hqX0, hqZ1 - hqZ0);

    // 3. Expanded Modular Engineering Bay Grid Lines
    if (this._gridMode === 'expanded') {
      ctx.strokeStyle = pal.bayGrid;
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      // South wing rows & columns
      const totalCols = 3 + this._extraCols;
      for (let r = 0; r < this._extraRows; r++) {
        const gz = toY(HQ_HALF_D + r * BAY_SIZE);
        ctx.moveTo(tf.originX, gz);
        ctx.lineTo(tf.originX + tf.drawW, gz);
      }
      for (let c = 1; c < totalCols; c++) {
        const gx = toX(tf.xMin + c * BAY_SIZE);
        ctx.moveTo(gx, hqZ1);
        ctx.lineTo(gx, tf.originZ + tf.drawD);
      }
      // East wing columns & mid divider
      for (let ec = 0; ec < this._extraCols; ec++) {
        const gx = toX(HQ_HALF_W + ec * BAY_SIZE);
        ctx.moveTo(gx, tf.originZ);
        ctx.lineTo(gx, hqZ1);
      }
      if (this._extraCols > 0) {
        const midZ = toY(-0.4);
        ctx.moveTo(hqX1, midZ);
        ctx.lineTo(tf.originX + tf.drawW, midZ);
      }
      ctx.stroke();
    }

    // 4. Core 6-Room HQ Architectural Partitions & Hologram Table Ring
    ctx.strokeStyle = pal.wallStrong;
    ctx.lineWidth = 1.4;
    ctx.beginPath();
    // Server Vault / Espresso Lounge horizontal wall (x: -7.2 .. -3.4, z = -1.1)
    ctx.moveTo(toX(-7.2), toY(-1.1));
    ctx.lineTo(toX(-3.4), toY(-1.1));
    // Server Vault frosted east glass (x = -2.6, z: -6.0 .. -2.8)
    ctx.moveTo(toX(-2.6), toY(-6.0));
    ctx.lineTo(toX(-2.6), toY(-2.8));
    // Archive / Pod Lab wall (x: 4.6 .. 7.2, z = -1.4)
    ctx.moveTo(toX(4.6), toY(-1.4));
    ctx.lineTo(toX(7.2), toY(-1.4));
    // Pod Lab west frosted glass (x = 3.35, z: 0.25 .. 4.55)
    ctx.moveTo(toX(3.35), toY(0.25));
    ctx.lineTo(toX(3.35), toY(4.55));
    ctx.stroke();

    // Subtle Hologram Briefing Table circle marker
    ctx.strokeStyle = pal.wallStrong;
    ctx.lineWidth = 1.1;
    ctx.beginPath();
    ctx.arc(toX(HOLO_CENTER.x), toY(HOLO_CENTER.z), Math.max(2.5, 1.05 * tf.scale), 0, Math.PI * 2);
    ctx.stroke();

    // Crisp outer plinth perimeter border
    ctx.strokeStyle = pal.wallStrong;
    ctx.lineWidth = 1.6;
    ctx.strokeRect(tf.originX, tf.originZ, tf.drawW, tf.drawD);

    // Subtle "HQ" micro-stamp in core studio if expanded
    if (this._gridMode === 'expanded') {
      ctx.font = '600 12px ui-monospace, SFMono-Regular, Menlo, monospace';
      ctx.fillStyle = pal.roomLabel;
      ctx.textAlign = 'left';
      ctx.fillText('HQ', hqX0 + 5, hqZ0 + 10);
    }

    // 5. Live Agent Status Heat Dots (Pass 1: normal/idle/active, Pass 2: alerts & selected on top)
    const dotColor = (st) => {
      if (st === 'error') return pal.dotError;
      if (st === 'waiting') return pal.dotWait;
      if (st === 'coding') return pal.dotCoding;
      if (st === 'running_cmd') return pal.dotExec;
      if (st === 'thinking') return pal.dotThink;
      if (st === 'reading') return pal.dotRead;
      return pal.dotIdle;
    };

    const priorityDots = [];
    for (const ent of this.robots.values()) {
      const st = ent.agent.state || 'idle';
      const isSelected = ent.id === this.selectedId;
      const isAlert = st === 'error' || st === 'waiting';
      if (isSelected || isAlert) {
        priorityDots.push(ent);
        continue;
      }
      const dx = toX(ent.worldPos.x);
      const dy = toY(ent.worldPos.z);
      const rad = ent.isSubagent ? (ent.renderMode === 'pip' ? 2.1 : 2.7) : 3.7;
      ctx.fillStyle = dotColor(st);
      ctx.beginPath();
      ctx.arc(dx, dy, rad, 0, Math.PI * 2);
      ctx.fill();
    }

    const pulseWave = 0.5 + 0.5 * Math.sin(t * 5.2);
    for (let i = 0; i < priorityDots.length; i++) {
      const ent = priorityDots[i];
      const st = ent.agent.state || 'idle';
      const isSelected = ent.id === this.selectedId;
      const isError = st === 'error';
      const isWaiting = st === 'waiting';
      const dx = toX(ent.worldPos.x);
      const dy = toY(ent.worldPos.z);
      const rad = ent.isSubagent ? (ent.renderMode === 'pip' ? 2.8 : 3.3) : 4.4;

      if (isError || isWaiting) {
        ctx.strokeStyle = isError ? pal.dotError : pal.dotWait;
        ctx.lineWidth = 1.6;
        ctx.globalAlpha = 0.35 + 0.55 * (1 - pulseWave);
        ctx.beginPath();
        ctx.arc(dx, dy, rad + 2.4 + pulseWave * 4.2, 0, Math.PI * 2);
        ctx.stroke();
        ctx.globalAlpha = 1;
      }

      if (isSelected) {
        ctx.strokeStyle = pal.terracotta;
        ctx.lineWidth = 2.0;
        ctx.beginPath();
        ctx.arc(dx, dy, rad + 3.2, 0, Math.PI * 2);
        ctx.stroke();
      }

      ctx.fillStyle = dotColor(st);
      ctx.beginPath();
      ctx.arc(dx, dy, rad, 0, Math.PI * 2);
      ctx.fill();
      ctx.strokeStyle = pal.outline;
      ctx.lineWidth = 1.0;
      ctx.stroke();
    }

    // 6. Subtle Dashed Terracotta Camera Focus Reticle + Frustum Viewport Span
    const lx = toX(this.cam.lookAt.x);
    const ly = toY(this.cam.lookAt.z);
    const aspect = Math.max(0.4, this._viewW / Math.max(1, this._viewH));
    const frustW = Math.min(tf.drawW * 1.15, this.cam.frustum * aspect * tf.scale);
    const frustH = Math.min(tf.drawD * 1.15, (this.cam.frustum / Math.max(0.45, Math.cos(this.cam.phi))) * tf.scale);

    ctx.save();
    ctx.beginPath();
    ctx.rect(6, 31, W - 12, H - 37);
    ctx.clip();

    ctx.translate(lx, ly);
    ctx.rotate(-this.cam.theta);
    ctx.strokeStyle = pal.terracotta;
    ctx.lineWidth = 1.5;
    ctx.setLineDash([5, 4]);
    ctx.globalAlpha = 0.82;
    ctx.strokeRect(-frustW * 0.5, -frustH * 0.5, frustW, frustH);
    ctx.setLineDash([]);

    // Crisp center focus crosshair
    ctx.globalAlpha = 0.95;
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.moveTo(-5, 0); ctx.lineTo(5, 0);
    ctx.moveTo(0, -5); ctx.lineTo(0, 5);
    ctx.stroke();
    ctx.restore();
  }

  // --------------------------------------------------------------------------
  // 6-Room Cutaway HQ + Panoramic Courtyard Garden + Modular Squad Expansion
  // --------------------------------------------------------------------------

  _disposeGroupGeometries(group) {
    while (group.children.length > 0) {
      const child = group.children[0];
      group.remove(child);
      child.traverse?.((node) => {
        if (node.geometry) node.geometry.dispose();
      });
    }
  }

  _rebuildArchitecture(mode, extraCols = 0, extraRows = 0) {
    const key = `${mode}:${extraCols}x${extraRows}`;
    if (this._archKey === key) return;
    this._archKey = key;
    this._gridMode = mode;
    this._extraCols = extraCols;
    this._extraRows = extraRows;
    this._gridCols = 3 + extraCols;
    this._gridRows = 2 + extraRows;

    this._disposeGroupGeometries(this._archGroup);
    this._disposeGroupGeometries(this._campusGroup);
    this._holoSpinGroup = null;
    this._serverLedMesh = null;
    this._serverLedMeta = [];
    this._staticObstacles = [];

    // Core 6-Room HQ ALWAYS stays anchored at x:[-7.2, +7.2], z:[-6.4, +6.4]
    // Expansion grows cleanly eastward (+X) and southward (+Z) in 4.8m modular bays!
    const xMin = -HQ_HALF_W;
    const xMax = HQ_HALF_W + extraCols * BAY_SIZE;
    const zMin = -HQ_HALF_D;
    const zMax = HQ_HALF_D + extraRows * BAY_SIZE;
    const W = xMax - xMin;
    const D = zMax - zMin;
    const centerX = (xMin + xMax) * 0.5;
    const centerZ = (zMin + zMax) * 0.5;

    this._plinthXMin = xMin;
    this._plinthXMax = xMax;
    this._plinthZMin = zMin;
    this._plinthZMax = zMax;
    this._plinthW = W;
    this._plinthD = D;
    this._plinthCenterX = centerX;
    this._plinthCenterZ = centerZ;

    // Oak plank hardwood floor scaled cleanly to plinth footprint
    if (this._textures.oakFloor) this._textures.oakFloor.dispose();
    const repX = Math.max(1.25, W / 10.2);
    const repY = Math.max(1.25, D / 10.2);
    this._textures.oakFloor = createOakFloorTexture(repX, repY, mode === 'hq');
    this._mats.oakFloor.map = this._textures.oakFloor;
    this._mats.oakFloor.needsUpdate = true;

    // 1. Elevated matte-plaster plinth base + crisp oak hardwood floor slab
    const plinthRimMesh = new THREE.Mesh(new THREE.BoxGeometry(W + 0.08, PLINTH_H, D + 0.08), this._mats.plinthRim);
    plinthRimMesh.position.set(centerX, PLINTH_H * 0.5, centerZ);
    plinthRimMesh.castShadow = true;
    plinthRimMesh.receiveShadow = true;
    this._archGroup.add(plinthRimMesh);

    const floorMesh = new THREE.Mesh(new THREE.PlaneGeometry(W - 0.04, D - 0.04), this._mats.oakFloor);
    floorMesh.rotation.x = -Math.PI / 2;
    floorMesh.position.set(centerX, PLINTH_H + 0.002, centerZ);
    floorMesh.receiveShadow = true;
    this._archGroup.add(floorMesh);

    // Contact shadow & sunlit mullion overlay centered on studio footprint
    this._plinthShadowPlane.scale.set(W + 3.2, D + 3.6, 1);
    this._plinthShadowPlane.position.set(centerX + 0.48 + W * 0.015, 0.005, centerZ - 0.35);
    const mullionSpan = Math.max(42, Math.max(W, D) * 3.1);
    this._mullionPlane.scale.set(mullionSpan / 42, mullionSpan / 42, 1);
    this._mullionPlane.position.set(centerX - 4.2, 0.003, centerZ - 2.4);

    // 2. Cutaway Plaster Perimeter L-Walls + Panoramic Window Opening + Interior Partitions
    const wallParts = [];
    const capParts = [];
    const addWall = (cx, cz, lenX, lenZ, h = WALL_H, yBase = PLINTH_H, withCap = true, recordCollider = true) => {
      wallParts.push(transformedGeo(new THREE.BoxGeometry(lenX, h, lenZ), cx, yBase + h * 0.5, cz));
      if (withCap) {
        capParts.push(transformedGeo(new THREE.BoxGeometry(lenX + 0.006, 0.022, lenZ + 0.006), cx, yBase + h + 0.011, cz));
      }
      if (recordCollider && yBase <= PLINTH_H + 0.5) {
        this._staticObstacles.push({
          type: 'box',
          minX: cx - lenX * 0.5,
          maxX: cx + lenX * 0.5,
          minZ: cz - lenZ * 0.5,
          maxZ: cz + lenZ * 0.5,
          isWall: h >= 1.35,
          height: h,
        });
      }
    };

    // Outer back-left wall (-X) full depth
    addWall(xMin + WALL_THICK * 0.5, centerZ, WALL_THICK, D, WALL_H);

    // Outer back-right wall (-Z) SPLIT around Panoramic Courtyard Window (x: -1.6 .. +2.6, 4.2m wide x 2.15m tall!)
    const winX0 = -1.6;
    const winX1 = 2.6;
    const winSillH = 0.14;
    const winOpenH = 2.15;
    const winHeadH = WALL_H - (winSillH + winOpenH); // 0.36m lintel beam
    const zBack = zMin + WALL_THICK * 0.5;

    // Left segment of -Z wall (-7.2 .. -1.6)
    const leftLen = winX0 - xMin;
    addWall(xMin + leftLen * 0.5, zBack, leftLen, WALL_THICK, WALL_H);
    // Right segment of -Z wall (+2.6 .. xMax)
    const rightLen = xMax - winX1;
    addWall(winX1 + rightLen * 0.5, zBack, rightLen, WALL_THICK, WALL_H);
    // Low window sill curb & clean top lintel header spanning x: -1.6 .. +2.6
    const winW = winX1 - winX0;
    const winCX = (winX0 + winX1) * 0.5;
    addWall(winCX, zBack, winW, WALL_THICK, winSillH, PLINTH_H, false, false);
    addWall(winCX, zBack, winW, WALL_THICK, winHeadH, PLINTH_H + winSillH + winOpenH, true, false);
    // Full-height glass + sill + lintel barrier across panoramic window span
    this._staticObstacles.push({
      type: 'box',
      minX: winX0,
      maxX: winX1,
      minZ: zBack - WALL_THICK * 0.5,
      maxZ: zBack + WALL_THICK * 0.5,
      isWall: true,
      height: WALL_H,
    });

    // Interior Cutaway Plaster Partitions inside the 6-Room HQ:
    // A. Partition between Room 1 (Server Vault) & Room 6 (Espresso Lounge): z = -1.1, x: -7.0 .. -3.4
    addWall(-5.2, -1.1, 3.6, 0.20, WALL_H);
    // B. Low clean plaster partition between Room 5 (Archive Gallery) & Room 4 (Pod Lab): z = -1.4, x: +4.6 .. +7.0
    addWall(5.8, -1.4, 2.4, 0.18, 1.56);
    // C. Structural plaster piers framing Room 4 (Pod Lab) west screen at x = +3.35
    addWall(3.35, 0.25, 0.20, 0.36, 2.32);
    addWall(3.35, 4.55, 0.20, 0.36, 2.32);

    // 3. Build Modular Engineering Squad Bays if expanded (> 8 Leads, e.g., Swarm 100!)
    const slots = HQ_DESK_SLOTS.slice();
    if (mode === 'expanded') {
      const divH = 1.48;
      const divT = 0.16;

      // Subtle architectural pier markers separating HQ from South/East expansion wings
      if (extraRows > 0) {
        addWall(-5.2, HQ_HALF_D, 2.8, divT, 1.38);
        addWall(5.3, HQ_HALF_D, 2.6, divT, 1.38);
      }
      if (extraCols > 0) {
        addWall(HQ_HALF_W, -4.4, divT, 2.4, 1.48);
        addWall(HQ_HALF_W, 2.5, divT, 2.6, 1.48);
      }

      let bayIdx = 1;
      const pushBaySlots = (bx, bz) => {
        slots.push(
          { x: bx - 0.35, z: bz - 0.72, yaw:  Math.PI * 0.5, plant: (bayIdx % 2 === 0), bay: bayIdx },
          { x: bx - 0.35, z: bz + 0.72, yaw:  Math.PI * 0.5, plant: false,              bay: bayIdx },
          { x: bx + 0.35, z: bz + 0.72, yaw: -Math.PI * 0.5, plant: (bayIdx % 2 === 1), bay: bayIdx },
          { x: bx + 0.35, z: bz - 0.72, yaw: -Math.PI * 0.5, plant: false,              bay: bayIdx },
        );
        bayIdx++;
      };

      // South Wing Engineering Squad Bays (full width 3 + extraCols columns per row)
      const totalCols = 3 + extraCols;
      for (let r = 0; r < extraRows; r++) {
        const bz = HQ_HALF_D + (r + 0.5) * BAY_SIZE;
        for (let c = 0; c < totalCols; c++) {
          const bx = xMin + (c + 0.5) * BAY_SIZE;
          pushBaySlots(bx, bz);
          if (c > 0) {
            addWall(xMin + c * BAY_SIZE, bz, divT, 2.30, divH);
          }
          if (r > 0) {
            addWall(bx, HQ_HALF_D + r * BAY_SIZE, 2.30, divT, divH);
          }
        }
      }

      // East Wing Engineering Squad Bays beside the HQ (2 bays per east column at z = -3.2 and z = +2.4)
      const eastRowZ = [-3.2, 2.4];
      for (let ec = 0; ec < extraCols; ec++) {
        const bx = HQ_HALF_W + (ec + 0.5) * BAY_SIZE;
        for (let er = 0; er < eastRowZ.length; er++) {
          const bz = eastRowZ[er];
          pushBaySlots(bx, bz);
          if (ec > 0) {
            addWall(HQ_HALF_W + ec * BAY_SIZE, bz, divT, 2.30, divH);
          }
        }
        // Mid divider between the two east bays
        addWall(bx, -0.4, 2.30, divT, divH);
      }
    }
    this._bayDeskSlots = slots;

    const wallMesh = new THREE.Mesh(mergeGeometries(wallParts), this._mats.wall);
    wallMesh.castShadow = true;
    wallMesh.receiveShadow = true;
    this._archGroup.add(wallMesh);

    const capMesh = new THREE.Mesh(mergeGeometries(capParts), this._mats.wallCap);
    capMesh.receiveShadow = true;
    this._archGroup.add(capMesh);

    // 4. Build All 6 Architectural Room Interiors + Panoramic Courtyard Garden
    this._buildGlassPartitionsAndWindow(winX0, winX1, zBack, winSillH, winOpenH);
    this._buildPanoramicCourtyardGarden(zMin);
    this._buildServerVaultRoom();
    this._buildHologramBriefingRoom();
    this._buildSubagentPodLabRoom();
    this._buildArchiveGalleryRoom();
    this._buildEspressoLoungeRoom();

    // Refresh NavGrid immediately with new static architecture & furniture colliders
    this._navSignature = '';
    this._navVersion++;
    this._navGrid.rebuild(
      { xMin: this._plinthXMin, xMax: this._plinthXMax, zMin: this._plinthZMin, zMax: this._plinthZMax },
      this._staticObstacles,
      this._deskObstacles,
    );

    // 5. Build optional 'campus' backdrop surroundings
    this._buildCampusSurroundings(xMin, xMax, zMin, zMax);

    // 6. Tighten directional shadow camera frustum to current studio bounds (including garden!)
    const span = Math.max(W, D + 3.5) * 0.72 + 5.0;
    const sc = this._keyLight.shadow.camera;
    sc.left = -span;
    sc.right = span;
    sc.top = span;
    sc.bottom = -span;
    sc.updateProjectionMatrix();
    this._keyLight.position.set(centerX - 16, 25, centerZ + 6);
    this._keyLight.target.position.set(centerX, 0, centerZ - 1.0);
    this._keyLight.target.updateMatrixWorld();

    if (this.activePreset === 'overview' && !this.followMode && !this.povMode) {
      this.cam.targetFrustum = this._computeOverviewFrustum();
      this.cam.targetLookAt.copy(this._computeOverviewLookAt());
    }
  }

  _buildGlassPartitionsAndWindow(winX0, winX1, zBack, winSillH, winOpenH) {
    const frameParts = [];
    const frostedParts = [];
    const winW = winX1 - winX0;
    const winCX = (winX0 + winX1) * 0.5;
    const winBotY = PLINTH_H + winSillH;
    const winMidY = winBotY + winOpenH * 0.5;
    const winTopY = winBotY + winOpenH;

    // Panoramic Courtyard Window slim anodized bronze perimeter + 2 vertical mullions (3 architectural panes!)
    frameParts.push(
      transformedGeo(new THREE.BoxGeometry(winW + 0.04, 0.055, 0.14), winCX, winBotY + 0.025, zBack),
      transformedGeo(new THREE.BoxGeometry(winW + 0.04, 0.055, 0.14), winCX, winTopY - 0.025, zBack),
      transformedGeo(new THREE.BoxGeometry(0.055, winOpenH, 0.14), winX0 + 0.028, winMidY, zBack),
      transformedGeo(new THREE.BoxGeometry(0.055, winOpenH, 0.14), winX1 - 0.028, winMidY, zBack),
      // Two slim interior vertical mullions
      transformedGeo(new THREE.BoxGeometry(0.042, winOpenH, 0.10), winX0 + winW * 0.333, winMidY, zBack),
      transformedGeo(new THREE.BoxGeometry(0.042, winOpenH, 0.10), winX0 + winW * 0.667, winMidY, zBack),
    );

    // Subtle translucent architectural glass pane for Panoramic Window
    const winPane = new THREE.Mesh(new THREE.PlaneGeometry(winW - 0.08, winOpenH - 0.08), this._mats.windowGlass);
    winPane.position.set(winCX, winMidY, zBack);
    this._archGroup.add(winPane);

    // Frosted Glass Partition 1: Room 1 (Server Vault) East screen at x = -2.6, z: -6.0 .. -2.8
    const svLen = 3.2;
    const svCZ = -4.4;
    const svH = 2.30;
    const svMidY = PLINTH_H + svH * 0.5;
    frameParts.push(
      transformedGeo(new THREE.BoxGeometry(0.055, 0.045, svLen), -2.6, PLINTH_H + 0.022, svCZ),
      transformedGeo(new THREE.BoxGeometry(0.055, 0.048, svLen), -2.6, PLINTH_H + svH, svCZ),
      transformedGeo(new THREE.BoxGeometry(0.055, svH, 0.048), -2.6, svMidY, -6.0),
      transformedGeo(new THREE.BoxGeometry(0.055, svH, 0.048), -2.6, svMidY, -2.8),
      transformedGeo(new THREE.BoxGeometry(0.036, svH, 0.036), -2.6, svMidY, -4.4),
    );
    frostedParts.push(
      transformedGeo(new THREE.BoxGeometry(0.022, svH - 0.08, svLen - 0.08), -2.6, svMidY, svCZ),
    );

    // Frosted Glass Partition 2: Room 4 (Pod Lab) West screen at x = +3.35, z: +0.43 .. +4.37
    const plLen = 3.94;
    const plCZ = 2.40;
    const plH = 2.26;
    const plMidY = PLINTH_H + plH * 0.5;
    frameParts.push(
      transformedGeo(new THREE.BoxGeometry(0.055, 0.045, plLen), 3.35, PLINTH_H + 0.022, plCZ),
      transformedGeo(new THREE.BoxGeometry(0.055, 0.048, plLen), 3.35, PLINTH_H + plH, plCZ),
      transformedGeo(new THREE.BoxGeometry(0.036, plH, 0.036), 3.35, plMidY, 1.74),
      transformedGeo(new THREE.BoxGeometry(0.036, plH, 0.036), 3.35, plMidY, 3.06),
    );
    frostedParts.push(
      transformedGeo(new THREE.BoxGeometry(0.022, plH - 0.08, plLen - 0.06), 3.35, plMidY, plCZ),
    );

    const frameMesh = new THREE.Mesh(mergeGeometries(frameParts), this._mats.bronzeFrame);
    frameMesh.castShadow = true;
    frameMesh.receiveShadow = true;
    this._archGroup.add(frameMesh);

    const frostedMesh = new THREE.Mesh(mergeGeometries(frostedParts), this._mats.frostedGlass);
    this._archGroup.add(frostedMesh);

    // Exact static wall colliders for both frosted-glass partitions
    this._staticObstacles.push(
      { type: 'box', minX: -2.65, maxX: -2.55, minZ: -6.03, maxZ: -2.77, isWall: true, height: svH },
      { type: 'box', minX:  3.30, maxX:  3.40, minZ:  0.43, maxZ:  4.37, isWall: true, height: plH },
    );
  }

  _buildPanoramicCourtyardGarden(zMin) {
    // Serene miniature Japanese/Mediterranean sunlit courtyard garden directly behind the -Z window
    // Always visible in both 'studio' and 'campus' modes! (x: -2.6 .. +3.4, z: -9.4 .. -6.4)
    const gx0 = -2.6;
    const gx1 = 3.4;
    const gz0 = -9.45;
    const gz1 = zMin; // -6.4
    const gw = gx1 - gx0; // 6.0
    const gd = gz1 - gz0; // 3.05
    const gcx = (gx0 + gx1) * 0.5; // +0.4
    const gcz = (gz0 + gz1) * 0.5; // -7.925

    // Architectural plinth tray + crisp stone border curbs
    const trayParts = [
      transformedGeo(new THREE.BoxGeometry(gw + 0.10, PLINTH_H, gd + 0.08), gcx, PLINTH_H * 0.5, gcz - 0.02),
      // Low perimeter stone garden wall/curb along back & sides
      transformedGeo(new THREE.BoxGeometry(gw + 0.10, 0.24, 0.16), gcx, PLINTH_H + 0.12, gz0 + 0.06),
      transformedGeo(new THREE.BoxGeometry(0.16, 0.24, gd), gx0 + 0.06, PLINTH_H + 0.12, gcz),
      transformedGeo(new THREE.BoxGeometry(0.16, 0.24, gd), gx1 - 0.06, PLINTH_H + 0.12, gcz),
    ];
    const trayMesh = new THREE.Mesh(mergeGeometries(trayParts), this._mats.plinthRim);
    trayMesh.castShadow = true;
    trayMesh.receiveShadow = true;
    this._archGroup.add(trayMesh);

    // Warm raked zen gravel bed
    const gravel = new THREE.Mesh(new THREE.PlaneGeometry(gw - 0.28, gd - 0.22), this._mats.gardenGravel);
    gravel.rotation.x = -Math.PI / 2;
    gravel.position.set(gcx, PLINTH_H + 0.014, gcz + 0.04);
    gravel.receiveShadow = true;
    this._archGroup.add(gravel);

    // Calm miniature reflection water basin (x: +0.55 .. +2.25, z: -7.55 .. -6.72)
    const basinCX = 1.42;
    const basinCZ = -7.12;
    const waterMesh = new THREE.Mesh(new THREE.BoxGeometry(1.62, 0.032, 0.78), this._mats.gardenWater);
    waterMesh.position.set(basinCX, PLINTH_H + 0.024, basinCZ);
    waterMesh.receiveShadow = true;
    this._archGroup.add(waterMesh);

    // Basalt stepping stones (5 organic stones) + basin coping + tree stone border + boulders
    const stoneParts = [
      // Thin basalt coping around reflection basin
      transformedGeo(new THREE.BoxGeometry(1.76, 0.055, 0.07), basinCX, PLINTH_H + 0.032, basinCZ - 0.42),
      transformedGeo(new THREE.BoxGeometry(1.76, 0.055, 0.07), basinCX, PLINTH_H + 0.032, basinCZ + 0.42),
      transformedGeo(new THREE.BoxGeometry(0.07, 0.055, 0.90), basinCX - 0.85, PLINTH_H + 0.032, basinCZ),
      transformedGeo(new THREE.BoxGeometry(0.07, 0.055, 0.90), basinCX + 0.85, PLINTH_H + 0.032, basinCZ),
      // Low circular stone border around the sculpted olive/Japanese maple tree
      transformedGeo(new THREE.TorusGeometry(0.68, 0.075, 8, 20), -1.32, PLINTH_H + 0.055, -8.32, Math.PI / 2),
    ];

    // 5 curved basalt stepping stones visible cleanly through the panoramic window
    const stepCoords = [
      [-1.05, -7.02, 0.54, 0.36,  0.14],
      [-0.32, -7.42, 0.58, 0.38, -0.18],
      [ 0.34, -7.95, 0.52, 0.36,  0.10],
      [ 1.15, -8.32, 0.60, 0.40, -0.08],
      [ 2.02, -8.08, 0.50, 0.35,  0.22],
    ];
    for (const [sx, sz, sw, sd, srot] of stepCoords) {
      stoneParts.push(
        transformedGeo(createRoundedBoxGeo(sw, 0.06, sd, 0.025, 2), sx, PLINTH_H + 0.035, sz, 0, srot, 0),
      );
    }

    // Zen garden boulders
    const boulders = [
      [-1.92, -7.45, 0.24, 0.16, 0.20, 0.4],
      [-0.52, -8.62, 0.28, 0.18, 0.22, -0.3],
      [ 2.58, -7.15, 0.26, 0.17, 0.21, 0.7],
      [ 0.20, -6.92, 0.18, 0.12, 0.15, 0.2],
    ];
    for (const [bx, bz, rx, ry, rz, rot] of boulders) {
      stoneParts.push(
        transformedGeo(new THREE.DodecahedronGeometry(1, 1), bx, PLINTH_H + ry * 0.68, bz, 0, rot, 0, rx, ry, rz),
      );
    }

    const stoneMesh = new THREE.Mesh(mergeGeometries(stoneParts), this._mats.gardenStone);
    stoneMesh.castShadow = true;
    stoneMesh.receiveShadow = true;
    this._archGroup.add(stoneMesh);

    // Sculpted moss cushions around tree border & rocks
    const mossParts = [
      transformedGeo(new THREE.SphereGeometry(0.64, 14, 8), -1.32, PLINTH_H + 0.02, -8.32, 0, 0, 0, 1.0, 0.22, 1.0),
      transformedGeo(new THREE.SphereGeometry(0.38, 12, 8), -1.85, PLINTH_H + 0.02, -7.32, 0, 0, 0, 1.1, 0.24, 0.9),
      transformedGeo(new THREE.SphereGeometry(0.46, 12, 8),  2.55, PLINTH_H + 0.02, -8.45, 0, 0, 0, 1.1, 0.24, 1.0),
      transformedGeo(new THREE.SphereGeometry(0.34, 10, 8),  0.10, PLINTH_H + 0.02, -8.72, 0, 0, 0, 1.2, 0.22, 0.85),
    ];
    const mossMesh = new THREE.Mesh(mergeGeometries(mossParts), this._mats.gardenMoss);
    mossMesh.receiveShadow = true;
    this._archGroup.add(mossMesh);

    // Sculpted Olive / Japanese Maple Tree (framed right inside the left panoramic window pane!)
    const tx = -1.32;
    const tz = -8.32;
    const trunkParts = [
      // Graceful subtly curved primary trunk
      transformedGeo(new THREE.CylinderGeometry(0.058, 0.095, 1.15, 10), tx, PLINTH_H + 0.56, tz, 0.06, 0, -0.09),
      // Forking upper branches
      transformedGeo(new THREE.CylinderGeometry(0.032, 0.052, 0.72, 8), tx + 0.16, PLINTH_H + 1.26, tz + 0.08, 0.22, 0, -0.46),
      transformedGeo(new THREE.CylinderGeometry(0.028, 0.048, 0.66, 8), tx - 0.18, PLINTH_H + 1.24, tz - 0.06, -0.18, 0, 0.44),
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.040, 0.56, 8), tx + 0.04, PLINTH_H + 1.38, tz - 0.14, -0.32, 0, -0.12),
      // Secondary bonsai shrub trunk on right side of garden
      transformedGeo(new THREE.CylinderGeometry(0.028, 0.046, 0.42, 8), 2.55, PLINTH_H + 0.24, -8.45, 0.08, 0, 0.14),
    ];
    const trunkMesh = new THREE.Mesh(mergeGeometries(trunkParts), this._mats.campusTrunk);
    trunkMesh.castShadow = true;
    this._archGroup.add(trunkMesh);

    // Layered asymmetrical sculpted foliage clusters (primary & lighter sunlit accent clouds)
    const foliageA = [
      transformedGeo(new THREE.SphereGeometry(0.54, 14, 10), tx + 0.24, PLINTH_H + 1.66, tz + 0.14, 0, 0, 0, 1.24, 0.74, 1.10),
      transformedGeo(new THREE.SphereGeometry(0.46, 12, 10), tx - 0.34, PLINTH_H + 1.56, tz - 0.08, 0, 0, 0, 1.18, 0.70, 1.05),
      transformedGeo(new THREE.SphereGeometry(0.42, 12, 10), tx + 0.06, PLINTH_H + 1.88, tz - 0.18, 0, 0, 0, 1.15, 0.72, 1.05),
      // Dwarf garden shrub on right
      transformedGeo(new THREE.SphereGeometry(0.36, 12, 10), 2.52, PLINTH_H + 0.62, -8.46, 0, 0, 0, 1.22, 0.78, 1.12),
    ];
    const foliageB = [
      transformedGeo(new THREE.SphereGeometry(0.36, 12, 8), tx + 0.48, PLINTH_H + 1.48, tz + 0.28, 0, 0, 0, 1.18, 0.66, 1.02),
      transformedGeo(new THREE.SphereGeometry(0.32, 10, 8), tx - 0.14, PLINTH_H + 1.98, tz + 0.05, 0, 0, 0, 1.14, 0.68, 1.0),
      transformedGeo(new THREE.SphereGeometry(0.24, 10, 8), 2.74, PLINTH_H + 0.48, -8.22, 0, 0, 0, 1.12, 0.72, 1.0),
    ];
    const fMeshA = new THREE.Mesh(mergeGeometries(foliageA), this._mats.mapleFoliage);
    fMeshA.castShadow = true;
    fMeshA.receiveShadow = true;
    this._archGroup.add(fMeshA);

    const fMeshB = new THREE.Mesh(mergeGeometries(foliageB), this._mats.mapleAccent);
    fMeshB.castShadow = true;
    fMeshB.receiveShadow = true;
    this._archGroup.add(fMeshB);
  }

  _buildServerVaultRoom() {
    // Room 1 — Glass Server Vault (x: -7.0 .. -2.6, z: -6.2 .. -1.4)
    // Subtle dark terrazzo floor zone mat under server racks
    const matSlab = new THREE.Mesh(new THREE.PlaneGeometry(3.85, 4.45), this._mats.terrazzo);
    matSlab.rotation.x = -Math.PI / 2;
    matSlab.position.set(-4.95, PLINTH_H + 0.004, -3.75);
    matSlab.receiveShadow = true;
    this._archGroup.add(matSlab);

    // 3 sleek matte-charcoal server rack cabinets along -X wall (x = -6.45, z = -5.1, -3.9, -2.7, facing +X)
    const rackZList = [-5.1, -3.9, -2.7];
    const chassisParts = [];
    const trimParts = [];
    const ledPositions = [];

    for (let r = 0; r < rackZList.length; r++) {
      const rz = rackZList[r];
      const rx = -6.45;
      // Main beveled charcoal cabinet body (depth X = 0.70, width Z = 0.84, height = 2.04)
      chassisParts.push(
        transformedGeo(createRoundedBoxGeo(0.70, 2.04, 0.84, 0.032, 2), rx, PLINTH_H + 1.02, rz),
        // Top acoustic ventilation crown
        transformedGeo(createRoundedBoxGeo(0.60, 0.06, 0.74, 0.016, 1), rx, PLINTH_H + 2.06, rz),
      );

      // Recessed louvered front bezel rails + 6 horizontal blade modules on +X face
      trimParts.push(
        transformedGeo(new THREE.BoxGeometry(0.03, 1.88, 0.045), rx + 0.342, PLINTH_H + 1.01, rz - 0.36),
        transformedGeo(new THREE.BoxGeometry(0.03, 1.88, 0.045), rx + 0.342, PLINTH_H + 1.01, rz + 0.36),
      );
      for (let u = 0; u < 6; u++) {
        const uy = PLINTH_H + 0.28 + u * 0.285;
        trimParts.push(
          transformedGeo(new THREE.BoxGeometry(0.025, 0.18, 0.64), rx + 0.345, uy, rz),
        );
        // 2 status LED dots per rack module (12 LEDs per rack = 36 total!)
        ledPositions.push(
          { x: rx + 0.362, y: uy + 0.03, z: rz - 0.24, rack: r, u, col: 0 },
          { x: rx + 0.362, y: uy + 0.03, z: rz - 0.17, rack: r, u, col: 1 },
        );
      }
    }

    // Clean diagnostic console stand (x = -4.0, z = -5.58, facing +Z)
    const cx = -4.0;
    const cz = -5.58;
    const metalParts = [
      transformedGeo(new THREE.CylinderGeometry(0.18, 0.22, 0.035, 14), cx, PLINTH_H + 0.018, cz),
      transformedGeo(new THREE.CylinderGeometry(0.032, 0.038, 0.94, 10), cx, PLINTH_H + 0.49, cz),
    ];
    chassisParts.push(
      transformedGeo(createRoundedBoxGeo(0.56, 0.032, 0.34, 0.012, 2), cx, PLINTH_H + 0.96, cz + 0.03, 0.32),
    );
    const diagScreen = new THREE.Mesh(new THREE.PlaneGeometry(0.46, 0.25), this._mats.monitorScreen);
    diagScreen.position.set(cx, PLINTH_H + 0.985, cz + 0.045);
    diagScreen.rotation.x = -Math.PI * 0.5 + 0.32;
    this._archGroup.add(diagScreen);

    const chassisMesh = new THREE.Mesh(mergeGeometries(chassisParts), this._mats.serverChassis);
    chassisMesh.castShadow = true;
    chassisMesh.receiveShadow = true;
    this._archGroup.add(chassisMesh);

    const trimMesh = new THREE.Mesh(mergeGeometries(trimParts), this._mats.serverTrim);
    trimMesh.castShadow = true;
    trimMesh.receiveShadow = true;
    this._archGroup.add(trimMesh);

    const metalMesh = new THREE.Mesh(mergeGeometries(metalParts), this._mats.metal);
    metalMesh.castShadow = true;
    this._archGroup.add(metalMesh);

    // Live Animated Server Rack Status LEDs (1 InstancedMesh, 36 tiny glowing dots)
    const ledGeo = new THREE.BoxGeometry(0.014, 0.022, 0.028);
    const ledMesh = new THREE.InstancedMesh(ledGeo, this._mats.serverLed, ledPositions.length);
    ledMesh.frustumCulled = false;
    const palette = [0x4ade80, 0x38bdf8, 0xfbbf24, 0x4ade80];
    for (let i = 0; i < ledPositions.length; i++) {
      const p = ledPositions[i];
      _pos.set(p.x, p.y, p.z);
      _quat.identity();
      _scale.set(1, 1, 1);
      _mat4.compose(_pos, _quat, _scale);
      ledMesh.setMatrixAt(i, _mat4);
      const baseHex = palette[(p.rack * 3 + p.u + p.col) % palette.length];
      ledMesh.setColorAt(i, _colA.setHex(baseHex));
      this._serverLedMeta.push({
        baseHex,
        phase: (i * 1.37 + p.rack * 2.1),
        speed: 1.8 + (i % 5) * 0.65,
      });
    }
    ledMesh.instanceMatrix.needsUpdate = true;
    if (ledMesh.instanceColor) ledMesh.instanceColor.needsUpdate = true;
    this._archGroup.add(ledMesh);
    this._serverLedMesh = ledMesh;

    // Tall potted architectural indoor ficus near Server Vault corner (x = -3.15, z = -5.62)
    const px = -3.15;
    const pz = -5.62;
    const pot = new THREE.Mesh(new THREE.CylinderGeometry(0.21, 0.16, 0.42, 16), this._mats.plantPot);
    pot.position.set(px, PLINTH_H + 0.21, pz);
    pot.castShadow = true;
    pot.receiveShadow = true;
    this._archGroup.add(pot);

    const stem = new THREE.Mesh(new THREE.CylinderGeometry(0.024, 0.036, 0.72, 8), this._mats.campusTrunk);
    stem.position.set(px, PLINTH_H + 0.70, pz);
    stem.castShadow = true;
    this._archGroup.add(stem);

    const leaves = mergeGeometries([
      transformedGeo(new THREE.SphereGeometry(0.24, 10, 8), px, PLINTH_H + 1.16, pz, 0, 0, 0, 1.05, 1.15, 1.05),
      transformedGeo(new THREE.SphereGeometry(0.19, 10, 8), px - 0.14, PLINTH_H + 1.02, pz + 0.12),
      transformedGeo(new THREE.SphereGeometry(0.18, 10, 8), px + 0.14, PLINTH_H + 1.06, pz - 0.10),
      transformedGeo(new THREE.SphereGeometry(0.16, 8, 8),  px + 0.08, PLINTH_H + 1.30, pz + 0.08),
    ]);
    const leafMesh = new THREE.Mesh(leaves, this._mats.plantFoliage);
    leafMesh.castShadow = true;
    leafMesh.receiveShadow = true;
    this._archGroup.add(leafMesh);

    // Exact static colliders for Server Vault racks, diagnostic console & corner ficus
    for (let r = 0; r < rackZList.length; r++) {
      const rz = rackZList[r];
      const rx = -6.45;
      this._staticObstacles.push({
        type: 'box',
        minX: rx - 0.35,
        maxX: rx + 0.36,
        minZ: rz - 0.42,
        maxZ: rz + 0.42,
        isWall: false,
        height: 2.09,
      });
    }
    this._staticObstacles.push(
      { type: 'box', minX: cx - 0.28, maxX: cx + 0.28, minZ: cz - 0.22, maxZ: cz + 0.20, isWall: false, height: 1.00 },
      { type: 'circle', x: px, z: pz, r: 0.26, isWall: false, height: 1.45 },
    );
  }

  _buildHologramBriefingRoom() {
    // Room 2 — Central Hologram Briefing Room (centered at x = 0.1, z = -1.35)
    const hx = HOLO_CENTER.x;
    const hz = HOLO_CENTER.z;

    // Subtle circular architectural floor accent inlay beneath the briefing table
    const floorDisc = new THREE.Mesh(new THREE.CircleGeometry(1.78, 40), this._mats.terrazzo);
    floorDisc.rotation.x = -Math.PI / 2;
    floorDisc.position.set(hx, PLINTH_H + 0.004, hz);
    floorDisc.receiveShadow = true;
    this._archGroup.add(floorDisc);

    // Sculpted circular walnut/charcoal architectural briefing table (radius = 1.05m, height = 0.78m)
    const tableBody = mergeGeometries([
      // Weighted tapered pedestal base
      transformedGeo(new THREE.CylinderGeometry(0.38, 0.54, 0.12, 28), hx, PLINTH_H + 0.06, hz),
      transformedGeo(new THREE.CylinderGeometry(0.30, 0.36, 0.58, 24), hx, PLINTH_H + 0.40, hz),
      // Beveled circular table rim
      transformedGeo(new THREE.CylinderGeometry(1.05, 1.00, 0.095, 40), hx, PLINTH_H + 0.732, hz),
    ]);
    const tableMesh = new THREE.Mesh(tableBody, this._mats.holoTable);
    tableMesh.castShadow = true;
    tableMesh.receiveShadow = true;
    this._archGroup.add(tableMesh);

    // Recessed dark precision emitter glass tabletop surface
    const topDisc = new THREE.Mesh(new THREE.CylinderGeometry(0.92, 0.92, 0.014, 36), this._mats.holoTableTop);
    topDisc.position.set(hx, PLINTH_H + 0.782, hz);
    topDisc.receiveShadow = true;
    this._archGroup.add(topDisc);

    // Slim warm-brass architectural emitter rings
    const brassParts = [
      transformedGeo(new THREE.TorusGeometry(0.92, 0.014, 10, 48), hx, PLINTH_H + 0.788, hz, Math.PI / 2),
      transformedGeo(new THREE.TorusGeometry(0.52, 0.009, 8, 36),  hx, PLINTH_H + 0.790, hz, Math.PI / 2),
    ];
    const brassMesh = new THREE.Mesh(mergeGeometries(brassParts), this._mats.brassAccent);
    this._archGroup.add(brassMesh);

    // Refined slowly-rotating golden-terracotta architectural wireframe building hologram
    const holoGroup = new THREE.Group();
    holoGroup.position.set(hx, PLINTH_H + 0.83, hz);

    // Interlocking modernist architectural pavilion wireframe cluster (EdgesGeometry merged into 1 LineSegments!)
    const boxes = [
      { w: 0.72, h: 0.30, d: 0.54, x:  0.00, y: 0.15, z:  0.00 }, // Main podium
      { w: 0.36, h: 0.62, d: 0.34, x: -0.14, y: 0.31, z: -0.06 }, // Primary tower
      { w: 0.30, h: 0.44, d: 0.38, x:  0.19, y: 0.22, z:  0.07 }, // East wing
      { w: 0.52, h: 0.12, d: 0.18, x:  0.04, y: 0.42, z:  0.12 }, // Cantilever skybridge
    ];
    const segVerts = [];
    const coreParts = [];
    for (const b of boxes) {
      const bg = new THREE.BoxGeometry(b.w, b.h, b.d);
      const eg = new THREE.EdgesGeometry(bg);
      const pos = eg.attributes.position.array;
      for (let i = 0; i < pos.length; i += 3) {
        segVerts.push(pos[i] + b.x, pos[i + 1] + b.y, pos[i + 2] + b.z);
      }
      eg.dispose();
      coreParts.push(transformedGeo(bg, b.x, b.y, b.z));
    }
    // Delicate architectural baseline grid on table surface
    const gridR = 0.48;
    for (let g = -2; g <= 2; g++) {
      const off = g * 0.22;
      segVerts.push(-gridR, 0.005, off, gridR, 0.005, off);
      segVerts.push(off, 0.005, -gridR, off, 0.005, gridR);
    }

    const wireGeo = new THREE.BufferGeometry();
    wireGeo.setAttribute('position', new THREE.Float32BufferAttribute(segVerts, 3));
    const wireMesh = new THREE.LineSegments(wireGeo, this._mats.holoWire);
    holoGroup.add(wireMesh);

    // Subtle translucent warm inner volume core
    const coreMesh = new THREE.Mesh(mergeGeometries(coreParts), this._mats.holoCore);
    holoGroup.add(coreMesh);

    this._archGroup.add(holoGroup);
    this._holoSpinGroup = holoGroup;

    // Exact circular collider for the Hologram Briefing Table
    this._staticObstacles.push({
      type: 'circle',
      x: hx,
      z: hz,
      r: 1.08,
      isWall: false,
      height: 0.85,
    });
  }

  _buildSubagentPodLabRoom() {
    // Room 4 — Subagent Pod Lab (East Wing, x: +3.4 .. +7.0, z: -1.0 .. +6.0)
    // Light terrazzo architectural floor inlay
    const floorInlay = new THREE.Mesh(new THREE.PlaneGeometry(3.45, 6.75), this._mats.terrazzo);
    floorInlay.rotation.x = -Math.PI / 2;
    floorInlay.position.set(5.22, PLINTH_H + 0.004, 2.48);
    floorInlay.receiveShadow = true;
    this._archGroup.add(floorInlay);

    // 4 sculpted recessed Subagent Docking Pods along east edge (x = 6.25, z = 0.2, 1.75, 3.3, 4.85, facing -X)
    const shellParts = [];
    const cradleParts = [];
    const stripParts = [];

    for (const pz of POD_Z_SLOTS) {
      const px = 6.25;
      // Sculpted outer alcove housing: back wall, top canopy overhang, left/right privacy fins, plinth base
      shellParts.push(
        // Back shell wall
        transformedGeo(createRoundedBoxGeo(0.24, 2.08, 1.26, 0.04, 2), px + 0.42, PLINTH_H + 1.04, pz),
        // Upper cantilevered hood canopy
        transformedGeo(createRoundedBoxGeo(1.06, 0.22, 1.26, 0.045, 2), px + 0.02, PLINTH_H + 1.98, pz),
        // Sculpted side privacy fins
        transformedGeo(createRoundedBoxGeo(0.96, 1.96, 0.14, 0.032, 2), px + 0.06, PLINTH_H + 0.98, pz - 0.56),
        transformedGeo(createRoundedBoxGeo(0.96, 1.96, 0.14, 0.032, 2), px + 0.06, PLINTH_H + 0.98, pz + 0.56),
        // Stepped base docking platform
        transformedGeo(createRoundedBoxGeo(1.12, 0.14, 1.26, 0.025, 2), px - 0.02, PLINTH_H + 0.07, pz),
      );

      // Warm-ivory inner recessed bay back-liner + low drone charging cradle disc
      cradleParts.push(
        transformedGeo(createRoundedBoxGeo(0.08, 1.66, 0.96, 0.02, 1), px + 0.27, PLINTH_H + 1.00, pz),
        transformedGeo(new THREE.CylinderGeometry(0.32, 0.36, 0.09, 20), px - 0.02, PLINTH_H + 0.18, pz),
        // Sculpted vertical charging spine rib
        transformedGeo(createRoundedBoxGeo(0.14, 1.24, 0.30, 0.03, 2), px + 0.20, PLINTH_H + 0.84, pz),
      );

      // Slim horizontal terracotta/amber charging status light strip under top canopy lip
      stripParts.push(
        transformedGeo(new THREE.BoxGeometry(0.045, 0.036, 0.72), px - 0.46, PLINTH_H + 1.90, pz),
        transformedGeo(new THREE.RingGeometry(0.24, 0.29, 24), px - 0.02, PLINTH_H + 0.23, pz, -Math.PI / 2),
      );
    }

    const shellMesh = new THREE.Mesh(mergeGeometries(shellParts), this._mats.podShell);
    shellMesh.castShadow = true;
    shellMesh.receiveShadow = true;
    this._archGroup.add(shellMesh);

    const cradleMesh = new THREE.Mesh(mergeGeometries(cradleParts), this._mats.podCradle);
    cradleMesh.castShadow = true;
    cradleMesh.receiveShadow = true;
    this._archGroup.add(cradleMesh);

    const stripMesh = new THREE.Mesh(mergeGeometries(stripParts), this._mats.podStrip);
    this._archGroup.add(stripMesh);

    // Exact static colliders for all 4 Subagent Docking Pods
    for (const pz of POD_Z_SLOTS) {
      const px = 6.25;
      this._staticObstacles.push({
        type: 'box',
        minX: px - 0.58,
        maxX: px + 0.54,
        minZ: pz - 0.63,
        maxZ: pz + 0.63,
        isWall: false,
        height: 2.09,
      });
    }
  }

  _buildArchiveGalleryRoom() {
    // Room 5 — Archive Gallery (Back-Right, x: +3.2 .. +7.0, z: -6.2 .. -1.4)
    // Calm neutral gallery runner rug
    const runner = new THREE.Mesh(new THREE.PlaneGeometry(3.25, 2.05), this._mats.rugIvory);
    runner.rotation.x = -Math.PI / 2;
    runner.position.set(5.05, PLINTH_H + 0.004, -3.95);
    runner.receiveShadow = true;
    this._archGroup.add(runner);

    // 2 Floor-to-ceiling light-oak architectural bookshelves along -Z wall (x = 4.2, 5.75, z = -5.85)
    const shelfCentersX = [4.18, 5.78];
    const shelfZ = -5.86;
    const oakParts = [];
    const bookGroups = [[], [], [], []]; // ivory, terracotta, sage, charcoal
    const accentStrips = [];

    for (let s = 0; s < shelfCentersX.length; s++) {
      const sx = shelfCentersX[s];
      const sw = 1.44;
      const sh = 2.38;
      const sd = 0.42;

      // Side uprights, back panel, top crown, plinth kickplate
      oakParts.push(
        transformedGeo(new THREE.BoxGeometry(0.055, sh, sd), sx - sw * 0.5 + 0.028, PLINTH_H + sh * 0.5, shelfZ),
        transformedGeo(new THREE.BoxGeometry(0.055, sh, sd), sx + sw * 0.5 - 0.028, PLINTH_H + sh * 0.5, shelfZ),
        transformedGeo(new THREE.BoxGeometry(sw, sh, 0.035), sx, PLINTH_H + sh * 0.5, shelfZ - sd * 0.5 + 0.018),
        transformedGeo(new THREE.BoxGeometry(sw, 0.06, sd + 0.02), sx, PLINTH_H + sh - 0.03, shelfZ + 0.01),
        transformedGeo(new THREE.BoxGeometry(sw, 0.12, sd), sx, PLINTH_H + 0.06, shelfZ),
      );

      // Subtle warm recessed valance accent strip
      accentStrips.push(
        transformedGeo(new THREE.BoxGeometry(sw - 0.14, 0.018, 0.03), sx, PLINTH_H + sh - 0.072, shelfZ + 0.12),
      );

      // 5 horizontal oak shelves + neat architectural book volume blocks
      for (let level = 0; level < 5; level++) {
        const sy = PLINTH_H + 0.42 + level * 0.41;
        oakParts.push(
          transformedGeo(new THREE.BoxGeometry(sw - 0.10, 0.032, sd - 0.04), sx, sy, shelfZ + 0.01),
        );

        // Curated grouped architectural monographs on each shelf (leaving clean Dieter Rams breathing gaps)
        let bx = sx - sw * 0.5 + 0.14;
        for (let b = 0; b < 5; b++) {
          const bw = 0.14 + ((s * 3 + level * 5 + b * 7) % 3) * 0.055;
          const bh = 0.21 + ((level * 3 + b * 2 + s) % 4) * 0.032;
          const bd = 0.23 + ((b + level) % 2) * 0.04;
          if (bx + bw > sx + sw * 0.5 - 0.10) break;
          const colorIdx = (s + level * 2 + b) % 4;
          bookGroups[colorIdx].push(
            transformedGeo(new THREE.BoxGeometry(bw, bh, bd), bx + bw * 0.5, sy + 0.016 + bh * 0.5, shelfZ + 0.03),
          );
          bx += bw + ((b === 1 || b === 3) ? 0.095 : 0.024);
        }
      }
    }

    // Minimalist reading lectern / reference console on east gallery edge (x = 6.32, z = -2.55, facing -X)
    const lx = 6.32;
    const lz = -2.55;
    oakParts.push(
      transformedGeo(createRoundedBoxGeo(0.54, 0.042, 0.96, 0.012, 2), lx, PLINTH_H + 0.88, lz, 0, 0, 0.14),
      transformedGeo(new THREE.BoxGeometry(0.05, 0.86, 0.05), lx - 0.20, PLINTH_H + 0.43, lz - 0.40),
      transformedGeo(new THREE.BoxGeometry(0.05, 0.86, 0.05), lx - 0.20, PLINTH_H + 0.43, lz + 0.40),
      transformedGeo(new THREE.BoxGeometry(0.05, 0.88, 0.05), lx + 0.20, PLINTH_H + 0.44, lz - 0.40),
      transformedGeo(new THREE.BoxGeometry(0.05, 0.88, 0.05), lx + 0.20, PLINTH_H + 0.44, lz + 0.40),
    );
    // Open architectural reference folio resting on lectern
    bookGroups[0].push(
      transformedGeo(new THREE.BoxGeometry(0.32, 0.025, 0.44), lx - 0.02, PLINTH_H + 0.915, lz, 0, 0, 0.14),
    );

    const oakMesh = new THREE.Mesh(mergeGeometries(oakParts), this._mats.oakShelf);
    oakMesh.castShadow = true;
    oakMesh.receiveShadow = true;
    this._archGroup.add(oakMesh);

    const bookMats = [this._mats.bookIvory, this._mats.bookTerra, this._mats.bookSage, this._mats.bookCharcoal];
    for (let i = 0; i < 4; i++) {
      if (bookGroups[i].length === 0) continue;
      const bm = new THREE.Mesh(mergeGeometries(bookGroups[i]), bookMats[i]);
      bm.castShadow = true;
      bm.receiveShadow = true;
      this._archGroup.add(bm);
    }

    const accentMesh = new THREE.Mesh(mergeGeometries(accentStrips), this._mats.lampGlow);
    this._archGroup.add(accentMesh);

    // Exact static colliders for Archive Gallery bookshelves & reading lectern
    for (let s = 0; s < shelfCentersX.length; s++) {
      const sx = shelfCentersX[s];
      this._staticObstacles.push({
        type: 'box',
        minX: sx - 0.72,
        maxX: sx + 0.72,
        minZ: shelfZ - 0.21,
        maxZ: shelfZ + 0.21,
        isWall: false,
        height: 2.38,
      });
    }
    this._staticObstacles.push({
      type: 'box',
      minX: lx - 0.27,
      maxX: lx + 0.27,
      minZ: lz - 0.48,
      maxZ: lz + 0.48,
      isWall: false,
      height: 0.94,
    });
  }

  _buildEspressoLoungeRoom() {
    // Room 6 — Espresso Lounge (Front-Left, x: -7.0 .. -2.6, z: +1.0 .. +6.0)
    // Soft woven ivory area rug
    const rug = new THREE.Mesh(new THREE.BoxGeometry(3.30, 0.012, 3.10), this._mats.rugIvory);
    rug.position.set(-5.05, PLINTH_H + 0.006, 4.25);
    rug.receiveShadow = true;
    this._archGroup.add(rug);

    // Warm cream/boucle minimalist L-sofa (tucked neatly in front-left corner around x = -5.7, z = 4.6)
    const sofaParts = [
      // Main run along -X wall (x: -6.68 .. -5.86, z: 3.30 .. 5.45)
      transformedGeo(createRoundedBoxGeo(0.82, 0.24, 2.15, 0.08, 3), -6.26, PLINTH_H + 0.26, 4.38),
      transformedGeo(createRoundedBoxGeo(0.24, 0.44, 2.15, 0.08, 3), -6.58, PLINTH_H + 0.56, 4.38),
      // South return wing (x: -5.95 .. -4.60, z: 4.92 .. 5.64)
      transformedGeo(createRoundedBoxGeo(1.38, 0.24, 0.76, 0.08, 3), -5.26, PLINTH_H + 0.26, 5.26),
      transformedGeo(createRoundedBoxGeo(1.38, 0.44, 0.22, 0.08, 3), -5.26, PLINTH_H + 0.56, 5.56),
      // Soft rounded armrests
      transformedGeo(createRoundedBoxGeo(0.76, 0.32, 0.18, 0.07, 2), -6.26, PLINTH_H + 0.42, 3.34),
      transformedGeo(createRoundedBoxGeo(0.18, 0.32, 0.72, 0.07, 2), -4.60, PLINTH_H + 0.42, 5.26),
    ];
    const sofaMesh = new THREE.Mesh(mergeGeometries(sofaParts), this._mats.sofaBoucle);
    sofaMesh.castShadow = true;
    sofaMesh.receiveShadow = true;
    this._archGroup.add(sofaMesh);

    // Accent throw cushions (terracotta + sage)
    const cushA = new THREE.Mesh(createRoundedBoxGeo(0.14, 0.28, 0.32, 0.055, 2), this._mats.sofaCushionA);
    cushA.position.set(-6.34, PLINTH_H + 0.52, 3.85);
    cushA.rotation.set(0, 0.12, -0.18);
    cushA.castShadow = true;
    this._archGroup.add(cushA);

    const cushB = new THREE.Mesh(createRoundedBoxGeo(0.32, 0.28, 0.14, 0.055, 2), this._mats.sofaCushionB);
    cushB.position.set(-5.30, PLINTH_H + 0.52, 5.34);
    cushB.rotation.set(0.18, -0.14, 0);
    cushB.castShadow = true;
    this._archGroup.add(cushB);

    // Rounded light-oak coffee table (x = -5.02, z = 4.18) + tapered oak sofa legs
    const oakParts = [
      transformedGeo(createRoundedBoxGeo(0.84, 0.044, 0.56, 0.020, 2), -5.02, PLINTH_H + 0.36, 4.18),
      transformedGeo(new THREE.CylinderGeometry(0.020, 0.014, 0.34, 8), -5.34, PLINTH_H + 0.17, 3.96),
      transformedGeo(new THREE.CylinderGeometry(0.020, 0.014, 0.34, 8), -4.70, PLINTH_H + 0.17, 3.96),
      transformedGeo(new THREE.CylinderGeometry(0.020, 0.014, 0.34, 8), -5.34, PLINTH_H + 0.17, 4.40),
      transformedGeo(new THREE.CylinderGeometry(0.020, 0.014, 0.34, 8), -4.70, PLINTH_H + 0.17, 4.40),
      // Sofa feet
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.018, 0.14, 8), -6.54, PLINTH_H + 0.07, 3.44),
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.018, 0.14, 8), -5.94, PLINTH_H + 0.07, 3.44),
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.018, 0.14, 8), -6.54, PLINTH_H + 0.07, 5.52),
      transformedGeo(new THREE.CylinderGeometry(0.024, 0.018, 0.14, 8), -4.68, PLINTH_H + 0.07, 5.52),
    ];
    const oakLoungeMesh = new THREE.Mesh(mergeGeometries(oakParts), this._mats.oakShelf);
    oakLoungeMesh.castShadow = true;
    oakLoungeMesh.receiveShadow = true;
    this._archGroup.add(oakLoungeMesh);

    // 2 tiny terracotta ceramic espresso mugs on coffee table
    const mugParts = [
      transformedGeo(new THREE.CylinderGeometry(0.036, 0.030, 0.072, 12), -5.18, PLINTH_H + 0.418, 4.10),
      transformedGeo(new THREE.CylinderGeometry(0.036, 0.030, 0.072, 12), -4.86, PLINTH_H + 0.418, 4.26),
    ];
    const mugMesh = new THREE.Mesh(mergeGeometries(mugParts), this._mats.bookTerra);
    mugMesh.castShadow = true;
    this._archGroup.add(mugMesh);

    // Sleek compact walnut/brushed-steel espresso bar counter along -X wall (x = -6.38, z = 1.65)
    const barBody = new THREE.Mesh(createRoundedBoxGeo(0.62, 0.88, 1.62, 0.022, 2), this._mats.espressoCounter);
    barBody.position.set(-6.38, PLINTH_H + 0.44, 1.65);
    barBody.castShadow = true;
    barBody.receiveShadow = true;
    this._archGroup.add(barBody);

    const barTop = new THREE.Mesh(createRoundedBoxGeo(0.66, 0.044, 1.66, 0.012, 2), this._mats.holoTableTop);
    barTop.position.set(-6.38, PLINTH_H + 0.90, 1.65);
    barTop.castShadow = true;
    barTop.receiveShadow = true;
    this._archGroup.add(barTop);

    // Matte-charcoal & brushed-steel Dieter Rams espresso machine on bar counter
    const machBody = new THREE.Mesh(createRoundedBoxGeo(0.36, 0.34, 0.50, 0.024, 2), this._mats.serverChassis);
    machBody.position.set(-6.44, PLINTH_H + 1.09, 1.48);
    machBody.castShadow = true;
    this._archGroup.add(machBody);

    const machSteel = mergeGeometries([
      transformedGeo(new THREE.BoxGeometry(0.14, 0.045, 0.42), -6.25, PLINTH_H + 0.945, 1.48),
      transformedGeo(new THREE.CylinderGeometry(0.034, 0.034, 0.08, 10), -6.24, PLINTH_H + 1.12, 1.38),
      transformedGeo(new THREE.CylinderGeometry(0.034, 0.034, 0.08, 10), -6.24, PLINTH_H + 1.12, 1.58),
      // Stacked ceramic espresso cups on warmer tray
      transformedGeo(new THREE.CylinderGeometry(0.034, 0.030, 0.06, 10), -6.44, PLINTH_H + 1.29, 1.36),
      transformedGeo(new THREE.CylinderGeometry(0.034, 0.030, 0.06, 10), -6.44, PLINTH_H + 1.29, 1.48),
    ]);
    const machSteelMesh = new THREE.Mesh(machSteel, this._mats.metal);
    machSteelMesh.castShadow = true;
    this._archGroup.add(machSteelMesh);

    // Warm architectural dome floor lamp in back-left lounge corner (x = -6.50, z = 5.75)
    const lx = -6.50;
    const lz = 5.75;
    const lampStem = mergeGeometries([
      transformedGeo(new THREE.CylinderGeometry(0.16, 0.18, 0.028, 16), lx, PLINTH_H + 0.014, lz),
      transformedGeo(new THREE.CylinderGeometry(0.018, 0.022, 1.58, 10), lx, PLINTH_H + 0.80, lz),
    ]);
    const lampStemMesh = new THREE.Mesh(lampStem, this._mats.brassAccent);
    lampStemMesh.castShadow = true;
    this._archGroup.add(lampStemMesh);

    const lampDome = new THREE.Mesh(
      new THREE.SphereGeometry(0.24, 18, 12, 0, Math.PI * 2, 0, Math.PI * 0.54),
      this._mats.wallCap,
    );
    lampDome.position.set(lx, PLINTH_H + 1.52, lz);
    lampDome.castShadow = true;
    this._archGroup.add(lampDome);

    const lampBulb = new THREE.Mesh(new THREE.SphereGeometry(0.085, 12, 10), this._mats.lampGlow);
    lampBulb.position.set(lx, PLINTH_H + 1.52, lz);
    this._archGroup.add(lampBulb);

    // Exact static colliders for Espresso Lounge L-sofa, coffee table, espresso bar & floor lamp
    this._staticObstacles.push(
      { type: 'box', minX: -6.70, maxX: -5.85, minZ: 3.25, maxZ: 5.67, isWall: false, height: 0.78 },
      { type: 'box', minX: -5.95, maxX: -4.51, minZ: 4.88, maxZ: 5.67, isWall: false, height: 0.78 },
      { type: 'box', minX: -5.44, maxX: -4.60, minZ: 3.90, maxZ: 4.46, isWall: false, height: 0.42 },
      { type: 'box', minX: -6.71, maxX: -6.05, minZ: 0.82, maxZ: 2.48, isWall: false, height: 1.32 },
      { type: 'circle', x: lx, z: lz, r: 0.24, isWall: false, height: 1.76 },
    );
  }

  _buildCampusSurroundings(xMin, xMax, zMin, zMax) {
    const pad = 4.8;
    const cx = (xMin + xMax) * 0.5;
    const cz = (zMin + zMax) * 0.5;
    const cw = (xMax - xMin) + pad * 2;
    const cd = (zMax - zMin) + pad * 2 + 2.4;

    const terrace = new THREE.Mesh(new THREE.BoxGeometry(cw, 0.14, cd), this._mats.campusStone);
    terrace.position.set(cx, 0.07, cz - 1.0);
    terrace.receiveShadow = true;
    this._campusGroup.add(terrace);

    const pathParts = [
      transformedGeo(new THREE.BoxGeometry(cw + 1.8, 0.04, 1.4), cx, 0.02, zMax + pad + 0.9),
      transformedGeo(new THREE.BoxGeometry(1.4, 0.04, cd + 1.8), xMax + pad + 0.9, 0.02, cz - 1.0),
    ];
    const pathMesh = new THREE.Mesh(mergeGeometries(pathParts), this._mats.campusPath);
    pathMesh.receiveShadow = true;
    this._campusGroup.add(pathMesh);

    const pool = new THREE.Mesh(new THREE.BoxGeometry((xMax - xMin) * 0.56, 0.05, 1.35), this._mats.campusPool);
    pool.position.set(cx - 1.0, 0.13, zMax + 2.15);
    pool.receiveShadow = true;
    this._campusGroup.add(pool);

    // Sculpted trees positioned cleanly outside the Panoramic Courtyard Garden footprint!
    const planterParts = [];
    const trunkParts = [];
    const foliageParts = [];
    const treeCoords = [
      [xMin - 2.3, zMin - 2.4],
      [xMin - 2.4, cz],
      [xMin - 2.3, zMax + 2.0],
      [xMax + 2.2, zMin - 2.2],
      [xMax + 2.3, cz + 0.5],
      [xMax + 2.0, zMax + 2.0],
    ];
    for (let i = 0; i < treeCoords.length; i++) {
      const [tx, tz] = treeCoords[i];
      const hScale = 0.88 + (i % 3) * 0.16;
      planterParts.push(transformedGeo(createRoundedBoxGeo(0.95, 0.42, 0.95, 0.06, 2), tx, 0.34, tz));
      trunkParts.push(transformedGeo(new THREE.CylinderGeometry(0.06, 0.09, 0.95 * hScale, 8), tx, 0.92 * hScale, tz));
      foliageParts.push(
        transformedGeo(new THREE.SphereGeometry(0.62 * hScale, 12, 10), tx, 1.55 * hScale, tz, 0, 0, 0, 1.0, 1.18, 1.0),
        transformedGeo(new THREE.SphereGeometry(0.42 * hScale, 10, 8), tx + 0.28, 1.32 * hScale, tz - 0.18),
      );
    }

    const planters = new THREE.Mesh(mergeGeometries(planterParts), this._mats.wall);
    planters.castShadow = true;
    planters.receiveShadow = true;
    this._campusGroup.add(planters);

    const trunks = new THREE.Mesh(mergeGeometries(trunkParts), this._mats.campusTrunk);
    trunks.castShadow = true;
    this._campusGroup.add(trunks);

    const foliage = new THREE.Mesh(mergeGeometries(foliageParts), this._mats.campusFoliage);
    foliage.castShadow = true;
    foliage.receiveShadow = true;
    this._campusGroup.add(foliage);

    this._campusGroup.visible = this.backdropMode === 'campus';
  }

  _computeOverviewFrustum() {
    if (this._gridMode === 'hq') return CAMERA_PRESETS.overview.frustum;
    const maxDim = Math.max(this._plinthW, this._plinthD + 2.6);
    return Math.min(48, maxDim * 0.98 + 2.0);
  }

  _computeOverviewLookAt() {
    if (this._gridMode === 'hq') {
      return new THREE.Vector3(...CAMERA_PRESETS.overview.lookAt);
    }
    return new THREE.Vector3(this._plinthCenterX, 0.75, this._plinthCenterZ - 0.45);
  }

  // --------------------------------------------------------------------------
  // Agent Ingestion, Room Choreography & Auto-Scaling Squad Expansion
  // --------------------------------------------------------------------------

  setAgents(agents) {
    this._rawAgents = Array.isArray(agents) ? agents.slice() : [];
    this._rebuildAgentStage();
  }

  setFocusedSquad(leadId) {
    const next = leadId || null;
    if (this.focusedSquadLeadId === next) return;
    this.focusedSquadLeadId = next;
    this._rebuildAgentStage();
    if (next && this.robots.has(next)) {
      this.focusAgent(next);
    } else if (!next) {
      this.setCameraPreset('overview');
    }
  }

  setHideIdleSubs(hide) {
    const next = Boolean(hide);
    if (this.hideIdleSubs === next) return;
    this.hideIdleSubs = next;
    this._rebuildAgentStage();
  }

  _rebuildAgentStage() {
    const raw = this._rawAgents;
    let hiddenIdleSubs = 0;

    // 1. Optional focused squad filter
    let pool = raw;
    if (this.focusedSquadLeadId) {
      const squadIds = new Set([this.focusedSquadLeadId]);
      let added = true;
      while (added) {
        added = false;
        for (const a of raw) {
          if (a && a.parent_id && squadIds.has(a.parent_id) && !squadIds.has(a.id)) {
            squadIds.add(a.id);
            added = true;
          }
        }
      }
      const filtered = raw.filter((a) => a && squadIds.has(a.id));
      if (filtered.length > 0) {
        pool = filtered;
      } else {
        this.focusedSquadLeadId = null;
      }
    }

    // 2. Optional hide idle subagents filter (always keep selected agent visible)
    const stageList = [];
    for (const a of pool) {
      if (!a || !a.id) continue;
      const isSub = Boolean(a.is_subagent);
      if (this.hideIdleSubs && isSub && a.state === 'idle' && a.id !== this.selectedId) {
        hiddenIdleSubs++;
        continue;
      }
      stageList.push(a);
    }

    // 3. Separate Leads & Subagents
    const leads = [];
    const subs = [];
    for (const a of stageList) {
      if (a.is_subagent) subs.push(a);
      else leads.push(a);
    }

    const capHidden = Math.max(0, leads.length - MAX_INSTANCES) + Math.max(0, subs.length - MAX_INSTANCES);
    const visibleLeads = leads.slice(0, MAX_INSTANCES);
    const visibleSubs = subs.slice(0, MAX_INSTANCES);
    this.agents = visibleLeads.concat(visibleSubs);

    // 4. Core 6-Room HQ (<= 8 Leads or isolated squad) vs HQ + Modular Engineering Wings (> 8 Leads)
    if (visibleLeads.length <= HQ_DESK_SLOTS.length || this.focusedSquadLeadId) {
      this._rebuildArchitecture('hq', 0, 0);
    } else {
      const extraLeads = visibleLeads.length - HQ_DESK_SLOTS.length;
      const extraBaysNeeded = Math.ceil(extraLeads / 4);
      let extraCols = 0;
      let extraRows = 1;
      while (extraRows * (3 + extraCols) + extraCols * 2 < extraBaysNeeded && extraRows < 8) {
        if (extraCols + 1 < extraRows && extraCols < 6) {
          extraCols++;
        } else {
          extraRows++;
        }
      }
      this._rebuildArchitecture('expanded', extraCols, extraRows);
    }

    // 5. Assign stable desk slots to Leads (keeping existing seat assignments reserved!)
    const slots = this._bayDeskSlots;
    const activeLeadIds = new Set(visibleLeads.map((a) => a.id));
    for (const [id, slotIdx] of this._leadSlotMap.entries()) {
      if (!activeLeadIds.has(id) || slotIdx >= slots.length) {
        this._leadSlotMap.delete(id);
      }
    }
    const usedSlots = new Set(this._leadSlotMap.values());
    let nextSlotCursor = 0;
    for (const lead of visibleLeads) {
      if (!this._leadSlotMap.has(lead.id)) {
        while (usedSlots.has(nextSlotCursor) && nextSlotCursor < slots.length) {
          nextSlotCursor++;
        }
        const assigned = Math.min(nextSlotCursor, Math.max(0, slots.length - 1));
        this._leadSlotMap.set(lead.id, assigned);
        usedSlots.add(assigned);
      }
    }

    // 6. Stable room spot choreography assignment (Server Vault / Hologram / Archive / Lounge)
    const claimedSpots = {
      server: new Set(),
      holo: new Set(),
      archive: new Set(),
      lounge: new Set(),
    };
    const assignedRoomSpot = new Map();

    // Clean removed leads from room spot memory
    for (const id of Array.from(this._roomSpotMap.keys())) {
      if (!activeLeadIds.has(id)) this._roomSpotMap.delete(id);
    }

    // Pass A: preserve existing spot if Lead is still in the same room
    for (const lead of visibleLeads) {
      const wantRoom = desiredRoomForState(lead.state || 'idle');
      const prev = this._roomSpotMap.get(lead.id);
      if (wantRoom !== 'desk' && prev && prev.room === wantRoom) {
        const roomList = ROOM_SPOTS[wantRoom];
        if (prev.idx >= 0 && prev.idx < roomList.length && !claimedSpots[wantRoom].has(prev.idx)) {
          claimedSpots[wantRoom].add(prev.idx);
          assignedRoomSpot.set(lead.id, prev);
        }
      } else if (wantRoom === 'desk') {
        this._roomSpotMap.delete(lead.id);
      }
    }

    // Pass B: assign next available free spot in desired room (graceful fallback to desk when room is full!)
    for (const lead of visibleLeads) {
      if (assignedRoomSpot.has(lead.id)) continue;
      const wantRoom = desiredRoomForState(lead.state || 'idle');
      if (wantRoom === 'desk') continue;
      const roomList = ROOM_SPOTS[wantRoom];
      let chosen = -1;
      for (let i = 0; i < roomList.length; i++) {
        if (!claimedSpots[wantRoom].has(i)) {
          chosen = i;
          break;
        }
      }
      if (chosen >= 0) {
        claimedSpots[wantRoom].add(chosen);
        const rec = { room: wantRoom, idx: chosen };
        this._roomSpotMap.set(lead.id, rec);
        assignedRoomSpot.set(lead.id, rec);
      } else {
        // Room full -> overflow gracefully back to Lead's reserved desk!
        this._roomSpotMap.delete(lead.id);
      }
    }

    // Count subagents per Lead
    const subCounts = new Map();
    const subsByParent = new Map();
    for (const sub of visibleSubs) {
      const pid = sub.parent_id || '__orphan__';
      subCounts.set(pid, (subCounts.get(pid) || 0) + 1);
      if (!subsByParent.has(pid)) subsByParent.set(pid, []);
      subsByParent.get(pid).push(sub);
    }

    // 7. Sync this.robots entity map
    const activeAllIds = new Set(this.agents.map((a) => a.id));
    for (const [id, ent] of this.robots.entries()) {
      if (!activeAllIds.has(id)) {
        this._removeEntityDOM(id, ent);
        this.robots.delete(id);
      }
    }

    // Upsert Leads with live target room coordinates
    for (const lead of visibleLeads) {
      const slotIdx = this._leadSlotMap.get(lead.id) || 0;
      const slot = slots[slotIdx] || slots[0];
      const ent = this._upsertEntity(lead, false, slotIdx, slot.bay);
      ent.subagentCount = subCounts.get(lead.id) || 0;
      ent.deskSlot = slot;

      const fwdX = Math.sin(slot.yaw);
      const fwdZ = Math.cos(slot.yaw);
      ent.chairX = slot.x - fwdX * 0.48;
      ent.chairZ = slot.z - fwdZ * 0.48;

      const spotRec = assignedRoomSpot.get(lead.id);
      if (spotRec) {
        const spot = ROOM_SPOTS[spotRec.room][spotRec.idx];
        ent.room = spotRec.room;
        ent.isSeated = false;
        ent.targetPos.set(spot.x, PLINTH_H, spot.z);
        ent.targetYaw = spot.yaw;
      } else {
        ent.room = 'desk';
        ent.isSeated = true;
        ent.targetPos.set(ent.chairX, PLINTH_H, ent.chairZ);
        ent.targetYaw = slot.yaw;
      }

      if (!ent._posInitialized) {
        ent.currentPos.copy(ent.targetPos);
        ent.currentYaw = ent.targetYaw;
        ent.yaw = ent.targetYaw;
        ent.worldPos.copy(ent.currentPos);
        ent.headWorldPos.set(ent.currentPos.x, PLINTH_H + 1.08, ent.currentPos.z);
        ent.waypoints = [];
        ent.waypointIdx = 0;
        ent._plannedTargetX = ent.targetPos.x;
        ent._plannedTargetZ = ent.targetPos.z;
        ent.lastTargetKey = `${ent.targetPos.x.toFixed(2)},${ent.targetPos.z.toFixed(2)}`;
        ent.lastNavVersion = this._navGrid.version;
        ent._plannedNavVersion = this._navVersion;
        ent.posInitialized = true;
        ent._posInitialized = true;
      }
    }

    // Upsert Subagent entities (hybrid placement runs right after NavGrid & desks sync!)
    for (const sub of visibleSubs) {
      const parentEnt = sub.parent_id ? this.robots.get(sub.parent_id) : null;
      const siblings = subsByParent.get(sub.parent_id || '__orphan__') || [sub];
      const sibIdx = siblings.indexOf(sub);
      const ent = this._upsertEntity(sub, true, sibIdx, parentEnt ? parentEnt.bayIndex : 0);
      ent.parentId = sub.parent_id || null;
    }

    // 8. Rebuild static instanced Desk & Chair matrices + NavGrid, then run collision-free Hybrid Subagent layout!
    this._syncFurnitureInstances(usedSlots);
    this._layoutSubagents();
    this._replanLeadPaths();
    this._syncActiveArcPairs();
    this._updateRoomTagCounts(visibleLeads, visibleSubs);

    if (this.labelsLayer) {
      this.labelsLayer.classList.toggle('dense-pills', this.agents.length > 7);
    }

    const summaryKey = `${raw.length}|${this.agents.length}|${capHidden}|${hiddenIdleSubs}|${this._gridCols}x${this._gridRows}|${this.focusedSquadLeadId || ''}`;
    if (summaryKey !== this._lastStageSummaryKey) {
      this._lastStageSummaryKey = summaryKey;
      this.onStageSummary({
        total: raw.length,
        visible: this.agents.length,
        capHidden,
        hiddenIdleSubs,
        gridCols: this._gridCols,
        gridRows: this._gridRows,
        focusedSquad: this.focusedSquadLeadId,
      });
    }
  }

  _computeExpandedParentId() {
    if (this.focusedSquadLeadId) return this.focusedSquadLeadId;
    if (!this.selectedId) return null;
    const sel = this.robots.get(this.selectedId);
    if (!sel) return null;
    return sel.isSubagent ? (sel.parentId || null) : sel.id;
  }

  _getDeskStripFrame(slotIdx, slot) {
    // Special collision-free micro-docking anchors for HQ perimeter desks (4..7)
    if (slotIdx === 4) {
      return { originX: 2.65, originZ: 1.46, rowDirX: 0, rowDirZ: -1, colDirX: -1, colDirZ: 0, faceYaw: 0, botBackExtra: 0.10 };
    }
    if (slotIdx === 5) {
      return { originX: 2.65, originZ: 4.66, rowDirX: 0, rowDirZ: 1, colDirX: -1, colDirZ: 0, faceYaw: Math.PI, botBackExtra: 0.10 };
    }
    if (slotIdx === 6) {
      return { originX: -1.64, originZ: 5.22, rowDirX: -1, rowDirZ: 0, colDirX: 0, colDirZ: 1, faceYaw: Math.PI * 0.5, botBackExtra: 0.12 };
    }
    if (slotIdx === 7) {
      return { originX: 2.02, originZ: 5.56, rowDirX: 1, rowDirZ: 0, colDirX: 0, colDirZ: 1, faceYaw: -Math.PI * 0.5, botBackExtra: 0.12 };
    }

    const fwdX = Math.sin(slot.yaw);
    const fwdZ = Math.cos(slot.yaw);
    const rightX = Math.cos(slot.yaw);
    const rightZ = -Math.sin(slot.yaw);
    // HQ desks 2/3 share an aisle with desks 4/5 so keep row 0 slightly tighter behind chair
    const backDist = (slotIdx === 2 || slotIdx === 3) ? 0.90 : 1.00;
    const botBackExtra = (slotIdx === 2 || slotIdx === 3) ? 0.12 : 0.08;
    return {
      originX: slot.x - fwdX * backDist,
      originZ: slot.z - fwdZ * backDist,
      rowDirX: -fwdX,
      rowDirZ: -fwdZ,
      colDirX: rightX,
      colDirZ: rightZ,
      faceYaw: slot.yaw,
      botBackExtra,
    };
  }

  _findClearFloorSpot(candX, candZ, obstaclePad, placedPoints, minSubSpacing, leadChairs, minChairSpacing = 0.42) {
    const minX = this._plinthXMin + 0.36;
    const maxX = this._plinthXMax - 0.36;
    const minZ = this._plinthZMin + 0.36;
    const maxZ = this._plinthZMax - 0.36;
    const minSubSq = minSubSpacing * minSubSpacing;
    const minChairSq = minChairSpacing * minChairSpacing;

    const isFree = (tx, tz, checkWallFromCand) => {
      if (tx < minX || tx > maxX || tz < minZ || tz > maxZ) return false;
      if (!this._navGrid.isPointClear(tx, tz, obstaclePad, -1)) return false;
      if (checkWallFromCand && this._navGrid.segmentCrossesWall(candX, candZ, tx, tz, 0.10)) return false;
      for (let i = 0; i < leadChairs.length; i++) {
        const dx = tx - leadChairs[i].x;
        const dz = tz - leadChairs[i].z;
        if (dx * dx + dz * dz < minChairSq) return false;
      }
      for (let i = 0; i < placedPoints.length; i++) {
        const dx = tx - placedPoints[i].x;
        const dz = tz - placedPoints[i].z;
        const req = Math.max(minSubSpacing, (placedPoints[i].r || 0) + obstaclePad);
        if (dx * dx + dz * dz < Math.max(minSubSq, req * req)) return false;
      }
      return true;
    };

    const cx = THREE.MathUtils.clamp(candX, minX, maxX);
    const cz = THREE.MathUtils.clamp(candZ, minZ, maxZ);
    if (isFree(cx, cz, false)) {
      return { x: cx, z: cz };
    }

    // Deterministic spiral search within local open corridor (never hopping across a wall)
    const radii = [0.24, 0.44, 0.68, 0.94, 1.24, 1.58];
    const dirs = 12;
    for (let ri = 0; ri < radii.length; ri++) {
      const r = radii[ri];
      for (let di = 0; di < dirs; di++) {
        const ang = (di / dirs) * Math.PI * 2 + ri * 0.26;
        const tx = cx + Math.cos(ang) * r;
        const tz = cz + Math.sin(ang) * r;
        if (isFree(tx, tz, true)) {
          return { x: tx, z: tz };
        }
      }
    }

    // Final guaranteed collision-free fallback against static walls & desks
    const resolved = this._navGrid.resolveStaticCollision(cx, cz, cx, cz, -1);
    return {
      x: THREE.MathUtils.clamp(resolved.x, minX, maxX),
      z: THREE.MathUtils.clamp(resolved.z, minZ, maxZ),
    };
  }

  _findCompanionSpot(parentEnt, leadChairs, leadTargets, placedPoints) {
    const px = parentEnt.targetPos.x;
    const pz = parentEnt.targetPos.z;
    const pyaw = parentEnt.targetYaw;

    const minX = this._plinthXMin + 0.36;
    const maxX = this._plinthXMax - 0.36;
    const minZ = this._plinthZMin + 0.36;
    const maxZ = this._plinthZMax - 0.36;
    const minClear = 0.46;
    const minClearSq = minClear * minClear;
    const degToRad = Math.PI / 180;

    const isSpotClear = (cx, cz, requireSameRoom) => {
      if (cx < minX || cx > maxX || cz < minZ || cz > maxZ) return false;
      if (!this._navGrid.isPointClear(cx, cz, 0.24, -1)) return false;
      if (requireSameRoom && this._navGrid.segmentCrossesWall(px, pz, cx, cz)) return false;

      const pdx = cx - px;
      const pdz = cz - pz;
      if (pdx * pdx + pdz * pdz < minClearSq) return false;

      for (let i = 0; i < leadChairs.length; i++) {
        const dx = cx - leadChairs[i].x;
        const dz = cz - leadChairs[i].z;
        if (dx * dx + dz * dz < minClearSq) return false;
      }
      for (let i = 0; i < leadTargets.length; i++) {
        const dx = cx - leadTargets[i].x;
        const dz = cz - leadTargets[i].z;
        if (dx * dx + dz * dz < minClearSq) return false;
      }
      for (let i = 0; i < placedPoints.length; i++) {
        const dx = cx - placedPoints[i].x;
        const dz = cz - placedPoints[i].z;
        const req = Math.max(minClear, (placedPoints[i].r || 0) + 0.24);
        if (dx * dx + dz * dz < req * req) return false;
      }
      return true;
    };

    // Preferred behind / flanking formation angles relative to parentEnt.targetYaw (+forward)
    const primaryAngles = [120, -120, 150, -150, 180, 90, -90, 135, -135];
    const secondaryAngles = [105, -105, 165, -165, 75, -75, 60, -60];
    const rings = [0.72, 1.12, 1.48];

    for (let ri = 0; ri < rings.length; ri++) {
      const r = rings[ri];
      for (let ai = 0; ai < primaryAngles.length; ai++) {
        const ang = pyaw + primaryAngles[ai] * degToRad;
        const cx = px + Math.sin(ang) * r;
        const cz = pz + Math.cos(ang) * r;
        if (isSpotClear(cx, cz, true)) {
          return { x: cx, z: cz, stationKind: 'companion' };
        }
      }
      for (let ai = 0; ai < secondaryAngles.length; ai++) {
        const ang = pyaw + secondaryAngles[ai] * degToRad;
        const cx = px + Math.sin(ang) * r;
        const cz = pz + Math.cos(ang) * r;
        if (isSpotClear(cx, cz, true)) {
          return { x: cx, z: cz, stationKind: 'companion' };
        }
      }
    }

    // Cramped-corner fallback: nearest clear Pod Lab station
    const sortedPods = POD_LAB_STATIONS
      .map((st) => ({ st, d2: (st.x - px) * (st.x - px) + (st.z - pz) * (st.z - pz) }))
      .sort((a, b) => a.d2 - b.d2);

    for (let i = 0; i < sortedPods.length; i++) {
      const st = sortedPods[i].st;
      if (isSpotClear(st.x, st.z, false)) {
        return { x: st.x, z: st.z, yaw: st.yaw, stationKind: 'pod' };
      }
    }

    const nearest = sortedPods[0].st;
    const fallbackPos = this._findClearFloorSpot(nearest.x, nearest.z, 0.24, placedPoints, 0.46, leadChairs, 0.46);
    return { x: fallbackPos.x, z: fallbackPos.z, yaw: nearest.yaw, stationKind: 'pod' };
  }

  _layoutSubagents() {
    const isLargeFleet = this.agents.length > 15 && !this.focusedSquadLeadId;
    const expandedParentId = this._computeExpandedParentId();
    this._lastExpandedParentId = expandedParentId;

    const leadChairs = [];
    const leadTargets = [];
    const subEntities = [];
    for (const ent of this.robots.values()) {
      if (!ent.isSubagent) {
        leadChairs.push({ x: ent.chairX, z: ent.chairZ });
        leadTargets.push({ x: ent.targetPos.x, z: ent.targetPos.z });
      } else {
        subEntities.push(ent);
      }
    }
    if (subEntities.length === 0) return;

    // Classify every subagent into Full Grounded Mini Companion Bot ('bot') or Compact Status Pip ('pip')
    const companionBotsByParent = new Map();
    const orphanBots = [];
    const pipsByParent = new Map();

    for (let i = 0; i < subEntities.length; i++) {
      const ent = subEntities[i];
      const st = ent.agent.state || 'idle';
      const isAlert = st === 'error' || st === 'waiting';
      const parentEnt = ent.parentId ? this.robots.get(ent.parentId) : null;
      const isExpandedSquad = Boolean(expandedParentId && ent.parentId === expandedParentId);

      const prevMode = ent.renderMode;
      const renderAsBot = !isLargeFleet || !parentEnt || isAlert || isExpandedSquad;
      ent.renderMode = renderAsBot ? 'bot' : 'pip';
      ent.subRenderMode = ent.renderMode;
      ent._modeFlippedToBot = (prevMode === 'pip' && ent.renderMode === 'bot');

      if (renderAsBot) {
        if (parentEnt) {
          const pid = parentEnt.id;
          if (!companionBotsByParent.has(pid)) companionBotsByParent.set(pid, []);
          companionBotsByParent.get(pid).push(ent);
        } else {
          orphanBots.push(ent);
        }
      } else {
        const pid = parentEnt.id;
        if (!pipsByParent.has(pid)) pipsByParent.set(pid, []);
        pipsByParent.get(pid).push(ent);
      }
    }

    const placedPoints = [];
    const commitBotPlacement = (ent, pos, yaw, stationKind) => {
      ent.subStationKind = stationKind;
      ent.targetPos.set(pos.x, PLINTH_H, pos.z);
      ent.targetYaw = yaw;
      placedPoints.push({ x: pos.x, z: pos.z, r: 0.23 });

      if (!ent.posInitialized && !ent._posInitialized) {
        ent.currentPos.copy(ent.targetPos);
        ent.currentYaw = yaw;
        ent.yaw = yaw;
        ent.worldPos.copy(ent.currentPos);
        ent.headWorldPos.set(pos.x, PLINTH_H + 0.72, pos.z);
        ent.waypoints = [];
        ent.waypointIdx = 0;
        ent.waitTimer = 0;
        ent._plannedTargetX = pos.x;
        ent._plannedTargetZ = pos.z;
        ent.lastTargetKey = `${pos.x.toFixed(2)},${pos.z.toFixed(2)}`;
        ent.lastNavVersion = this._navGrid.version;
        ent._plannedNavVersion = this._navVersion;
        ent.totalPathDist = 0;
        ent.posInitialized = true;
        ent._posInitialized = true;
      }
    };

    // 1. Place Companion Mini-Bots ('bot' with live parentEnt) in same-room formation around parentEnt.targetPos
    for (const [pid, bots] of companionBotsByParent.entries()) {
      const parentEnt = this.robots.get(pid);
      if (!parentEnt) continue;
      bots.sort((a, b) => (a.sibIdx || 0) - (b.sibIdx || 0));

      for (let i = 0; i < bots.length; i++) {
        const ent = bots[i];
        const spot = this._findCompanionSpot(parentEnt, leadChairs, leadTargets, placedPoints);
        const yaw = (spot.stationKind === 'pod' && spot.yaw != null)
          ? spot.yaw
          : Math.atan2(parentEnt.targetPos.x - spot.x, parentEnt.targetPos.z - spot.z);
        commitBotPlacement(ent, spot, yaw, spot.stationKind);
      }
    }

    // 2. Station Unparented / Orphan Mini Companion Bots cleanly in the Subagent Pod Lab
    for (let i = 0; i < orphanBots.length; i++) {
      const ent = orphanBots[i];
      const st = POD_LAB_STATIONS[i % POD_LAB_STATIONS.length];
      const pos = this._findClearFloorSpot(st.x, st.z, 0.24, placedPoints, 0.46, leadChairs, 0.46);
      commitBotPlacement(ent, pos, st.yaw, 'pod');
    }

    // 3. Station Condensed Squad Status Pips in tidy 2-row architectural micro-docking strips beside parent Lead's desk
    for (const [pid, pips] of pipsByParent.entries()) {
      const parentEnt = this.robots.get(pid);
      if (!parentEnt || !parentEnt.deskSlot) continue;
      const frame = this._getDeskStripFrame(parentEnt.slotIndex, parentEnt.deskSlot);
      const count = pips.length;
      const colsPerRow = count <= 2 ? count : Math.min(6, Math.ceil(count / 2));
      const spacing = 0.24;

      for (let i = 0; i < count; i++) {
        const ent = pips[i];
        const row = Math.floor(i / colsPerRow);
        const col = i % colsPerRow;
        const inRow = Math.min(colsPerRow, count - row * colsPerRow);
        const colOffset = (col - (inRow - 1) * 0.5) * spacing;
        const rowOffset = row * spacing;

        const candX = frame.originX + frame.colDirX * colOffset + frame.rowDirX * rowOffset;
        const candZ = frame.originZ + frame.colDirZ * colOffset + frame.rowDirZ * rowOffset;
        const pos = this._findClearFloorSpot(candX, candZ, 0.11, placedPoints, 0.20, leadChairs, 0.30);

        ent.subStationKind = 'pip';
        ent.targetPos.set(pos.x, PLINTH_H, pos.z);
        ent.targetYaw = frame.faceYaw;
        ent.currentPos.set(pos.x, PLINTH_H, pos.z);
        ent.currentYaw = frame.faceYaw;
        ent.yaw = frame.faceYaw;
        ent.worldPos.set(pos.x, PLINTH_H, pos.z);
        ent.headWorldPos.set(pos.x, PLINTH_H + 0.24, pos.z);
        ent.waypoints = [];
        ent.waypointIdx = 0;
        ent.waitTimer = 0;
        ent.rollPitch = 0;
        ent.rollBank = 0;
        ent._plannedTargetX = pos.x;
        ent._plannedTargetZ = pos.z;
        ent.lastTargetKey = `${pos.x.toFixed(2)},${pos.z.toFixed(2)}`;
        ent.lastNavVersion = this._navGrid.version;
        ent._plannedNavVersion = this._navVersion;
        ent.totalPathDist = 0;
        ent.posInitialized = true;
        ent._posInitialized = true;
        placedPoints.push({ x: pos.x, z: pos.z, r: 0.10 });
      }
    }

    // 4. Plan collision-free A* paths for all Mini Companion Bots whose target moved or expanded from 'pip' -> 'bot'
    this._replanSubagentPaths();
  }

  _upsertEntity(agent, isSubagent, slotIndex, bayIndex) {
    let ent = this.robots.get(agent.id);
    const theme = KIND_THEME[agent.kind] || KIND_THEME.custom;
    if (!ent) {
      const h = stableHashInt(agent.id);
      const worldPos = new THREE.Vector3();
      ent = {
        id: agent.id,
        agent,
        theme,
        isSubagent,
        parentId: agent.parent_id || null,
        slotIndex,
        bayIndex,
        sibIdx: isSubagent ? slotIndex : 0,
        followDelay: isSubagent ? (0.18 + (slotIndex % 4) * 0.14) : 0,
        waitTimer: 0,
        rollPitch: 0,
        rollBank: 0,
        subagentCount: 0,
        deskSlot: null,
        chairX: 0,
        chairZ: 0,
        yaw: 0,
        currentYaw: 0,
        targetYaw: 0,
        isSeated: !isSubagent,
        room: 'desk',
        currentPos: new THREE.Vector3(),
        targetPos: new THREE.Vector3(),
        waypoints: [],
        waypointIdx: 0,
        lastTargetKey: '',
        lastNavVersion: -1,
        totalPathDist: 0,
        _plannedTargetX: NaN,
        _plannedTargetZ: NaN,
        _plannedNavVersion: -1,
        posInitialized: false,
        _posInitialized: false,
        renderMode: 'bot',
        subRenderMode: 'bot',
        _modeFlippedToBot: false,
        subStationKind: 'pod',
        worldPos,
        headWorldPos: new THREE.Vector3(),
        group: { position: worldPos },
        headY: isSubagent ? 0.72 : 1.06,
        phase: (h % 628) / 100,
        celebrateTimer: 0,
        pulseTimer: 0,
        _monitorFlashTimer: 0,
        _monitorFlashHex: 0x6ba3f7,
        _lastChipAt: -10,
        _lastState: agent.state || 'idle',
        labelEl: null,
        _labelKey: '',
        _ariaKey: '',
      };
      this.robots.set(agent.id, ent);
    } else {
      const prevState = ent._lastState || ent.agent?.state || 'idle';
      const nextState = agent.state || 'idle';
      ent.agent = agent;
      ent.theme = theme;
      ent.isSubagent = isSubagent;
      ent.parentId = agent.parent_id || null;
      ent.slotIndex = slotIndex;
      ent.bayIndex = bayIndex;
      ent.sibIdx = isSubagent ? slotIndex : 0;
      ent.followDelay = isSubagent ? (0.18 + (slotIndex % 4) * 0.14) : 0;
      ent._lastState = nextState;

      // Tasteful whisper chip & amber monitor pulse on live transition into 'waiting'
      if (ent._posInitialized && prevState !== 'waiting' && nextState === 'waiting') {
        ent._monitorFlashTimer = 0.65;
        ent._monitorFlashHex = 0xf59e0b;
        this._trySpawnSemanticChip(ent, 'waiting', { summary: agent.current_tool || '' });
      }
    }
    return ent;
  }

  _ensureLabelDOM(ent) {
    if (ent.labelEl || !this.labelsLayer) return;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'robot-pill';
    btn.style.display = 'none';
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      this.onSelectAgent(ent.id);
    });
    btn.addEventListener('mouseenter', () => {
      this.hoveredId = ent.id;
      btn.classList.add('hovered');
    });
    btn.addEventListener('mouseleave', () => {
      if (this.hoveredId === ent.id) this.hoveredId = null;
      btn.classList.remove('hovered');
    });
    this.labelsLayer.appendChild(btn);
    ent.labelEl = btn;
  }

  _ensureTetherDOM(agentId) {
    if (!this.tethersSvg || this.tetherNodes.has(agentId)) return;
    const line = document.createElementNS(SVG_NS, 'line');
    line.setAttribute('class', 'tether-line');
    line.style.display = 'none';
    const dot = document.createElementNS(SVG_NS, 'circle');
    dot.setAttribute('class', 'tether-dot');
    dot.setAttribute('r', '2.2');
    dot.style.display = 'none';
    this.tethersSvg.appendChild(line);
    this.tethersSvg.appendChild(dot);
    this.tetherNodes.set(agentId, { line, dot });
  }

  _removeEntityDOM(id, ent) {
    if (ent.labelEl && ent.labelEl.parentNode) {
      ent.labelEl.parentNode.removeChild(ent.labelEl);
      ent.labelEl = null;
    }
    const tn = this.tetherNodes.get(id);
    if (tn) {
      tn.line.remove();
      tn.dot.remove();
      this.tetherNodes.delete(id);
    }
  }

  _syncFurnitureInstances(usedSlots) {
    const slots = this._bayDeskSlots;
    // Always display all 8 architectural desks in the Coding Studio Wing (plus every occupied bay desk when expanded!)
    const deskSlotIndices = [];
    for (let i = 0; i < slots.length && deskSlotIndices.length < MAX_INSTANCES; i++) {
      if (i < HQ_DESK_SLOTS.length || usedSlots.has(i)) {
        deskSlotIndices.push(i);
      }
    }

    // Determine which desk slots currently have a Lead physically seated at them
    const seatedSlotSet = new Set();
    for (const ent of this.robots.values()) {
      if (!ent.isSubagent && ent.isSeated) {
        seatedSlotSet.add(ent.slotIndex);
      }
    }

    let deskCount = 0;
    let plantCount = 0;
    let chairCount = 0;
    const deskObstacles = [];
    this._deskSlotOrder = [];

    for (let k = 0; k < deskSlotIndices.length && deskCount < MAX_INSTANCES; k++) {
      const idx = deskSlotIndices[k];
      const slot = slots[idx];
      const occupiedNow = seatedSlotSet.has(idx);

      // Exact world-oriented AABB for rendered 1.16 x 0.58 desk (tracking slotIndex for own-desk unseating)
      const cYaw = Math.abs(Math.cos(slot.yaw));
      const sYaw = Math.abs(Math.sin(slot.yaw));
      const halfX = cYaw * 0.58 + sYaw * 0.29;
      const halfZ = sYaw * 0.58 + cYaw * 0.29;
      deskObstacles.push({
        type: 'box',
        minX: slot.x - halfX,
        maxX: slot.x + halfX,
        minZ: slot.z - halfZ,
        maxZ: slot.z + halfZ,
        slotIndex: idx,
      });

      _pos.set(slot.x, PLINTH_H, slot.z);
      _euler.set(0, slot.yaw, 0);
      _quat.setFromEuler(_euler);
      _scale.set(1, 1, 1);
      _mat4.compose(_pos, _quat, _scale);

      this.deskTopMesh.setMatrixAt(deskCount, _mat4);
      this.deskMetalMesh.setMatrixAt(deskCount, _mat4);
      this.deskHardwareMesh.setMatrixAt(deskCount, _mat4);
      this.monitorScreenMesh.setMatrixAt(deskCount, _mat4);
      this.monitorStatusBarMesh.setMatrixAt(deskCount, _mat4);
      this.monitorStatusBarMesh.setColorAt(deskCount, _colA.setHex(0x2a2e36));
      this._deskSlotOrder.push({ slotIdx: idx, x: slot.x, z: slot.z, yaw: slot.yaw });
      deskCount++;

      if (slot.plant && plantCount < MAX_INSTANCES) {
        this.plantPotMesh.setMatrixAt(plantCount, _mat4);
        this.plantFoliageMesh.setMatrixAt(plantCount, _mat4);
        plantCount++;
      }

      // Chair neatly tucked or subtly angled when Lead temporarily stepped into another room!
      const fwdX = Math.sin(slot.yaw);
      const fwdZ = Math.cos(slot.yaw);
      const chairDist = occupiedNow ? 0.48 : 0.56;
      const chairYaw = occupiedNow ? slot.yaw : (slot.yaw + ((idx % 2 === 0) ? 0.30 : -0.26));
      _pos.set(slot.x - fwdX * chairDist, PLINTH_H, slot.z - fwdZ * chairDist);
      _euler.set(0, chairYaw, 0);
      _quat.setFromEuler(_euler);
      _mat4.compose(_pos, _quat, _scale);

      this.chairShellMesh.setMatrixAt(chairCount, _mat4);
      this.chairBaseMesh.setMatrixAt(chairCount, _mat4);
      chairCount++;
    }

    this.deskTopMesh.count = deskCount;
    this.deskMetalMesh.count = deskCount;
    this.deskHardwareMesh.count = deskCount;
    this.monitorScreenMesh.count = deskCount;
    this.monitorStatusBarMesh.count = deskCount;
    this.plantPotMesh.count = plantCount;
    this.plantFoliageMesh.count = plantCount;
    this.chairShellMesh.count = chairCount;
    this.chairBaseMesh.count = chairCount;

    this.deskTopMesh.instanceMatrix.needsUpdate = true;
    this.deskMetalMesh.instanceMatrix.needsUpdate = true;
    this.deskHardwareMesh.instanceMatrix.needsUpdate = true;
    this.monitorScreenMesh.instanceMatrix.needsUpdate = true;
    this.monitorStatusBarMesh.instanceMatrix.needsUpdate = true;
    if (this.monitorStatusBarMesh.instanceColor) this.monitorStatusBarMesh.instanceColor.needsUpdate = true;
    this.plantPotMesh.instanceMatrix.needsUpdate = true;
    this.plantFoliageMesh.instanceMatrix.needsUpdate = true;
    this.chairShellMesh.instanceMatrix.needsUpdate = true;
    this.chairBaseMesh.instanceMatrix.needsUpdate = true;

    // Rebuild 2D occupancy NavGrid only when architecture or active desk layout actually changes
    this._deskObstacles = deskObstacles;
    const navSig = `${this._archKey}|${deskSlotIndices.join(',')}`;
    if (navSig !== this._navSignature) {
      this._navSignature = navSig;
      this._navVersion++;
      this._navGrid.rebuild(
        { xMin: this._plinthXMin, xMax: this._plinthXMax, zMin: this._plinthZMin, zMax: this._plinthZMax },
        this._staticObstacles,
        this._deskObstacles,
      );
    }
  }

  _planLeadPath(ent) {
    const sx = ent.currentPos.x;
    const sz = ent.currentPos.z;
    const gx = ent.targetPos.x;
    const gz = ent.targetPos.z;

    const slot = ent.deskSlot;
    let startUnseat = null;
    let goalUnseat = null;
    if (slot) {
      const fwdX = Math.sin(slot.yaw);
      const fwdZ = Math.cos(slot.yaw);
      const unseatX = slot.x - fwdX * 0.80;
      const unseatZ = slot.z - fwdZ * 0.80;
      // If currently sitting in or tucked right at own desk chair, step cleanly behind chair first
      if (Math.hypot(sx - ent.chairX, sz - ent.chairZ) < 0.42 && Math.hypot(gx - sx, gz - sz) > 0.30) {
        startUnseat = { x: unseatX, z: unseatZ };
      }
      // If heading back to sit at own desk chair, route to unseat entry point then slide smoothly into chair
      if (ent.isSeated && Math.hypot(gx - sx, gz - sz) > 0.30) {
        goalUnseat = { x: unseatX, z: unseatZ };
      }
    }

    const path = this._navGrid.findPath(sx, sz, gx, gz, {
      ignoreDeskSlot: ent.slotIndex,
      startUnseat,
      goalUnseat,
    });

    ent.waypoints = path;
    ent.waypointIdx = 0;
    ent._plannedTargetX = gx;
    ent._plannedTargetZ = gz;
    ent.lastTargetKey = `${gx.toFixed(2)},${gz.toFixed(2)}`;
    ent.lastNavVersion = this._navGrid.version;
    ent._plannedNavVersion = this._navVersion;

    // Total path distance for smooth speed scaling on long expanded-campus walks
    let total = 0;
    let px = sx;
    let pz = sz;
    for (let i = 0; i < path.length; i++) {
      total += Math.hypot(path[i].x - px, path[i].z - pz);
      px = path[i].x;
      pz = path[i].z;
    }
    ent.totalPathDist = total;
  }

  _replanLeadPaths() {
    for (const ent of this.robots.values()) {
      if (ent.isSubagent) continue;
      const targetMoved = Number.isNaN(ent._plannedTargetX)
        || Math.hypot(ent.targetPos.x - ent._plannedTargetX, ent.targetPos.z - ent._plannedTargetZ) > 0.12;
      const distToTarget = Math.hypot(ent.targetPos.x - ent.currentPos.x, ent.targetPos.z - ent.currentPos.z);
      const navChangedMidWalk = (ent._plannedNavVersion !== this._navVersion) && distToTarget > 0.12;

      if (targetMoved || navChangedMidWalk) {
        if (distToTarget > 0.06) {
          this._planLeadPath(ent);
        } else {
          ent.waypoints = [];
          ent.waypointIdx = 0;
          ent._plannedTargetX = ent.targetPos.x;
          ent._plannedTargetZ = ent.targetPos.z;
          ent.lastTargetKey = `${ent.targetPos.x.toFixed(2)},${ent.targetPos.z.toFixed(2)}`;
          ent.lastNavVersion = this._navGrid.version;
          ent._plannedNavVersion = this._navVersion;
          ent.totalPathDist = 0;
        }
      }
    }
  }

  _planSubagentPath(ent, applyStagger = true) {
    const sx = ent.currentPos.x;
    const sz = ent.currentPos.z;
    const gx = ent.targetPos.x;
    const gz = ent.targetPos.z;

    const parentEnt = ent.parentId ? this.robots.get(ent.parentId) : null;
    const ownDeskIdx = (parentEnt && parentEnt.slotIndex != null) ? parentEnt.slotIndex : -1;
    const wasRolling = ent.waypoints.length > 0 && ent.waypointIdx < ent.waypoints.length;

    const path = this._navGrid.findPath(sx, sz, gx, gz, ownDeskIdx);

    ent.waypoints = path;
    ent.waypointIdx = 0;
    ent._plannedTargetX = gx;
    ent._plannedTargetZ = gz;
    ent.lastTargetKey = `${gx.toFixed(2)},${gz.toFixed(2)}`;
    ent.lastNavVersion = this._navGrid.version;
    ent._plannedNavVersion = this._navVersion;

    if (applyStagger && !wasRolling) {
      ent.waitTimer = ent.followDelay != null ? ent.followDelay : (0.18 + ((ent.sibIdx || 0) % 4) * 0.14);
    } else if (!applyStagger) {
      ent.waitTimer = 0;
    }

    let total = 0;
    let px = sx;
    let pz = sz;
    for (let i = 0; i < path.length; i++) {
      total += Math.hypot(path[i].x - px, path[i].z - pz);
      px = path[i].x;
      pz = path[i].z;
    }
    ent.totalPathDist = total;
  }

  _replanSubagentPaths() {
    for (const ent of this.robots.values()) {
      if (!ent.isSubagent || ent.renderMode !== 'bot') continue;
      const targetMoved = Number.isNaN(ent._plannedTargetX)
        || Math.hypot(ent.targetPos.x - ent._plannedTargetX, ent.targetPos.z - ent._plannedTargetZ) > 0.12;
      const distToTarget = Math.hypot(ent.targetPos.x - ent.currentPos.x, ent.targetPos.z - ent.currentPos.z);
      const navChangedMidWalk = (ent.lastNavVersion !== this._navGrid.version) && distToTarget > 0.12;
      const modeFlipped = Boolean(ent._modeFlippedToBot);
      ent._modeFlippedToBot = false;

      if (targetMoved || navChangedMidWalk || modeFlipped) {
        if (distToTarget > 0.06) {
          this._planSubagentPath(ent, targetMoved || modeFlipped);
        } else {
          ent.waypoints = [];
          ent.waypointIdx = 0;
          ent.waitTimer = 0;
          ent._plannedTargetX = ent.targetPos.x;
          ent._plannedTargetZ = ent.targetPos.z;
          ent.lastTargetKey = `${ent.targetPos.x.toFixed(2)},${ent.targetPos.z.toFixed(2)}`;
          ent.lastNavVersion = this._navGrid.version;
          ent._plannedNavVersion = this._navVersion;
          ent.totalPathDist = 0;
        }
      }
    }
  }

  _syncActiveArcPairs() {
    this._activeArcPairs = [];
    for (const ent of this.robots.values()) {
      if (!ent.isSubagent || !ent.parentId) continue;
      const parent = this.robots.get(ent.parentId);
      if (parent && this._activeArcPairs.length < MAX_ARCS) {
        this._activeArcPairs.push({ parent, child: ent });
      }
    }
  }

  // --------------------------------------------------------------------------
  // Per-Frame Live Room Animations, Instanced Choreography & Parabolic Arcs
  // --------------------------------------------------------------------------

  _updateRoomAnimations(t) {
    // 1. Central Hologram Briefing Room slowly rotating wireframe building
    if (this._holoSpinGroup) {
      this._holoSpinGroup.rotation.y = t * 0.28;
      this._holoSpinGroup.position.y = PLINTH_H + 0.83 + Math.sin(t * 1.45) * 0.016;
    }

    // 2. Server Vault gentle asynchronous rack LED telemetry dots
    if (this._serverLedMesh && this._serverLedMeta.length > 0) {
      for (let i = 0; i < this._serverLedMeta.length; i++) {
        const m = this._serverLedMeta[i];
        const wave = 0.5 + 0.5 * Math.sin(t * m.speed + m.phase);
        const dim = wave > 0.22 ? (0.45 + 0.55 * wave) : 0.15;
        _colA.setHex(m.baseHex).multiplyScalar(dim);
        this._serverLedMesh.setColorAt(i, _colA);
      }
      if (this._serverLedMesh.instanceColor) {
        this._serverLedMesh.instanceColor.needsUpdate = true;
      }
    }

    // 3. Subagent Pod Lab charging indicator subtle breathing pulse
    if (this._mats?.podStrip) {
      const theme = STUDIO_THEMES[this._themeTo] || STUDIO_THEMES.day;
      const pulse = 0.84 + 0.16 * Math.sin(t * 2.1);
      this._mats.podStrip.color.setHex(theme.podStrip).multiplyScalar(pulse);
    }
  }

  _updateInstancedAgents(t, dt) {
    let leadIdx = 0;
    let seatedIdx = 0;
    let standingLegIdx = 0;
    let subBotIdx = 0;
    let subPipIdx = 0;
    let haloIdx = 0;

    this._leadInstanceIds.length = 0;
    this._seatedLeadInstanceIds.length = 0;
    this._standingLegLeadIds.length = 0;
    this._subBotInstanceIds.length = 0;
    this._subPipInstanceIds.length = 0;

    // Collect active Leads & Mini Companion Bots once for O(n) soft robot-to-robot separation
    const activeLeads = this._activeLeads;
    activeLeads.length = 0;
    const activeSubBots = this._activeSubBots;
    activeSubBots.length = 0;
    this._seatedLeadBySlot.clear();
    for (const ent of this.robots.values()) {
      if (!ent.isSubagent) {
        activeLeads.push(ent);
        if (ent.isSeated && ent.slotIndex != null) {
          this._seatedLeadBySlot.set(ent.slotIndex, ent);
        }
      } else if (ent.renderMode === 'bot') {
        activeSubBots.push(ent);
      }
    }

    for (const ent of this.robots.values()) {
      if (ent.celebrateTimer > 0) ent.celebrateTimer = Math.max(0, ent.celebrateTimer - dt);
      if (ent.pulseTimer > 0) ent.pulseTimer = Math.max(0, ent.pulseTimer - dt);
      if (ent._monitorFlashTimer > 0) ent._monitorFlashTimer = Math.max(0, ent._monitorFlashTimer - dt);

      const st = ent.agent.state || 'idle';
      const sm = STATE_META[st] || STATE_META.idle;
      const isSelected = ent.id === this.selectedId;
      const isHovered = ent.id === this.hoveredId;
      const p = ent.phase;

      if (!ent.isSubagent) {
        if (leadIdx >= MAX_INSTANCES) continue;
        this._leadInstanceIds.push(ent.id);

        // Collision-free A* waypoint-following locomotion + soft separation + hard obstacle guard
        let finalDx = ent.targetPos.x - ent.currentPos.x;
        let finalDz = ent.targetPos.z - ent.currentPos.z;
        let finalDist = Math.hypot(finalDx, finalDz);
        let moveDirX = 0;
        let moveDirZ = 0;
        let stepped = false;

        if (finalDist > 0.008) {
          if (ent.waypoints.length === 0 || ent.waypointIdx >= ent.waypoints.length) {
            if (finalDist > 0.14) {
              this._planLeadPath(ent);
            } else {
              ent.waypoints = [{ x: ent.targetPos.x, z: ent.targetPos.z }];
              ent.waypointIdx = 0;
            }
          }

          // Natural walking speed (2.25 m/s in HQ, scaling smoothly up to 3.2 m/s on long expanded-campus walks)
          const cruiseSpeed = 2.25 + Math.min(0.95, Math.max(0, (ent.totalPathDist - 8.0) * 0.08));

          // Advance seamlessly across intermediate waypoints without micro-pauses
          let remainingStep = cruiseSpeed * dt;
          if (ent.waypointIdx === ent.waypoints.length - 1 && finalDist < 0.60) {
            remainingStep = Math.min(finalDist, Math.min(cruiseSpeed, Math.max(0.50, finalDist * 3.2)) * dt);
          }

          let guardLoop = 0;
          while (remainingStep > 1e-4 && ent.waypointIdx < ent.waypoints.length && guardLoop < 4) {
            guardLoop++;
            const wp = ent.waypoints[ent.waypointIdx];
            const isFinalWp = ent.waypointIdx === ent.waypoints.length - 1;
            const dx = wp.x - ent.currentPos.x;
            const dz = wp.z - ent.currentPos.z;
            const wpDist = Math.hypot(dx, dz);

            if (!isFinalWp && wpDist <= Math.max(0.11, remainingStep)) {
              // Check corner transition directly via hard collision guard
              const prevX = ent.currentPos.x;
              const prevZ = ent.currentPos.z;
              const res = this._navGrid.resolveStaticCollision(wp.x, wp.z, prevX, prevZ, ent.slotIndex);
              ent.currentPos.x = res.x;
              ent.currentPos.z = res.z;
              remainingStep = Math.max(0, remainingStep - wpDist);
              ent.waypointIdx++;
              if (wpDist > 1e-4) {
                moveDirX = dx / wpDist;
                moveDirZ = dz / wpDist;
                stepped = true;
              }
              continue;
            }

            if (wpDist <= 0.012) {
              ent.waypointIdx++;
              continue;
            }

            let dirX = dx / wpDist;
            let dirZ = dz / wpDist;
            moveDirX = dirX;
            moveDirZ = dirZ;

            // Soft robot-to-robot separation while walking (cutoff 0.58m, gentle right-hand passing bias)
            if (finalDist > 0.28) {
              let sepX = 0;
              let sepZ = 0;
              const cx = ent.currentPos.x;
              const cz = ent.currentPos.z;
              for (let j = 0; j < activeLeads.length; j++) {
                const other = activeLeads[j];
                if (other === ent) continue;
                const rx = cx - other.currentPos.x;
                const rz = cz - other.currentPos.z;
                const d2 = rx * rx + rz * rz;
                if (d2 >= 0.3364) continue; // 0.58 * 0.58
                if (d2 > 1e-6) {
                  const d = Math.sqrt(d2);
                  const w = (0.58 - d) / 0.58;
                  sepX += (rx / d) * w;
                  sepZ += (rz / d) * w;
                  // Gentle right-hand lateral sidestep when approaching head-on
                  const dotFwd = (-rx / d) * dirX + (-rz / d) * dirZ;
                  if (dotFwd > 0.45) {
                    sepX += -dirZ * 0.38 * w;
                    sepZ += dirX * 0.38 * w;
                  }
                } else {
                  sepX += Math.cos(p) * 0.4;
                  sepZ += Math.sin(p) * 0.4;
                }
              }
              const sepMag = Math.hypot(sepX, sepZ);
              if (sepMag > 1e-4) {
                const scale = Math.min(0.62, sepMag * 0.52) / sepMag;
                const bx = dirX + sepX * scale;
                const bz = dirZ + sepZ * scale;
                const bMag = Math.hypot(bx, bz);
                if (bMag > 1e-4) {
                  dirX = bx / bMag;
                  dirZ = bz / bMag;
                }
              }
            }

            const step = Math.min(wpDist, remainingStep);
            const prevX = ent.currentPos.x;
            const prevZ = ent.currentPos.z;
            const candX = prevX + dirX * step;
            const candZ = prevZ + dirZ * step;

            // Hard static wall / glass / furniture / desk obstacle guard (0% clipping guarantee)
            const res = this._navGrid.resolveStaticCollision(candX, candZ, prevX, prevZ, ent.slotIndex);
            ent.currentPos.x = res.x;
            ent.currentPos.z = res.z;
            stepped = true;
            remainingStep = 0;

            if (isFinalWp && Math.hypot(ent.targetPos.x - res.x, ent.targetPos.z - res.z) <= 0.015) {
              ent.waypointIdx = ent.waypoints.length;
            }
          }

          finalDx = ent.targetPos.x - ent.currentPos.x;
          finalDz = ent.targetPos.z - ent.currentPos.z;
          finalDist = Math.hypot(finalDx, finalDz);
          if (finalDist <= 0.012) {
            const snap = this._navGrid.resolveStaticCollision(
              ent.targetPos.x, ent.targetPos.z, ent.currentPos.x, ent.currentPos.z, ent.slotIndex,
            );
            ent.currentPos.x = snap.x;
            ent.currentPos.z = snap.z;
            ent.waypointIdx = ent.waypoints.length;
            finalDist = Math.hypot(ent.targetPos.x - snap.x, ent.targetPos.z - snap.z);
          }
        } else {
          ent.waypointIdx = ent.waypoints.length;
        }

        // Smooth facing: align to active walking direction while moving, then turn cleanly to targetYaw upon arrival
        const desiredYaw = (finalDist > 0.05 && stepped && (moveDirX !== 0 || moveDirZ !== 0))
          ? Math.atan2(moveDirX, moveDirZ)
          : (finalDist > 0.14 ? Math.atan2(finalDx, finalDz) : ent.targetYaw);
        ent.currentYaw += shortestAngleDelta(ent.currentYaw, desiredYaw) * Math.min(1, dt * 8.2);
        ent.yaw = ent.currentYaw;

        const yaw = ent.currentYaw;
        const sinY = Math.sin(yaw);
        const cosY = Math.cos(yaw);

        const isMoving = finalDist > 0.06;
        const renderSeated = ent.isSeated && finalDist < 0.20;
        // Subtle ergonomic forward seat shift keeps dorsal compute backpack & turbine clear of chair backrest
        const seatFwd = renderSeated ? 0.045 : 0.0;
        const baseX = ent.currentPos.x + sinY * seatFwd;
        const baseY = PLINTH_H;
        const baseZ = ent.currentPos.z + cosY * seatFwd;

        ent.worldPos.set(baseX, baseY, baseZ);

        const breathe = Math.sin(t * 2.2 + p) * 0.008;
        const stridePhase = t * 9.5 + p;
        const walkBob = isMoving ? Math.abs(Math.sin(stridePhase)) * 0.036 : 0;
        const walkRoll = isMoving ? Math.sin(stridePhase) * 0.038 : 0;
        const celebrateLift = ent.celebrateTimer > 0 ? Math.sin(ent.celebrateTimer * Math.PI * 3) * 0.045 : 0;
        const errShake = (st === 'error' && !isMoving) ? Math.sin(t * 28 + p) * 0.012 : 0;

        // Brand ceramic shell color (subtle warm lift on hover/select)
        _colA.setHex(ent.theme.hex);
        if (isSelected || isHovered) _colA.lerp(_colC.setHex(0xffffff), 0.12);

        // Luminous state LED color (shared by sternum telemetry core, pill eyes & antenna beacon)
        _colB.setHex(sm.eyeHex || 0xfffdf8);
        if (st === 'waiting' || st === 'error') {
          const pulse = 0.72 + 0.28 * Math.sin(t * (st === 'error' ? 9.0 : 4.5) + p);
          _colB.multiplyScalar(pulse);
        }

        // 1. Shared Multi-Material Torso + Dorsal Compute Backpack
        const torsoY = baseY + breathe * 0.4 + celebrateLift * 0.5 + walkBob;
        _pos.set(baseX + errShake, torsoY, baseZ);
        _euler.set(0, yaw, walkRoll, 'YXZ');
        _quat.setFromEuler(_euler);
        _scale.set(1, 1, 1);
        _mat4.compose(_pos, _quat, _scale);

        this.robotTorsoShellMesh.setMatrixAt(leadIdx, _mat4);
        this.robotTorsoShellMesh.setColorAt(leadIdx, _colA);
        this.robotTorsoCowlMesh.setMatrixAt(leadIdx, _mat4);
        this.robotTorsoFrameMesh.setMatrixAt(leadIdx, _mat4);
        this.robotTorsoHardwareMesh.setMatrixAt(leadIdx, _mat4);
        this.robotTorsoLedMesh.setMatrixAt(leadIdx, _mat4);
        this.robotTorsoLedMesh.setColorAt(leadIdx, _colB);

        // 1B. Animated Spinning Dorsal Cooling Turbine (locked in torso local space at 0, 0.72, -0.205)
        const turbineSpeed = (st === 'coding' || st === 'running_cmd')
          ? 14.0
          : (st === 'error' ? 18.0 : ((st === 'thinking' || st === 'reading') ? 6.0 : (st === 'waiting' ? 4.0 : 1.8)));
        ent.turbineAngle = (ent.turbineAngle == null ? p * 3.0 : ent.turbineAngle) + dt * turbineSpeed;
        _pos.set(0, 0.72, -0.205);
        _euler.set(0, 0, ent.turbineAngle, 'YXZ');
        _quat.setFromEuler(_euler);
        _mat4B.compose(_pos, _quat, _scale);
        _mat4C.multiplyMatrices(_mat4, _mat4B);
        this.robotTurbineMesh.setMatrixAt(leadIdx, _mat4C);

        // 2. Articulated Mechanical Legs (Seated vs Independent Bipedal Standing/Walking)
        if (renderSeated) {
          this._seatedLeadInstanceIds.push(ent.id);
          this.robotSeatedLegsShellMesh.setMatrixAt(seatedIdx, _mat4);
          this.robotSeatedLegsShellMesh.setColorAt(seatedIdx, _colA);
          this.robotSeatedLegsCowlMesh.setMatrixAt(seatedIdx, _mat4);
          this.robotSeatedLegsFrameMesh.setMatrixAt(seatedIdx, _mat4);
          this.robotSeatedLegsHardwareMesh.setMatrixAt(seatedIdx, _mat4);
          seatedIdx++;
        } else if (standingLegIdx + 2 <= MAX_INSTANCES * 2) {
          const hipOffset = 0.080;
          const hipBaseY = baseY + 0.49 + celebrateLift * 0.4 + walkBob * 0.45;
          let leftPitch = 0;
          let rightPitch = 0;
          let leftLift = 0;
          let rightLift = 0;

          if (isMoving) {
            // True opposite bipedal stride (left leg swings forward when right arm swings forward)
            const stride = Math.sin(stridePhase) * 0.42;
            const swingVel = Math.cos(stridePhase);
            leftPitch = -stride;
            rightPitch = stride;
            leftLift = Math.max(0, swingVel) * 0.028;
            rightLift = Math.max(0, -swingVel) * 0.028;
          } else {
            // Crisp planted mechanical stance with subtle weight shift
            const shift = Math.sin(t * 1.1 + p) * 0.03;
            leftPitch = shift;
            rightPitch = -shift;
          }

          // Left Leg (local x = -0.080)
          this._standingLegLeadIds.push(ent.id);
          _pos.set(baseX + errShake - cosY * hipOffset, hipBaseY + leftLift, baseZ + sinY * hipOffset);
          _euler.set(leftPitch, yaw, 0, 'YXZ');
          _quat.setFromEuler(_euler);
          _mat4.compose(_pos, _quat, _scale);
          this.robotLegShellMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegShellMesh.setColorAt(standingLegIdx, _colA);
          this.robotLegCowlMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegFrameMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegHardwareMesh.setMatrixAt(standingLegIdx, _mat4);
          standingLegIdx++;

          // Right Leg (local x = +0.080)
          this._standingLegLeadIds.push(ent.id);
          _pos.set(baseX + errShake + cosY * hipOffset, hipBaseY + rightLift, baseZ - sinY * hipOffset);
          _euler.set(rightPitch, yaw, 0, 'YXZ');
          _quat.setFromEuler(_euler);
          _mat4.compose(_pos, _quat, _scale);
          this.robotLegShellMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegShellMesh.setColorAt(standingLegIdx, _colA);
          this.robotLegCowlMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegFrameMesh.setMatrixAt(standingLegIdx, _mat4);
          this.robotLegHardwareMesh.setMatrixAt(standingLegIdx, _mat4);
          standingLegIdx++;
        }

        // 3. Sculpted Mechanical Head + Visor + Horizontal Pill Eyes + Antenna Beacon
        let headPitch = 0.05;
        let headYaw = Math.sin(t * 0.85 + p) * 0.08;
        let headRoll = 0.0;

        if (isMoving) {
          headPitch = -0.02;
          headYaw = Math.sin(t * 4.5 + p) * 0.05;
        } else if (st === 'coding') {
          headPitch = 0.09 + Math.sin(t * 5.2 + p) * 0.025;
          headYaw = Math.sin(t * 1.4 + p) * 0.10;
        } else if (st === 'running_cmd') {
          // Server Vault diagnostic scanning across rack LEDs
          headPitch = -0.04 + Math.sin(t * 2.2 + p) * 0.06;
          headYaw = Math.sin(t * 1.6 + p) * 0.22;
        } else if (st === 'thinking') {
          // Hologram Briefing Room thoughtful head tilt observing building wireframe
          headPitch = 0.08 + Math.sin(t * 1.1 + p) * 0.04;
          headYaw = Math.sin(t * 0.7 + p) * 0.16;
          headRoll = Math.sin(t * 0.85 + p) * 0.08;
        } else if (st === 'reading') {
          // Archive Gallery inspecting oak shelves
          headPitch = -0.08 + Math.sin(t * 1.3 + p) * 0.05;
          headYaw = Math.sin(t * 1.15 + p) * 0.28;
        } else if (st === 'waiting') {
          headPitch = -0.04 + Math.sin(t * 2.6 + p) * 0.05;
          headYaw = Math.sin(t * 1.9 + p) * 0.26;
        } else if (st === 'idle') {
          // Espresso Lounge calm relaxed glance
          headPitch = 0.04;
          headYaw = Math.sin(t * 0.55 + p) * 0.18;
        }

        const headY = baseY + 1.02 + breathe + celebrateLift + walkBob;
        ent.headWorldPos.set(baseX, headY + 0.18, baseZ);
        _pos.set(baseX + errShake, headY, baseZ);
        _euler.set(headPitch, yaw + headYaw, headRoll, 'YXZ');
        _quat.setFromEuler(_euler);
        _scale.set(1, 1, 1);
        _mat4.compose(_pos, _quat, _scale);

        this.robotHeadShellMesh.setMatrixAt(leadIdx, _mat4);
        this.robotHeadShellMesh.setColorAt(leadIdx, _colA);
        this.robotHeadCowlMesh.setMatrixAt(leadIdx, _mat4);
        this.robotHeadFrameMesh.setMatrixAt(leadIdx, _mat4);
        this.robotHeadHardwareMesh.setMatrixAt(leadIdx, _mat4);
        this.robotVisorMesh.setMatrixAt(leadIdx, _mat4);
        this.robotHeadBeaconMesh.setMatrixAt(leadIdx, _mat4);
        this.robotHeadBeaconMesh.setColorAt(leadIdx, _colB);

        const blinkCycle = (t * 0.28 + p * 0.7) % 1;
        const eyeScaleY = (blinkCycle > 0.965 && st !== 'error') ? 0.15 : 1.0;
        if (eyeScaleY < 1.0) {
          // Blink symmetrically around pill-eye centerline (y = 0.020)
          _pos.set(0, 0.020 * (1 - eyeScaleY), 0);
          _quat.identity();
          _scale.set(1, eyeScaleY, 1);
          _mat4B.compose(_pos, _quat, _scale);
          _mat4C.multiplyMatrices(_mat4, _mat4B);
          this.robotEyesMesh.setMatrixAt(leadIdx, _mat4C);
        } else {
          this.robotEyesMesh.setMatrixAt(leadIdx, _mat4);
        }
        this.robotEyesMesh.setColorAt(leadIdx, _colB);

        // 4. Left & Right Articulated Mechanical Arms (walking swing / typing / diagnostic / lounge)
        const shoulderY = baseY + 0.81 + breathe * 0.5 + celebrateLift * 0.6 + walkBob;
        const shOffset = 0.168;

        let lPitch = 0.0;
        let rPitch = 0.0;
        let rRoll = 0.0;

        if (isMoving) {
          // Graceful opposite walking arm swing synchronized with bipedal legs
          const swing = Math.sin(stridePhase) * 0.34;
          lPitch = 0.38 + swing;
          rPitch = 0.38 - swing;
        } else if (st === 'coding') {
          lPitch = Math.sin(t * 10.5 + p) * 0.14;
          rPitch = Math.sin(t * 10.5 + p + Math.PI * 0.85) * 0.14;
        } else if (st === 'running_cmd') {
          // Server Vault diagnostic tap & terminal inspection gesture
          rPitch = -0.32 + Math.sin(t * 6.8 + p) * 0.16;
          lPitch = 0.12 + Math.sin(t * 2.6 + p) * 0.06;
        } else if (st === 'waiting') {
          rPitch = -1.65 + Math.sin(t * 6.5 + p) * 0.22;
          rRoll = -0.35 + Math.sin(t * 6.5 + p) * 0.18;
          lPitch = 0.12;
        } else if (st === 'thinking') {
          // Hologram Briefing Room thoughtful chin/gesture pose
          rPitch = -0.48 + Math.sin(t * 1.4 + p) * 0.07;
          lPitch = 0.22 + Math.sin(t * 1.1 + p) * 0.04;
        } else if (st === 'reading') {
          // Archive Gallery inspecting bookshelves / turning folio
          lPitch = -0.18 + Math.sin(t * 2.0 + p) * 0.08;
          rPitch = -0.24 + Math.cos(t * 1.7 + p) * 0.09;
        } else if (st === 'error') {
          lPitch = -0.55 + Math.sin(t * 16 + p) * 0.12;
          rPitch = -0.55 - Math.sin(t * 16 + p) * 0.12;
        } else {
          // Espresso Lounge calm relaxed resting posture
          lPitch = 0.36;
          rPitch = 0.32 + Math.sin(t * 1.2 + p) * 0.04;
        }

        _scale.set(1, 1, 1);
        _pos.set(baseX + errShake - cosY * shOffset, shoulderY, baseZ + sinY * shOffset);
        _euler.set(lPitch, yaw, 0, 'YXZ');
        _quat.setFromEuler(_euler);
        _mat4.compose(_pos, _quat, _scale);
        this.robotLeftArmShellMesh.setMatrixAt(leadIdx, _mat4);
        this.robotLeftArmShellMesh.setColorAt(leadIdx, _colA);
        this.robotLeftArmFrameMesh.setMatrixAt(leadIdx, _mat4);
        this.robotLeftArmHardwareMesh.setMatrixAt(leadIdx, _mat4);

        _pos.set(baseX + errShake + cosY * shOffset, shoulderY, baseZ - sinY * shOffset);
        _euler.set(rPitch, yaw, rRoll, 'YXZ');
        _quat.setFromEuler(_euler);
        _mat4.compose(_pos, _quat, _scale);
        this.robotRightArmShellMesh.setMatrixAt(leadIdx, _mat4);
        this.robotRightArmShellMesh.setColorAt(leadIdx, _colA);
        this.robotRightArmFrameMesh.setMatrixAt(leadIdx, _mat4);
        this.robotRightArmHardwareMesh.setMatrixAt(leadIdx, _mat4);

        // 5. Subtle floor focus halo ONLY for selected / hovered / waiting / error Leads
        if ((isSelected || isHovered || st === 'waiting' || st === 'error' || ent.pulseTimer > 0) && haloIdx < MAX_INSTANCES * 2) {
          const ringScale = isSelected
            ? 1.05 + Math.sin(t * 3.4) * 0.04
            : (st === 'error' ? 1.0 + Math.sin(t * 8.0) * 0.07 : 0.96);
          _pos.set(ent.currentPos.x, baseY + 0.008, ent.currentPos.z);
          _quat.identity();
          _scale.set(ringScale, 1, ringScale);
          _mat4.compose(_pos, _quat, _scale);
          this.robotHaloMesh.setMatrixAt(haloIdx, _mat4);

          if (st === 'error') _colC.setHex(0xe05263);
          else if (st === 'waiting') _colC.setHex(0xe5a93c);
          else _colC.setHex(ent.theme.accentHex || ent.theme.hex);
          this.robotHaloMesh.setColorAt(haloIdx, _colC);
          haloIdx++;
        }

        leadIdx++;
      } else {
        // Hybrid Grounded Subagent System:
        // Full Grounded Dieter Rams Mini Companion Bot ('bot') OR Compact Architectural Squad Status Pip ('pip')
        const parentEnt = ent.parentId ? this.robots.get(ent.parentId) : null;
        const active = isActiveState(st);

        // Shared live status LED color (coding / running_cmd / thinking / reading / waiting / error / idle)
        if (st === 'error') {
          const pulse = 0.62 + 0.38 * Math.sin(t * 7.8 + p);
          _colB.setHex(0xef4444).lerp(_colC.setHex(0xffb4b4), pulse * 0.45);
        } else if (st === 'waiting') {
          const pulse = 0.58 + 0.42 * Math.sin(t * 4.4 + p);
          _colB.setHex(0xf59e0b).lerp(_colC.setHex(0xfef08a), pulse * 0.45);
        } else if (st === 'running_cmd') {
          _colB.setHex(0x4ade80);
        } else if (st === 'thinking') {
          _colB.setHex(0xc4b5fd);
        } else if (st === 'reading') {
          _colB.setHex(0x7dd3fc);
        } else if (st === 'coding') {
          _colB.setHex(0x6ba3f7);
        } else {
          _colB.setHex(0x5c6472);
        }

        // Parent Lead's anodized brand color
        _colA.setHex(parentEnt?.theme?.hex ?? ent.theme.hex);
        if (isSelected || isHovered) _colA.lerp(_colC.setHex(0xffffff), 0.16);

        if (ent.renderMode === 'pip') {
          if (subPipIdx >= MAX_INSTANCES) continue;
          this._subPipInstanceIds.push(ent.id);

          // Compact Status Pips stay cleanly snapped to their 2-row architectural micro-docking strip
          ent.currentPos.set(ent.targetPos.x, PLINTH_H, ent.targetPos.z);
          const bx = ent.currentPos.x;
          const bz = ent.currentPos.z;

          ent.currentYaw += shortestAngleDelta(ent.currentYaw, ent.targetYaw) * Math.min(1, dt * 8.0);
          ent.yaw = ent.currentYaw;
          const pipHop = ent.celebrateTimer > 0
            ? Math.abs(Math.sin(ent.celebrateTimer * Math.PI * 3.0)) * 0.07
            : (ent.pulseTimer > 1.0 ? Math.sin((ent.pulseTimer - 1.0) * Math.PI * 2.5) * 0.03 : 0);
          const py = PLINTH_H + pipHop;

          ent.worldPos.set(bx, py, bz);
          ent.headWorldPos.set(bx, py + 0.24, bz);

          const pipScale = isSelected ? 1.24 : (isHovered ? 1.16 : 1.0);
          _pos.set(bx, py, bz);
          _euler.set(0, ent.yaw, 0, 'YXZ');
          _quat.setFromEuler(_euler);
          _scale.set(pipScale, pipScale, pipScale);
          _mat4.compose(_pos, _quat, _scale);

          this.subPipBodyMesh.setMatrixAt(subPipIdx, _mat4);
          this.subPipRimMesh.setMatrixAt(subPipIdx, _mat4);
          this.subPipLedMesh.setMatrixAt(subPipIdx, _mat4);
          this.subPipRimMesh.setColorAt(subPipIdx, _colA);
          this.subPipLedMesh.setColorAt(subPipIdx, _colB);

          if ((isSelected || isHovered || ent.pulseTimer > 0) && haloIdx < MAX_INSTANCES * 2) {
            const ringScale = isSelected ? 0.34 + Math.sin(t * 3.8) * 0.02 : 0.30;
            _pos.set(bx, PLINTH_H + 0.008, bz);
            _quat.identity();
            _scale.set(ringScale, 1, ringScale);
            _mat4.compose(_pos, _quat, _scale);
            this.robotHaloMesh.setMatrixAt(haloIdx, _mat4);
            this.robotHaloMesh.setColorAt(haloIdx, _colA);
            haloIdx++;
          }

          subPipIdx++;
        } else {
          if (subBotIdx >= MAX_INSTANCES) continue;
          this._subBotInstanceIds.push(ent.id);

          // Collision-free A* waypoint-following locomotion + soft separation + hard obstacle guard
          const ownDeskIdx = (parentEnt && parentEnt.slotIndex != null) ? parentEnt.slotIndex : -1;
          let finalDx = ent.targetPos.x - ent.currentPos.x;
          let finalDz = ent.targetPos.z - ent.currentPos.z;
          let finalDist = Math.hypot(finalDx, finalDz);
          let moveDirX = 0;
          let moveDirZ = 0;
          let stepped = false;

          if (ent.waitTimer > 0) {
            ent.waitTimer = Math.max(0, ent.waitTimer - dt);
          } else if (finalDist > 0.008) {
            if (ent.waypoints.length === 0 || ent.waypointIdx >= ent.waypoints.length) {
              if (finalDist > 0.14) {
                this._planSubagentPath(ent, false);
              } else {
                ent.waypoints = [{ x: ent.targetPos.x, z: ent.targetPos.z }];
                ent.waypointIdx = 0;
              }
            }

            // Grounded rolling speed: 2.05 m/s in HQ, scaling smoothly up to 2.9 m/s on long expanded-campus trips
            const cruiseSpeed = 2.05 + Math.min(0.85, Math.max(0, (ent.totalPathDist - 6.0) * 0.085));
            let remainingStep = cruiseSpeed * dt;
            if (ent.waypointIdx === ent.waypoints.length - 1 && finalDist < 0.50) {
              remainingStep = Math.min(finalDist, Math.min(cruiseSpeed, Math.max(0.45, finalDist * 3.4)) * dt);
            }

            let guardLoop = 0;
            while (remainingStep > 1e-4 && ent.waypointIdx < ent.waypoints.length && guardLoop < 4) {
              guardLoop++;
              const wp = ent.waypoints[ent.waypointIdx];
              const isFinalWp = ent.waypointIdx === ent.waypoints.length - 1;
              const dx = wp.x - ent.currentPos.x;
              const dz = wp.z - ent.currentPos.z;
              const wpDist = Math.hypot(dx, dz);

              if (!isFinalWp && wpDist <= Math.max(0.10, remainingStep)) {
                const prevX = ent.currentPos.x;
                const prevZ = ent.currentPos.z;
                const res = this._navGrid.resolveStaticCollision(wp.x, wp.z, prevX, prevZ, ownDeskIdx);
                ent.currentPos.x = res.x;
                ent.currentPos.z = res.z;
                remainingStep = Math.max(0, remainingStep - wpDist);
                ent.waypointIdx++;
                if (wpDist > 1e-4) {
                  moveDirX = dx / wpDist;
                  moveDirZ = dz / wpDist;
                  stepped = true;
                }
                continue;
              }

              if (wpDist <= 0.012) {
                ent.waypointIdx++;
                continue;
              }

              const baseDirX = dx / wpDist;
              const baseDirZ = dz / wpDist;
              let dirX = baseDirX;
              let dirZ = baseDirZ;
              moveDirX = baseDirX;
              moveDirZ = baseDirZ;

              // Soft separation (0.46m cutoff) from Leads and sibling companion bots
              if (finalDist > 0.22) {
                let sepX = 0;
                let sepZ = 0;
                const cx = ent.currentPos.x;
                const cz = ent.currentPos.z;
                const cutoff = 0.46;
                const cutoffSq = cutoff * cutoff;

                for (let listIdx = 0; listIdx < 2; listIdx++) {
                  const list = listIdx === 0 ? activeLeads : activeSubBots;
                  for (let j = 0; j < list.length; j++) {
                    const other = list[j];
                    if (other === ent) continue;
                    const rx = cx - other.currentPos.x;
                    const rz = cz - other.currentPos.z;
                    const d2 = rx * rx + rz * rz;
                    if (d2 >= cutoffSq) continue;
                    if (d2 > 1e-6) {
                      const d = Math.sqrt(d2);
                      const w = (cutoff - d) / cutoff;
                      sepX += (rx / d) * w;
                      sepZ += (rz / d) * w;
                      const dotFwd = (-rx / d) * baseDirX + (-rz / d) * baseDirZ;
                      if (dotFwd > 0.45) {
                        sepX += -baseDirZ * 0.36 * w;
                        sepZ += baseDirX * 0.36 * w;
                      }
                    } else {
                      sepX += Math.cos(p) * 0.35;
                      sepZ += Math.sin(p) * 0.35;
                    }
                  }
                }

                const sepMag = Math.hypot(sepX, sepZ);
                if (sepMag > 1e-4) {
                  const scale = Math.min(0.58, sepMag * 0.50) / sepMag;
                  const bx = baseDirX + sepX * scale;
                  const bz = baseDirZ + sepZ * scale;
                  const bMag = Math.hypot(bx, bz);
                  if (bMag > 1e-4) {
                    dirX = bx / bMag;
                    dirZ = bz / bMag;
                  }
                }
              }

              const step = Math.min(wpDist, remainingStep);
              const prevX = ent.currentPos.x;
              const prevZ = ent.currentPos.z;
              let candX = prevX + dirX * step;
              let candZ = prevZ + dirZ * step;

              // Continuous wall-tunneling check + hard static/glass/desk/furniture collision guard
              let res = this._navGrid.resolveStaticCollision(candX, candZ, prevX, prevZ, ownDeskIdx);
              if (Math.hypot(res.x - prevX, res.z - prevZ) < step * 0.15 && (dirX !== baseDirX || dirZ !== baseDirZ)) {
                candX = prevX + baseDirX * step;
                candZ = prevZ + baseDirZ * step;
                res = this._navGrid.resolveStaticCollision(candX, candZ, prevX, prevZ, ownDeskIdx);
              }
              ent.currentPos.x = res.x;
              ent.currentPos.z = res.z;
              stepped = true;
              remainingStep = 0;

              if (isFinalWp && Math.hypot(ent.targetPos.x - res.x, ent.targetPos.z - res.z) <= 0.015) {
                ent.waypointIdx = ent.waypoints.length;
              }
            }

            finalDx = ent.targetPos.x - ent.currentPos.x;
            finalDz = ent.targetPos.z - ent.currentPos.z;
            finalDist = Math.hypot(finalDx, finalDz);
            if (finalDist <= 0.012) {
              const snap = this._navGrid.resolveStaticCollision(
                ent.targetPos.x, ent.targetPos.z, ent.currentPos.x, ent.currentPos.z, ownDeskIdx,
              );
              ent.currentPos.x = snap.x;
              ent.currentPos.z = snap.z;
              ent.waypointIdx = ent.waypoints.length;
              finalDist = Math.hypot(ent.targetPos.x - snap.x, ent.targetPos.z - snap.z);
            }
          } else {
            ent.waypointIdx = ent.waypoints.length;
          }
          ent.currentPos.y = PLINTH_H;

          const bx = ent.currentPos.x;
          const bz = ent.currentPos.z;
          const isRolling = finalDist > 0.05 && ent.waitTimer <= 0;

          // Smoothly face travel direction while rolling, then turn cleanly toward targetYaw upon arrival
          const desiredYaw = isRolling
            ? ((stepped && (moveDirX !== 0 || moveDirZ !== 0)) ? Math.atan2(moveDirX, moveDirZ) : Math.atan2(finalDx, finalDz))
            : ent.targetYaw;
          ent.currentYaw += shortestAngleDelta(ent.currentYaw, desiredYaw) * Math.min(1, dt * (isRolling ? 9.5 : 5.6));
          ent.yaw = ent.currentYaw;

          // Playful rolling tilt/bob/sway while moving; smoothly settle upright (pitch -> 0, roll -> 0) on arrival
          const targetPitch = isRolling ? 0.10 : 0.0;
          const targetRoll = isRolling ? Math.sin(t * 11.0 + p) * 0.05 : 0.0;
          const tiltAlpha = Math.min(1, dt * 10.0);
          ent.rollPitch += (targetPitch - ent.rollPitch) * tiltAlpha;
          ent.rollBank += (targetRoll - ent.rollBank) * tiltAlpha;

          const rollBob = isRolling ? Math.abs(Math.sin(t * 11.0 + p)) * 0.022 : 0;
          const breathY = isRolling ? 0 : ((active ? 0.008 : 0.0035) * (0.5 + 0.5 * Math.sin(t * (active ? 2.6 : 1.4) + p)));
          const hopY = ent.celebrateTimer > 0
            ? Math.abs(Math.sin(ent.celebrateTimer * Math.PI * 3.2)) * 0.18
            : (ent.pulseTimer > 0.95 ? Math.sin((ent.pulseTimer - 0.95) * Math.PI * 2.2) * 0.055 : 0);
          const errShake = (st === 'error' && !isRolling) ? Math.sin(t * 28.0 + p) * 0.012 : 0;
          const lookSway = isRolling ? 0 : (active ? Math.sin(t * 0.85 + p) * 0.10 : Math.sin(t * 0.42 + p) * 0.04);

          const by = PLINTH_H + breathY + rollBob + hopY;
          ent.worldPos.set(bx, by, bz);
          ent.headWorldPos.set(bx, by + 0.72, bz);

          const botScale = isSelected ? 1.12 : (isHovered ? 1.07 : 1.0);
          _pos.set(bx + errShake, by, bz);
          _euler.set(ent.rollPitch, ent.currentYaw + lookSway, ent.rollBank, 'YXZ');
          _quat.setFromEuler(_euler);
          _scale.set(botScale, botScale, botScale);
          _mat4.compose(_pos, _quat, _scale);

          this.subBotBodyMesh.setMatrixAt(subBotIdx, _mat4);
          this.subBotAccentMesh.setMatrixAt(subBotIdx, _mat4);
          this.subBotHardwareMesh.setMatrixAt(subBotIdx, _mat4);
          this.subBotOpticsMesh.setMatrixAt(subBotIdx, _mat4);
          this.subBotLedMesh.setMatrixAt(subBotIdx, _mat4);
          this.subBotAccentMesh.setColorAt(subBotIdx, _colA);

          // Natural pill-eye blink cycle (skipped during urgent error/waiting pulses)
          const blinkCycle = (t + p * 1.7) % 4.6;
          if (st !== 'error' && st !== 'waiting' && blinkCycle > 4.48) {
            _colB.multiplyScalar(0.24);
          }
          this.subBotLedMesh.setColorAt(subBotIdx, _colB);

          // Subtle floor alert/focus halo for selected, hovered, error, waiting, or pulsing Mini-Bots
          if ((isSelected || isHovered || st === 'error' || st === 'waiting' || ent.pulseTimer > 0) && haloIdx < MAX_INSTANCES * 2) {
            const ringScale = st === 'error'
              ? 0.64 + Math.sin(t * 8.0) * 0.05
              : (st === 'waiting' ? 0.62 + Math.sin(t * 4.2) * 0.04 : (isSelected ? 0.66 + Math.sin(t * 3.4) * 0.03 : 0.60));
            _pos.set(bx, PLINTH_H + 0.008, bz);
            _quat.identity();
            _scale.set(ringScale, 1, ringScale);
            _mat4.compose(_pos, _quat, _scale);
            this.robotHaloMesh.setMatrixAt(haloIdx, _mat4);

            if (st === 'error') _colC.setHex(0xe05263);
            else if (st === 'waiting') _colC.setHex(0xe5a93c);
            else _colC.setHex(parentEnt?.theme?.accentHex || ent.theme.accentHex || ent.theme.hex);
            this.robotHaloMesh.setColorAt(haloIdx, _colC);
            haloIdx++;
          }

          subBotIdx++;
        }
      }
    }

    // Commit exact counts & dirty flags across all multi-material layers
    this.robotTorsoShellMesh.count = leadIdx;
    this.robotTorsoCowlMesh.count = leadIdx;
    this.robotTorsoFrameMesh.count = leadIdx;
    this.robotTorsoHardwareMesh.count = leadIdx;
    this.robotTorsoLedMesh.count = leadIdx;
    this.robotTurbineMesh.count = leadIdx;

    this.robotSeatedLegsShellMesh.count = seatedIdx;
    this.robotSeatedLegsCowlMesh.count = seatedIdx;
    this.robotSeatedLegsFrameMesh.count = seatedIdx;
    this.robotSeatedLegsHardwareMesh.count = seatedIdx;

    this.robotLegShellMesh.count = standingLegIdx;
    this.robotLegCowlMesh.count = standingLegIdx;
    this.robotLegFrameMesh.count = standingLegIdx;
    this.robotLegHardwareMesh.count = standingLegIdx;

    this.robotHeadShellMesh.count = leadIdx;
    this.robotHeadCowlMesh.count = leadIdx;
    this.robotHeadFrameMesh.count = leadIdx;
    this.robotHeadHardwareMesh.count = leadIdx;
    this.robotVisorMesh.count = leadIdx;
    this.robotEyesMesh.count = leadIdx;
    this.robotHeadBeaconMesh.count = leadIdx;

    this.robotLeftArmShellMesh.count = leadIdx;
    this.robotLeftArmFrameMesh.count = leadIdx;
    this.robotLeftArmHardwareMesh.count = leadIdx;
    this.robotRightArmShellMesh.count = leadIdx;
    this.robotRightArmFrameMesh.count = leadIdx;
    this.robotRightArmHardwareMesh.count = leadIdx;

    this.robotHaloMesh.count = haloIdx;

    this.subBotBodyMesh.count = subBotIdx;
    this.subBotAccentMesh.count = subBotIdx;
    this.subBotHardwareMesh.count = subBotIdx;
    this.subBotOpticsMesh.count = subBotIdx;
    this.subBotLedMesh.count = subBotIdx;

    this.subPipBodyMesh.count = subPipIdx;
    this.subPipRimMesh.count = subPipIdx;
    this.subPipLedMesh.count = subPipIdx;

    this.robotTorsoShellMesh.instanceMatrix.needsUpdate = true;
    this.robotTorsoCowlMesh.instanceMatrix.needsUpdate = true;
    this.robotTorsoFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotTorsoHardwareMesh.instanceMatrix.needsUpdate = true;
    this.robotTorsoLedMesh.instanceMatrix.needsUpdate = true;
    this.robotTurbineMesh.instanceMatrix.needsUpdate = true;

    this.robotSeatedLegsShellMesh.instanceMatrix.needsUpdate = true;
    this.robotSeatedLegsCowlMesh.instanceMatrix.needsUpdate = true;
    this.robotSeatedLegsFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotSeatedLegsHardwareMesh.instanceMatrix.needsUpdate = true;

    this.robotLegShellMesh.instanceMatrix.needsUpdate = true;
    this.robotLegCowlMesh.instanceMatrix.needsUpdate = true;
    this.robotLegFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotLegHardwareMesh.instanceMatrix.needsUpdate = true;

    this.robotHeadShellMesh.instanceMatrix.needsUpdate = true;
    this.robotHeadCowlMesh.instanceMatrix.needsUpdate = true;
    this.robotHeadFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotHeadHardwareMesh.instanceMatrix.needsUpdate = true;
    this.robotVisorMesh.instanceMatrix.needsUpdate = true;
    this.robotEyesMesh.instanceMatrix.needsUpdate = true;
    this.robotHeadBeaconMesh.instanceMatrix.needsUpdate = true;

    this.robotLeftArmShellMesh.instanceMatrix.needsUpdate = true;
    this.robotLeftArmFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotLeftArmHardwareMesh.instanceMatrix.needsUpdate = true;
    this.robotRightArmShellMesh.instanceMatrix.needsUpdate = true;
    this.robotRightArmFrameMesh.instanceMatrix.needsUpdate = true;
    this.robotRightArmHardwareMesh.instanceMatrix.needsUpdate = true;

    this.robotHaloMesh.instanceMatrix.needsUpdate = true;

    if (this.robotTorsoShellMesh.instanceColor) this.robotTorsoShellMesh.instanceColor.needsUpdate = true;
    if (this.robotTorsoLedMesh.instanceColor) this.robotTorsoLedMesh.instanceColor.needsUpdate = true;
    if (this.robotSeatedLegsShellMesh.instanceColor) this.robotSeatedLegsShellMesh.instanceColor.needsUpdate = true;
    if (this.robotLegShellMesh.instanceColor) this.robotLegShellMesh.instanceColor.needsUpdate = true;
    if (this.robotHeadShellMesh.instanceColor) this.robotHeadShellMesh.instanceColor.needsUpdate = true;
    if (this.robotEyesMesh.instanceColor) this.robotEyesMesh.instanceColor.needsUpdate = true;
    if (this.robotHeadBeaconMesh.instanceColor) this.robotHeadBeaconMesh.instanceColor.needsUpdate = true;
    if (this.robotLeftArmShellMesh.instanceColor) this.robotLeftArmShellMesh.instanceColor.needsUpdate = true;
    if (this.robotRightArmShellMesh.instanceColor) this.robotRightArmShellMesh.instanceColor.needsUpdate = true;
    if (this.robotHaloMesh.instanceColor) this.robotHaloMesh.instanceColor.needsUpdate = true;

    this.subBotBodyMesh.instanceMatrix.needsUpdate = true;
    this.subBotAccentMesh.instanceMatrix.needsUpdate = true;
    this.subBotHardwareMesh.instanceMatrix.needsUpdate = true;
    this.subBotOpticsMesh.instanceMatrix.needsUpdate = true;
    this.subBotLedMesh.instanceMatrix.needsUpdate = true;
    if (this.subBotAccentMesh.instanceColor) this.subBotAccentMesh.instanceColor.needsUpdate = true;
    if (this.subBotLedMesh.instanceColor) this.subBotLedMesh.instanceColor.needsUpdate = true;

    this.subPipBodyMesh.instanceMatrix.needsUpdate = true;
    this.subPipRimMesh.instanceMatrix.needsUpdate = true;
    this.subPipLedMesh.instanceMatrix.needsUpdate = true;
    if (this.subPipRimMesh.instanceColor) this.subPipRimMesh.instanceColor.needsUpdate = true;
    if (this.subPipLedMesh.instanceColor) this.subPipLedMesh.instanceColor.needsUpdate = true;

    // Reactive Desk Monitors: per-instance top status accent strip + subtle oak desk ambient wash
    const deskSlots = this._deskSlotOrder;
    let washIdx = 0;
    for (let i = 0; i < deskSlots.length; i++) {
      const ds = deskSlots[i];
      const lead = this._seatedLeadBySlot.get(ds.slotIdx);
      if (!lead) {
        _colA.setHex(0x2a2e36);
        this.monitorStatusBarMesh.setColorAt(i, _colA);
        continue;
      }

      const st = lead.agent.state || 'idle';
      const p = lead.phase;
      let emitWash = false;

      if (st === 'coding') {
        _colA.setHex(0x6ba3f7);
        emitWash = true;
      } else if (st === 'running_cmd') {
        _colA.setHex(0x4db896);
        emitWash = true;
      } else if (st === 'thinking') {
        _colA.setHex(0xa389e0);
        emitWash = true;
      } else if (st === 'reading') {
        _colA.setHex(0x67c3d6);
        emitWash = true;
      } else if (st === 'waiting') {
        const pulse = 0.68 + 0.32 * Math.sin(t * 4.6 + p);
        _colA.setHex(0xf59e0b).lerp(_colC.setHex(0xfef08a), pulse * 0.38);
        emitWash = true;
      } else if (st === 'error') {
        const pulse = 0.62 + 0.38 * Math.sin(t * 8.4 + p);
        _colA.setHex(0xef4444).lerp(_colC.setHex(0xffb4b4), pulse * 0.42);
        emitWash = true;
      } else {
        _colA.setHex(0x5a606c);
      }

      // Brief 0.65s live event pulse when agent emits an action
      if (lead._monitorFlashTimer > 0) {
        const f = Math.sin((lead._monitorFlashTimer / 0.65) * Math.PI);
        _colB.setHex(lead._monitorFlashHex || 0x6ba3f7);
        _colA.lerp(_colB, Math.min(1, 0.72 * f));
        _colA.lerp(_colC.setHex(0xffffff), 0.32 * f);
        emitWash = true;
      }

      this.monitorStatusBarMesh.setColorAt(i, _colA);

      if (emitWash && washIdx < MAX_INSTANCES) {
        _pos.set(ds.x, PLINTH_H, ds.z);
        _euler.set(0, ds.yaw, 0);
        _quat.setFromEuler(_euler);
        const washScale = (lead._monitorFlashTimer > 0)
          ? (1.0 + 0.14 * Math.sin((lead._monitorFlashTimer / 0.65) * Math.PI))
          : 1.0;
        _scale.set(washScale, 1, washScale);
        _mat4.compose(_pos, _quat, _scale);
        this.deskStatusWashMesh.setMatrixAt(washIdx, _mat4);
        this.deskStatusWashMesh.setColorAt(washIdx, _colA);
        washIdx++;
      }
    }

    if (this.monitorStatusBarMesh.instanceColor) {
      this.monitorStatusBarMesh.instanceColor.needsUpdate = true;
    }
    this.deskStatusWashMesh.count = washIdx;
    this.deskStatusWashMesh.instanceMatrix.needsUpdate = true;
    if (this.deskStatusWashMesh.instanceColor) {
      this.deskStatusWashMesh.instanceColor.needsUpdate = true;
    }
  }

  _updateParabolicArcs(t) {
    const pairs = this._activeArcPairs;
    const theme = STUDIO_THEMES[this._themeTo] || STUDIO_THEMES.day;
    const smallStudio = pairs.length <= 6;

    const posArr = this._arcPosArr;
    const colArr = this._arcColArr;
    const glowPosArr = this._arcGlowPosArr;
    const glowColArr = this._arcGlowColArr;

    let vIdx = 0;
    let glowVIdx = 0;
    let pktIdx = 0;
    let hasEmphasisArc = false;

    for (let i = 0; i < pairs.length; i++) {
      const { parent, child } = pairs[i];
      const childSt = child.agent.state || 'idle';
      const isFocus = (parent.id === this.selectedId) || (child.id === this.selectedId)
        || (parent.id === this.hoveredId) || (child.id === this.hoveredId);
      const isError = childSt === 'error';
      const isWaiting = childSt === 'waiting';
      const isAlert = isError || isWaiting;
      const isChildActive = isActiveState(childSt);

      // Focus-only clutter discipline:
      // - Always draw for selected/hovered pairs and urgent error/waiting alerts
      // - In small cozy studios (<= 6 subagents), draw subtle delicate arcs for active working subagents
      // - In large fleets (> 6 subagents), NEVER draw spiderweb ambient arcs
      if (!isFocus && !isAlert && !(smallStudio && isChildActive)) continue;
      if (isFocus || isAlert) hasEmphasisArc = true;

      // Connect cleanly from Lead's torso/head to Subagent Mini-Bot's optical dish or Status Pip dome
      const sx = parent.headWorldPos.x;
      const sy = parent.headWorldPos.y - 0.04;
      const sz = parent.headWorldPos.z;
      const ex = child.worldPos.x;
      const ey = child.worldPos.y + (child.renderMode === 'pip' ? 0.12 : 0.60);
      const ez = child.worldPos.z;

      // Graceful low architectural parabola (peak height 1.15 .. 1.95m above plinth floor)
      const dist = Math.hypot(ex - sx, ez - sz);
      const minPeak = Math.max(sy, ey) + 0.32;
      const targetPeak = Math.max(minPeak, PLINTH_H + THREE.MathUtils.clamp(1.15 + dist * 0.14, 1.15, 1.95));
      const cx = (sx + ex) * 0.5;
      const cy = 2 * targetPeak - 0.5 * (sy + ey);
      const cz = (sz + ez) * 0.5;

      let pktHex = theme.arcCore;
      if (isError) {
        _colA.setHex(0xcf3848);
        _colB.setHex(0xff8a95);
        pktHex = 0xffccd2;
      } else if (isWaiting) {
        _colA.setHex(0xd6891f);
        _colB.setHex(0xfcd34d);
        pktHex = 0xfef3c7;
      } else if (isFocus) {
        _colA.setHex(theme.arcEdge);
        _colB.setHex(0xfff0e4);
        pktHex = 0xfff5eb;
      } else {
        // Ultra-delicate translucent terracotta arc for small cozy studio
        _colA.setHex(theme.arcDim);
        _colB.setHex(theme.arcEdge);
        pktHex = theme.arcCore;
      }

      let prevX = sx, prevY = sy, prevZ = sz;
      for (let s = 1; s <= ARC_SEGMENTS; s++) {
        const u = s / ARC_SEGMENTS;
        const inv = 1 - u;
        const px = inv * inv * sx + 2 * inv * u * cx + u * u * ex;
        const py = inv * inv * sy + 2 * inv * u * cy + u * u * ey;
        const pz = inv * inv * sz + 2 * inv * u * cz + u * u * ez;

        const peak = Math.sin(u * Math.PI);
        _colC.copy(_colA).lerp(_colB, peak);

        const o = vIdx * 3;
        posArr[o]     = prevX; posArr[o + 1] = prevY; posArr[o + 2] = prevZ;
        posArr[o + 3] = px;    posArr[o + 4] = py;    posArr[o + 5] = pz;
        colArr[o]     = _colC.r; colArr[o + 1] = _colC.g; colArr[o + 2] = _colC.b;
        colArr[o + 3] = _colC.r; colArr[o + 4] = _colC.g; colArr[o + 5] = _colC.b;
        vIdx += 2;

        if ((isFocus || isAlert) && glowVIdx + 2 <= 48 * ARC_SEGMENTS * 2) {
          const go = glowVIdx * 3;
          glowPosArr[go]     = prevX; glowPosArr[go + 1] = prevY + 0.016; glowPosArr[go + 2] = prevZ;
          glowPosArr[go + 3] = px;    glowPosArr[go + 4] = py + 0.016;    glowPosArr[go + 5] = pz;
          glowColArr[go]     = _colB.r; glowColArr[go + 1] = _colB.g; glowColArr[go + 2] = _colB.b;
          glowColArr[go + 3] = _colB.r; glowColArr[go + 4] = _colB.g; glowColArr[go + 5] = _colB.b;
          glowVIdx += 2;
        }

        prevX = px; prevY = py; prevZ = pz;
      }

      if ((isChildActive || isFocus || isAlert) && pktIdx < MAX_INSTANCES) {
        const speed = (isFocus || isAlert) ? 0.62 : 0.38;
        const u = ((t * speed + child.phase * 0.37) % 1 + 1) % 1;
        const inv = 1 - u;
        const bx = inv * inv * sx + 2 * inv * u * cx + u * u * ex;
        const by = inv * inv * sy + 2 * inv * u * cy + u * u * ey;
        const bz = inv * inv * sz + 2 * inv * u * cz + u * u * ez;
        const sc = (isFocus || isAlert ? 1.15 : 0.72) * (0.7 + 0.3 * Math.sin(u * Math.PI));

        _pos.set(bx, by, bz);
        _quat.identity();
        _scale.set(sc, sc, sc);
        _mat4.compose(_pos, _quat, _scale);
        this.arcPacketMesh.setMatrixAt(pktIdx, _mat4);
        this.arcPacketMesh.setColorAt(pktIdx, _colC.setHex(pktHex));
        pktIdx++;
      }
    }

    this._arcLines.geometry.setDrawRange(0, vIdx);
    this._arcLines.geometry.attributes.position.needsUpdate = true;
    this._arcLines.geometry.attributes.color.needsUpdate = true;
    this._arcMat.opacity = hasEmphasisArc ? 0.88 : 0.44;

    this._arcGlowLines.geometry.setDrawRange(0, glowVIdx);
    this._arcGlowLines.geometry.attributes.position.needsUpdate = true;
    this._arcGlowLines.geometry.attributes.color.needsUpdate = true;

    this.arcPacketMesh.count = pktIdx;
    this.arcPacketMesh.instanceMatrix.needsUpdate = true;
    if (this.arcPacketMesh.instanceColor) this.arcPacketMesh.instanceColor.needsUpdate = true;

    this._updateConflictArcs(t);
  }

  _updateConflictArcs(t) {
    const posArr = this._confPosArr;
    let vIdx = 0;

    for (let i = 0; i < this.conflicts.length && i < MAX_CONFLICTS; i++) {
      const c = this.conflicts[i];
      const ids = c?.agent_ids || c?.agents || [];
      if (ids.length < 2) continue;
      const a = this.robots.get(ids[0]);
      const b = this.robots.get(ids[1]);
      if (!a || !b) continue;

      const sx = a.headWorldPos.x;
      const sy = a.headWorldPos.y + 0.10;
      const sz = a.headWorldPos.z;
      const ex = b.headWorldPos.x;
      const ey = b.headWorldPos.y + 0.10;
      const ez = b.headWorldPos.z;
      const cx = (sx + ex) * 0.5;
      const cy = Math.max(sy, ey) + 1.1 + Math.sin(t * 5.0 + i) * 0.08;
      const cz = (sz + ez) * 0.5;

      let prevX = sx, prevY = sy, prevZ = sz;
      for (let s = 1; s <= CONFLICT_SEGMENTS; s++) {
        const u = s / CONFLICT_SEGMENTS;
        const inv = 1 - u;
        const px = inv * inv * sx + 2 * inv * u * cx + u * u * ex;
        const py = inv * inv * sy + 2 * inv * u * cy + u * u * ey;
        const pz = inv * inv * sz + 2 * inv * u * cz + u * u * ez;
        if (s % 2 === 1) {
          const o = vIdx * 3;
          posArr[o]     = prevX; posArr[o + 1] = prevY; posArr[o + 2] = prevZ;
          posArr[o + 3] = px;    posArr[o + 4] = py;    posArr[o + 5] = pz;
          vIdx += 2;
        }
        prevX = px; prevY = py; prevZ = pz;
      }
    }

    this._confLines.geometry.setDrawRange(0, vIdx);
    this._confLines.geometry.attributes.position.needsUpdate = true;
    this._confMat.opacity = 0.65 + 0.28 * Math.sin(t * 7.0);
  }

  // --------------------------------------------------------------------------
  // Camera Controls, Presets, Theme & Modes (Public Drop-In API)
  // --------------------------------------------------------------------------

  _applyCameraTransform() {
    const { theta, phi, frustum, lookAt } = this.cam;
    const aspect = Math.max(0.2, this._viewW / Math.max(1, this._viewH));
    const halfH = frustum * 0.5;
    const halfW = halfH * aspect;

    this.camera.left = -halfW;
    this.camera.right = halfW;
    this.camera.top = halfH;
    this.camera.bottom = -halfH;
    this.camera.updateProjectionMatrix();

    const sinPhi = Math.sin(phi);
    const cosPhi = Math.cos(phi);
    const cx = lookAt.x + CAM_DIST * sinPhi * Math.sin(theta);
    const cy = lookAt.y + CAM_DIST * cosPhi;
    const cz = lookAt.z + CAM_DIST * sinPhi * Math.cos(theta);

    this.camera.position.set(cx, cy, cz);
    this.camera.lookAt(lookAt);
  }

  setCameraPreset(name) {
    const preset = CAMERA_PRESETS[name] || CAMERA_PRESETS.overview;
    const resolvedName = CAMERA_PRESETS[name] ? name : 'overview';
    this.activePreset = resolvedName;
    this.autoOrbit = false;
    this.directorTour = false;
    this.followMode = false;
    this.povMode = false;

    this.cam.targetTheta = preset.theta;
    this.cam.targetPhi = preset.phi;
    if (resolvedName === 'overview') {
      this.cam.targetFrustum = this._computeOverviewFrustum();
      this.cam.targetLookAt.copy(this._computeOverviewLookAt());
    } else {
      // Every room preset points directly to its real anchored room in the 6-Room HQ!
      this.cam.targetFrustum = preset.frustum;
      this.cam.targetLookAt.set(preset.lookAt[0], preset.lookAt[1], preset.lookAt[2]);
    }
    this.onCameraModeChange();
    this.onCameraZoneChange(resolvedName === 'garden' || resolvedName === 'terrace' ? 0.65 : 0.0, this.themeMode);
  }

  setPreset(name) {
    this.setCameraPreset(name);
  }

  resetCamera() {
    this.setCameraPreset('overview');
  }

  zoomBy(factor) {
    const maxFrust = Math.max(22, this._computeOverviewFrustum() * 1.9);
    this.cam.targetFrustum = THREE.MathUtils.clamp(this.cam.targetFrustum * factor, 3.0, maxFrust);
  }

  setSelected(id) {
    const prevId = this.selectedId;
    this.selectedId = id || null;

    if (prevId && this.robots.has(prevId)) {
      const prev = this.robots.get(prevId);
      if (prev.labelEl) prev.labelEl.classList.remove('selected');
    }
    if (this.selectedId && this.robots.has(this.selectedId)) {
      const cur = this.robots.get(this.selectedId);
      this._ensureLabelDOM(cur);
      if (cur.labelEl) cur.labelEl.classList.add('selected');
    } else if (!this.selectedId) {
      if (this.followMode || this.povMode) {
        this.followMode = false;
        this.povMode = false;
        this.onCameraModeChange();
      }
    }

    // In large fleets (> 15 agents), smoothly expand/condense the selected squad's subagents between Pips & Mini-Bots!
    if (this.agents.length > 15 && !this.focusedSquadLeadId) {
      const nextExpanded = this._computeExpandedParentId();
      if (nextExpanded !== this._lastExpandedParentId) {
        this._layoutSubagents();
      }
    }
  }

  focusAgent(agentId) {
    const ent = this.robots.get(agentId);
    if (!ent) return;
    this.activePreset = null;
    this.directorTour = false;
    const lookY = ent.isSubagent
      ? (PLINTH_H + (ent.renderMode === 'pip' ? 0.16 : 0.42))
      : (PLINTH_H + 0.85);
    this.cam.targetLookAt.set(ent.worldPos.x, lookY, ent.worldPos.z);
    this.cam.targetFrustum = Math.min(this.cam.targetFrustum, 6.2);
    this.cam.targetPhi = 0.312 * Math.PI;
    this.onCameraModeChange();
  }

  setAutoOrbit(enabled) {
    this.autoOrbit = Boolean(enabled);
    if (this.autoOrbit) {
      this.directorTour = false;
      this.povMode = false;
    }
    this.onCameraModeChange();
  }

  setFollowMode(enabled) {
    const on = Boolean(enabled) && Boolean(this.selectedId && this.robots.has(this.selectedId));
    this.followMode = on;
    if (on) {
      this.povMode = false;
      this.directorTour = false;
      this.autoOrbit = false;
      this.focusAgent(this.selectedId);
    }
    this.onCameraModeChange();
    return this.followMode;
  }

  setPovMode(enabled) {
    const on = Boolean(enabled) && Boolean(this.selectedId && this.robots.has(this.selectedId));
    this.povMode = on;
    if (on) {
      this.followMode = false;
      this.directorTour = false;
      this.autoOrbit = false;
      const ent = this.robots.get(this.selectedId);
      if (ent) {
        this.cam.targetTheta = ent.yaw + Math.PI + 0.35;
        this.cam.targetPhi = 0.385 * Math.PI;
        this.cam.targetFrustum = 3.8;
        const povY = ent.isSubagent
          ? (PLINTH_H + (ent.renderMode === 'pip' ? 0.22 : 0.48))
          : (PLINTH_H + 0.92);
        this.cam.targetLookAt.set(ent.worldPos.x, povY, ent.worldPos.z);
      }
    } else {
      this.cam.targetPhi = CAMERA_PRESETS.overview.phi;
      this.cam.targetFrustum = Math.max(this.cam.targetFrustum, 7.6);
    }
    this.onCameraModeChange();
    return this.povMode;
  }

  setDirectorTour(enabled) {
    this.directorTour = Boolean(enabled);
    if (this.directorTour) {
      this.autoOrbit = false;
      this.followMode = false;
      this.povMode = false;
      this._tourTimer = 0;
    }
    this.onCameraModeChange();
  }

  setConflicts(conflicts) {
    this.conflicts = Array.isArray(conflicts) ? conflicts : [];
  }

  _formatSemanticWhisper(evType, ev, ent) {
    const extractFile = (raw) => {
      if (!raw || typeof raw !== 'string') return '';
      const trimmed = raw.trim().replace(/^["'`]|["'`]$/g, '');
      const m = trimmed.match(/([\w.-]+\.(?:go|ts|tsx|js|jsx|mjs|py|rs|rb|java|kt|c|cc|cpp|h|hpp|css|scss|html|json|yaml|yml|toml|md|sql|sh|proto|txt|env|lock))/i);
      if (m) return m[1];
      if (trimmed.includes('/')) {
        const seg = trimmed.split('/').pop();
        if (seg && seg.length <= 24) return seg;
      }
      return '';
    };

    const compactWords = (raw, maxWords = 2) => {
      const cleaned = String(raw || '')
        .replace(/[`"'<>]/g, '')
        .replace(/^(edited|edit|updated|writing|write|read|reading|running|run|ran|exec|execute|executed|thinking|error|failed|warning)\s*[:·-]?\s*/i, '')
        .replace(/\s+/g, ' ')
        .trim();
      if (!cleaned) return '';
      return cleaned.split(' ').slice(0, maxWords).join(' ');
    };

    const fileName = extractFile(ev?.file || ev?.path || '')
      || extractFile(ev?.summary || '')
      || extractFile(ent?.agent?.current_file || '');

    if (evType === 'file_edit') {
      return fileName ? `Edit ${truncate(fileName, 16)}` : `Edit ${truncate(compactWords(ev?.summary || ev?.tool, 2) || 'file', 16)}`;
    }
    if (evType === 'file_read') {
      return fileName ? `Read ${truncate(fileName, 16)}` : `Read ${truncate(compactWords(ev?.summary || ev?.tool, 2) || 'source', 16)}`;
    }
    if (evType === 'command') {
      const rawCmd = String(ev?.command || ev?.summary || ev?.tool || ent?.agent?.current_tool || '')
        .replace(/^\$\s*/, '')
        .replace(/^(run|running|ran|exec|execute)\s+/i, '')
        .trim();
      const shortCmd = rawCmd.split(/\s+/).slice(0, 2).join(' ');
      const passed = ev?.exit_code === 0 || ev?.ok === true || /(?:✓|passed|ok\b)/i.test(String(ev?.summary || ''));
      if (shortCmd) {
        return passed ? `${truncate(shortCmd, 18)} ✓` : `Run ${truncate(shortCmd, 17)}`;
      }
      return passed ? 'Cmd done ✓' : 'Run command';
    }
    if (evType === 'error') {
      const msg = String(ev?.summary || ev?.message || '');
      const exitMatch = msg.match(/exit(?:\s+code|\s+status)?\s*[:=]?\s*(\d+)/i);
      if (ev?.exit_code != null && ev.exit_code !== 0) {
        return `Error · exit ${ev.exit_code}`;
      }
      if (exitMatch) {
        return `Error · exit ${exitMatch[1]}`;
      }
      const brief = compactWords(msg, 2);
      return brief ? `Error · ${truncate(brief, 13)}` : 'Error';
    }
    if (evType === 'waiting') {
      const hint = String(ev?.summary || ev?.message || '');
      if (/review|approv/i.test(hint)) return 'Needs review';
      return 'Needs input';
    }
    if (evType === 'thinking') {
      const brief = compactWords(ev?.summary || ev?.message, 2);
      return brief ? truncate(brief, 20) : 'Planning…';
    }
    if (evType === 'complete' || evType === 'task_complete') {
      return 'Task done ✓';
    }
    const fallback = compactWords(ev?.summary || ev?.tool || ev?.message, 3);
    return fallback ? truncate(fallback, 22) : '';
  }

  _trySpawnSemanticChip(ent, evType, ev) {
    if (!ent || this._eventChips.length === 0 || this.povMode) return;

    // Rate-limit per agent (>= 2.2s cooldown) so whispers stay calm and editorial
    const lastAt = ent._lastChipAt != null ? ent._lastChipAt : -10;
    if (this.elapsed - lastAt < 2.2) return;

    const isUrgent = evType === 'error' || evType === 'waiting';
    const isPriorityAgent = ent.id === this.selectedId || ent.id === this.hoveredId;

    // Verify agent is currently visible inside viewport before spending one of our 4 chip slots
    this._proj.copy(ent.headWorldPos).project(this.camera);
    if (this._proj.z < -1.2 || this._proj.z > 1.2) return;
    const sx = (this._proj.x * 0.5 + 0.5) * this._viewW;
    const sy = (-this._proj.y * 0.5 + 0.5) * this._viewH;
    if (sx < 36 || sx > this._viewW - 36 || sy < 36 || sy > this._viewH - 36) return;

    // Enforce max 4 concurrent chips on screen: never spam or overwrite newer chips unnecessarily
    let activeCount = 0;
    for (let i = 0; i < this._eventChips.length; i++) {
      if (this._eventChips[i].active) activeCount++;
    }
    if (activeCount >= 4 && !isUrgent && !isPriorityAgent) return;

    const text = this._formatSemanticWhisper(evType, ev, ent);
    if (!text) return;

    ent._lastChipAt = this.elapsed;
    this.spawnEventChip(ent.headWorldPos, text, evType, ent);
  }

  triggerAgentEvent(agentId, evType, ev) {
    const ent = this.robots.get(agentId);
    if (!ent) return;
    ent.pulseTimer = 1.4;
    if (evType === 'complete' || evType === 'task_complete') {
      ent.celebrateTimer = 1.1;
    }

    // Trigger 0.65s reactive desk monitor flash pulse
    const flashHex = evType === 'error'
      ? 0xff4d5e
      : (evType === 'command' || evType === 'complete' || evType === 'task_complete')
        ? 0x34d399
        : evType === 'waiting'
          ? 0xfbbf24
          : evType === 'thinking'
            ? 0xc084fc
            : evType === 'file_read'
              ? 0x38bdf8
              : 0x60a5fa;
    ent._monitorFlashTimer = 0.65;
    ent._monitorFlashHex = flashHex;
    if (ent.isSubagent && ent.parentId && evType === 'error') {
      const parentEnt = this.robots.get(ent.parentId);
      if (parentEnt) {
        parentEnt._monitorFlashTimer = 0.65;
        parentEnt._monitorFlashHex = 0xff4d5e;
      }
    }

    const trackedEvent = evType === 'file_edit'
      || evType === 'command'
      || evType === 'error'
      || evType === 'thinking'
      || evType === 'file_read'
      || evType === 'waiting'
      || evType === 'complete'
      || evType === 'task_complete';
    if (!trackedEvent && agentId !== this.selectedId && agentId !== this.hoveredId) return;

    this._trySpawnSemanticChip(ent, evType, ev);
  }

  spawnEventChip(worldPos, text, evType = 'status', trackEntity = null) {
    if (!text || this._eventChips.length === 0) return;

    // Prefer an inactive slot, or refresh an existing slot for the same agent, else preempt oldest non-alert chip
    let chosen = null;
    for (let i = 0; i < this._eventChips.length; i++) {
      const c = this._eventChips[i];
      if (trackEntity && c.active && c.entityId === trackEntity.id) {
        chosen = c;
        break;
      }
    }
    if (!chosen) {
      for (let i = 0; i < this._eventChips.length; i++) {
        if (!this._eventChips[i].active) {
          chosen = this._eventChips[i];
          break;
        }
      }
    }
    if (!chosen) {
      let oldestAge = -1;
      for (let i = 0; i < this._eventChips.length; i++) {
        const c = this._eventChips[i];
        const cUrgent = c.evType === 'error' || c.evType === 'waiting';
        const score = c.age + (cUrgent ? -1.0 : 0);
        if (score > oldestAge) {
          oldestAge = score;
          chosen = c;
        }
      }
    }
    if (!chosen) {
      chosen = this._eventChips[this._chipCursor];
      this._chipCursor = (this._chipCursor + 1) % this._eventChips.length;
    }

    chosen.active = true;
    chosen.age = 0;
    chosen.life = (evType === 'error' || evType === 'waiting') ? 2.6 : 2.25;
    chosen.evType = evType || 'status';
    chosen.worldPos.copy(worldPos);
    chosen.entity = trackEntity;
    chosen.entityId = trackEntity ? trackEntity.id : null;
    chosen.yOffset = trackEntity
      ? (trackEntity.isSubagent ? (trackEntity.renderMode === 'pip' ? 0.22 : 0.30) : 0.42)
      : 0;
    chosen.el.dataset.evType = chosen.evType;
    chosen.el.textContent = truncate(text, 22);
    chosen.el.style.display = 'inline-flex';
    chosen.el.style.opacity = '0';

    // Crisp theme-compatible fallback accent for waiting & complete chips (others styled in CSS)
    if (chosen.evType === 'waiting') {
      chosen.el.style.borderColor = 'rgba(229, 169, 60, 0.65)';
      chosen.el.style.color = '#d98a12';
    } else if (chosen.evType === 'complete' || chosen.evType === 'task_complete') {
      chosen.el.style.borderColor = 'rgba(77, 184, 150, 0.60)';
      chosen.el.style.color = '#3fa785';
    } else {
      chosen.el.style.borderColor = '';
      chosen.el.style.color = '';
    }
  }

  updateWallBoard(_snap) {
    // Safe no-op in minimalist architectural studio
  }

  captureSnapshot() {
    if (this._disposed) return null;
    try {
      this.renderer.render(this.scene, this.camera);
      return this.canvas.toDataURL('image/png');
    } catch (_) {
      return null;
    }
  }

  setTheme(mode, instant = false) {
    const normalized = STUDIO_THEMES[mode] ? mode : 'day';
    this.themeMode = normalized;
    if (instant) {
      this._applyThemeImmediate(normalized);
    } else {
      this._themeFrom = this._themeTo;
      this._themeTo = normalized;
      this._themeBlend = 0.0;
    }
    this.onCameraZoneChange(0.0, this.themeMode);
    return this.themeMode;
  }

  cycleTheme() {
    const idx = THEME_ORDER.indexOf(this.themeMode);
    const next = THEME_ORDER[(idx + 1) % THEME_ORDER.length];
    return this.setTheme(next, false);
  }

  toggleTheme() {
    return this.cycleTheme();
  }

  setLabelMode(mode) {
    this.labelMode = mode === 'all' ? 'all' : 'auto';
    return this.labelMode;
  }

  setBackdropMode(mode) {
    const next = mode === 'campus' ? 'campus' : 'studio';
    this.backdropMode = next;
    this._campusGroup.visible = next === 'campus';
    this._mullionPlane.visible = next === 'studio';
    this.onBackdropModeChange(next);
    return next;
  }

  _applyThemeImmediate(mode) {
    this._themeFrom = mode;
    this._themeTo = mode;
    this._themeBlend = 1.0;
    this._applyThemeMix(STUDIO_THEMES[mode], STUDIO_THEMES[mode], 1.0);
  }

  _applyThemeMix(a, b, u) {
    const lerpCol = (target, hexA, hexB) => {
      _colA.setHex(hexA);
      _colB.setHex(hexB);
      target.copy(_colA).lerp(_colB, u);
    };

    lerpCol(this.scene.background, a.bg, b.bg);
    lerpCol(this._backdropMat.color, a.backdropFloor, b.backdropFloor);
    lerpCol(this._mats.wall.color, a.wall, b.wall);
    lerpCol(this._mats.wallCap.color, a.wallCap, b.wallCap);
    lerpCol(this._mats.plinthRim.color, a.plinthRim, b.plinthRim);
    lerpCol(this._mats.oakFloor.color, a.oakTint, b.oakTint);

    // Architectural Room Furniture & Courtyard Theme Harmony
    lerpCol(this._mats.bronzeFrame.color, a.bronzeFrame, b.bronzeFrame);
    lerpCol(this._mats.frostedGlass.color, a.frostedGlass, b.frostedGlass);
    this._mats.frostedGlass.opacity = THREE.MathUtils.lerp(a.frostedOpacity, b.frostedOpacity, u);
    lerpCol(this._mats.windowGlass.color, a.windowGlass, b.windowGlass);
    this._mats.windowGlass.opacity = THREE.MathUtils.lerp(a.windowOpacity, b.windowOpacity, u);

    lerpCol(this._mats.serverChassis.color, a.serverChassis, b.serverChassis);
    lerpCol(this._mats.serverTrim.color, a.serverTrim, b.serverTrim);
    lerpCol(this._mats.holoTable.color, a.holoTable, b.holoTable);
    lerpCol(this._mats.holoTableTop.color, a.holoTableTop, b.holoTableTop);
    lerpCol(this._mats.holoWire.color, a.holoWire, b.holoWire);
    lerpCol(this._mats.holoCore.color, a.holoCore, b.holoCore);

    lerpCol(this._mats.podShell.color, a.podShell, b.podShell);
    lerpCol(this._mats.podCradle.color, a.podCradle, b.podCradle);
    lerpCol(this._mats.podStrip.color, a.podStrip, b.podStrip);
    lerpCol(this._mats.terrazzo.color, a.terrazzo, b.terrazzo);
    lerpCol(this._mats.rugIvory.color, a.rugIvory, b.rugIvory);
    lerpCol(this._mats.sofaBoucle.color, a.sofaBoucle, b.sofaBoucle);
    lerpCol(this._mats.sofaCushionA.color, a.sofaCushionA, b.sofaCushionA);
    lerpCol(this._mats.sofaCushionB.color, a.sofaCushionB, b.sofaCushionB);
    lerpCol(this._mats.oakShelf.color, a.oakShelf, b.oakShelf);
    lerpCol(this._mats.espressoCounter.color, a.espressoCounter, b.espressoCounter);
    lerpCol(this._mats.lampGlow.color, a.lampGlow, b.lampGlow);

    lerpCol(this._mats.gardenGravel.color, a.gardenGravel, b.gardenGravel);
    lerpCol(this._mats.gardenStone.color, a.gardenStone, b.gardenStone);
    lerpCol(this._mats.gardenMoss.color, a.gardenMoss, b.gardenMoss);
    lerpCol(this._mats.gardenWater.color, a.gardenWater, b.gardenWater);
    lerpCol(this._mats.mapleFoliage.color, a.mapleFoliage, b.mapleFoliage);
    lerpCol(this._mats.mapleAccent.color, a.mapleAccent, b.mapleAccent);

    lerpCol(this._keyLight.color, a.keyColor, b.keyColor);
    this._keyLight.intensity = THREE.MathUtils.lerp(a.keyInt, b.keyInt, u);

    lerpCol(this._hemiLight.color, a.hemiSky, b.hemiSky);
    lerpCol(this._hemiLight.groundColor, a.hemiGround, b.hemiGround);
    this._hemiLight.intensity = THREE.MathUtils.lerp(a.hemiInt, b.hemiInt, u);

    lerpCol(this._fillLight.color, a.fillColor, b.fillColor);
    this._fillLight.intensity = THREE.MathUtils.lerp(a.fillInt, b.fillInt, u);

    this.renderer.toneMappingExposure = THREE.MathUtils.lerp(a.exposure, b.exposure, u);
    if ('environmentIntensity' in this.scene) {
      this.scene.environmentIntensity = THREE.MathUtils.lerp(a.envInt, b.envInt, u);
    }

    this._mullionMat.opacity = THREE.MathUtils.lerp(a.mullionOpacity, b.mullionOpacity, u);
    this._plinthShadowMat.opacity = THREE.MathUtils.lerp(a.shadowOpacity, b.shadowOpacity, u);

    if (this._mats.deskStatusWash) {
      const washOp = (theme) => (theme === STUDIO_THEMES.night ? 0.22 : (theme === STUDIO_THEMES.sunset ? 0.18 : 0.14));
      this._mats.deskStatusWash.opacity = THREE.MathUtils.lerp(washOp(a), washOp(b), u);
    }

    lerpCol(this._mats.campusStone.color, a.campusStone, b.campusStone);
    lerpCol(this._mats.campusPath.color, a.campusPath, b.campusPath);
    lerpCol(this._mats.campusPool.color, a.campusPool, b.campusPool);
    lerpCol(this._mats.campusFoliage.color, a.campusFoliage, b.campusFoliage);
  }

  // --------------------------------------------------------------------------
  // Pointer Events, Instanced Raycasting & Resize
  // --------------------------------------------------------------------------

  _bindEvents() {
    this._resizeObserver = new ResizeObserver(() => this.resize());
    if (this.canvas.parentElement) {
      this._resizeObserver.observe(this.canvas.parentElement);
    }

    this._onWindowScroll = () => {
      this._canvasRect = this.canvas.getBoundingClientRect();
    };
    window.addEventListener('scroll', this._onWindowScroll, { passive: true });

    this._onContextMenu = (e) => e.preventDefault();
    this.canvas.addEventListener('contextmenu', this._onContextMenu);

    this._onMouseDown = (e) => {
      this._canvasRect = this.canvas.getBoundingClientRect();
      this.dragState.active = true;
      this.dragState.moved = false;
      this.dragState.mode = (e.button === 2 || e.shiftKey) ? 'pan' : 'orbit';
      this.dragState.x = e.clientX;
      this.dragState.y = e.clientY;
      this.canvas.style.cursor = 'grabbing';
    };
    this.canvas.addEventListener('mousedown', this._onMouseDown);

    this._onMouseLeave = () => {
      if (this.hoveredId) {
        const prev = this.robots.get(this.hoveredId);
        if (prev?.labelEl) prev.labelEl.classList.remove('hovered');
        this.hoveredId = null;
      }
      this.canvas.style.cursor = 'grab';
    };
    this.canvas.addEventListener('mouseleave', this._onMouseLeave);

    this._onWindowMouseMove = (e) => {
      const rect = this._canvasRect || (this._canvasRect = this.canvas.getBoundingClientRect());
      if (!rect || !rect.width || !rect.height) return;
      this.pointerNDC.x = ((e.clientX - rect.left) / rect.width) * 2 - 1;
      this.pointerNDC.y = -((e.clientY - rect.top) / rect.height) * 2 + 1;

      if (!this.dragState.active) {
        if (e.target === this.canvas) {
          const now = performance.now();
          if (now - this._lastHoverAt >= 40) {
            this._lastHoverAt = now;
            this._updateHover();
          }
        }
        return;
      }

      const dx = e.clientX - this.dragState.x;
      const dy = e.clientY - this.dragState.y;
      if (Math.hypot(dx, dy) > 2.5) this.dragState.moved = true;
      this.dragState.x = e.clientX;
      this.dragState.y = e.clientY;

      if (this.dragState.moved) {
        this._cancelAutoModes();
      }

      if (this.dragState.mode === 'orbit') {
        this.cam.targetTheta -= dx * 0.0062;
        this.cam.targetPhi = THREE.MathUtils.clamp(this.cam.targetPhi - dy * 0.0052, 0.14 * Math.PI, 0.43 * Math.PI);
      } else {
        const worldPerPx = this.cam.frustum / Math.max(1, this._viewH);
        const theta = this.cam.theta;
        this._panRight.set(Math.cos(theta), 0, -Math.sin(theta));
        this._panForward.set(-Math.sin(theta), 0, -Math.cos(theta));
        const pitchComp = 1 / Math.max(0.35, Math.cos(this.cam.phi));
        this.cam.targetLookAt.addScaledVector(this._panRight, -dx * worldPerPx);
        this.cam.targetLookAt.addScaledVector(this._panForward, dy * worldPerPx * pitchComp);

        this.cam.targetLookAt.x = THREE.MathUtils.clamp(this.cam.targetLookAt.x, this._plinthXMin - 4.0, this._plinthXMax + 4.0);
        this.cam.targetLookAt.z = THREE.MathUtils.clamp(this.cam.targetLookAt.z, this._plinthZMin - 5.5, this._plinthZMax + 4.0);
      }
    };
    window.addEventListener('mousemove', this._onWindowMouseMove);

    this._onWindowMouseUp = () => {
      if (!this.dragState.active) return;
      const wasClick = !this.dragState.moved;
      this.dragState.active = false;
      this.canvas.style.cursor = this.hoveredId ? 'pointer' : 'grab';

      if (wasClick) {
        const hitId = this._raycastAgent();
        this.onSelectAgent(hitId);
      }
    };
    window.addEventListener('mouseup', this._onWindowMouseUp);

    this._onWheel = (e) => {
      e.preventDefault();
      const factor = e.deltaY > 0 ? 1.10 : 0.905;
      this.zoomBy(factor);
      this.activePreset = null;
      this.directorTour = false;
    };
    this.canvas.addEventListener('wheel', this._onWheel, { passive: false });

    this._touchState = { count: 0, x: 0, y: 0, dist: 0, moved: false };
    this._onTouchStart = (e) => {
      this._canvasRect = this.canvas.getBoundingClientRect();
      this._touchState.count = e.touches.length;
      this._touchState.moved = false;
      if (e.touches.length === 1) {
        this._touchState.x = e.touches[0].clientX;
        this._touchState.y = e.touches[0].clientY;
      } else if (e.touches.length === 2) {
        this._touchState.dist = Math.hypot(
          e.touches[0].clientX - e.touches[1].clientX,
          e.touches[0].clientY - e.touches[1].clientY,
        );
      }
    };
    this._onTouchMove = (e) => {
      if (e.touches.length === 1 && this._touchState.count === 1) {
        e.preventDefault();
        const dx = e.touches[0].clientX - this._touchState.x;
        const dy = e.touches[0].clientY - this._touchState.y;
        if (Math.hypot(dx, dy) > 3) this._touchState.moved = true;
        this._touchState.x = e.touches[0].clientX;
        this._touchState.y = e.touches[0].clientY;
        this._cancelAutoModes();
        this.cam.targetTheta -= dx * 0.007;
        this.cam.targetPhi = THREE.MathUtils.clamp(this.cam.targetPhi - dy * 0.0055, 0.14 * Math.PI, 0.43 * Math.PI);
      } else if (e.touches.length === 2) {
        e.preventDefault();
        const dist = Math.hypot(
          e.touches[0].clientX - e.touches[1].clientX,
          e.touches[0].clientY - e.touches[1].clientY,
        );
        if (this._touchState.dist > 0) {
          this.zoomBy(this._touchState.dist / Math.max(10, dist));
        }
        this._touchState.dist = dist;
      }
    };
    this._onTouchEnd = (e) => {
      if (this._touchState.count === 1 && !this._touchState.moved && e.changedTouches.length === 1) {
        const rect = this._canvasRect || this.canvas.getBoundingClientRect();
        const t0 = e.changedTouches[0];
        this.pointerNDC.x = ((t0.clientX - rect.left) / rect.width) * 2 - 1;
        this.pointerNDC.y = -((t0.clientY - rect.top) / rect.height) * 2 + 1;
        this.onSelectAgent(this._raycastAgent());
      }
      this._touchState.count = e.touches.length;
    };
    this.canvas.addEventListener('touchstart', this._onTouchStart, { passive: true });
    this.canvas.addEventListener('touchmove', this._onTouchMove, { passive: false });
    this.canvas.addEventListener('touchend', this._onTouchEnd, { passive: true });

    this.canvas.style.cursor = 'grab';
  }

  _cancelAutoModes() {
    const hadMode = this.autoOrbit || this.directorTour || this.followMode || this.povMode;
    this.autoOrbit = false;
    this.directorTour = false;
    this.followMode = false;
    this.povMode = false;
    this.activePreset = null;
    this.onCameraManual();
    if (hadMode) this.onCameraModeChange();
  }

  _raycastAgent() {
    this.raycaster.setFromCamera(this.pointerNDC, this.camera);
    const targets = [];
    if (this.subBotBodyMesh.count > 0) targets.push(this.subBotBodyMesh);
    if (this.subPipBodyMesh.count > 0) targets.push(this.subPipBodyMesh);
    if (this.subPipLedMesh.count > 0) targets.push(this.subPipLedMesh);
    if (this.robotHeadShellMesh.count > 0) targets.push(this.robotHeadShellMesh);
    if (this.robotTorsoShellMesh.count > 0) targets.push(this.robotTorsoShellMesh);
    if (this.robotSeatedLegsShellMesh.count > 0) targets.push(this.robotSeatedLegsShellMesh);
    if (this.robotLegShellMesh.count > 0) targets.push(this.robotLegShellMesh);
    if (targets.length === 0) return null;

    const hits = this.raycaster.intersectObjects(targets, false);
    if (!hits || hits.length === 0) return null;

    const hit = hits[0];
    if (hit.instanceId == null) return null;
    if (hit.object === this.subBotBodyMesh) {
      return this._subBotInstanceIds[hit.instanceId] || null;
    }
    if (hit.object === this.subPipBodyMesh || hit.object === this.subPipLedMesh) {
      return this._subPipInstanceIds[hit.instanceId] || null;
    }
    if (hit.object === this.robotSeatedLegsShellMesh) {
      return this._seatedLeadInstanceIds[hit.instanceId] || null;
    }
    if (hit.object === this.robotLegShellMesh) {
      return this._standingLegLeadIds[hit.instanceId] || null;
    }
    return this._leadInstanceIds[hit.instanceId] || null;
  }

  _updateHover() {
    const nextId = this._raycastAgent();
    if (nextId === this.hoveredId) return;

    if (this.hoveredId) {
      const prev = this.robots.get(this.hoveredId);
      if (prev?.labelEl) prev.labelEl.classList.remove('hovered');
    }
    this.hoveredId = nextId;
    if (nextId) {
      const cur = this.robots.get(nextId);
      if (cur) {
        this._ensureLabelDOM(cur);
        if (cur.labelEl) cur.labelEl.classList.add('hovered');
      }
      this.canvas.style.cursor = 'pointer';
    } else {
      this.canvas.style.cursor = 'grab';
    }
  }

  resize() {
    if (this._disposed || !this.canvas) return;
    const parent = this.canvas.parentElement;
    const w = Math.max(1, parent ? parent.clientWidth : window.innerWidth);
    const h = Math.max(1, parent ? parent.clientHeight : window.innerHeight);
    this._viewW = w;
    this._viewH = h;
    this._canvasRect = this.canvas.getBoundingClientRect();
    this.renderer.setSize(w, h, false);
    this._applyCameraTransform();
  }

  // --------------------------------------------------------------------------
  // Progressive Whisper Labels & Subtle Rising Event Chips
  // --------------------------------------------------------------------------

  _updateLabelContent(ent) {
    if (!ent.labelEl) return;
    const agent = ent.agent;
    const sm = STATE_META[agent.state] || STATE_META.idle;
    const isSub = ent.isSubagent;
    const shortName = isSub
      ? (agent.role || (agent.name || 'Bot').split('·')[0].trim())
      : (agent.name || ent.theme.name).split('·')[0].trim();
    const isCompact = this.labelMode === 'auto' || agent.state === 'idle';
    const key = `${agent.state}|${shortName}|${isCompact ? 1 : 0}|${isSub ? 1 : 0}`;
    if (ent._labelKey === key) return;
    ent._labelKey = key;

    ent.labelEl.dataset.state = agent.state || 'idle';
    ent.labelEl.classList.toggle('compact-pill', isCompact);
    ent.labelEl.classList.toggle('is-subagent', isSub);
    ent.labelEl.innerHTML = `<span class="rp-dot"></span><span class="rp-name">${escapeHtml(truncate(shortName, 16))}</span><span class="rp-state">${sm.short}</span>`;

    const action = agent.current_tool || (agent.current_file ? agent.current_file.split('/').pop() : sm.zone);
    const ariaKey = `${shortName}|${sm.label}|${action}`;
    if (ent._ariaKey !== ariaKey) {
      ent._ariaKey = ariaKey;
      ent.labelEl.setAttribute('aria-label', `${shortName} — ${sm.label}, ${action}`);
    }
  }

  _hideLabelAndTether(id, ent) {
    if (ent.labelEl) ent.labelEl.style.display = 'none';
    const tn = this.tetherNodes.get(id);
    if (tn) {
      tn.line.style.display = 'none';
      tn.dot.style.display = 'none';
    }
  }

  _updateLabelsAndChips(dt) {
    const w = this._viewW;
    const h = this._viewH;

    // Project 6 architectural Room Status Annotations (understated, beneath robot pills, hidden in POV)
    for (let i = 0; i < this._roomTags.length; i++) {
      const tag = this._roomTags[i];
      if (this.povMode) {
        tag.el.style.display = 'none';
        continue;
      }
      this._proj.copy(tag.worldPos).project(this.camera);
      if (this._proj.z < -1.2 || this._proj.z > 1.2) {
        tag.el.style.display = 'none';
        continue;
      }
      const rx = (this._proj.x * 0.5 + 0.5) * w;
      const ry = (-this._proj.y * 0.5 + 0.5) * h;
      if (rx < 40 || rx > w - 40 || ry < 24 || ry > h - 20) {
        tag.el.style.display = 'none';
        continue;
      }
      tag.el.style.display = 'inline-flex';
      tag.el.style.transform = `translate3d(${rx.toFixed(1)}px, ${ry.toFixed(1)}px, 0) translate(-50%, -50%)`;
    }

    const candidates = [];
    for (const ent of this.robots.values()) {
      const id = ent.id;
      const st = ent.agent.state || 'idle';
      const isSelected = id === this.selectedId;
      const isHovered = id === this.hoveredId;
      const isAlert = st === 'error' || st === 'waiting';

      const eligible = this.labelMode === 'all' ? true : (isSelected || isHovered || isAlert);
      if (!eligible) {
        this._hideLabelAndTether(id, ent);
        continue;
      }

      this._proj.copy(ent.headWorldPos);
      this._proj.y += ent.isSubagent ? (ent.renderMode === 'pip' ? 0.14 : 0.20) : 0.28;
      this._proj.project(this.camera);

      if (this._proj.z < -1.2 || this._proj.z > 1.2) {
        this._hideLabelAndTether(id, ent);
        continue;
      }

      const sx = (this._proj.x * 0.5 + 0.5) * w;
      const sy = (-this._proj.y * 0.5 + 0.5) * h;
      if (sx < 24 || sx > w - 24 || sy < 28 || sy > h - 24) {
        this._hideLabelAndTether(id, ent);
        continue;
      }

      let prio = 0;
      if (isSelected) prio = 1000;
      else if (isHovered) prio = 900;
      else if (st === 'error') prio = 800;
      else if (st === 'waiting') prio = 700;
      else if (!ent.isSubagent && isActiveState(st)) prio = 500;
      else if (isActiveState(st)) prio = 300;
      else prio = 100;

      candidates.push({ ent, id, sx, sy, prio, isSelected, isHovered });
    }

    candidates.sort((a, b) => b.prio - a.prio);
    const maxVisible = this.labelMode === 'all' ? 14 : 12;
    const placed = [];

    for (let i = 0; i < candidates.length; i++) {
      const c = candidates[i];
      if (placed.length >= maxVisible) {
        this._hideLabelAndTether(c.id, c.ent);
        continue;
      }

      let px = c.sx;
      let py = c.sy - 26;

      for (let pass = 0; pass < 3; pass++) {
        for (const other of placed) {
          if (Math.abs(px - other.px) < 118 && Math.abs(py - other.py) < 28) {
            py = other.py - 30;
          }
        }
      }
      py = Math.max(26, Math.min(h - 36, py));
      px = Math.max(64, Math.min(w - 64, px));

      this._ensureLabelDOM(c.ent);
      this._updateLabelContent(c.ent);
      const el = c.ent.labelEl;
      if (el) {
        el.style.display = 'inline-flex';
        el.style.transform = `translate3d(${px.toFixed(1)}px, ${py.toFixed(1)}px, 0) translate(-50%, -50%)`;
        el.classList.toggle('selected', c.isSelected);
        el.classList.toggle('hovered', c.isHovered);
      }

      this._ensureTetherDOM(c.id);
      const tn = this.tetherNodes.get(c.id);
      if (tn) {
        const activeTether = c.isSelected || c.isHovered;
        tn.line.style.display = '';
        tn.dot.style.display = '';
        tn.line.setAttribute('x1', c.sx.toFixed(1));
        tn.line.setAttribute('y1', c.sy.toFixed(1));
        tn.line.setAttribute('x2', px.toFixed(1));
        tn.line.setAttribute('y2', (py + 12).toFixed(1));
        tn.line.classList.toggle('active', activeTether);
        tn.dot.setAttribute('cx', c.sx.toFixed(1));
        tn.dot.setAttribute('cy', c.sy.toFixed(1));
        tn.dot.classList.toggle('active', activeTether);
      }

      placed.push({ px, py });
    }

    for (const chip of this._eventChips) {
      if (!chip.active) continue;
      chip.age += dt;
      if (chip.age >= chip.life || this.povMode) {
        chip.active = false;
        chip.entity = null;
        chip.entityId = null;
        chip.el.style.opacity = '0';
        chip.el.style.display = 'none';
        continue;
      }
      const u = chip.age / chip.life;
      if (chip.entity && (!chip.entityId || this.robots.has(chip.entityId))) {
        chip.worldPos.copy(chip.entity.headWorldPos);
        chip.worldPos.y += chip.yOffset;
      }
      // Gentle ease-out upward float above the robot's head
      const drift = (1 - Math.pow(1 - u, 2)) * 0.48;
      this._proj.copy(chip.worldPos);
      this._proj.y += drift;
      this._proj.project(this.camera);

      if (this._proj.z < -1.2 || this._proj.z > 1.2) {
        chip.el.style.opacity = '0';
        continue;
      }
      const sx = (this._proj.x * 0.5 + 0.5) * w;
      const sy = (-this._proj.y * 0.5 + 0.5) * h;
      if (sx < 24 || sx > w - 24 || sy < 20 || sy > h - 20) {
        chip.el.style.opacity = '0';
        continue;
      }

      const fadeIn = u < 0.16 ? (1 - Math.pow(1 - u / 0.16, 2)) : 1;
      const fadeOut = u > 0.72 ? (1 - Math.pow((u - 0.72) / 0.28, 2)) : 1;
      const alpha = fadeIn * fadeOut;
      const scale = u < 0.16 ? (0.92 + 0.08 * fadeIn) : 1.0;
      chip.el.style.display = 'inline-flex';
      chip.el.style.opacity = (alpha * 0.94).toFixed(3);
      chip.el.style.transform = `translate3d(${sx.toFixed(1)}px, ${sy.toFixed(1)}px, 0) translate(-50%, -50%) scale(${scale.toFixed(3)})`;
    }
  }

  // --------------------------------------------------------------------------
  // Render Loop (60 FPS, Zero GC)
  // --------------------------------------------------------------------------

  _updateCameraModes(dt) {
    if (this.autoOrbit) {
      this.cam.targetTheta += dt * 0.18;
    } else if (this.directorTour) {
      this._tourTimer += dt;
      if (this._tourTimer >= 5.5) {
        this._tourTimer = 0;
        const activeEntities = [];
        for (const ent of this.robots.values()) {
          if (!ent.isSubagent && isActiveState(ent.agent.state)) activeEntities.push(ent);
        }
        if (activeEntities.length > 0 && this._tourIndex % 3 !== 0) {
          const target = activeEntities[this._tourIndex % activeEntities.length];
          this.cam.targetLookAt.set(target.worldPos.x, PLINTH_H + 0.8, target.worldPos.z);
          this.cam.targetFrustum = 6.6;
          this.cam.targetTheta = 0.22 * Math.PI + ((this._tourIndex % 4) * 0.045);
          this.cam.targetPhi = 0.305 * Math.PI;
        } else {
          this.cam.targetLookAt.copy(this._computeOverviewLookAt());
          this.cam.targetFrustum = this._computeOverviewFrustum();
          this.cam.targetTheta = 0.25 * Math.PI;
          this.cam.targetPhi = 0.305 * Math.PI;
        }
        this._tourIndex++;
      }
      this.cam.targetTheta += dt * 0.045;
    } else if ((this.followMode || this.povMode) && this.selectedId) {
      const ent = this.robots.get(this.selectedId);
      if (ent) {
        const trackY = ent.isSubagent
          ? (PLINTH_H + (ent.renderMode === 'pip' ? 0.18 : 0.44))
          : (PLINTH_H + 0.90);
        this.cam.targetLookAt.set(
          ent.worldPos.x,
          trackY,
          ent.worldPos.z,
        );
        if (this.povMode && (!ent.isSubagent || ent.renderMode === 'bot')) {
          // Gently track facing angle in POV mode as the Lead or Companion Bot moves between rooms!
          const desiredTheta = ent.yaw + Math.PI + 0.35;
          this.cam.targetTheta += shortestAngleDelta(this.cam.targetTheta, desiredTheta) * Math.min(1, dt * 2.4);
        }
      }
    }

    const omega = 8.2;
    dampScalar(this.cam, 'theta', 'velTheta', this.cam.targetTheta, omega, dt);
    dampScalar(this.cam, 'phi', 'velPhi', this.cam.targetPhi, omega, dt);
    dampScalar(this.cam, 'frustum', 'velFrustum', this.cam.targetFrustum, omega, dt);
    dampVec3(this.cam.lookAt, this.cam.targetLookAt, this.cam.velLookAt, omega, dt);

    this._applyCameraTransform();
  }

  _animate() {
    if (this._disposed) return;
    this._rafId = requestAnimationFrame(() => this._animate());

    const dt = Math.min(0.05, this.clock.getDelta() || 0.016);
    this.elapsed += dt;

    if (this._themeBlend < 1.0) {
      this._themeBlend = Math.min(1.0, this._themeBlend + dt * 2.4);
      const ease = 1 - Math.pow(1 - this._themeBlend, 3);
      this._applyThemeMix(STUDIO_THEMES[this._themeFrom], STUDIO_THEMES[this._themeTo], ease);
    }

    this._updateRoomAnimations(this.elapsed);
    this._updateCameraModes(dt);
    this._updateInstancedAgents(this.elapsed, dt);
    this._updateParabolicArcs(this.elapsed);
    this._updateLabelsAndChips(dt);
    this._updateMiniMap(this.elapsed, dt);

    this.renderer.render(this.scene, this.camera);
  }

  // --------------------------------------------------------------------------
  // Clean Disposal
  // --------------------------------------------------------------------------

  dispose() {
    if (this._disposed) return;
    this._disposed = true;
    if (this._rafId) cancelAnimationFrame(this._rafId);

    this._resizeObserver?.disconnect();
    window.removeEventListener('scroll', this._onWindowScroll);
    window.removeEventListener('mousemove', this._onWindowMouseMove);
    window.removeEventListener('mouseup', this._onWindowMouseUp);
    this.canvas?.removeEventListener('contextmenu', this._onContextMenu);
    this.canvas?.removeEventListener('mousedown', this._onMouseDown);
    this.canvas?.removeEventListener('mouseleave', this._onMouseLeave);
    this.canvas?.removeEventListener('wheel', this._onWheel);
    this.canvas?.removeEventListener('touchstart', this._onTouchStart);
    this.canvas?.removeEventListener('touchmove', this._onTouchMove);
    this.canvas?.removeEventListener('touchend', this._onTouchEnd);

    for (const [id, ent] of this.robots.entries()) {
      this._removeEntityDOM(id, ent);
    }
    this.robots.clear();

    for (const chip of this._eventChips) {
      chip.el?.remove();
    }
    this._eventChips = [];

    for (const tag of this._roomTags || []) {
      tag.el?.remove();
    }
    this._roomTags = [];

    if (this._miniMapCanvas) {
      this._miniMapCanvas.removeEventListener('mousedown', this._onMiniMapMouseDown);
      this._miniMapCanvas.removeEventListener('touchstart', this._onMiniMapTouchStart);
      this._miniMapCanvas.removeEventListener('touchmove', this._onMiniMapTouchMove);
      this._miniMapCanvas.removeEventListener('touchend', this._onMiniMapTouchEnd);
      this._miniMapCanvas.remove();
      this._miniMapCanvas = null;
      this._miniMapCtx = null;
    }
    window.removeEventListener('mousemove', this._onMiniMapMouseMove);
    window.removeEventListener('mouseup', this._onMiniMapMouseUp);
    this._miniMapDrag = false;
    this._miniMapTransform = null;

    this._disposeGroupGeometries(this._archGroup);
    this._disposeGroupGeometries(this._campusGroup);
    this._backdropFloor.geometry.dispose();
    this._mullionPlane.geometry.dispose();
    this._plinthShadowPlane.geometry.dispose();
    this._arcLines.geometry.dispose();
    this._arcGlowLines.geometry.dispose();
    this._confLines.geometry.dispose();

    for (const m of this._instancedMeshes || []) {
      this.scene?.remove(m);
      m?.dispose?.();
    }
    this._instancedMeshes = [];

    for (const g of Object.values(this._geos || {})) g?.dispose?.();
    for (const m of Object.values(this._mats || {})) m?.dispose?.();
    this._backdropMat?.dispose();
    this._mullionMat?.dispose();
    this._plinthShadowMat?.dispose();
    this._arcMat?.dispose();
    this._arcGlowMat?.dispose();
    this._confMat?.dispose();

    for (const tex of Object.values(this._textures || {})) tex?.dispose?.();
    this._envRT?.dispose?.();
    this.renderer?.dispose?.();
  }
}
