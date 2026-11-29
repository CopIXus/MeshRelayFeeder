package console

const loginHTML = `<!DOCTYPE html><html lang=en><head>
<meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">
<title>MeshRelay Feeder · Sign in</title>
<style>
:root{--bg:#0b1017;--card:#131a24;--line:#253043;--text:#e6edf6;--muted:#8d9bb0;--acc:#3dd68c;--field:#0e141d;--fb:#33425a}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;font:15px/1.4 "Segoe UI",system-ui,sans-serif;background:var(--bg);color:var(--text)}
.card{width:min(380px,92vw);background:var(--card);border:1px solid var(--line);border-radius:12px;padding:22px}
h1{margin:0 0 6px;font-size:1.15rem}p{margin:0 0 16px;color:var(--muted);font-size:.85rem}
label{display:block;font-size:.7rem;font-weight:700;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);margin-bottom:4px}
input{width:100%;background:var(--field);color:var(--text);border:1px solid var(--fb);border-radius:8px;padding:10px;font:inherit}
button{margin-top:14px;width:100%;border:0;border-radius:8px;padding:11px;font:inherit;font-weight:700;background:var(--acc);color:#05230f;cursor:pointer}
</style></head><body>
<form class=card method=post action=/login>
<h1>MeshRelay Feeder</h1>
<p>Sign in to manage channels, MeshRelay servers, and updates.</p>
<label>Password</label><input type=password name=password autofocus required>
<button type=submit>Sign in</button>
</form></body></html>`

const consoleHTML = `<!DOCTYPE html><html lang=en><head>
<meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">
<title>MeshRelay Feeder</title>
<style>
:root{--bg:#0b1017;--card:#131a24;--card2:#19222f;--line:#253043;--text:#e6edf6;--muted:#8d9bb0;
--acc:#3dd68c;--acc2:#2eb877;--bad:#ff6b7a;--warn:#f0c14a;--field:#0e141d;--fb:#33425a}
*{box-sizing:border-box}
body{margin:0;font:15px/1.4 "Segoe UI",system-ui,sans-serif;background:var(--bg);color:var(--text)}
.wrap{max-width:960px;margin:0 auto;padding:0 14px 110px}
header{position:sticky;top:0;z-index:5;background:rgba(11,16,23,.92);backdrop-filter:blur(6px);
border-bottom:1px solid var(--line);margin:0 -14px 14px;padding:10px 14px;display:flex;align-items:center;gap:10px}
.ht{flex:1;min-width:0}.ht h1{font-size:1.2rem;margin:0;line-height:1.2}
.ht small{display:block;font-size:.7rem;color:var(--muted);font-weight:600;letter-spacing:.05em;text-transform:uppercase}
.blogs{display:flex;align-items:center;gap:6px;flex:none}
.blogs img{height:34px;width:auto;max-width:72px;object-fit:contain;background:#fff;border-radius:6px;padding:2px}
.lgrow{display:flex;gap:10px;align-items:center;margin-top:8px}
.lgrow img{height:36px;width:36px;object-fit:contain;background:#fff;border-radius:6px}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:var(--card2);font-size:.75rem;font-weight:700}
.dot{width:8px;height:8px;border-radius:50%;background:var(--muted)}.dot.ok{background:var(--acc)}.dot.bad{background:var(--bad)}.dot.warn{background:var(--warn)}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:14px 16px;margin-bottom:12px;scroll-margin-top:84px}
.card>h2{margin:0 0 12px;font-size:.9rem;font-weight:700;display:flex;align-items:center;gap:8px}
.card>h2 small{margin-left:auto;font-weight:600;color:var(--muted);font-size:.72rem}
h3{font-size:.7rem;text-transform:uppercase;letter-spacing:.07em;color:var(--muted);margin:16px 0 8px;font-weight:700}
.hint{font-size:.78rem;color:var(--muted);margin:4px 0 0}
.g{display:grid;gap:10px 12px;grid-template-columns:repeat(auto-fit,minmax(160px,1fr))}
.full{grid-column:1/-1}
label.l{display:block;font-size:.7rem;font-weight:700;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);margin-bottom:4px}
input,select,textarea{width:100%;background:var(--field);color:var(--text);border:1px solid var(--fb);border-radius:8px;padding:8px 10px;font:inherit;font-size:.92rem;outline:none}
input:focus,select:focus,textarea:focus{border-color:var(--acc)}
button{border:0;border-radius:8px;padding:9px 14px;font:inherit;font-weight:700;font-size:.88rem;cursor:pointer;background:var(--acc);color:#05230f}
button:hover{background:var(--acc2)}
button.s{background:#223046;color:var(--text)}button.s:hover{background:#2b3b55}
.row{display:flex;flex-wrap:wrap;gap:8px;margin-top:12px;align-items:center}
.sw{display:flex;align-items:center;gap:10px;cursor:pointer;font-size:.9rem;user-select:none}
.sw input{display:none}
.sw i{flex:none;width:38px;height:22px;border-radius:11px;background:#2a364a;position:relative;transition:.15s}
.sw i:after{content:"";position:absolute;left:3px;top:3px;width:16px;height:16px;border-radius:50%;background:#c9d3e0;transition:.15s}
.sw input:checked+i{background:var(--acc)}
.sw input:checked+i:after{left:19px;background:#fff}
.m{display:grid;grid-template-columns:repeat(3,1fr);gap:8px}
@media(max-width:560px){.m{grid-template-columns:repeat(2,1fr)}}
.m>div{background:var(--card2);border:1px solid var(--line);border-left:3px solid var(--line);border-radius:8px;padding:8px 10px;min-width:0}
.m>div.ok{border-left-color:var(--acc)}.m>div.bad{border-left-color:var(--bad)}.m>div.warn{border-left-color:var(--warn)}
.m span{display:block;font-size:.66rem;color:var(--muted);text-transform:uppercase;letter-spacing:.05em;font-weight:700}
.m b{display:block;font-size:1.1rem;margin:1px 0 2px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.m em{display:block;font-style:normal;font-size:.74rem;color:var(--muted)}
.tbar{position:relative;height:10px;border-radius:999px;margin-top:6px;background:linear-gradient(90deg,#3dd68c 0%,#3dd68c 70.3%,#f0c14a 70.3%,#f0c14a 85.4%,#ff6b7a 85.4%,#ff6b7a 100%)}
.tbar i{position:absolute;top:-3px;width:4px;height:16px;background:#fff;border-radius:2px;transform:translateX(-50%);box-shadow:0 0 0 1px #0008}
.wf{width:100%;height:auto;display:block;background:#000;border-radius:8px;border:1px solid var(--line)}
.wflabels{display:flex;flex-direction:column;gap:2px;margin-top:6px;font-size:.72rem;color:var(--muted)}
.cl>h2{cursor:pointer;margin:0;user-select:none;width:100%}
.cl>h2:after{content:"";flex:none;width:7px;height:7px;border:solid var(--muted);border-width:0 2px 2px 0;transform:rotate(45deg);margin:0 3px 4px 4px}
.cl.open>h2:after{transform:rotate(-135deg);margin-bottom:-2px}
.cl>.body{display:none;margin-top:12px}.cl.open>.body{display:block}
.cl{padding:12px 16px}
.sh{display:flex;align-items:center;gap:6px;margin:18px 2px 8px}
.sh span{flex:1;font-size:.7rem;text-transform:uppercase;letter-spacing:.07em;color:var(--muted);font-weight:700}
.sh button{padding:4px 10px;font-size:.74rem;background:none;color:var(--muted);border:1px solid var(--line)}
.chn{border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin-bottom:8px;background:var(--card2)}
.note{font-size:.82rem;padding:8px 10px;border-radius:8px;background:#2c2614;color:var(--warn);margin-bottom:10px}
.upd{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;padding:10px 12px;border:1px solid var(--acc);background:#17291f;border-radius:8px;margin-bottom:10px;font-size:.88rem}
.upd.bad{border-color:var(--bad);background:#2a1519}
#bar{position:fixed;left:0;right:0;bottom:0;z-index:6;background:#101823;border-top:1px solid var(--line);padding:10px 14px;display:none}
#bar.show{display:block}
#bar .in{max-width:960px;margin:0 auto;display:flex;gap:8px;align-items:center}
#bar span{flex:1;font-size:.85rem;color:var(--warn);font-weight:600}
#toast{position:fixed;left:50%;bottom:74px;transform:translateX(-50%);background:#223046;color:var(--text);padding:9px 14px;border-radius:8px;font-size:.85rem;display:none;z-index:7;max-width:90vw}
.bd{font-size:.68rem;font-weight:700;padding:2px 8px;border-radius:999px;background:#223046;color:var(--muted);text-transform:uppercase}
.bd.ok{background:#17291f;color:var(--acc)}.bd.bad{background:#2a1519;color:var(--bad)}.bd.warn{background:#2c2614;color:var(--warn)}
table{width:100%;border-collapse:collapse;font-size:.78rem}th,td{border-bottom:1px solid var(--line);padding:6px 4px;text-align:left}
th{color:var(--muted);font-size:.66rem;text-transform:uppercase}
.hide{display:none}
</style></head><body><div class=wrap>
<header>
<div id=brandLogos class=blogs></div>
<div class=ht><h1 id=htitle>MeshRelay Feeder</h1><small><span id=hver></span></small></div>
<a href=/logout class=pill style="text-decoration:none;color:inherit">Logout</a>
<span class=pill><span id=hdot class=dot></span><span id=hstate>…</span></span>
</header>

<section class=card>
<h2>Overview <small id=up></small></h2>
<div id=updBanner class="upd hide"></div>
<div class=m id=met></div>
<h3>Traffic (10 min)</h3>
<canvas id=wf class=wf width=900 height=120 aria-label="Channel traffic waterfall"></canvas>
<div class=wflabels id=wfLabels></div>
<h3>Channels</h3>
<div id=chTable></div>
<h3>MeshRelay sessions</h3>
<div id=ssTable></div>
</section>

<div class=sh><span>Settings</span>
<button type=button onclick=allCards(1)>Expand all</button>
<button type=button onclick=allCards(0)>Collapse all</button></div>

<section class="card cl" id=c_brand>
<h2 onclick=toggle(this)><span>Customization</span><small id=s_brand></small></h2>
<div class=body>
<div><label class=l>Name</label><input id=ui_title maxlength=48 placeholder="MeshRelay Feeder"></div>
<div id=logoEditors></div>
</div></section>

<section class="card cl open" id=c_ch>
<h2 onclick=toggle(this)><span>Channels</span><small id=s_ch></small></h2>
<div class=body>
<div id=chEditors></div>
</div></section>

<section class="card cl open" id=c_srv>
<h2 onclick=toggle(this)><span>MeshRelay servers</span><small id=s_srv></small></h2>
<div class=body>
<div id=srvEditors></div>
<div class=row><button type=button class=s onclick=addServer()>Add server</button></div>
</div></section>

<section class="card cl" id=c_sdr>
<h2 onclick=toggle(this)><span>SDR devices</span><small id=s_sdr></small></h2>
<div class=body>
<p class=hint>One card appears for each RTL-SDR or Airspy that is plugged in. Unplug a stick and its card goes away; settings are kept for when it returns.</p>
<div id=sdrEditors></div>
<p class=hint id=sdrPresent></p>
</div></section>

<section class="card cl" id=c_sys>
<h2 onclick=toggle(this)><span>System</span><small id=s_sys></small></h2>
<div class=body>
<div class=g>
<div><label class=l>Console password</label><input id=con_pw type=password placeholder="leave blank to keep"></div>
<div><label class=l>Listen address</label><input id=listen></div>
<div><label class=l>Opus Hz</label><select id=opus_hz><option>16000</option><option>32000</option></select></div>
<div><label class=l>Pre-roll ms</label><input id=preroll type=number></div>
<div><label class=l>Hang ms</label><input id=hang type=number></div>
<div><label class=l>Minimum supply volts</label><input id=min_volts type=number step=0.01></div>
<div><label class=l>Minimum supply amps</label><input id=min_amps type=number step=0.1></div>
</div>
<div class=m id=sysMet style="margin-top:12px"></div>
<p class=hint id=pwrMsg></p>
<p class=hint id=pwrAdvice></p>
<div class=row>
<button type=button class=s onclick=checkUpdate()>Check for updates</button>
<button type=button class=s onclick=installUpdate()>Install update</button>
<button type=button class=s onclick=restart()>Restart services</button>
</div>
<p class=hint id=updMsg></p>
</div></section>

<div id=bar><div class=in><span>Unsaved changes</span>
<button type=button class=s onclick=reloadCfg()>Discard</button>
<button type=button onclick=saveCfg()>Save &amp; apply</button></div></div>
<div id=toast></div>
</div>
<script>
let cfg=null, dirty=false, statusTimer=null, lastUSB=[];
const $=id=>document.getElementById(id);
function toast(m){const t=$('toast');t.textContent=m;t.style.display='block';setTimeout(()=>t.style.display='none',3500)}
function markDirty(){dirty=true;$('bar').classList.add('show')}
function clearDirty(){dirty=false;$('bar').classList.remove('show')}
function toggle(h){h.parentElement.classList.toggle('open')}
function allCards(open){document.querySelectorAll('.cl').forEach(c=>c.classList.toggle('open',!!open))}
function esc(s){return String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}
function num(v){const n=Number(v);return Number.isFinite(n)?n:0}
function fmtTime(t){if(!t||t.startsWith('0001'))return '—';const d=new Date(t);return isNaN(d)? '—':d.toLocaleTimeString()}
function fmtMS(ms){if(ms==null||ms<0)return '—';if(ms<1000)return ms+' ms';const s=ms/1000;if(s<60)return s.toFixed(1)+' s';return Math.floor(s/60)+'m '+Math.round(s%60)+'s'}
function byName(a,b){return String(a.name||'').localeCompare(String(b.name||''),undefined,{sensitivity:'base'})}
function byLabel(a,b){return String(a.label||'').localeCompare(String(b.label||''),undefined,{sensitivity:'base'})}

async function api(path,opts){
  const r=await fetch(path,opts);
  if(r.status===401){location.href='/';throw new Error('auth')}
  const t=await r.text();
  let j; try{j=JSON.parse(t)}catch{j={message:t}}
  if(!r.ok) throw new Error(j.message||t||r.statusText);
  return j;
}

function paintWaterfall(channels){
  const canvas=$('wf'); if(!canvas) return;
  const rows=(channels||[]).slice().sort(byName);
  const h=Math.max(48, rows.length*22);
  const w=canvas.clientWidth||900;
  if(canvas.width!==w) canvas.width=w;
  canvas.height=h;
  const ctx=canvas.getContext('2d');
  ctx.fillStyle='#000'; ctx.fillRect(0,0,w,h);
  const colors=['#1a1f28','#2a364a','#3dd68c'];
  rows.forEach((c,ri)=>{
    const traf=c.traffic||[];
    const rowH=h/Math.max(rows.length,1);
    const y=ri*rowH;
    const n=traf.length||1;
    for(let i=0;i<n;i++){
      const v=traf[i]||0;
      ctx.fillStyle=colors[Math.min(2,v)]||colors[0];
      const x=(i/n)*w;
      ctx.fillRect(x,y+1,(w/n)+0.5,rowH-2);
    }
  });
  $('wfLabels').innerHTML=rows.map(c=>'<div>'+esc(c.name)+(c.tone_open?' · open':'')+'</div>').join('');
}

function renderOverview(st, sys){
  const chans=(st.channels||[]).slice().sort(byName);
  const sess=(st.sessions||[]).slice().sort(byLabel);
  const open=chans.filter(c=>c.tone_open).length;
  const online=sess.filter(s=>s.online).length;
  const totalS=sess.length;
  const sdr=(sys.sdr_usb||sys.sdr_devices||[]).length;
  $('met').innerHTML=
    tile(sdr?'ok':'bad','SDR',sdr?sdr+' USB':'none',(sys.sdr_usb&&sys.sdr_usb[0]?sys.sdr_usb[0].name:sys.sdr_devices?.[0])||'plug in RTL-SDR')+
    tile(open?'ok':'','Tone open',open+' / '+chans.length,'active channels')+
    tile(online===totalS&&totalS?'ok':(online?'warn':'bad'),'Sessions',online+' / '+totalS,'MeshRelay logins');
  paintWaterfall(chans);
  $('chTable').innerHTML='<table><thead><tr><th>Channel</th><th>State</th><th>Tone</th><th>Unit</th><th>Calls</th><th>Last</th><th>Air</th><th>PCM age</th><th>Frames</th></tr></thead><tbody>'+
    chans.map(c=>{
      let state='idle', cls='';
      if(c.needs_second_dongle && !c.enabled){state='needs 2nd dongle';cls='warn'}
      else if(!c.enabled){state='disabled';cls=''}
      else if(c.tone_open){state='open';cls='ok'}
      else if(c.last_pcm_at && !c.last_pcm_at.startsWith('0001')){state='listening';cls='ok'}
      else {state='waiting PCM';cls='warn'}
      const call=c.call_text||c.name;
      return '<tr><td>'+esc(call)+'</td><td><span class="bd '+cls+'">'+state+'</span></td><td>'+(c.tone_open?'open':'closed')+
        '</td><td>'+esc(c.last_unit_id||'—')+'</td><td>'+(c.calls||0)+'</td><td>'+fmtMS(c.last_call_ms)+
        '</td><td>'+fmtMS(c.airtime_ms)+'</td><td>'+fmtMS(c.pcm_age_ms)+'</td><td>'+c.frames_sent+'</td></tr>';
    }).join('')+'</tbody></table>';
  $('ssTable').innerHTML='<table><thead><tr><th>Label</th><th>Server</th><th>Channel</th><th>Kind</th><th>Online</th></tr></thead><tbody>'+
    (sess.length?sess.map(s=>'<tr><td>'+esc(s.label)+'</td><td>'+esc(s.server)+'</td><td>'+esc(s.channel_id)+
      '</td><td>'+esc(s.kind)+'</td><td><span class="bd '+(s.online?'ok':'bad')+'">'+(s.online?'up':'down')+'</span></td></tr>').join(''):
      '<tr><td colspan=5 class=hint>No MeshRelay sessions yet — add a server with host and gateway accounts.</td></tr>')+
    '</tbody></table>';
  const anyOnline=online>0, anyPCM=chans.some(c=>c.last_pcm_at && !c.last_pcm_at.startsWith('0001'));
  $('hdot').className='dot '+(anyOnline||anyPCM?'ok':(sdr?'warn':'bad'));
  $('hstate').textContent=anyOnline?'linked':(anyPCM?'receiving':(sdr?'ready':'no SDR'));
  $('up').textContent='started '+fmtTime(st.started_at);
}

function tile(cls,label,val,sub,extra){return '<div class="'+cls+'"><span>'+label+'</span><b>'+esc(val)+'</b><em>'+esc(sub)+'</em>'+(extra||'')+'</div>'}

function tempBar(f){
  if(!f) return '';
  const min=32, max=185;
  const pct=Math.max(0,Math.min(100,((f-min)/(max-min))*100));
  return '<div class=tbar title="32–185 °F operating scale"><i style="left:'+pct+'%"></i></div>';
}

function deviceOptions(selected){
  const byId={};
  ((cfg.sdr&&cfg.sdr.devices)||[]).forEach(d=>{byId[String(d.id)]=d});
  const ids=new Set((lastUSB||[]).map(u=>String(u.id!=null?u.id:u.index)));
  if(selected!=null&&selected!=='') ids.add(String(selected));
  if(!ids.size) ids.add('0');
  return [...ids].map(id=>{
    const d=byId[id]||{id,label:'SDR '+id,center_mhz:''};
    const on=lastUSB.find(u=>String(u.id)===String(id)||String(u.index)===String(id));
    const label=(d.label||('SDR '+id))+' · '+(d.center_mhz||'?')+' MHz'+(on?'':' (unplugged)');
    return '<option value="'+esc(id)+'" '+(String(selected)===String(id)?'selected':'')+'>'+esc(label)+'</option>';
  }).join('');
}

function syncDevicesFromUSB(){
  if(!cfg) return;
  if(!cfg.sdr) cfg.sdr={};
  cfg.sdr.devices=cfg.sdr.devices||[];
  const byId={};
  cfg.sdr.devices.forEach(d=>{byId[String(d.id)]=d});
  (lastUSB||[]).forEach(u=>{
    const id=String(u.id!=null?u.id:u.index);
    if(byId[id]) return;
    const fallback=cfg.sdr.devices[Number(id)]||cfg.sdr.devices[0]||{};
    const d={
      id,
      label: Number(id)===0?'Primary':('SDR '+id),
      mode: fallback.mode||cfg.sdr.mode||'rtl',
      center_mhz: fallback.center_mhz||(Number(id)===0?(cfg.sdr.primary_center_mhz||154.64):(cfg.sdr.secondary_center_mhz||151.39)),
      gain: fallback.gain||cfg.sdr.gain||32.8,
      serial:''
    };
    cfg.sdr.devices.push(d);
    byId[id]=d;
  });
}

function presentDevices(){
  syncDevicesFromUSB();
  const ids=new Set((lastUSB||[]).map(u=>String(u.id!=null?u.id:u.index)));
  return ((cfg.sdr&&cfg.sdr.devices)||[]).filter(d=>ids.has(String(d.id)));
}

function renderSDREditors(){
  if(!cfg||!$('sdrEditors')) return;
  const present=presentDevices();
  if(!present.length){
    $('sdrEditors').innerHTML='<p class=hint>No SDR on USB. Plug in an RTL-SDR or Airspy and this card will appear.</p>';
  } else {
    $('sdrEditors').innerHTML=present.map((d,i)=>sdrCard(d,i)).join('');
  }
  $('s_sdr').textContent=present.length+' on USB'+(cfg.sdr.devices.length>present.length?' · '+(cfg.sdr.devices.length-present.length)+' saved offline':'');
  $('sdrPresent').textContent=lastUSB.length
    ? ('On USB now: '+lastUSB.map(d=>'#'+d.index+' '+d.name).join(' · '))
    : 'No RTL/Airspy seen in lsusb';
  document.querySelectorAll('#sdrEditors input,#sdrEditors select').forEach(el=>{
    if(el.dataset.bound) return;
    el.dataset.bound='1';
    el.addEventListener('input',markDirty);
    el.addEventListener('change',markDirty);
  });
}

function renderEditors(){
  if(!cfg) return;
  if(!cfg.sdr) cfg.sdr={};
  if(!cfg.sdr.devices||!cfg.sdr.devices.length){
    cfg.sdr.devices=[
      {id:'0',label:'Primary',mode:cfg.sdr.mode||'rtl',center_mhz:cfg.sdr.primary_center_mhz||154,gain:cfg.sdr.gain||32.8}
    ];
  }
  $('listen').value=cfg.status_listen||'';
  $('opus_hz').value=cfg.opus_hz||16000;
  $('preroll').value=cfg.preroll_ms||250;
  $('hang').value=cfg.hang_ms||1000;
  $('ui_title').value=cfg.ui_title||'';
  $('min_volts').value=cfg.power_min_volts||4.8;
  $('min_amps').value=cfg.power_min_amps||2.5;
  $('htitle').textContent=(cfg.ui_title||'MeshRelay Feeder');
  document.title=(cfg.ui_title||'MeshRelay Feeder');
  $('con_pw').placeholder=cfg.console_password_set?'set — leave blank to keep':'set a console password';
  renderSDREditors();
  $('chEditors').innerHTML=(cfg.channels||[]).map((c,i)=>channelCard(c,i)).join('');
  $('srvEditors').innerHTML=(cfg.servers||[]).map((s,i)=>serverCard(s,i)).join('')||'<p class=hint>No servers yet.</p>';
  const withLogo=(cfg.channels||[]).filter(c=>c._logo).length;
  $('s_brand').textContent=(cfg.ui_title||'MeshRelay Feeder')+(withLogo?' · '+withLogo+' logo'+(withLogo===1?'':'s'):'');
  $('logoEditors').innerHTML=(cfg.channels||[]).map(c=>logoRow(c)).join('')||'<p class=hint>Add a channel before attaching logos.</p>';
  $('s_ch').textContent=(cfg.channels||[]).filter(c=>c.enabled).length+' enabled';
  $('s_srv').textContent=(cfg.servers||[]).filter(s=>s.host).length+' connected configs';
  refreshLogos();
  document.querySelectorAll('input,select,textarea').forEach(el=>{
    if(el.dataset.bound) return;
    el.dataset.bound='1';
    el.addEventListener('input',markDirty);
    el.addEventListener('change',markDirty);
  });
}

function sdrCard(d,i){
  const usb=lastUSB.find(u=>String(u.id)===String(d.id)||String(u.index)===String(d.id));
  return '<div class=chn data-di="'+i+'" data-dev-id="'+esc(d.id)+'">'+
    '<div class=g>'+
    '<div><label class=l>ID</label><input data-df=id value="'+esc(d.id)+'" readonly></div>'+
    '<div><label class=l>Label</label><input data-df=label value="'+esc(d.label||'')+'"></div>'+
    '<div><label class=l>Serial (optional)</label><input data-df=serial value="'+esc(d.serial||'')+'" placeholder="keeps USB order stable"></div>'+
    '<div><label class=l>Mode</label><select data-df=mode><option value=rtl '+(d.mode!=='airspy'?'selected':'')+'>RTL-SDR</option><option value=airspy '+(d.mode==='airspy'?'selected':'')+'>Airspy</option></select></div>'+
    '<div><label class=l>Center MHz</label><input data-df=center_mhz type=number step=0.001 value="'+(d.center_mhz??'')+'"></div>'+
    '<div><label class=l>Gain</label><input data-df=gain type=number step=0.1 value="'+(d.gain??32.8)+'"></div>'+
    '</div>'+
    '<div class=row><span class="bd ok">on USB</span></div>'+
    (usb?'<p class=hint>'+esc(usb.name)+'</p>':'')+
    '</div>';
}

function logoRow(c){
  const img=c._logo?'<img alt="" src="/api/logo?channel='+encodeURIComponent(c.id)+'&v='+c._logo+'">':'<span class=bd>no logo</span>';
  return '<div class=lgrow data-logo="'+esc(c.id)+'">'+img+
    '<div style="flex:1"><label class=l>'+esc(c.name||c.id)+'</label>'+
    '<input type=file accept="image/png,image/jpeg,image/gif,image/webp" data-logo-file="'+esc(c.id)+'"></div>'+
    (c._logo?'<button type=button class=s data-logo-del="'+esc(c.id)+'">Remove</button>':'')+'</div>';
}
function channelCard(c,i){
  const did=c.device_id!=null&&c.device_id!==''?c.device_id:String(c.device_index||0);
  return '<div class=chn data-i="'+i+'">'+
    '<div class=g>'+
    '<div class=full><label class=l>Name</label><input data-f=name value="'+esc(c.name)+'"></div>'+
    '<div><label class=l>ID</label><input data-f=id value="'+esc(c.id)+'" readonly></div>'+
    '<div><label class=l>MHz</label><input data-f=frequency_mhz type=number step=0.0001 value="'+(c.frequency_mhz??'')+'"></div>'+
    '<div><label class=l>Tone</label><select data-f=tone_type><option value=ctcss '+(c.tone_type==='ctcss'?'selected':'')+'>CTCSS</option>'+
    '<option value=dcs '+(c.tone_type==='dcs'?'selected':'')+'>DCS</option><option value=none '+(c.tone_type==='none'?'selected':'')+'>None</option></select></div>'+
    '<div><label class=l>Tone Hz</label><input data-f=tone_hz type=number step=0.1 value="'+(c.tone_hz??'')+'"></div>'+
    '<div><label class=l>DCS code</label><input data-f=dcs_code value="'+esc(c.dcs_code||'')+'"></div>'+
    '<div><label class=l>PCM listen</label><input data-f=pcm_listen value="'+esc(c.pcm_listen||'')+'"></div>'+
    '<div><label class=l>SDR device</label><select data-f=device_id>'+deviceOptions(did)+'</select></div>'+
    '<div><label class=l>Lat</label><input data-f=lat type=number step=0.0000001 value="'+(c.lat??'')+'"></div>'+
    '<div><label class=l>Lon</label><input data-f=lon type=number step=0.0000001 value="'+(c.lon??'')+'"></div>'+
    '<div class=full><label class=l>Address</label><input data-f=address value="'+esc(c.address||'')+'"></div>'+
    '</div>'+
    '<div class=row>'+
    '<label class=sw><input type=checkbox data-f=enabled '+(c.enabled?'checked':'')+'><i></i>Enabled</label>'+
    '<label class=sw><input type=checkbox data-f=needs_second_dongle '+(c.needs_second_dongle?'checked':'')+'><i></i>Needs 2nd dongle</label>'+
    '</div></div>';
}

function serverCard(s,i){
  const feeds=(s.feeds||[]).map((f,j)=>feedRow(i,j,f)).join('');
  return '<div class=chn data-si="'+i+'">'+
    '<div class=g>'+
    '<div><label class=l>ID</label><input data-sf=id value="'+esc(s.id)+'"></div>'+
    '<div><label class=l>Host</label><input data-sf=host value="'+esc(s.host||'')+'" placeholder=meshrelay.example.net></div>'+
    '<div><label class=l>UDP port</label><input data-sf=port type=number value="'+(s.port||5000)+'"></div>'+
    '<div><label class=l>Agency ID</label><input data-sf=agency value="'+esc(s.agency||'')+'"></div>'+
    '<div class=full><label class=l>Pinned SPK (optional)</label><input data-sf=spk value="'+esc(s.spk||'')+'"></div>'+
    '</div><h3>Feeds</h3>'+feeds+
    '<div class=row><button type=button class=s onclick="addFeed('+i+')">Add feed</button>'+
    '<button type=button class=s onclick="removeServer('+i+')">Remove server</button></div></div>';
}

function feedRow(si,fi,f){
  const opts=(cfg.channels||[]).map(c=>'<option value="'+esc(c.id)+'" '+(c.id===f.channel_id?'selected':'')+'>'+esc(c.name)+'</option>').join('');
  return '<div class=chn data-fi="'+fi+'" style="background:var(--field)">'+
    '<div class=g>'+
    '<div><label class=l>Channel</label><select data-ff=channel_id>'+opts+'</select></div>'+
    '<div><label class=l>LMR username</label><input data-ff=lmr_username value="'+esc(f.lmr_username||'')+'"></div>'+
    '<div><label class=l>LMR password</label><input data-ff=lmr_password type=password placeholder="unchanged if blank"></div>'+
    '<div><label class=l>Zello inject user</label><input data-ff=zello_username value="'+esc(f.zello_username||'')+'"></div>'+
    '<div><label class=l>Zello password</label><input data-ff=zello_password type=password placeholder="unchanged if blank"></div>'+
    '<div><label class=l>Zello mesh ch</label><input data-ff=zello_mesh_channel type=number value="'+(f.zello_mesh_channel||'')+'" placeholder="150-199"></div>'+
    '</div></div>';
}

function readEditors(){
  const out=JSON.parse(JSON.stringify(cfg));
  out.status_listen=$('listen').value.trim();
  out.opus_hz=num($('opus_hz').value);
  out.preroll_ms=num($('preroll').value);
  out.hang_ms=num($('hang').value);
  out.ui_title=$('ui_title').value.trim();
  out.power_min_volts=num($('min_volts').value)||4.8;
  out.power_min_amps=num($('min_amps').value)||2.5;
  const pw=$('con_pw').value;
  if(pw) out.console_password=pw; else delete out.console_password;
  // Merge edits for sticks currently on USB; keep saved rows for unplugged sticks.
  const merged=((cfg.sdr&&cfg.sdr.devices)||[]).map(d=>({...d}));
  const byId={}; merged.forEach((d,i)=>{byId[String(d.id)]=i});
  [...document.querySelectorAll('#sdrEditors .chn[data-dev-id]')].forEach(card=>{
    const get=f=>{const el=card.querySelector('[data-df="'+f+'"]'); return el?el.value:''};
    const id=get('id')||card.dataset.devId;
    const row={id, label:get('label'), serial:get('serial'), mode:get('mode')||'rtl',
      center_mhz:num(get('center_mhz')), gain:num(get('gain'))};
    if(byId[id]!=null) merged[byId[id]]=row; else merged.push(row);
  });
  out.sdr={mode:'rtl', devices:merged};
  if(out.sdr.devices[0]){ out.sdr.mode=out.sdr.devices[0].mode||'rtl'; out.sdr.primary_center_mhz=out.sdr.devices[0].center_mhz; out.sdr.gain=out.sdr.devices[0].gain; }
  if(out.sdr.devices[1]) out.sdr.secondary_center_mhz=out.sdr.devices[1].center_mhz;
  out.channels=[...document.querySelectorAll('#chEditors .chn')].map(card=>{
    const get=f=>{const el=card.querySelector('[data-f="'+f+'"]'); if(!el) return null;
      if(el.type==='checkbox') return el.checked; return el.value};
    const lat=get('lat'), lon=get('lon');
    const did=get('device_id')||'0';
    return {
      id:get('id'), name:get('name'), frequency_mhz:num(get('frequency_mhz')), mode:'NFM',
      tone_type:get('tone_type'), tone_hz:num(get('tone_hz')), dcs_code:get('dcs_code'),
      pcm_listen:get('pcm_listen'), pcm_rate:16000, device_id:did, device_index:num(did)||0,
      enabled:!!get('enabled'), needs_second_dongle:!!get('needs_second_dongle'),
      lat: lat===''||lat==null? null: num(lat),
      lon: lon===''||lon==null? null: num(lon),
      address:get('address')||''
    };
  });
  out.servers=[...document.querySelectorAll('#srvEditors .chn[data-si]')].map(card=>{
    const get=f=>{const el=card.querySelector(':scope > .g [data-sf="'+f+'"]'); return el?el.value:''};
    const feeds=[...card.querySelectorAll('.chn[data-fi]')].map(fr=>{
      const gf=f=>{const el=fr.querySelector('[data-ff="'+f+'"]'); return el?el.value:''};
      const zch=gf('zello_mesh_channel');
      return {
        channel_id:gf('channel_id'), lmr_username:gf('lmr_username'), lmr_password:gf('lmr_password'),
        zello_username:gf('zello_username'), zello_password:gf('zello_password'),
        zello_mesh_channel: zch?num(zch):0
      };
    });
    return {id:get('id'), host:get('host'), port:num(get('port'))||5000, agency:get('agency'), spk:get('spk'), feeds};
  });
  return out;
}

function addServer(){
  cfg.servers=cfg.servers||[];
  cfg.servers.push({id:'server'+(cfg.servers.length+1), host:'', port:5000, agency:'', feeds:[]});
  markDirty(); renderEditors();
}
function removeServer(i){cfg.servers.splice(i,1); markDirty(); renderEditors()}
function addFeed(si){
  const ch=(cfg.channels||[])[0];
  cfg.servers[si].feeds=cfg.servers[si].feeds||[];
  cfg.servers[si].feeds.push({channel_id:ch?ch.id:'', lmr_username:'', lmr_password:''});
  markDirty(); renderEditors();
}
async function reloadCfg(){
  cfg=await api('/api/config');
  clearDirty(); renderEditors();
}
async function saveCfg(){
  try{
    const body=readEditors();
    const j=await api('/api/config',{method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)});
    toast(j.message||'saved'); clearDirty();
    setTimeout(reloadAll, 2000);
  }catch(e){toast(String(e.message||e))}
}
async function refreshStatus(){
  try{
    const [st,sys]=await Promise.all([api('/api/status'), api('/api/system')]);
    $('hver').textContent=sys.version||'dev';
    const usbKey=JSON.stringify(sys.sdr_usb||[]);
    const usbChanged=usbKey!==JSON.stringify(lastUSB||[]);
    lastUSB=sys.sdr_usb||[];
    renderOverview(st,sys);
    if(usbChanged||!$('sdrEditors').dataset.ready){
      renderSDREditors();
      $('sdrEditors').dataset.ready='1';
    }
    const tCls=sys.temp_status==='hot'?'bad':(sys.temp_status==='warm'?'warn':(sys.temp_status==='normal'?'ok':''));
    const tSub=sys.temp_status==='normal'?'in range':(sys.temp_status==='warm'?'warm':(sys.temp_status==='hot'?'above range':'CPU'));
    const pCls=sys.power_status==='low'?'bad':(sys.power_status==='warn'?'warn':(sys.power_status==='ok'?'ok':''));
    let pVal='—';
    if(sys.volts_known&&sys.amps_known) pVal=sys.volts.toFixed(2)+' V · '+sys.amps.toFixed(2)+' A';
    else if(sys.volts_known) pVal=sys.volts.toFixed(2)+' V';
    else if(sys.amps_known) pVal=sys.amps.toFixed(2)+' A';
    else if(sys.power_status==='ok') pVal='stable';
    else if(sys.power_status==='low') pVal='low';
    const pSub=sys.power_status==='ok'?'enough power':(sys.power_status==='low'?'below minimum':(sys.power_status==='warn'?'was low':'no meter'));
    $('sysMet').innerHTML=
      tile('','Host',sys.hostname||'—',sys.os+'/'+sys.arch)+
      tile(tCls,'Temp',sys.temp_f?sys.temp_f.toFixed(1)+' °F':'—',tSub,tempBar(sys.temp_f))+
      tile(pCls,'Supply',pVal,pSub)+
      tile('','Disk',sys.disk_free_gb?sys.disk_free_gb.toFixed(1)+' GB free':'—',
        sys.disk_total_gb?sys.disk_total_gb.toFixed(1)+' GB total':'');
    if($('pwrMsg')) $('pwrMsg').textContent=sys.power_detail||'';
    if($('pwrAdvice')) $('pwrAdvice').textContent=sys.power_advice||'';
    $('s_sys').textContent=sys.version||'';
    if($('s_sdr')&&cfg&&cfg.sdr){
      const n=(lastUSB||[]).length;
      $('s_sdr').textContent=n+' on USB';
    }
    if(sys.update_available){
      $('updBanner').className='upd';
      $('updBanner').textContent='Update available: '+sys.local_rev+' → '+sys.remote_rev;
      $('updBanner').classList.remove('hide');
    } else $('updBanner').classList.add('hide');
  }catch(e){}
}
async function checkUpdate(){try{const j=await api('/api/update/check',{method:'POST'});$('updMsg').textContent=j.message;toast(j.message)}catch(e){toast(String(e.message||e))}}
async function installUpdate(){try{const j=await api('/api/update/install',{method:'POST'});$('updMsg').textContent=j.message;toast(j.message)}catch(e){toast(String(e.message||e))}}
async function restart(){try{const j=await api('/api/restart',{method:'POST'});toast(j.message)}catch(e){toast(String(e.message||e))}}
async function refreshLogos(){
  try{
    const logos=await api('/api/logos');
    const mt={};
    (logos||[]).forEach(l=>{mt[l.channel_id]=l.mtime||1});
    (cfg.channels||[]).forEach(c=>{c._logo=mt[c.id]||0});
    const ordered=(cfg.channels||[]).filter(c=>c._logo);
    $('brandLogos').innerHTML=ordered.map(c=>'<img alt="" src="/api/logo?channel='+encodeURIComponent(c.id)+'&v='+c._logo+'">').join('');
    if($('logoEditors')) $('logoEditors').innerHTML=(cfg.channels||[]).map(c=>logoRow(c)).join('');
    const n=ordered.length;
    if($('s_brand')) $('s_brand').textContent=(cfg.ui_title||'MeshRelay Feeder')+(n?' · '+n+' logo'+(n===1?'':'s'):'');
    document.querySelectorAll('[data-logo-file]').forEach(el=>{
      el.onchange=async ()=>{
        const file=el.files&&el.files[0]; if(!file) return;
        try{
          await api('/api/logo?channel='+encodeURIComponent(el.dataset.logoFile),{method:'POST',headers:{'Content-Type':file.type||'application/octet-stream'},body:file});
          toast('Logo saved'); await refreshLogos();
        }catch(e){toast(String(e.message||e))}
      };
    });
    document.querySelectorAll('[data-logo-del]').forEach(el=>{
      el.onclick=async ()=>{
        try{
          await api('/api/logo?channel='+encodeURIComponent(el.dataset.logoDel),{method:'DELETE'});
          toast('Logo removed'); await refreshLogos();
        }catch(e){toast(String(e.message||e))}
      };
    });
  }catch(e){}
}
async function reloadAll(){await reloadCfg(); await refreshLogos(); await refreshStatus()}
reloadAll(); statusTimer=setInterval(refreshStatus, 2000);
</script></body></html>`
