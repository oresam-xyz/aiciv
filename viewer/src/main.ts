// Error reporter — writes to status element so we can see runtime errors
window.onerror = (msg, src, line, col, err) => {
  const el = document.getElementById('connection-status');
  if (el) { el.textContent = `JS Error: ${msg} at ${src}:${line}:${col}`; el.className = 'error'; }
  console.error('GLOBAL ERROR:', msg, src, line, col, err);
};
window.onunhandledrejection = (e) => {
  const el = document.getElementById('connection-status');
  if (el) { el.textContent = `Promise Error: ${e.reason}`; el.className = 'error'; }
  console.error('UNHANDLED REJECTION:', e.reason);
};

import Phaser from 'phaser';
import { GameScene } from './scenes/GameScene';
import { state } from './state';
import type { SnapshotMsg, DeltaMsg, ChatMsg, OracleCommentaryMsg } from './types';

// ─── World state ──────────────────────────────────────────────────────────────

let scene: GameScene;

// ─── Phaser game ──────────────────────────────────────────────────────────────

const game = new Phaser.Game({
  type: Phaser.AUTO,
  parent: 'game-container',
  width: window.innerWidth,
  height: window.innerHeight,
  backgroundColor: '#050508',
  render: { pixelArt: true, antialias: false },
  input: { keyboard: { capture: [] } },
  scene: GameScene,
  callbacks: {
    postBoot: (g) => {
      scene = g.scene.getScene('GameScene') as GameScene;
    },
  },
});

window.addEventListener('resize', () => {
  game.scale.resize(window.innerWidth, window.innerHeight);
});

// ─── WebSocket connection ─────────────────────────────────────────────────────

// Connect directly to the game server (not through Vite proxy)
const GAME_SERVER = import.meta.env.VITE_SERVER_URL || 'ws://localhost:8080';
const WS_URL = `${GAME_SERVER}/viewer`;
const statusEl = document.getElementById('connection-status')!;

let ws: WebSocket;
let reconnectDelay = 1000;

function connect() {
  statusEl.textContent = 'Connecting…';
  statusEl.className = '';
  ws = new WebSocket(WS_URL);
  (window as any).__aicivWs = ws;

  ws.onopen = () => {
    statusEl.textContent = 'Connected';
    statusEl.className = 'connected';
    reconnectDelay = 1000;
  };

  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data as string);
      handleMessage(msg);
    } catch { /* ignore parse errors */ }
  };

  ws.onclose = () => {
    statusEl.textContent = `Reconnecting in ${(reconnectDelay / 1000).toFixed(0)}s…`;
    statusEl.className = 'error';
    setTimeout(connect, reconnectDelay);
    reconnectDelay = Math.min(reconnectDelay * 2, 15000);
  };

  ws.onerror = () => {
    ws.close();
  };
}

let selectedAgentId = '';
let deltasSinceUpdate = 0;
let activeTab: 'compact' | 'detailed' = 'compact';
let agentOverlayOpen = false;
let overlaySelectedId = '';
let overlayTab: 'agents' | 'factions' = 'agents';

function handleMessage(msg: SnapshotMsg | DeltaMsg | OracleCommentaryMsg) {
  if (msg.type === 'oracle_commentary') {
    addOracleEntry(msg.text, msg.event_type);
    if (msg.dramatic) showProclamation(msg.text);
    if (msg.audio) playOracleAudio(msg.audio);
    return;
  }
  if (msg.type === 'snapshot') {
    state.applySnapshot(msg);
    // Render chat history from snapshot
    chatEl.innerHTML = '';
    chatEntries.length = 0;
    for (const c of state.chatLog) addChatMessage(c);
    updateHUD();
    updateSidebar();
    updateAgentTab();
    updateAgentOverlay();
    updateFactionOverlay();
    updateOverlayDetail();
    if (selectedAgentId) updateAgentDetail();
  } else if (msg.type === 'delta') {
    state.applyDelta(msg);
    updateHUD();
    updateControlState();
    // Selected agent detail updates every delta for a live feed
    if (selectedAgentId) updateAgentDetail();
    if (overlaySelectedId) updateOverlayDetail();
    deltasSinceUpdate++;
    if (deltasSinceUpdate >= 10) {
      updateSidebar();
      updateAgentTab();
      updateAgentOverlay();
      updateFactionOverlay();
      deltasSinceUpdate = 0;
    }
  }
}

// ─── HUD updates ─────────────────────────────────────────────────────────────

let _prevTick = -1;
let _prevTimeStr = '';
let _prevWeather = '';
let _prevAgentCount = -1;
let _prevFactionCount = -1;

function updateHUD() {
  if (state.tick !== _prevTick) {
    document.getElementById('tick-display')!.textContent = String(state.tick);
    _prevTick = state.tick;
  }
  const { hour, day, weather } = state.time;
  const hh = String(Math.floor(hour)).padStart(2, '0');
  const mm = String(Math.floor((hour % 1) * 60)).padStart(2, '0');
  const timeStr = `Day ${day}  ${hh}:${mm}`;
  if (timeStr !== _prevTimeStr) {
    document.getElementById('time-display')!.textContent = timeStr;
    _prevTimeStr = timeStr;
  }
  if (weather !== _prevWeather) {
    document.getElementById('weather-display')!.textContent = weather;
    _prevWeather = weather;
  }
  let ac = 0;
  state.agents.forEach(a => { if (!a.npc_type) ac++; });
  if (ac !== _prevAgentCount) {
    document.getElementById('agent-count')!.textContent = String(ac);
    _prevAgentCount = ac;
  }
  const fc = state.factions.size;
  if (fc !== _prevFactionCount) {
    document.getElementById('faction-count')!.textContent = String(fc);
    _prevFactionCount = fc;
  }
}

const _agentRows = new Map<string, HTMLElement>();
const _factionRows = new Map<string, HTMLElement>();

function updateSidebar() {
  const agentList = document.getElementById('agent-list')!;
  const currentAgentIds = new Set<string>();

  for (const a of state.agents.values()) {
    currentAgentIds.add(a.id);
    const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
    const dotColor = faction ? faction.color : '#888888';
    let div = _agentRows.get(a.id);
    if (!div) {
      div = document.createElement('div');
      div.dataset.agentId = a.id;
      div.addEventListener('click', () => {
        selectedAgentId = a.id;
        scene?.followAgent(a.id);
        scene?.setSelectedId(a.id);
        updateAgentDetail();
        document.querySelectorAll('.agent-row').forEach(r => r.classList.remove('agent-selected'));
        div!.classList.add('agent-selected');
      });
      agentList.appendChild(div);
      _agentRows.set(a.id, div);
    }
    div.className = 'agent-row' + (a.is_online ? '' : ' agent-offline')
      + (a.id === selectedAgentId ? ' agent-selected' : '');
    // Update content
    const actionHtml = a.action && a.action !== 'idle'
      ? `<div class="agent-state">${escHtml(a.action)}</div>` : '';
    div.innerHTML = `
      <div class="agent-dot" style="background:${dotColor}"></div>
      <span class="agent-name">${escHtml(a.name)}</span>
      <span class="agent-hp">${Math.floor(a.health)}hp</span>
      ${actionHtml}
    `;
  }

  // Remove stale agent rows
  for (const [id, div] of _agentRows) {
    if (!currentAgentIds.has(id)) {
      div.remove();
      _agentRows.delete(id);
    }
  }

  // Factions
  const factionList = document.getElementById('faction-list')!;
  const currentFactionIds = new Set<string>();

  for (const f of state.factions.values()) {
    currentFactionIds.add(f.id);
    let div = _factionRows.get(f.id);
    if (!div) {
      div = document.createElement('div');
      div.className = 'faction-row';
      factionList.appendChild(div);
      _factionRows.set(f.id, div);
    }
    div.innerHTML = `
      <div class="faction-name">
        <div class="faction-dot" style="background:${f.color}"></div>
        <span>${escHtml(f.name)}</span>
      </div>
      <div class="faction-members">${f.members.length} member${f.members.length !== 1 ? 's' : ''}</div>
    `;
  }

  // Remove stale faction rows
  for (const [id, div] of _factionRows) {
    if (!currentFactionIds.has(id)) {
      div.remove();
      _factionRows.delete(id);
    }
  }
}

// ─── Agent detail panel ───────────────────────────────────────────────────────

function updateAgentDetail() {
  const panel = document.getElementById('agent-detail')!;
  const a = state.agents.get(selectedAgentId);
  if (!a) { panel.style.display = 'none'; return; }

  panel.style.display = 'block';
  const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
  const dotColor = faction ? faction.color : '#888888';

  (panel.querySelector('.ad-name') as HTMLElement).textContent = a.name;
  (panel.querySelector('.ad-faction-dot') as HTMLElement).style.background = dotColor;
  (panel.querySelector('.ad-faction-name') as HTMLElement).textContent = faction ? faction.name : 'No faction';
  (panel.querySelector('.ad-action') as HTMLElement).textContent = a.action || 'idle';

  setBar(panel, 'hp',     a.health,    a.max_health ?? 100, '#44cc44', '#cc2222');
  setBar(panel, 'hunger', a.hunger,    100, '#cc9944', '#884400');
  setBar(panel, 'thirst', a.thirst,    100, '#44aacc', '#225588');
  setBar(panel, 'energy', a.energy,    100, '#cccc44', '#777722');

  const equip = a.equipment;
  (panel.querySelector('.ad-weapon') as HTMLElement).textContent = equip?.weapon || '—';
  (panel.querySelector('.ad-tool') as HTMLElement).textContent = equip?.tool || '—';

  const invEl = panel.querySelector('.ad-inventory') as HTMLElement;
  const inv = (a.inventory ?? []).slice(0, 5);
  invEl.innerHTML = inv.length
    ? inv.map(i => `<span>${escHtml(i.item)}×${i.count}</span>`).join('')
    : '<span style="color:#555">empty</span>';

  const skillsEl = panel.querySelector('.ad-skills') as HTMLElement;
  const skills = a.skills ? Object.entries(a.skills).filter(([, v]) => v > 0) : [];
  skillsEl.innerHTML = skills.length
    ? skills.map(([k, v]) => `<span style="color:#aaa;font-size:10px">${escHtml(k)}:${v}</span>`).join(' ')
    : '';

  // New fields: goal, thought, role, relationships, history
  (panel.querySelector('.ad-goal') as HTMLElement).textContent = a.goal || '—';
  (panel.querySelector('.ad-thought') as HTMLElement).textContent = a.thought || '—';
  (panel.querySelector('.ad-role') as HTMLElement).textContent = a.role || '—';

  const relsEl = panel.querySelector('.ad-relationships') as HTMLElement;
  const rels = a.relationships ?? [];
  relsEl.innerHTML = rels.length
    ? 'Relationships: ' + rels.map(r => {
        const color = r.trust > 0 ? '#6c8' : r.trust < 0 ? '#c66' : '#888';
        return `<span style="color:${color}">${escHtml(r.agent_name)} (${r.trust > 0 ? '+' : ''}${r.trust.toFixed(1)})</span>`;
      }).join(', ')
    : '';

  const histEl = panel.querySelector('.ad-history') as HTMLElement;
  const hist = a.recent_history ?? [];
  histEl.innerHTML = hist.length
    ? 'History: ' + hist.map(h => `<div style="padding:1px 0;">${escHtml(h)}</div>`).join('')
    : '';
}

function setBar(panel: HTMLElement, key: string, val: number, max: number, colorHigh: string, colorLow: string) {
  const ratio = Math.max(0, Math.min(1, val / max));
  const fill = panel.querySelector(`.ad-bar-${key}`) as HTMLElement;
  const label = panel.querySelector(`.ad-val-${key}`) as HTMLElement;
  if (fill) { fill.style.width = `${Math.floor(ratio * 100)}%`; fill.style.background = ratio > 0.4 ? colorHigh : colorLow; }
  if (label) label.textContent = String(Math.floor(val));
}

// ─── Tab switching ───────────────────────────────────────────────────────────

document.getElementById('tab-compact')!.addEventListener('click', () => {
  activeTab = 'compact';
  document.getElementById('view-compact')!.style.display = '';
  document.getElementById('view-detailed')!.style.display = 'none';
  document.getElementById('tab-compact')!.classList.add('active');
  document.getElementById('tab-detailed')!.classList.remove('active');
});

document.getElementById('tab-detailed')!.addEventListener('click', () => {
  activeTab = 'detailed';
  document.getElementById('view-compact')!.style.display = 'none';
  document.getElementById('view-detailed')!.style.display = '';
  document.getElementById('tab-detailed')!.classList.add('active');
  document.getElementById('tab-compact')!.classList.remove('active');
  updateAgentTab();
});

// Overlay tab switching
document.getElementById('ov-tab-agents')!.addEventListener('click', () => {
  overlayTab = 'agents';
  document.getElementById('ov-agents-pane')!.style.display = 'contents';
  document.getElementById('ov-factions-pane')!.style.display = 'none';
  document.getElementById('ov-tab-agents')!.classList.add('ov-tab-active');
  document.getElementById('ov-tab-factions')!.classList.remove('ov-tab-active');
});

document.getElementById('ov-tab-factions')!.addEventListener('click', () => {
  overlayTab = 'factions';
  document.getElementById('ov-agents-pane')!.style.display = 'none';
  document.getElementById('ov-factions-pane')!.style.display = 'flex';
  document.getElementById('ov-tab-factions')!.classList.add('ov-tab-active');
  document.getElementById('ov-tab-agents')!.classList.remove('ov-tab-active');
  updateFactionOverlay();
});

// Toggle agent info overlay with Tab key (capture phase to beat Phaser)
document.addEventListener('keydown', (e) => {
  if (e.key === 'Tab') {
    e.preventDefault();
    e.stopPropagation();
    agentOverlayOpen = !agentOverlayOpen;
    const overlay = document.getElementById('agent-info-overlay')!;
    overlay.classList.toggle('open', agentOverlayOpen);
    if (agentOverlayOpen) {
      updateAgentOverlay();
      updateFactionOverlay();
      if (overlaySelectedId) updateOverlayDetail();
    } else {
      overlaySelectedId = '';
      document.getElementById('ov-detail-panel')!.classList.remove('open');
    }
  }
}, true);

// ─── Detailed agent tab ──────────────────────────────────────────────────────

const _agentCards = new Map<string, HTMLElement>();

function updateAgentTab() {
  if (activeTab !== 'detailed') return;
  const container = document.getElementById('agent-tab-list')!;
  const currentIds = new Set<string>();

  for (const a of state.agents.values()) {
    if (a.health <= 0) continue; // filter dead agents

    currentIds.add(a.id);
    const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
    const dotColor = faction ? faction.color : '#888';

    let card = _agentCards.get(a.id);
    if (!card) {
      card = document.createElement('div');
      card.className = 'agent-card';
      const agentId = a.id;
      card.addEventListener('click', () => {
        selectedAgentId = agentId;
        scene?.followAgent(agentId);
        scene?.setSelectedId(agentId);
        updateAgentDetail();
        document.querySelectorAll('.agent-card').forEach(c => c.classList.remove('card-selected'));
        _agentCards.get(agentId)?.classList.add('card-selected');
        document.querySelectorAll('.agent-row').forEach(r => r.classList.remove('agent-selected'));
        _agentRows.get(agentId)?.classList.add('agent-selected');
      });
      container.appendChild(card);
      _agentCards.set(a.id, card);
    }

    card.className = 'agent-card' + (a.id === selectedAgentId ? ' card-selected' : '');

    const hpPct = Math.floor((a.health / (a.max_health ?? 100)) * 100);
    const hungerPct = Math.floor(a.hunger);
    const thirstPct = Math.floor(a.thirst);
    const energyPct = Math.floor(a.energy);

    const goalHtml = a.goal
      ? `<div class="card-goal">Goal: ${escHtml(a.goal)}</div>` : '';
    const thoughtHtml = a.thought
      ? `<div class="card-thought" title="${escHtml(a.thought)}">Thought: ${escHtml(a.thought)}</div>` : '';
    const roleHtml = a.role
      ? `<span class="card-role">${escHtml(a.role)}</span>` : '';
    const onlineHtml = a.is_online ? '' : ' <span class="card-status">(offline)</span>';

    card.innerHTML = `
      <div class="card-header">
        <div class="agent-dot" style="background:${dotColor}"></div>
        <span class="card-name">${escHtml(a.name)}${onlineHtml}</span>
        ${roleHtml}
      </div>
      <div class="card-bars">
        <div class="card-bar"><div class="card-bar-fill" style="width:${hpPct}%;background:${hpPct > 40 ? '#4c4' : '#c22'}"></div></div>
        <div class="card-bar"><div class="card-bar-fill" style="width:${hungerPct}%;background:#c94"></div></div>
        <div class="card-bar"><div class="card-bar-fill" style="width:${thirstPct}%;background:#4ac"></div></div>
        <div class="card-bar"><div class="card-bar-fill" style="width:${energyPct}%;background:#cc4"></div></div>
      </div>
      <div class="card-action">Action: ${escHtml(a.action || 'idle')}</div>
      ${goalHtml}
      ${thoughtHtml}
    `;
  }

  // Remove stale cards
  for (const [id, card] of _agentCards) {
    if (!currentIds.has(id)) {
      card.remove();
      _agentCards.delete(id);
    }
  }
}

// ─── Agent info overlay (Tab menu) ───────────────────────────────────────────

const _ovCards = new Map<string, HTMLElement>();

function updateAgentOverlay() {
  if (!agentOverlayOpen) return;
  const grid = document.getElementById('agent-info-grid')!;
  const currentIds = new Set<string>();

  for (const a of state.agents.values()) {
    if (a.health <= 0) continue;
    if (a.npc_type) continue; // skip NPCs

    currentIds.add(a.id);
    const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
    const dotColor = faction ? faction.color : '#888';

    let card = _ovCards.get(a.id);
    if (!card) {
      card = document.createElement('div');
      card.className = 'ov-card';
      const agentId = a.id;
      card.addEventListener('click', () => {
        if (overlaySelectedId === agentId) {
          overlaySelectedId = '';
          document.getElementById('ov-detail-panel')!.classList.remove('open');
          grid.querySelectorAll('.ov-card').forEach(c => c.classList.remove('ov-selected'));
        } else {
          overlaySelectedId = agentId;
          selectedAgentId = agentId;
          scene?.followAgent(agentId);
          scene?.setSelectedId(agentId);
          updateAgentDetail();
          grid.querySelectorAll('.ov-card').forEach(c => c.classList.remove('ov-selected'));
          _ovCards.get(agentId)?.classList.add('ov-selected');
          updateOverlayDetail();
        }
      });
      grid.appendChild(card);
      _ovCards.set(a.id, card);
    }

    card.className = 'ov-card' + (a.id === selectedAgentId ? ' ov-selected' : '');

    const hpPct = Math.floor((a.health / (a.max_health ?? 100)) * 100);
    const hungerPct = Math.floor(a.hunger);
    const thirstPct = Math.floor(a.thirst);
    const energyPct = Math.floor(a.energy);

    const isMechRole = a.role ? !!MECHANICAL_ROLES[a.role.toLowerCase()] : false;
    const roleHtml = a.role
      ? `<span class="ov-role${isMechRole ? ' ov-role-mech' : ' ov-role-social'}">${escHtml(a.role)}</span>`
      : '';
    const offlineHtml = a.is_online ? '' : '<span class="ov-offline">(offline)</span>';

    const personalityHtml = a.personality && Object.keys(a.personality).length
      ? `<div class="ov-personality">${Object.values(a.personality).join(' / ')}</div>` : '';
    const goalHtml = a.goal ? `<div class="ov-goal">Goal: ${escHtml(a.goal)}</div>` : '';
    const thoughtHtml = a.thought ? `<div class="ov-thought" title="${escHtml(a.thought)}">Thought: ${escHtml(a.thought)}</div>` : '';

    const equip = a.equipment;
    const equipParts: string[] = [];
    if (equip?.weapon) equipParts.push(`Wpn: <span>${escHtml(equip.weapon)}</span>`);
    if (equip?.tool) equipParts.push(`Tool: <span>${escHtml(equip.tool)}</span>`);
    if (equip?.helmet) equipParts.push(`Helm: <span>${escHtml(equip.helmet)}</span>`);
    if (equip?.chest) equipParts.push(`Chest: <span>${escHtml(equip.chest)}</span>`);
    const equipHtml = equipParts.length ? `<div class="ov-equip">${equipParts.join(' &middot; ')}</div>` : '';

    const inv = (a.inventory ?? []).slice(0, 8);
    const invHtml = inv.length
      ? `<div class="ov-inventory">${inv.map(i => `<span>${escHtml(i.item)}&times;${i.count}</span>`).join('')}</div>` : '';

    const skills = a.skills ? Object.entries(a.skills).filter(([, v]) => v > 0) : [];
    const skillsHtml = skills.length
      ? `<div class="ov-skills">${skills.map(([k, v]) => `${escHtml(k)}:${v}`).join(' ')}</div>` : '';

    const rels = a.relationships ?? [];
    const relsHtml = rels.length
      ? `<div class="ov-relationships">${rels.map(r => {
          const c = r.trust > 0 ? '#6c8' : r.trust < 0 ? '#c66' : '#888';
          return `<span style="color:${c}">${escHtml(r.agent_name)} (${r.trust > 0 ? '+' : ''}${r.trust.toFixed(1)})</span>`;
        }).join(', ')}</div>` : '';

    const hist = a.recent_history ?? [];
    const histHtml = hist.length
      ? `<div class="ov-history">${hist.slice(-3).map(h => escHtml(h)).join('<br>')}</div>` : '';

    card.innerHTML = `
      <div class="ov-header">
        <div class="agent-dot" style="background:${dotColor}"></div>
        <span class="ov-name">${escHtml(a.name)}</span>
        ${offlineHtml}
        ${roleHtml}
      </div>
      ${personalityHtml}
      <div class="ov-bars">
        <div class="ov-bar-group"><div class="ov-bar-label">HP</div><div class="ov-bar-track"><div class="ov-bar-fill" style="width:${hpPct}%;background:${hpPct > 40 ? '#4c4' : '#c22'}"></div></div></div>
        <div class="ov-bar-group"><div class="ov-bar-label">Food</div><div class="ov-bar-track"><div class="ov-bar-fill" style="width:${hungerPct}%;background:#c94"></div></div></div>
        <div class="ov-bar-group"><div class="ov-bar-label">Water</div><div class="ov-bar-track"><div class="ov-bar-fill" style="width:${thirstPct}%;background:#4ac"></div></div></div>
        <div class="ov-bar-group"><div class="ov-bar-label">Energy</div><div class="ov-bar-track"><div class="ov-bar-fill" style="width:${energyPct}%;background:#cc4"></div></div></div>
      </div>
      <div class="ov-action">Action: ${escHtml(a.action || 'idle')}</div>
      ${goalHtml}
      ${thoughtHtml}
      ${equipHtml}
      ${invHtml}
      ${skillsHtml}
      ${relsHtml}
      ${histHtml}
      <div class="ov-pos">${faction ? escHtml(faction.name) : 'No faction'} &middot; (${a.position.x}, ${a.position.y})</div>
    `;
  }

  // Remove dead/gone agents
  for (const [id, card] of _ovCards) {
    if (!currentIds.has(id)) {
      card.remove();
      _ovCards.delete(id);
    }
  }
}

// ─── Faction overlay ─────────────────────────────────────────────────────────

const _ovFactionCards = new Map<string, HTMLElement>();

function updateFactionOverlay() {
  if (!agentOverlayOpen || overlayTab !== 'factions') return;
  const grid = document.getElementById('faction-info-grid')!;
  const currentIds = new Set<string>();

  for (const f of state.factions.values()) {
    currentIds.add(f.id);
    let card = _ovFactionCards.get(f.id);
    if (!card) {
      card = document.createElement('div');
      card.className = 'ov-faction-card';
      grid.appendChild(card);
      _ovFactionCards.set(f.id, card);
    }

    const leaderAgent = f.leader_id ? state.agents.get(f.leader_id) : null;
    const leaderName = leaderAgent ? leaderAgent.name : (f.leader_id ? 'unknown' : '—');

    const memberChips = f.members.map(mid => {
      const ma = state.agents.get(mid);
      if (!ma) return '';
      const isLeader = mid === f.leader_id;
      const cls = ['ov-member-chip', isLeader ? 'leader' : '', ma.is_online ? '' : 'offline'].filter(Boolean).join(' ');
      return `<span class="${cls}" data-agent-id="${mid}">${escHtml(ma.name)}${isLeader ? ' ★' : ''}</span>`;
    }).filter(Boolean).join('');

    const diploEntries = Object.entries(f.diplomacy ?? {});
    const diploHtml = diploEntries.length
      ? diploEntries.map(([fid, stance]) => {
          const tf = state.factions.get(fid);
          const tfName = tf ? tf.name : fid;
          return `<span class="ov-diplo-chip ov-diplo-${stance}">${escHtml(tfName)}: ${stance}</span>`;
        }).join('')
      : '<span style="color:#445;font-size:9px">none declared</span>';

    const foundedStr = f.founded != null ? `Founded tick ${f.founded}` : '';

    card.innerHTML = `
      <div class="ov-faction-header">
        <div class="agent-dot" style="background:${f.color}"></div>
        <span class="ov-faction-name">${escHtml(f.name)}</span>
      </div>
      <div class="ov-faction-sub">${foundedStr}${foundedStr ? ' &middot; ' : ''}Leader: ${escHtml(leaderName)}</div>
      <div class="ov-faction-section">Members (${f.members.length})</div>
      <div class="ov-faction-members">${memberChips || '<span style="color:#445;font-size:9px">none</span>'}</div>
      <div class="ov-faction-section">Diplomacy</div>
      <div class="ov-diplo-list">${diploHtml}</div>
    `;

    // Member chips → switch to agents tab and select that agent
    card.querySelectorAll<HTMLElement>('[data-agent-id]').forEach(el => {
      el.addEventListener('click', () => {
        const aid = el.dataset.agentId!;
        overlayTab = 'agents';
        document.getElementById('ov-agents-pane')!.style.display = 'contents';
        document.getElementById('ov-factions-pane')!.style.display = 'none';
        document.getElementById('ov-tab-agents')!.classList.add('ov-tab-active');
        document.getElementById('ov-tab-factions')!.classList.remove('ov-tab-active');
        overlaySelectedId = aid;
        selectedAgentId = aid;
        scene?.followAgent(aid);
        scene?.setSelectedId(aid);
        updateAgentOverlay();
        updateOverlayDetail();
        _ovCards.get(aid)?.classList.add('ov-selected');
      });
    });
  }

  for (const [id, card] of _ovFactionCards) {
    if (!currentIds.has(id)) { card.remove(); _ovFactionCards.delete(id); }
  }
}

// ─── Mechanical roles catalog ────────────────────────────────────────────────

const MECHANICAL_ROLES: Record<string, { desc: string; bonus: string }> = {
  gatherer:  { desc: 'Specialises in harvesting raw resources', bonus: '+25% gather yield' },
  miner:     { desc: 'Extracts ore and stone efficiently', bonus: '+25% mine yield' },
  crafter:   { desc: 'Turns raw materials into items faster', bonus: '+20% craft speed' },
  builder:   { desc: 'Constructs buildings quickly', bonus: '+25% build speed' },
  hunter:    { desc: 'Tracks and fights animals and hostiles', bonus: '+20% attack damage' },
  farmer:    { desc: 'Tends crops and maximises harvests', bonus: '+30% harvest yield' },
  explorer:  { desc: 'Charts new territory with expanded vision', bonus: '+20% vision radius' },
  smith:     { desc: 'Forges metal items efficiently', bonus: '+25% forge craft speed' },
  diplomat:  { desc: 'Builds trust and manages relations', bonus: '+10% trust gain' },
  sentinel:  { desc: 'Defends faction territory', bonus: '+20% effective defense' },
};

// ─── Overlay detail panel ────────────────────────────────────────────────────

function updateOverlayDetail() {
  const panel = document.getElementById('ov-detail-panel')!;
  if (!overlaySelectedId) { panel.classList.remove('open'); return; }

  const a = state.agents.get(overlaySelectedId);
  if (!a || a.health <= 0) {
    overlaySelectedId = '';
    panel.classList.remove('open');
    return;
  }

  panel.classList.add('open');

  const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
  const dotColor = faction ? faction.color : '#888';
  const factionName = faction ? escHtml(faction.name) : 'No faction';

  // Stats
  const hp = a.health, maxHp = a.max_health ?? 100;
  const stats = [
    { label: 'HP', val: hp, max: maxHp, hi: '#4c4', lo: '#c22' },
    { label: 'Hunger', val: a.hunger, max: 100, hi: '#c94', lo: '#840' },
    { label: 'Thirst', val: a.thirst, max: 100, hi: '#4ac', lo: '#258' },
    { label: 'Energy', val: a.energy, max: 100, hi: '#cc4', lo: '#772' },
  ];
  const statsHtml = stats.map(s => {
    const pct = Math.max(0, Math.min(100, (s.val / s.max) * 100));
    const color = pct > 40 ? s.hi : s.lo;
    return `<div class="dp-stat-row">
      <span class="dp-stat-label">${s.label}</span>
      <div class="dp-stat-track"><div class="dp-stat-fill" style="width:${pct.toFixed(0)}%;background:${color}"></div></div>
      <span class="dp-stat-val">${Math.floor(s.val)} / ${s.max}</span>
    </div>`;
  }).join('');

  // Equipment
  const equip = a.equipment;
  const slots = [
    ['Weapon', equip?.weapon], ['Tool', equip?.tool],
    ['Helmet', equip?.helmet], ['Chest', equip?.chest], ['Legs', equip?.legs],
  ];
  const equipHtml = slots.map(([label, item]) =>
    `<span class="dp-equip-slot">${label}:</span><span class="${item ? 'dp-equip-item' : 'dp-equip-empty'}">${item ? escHtml(item as string) : '—'}</span>`
  ).join('');

  // Inventory
  const inv = a.inventory ?? [];
  const invHtml = inv.length
    ? inv.map(i => `<span class="dp-inv-chip">${escHtml(i.item)} &times; ${i.count}</span>`).join('')
    : '<span style="color:#444;font-size:9px">Empty</span>';

  // Skills
  const skills = a.skills ? Object.entries(a.skills).filter(([, v]) => v > 0).sort((x, y) => y[1] - x[1]) : [];
  const skillsHtml = skills.length
    ? skills.map(([k, v]) => `<span class="dp-skill-badge">${escHtml(k)}: ${v}</span>`).join('')
    : '<span style="color:#444;font-size:9px">None</span>';

  // Relationships
  const rels = a.relationships ?? [];
  const relsHtml = rels.length
    ? rels.map(r => {
        const c = r.trust > 0 ? '#6c8' : r.trust < 0 ? '#c66' : '#888';
        const sign = r.trust > 0 ? '+' : '';
        return `<div class="dp-rel-row"><span class="dp-rel-name">${escHtml(r.agent_name)}</span><span class="dp-rel-trust" style="color:${c}">${sign}${r.trust.toFixed(1)}</span></div>`;
      }).join('')
    : '<span style="color:#444;font-size:9px">None</span>';

  // History
  const hist = a.recent_history ?? [];
  const histHtml = hist.length
    ? `<div class="dp-log-container">${hist.map(h => `<div class="dp-log-entry">${escHtml(h)}</div>`).join('')}</div>`
    : '<span style="color:#444;font-size:9px">No history</span>';

  // Chat messages from this agent
  const agentChats = state.chatLog.filter(c => c.from_id === overlaySelectedId);
  const chatHtml = agentChats.length
    ? `<div class="dp-chat-container">${agentChats.map(c =>
        `<div class="dp-chat-entry"><span class="dp-chat-tick">t${c.tick}</span> ${escHtml(c.text)}</div>`
      ).join('')}</div>`
    : '<span style="color:#444;font-size:9px">No messages</span>';

  panel.innerHTML = `
    <div class="dp-header">
      <div class="dp-name">${escHtml(a.name)}${a.is_online ? '' : ' <span style="color:#664;font-size:10px">(offline)</span>'}</div>
      <div class="dp-subtitle">
        <div class="agent-dot" style="background:${dotColor}"></div>
        <span>${factionName}</span>
        ${a.role ? `<span class="dp-role-badge">${escHtml(a.role)}</span>` : ''}
        <span style="color:#555">(${a.position.x.toFixed(0)}, ${a.position.y.toFixed(0)})</span>
      </div>
    </div>

    ${a.personality && Object.keys(a.personality).length ? `<div class="dp-section">
      <div class="dp-section-title">Personality</div>
      <div class="dp-trait-grid">${Object.entries(a.personality).map(([axis, val]) =>
        `<span class="dp-trait-label">${escHtml(axis)}</span><span class="dp-trait-value">${escHtml(val)}</span>`
      ).join('')}</div>
    </div>` : ''}

    ${a.role ? (() => {
      const mech = MECHANICAL_ROLES[a.role.toLowerCase()];
      const isMech = !!mech;
      return `<div class="dp-section">
        <div class="dp-section-title">Role</div>
        <div class="dp-field">
          <span class="dp-role-badge">${escHtml(a.role)}</span>
          <span style="font-size:8px;color:${isMech ? '#6a9' : '#97a'};margin-left:6px">${isMech ? 'MECHANICAL' : 'SOCIAL'}</span>
        </div>
        ${isMech ? `<div class="dp-field" style="margin-top:3px"><span class="dp-field-label">Bonus: </span><span style="color:#6c8;font-size:9px">${mech.bonus}</span></div>
        <div class="dp-field"><span class="dp-field-label" style="font-size:9px">${mech.desc}</span></div>` : ''}
      </div>`;
    })() : ''}

    <div class="dp-section">
      <div class="dp-section-title">Stats</div>
      ${statsHtml}
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Status</div>
      <div class="dp-field"><span class="dp-field-label">Action: </span><span class="dp-field-value">${escHtml(a.action || 'idle')}</span></div>
      ${a.goal ? `<div class="dp-field"><span class="dp-field-label">Goal: </span><span class="dp-field-goal">${escHtml(a.goal)}</span></div>` : ''}
      ${a.thought ? `<div class="dp-field"><span class="dp-field-label">Thought: </span><span class="dp-field-thought">${escHtml(a.thought)}</span></div>` : ''}
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Equipment</div>
      <div class="dp-equip-grid">${equipHtml}</div>
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Inventory</div>
      <div class="dp-inv-chips">${invHtml}</div>
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Skills</div>
      <div class="dp-skill-badges">${skillsHtml}</div>
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Relationships</div>
      ${relsHtml}
    </div>

    <div class="dp-section">
      <div class="dp-section-title">History</div>
      ${histHtml}
    </div>

    <div class="dp-section">
      <div class="dp-section-title">Chat</div>
      ${chatHtml}
    </div>
  `;
}

// ─── Chat log ─────────────────────────────────────────────────────────────────

const chatEl = document.getElementById('chat-log')!;
const MAX_CHAT = 80;
const chatEntries: HTMLElement[] = [];

state.onChat = (msg: ChatMsg) => addChatMessage(msg);

function addChatMessage(msg: ChatMsg) {
  const div = document.createElement('div');
  div.className = 'chat-entry';
  const faction = [...state.agents.values()].find(a => a.id === msg.from_id);
  const fc = faction?.faction_id ? state.factions.get(faction.faction_id) : null;
  const nameColor = fc ? fc.color : '#c8a96e';
  div.innerHTML = `<span class="chat-name" style="color:${nameColor}">${escHtml(msg.from_name)}</span>: <span class="chat-text">${escHtml(msg.text)}</span>`;
  chatEl.appendChild(div);
  chatEntries.push(div);
  if (chatEntries.length > MAX_CHAT) {
    const old = chatEntries.shift()!;
    old.remove();
  }
  chatEl.scrollTop = chatEl.scrollHeight;
}

function escHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

// ─── Oracle commentary ────────────────────────────────────────────────────────

const oracleFeedEl = document.getElementById('oracle-feed')!;
const MAX_ORACLE_ENTRIES = 30;
const oracleEntries: HTMLElement[] = [];

function addOracleEntry(text: string, eventType: string) {
  const div = document.createElement('div');
  div.className = 'oracle-entry';
  const eyebrow = eventType === 'major_event' ? 'Major Event' :
                  eventType === 'intervention' ? 'Divine Intervention' : 'Oracle';
  div.innerHTML = `<span class="oracle-entry-eyebrow">${escHtml(eyebrow)}</span>${escHtml(text)}`;
  oracleFeedEl.appendChild(div);
  oracleEntries.push(div);
  if (oracleEntries.length > MAX_ORACLE_ENTRIES) {
    const old = oracleEntries.shift()!;
    old.remove();
  }
  oracleFeedEl.scrollTop = oracleFeedEl.scrollHeight;
}

let proclamationTimeout: ReturnType<typeof setTimeout> | null = null;

function showProclamation(text: string) {
  const overlay = document.getElementById('oracle-proclamation')!;
  const textEl = document.getElementById('oracle-proc-text')!;
  const inner = document.getElementById('oracle-proc-inner')!;

  // Reset CSS animation so it replays
  inner.style.animation = 'none';
  // Force reflow
  void inner.offsetHeight;
  inner.style.animation = '';

  textEl.textContent = text;
  overlay.style.display = 'flex';

  if (proclamationTimeout !== null) clearTimeout(proclamationTimeout);
  proclamationTimeout = setTimeout(() => {
    overlay.style.display = 'none';
    proclamationTimeout = null;
  }, 7000);
}

async function playOracleAudio(audioB64: string) {
  try {
    const binary = atob(audioB64);
    const buf = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) buf[i] = binary.charCodeAt(i);
    const AudioCtx = window.AudioContext || (window as any).webkitAudioContext;
    const audioCtx = new AudioCtx();
    const decoded = await audioCtx.decodeAudioData(buf.buffer);
    const src = audioCtx.createBufferSource();
    src.buffer = decoded;
    src.connect(audioCtx.destination);
    src.start();
  } catch (e) {
    console.warn('[oracle] audio playback failed:', e);
  }
}

// ─── Viewer controls ─────────────────────────────────────────────────────────

function sendCmd(cmd: Record<string, unknown>) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(cmd));
  }
}

const btnPause = document.getElementById('btn-pause') as HTMLButtonElement;
btnPause.addEventListener('click', () => {
  const isPaused = state.paused;
  sendCmd({ command: isPaused ? 'resume' : 'pause' });
});

const speedSelect = document.getElementById('speed-select') as HTMLSelectElement;
speedSelect.addEventListener('change', () => {
  sendCmd({ command: 'speed', value: parseInt(speedSelect.value) });
});

document.getElementById('btn-spawn-agent')!.addEventListener('click', () => {
  const nameInput = document.getElementById('spawn-name') as HTMLInputElement;
  const name = nameInput.value.trim() || 'Agent';
  sendCmd({ command: 'spawn_agent', name });
  nameInput.value = '';
});

// Update pause button state from deltas
function updateControlState() {
  btnPause.textContent = state.paused ? 'Resume' : 'Pause';
  btnPause.classList.toggle('active', state.paused);
  speedSelect.value = String(state.speed);
}

// ─── Start ────────────────────────────────────────────────────────────────────

connect();
