'use strict';
const $ = (s, el = document) => el.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const CTX = [2048, 4096, 8192, 16384, 24576, 32768, 49152, 65536, 98304, 131072, 196608, 262144, 524288, 1048576];
const fmtCtx = n => n >= 1048576 ? +(n / 1048576).toFixed(1) + 'M' : Math.round(n / 1024) + 'k';
const f1 = n => (n == null || isNaN(n)) ? '–' : n.toFixed(1);
const store = {
  load() { try { return JSON.parse(localStorage.getItem('fitcheck') || '{}'); } catch { return {}; } },
  save() { localStorage.setItem('fitcheck', JSON.stringify({custom: S.custom, profiles: S.userProfiles, hwName: S.hw.name, items: S.items, tuning: S.tuning, bench: S.bench})); }
};
const S = {tab: 'estimator', data: null, hw: null, items: [], tuning: null, custom: [], userProfiles: [], bench: [], results: [], matrix: null, matrixKey: '', compare: new Set(),
  mx: {ctx: 8192, slots: 1, kv: 'f16', kind: '', q: '', gpuMask: null, vision: false}, cat: {q: '', ab: '', kind: ''}, hfDraft: '', importNotes: []};

async function api(path, body) {
  const r = await fetch(path, body ? {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)} : {});
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}
const allModels = () => [...S.data.models, ...S.custom];
const modelById = id => allModels().find(m => m.id === id);
const gpuById = id => S.data.gpus.find(g => g.id === id);
const allProfiles = () => [...S.data.profiles, ...S.userProfiles];
const isCustom = id => S.custom.some(m => m.id === id);
const newItem = (id = 'qwen3.6-27b', quant = 'Q4_K_M') => ({model_id: id, quant, ctx_total: 8192, slots: 1, kv_type: 'f16', gpu_mask: S.hw.gpus.map(() => true), split: null, vision: false, fill_ctx: 0});
const reqItem = it => { const o = {...it, gpu_mask: it.gpu_mask.length === S.hw.gpus.length ? it.gpu_mask : S.hw.gpus.map(() => true)}; if (isCustom(it.model_id)) o.model = modelById(it.model_id); if (it.split && it.split.some(x => !x)) o.split = null; return o; };

async function init() {
  S.data = await api('/api/data');
  const saved = store.load();
  S.custom = saved.custom || []; S.userProfiles = saved.profiles || []; S.bench = saved.bench || S.data.benchmarks;
  S.tuning = {...S.data.tuning, ...(saved.tuning || {})};
  S.hw = structuredClone(allProfiles().find(p => p.name === saved.hwName) || allProfiles()[0]);
  S.items = saved.items && saved.items.length ? saved.items : [newItem()];
  S.items.forEach(it => { if (!modelById(it.model_id)) it.model_id = S.data.models[0].id; });
  $('#nav').innerHTML = [['estimator', 'Estimator'], ['matrix', 'What fits'], ['catalog', 'Models'], ['hardware', 'Hardware'], ['calibrate', 'Calibrate']]
    .map(([k, l]) => `<button data-tab="${k}">${l}</button>`).join('');
  $('#nav').onclick = e => { const t = e.target.dataset.tab; if (t) { S.tab = t; render(); } };
  render();
}
function render() {
  document.querySelectorAll('#nav button').forEach(b => b.classList.toggle('on', b.dataset.tab === S.tab));
  ({estimator: renderEstimator, matrix: renderMatrix, catalog: renderCatalog, hardware: renderHardware, calibrate: renderCalibrate})[S.tab]();
  store.save();
}
const opts = (list, sel, f) => list.map(x => `<option value="${esc(f.v(x))}" ${f.v(x) === sel ? 'selected' : ''}>${esc(f.l(x))}</option>`).join('');
const modelOpts = sel => { const groups = {}; allModels().forEach(m => (groups[m.family] ||= []).push(m));
  return Object.entries(groups).map(([g, ms]) => `<optgroup label="${esc(g)}">${opts(ms, sel, {v: m => m.id, l: m => `${m.name} (${m.params_b}B)`})}</optgroup>`).join(''); };
const hwSelect = () => `<label>Hardware</label><select id="hwsel">${opts(allProfiles(), S.hw.name, {v: p => p.name, l: p => p.name})}</select>`;
function bindHw() { const el = $('#hwsel'); if (el) el.onchange = () => { S.hw = structuredClone(allProfiles().find(p => p.name === el.value)); S.items.forEach(i => i.gpu_mask = S.hw.gpus.map(() => true)); S.mx.gpuMask = null; render(); }; }
const gpuName = (gi) => gi.label || gi.name || gpuById(gi.gpu_id)?.name || gi.gpu_id;

/* ---------- charts ---------- */
const COL = {weights: 'var(--w)', kv: 'var(--kv)', compute: 'var(--cmp)', other: 'var(--oth)', prev: 'var(--prev)'};
const legend = () => `<div class="legend">${[['weights', 'Weights'], ['kv', 'KV cache'], ['compute', 'Compute buffers'], ['other', 'CUDA + vision'], ['prev', 'Other loaded models']].map(([k, l]) => `<span><i style="background:${COL[k]}"></i>${l}</span>`).join('')}</div>`;
function deviceChart(devs) {
  const W = 640, rowH = 34, lw = 120, bw = W - lw - 110, max = Math.max(...devs.map(d => Math.max(d.cap_gb, d.used_gb)), 1);
  let y = 6, out = '';
  devs.forEach(d => {
    const sc = bw / max; let x = lw;
    const segs = [['prev', d.prev_gb], ['weights', d.weights_gb], ['kv', d.kv_gb], ['compute', d.compute_gb], ['other', d.other_gb]];
    out += `<text x="0" y="${y + 15}" style="fill:var(--text)">${esc(d.name)}${d.layers ? ` · ${d.layers} L` : ''}</text><rect x="${lw}" y="${y}" width="${d.cap_gb * sc}" height="22" rx="4" fill="var(--panel2)" stroke="var(--line)"/>`;
    segs.forEach(([k, v]) => { if (v > 0) { out += `<rect x="${x}" y="${y}" width="${v * sc}" height="22" fill="${COL[k]}"><title>${k}: ${f1(v)} GB</title></rect>`; x += v * sc; } });
    const over = d.used_gb > d.cap_gb + 1e-6;
    out += `<text x="${lw + Math.max(d.cap_gb, d.used_gb) * sc + 8}" y="${y + 15}" style="fill:${over ? 'var(--no)' : 'var(--text)'}">${f1(d.used_gb)} / ${f1(d.cap_gb)} GB</text>`;
    y += rowH;
  });
  return `<svg viewBox="0 0 ${W} ${y}" width="100%">${out}</svg>`;
}
function curveChart(r, cur) {
  const pts = r.curve || []; if (pts.length < 2) return '';
  const W = 640, H = 200, L = 40, B = 24, cap = r.devices.filter(d => d.index >= 0).reduce((a, d) => a + d.cap_gb, 0);
  const ymax = Math.max(cap, ...pts.map(p => p.total_gb)) * 1.08, x0 = Math.log2(pts[0].ctx), x1 = Math.log2(pts.at(-1).ctx);
  const X = c => L + (Math.log2(c) - x0) / (x1 - x0) * (W - L - 10), Y = v => H - B - v / ymax * (H - B - 8);
  let o = `<line x1="${L}" x2="${W - 10}" y1="${Y(cap)}" y2="${Y(cap)}" stroke="var(--fits)" stroke-dasharray="5 4"/><text x="${L + 4}" y="${Y(cap) - 4}" style="fill:var(--fits)">VRAM ${f1(cap)} GB</text>`;
  o += `<polyline fill="none" stroke="var(--accent)" stroke-width="2" points="${pts.map(p => `${X(p.ctx)},${Y(p.total_gb)}`).join(' ')}"/>`;
  pts.forEach(p => o += `<circle cx="${X(p.ctx)}" cy="${Y(p.total_gb)}" r="3" fill="${p.fits ? 'var(--fits)' : 'var(--offload)'}"><title>${fmtCtx(p.ctx)}: ${f1(p.total_gb)} GB</title></circle><text x="${X(p.ctx)}" y="${H - 8}" text-anchor="middle">${fmtCtx(p.ctx)}</text>`);
  for (let v = 0; v <= ymax; v += Math.max(4, Math.ceil(ymax / 5 / 4) * 4)) o += `<text x="${L - 6}" y="${Y(v) + 4}" text-anchor="end">${v}</text>`;
  const cx = Math.min(Math.max(cur, pts[0].ctx), pts.at(-1).ctx);
  o += `<line x1="${X(cx)}" x2="${X(cx)}" y1="8" y2="${H - B}" stroke="var(--text)" stroke-opacity=".35"/>`;
  return `<svg viewBox="0 0 ${W} ${H}" width="100%">${o}</svg><div class="note">Total memory vs context size (green dot = all in VRAM). Line marks your setting.</div>`;
}
function barChart(rows, unit) {
  const W = 640, H = 190, B = 34, mx = Math.max(...rows.map(r => r.v), 1), bw = (W - 20) / rows.length;
  let o = '';
  rows.forEach((r, i) => { const h = r.v / mx * (H - B - 16), x = 10 + i * bw;
    o += `<rect x="${x + 3}" y="${H - B - h}" width="${bw - 6}" height="${h}" rx="3" fill="${r.color}" opacity="${r.sel ? 1 : .75}" ${r.sel ? 'stroke="var(--text)"' : ''}><title>${esc(r.tip)}</title></rect>`;
    o += `<text x="${x + bw / 2}" y="${H - B - h - 4}" text-anchor="middle" style="fill:var(--text)">${r.v ? r.v.toFixed(0) : ''}</text><text x="${x + bw / 2}" y="${H - 18}" text-anchor="middle">${esc(r.label)}</text><text x="${x + bw / 2}" y="${H - 6}" text-anchor="middle">${esc(r.sub || '')}</text>`; });
  return `<svg viewBox="0 0 ${W} ${H}" width="100%">${o}</svg><div class="note">${unit}</div>`;
}
const vcol = v => v === 'fits' ? 'var(--fits)' : v === 'offload' ? 'var(--offload)' : 'var(--no)';

/* ---------- estimator ---------- */
function itemCard(it, i) {
  const m = modelById(it.model_id), ci = CTX.reduce((b, c, k) => Math.abs(c - it.ctx_total) < Math.abs(CTX[b] - it.ctx_total) ? k : b, 0);
  const q = S.data.quants.find(x => x.name === it.quant);
  return `<div class="item" data-i="${i}"><div class="hd"><span>${i === 0 ? 'Model' : 'Also loaded'}</span>${S.items.length > 1 ? `<button class="x" data-act="rm">✕</button>` : ''}</div>
  <label>Model</label><select data-f="model_id">${modelOpts(it.model_id)}</select>
  <label>Quantization · ${f1(m.params_b * q.bpw / 8)} GB weights</label><select data-f="quant">${opts(S.data.quants, it.quant, {v: x => x.name, l: x => `${x.name} (${x.bpw} bpw)`})}</select>
  <label>Context (-c total): <b>${fmtCtx(it.ctx_total)}</b>${m.max_ctx && it.ctx_total > m.max_ctx ? ' <span class="warn">above the model max</span>' : ''}</label><input type="range" min="0" max="${CTX.length - 1}" value="${ci}" data-f="ctx">
  <div class="row"><div><label>Parallel slots (-np)</label><input type="number" min="1" max="64" value="${it.slots}" data-f="slots"></div>
  <div><label>KV cache type</label><select data-f="kv_type">${['f16', 'q8_0', 'q4_0'].map(k => `<option ${k === it.kv_type ? 'selected' : ''}>${k}</option>`).join('')}</select></div></div>
  <label>GPUs to use${S.hw.gpus.length > 1 ? ' · layer split (blank = by free VRAM)' : ''}</label>
  ${S.hw.gpus.map((g, gi) => `<div class="row"><label style="margin:0;display:flex;gap:6px;align-items:center;color:var(--text)"><input type="checkbox" data-f="mask" data-g="${gi}" ${it.gpu_mask[gi] !== false ? 'checked' : ''}>${esc(gpuName(g))}</label>${S.hw.gpus.length > 1 ? `<input class="auto" style="width:70px" type="number" min="0" placeholder="auto" data-f="split" data-g="${gi}" value="${it.split?.[gi] || ''}">` : ''}</div>`).join('')}
  ${m.vision_gb ? `<label style="display:flex;gap:6px;align-items:center;color:var(--text)"><input type="checkbox" data-f="vision" ${it.vision ? 'checked' : ''}>Load vision projector (+${f1(m.vision_gb)} GB)</label>` : ''}
  </div>`;
}
function renderEstimator() {
  $('#main').innerHTML = `<div class="grid"><div><div class="card"><h3>Setup</h3>${hwSelect()}<div class="note">${S.hw.gpus.map(g => `${esc(gpuName(g))} ${f1((gpuById(g.gpu_id)?.vram_gb ?? g.vram_gb))} GB`).join(' + ')} · ${S.hw.ram_gb} GB RAM</div></div>
  <div id="items">${S.items.map(itemCard).join('')}</div><button class="ghost" data-act="add">+ Load another model alongside</button></div><div id="res"><div class="card">Calculating…</div></div></div>`;
  bindHw();
  const root = $('#items');
  root.oninput = root.onchange = e => {
    const el = e.target, f = el.dataset.f, i = +el.closest('.item').dataset.i, it = S.items[i]; if (!f) return;
    if (f === 'ctx') { it.ctx_total = CTX[+el.value]; el.closest('.item').querySelector('label b').textContent = fmtCtx(it.ctx_total); }
    else if (f === 'mask') it.gpu_mask[+el.dataset.g] = el.checked;
    else if (f === 'split') { it.split ||= S.hw.gpus.map(() => 0); it.split[+el.dataset.g] = +el.value || 0; }
    else if (f === 'vision') it.vision = el.checked;
    else if (f === 'slots') it.slots = Math.max(1, +el.value || 1);
    else it[f] = el.value;
    if (f === 'model_id' || f === 'quant') { render(); return; }
    clearTimeout(S.t); S.t = setTimeout(() => { store.save(); run(); }, 120);
  };
  $('#main').onclick = e => { const a = e.target.dataset.act; if (!a) return;
    if (a === 'add') S.items.push(newItem('qwen3-embedding-4b', 'Q8_0')); if (a === 'rm') S.items.splice(+e.target.closest('.item').dataset.i, 1); render(); };
  run();
}
async function run() {
  const box = $('#res'); if (!box) return;
  try {
    const out = await api('/api/estimate', {hardware: S.hw, items: S.items.map(reqItem), tuning: S.tuning});
    S.results = out.results;
    let sweep = '';
    try { sweep = await quantSweep(S.items[0]); } catch {}
    box.innerHTML = out.results.map((r, i) => resultCard(r, S.items[i])).join('') + sweep;
  } catch (e) { box.innerHTML = `<div class="card warn">${esc(e.message)}</div>`; }
}
function resultCard(r, it) {
  const m = modelById(it.model_id);
  return `<div class="card"><div class="row" style="margin-bottom:8px"><div><b style="font-size:16px">${esc(r.model_name)}</b> <span class="note">${esc(r.quant)} · ${fmtCtx(it.ctx_total)} ctx · ${it.slots} slot${it.slots > 1 ? 's' : ''}</span></div><div class="auto"><span class="badge ${r.verdict}">${{fits: 'FITS', offload: 'FITS WITH OFFLOAD', no: 'DOES NOT FIT'}[r.verdict]}</span></div></div>
  <div class="note" style="margin-bottom:10px">${esc(r.reason)}</div>
  <div style="margin-bottom:10px"><span class="stat"><b>${f1(r.total_gb)} GB</b><span>total memory</span></span><span class="stat"><b>${r.tg_tok_s ? f1(r.tg_tok_s) : '–'}</b><span>generation tok/s</span></span><span class="stat"><b>${r.pp_tok_s ? Math.round(r.pp_tok_s) : '–'}</b><span>prompt tok/s</span></span><span class="stat"><b>${f1(r.kv_per_token_kb)} KB</b><span>KV per token (full layers)</span></span><span class="stat"><b>${r.max_ctx_fit ? fmtCtx(r.max_ctx_fit) : '–'}</b><span>max context, all in VRAM</span></span></div>
  ${legend()}${deviceChart(r.devices)}${curveChart(r, it.ctx_total)}
  ${(r.notes || []).map(n => `<div class="note">• ${esc(n)}</div>`).join('')}${m.notes ? `<div class="note">• ${esc(m.notes)}</div>` : ''}</div>`;
}
async function matrixData(opt) {
  const key = JSON.stringify([opt, S.hw, S.custom, S.tuning]);
  if (S.matrixKey === key) return S.matrix;
  S.matrix = await api('/api/matrix', {hardware: S.hw, ctx_total: opt.ctx, slots: opt.slots, kv_type: opt.kv, vision: opt.vision, gpu_mask: opt.gpuMask, custom_models: S.custom, tuning: S.tuning}); S.matrixKey = key; return S.matrix;
}
async function quantSweep(it) {
  const d = await matrixData({ctx: it.ctx_total, slots: it.slots, kv: it.kv_type, vision: it.vision, gpuMask: it.gpu_mask});
  const row = d.rows.find(r => r.id === it.model_id); if (!row) return '';
  const rows = row.cells.map(c => ({label: c.quant, sub: f1(c.total_gb) + ' GB', v: c.tg, color: vcol(c.verdict), sel: c.quant === it.quant, tip: `${c.quant}: ${c.verdict}, ${f1(c.total_gb)} GB, ${f1(c.tg)} tok/s gen, ${Math.round(c.pp)} tok/s prompt`}));
  return `<div class="card"><h3>${esc(row.name)}: every quantization at this setup</h3>${barChart(rows, 'Generation tok/s. Green = fits in VRAM, amber = needs offload, red = does not fit. Hover for details.')}</div>`;
}

/* ---------- matrix ---------- */
async function renderMatrix() {
  const o = S.mx;
  $('#main').innerHTML = `<div class="card"><div class="row">${`<div>${hwSelect()}</div>`}<div><label>Context</label><select id="mxctx">${CTX.map(c => `<option value="${c}" ${c === o.ctx ? 'selected' : ''}>${fmtCtx(c)}</option>`).join('')}</select></div>
  <div><label>Slots</label><input id="mxslots" type="number" min="1" value="${o.slots}"></div><div><label>KV type</label><select id="mxkv">${['f16', 'q8_0', 'q4_0'].map(k => `<option ${k === o.kv ? 'selected' : ''}>${k}</option>`).join('')}</select></div>
  <div><label>Kind</label><select id="mxkind"><option value="">all</option>${['chat', 'coder', 'vision', 'embedding', 'reranker'].map(k => `<option ${k === o.kind ? 'selected' : ''}>${k}</option>`).join('')}</select></div><div><label>Filter</label><input id="mxq" value="${esc(o.q)}"></div></div>
  <div class="note">Every model at every quantization on the selected hardware (all GPUs). Cell = generation tok/s. ${legendInline()}</div></div><div class="card scroll" id="mxtab">Calculating…</div>`;
  bindHw();
  ['mxctx', 'mxslots', 'mxkv', 'mxkind', 'mxq'].forEach(id => $('#' + id).onchange = $('#' + id).oninput = () => { o.ctx = +$('#mxctx').value; o.slots = Math.max(1, +$('#mxslots').value || 1); o.kv = $('#mxkv').value; o.kind = $('#mxkind').value; o.q = $('#mxq').value; drawMatrix(); });
  drawMatrix();
}
const legendInline = () => `<span class="badge fits">fits</span> <span class="badge offload">offload</span> <span class="badge no">no</span>`;
async function drawMatrix() {
  const o = S.mx, box = $('#mxtab'); if (!box) return;
  const d = await matrixData({ctx: o.ctx, slots: o.slots, kv: o.kv, vision: false, gpuMask: null});
  const rows = d.rows.filter(r => (!o.kind || r.kind === o.kind) && (!o.q || (r.name + r.family).toLowerCase().includes(o.q.toLowerCase())));
  const qs = S.data.quants.map(q => q.name);
  box.innerHTML = `<table><thead><tr><th>Model</th><th>Params</th>${qs.map(q => `<th style="text-align:center">${q}</th>`).join('')}</tr></thead><tbody>${rows.map(r => `<tr><td><b>${esc(r.name)}</b></td><td>${r.params_b}B${r.active_params_b ? ` / ${r.active_params_b}B act` : ''}</td>${r.cells.map(c => `<td class="cell ${c.verdict}" data-m="${esc(r.id)}" data-q="${c.quant}" title="${c.verdict}: ${f1(c.total_gb)} GB, ${f1(c.tg)} tok/s gen, ${Math.round(c.pp)} tok/s prompt">${c.verdict === 'no' ? '–' : f1(c.tg)}</td>`).join('')}</tr>`).join('')}</tbody></table>`;
  box.onclick = e => { const td = e.target.closest('td.cell'); if (!td) return; const it = newItem(td.dataset.m, td.dataset.q); it.ctx_total = o.ctx; it.slots = o.slots; it.kv_type = o.kv; S.items = [it]; S.tab = 'estimator'; render(); };
}

/* ---------- catalog ---------- */
const kvKB = m => 2 * (m.full_attn_layers || (m.layers - (m.sliding_layers || 0))) * m.kv_heads * m.head_dim * 2 / 1000;
function renderCatalog() {
  const c = S.cat, abil = [...new Set(allModels().flatMap(m => m.abilities))].sort();
  const list = allModels().filter(m => (!c.q || (m.name + m.family).toLowerCase().includes(c.q.toLowerCase())) && (!c.ab || m.abilities.includes(c.ab)) && (!c.kind || m.kind === c.kind));
  const cmp = allModels().filter(m => S.compare.has(m.id));
  const attrs = [['Kind', m => m.kind], ['Parameters', m => m.params_b + 'B' + (m.active_params_b ? ` (${m.active_params_b}B active)` : '')], ['Layers', m => m.layers], ['Full-attention layers', m => m.full_attn_layers || (m.layers - (m.sliding_layers || 0))], ['KV heads × dim', m => `${m.kv_heads} × ${m.head_dim}`], ['KV per token (f16)', m => f1(kvKB(m)) + ' KB'], ['Max context', m => fmtCtx(m.max_ctx)], ['Abilities', m => m.abilities.join(', ')], ['License', m => m.license], ['Q4_K_M size', m => f1(m.params_b * 4.85 / 8) + ' GB'], ['Architecture verified', m => m.verified ? 'yes' : 'no, from memory']];
  $('#main').innerHTML = `<div class="card"><div class="row"><div><label>Search</label><input id="cq" value="${esc(c.q)}"></div><div><label>Ability</label><select id="cab"><option value="">any</option>${abil.map(a => `<option ${a === c.ab ? 'selected' : ''}>${a}</option>`).join('')}</select></div><div><label>Kind</label><select id="ck"><option value="">any</option>${['chat', 'coder', 'vision', 'embedding', 'reranker'].map(k => `<option ${k === c.kind ? 'selected' : ''}>${k}</option>`).join('')}</select></div></div></div>
  <div class="card scroll"><table><thead><tr><th></th><th>Model</th><th>Kind</th><th>Params</th><th>Max ctx</th><th>KV/token</th><th>Abilities</th><th>License</th><th></th></tr></thead><tbody>${list.map(m => `<tr><td><input type="checkbox" data-cmp="${esc(m.id)}" ${S.compare.has(m.id) ? 'checked' : ''}></td><td><b>${esc(m.name)}</b>${m.verified ? '' : ' <span class="note" title="Architecture not checked against the published config">(unverified)</span>'}</td><td>${m.kind}</td><td>${m.params_b}B${m.active_params_b ? ` / ${m.active_params_b}B` : ''}</td><td>${fmtCtx(m.max_ctx)}</td><td>${f1(kvKB(m))} KB</td><td>${m.abilities.map(a => `<span class="chip">${esc(a)}</span>`).join('')}</td><td>${esc(m.license)}</td><td><button class="ghost" data-try="${esc(m.id)}">Estimate</button>${isCustom(m.id) ? ` <button class="ghost" data-del="${esc(m.id)}">Remove</button>` : ''}</td></tr>`).join('')}</tbody></table></div>
  ${cmp.length > 1 ? `<div class="card scroll"><h3>Compare</h3><table><thead><tr><th></th>${cmp.map(m => `<th>${esc(m.name)}</th>`).join('')}</tr></thead><tbody>${attrs.map(([l, f]) => `<tr><td class="note">${l}</td>${cmp.map(m => `<td>${esc(f(m))}</td>`).join('')}</tr>`).join('')}</tbody></table></div>` : ''}
  <div class="card"><h3>Add a model</h3><div class="row"><input id="hfrepo" placeholder="Hugging Face repo, e.g. Qwen/Qwen3-8B"><button class="btn auto" id="hfgo">Fetch config</button></div><div class="note">The server downloads config.json and the parameter count. Check the result, then add it. Hand-edit anything that is wrong (active params for MoE, vision size).</div>
  <textarea id="hfdraft" rows="${S.hfDraft ? 14 : 3}" placeholder="Model JSON appears here. You can also paste your own.">${esc(S.hfDraft)}</textarea><div class="row" style="margin-top:8px"><button class="btn auto" id="hfadd">Add to my models</button><span id="hfmsg" class="note"></span></div></div>`;
  const re = () => { S.cat = {q: $('#cq').value, ab: $('#cab').value, kind: $('#ck').value}; S.hfDraft = $('#hfdraft').value; renderCatalog(); const q = $('#cq'); q.focus(); q.setSelectionRange(q.value.length, q.value.length); };
  $('#cq').oninput = re; $('#cab').onchange = re; $('#ck').onchange = re;
  $('#main').onclick = async e => { const t = e.target;
    if (t.dataset.try) { S.items = [newItem(t.dataset.try, 'Q4_K_M')]; S.tab = 'estimator'; render(); }
    if (t.dataset.del) { S.custom = S.custom.filter(m => m.id !== t.dataset.del); render(); }
    if (t.dataset.cmp) { t.checked ? S.compare.add(t.dataset.cmp) : S.compare.delete(t.dataset.cmp); S.hfDraft = $('#hfdraft').value; renderCatalog(); }
    if (t.id === 'hfgo') { $('#hfmsg').textContent = 'Fetching…'; try { S.hfDraft = JSON.stringify(await api('/api/hf?repo=' + encodeURIComponent($('#hfrepo').value)), null, 1); renderCatalog(); } catch (er) { $('#hfmsg').textContent = er.message; } }
    if (t.id === 'hfadd') { try { const m = JSON.parse($('#hfdraft').value); if (!m.id || !m.layers || !m.params_b) throw new Error('needs id, params_b and layers'); m.abilities ||= []; m.kind ||= 'chat'; m.verified = false; m.license ||= 'unknown'; S.custom = S.custom.filter(x => x.id !== m.id).concat(m); S.hfDraft = ''; render(); } catch (er) { $('#hfmsg').textContent = er.message; } } };
}

/* ---------- hardware ---------- */
function renderHardware() {
  const hw = S.hw;
  $('#main').innerHTML = `<div class="grid"><div><div class="card"><h3>Profile</h3>${hwSelect()}<div class="row" style="margin-top:8px"><input id="hwname" value="${esc(hw.name)}"><button class="btn auto" id="hwsave">Save as profile</button></div>${S.userProfiles.some(p => p.name === hw.name) ? `<button class="ghost" id="hwdel" style="margin-top:8px">Delete this saved profile</button>` : ''}</div>
  <div class="card"><h3>Memory</h3><div class="row"><div><label>System RAM (GB)</label><input type="number" data-h="ram_gb" value="${hw.ram_gb}"></div><div><label>Reserved (GB)</label><input type="number" data-h="ram_reserved_gb" value="${hw.ram_reserved_gb || 0}"></div><div><label>RAM bandwidth (GB/s)</label><input type="number" data-h="ram_bw_gbs" value="${hw.ram_bw_gbs || 50}"></div></div><div class="note">Dual-channel DDR4-3200 ≈ 51 GB/s, DDR5-6000 ≈ 96 GB/s. Only matters when layers are offloaded.</div></div></div>
  <div><div class="card"><h3>GPUs</h3>${hw.gpus.map((g, i) => `<div class="row" style="margin-bottom:8px" data-gi="${i}"><select data-g="gpu_id">${opts(S.data.gpus, g.gpu_id, {v: x => x.id, l: x => `${x.name} · ${x.vram_gb} GB · ${x.bw_gbs} GB/s`})}${g.gpu_id ? '' : `<option selected>${esc(g.name)} (custom)</option>`}</select><div class="auto" style="width:130px"><input type="number" step="0.5" data-g="reserved_gb" value="${g.reserved_gb || 0}" title="VRAM reserved for other things"></div><button class="x auto" data-rmg="${i}">✕</button></div>`).join('') || '<div class="note">No GPUs: CPU only.</div>'}
  <div class="row"><select id="addgpu">${opts(S.data.gpus, '', {v: x => x.id, l: x => `${x.name} · ${x.vram_gb} GB`})}</select><button class="ghost auto" id="addg">+ Add GPU</button></div><div class="note">Second box next to each GPU is VRAM reserved (display, other containers). Bandwidth and TFLOPS come from the catalog and are approximate.</div></div>
  <div class="card"><h3>Import</h3><div class="note">Paste a PCPartPicker text list, a plain list of part names, or the output of <code>sh detect.sh</code> (served at <a style="color:var(--accent)" href="detect.sh">/detect.sh</a>; run it on the machine, it prints JSON).</div><textarea id="imp" rows="7" placeholder="Video Card: ASUS GeForce RTX 4080 16 GB&#10;Memory: 2 x 16 GB DDR5-6000"></textarea><div class="row" style="margin-top:8px"><button class="btn auto" id="impgo">Import</button></div>${S.importNotes.map(n => `<div class="note">• ${esc(n)}</div>`).join('')}</div></div></div>`;
  bindHw();
  const root = $('#main');
  root.oninput = e => { const el = e.target; if (el.dataset.h) hw[el.dataset.h] = +el.value; if (el.dataset.g && el.tagName === 'INPUT') hw.gpus[+el.closest('[data-gi]').dataset.gi].reserved_gb = +el.value; store.save(); };
  root.onchange = e => { const el = e.target; if (el.dataset.g === 'gpu_id') { const g = hw.gpus[+el.closest('[data-gi]').dataset.gi]; g.gpu_id = el.value; g.label = gpuById(el.value).name; render(); } };
  root.onclick = async e => { const t = e.target;
    if (t.dataset.rmg) { hw.gpus.splice(+t.dataset.rmg, 1); S.items.forEach(i => i.gpu_mask = hw.gpus.map(() => true)); render(); }
    if (t.id === 'addg') { const g = gpuById($('#addgpu').value); hw.gpus.push({gpu_id: g.id, label: g.name, reserved_gb: 0}); S.items.forEach(i => i.gpu_mask = hw.gpus.map(() => true)); render(); }
    if (t.id === 'hwsave') { hw.name = $('#hwname').value || 'My machine'; S.userProfiles = S.userProfiles.filter(p => p.name !== hw.name).concat(structuredClone(hw)); render(); }
    if (t.id === 'hwdel') { S.userProfiles = S.userProfiles.filter(p => p.name !== hw.name); S.hw = structuredClone(allProfiles()[0]); render(); }
    if (t.id === 'impgo') { try { const r = await api('/api/import', {text: $('#imp').value}); S.hw = {...hw, ...r.hardware, name: r.hardware.name}; if (!S.hw.ram_gb) S.hw.ram_gb = hw.ram_gb; S.importNotes = r.notes || []; S.items.forEach(i => i.gpu_mask = S.hw.gpus.map(() => true)); render(); } catch (er) { S.importNotes = [er.message]; renderHardware(); } } };
}

/* ---------- calibrate ---------- */
const TUNE = [['gpu_bw_eff', 'GPU bandwidth efficiency (generation)', 0.3, 1, 0.01, 'Fraction of peak memory bandwidth reached while generating. Raise it if real speed is higher than the estimate.'],
  ['pp_mfu', 'Prompt-processing efficiency', 0.05, 0.8, 0.01, 'Fraction of peak tensor TFLOPS reached when reading a prompt.'],
  ['cpu_bw_eff', 'CPU/RAM bandwidth efficiency', 0.2, 1, 0.01, 'Used for layers offloaded to system RAM.'],
  ['fudge_gb', 'Extra VRAM per used GPU (GB)', -2, 3, 0.05, 'Add or remove memory per GPU to match nvidia-smi.'],
  ['compute_base_gb', 'Compute buffer base (GB)', 0, 2, 0.05, 'Scratch memory llama.cpp allocates per GPU.']];
async function benchEstimate(b) {
  const hw = allProfiles().find(p => p.name === b.hardware) || S.hw;
  const it = {model_id: b.model_id, quant: b.quant, ctx_total: b.ctx_total, slots: b.slots, kv_type: b.kv_type, gpu_mask: b.gpu_mask || hw.gpus.map(() => true), vision: false};
  if (isCustom(b.model_id)) it.model = modelById(b.model_id);
  return (await api('/api/estimate', {hardware: hw, items: [it], tuning: S.tuning})).results[0];
}
async function renderCalibrate() {
  $('#main').innerHTML = `<div class="grid"><div class="card"><h3>Tuning</h3>${TUNE.map(([k, l, lo, hi, st, tip]) => `<label>${l}: <b id="tv_${k}">${S.tuning[k]}</b></label><input type="range" min="${lo}" max="${hi}" step="${st}" value="${S.tuning[k]}" data-t="${k}"><div class="note">${tip}</div>`).join('')}<button class="ghost" id="treset" style="margin-top:10px">Reset to defaults</button></div>
  <div class="card"><h3>Measured runs vs estimate</h3><div id="btab">Calculating…</div><div class="note" style="margin-top:8px">Record real results (tok/s from llama.cpp logs, VRAM from nvidia-smi) and tune until the estimates match. The first entry was taken from the homelab notes; its KV type is an assumption (q8_0 reproduces both the speed and the ~64k context limit that was observed).</div>
  <h3 style="margin-top:14px">Add a measurement from the current Estimator setup</h3><div class="row"><input id="bl" placeholder="Label"><input id="btg" type="number" placeholder="measured gen tok/s"><input id="bpp" type="number" placeholder="measured prompt tok/s"><input id="bvr" type="number" placeholder="measured VRAM GB (total)"></div><button class="btn" id="badd" style="margin-top:8px">Save measurement</button></div></div>`;
  $('#main').oninput = e => { const k = e.target.dataset.t; if (!k) return; S.tuning[k] = +e.target.value; $('#tv_' + k).textContent = S.tuning[k]; clearTimeout(S.t); S.t = setTimeout(() => { store.save(); drawBench(); }, 150); };
  $('#main').onclick = e => { const t = e.target;
    if (t.id === 'treset') { S.tuning = {...S.data.tuning}; render(); }
    if (t.dataset.fit) fitBench(+t.dataset.fit);
    if (t.dataset.bdel) { S.bench.splice(+t.dataset.bdel, 1); render(); }
    if (t.id === 'badd') { const it = S.items[0]; S.bench.push({id: 'u' + Date.now(), label: $('#bl').value || 'Measurement', hardware: S.hw.name, model_id: it.model_id, quant: it.quant, ctx_total: it.ctx_total, slots: it.slots, kv_type: it.kv_type, gpu_mask: it.gpu_mask, measured_tg: +$('#btg').value || null, measured_pp: +$('#bpp').value || null, measured_vram_gb: +$('#bvr').value || null, source: 'you'}); render(); } };
  drawBench();
}
async function drawBench() {
  const box = $('#btab'); if (!box) return;
  const rows = [];
  for (const [i, b] of S.bench.entries()) { let r; try { r = await benchEstimate(b); } catch (e) { rows.push(`<tr><td>${esc(b.label)}</td><td colspan="5" class="warn">${esc(e.message)}</td></tr>`); continue; }
    const pct = (a, m) => m ? ` <span class="${Math.abs(a / m - 1) > .15 ? 'warn' : ''}">(${a / m >= 1 ? '+' : ''}${((a / m - 1) * 100).toFixed(0)}%)</span>` : '';
    rows.push(`<tr><td>${esc(b.label)}<div class="note">${esc(b.model_id)} ${b.quant} ${fmtCtx(b.ctx_total)} ${b.kv_type}</div></td><td><span class="badge ${r.verdict}">${r.verdict}</span></td><td>${b.measured_tg ?? '–'} → ${f1(r.tg_tok_s)}${pct(r.tg_tok_s, b.measured_tg)}</td><td>${b.measured_pp ?? '–'} → ${Math.round(r.pp_tok_s)}${pct(r.pp_tok_s, b.measured_pp)}</td><td>${b.measured_vram_gb ?? '–'} → ${f1(r.devices.filter(d => d.index >= 0).reduce((a, d) => a + d.used_gb, 0))}</td><td>${b.measured_tg ? `<button class="ghost" data-fit="${i}">Fit speed</button> ` : ''}<button class="x" data-bdel="${i}">✕</button></td></tr>`); }
  box.innerHTML = `<table><thead><tr><th>Run</th><th>Verdict</th><th>Gen tok/s (measured → est.)</th><th>Prompt tok/s</th><th>VRAM GB</th><th></th></tr></thead><tbody>${rows.join('') || '<tr><td>No measurements yet.</td></tr>'}</tbody></table>`;
}
async function fitBench(i) {
  const b = S.bench[i];
  for (let n = 0; n < 4; n++) { const r = await benchEstimate(b); if (!r.tg_tok_s) break; S.tuning.gpu_bw_eff = Math.min(1, Math.max(.2, S.tuning.gpu_bw_eff * b.measured_tg / r.tg_tok_s)); }
  S.tuning.gpu_bw_eff = +S.tuning.gpu_bw_eff.toFixed(3); render();
}
init().catch(e => { $('#main').innerHTML = `<div class="card warn">${esc(e.message)}</div>`; });
