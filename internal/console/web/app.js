/* MeshRelay Feeder console — Phase 5 */
'use strict';

let cfg = null;
let dirty = false;
let statusTimer = null;
let lastUSB = [];
let planAssignment = null;
let lastStatus = null;
let lastSys = null;
const VIEW_KEY = 'mrsf_console_view';
const $ = (id) => document.getElementById(id);

function toast(m) {
  const t = $('toast');
  t.textContent = m;
  t.style.display = 'block';
  setTimeout(() => { t.style.display = 'none'; }, 3500);
}

function markDirty() {
  dirty = true;
  $('bar').classList.add('show');
}

function clearDirty() {
  dirty = false;
  $('bar').classList.remove('show');
}

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function num(v) {
  const n = Number(v);
  return Number.isFinite(n) ? n : 0;
}

function fmtTime(t) {
  if (!t || t.startsWith('0001')) return '—';
  const d = new Date(t);
  return isNaN(d) ? '—' : d.toLocaleTimeString();
}

function fmtMS(ms) {
  if (ms == null || ms < 0) return '—';
  if (ms < 1000) return ms + ' ms';
  const s = ms / 1000;
  if (s < 60) return s.toFixed(1) + ' s';
  return Math.floor(s / 60) + 'm ' + Math.round(s % 60) + 's';
}

function byName(a, b) {
  return String(a.name || '').localeCompare(String(b.name || ''), undefined, { sensitivity: 'base' });
}

async function api(path, opts) {
  const ctrl = new AbortController();
  const ms = (opts && opts.timeoutMs) || 12000;
  const timer = setTimeout(() => ctrl.abort(), ms);
  try {
    const { timeoutMs, ...rest } = opts || {};
    const r = await fetch(path, { ...rest, signal: ctrl.signal });
    if (r.status === 401) { location.href = '/'; throw new Error('auth'); }
    const t = await r.text();
    let j;
    try { j = JSON.parse(t); } catch { j = { message: t }; }
    if (!r.ok) throw new Error(j.message || t || r.statusText);
    return j;
  } catch (e) {
    if (e && e.name === 'AbortError') throw new Error('timeout talking to feeder');
    throw e;
  } finally {
    clearTimeout(timer);
  }
}

function cfgChannel(id) {
  return (cfg?.channels || []).find((c) => c.id === id);
}

function channelSource(chSt) {
  const c = cfgChannel(chSt.id) || chSt;
  if (c.digital) {
    const tg = c.talkgroup || '';
    const sid = c.system_id || '';
    if (tg) return 'DMR TG ' + tg;
    if (sid) return 'DMR · ' + sid;
    const routes = (cfg?.digital?.routes || []).filter((r) => r.channel_id === c.id);
    if (routes.length) return 'DMR TG ' + routes.map((r) => r.talkgroup).join(', ');
    return 'Digital';
  }
  const mhz = c.frequency_mhz ?? c.frequency ?? '';
  let tone = '';
  const tt = c.tone_type || 'none';
  if (tt === 'ctcss' && c.tone_hz) tone = c.tone_hz + ' Hz CTCSS';
  else if (tt === 'dcs' && c.dcs_code) tone = 'DCS ' + c.dcs_code;
  return mhz ? (mhz + ' MHz' + (tone ? ' · ' + tone : '')) : '—';
}

function channelStatus(ch) {
  if (ch.needs_second_dongle && !ch.enabled) return ['needs 2nd dongle', 'warn'];
  if (!ch.enabled) return ['disabled', ''];
  if (ch.tone_open) return ['open', 'ok'];
  if (ch.last_heard_at && !ch.last_heard_at.startsWith('0001')) return ['active', 'ok'];
  if (ch.last_pcm_at && !ch.last_pcm_at.startsWith('0001')) return ['listening', 'ok'];
  return ['waiting', 'warn'];
}

function meshRelayForChannel(chId, sessions) {
  const s = (sessions || []).filter((x) => x.channel_id === chId);
  if (!s.length) return ['—', ''];
  const on = s.filter((x) => x.online);
  if (on.length === s.length) return ['up', 'ok'];
  if (on.length) return [on.length + '/' + s.length + ' up', 'warn'];
  return ['down', 'bad'];
}

function setView(v) {
  $('viewLive').classList.toggle('hide', v !== 'live');
  $('viewSetup').classList.toggle('hide', v !== 'setup');
  document.querySelectorAll('[data-nav]').forEach((b) => b.classList.toggle('active', b.dataset.nav === v));
  localStorage.setItem(VIEW_KEY, v);
}

function initNav() {
  const v = localStorage.getItem(VIEW_KEY) === 'setup' ? 'setup' : 'live';
  setView(v);
  document.querySelectorAll('[data-nav]').forEach((b) => {
    b.addEventListener('click', () => setView(b.dataset.nav));
  });
}

function toggleCard(h2) {
  h2.parentElement.classList.toggle('open');
}

function allCards(open) {
  document.querySelectorAll('.cl').forEach((c) => c.classList.toggle('open', !!open));
}

function bindCollapsibles() {
  document.querySelectorAll('.cl>h2').forEach((h) => {
    h.addEventListener('click', () => toggleCard(h));
  });
  $('expandAll')?.addEventListener('click', () => allCards(1));
  $('collapseAll')?.addEventListener('click', () => allCards(0));
}

function paintWaterfall(channels) {
  const canvas = $('wf');
  if (!canvas) return;
  const rows = (channels || []).slice().sort(byName);
  const rowPx = Math.max(22, Math.min(28, Math.floor(160 / Math.max(rows.length, 1))));
  const h = Math.max(48, rows.length * rowPx);
  const w = canvas.clientWidth || 900;
  if (canvas.width !== w) canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#000';
  ctx.fillRect(0, 0, w, h);
  const colors = ['#1a1f28', '#2a364a', '#3dd68c'];
  rows.forEach((c, ri) => {
    const traf = c.traffic || [];
    const rowH = h / Math.max(rows.length, 1);
    const y = ri * rowH;
    const n = traf.length || 1;
    for (let i = 0; i < n; i++) {
      const v = traf[i] || 0;
      ctx.fillStyle = colors[Math.min(2, v)] || colors[0];
      const x = (i / n) * w;
      ctx.fillRect(x, y, (w / n) + 0.5, rowH);
    }
  });
  const gutter = $('wfGutter');
  if (gutter) {
    gutter.innerHTML = rows.map((c) =>
      '<div class="' + (c.tone_open ? 'open' : '') + '">' + esc(c.name) + (c.tone_open ? ' · open' : '') + '</div>'
    ).join('');
    gutter.style.minHeight = h + 'px';
  }
}

function tile(cls, label, val, sub, extra) {
  return '<div class="' + cls + '"><span>' + label + '</span><b>' + esc(val) + '</b><em>' + esc(sub) + '</em>' + (extra || '') + '</div>';
}

function tempBar(f) {
  if (!f) return '';
  const min = 32, max = 185;
  const pct = Math.max(0, Math.min(100, ((f - min) / (max - min)) * 100));
  return '<div class="tbar" title="32–185 °F operating scale"><i style="left:' + pct + '%"></i></div>';
}

function renderAttention(st, sys) {
  const items = [];
  if (sys.power_status === 'low') items.push('Supply voltage below minimum');
  else if (sys.power_status === 'warn') items.push('Supply power was low recently');
  const tak = st.tak || {};
  if (cfg?.tak?.enabled) {
    const hasCert = !!(cfg.tak.cert_file || tak.cert_ok);
    if (!hasCert && !tak.online) items.push('TAK enabled but client cert missing or offline');
  }
  const stSnap = st.sdrtrunk || {};
  if (cfg?.sdrtrunk?.enabled && !stSnap.running) items.push('SDRTrunk enabled but decoder not running');
  if ((st.sessions || []).some((s) => !s.online)) items.push('One or more MeshRelay sessions are down');
  const dig = st.digital || {};
  if (dig.enabled && !dig.linked) items.push('Digital audio enabled but exporter not linked');
  (planAssignment?.Channels || []).filter((c) => c.Status === 'waiting').forEach((c) => {
    items.push('Channel waiting for receiver: ' + (cfgChannel(c.ChannelID)?.name || c.ChannelID));
  });
  const el = $('attention');
  if (!items.length) {
    el.classList.add('hide');
    el.innerHTML = '';
    return;
  }
  el.classList.remove('hide');
  el.innerHTML = '<strong>Needs attention</strong><ul>' + items.map((i) => '<li>' + esc(i) + '</li>').join('') + '</ul>';
}

function updateHeader(st, sys) {
  const sess = st.sessions || [];
  const dig = st.digital || {};
  let cls = 'ok';
  let text = 'healthy';
  let bad = sys.power_status === 'low';
  if (sess.length && sess.some((s) => !s.online)) bad = true;
  if (dig.enabled && !dig.linked) bad = true;
  if (cfg?.sdrtrunk?.enabled) {
    const run = (st.sdrtrunk || {}).running;
    if (!run) bad = true;
  }
  if (bad) { cls = 'bad'; text = 'needs attention'; }
  else if (sys.power_status === 'warn' || sess.some((s) => !s.online)) { cls = 'warn'; text = 'degraded'; }
  $('hdot').className = 'dot ' + cls;
  $('hstate').textContent = text;
}

function renderLiveMetrics(st, sys) {
  const chans = (st.channels || []).slice().sort(byName);
  const sess = (st.sessions || []).slice();
  const open = chans.filter((c) => c.tone_open).length;
  const online = sess.filter((s) => s.online).length;
  const totalS = sess.length;
  const sdr = (sys.sdr_usb || sys.sdr_devices || []).length;
  const dig = st.digital || {};
  $('met').innerHTML =
    tile(sdr ? 'ok' : 'bad', 'SDR', sdr ? sdr + ' USB' : 'none', lastUSB[0]?.name || 'plug in RTL-SDR') +
    tile(open ? 'ok' : '', 'Tone open', open + ' / ' + chans.length, 'active channels') +
    tile(online === totalS && totalS ? 'ok' : (online ? 'warn' : 'bad'), 'Sessions', online + ' / ' + totalS, 'MeshRelay logins') +
    tile(dig.enabled ? (dig.linked ? 'ok' : 'warn') : '', 'Digital', dig.enabled ? (dig.linked ? 'linked' : 'waiting') : 'off', dig.addr || 'audio exporter');
  $('up').textContent = 'started ' + fmtTime(st.started_at);
}

function renderChannelTable(st) {
  const chans = (st.channels || []).slice().sort(byName);
  const sess = st.sessions || [];
  const head = '<table><thead><tr><th>Name</th><th>Source</th><th>Status</th><th>Last heard</th><th>Calls</th><th>Airtime</th><th>Unit</th><th>Quality</th><th>MeshRelay</th></tr></thead><tbody>';
  const body = chans.map((c) => {
    const [state, cls] = channelStatus(c);
    const [mesh, mcls] = meshRelayForChannel(c.id, sess);
    const cc = cfgChannel(c.id);
    const qual = (cc?.digital || c.last_quality) && c.last_quality?.quality_pct != null
      ? c.last_quality.quality_pct.toFixed(0) + '%' : '—';
  const heard = c.last_heard_at && !c.last_heard_at.startsWith('0001') ? fmtTime(c.last_heard_at)
      : fmtMS(c.last_heard_age_ms > 0 ? c.last_heard_age_ms : c.last_call_ms);
    return '<tr><td>' + esc(c.call_text || c.name) + '</td><td>' + esc(channelSource(c)) + '</td>' +
      '<td><span class="bd ' + cls + '">' + state + '</span></td><td>' + heard + '</td><td>' + (c.calls || 0) + '</td>' +
      '<td>' + fmtMS(c.airtime_ms) + '</td><td>' + esc(c.last_unit_id || '—') + '</td><td>' + qual + '</td>' +
      '<td><span class="bd ' + mcls + '">' + mesh + '</span></td></tr>';
  }).join('');
  $('chTable').innerHTML = head + body + '</tbody></table>';
  paintWaterfall(chans);
}

function renderReceiversStrip() {
  const el = $('rxStrip');
  const rx = planAssignment?.Receivers || [];
  if (!rx.length) {
    el.innerHTML = '<span class="hint">No receiver assignment (plug in SDRs or open Setup).</span>';
    return;
  }
  el.innerHTML = rx.map((r) =>
    '<div class="rxchip"><b>' + esc(r.ReceiverID) + ' · ' + esc(r.Role || r.Profile || 'rx') + '</b>' +
    '<em>' + (r.CenterMHz ? r.CenterMHz.toFixed(3) + ' MHz' : 'no center') +
    (r.ChannelIDs?.length ? ' · ' + r.ChannelIDs.length + ' ch' : '') +
    (r.SpareMHz ? ' · ' + r.SpareMHz.toFixed(2) + ' MHz spare' : '') + '</em></div>'
  ).join('');
}

function renderDigitalStatus(dig, st, tak) {
  dig = dig || {};
  st = st || {};
  tak = tak || {};
  if (!$('digMet')) return;
  $('digMet').innerHTML =
    tile(st.installed ? (st.running ? 'ok' : 'warn') : 'bad', 'SDRTrunk', st.installed ? (st.running ? 'running' : 'stopped') : 'missing', st.detail || st.app_dir || '—') +
    tile(dig.enabled ? (dig.linked ? 'ok' : 'warn') : '', 'Audio', dig.enabled ? (dig.linked ? 'up' : 'listen') : 'off', dig.detail || dig.addr || '—') +
    tile(dig.last_talkgroup ? 'ok' : '', 'Talkgroup', dig.last_talkgroup || '—', dig.last_channel_id || '');
  if ($('takMet')) {
    $('takMet').innerHTML =
      tile(tak.enabled ? (tak.online ? 'ok' : 'warn') : '', 'TAK', tak.enabled ? (tak.online ? 'online' : 'offline') : 'off', tak.host || '—') +
      tile(tak.sent ? 'ok' : '', 'CoT sent', String(tak.sent || 0), 'allowlist ' + (tak.allowlist_count || 0)) +
      tile('', 'Detail', tak.detail || '—', '');
    $('s_tak').textContent = tak.enabled ? (tak.online ? 'online' : 'enabled') : 'off';
  }
  $('digDetail').textContent = st.installed
    ? ('Decoder ' + (st.running ? 'running' : 'stopped') + '. Audio ' + (dig.linked ? 'linked' : 'waiting for exporter') + ' on ' + (dig.addr || ':29502') + '.')
    : 'Install with: sudo bash /opt/meshrelay-feeder/deploy/install-sdrtrunk.sh';
  $('s_dig').textContent = st.running ? 'decoding' : (dig.enabled ? 'armed' : 'off');
}

async function loadPlanPreview() {
  try {
    planAssignment = await api('/api/plan/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
  } catch {
    planAssignment = null;
  }
  renderReceiversStrip();
}

function deviceOptions(selected) {
  const byId = {};
  ((cfg.sdr && cfg.sdr.devices) || []).forEach((d) => { byId[String(d.id)] = d; });
  const ids = new Set((lastUSB || []).map((u) => String(u.id != null ? u.id : u.index)));
  if (selected != null && selected !== '') ids.add(String(selected));
  if (!ids.size) ids.add('0');
  return [...ids].map((id) => {
    const d = byId[id] || { id, label: 'SDR ' + id, center_mhz: '' };
    const on = lastUSB.find((u) => String(u.id) === String(id) || String(u.index) === String(id));
    const label = (d.label || ('SDR ' + id)) + ' · ' + (d.center_mhz || '?') + ' MHz' + (on ? '' : ' (unplugged)');
    return '<option value="' + esc(id) + '" ' + (String(selected) === String(id) ? 'selected' : '') + '>' + esc(label) + '</option>';
  }).join('');
}

function syncDevicesFromUSB() {
  if (!cfg) return;
  if (!cfg.sdr) cfg.sdr = {};
  cfg.sdr.devices = cfg.sdr.devices || [];
  const byId = {};
  cfg.sdr.devices.forEach((d) => { byId[String(d.id)] = d; });
  (lastUSB || []).forEach((u) => {
    const id = String(u.id != null ? u.id : u.index);
    if (byId[id]) return;
    const fallback = cfg.sdr.devices[Number(id)] || cfg.sdr.devices[0] || {};
    cfg.sdr.devices.push({
      id,
      label: Number(id) === 0 ? 'Primary' : ('SDR ' + id),
      mode: fallback.mode || cfg.sdr.mode || 'rtl',
      center_mhz: fallback.center_mhz || (Number(id) === 0 ? (cfg.sdr.primary_center_mhz || 154.64) : (cfg.sdr.secondary_center_mhz || 151.39)),
      gain: fallback.gain || cfg.sdr.gain || 32.8,
      serial: ''
    });
    byId[id] = cfg.sdr.devices[cfg.sdr.devices.length - 1];
  });
}

function presentDevices() {
  syncDevicesFromUSB();
  const ids = new Set((lastUSB || []).map((u) => String(u.id != null ? u.id : u.index)));
  return ((cfg.sdr && cfg.sdr.devices) || []).filter((d) => ids.has(String(d.id)));
}

function sdrCard(d) {
  const usb = lastUSB.find((u) => String(u.id) === String(d.id) || String(u.index) === String(d.id));
  return '<div class="chn" data-dev-id="' + esc(d.id) + '"><div class="g">' +
    '<div><label class="l">ID</label><input data-df="id" value="' + esc(d.id) + '" readonly></div>' +
    '<div><label class="l">Label</label><input data-df="label" value="' + esc(d.label || '') + '"></div>' +
    '<div><label class="l">Serial (optional)</label><input data-df="serial" value="' + esc(d.serial || '') + '" placeholder="stable USB order"></div>' +
    '<div><label class="l">Mode</label><select data-df="mode"><option value="rtl" ' + (d.mode !== 'airspy' ? 'selected' : '') + '>RTL-SDR</option><option value="airspy" ' + (d.mode === 'airspy' ? 'selected' : '') + '>Airspy</option></select></div>' +
    '<div><label class="l">Center MHz</label><input data-df="center_mhz" type="number" step="0.001" value="' + (d.center_mhz ?? '') + '"></div>' +
    '<div><label class="l">Gain</label><input data-df="gain" type="number" step="0.1" value="' + (d.gain ?? 32.8) + '"></div></div>' +
    '<div class="row"><span class="bd ok">on USB</span></div>' + (usb ? '<p class="hint">' + esc(usb.name) + '</p>' : '') + '</div>';
}

function receiverCard(r, i) {
  return '<div class="chn" data-rxi="' + i + '"><div class="g">' +
    '<div><label class="l">Serial</label><input data-rf="serial" value="' + esc(r.serial || '') + '"></div>' +
    '<div><label class="l">Label</label><input data-rf="label" value="' + esc(r.label || '') + '"></div>' +
    '<div><label class="l">Profile</label><select data-rf="profile"><option value="rtlsdr" ' + (r.profile === 'rtlsdr' ? 'selected' : '') + '>RTL-SDR</option><option value="airspy_mini" ' + (r.profile === 'airspy_mini' ? 'selected' : '') + '>Airspy Mini</option><option value="airspy_r2" ' + (r.profile === 'airspy_r2' ? 'selected' : '') + '>Airspy R2</option></select></div>' +
    '<div><label class="l">Role</label><input data-rf="role" value="' + esc(r.role || '') + '" placeholder="analog | digital"></div>' +
    '<div><label class="l">Center MHz</label><input data-rf="center_mhz" type="number" step="0.001" value="' + (r.center_mhz ?? '') + '"></div>' +
    '<div><label class="l">Gain</label><input data-rf="gain" type="number" step="0.1" value="' + (r.gain ?? '') + '"></div></div>' +
    '<div class="row"><button type="button" class="s" data-rm-rx="' + i + '">Remove</button></div></div>';
}

function systemCard(s, i) {
  return '<div class="chn" data-syi="' + i + '"><div class="g">' +
    '<div><label class="l">ID</label><input data-yf="id" value="' + esc(s.id || '') + '"></div>' +
    '<div><label class="l">Name</label><input data-yf="name" value="' + esc(s.name || '') + '"></div>' +
    '<div><label class="l">Protocol</label><select data-yf="protocol"><option value="dmr" ' + (s.protocol !== 'p25' ? 'selected' : '') + '>DMR</option><option value="p25" ' + (s.protocol === 'p25' ? 'selected' : '') + '>P25</option></select></div>' +
    '<div><label class="l">Kind</label><select data-yf="kind"><option value="trunked" ' + (s.kind !== 'conventional' ? 'selected' : '') + '>Trunked</option><option value="conventional" ' + (s.kind === 'conventional' ? 'selected' : '') + '>Conventional</option></select></div>' +
    '<div class="full"><label class="l">Frequencies MHz (comma)</label><input data-yf="freqs" value="' + esc((s.frequencies_mhz || []).join(', ')) + '"></div></div>' +
    '<div class="row"><button type="button" class="s" data-rm-sys="' + i + '">Remove</button></div></div>';
}

function logoRow(c) {
  const img = c._logo ? '<img alt="" src="/api/logo?channel=' + encodeURIComponent(c.id) + '&v=' + c._logo + '">' : '<span class="bd">no logo</span>';
  return '<div class="lgrow" data-logo="' + esc(c.id) + '">' + img +
    '<div style="flex:1"><label class="l">' + esc(c.name || c.id) + '</label>' +
    '<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" data-logo-file="' + esc(c.id) + '"></div>' +
    (c._logo ? '<button type="button" class="s" data-logo-del="' + esc(c.id) + '">Remove</button>' : '') + '</div>';
}

function channelCard(c, i) {
  const did = c.device_id != null && c.device_id !== '' ? c.device_id : String(c.device_index || 0);
  return '<div class="chn" data-i="' + i + '"><div class="g">' +
    '<div class="full"><label class="l">Name</label><input data-f="name" value="' + esc(c.name) + '"></div>' +
    '<div><label class="l">ID</label><input data-f="id" value="' + esc(c.id) + '" readonly></div>' +
    '<div><label class="l">MHz</label><input data-f="frequency_mhz" type="number" step="0.0001" value="' + (c.frequency_mhz ?? '') + '"></div>' +
    '<div><label class="l">Tone</label><select data-f="tone_type"><option value="ctcss" ' + (c.tone_type === 'ctcss' ? 'selected' : '') + '>CTCSS</option><option value="dcs" ' + (c.tone_type === 'dcs' ? 'selected' : '') + '>DCS</option><option value="none" ' + (c.tone_type === 'none' ? 'selected' : '') + '>None</option></select></div>' +
    '<div><label class="l">Tone Hz</label><input data-f="tone_hz" type="number" step="0.1" value="' + (c.tone_hz ?? '') + '"></div>' +
    '<div><label class="l">DCS code</label><input data-f="dcs_code" value="' + esc(c.dcs_code || '') + '"></div>' +
    '<div><label class="l">PCM listen</label><input data-f="pcm_listen" value="' + esc(c.pcm_listen || '') + '"></div>' +
    '<div><label class="l">SDR device</label><select data-f="device_id">' + deviceOptions(did) + '</select></div>' +
    '<div><label class="l">System ID</label><input data-f="system_id" value="' + esc(c.system_id || '') + '"></div>' +
    '<div><label class="l">Talkgroup</label><input data-f="talkgroup" value="' + esc(c.talkgroup || '') + '"></div>' +
    '<div><label class="l">Lat</label><input data-f="lat" type="number" step="0.0000001" value="' + (c.lat ?? '') + '"></div>' +
    '<div><label class="l">Lon</label><input data-f="lon" type="number" step="0.0000001" value="' + (c.lon ?? '') + '"></div>' +
    '<div class="full"><label class="l">Address</label><input data-f="address" value="' + esc(c.address || '') + '"></div></div>' +
    '<div class="row">' +
    '<label class="sw"><input type="checkbox" data-f="enabled" ' + (c.enabled ? 'checked' : '') + '><i></i>Enabled</label>' +
    '<label class="sw"><input type="checkbox" data-f="needs_second_dongle" ' + (c.needs_second_dongle ? 'checked' : '') + '><i></i>Needs 2nd dongle</label>' +
    '<label class="sw"><input type="checkbox" data-f="digital" ' + (c.digital ? 'checked' : '') + '><i></i>Digital (SDRTrunk)</label>' +
    '<button type="button" class="s" data-rm-ch="' + i + '">Remove</button></div></div>';
}

function serverCard(s, i) {
  const feeds = (s.feeds || []).map((f, j) => feedRow(i, j, f)).join('');
  return '<div class="chn" data-si="' + i + '"><div class="g">' +
    '<div><label class="l">ID</label><input data-sf="id" value="' + esc(s.id) + '"></div>' +
    '<div><label class="l">Host</label><input data-sf="host" value="' + esc(s.host || '') + '" placeholder="meshrelay.example.net"></div>' +
    '<div><label class="l">UDP port</label><input data-sf="port" type="number" value="' + (s.port || 5000) + '"></div>' +
    '<div><label class="l">Agency ID</label><input data-sf="agency" value="' + esc(s.agency || '') + '"></div>' +
    '<div class="full"><label class="l">Pinned SPK (optional)</label><input data-sf="spk" value="' + esc(s.spk || '') + '"></div></div><h3>Feeds</h3>' + feeds +
    '<div class="row"><button type="button" class="s" data-add-feed="' + i + '">Add feed</button>' +
    '<button type="button" class="s" data-rm-srv="' + i + '">Remove server</button></div></div>';
}

function feedRow(si, fi, f) {
  const opts = (cfg.channels || []).map((c) => '<option value="' + esc(c.id) + '" ' + (c.id === f.channel_id ? 'selected' : '') + '>' + esc(c.name) + '</option>').join('');
  return '<div class="chn" data-fi="' + fi + '" style="background:var(--field)"><div class="g">' +
    '<div><label class="l">Channel</label><select data-ff="channel_id">' + opts + '</select></div>' +
    '<div><label class="l">LMR username</label><input data-ff="lmr_username" value="' + esc(f.lmr_username || '') + '"></div>' +
    '<div><label class="l">LMR password</label><input data-ff="lmr_password" type="password" placeholder="unchanged if blank"></div>' +
    '<div><label class="l">Zello inject user</label><input data-ff="zello_username" value="' + esc(f.zello_username || '') + '"></div>' +
    '<div><label class="l">Zello password</label><input data-ff="zello_password" type="password" placeholder="unchanged if blank"></div>' +
    '<div><label class="l">Zello mesh ch</label><input data-ff="zello_mesh_channel" type="number" value="' + (f.zello_mesh_channel || '') + '" placeholder="150-199"></div></div></div>';
}

function renderDigRoutes() {
  const routes = (cfg.digital && cfg.digital.routes) || [];
  $('digRoutes').innerHTML = routes.length ? routes.map((r, i) =>
    '<div class="chn" data-dri="' + i + '"><div class="g">' +
    '<div><label class="l">Talkgroup</label><input data-dr="talkgroup" value="' + esc(r.talkgroup || '') + '" placeholder="1"></div>' +
    '<div><label class="l">Channel</label><select data-dr="channel_id">' +
    (cfg.channels || []).map((c) => '<option value="' + esc(c.id) + '" ' + (c.id === r.channel_id ? 'selected' : '') + '>' + esc(c.name) + '</option>').join('') +
    '</select></div>' +
    '<div><label class="l">Label</label><input data-dr="label" value="' + esc(r.label || '') + '"></div></div>' +
    '<div class="row"><button type="button" class="s" data-rm-droute="' + i + '">Remove</button></div></div>'
  ).join('') : '<p class="hint">No routes yet.</p>';
}

function bindEditorInputs(root) {
  (root || document).querySelectorAll('input,select,textarea').forEach((el) => {
    if (el.closest('#viewLive')) return;
    if (el.dataset.bound) return;
    el.dataset.bound = '1';
    el.addEventListener('input', markDirty);
    el.addEventListener('change', markDirty);
  });
}

function renderEditors() {
  if (!cfg) return;
  if (!cfg.sdr) cfg.sdr = {};
  if (!cfg.sdr.devices || !cfg.sdr.devices.length) {
    cfg.sdr.devices = [{ id: '0', label: 'Primary', mode: cfg.sdr.mode || 'rtl', center_mhz: cfg.sdr.primary_center_mhz || 154, gain: cfg.sdr.gain || 32.8 }];
  }
  if (!cfg.systems) cfg.systems = [];
  if (!cfg.receivers) cfg.receivers = [];

  $('listen').value = cfg.status_listen || '';
  $('opus_hz').value = cfg.opus_hz || 16000;
  $('preroll').value = cfg.preroll_ms || 250;
  $('hang').value = cfg.hang_ms || 1000;
  $('ui_title').value = cfg.ui_title || '';
  $('min_volts').value = cfg.power_min_volts || 4.8;
  $('min_amps').value = cfg.power_min_amps || 2.5;
  $('htitle').textContent = (cfg.ui_title || 'MeshRelay Feeder');
  document.title = (cfg.ui_title || 'MeshRelay Feeder');
  $('con_pw').placeholder = cfg.console_password_set ? 'set — leave blank to keep' : 'set a console password';

  const useV2 = cfg.receivers.length > 0;
  $('rxEditors').innerHTML = useV2 ? cfg.receivers.map((r, i) => receiverCard(r, i)).join('') : '';
  $('sdrEditors').innerHTML = useV2 ? '<p class="hint">Legacy per-stick tuning (used when receivers list is empty):</p>' + presentDevices().map((d) => sdrCard(d)).join('')
    : (presentDevices().length ? presentDevices().map((d) => sdrCard(d)).join('') : '<p class="hint">No SDR on USB.</p>');
  $('s_rx').textContent = useV2 ? cfg.receivers.length + ' receivers' : presentDevices().length + ' on USB';

  $('sysEditors').innerHTML = (cfg.systems || []).map((s, i) => systemCard(s, i)).join('') || '<p class="hint">No digital systems defined.</p>';
  $('s_sysdig').textContent = (cfg.systems || []).length + ' systems';

  $('chEditors').innerHTML = (cfg.channels || []).map((c, i) => channelCard(c, i)).join('');
  $('srvEditors').innerHTML = (cfg.servers || []).map((s, i) => serverCard(s, i)).join('') || '<p class="hint">No servers yet.</p>';

  const withLogo = (cfg.channels || []).filter((c) => c._logo).length;
  $('s_brand').textContent = (cfg.ui_title || 'MeshRelay Feeder') + (withLogo ? ' · ' + withLogo + ' logo' + (withLogo === 1 ? '' : 's') : '');
  $('logoEditors').innerHTML = (cfg.channels || []).map((c) => logoRow(c)).join('') || '<p class="hint">Add a channel before attaching logos.</p>';
  $('s_ch').textContent = (cfg.channels || []).filter((c) => c.enabled).length + ' enabled';
  $('s_srv').textContent = (cfg.servers || []).filter((s) => s.host).length + ' connected configs';

  if (!cfg.digital) cfg.digital = { enabled: false, audio_host: '127.0.0.1', audio_port: 29502, routes: [] };
  if (!cfg.sdrtrunk) cfg.sdrtrunk = { enabled: false, auto_start: false, data_dir: '/var/lib/meshrelay-feeder' };
  if (!cfg.tak) cfg.tak = { enabled: false, port: 8089, allowlist: [] };

  $('dig_en').checked = !!cfg.digital.enabled;
  $('dig_host').value = cfg.digital.audio_host || '127.0.0.1';
  $('dig_port').value = cfg.digital.audio_port || 29502;
  $('st_en').checked = !!cfg.sdrtrunk.enabled;
  $('st_auto').checked = !!cfg.sdrtrunk.auto_start;
  $('tak_en').checked = !!cfg.tak.enabled;
  $('tak_host').value = cfg.tak.host || '';
  $('tak_port').value = cfg.tak.port || 8089;
  $('tak_cert').value = cfg.tak.cert_file || '';
  $('tak_key').value = cfg.tak.key_file || '';
  $('tak_ca').value = cfg.tak.ca_file || '';
  $('tak_cs').value = cfg.tak.callsign || '';
  $('tak_allow').value = (cfg.tak.allowlist || []).join(',');
  $('tak_insec').checked = !!cfg.tak.insecure_skip_verify;

  renderDigRoutes();
  refreshLogos();
  bindEditorInputs($('viewSetup'));
}

function bindEditorDelegation() {
  $('chEditors')?.addEventListener('click', (e) => {
    const rm = e.target.closest('[data-rm-ch]');
    if (rm) { readEditorsIntoCfg(); cfg.channels.splice(Number(rm.dataset.rmCh), 1); markDirty(); renderEditors(); }
  });
  $('srvEditors')?.addEventListener('click', (e) => {
    const si = e.target.closest('[data-si]');
    if (!si) return;
    const idx = Number(si.dataset.si);
    if (e.target.closest('[data-rm-srv]')) {
      if (!confirm('Remove this MeshRelay server and all its feeds?')) return;
      readEditorsIntoCfg();
      cfg.servers.splice(idx, 1);
      markDirty();
      renderEditors();
    }
    const af = e.target.closest('[data-add-feed]');
    if (af) { addFeed(idx); }
  });
  $('digRoutes')?.addEventListener('click', (e) => {
    const b = e.target.closest('[data-rm-droute]');
    if (!b) return;
    cfg.digital.routes.splice(Number(b.dataset.rmDroute), 1);
    markDirty();
    renderDigRoutes();
    bindEditorInputs($('digRoutes'));
  });
  $('rxEditors')?.addEventListener('click', (e) => {
    const b = e.target.closest('[data-rm-rx]');
    if (!b) return;
    cfg.receivers.splice(Number(b.dataset.rmRx), 1);
    markDirty();
    renderEditors();
  });
  $('sysEditors')?.addEventListener('click', (e) => {
    const b = e.target.closest('[data-rm-sys]');
    if (!b) return;
    cfg.systems.splice(Number(b.dataset.rmSys), 1);
    markDirty();
    renderEditors();
  });
}

function readEditors() {
  readEditorsIntoCfg();
  return JSON.parse(JSON.stringify(cfg));
}

function readEditorsIntoCfg() {
  cfg.status_listen = $('listen').value.trim();
  cfg.opus_hz = num($('opus_hz').value);
  cfg.preroll_ms = num($('preroll').value);
  cfg.hang_ms = num($('hang').value);
  cfg.ui_title = $('ui_title').value.trim();
  cfg.power_min_volts = num($('min_volts').value) || 4.8;
  cfg.power_min_amps = num($('min_amps').value) || 2.5;
  const pw = $('con_pw').value;
  if (pw) cfg.console_password = pw;
  else delete cfg.console_password;

  const merged = ((cfg.sdr && cfg.sdr.devices) || []).map((d) => ({ ...d }));
  const byId = {};
  merged.forEach((d, i) => { byId[String(d.id)] = i; });
  [...document.querySelectorAll('#sdrEditors .chn[data-dev-id]')].forEach((card) => {
    const get = (f) => { const el = card.querySelector('[data-df="' + f + '"]'); return el ? el.value : ''; };
    const id = get('id') || card.dataset.devId;
    const row = { id, label: get('label'), serial: get('serial'), mode: get('mode') || 'rtl', center_mhz: num(get('center_mhz')), gain: num(get('gain')) };
    if (byId[id] != null) merged[byId[id]] = row;
    else merged.push(row);
  });
  cfg.sdr = { mode: 'rtl', devices: merged };
  if (cfg.sdr.devices[0]) {
    cfg.sdr.mode = cfg.sdr.devices[0].mode || 'rtl';
    cfg.sdr.primary_center_mhz = cfg.sdr.devices[0].center_mhz;
    cfg.sdr.gain = cfg.sdr.devices[0].gain;
  }
  if (cfg.sdr.devices[1]) cfg.sdr.secondary_center_mhz = cfg.sdr.devices[1].center_mhz;

  cfg.receivers = [...document.querySelectorAll('#rxEditors .chn[data-rxi]')].map((card) => {
    const get = (f) => { const el = card.querySelector('[data-rf="' + f + '"]'); return el ? el.value : ''; };
    return {
      serial: get('serial'), label: get('label'), profile: get('profile') || 'rtlsdr', role: get('role'),
      center_mhz: num(get('center_mhz')), gain: num(get('gain'))
    };
  });

  cfg.systems = [...document.querySelectorAll('#sysEditors .chn[data-syi]')].map((card) => {
    const get = (f) => { const el = card.querySelector('[data-yf="' + f + '"]'); return el ? el.value : ''; };
    const freqs = (get('freqs') || '').split(/[\s,;]+/).map((s) => num(s.trim())).filter((n) => n > 0);
    return { id: get('id'), name: get('name'), protocol: get('protocol') || 'dmr', kind: get('kind') || 'trunked', frequencies_mhz: freqs };
  });

  cfg.channels = [...document.querySelectorAll('#chEditors .chn[data-i]')].map((card) => {
    const get = (f) => {
      const el = card.querySelector('[data-f="' + f + '"]');
      if (!el) return null;
      if (el.type === 'checkbox') return el.checked;
      return el.value;
    };
    const lat = get('lat'), lon = get('lon');
    const did = get('device_id') || '0';
    return {
      id: get('id'), name: get('name'), frequency_mhz: num(get('frequency_mhz')), mode: 'NFM',
      tone_type: get('tone_type'), tone_hz: num(get('tone_hz')), dcs_code: get('dcs_code'),
      pcm_listen: get('pcm_listen'), pcm_rate: 16000, device_id: did, device_index: num(did) || 0,
      enabled: !!get('enabled'), needs_second_dongle: !!get('needs_second_dongle'), digital: !!get('digital'),
      system_id: get('system_id') || '', talkgroup: get('talkgroup') || '',
      lat: lat === '' || lat == null ? null : num(lat),
      lon: lon === '' || lon == null ? null : num(lon),
      address: get('address') || ''
    };
  });

  const digRoutes = [...document.querySelectorAll('#digRoutes .chn[data-dri]')].map((card) => {
    const get = (f) => { const el = card.querySelector('[data-dr="' + f + '"]'); return el ? el.value : ''; };
    return { talkgroup: get('talkgroup'), channel_id: get('channel_id'), label: get('label') };
  });
  cfg.digital = {
    enabled: !!$('dig_en').checked,
    audio_host: ($('dig_host').value || '127.0.0.1').trim(),
    audio_port: num($('dig_port').value) || 29502,
    routes: digRoutes
  };
  cfg.sdrtrunk = {
    enabled: !!$('st_en').checked,
    auto_start: !!$('st_auto').checked,
    data_dir: (cfg.sdrtrunk && cfg.sdrtrunk.data_dir) || '/var/lib/meshrelay-feeder'
  };
  const allow = ($('tak_allow').value || '').split(/[\s,;]+/).map((s) => s.trim()).filter(Boolean);
  cfg.tak = {
    enabled: !!$('tak_en').checked,
    host: ($('tak_host').value || '').trim(),
    port: num($('tak_port').value) || 8089,
    cert_file: ($('tak_cert').value || '').trim(),
    key_file: ($('tak_key').value || '').trim(),
    ca_file: ($('tak_ca').value || '').trim(),
    callsign: ($('tak_cs').value || '').trim(),
    allowlist: allow,
    insecure_skip_verify: !!$('tak_insec').checked,
    system_id: (cfg.tak && cfg.tak.system_id) || 'elizabethton'
  };

  cfg.servers = [...document.querySelectorAll('#srvEditors .chn[data-si]')].map((card) => {
    const get = (f) => { const el = card.querySelector(':scope > .g [data-sf="' + f + '"]'); return el ? el.value : ''; };
    const feeds = [...card.querySelectorAll('.chn[data-fi]')].map((fr) => {
      const gf = (f) => { const el = fr.querySelector('[data-ff="' + f + '"]'); return el ? el.value : ''; };
      const zch = gf('zello_mesh_channel');
      return {
        channel_id: gf('channel_id'), lmr_username: gf('lmr_username'), lmr_password: gf('lmr_password'),
        zello_username: gf('zello_username'), zello_password: gf('zello_password'),
        zello_mesh_channel: zch ? num(zch) : 0
      };
    });
    return { id: get('id'), host: get('host'), port: num(get('port')) || 5000, agency: get('agency'), spk: get('spk'), feeds };
  });
}

function addServer() {
  readEditorsIntoCfg();
  cfg.servers = cfg.servers || [];
  cfg.servers.push({ id: 'server' + (cfg.servers.length + 1), host: '', port: 5000, agency: '', feeds: [] });
  markDirty();
  renderEditors();
}

function addFeed(si) {
  readEditorsIntoCfg();
  const ch = (cfg.channels || [])[0];
  cfg.servers[si].feeds = cfg.servers[si].feeds || [];
  cfg.servers[si].feeds.push({ channel_id: ch ? ch.id : '', lmr_username: '', lmr_password: '' });
  markDirty();
  renderEditors();
}

function addChannel() {
  readEditorsIntoCfg();
  cfg.channels = cfg.channels || [];
  const n = cfg.channels.length + 1;
  cfg.channels.push({
    id: 'ch' + n, name: 'Channel ' + n, frequency_mhz: 0, tone_type: 'ctcss', enabled: true,
    pcm_listen: '', device_id: '0', device_index: 0, mode: 'NFM', pcm_rate: 16000
  });
  markDirty();
  renderEditors();
}

function addDigRoute() {
  readEditorsIntoCfg();
  if (!cfg.digital) cfg.digital = { routes: [] };
  cfg.digital.routes = cfg.digital.routes || [];
  const dig = (cfg.channels || []).find((c) => c.digital);
  cfg.digital.routes.push({ talkgroup: '1', channel_id: dig ? dig.id : (cfg.channels[0] && cfg.channels[0].id) || '', label: '' });
  markDirty();
  renderDigRoutes();
  bindEditorInputs($('digRoutes'));
}

function addSystem() {
  readEditorsIntoCfg();
  cfg.systems = cfg.systems || [];
  cfg.systems.push({ id: 'sys' + (cfg.systems.length + 1), name: '', protocol: 'dmr', kind: 'trunked', frequencies_mhz: [] });
  markDirty();
  renderEditors();
}

async function fetchCfg() {
  cfg = await api('/api/config');
}

async function reloadCfg() {
  await fetchCfg();
  clearDirty();
  renderEditors();
}

async function pollUntilStatus() {
  const deadline = Date.now() + 120000;
  while (Date.now() < deadline) {
    try {
      const r = await fetch('/api/status');
      if (r.ok) return true;
    } catch { /* still down */ }
    await new Promise((res) => setTimeout(res, 800));
  }
  return false;
}

async function saveCfg() {
  try {
    const body = readEditors();
    const j = await api('/api/config', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    toast(j.message || 'saved');
    $('restartOverlay').classList.remove('hide');
    const ok = await pollUntilStatus();
    if (!ok) toast('Restart is taking longer than expected — refresh manually.');
    clearDirty();
    await fetchCfg();
    renderEditors();
    await refreshStatus();
    await loadPlanPreview();
  } catch (e) {
    toast(String(e.message || e));
  } finally {
    $('restartOverlay')?.classList.add('hide');
  }
}

async function refreshStatus() {
  try {
    const [st, sys] = await Promise.all([
      api('/api/status', { timeoutMs: 15000 }),
      api('/api/system', { timeoutMs: 15000 })
    ]);
    lastStatus = st;
    lastSys = sys;
    $('hver').textContent = sys.version || 'dev';
    const usbKey = JSON.stringify(sys.sdr_usb || []);
    const usbChanged = usbKey !== JSON.stringify(lastUSB || []);
    lastUSB = sys.sdr_usb || [];
    renderLiveMetrics(st, sys);
    renderChannelTable(st);
    renderAttention(st, sys);
    updateHeader(st, sys);
    renderDigitalStatus(st.digital, st.sdrtrunk, st.tak);
    if (usbChanged && !dirty) {
      syncDevicesFromUSB();
      renderEditors();
    }
    $('sdrPresent').textContent = lastUSB.length
      ? ('On USB now: ' + lastUSB.map((d) => '#' + d.index + ' ' + d.name).join(' · '))
      : 'No RTL/Airspy seen in lsusb';

    const tCls = sys.temp_status === 'hot' ? 'bad' : (sys.temp_status === 'warm' ? 'warn' : (sys.temp_status === 'normal' ? 'ok' : ''));
    const tSub = sys.temp_status === 'normal' ? 'in range' : (sys.temp_status === 'warm' ? 'warm' : (sys.temp_status === 'hot' ? 'above range' : 'CPU'));
    const pCls = sys.power_status === 'low' ? 'bad' : (sys.power_status === 'warn' ? 'warn' : (sys.power_status === 'ok' ? 'ok' : ''));
    let pVal = '—';
    if (sys.volts_known && sys.amps_known) pVal = sys.volts.toFixed(2) + ' V · ' + sys.amps.toFixed(2) + ' A';
    else if (sys.volts_known) pVal = sys.volts.toFixed(2) + ' V';
    else if (sys.amps_known) pVal = sys.amps.toFixed(2) + ' A';
    else if (sys.power_status === 'ok') pVal = 'stable';
    else if (sys.power_status === 'low') pVal = 'low';
    const pSub = sys.power_status === 'ok' ? 'enough power' : (sys.power_status === 'low' ? 'below minimum' : (sys.power_status === 'warn' ? 'was low' : 'no meter'));
    if ($('sysMet')) {
      $('sysMet').innerHTML =
        tile('', 'Host', sys.hostname || '—', (sys.os || '') + '/' + (sys.arch || '')) +
        tile(tCls, 'Temp', sys.temp_f ? sys.temp_f.toFixed(1) + ' °F' : '—', tSub, tempBar(sys.temp_f)) +
        tile(pCls, 'Supply', pVal, pSub) +
        tile('', 'Disk', sys.disk_free_gb ? sys.disk_free_gb.toFixed(1) + ' GB free' : '—', sys.disk_total_gb ? sys.disk_total_gb.toFixed(1) + ' GB total' : '');
    }
    if ($('pwrMsg')) $('pwrMsg').textContent = sys.power_detail || '';
    if ($('pwrAdvice')) $('pwrAdvice').textContent = sys.power_advice || '';
    if ($('s_sys')) $('s_sys').textContent = sys.version || '';
    if (sys.update_available) {
      $('updBanner').className = 'upd';
      $('updBanner').textContent = 'Update available: ' + sys.local_rev + ' → ' + sys.remote_rev;
      $('updBanner').classList.remove('hide');
    } else if ($('updBanner')) $('updBanner').classList.add('hide');
  } catch (e) {
    const msg = String(e && e.message || e || 'status failed');
    if ($('chTable') && !$('chTable').innerHTML) {
      $('chTable').innerHTML = '<p class="hint">Waiting for feeder status… (' + esc(msg) + ')</p>';
    }
    if ($('hstate')) $('hstate').textContent = 'status lag';
    if ($('hdot')) $('hdot').className = 'dot warn';
  }
}

async function refreshLogos() {
  try {
    const logos = await api('/api/logos');
    const mt = {};
    (logos || []).forEach((l) => { mt[l.channel_id] = l.mtime || 1; });
    (cfg.channels || []).forEach((c) => { c._logo = mt[c.id] || 0; });
    const ordered = (cfg.channels || []).filter((c) => c._logo);
    $('brandLogos').innerHTML = ordered.map((c) => '<img alt="" src="/api/logo?channel=' + encodeURIComponent(c.id) + '&v=' + c._logo + '">').join('');
    if ($('logoEditors')) $('logoEditors').innerHTML = (cfg.channels || []).map((c) => logoRow(c)).join('');
    const n = ordered.length;
    if ($('s_brand')) $('s_brand').textContent = (cfg.ui_title || 'MeshRelay Feeder') + (n ? ' · ' + n + ' logo' + (n === 1 ? '' : 's') : '');
    document.querySelectorAll('[data-logo-file]').forEach((el) => {
      el.onchange = async () => {
        const file = el.files && el.files[0];
        if (!file) return;
        try {
          await api('/api/logo?channel=' + encodeURIComponent(el.dataset.logoFile), { method: 'POST', headers: { 'Content-Type': file.type || 'application/octet-stream' }, body: file });
          toast('Logo saved');
          await refreshLogos();
        } catch (e) { toast(String(e.message || e)); }
      };
    });
    document.querySelectorAll('[data-logo-del]').forEach((el) => {
      el.onclick = async () => {
        try {
          await api('/api/logo?channel=' + encodeURIComponent(el.dataset.logoDel), { method: 'DELETE' });
          toast('Logo removed');
          await refreshLogos();
        } catch (e) { toast(String(e.message || e)); }
      };
    });
  } catch { /* optional */ }
}

async function boot() {
  initNav();
  bindCollapsibles();
  window.addEventListener('beforeunload', (e) => {
    if (dirty) { e.preventDefault(); e.returnValue = ''; }
  });
  $('addServer')?.addEventListener('click', addServer);
  $('addChannel')?.addEventListener('click', addChannel);
  $('addDigRoute')?.addEventListener('click', addDigRoute);
  $('addSystem')?.addEventListener('click', addSystem);
  $('discardCfg')?.addEventListener('click', () => reloadCfg());
  $('saveCfg')?.addEventListener('click', () => saveCfg());
  $('sdrStart')?.addEventListener('click', async () => {
    try {
      await api('/api/sdrtrunk/start', { method: 'POST' });
      toast('decoder start requested');
      setTimeout(refreshStatus, 1500);
    } catch (e) { toast(String(e.message || e)); }
  });
  $('sdrStop')?.addEventListener('click', async () => {
    if (!confirm('Stop the SDRTrunk decoder?')) return;
    try {
      await api('/api/sdrtrunk/stop', { method: 'POST' });
      toast('decoder stop requested');
      setTimeout(refreshStatus, 1500);
    } catch (e) { toast(String(e.message || e)); }
  });
  $('checkUpdate')?.addEventListener('click', async () => {
    try {
      const j = await api('/api/update/check', { method: 'POST' });
      $('updMsg').textContent = j.message;
      toast(j.message);
    } catch (e) { toast(String(e.message || e)); }
  });
  $('installUpdate')?.addEventListener('click', async () => {
    if (!confirm('Install the available update? The feeder will restart.')) return;
    try {
      const j = await api('/api/update/install', { method: 'POST' });
      $('updMsg').textContent = j.message;
      toast(j.message);
    } catch (e) { toast(String(e.message || e)); }
  });
  $('restartSvc')?.addEventListener('click', async () => {
    if (!confirm('Restart rtl_airband and meshrelay-feeder?')) return;
    $('restartOverlay').classList.remove('hide');
    try {
      try {
        const j = await api('/api/restart', { method: 'POST' });
        toast(j.message || 'restarting');
      } catch { /* connection drop during restart is expected */ }
      const ok = await pollUntilStatus();
      if (!ok) toast('Restart is taking longer than expected — refresh manually.');
      await refreshStatus();
    } catch (e) {
      toast(String(e.message || e));
    } finally {
      $('restartOverlay')?.classList.add('hide');
    }
  });

  bindEditorDelegation();
  await fetchCfg();
  renderEditors();
  await refreshLogos();
  await loadPlanPreview();
  await refreshStatus();
  statusTimer = setInterval(refreshStatus, 2000);
  window.addEventListener('resize', () => {
    if (lastStatus) paintWaterfall(lastStatus.channels || []);
  });
}

boot();