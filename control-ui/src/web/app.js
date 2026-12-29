'use strict'
;(()=>{
const $=s=>document.querySelector(s), $$=s=>Array.from(document.querySelectorAll(s))
const esc=s=>String(s??'').replace(/[&<>"']/g,x=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[x]))
const paths={
 home:'M3 4h7v7H3zM14 4h7v5h-7zM3 15h7v5H3zM14 13h7v7h-7z',
 tune:'M4 6h3m4 0h9M4 12h9m4 0h3M4 18h5m4 0h7M7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0m6 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0m-4 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0',
 persona:'M5 22v-2a5 5 0 0 1 5-5h3a5 5 0 0 1 5 5v2M7 7a4.5 4.5 0 1 0 9 0 4.5 4.5 0 1 0-9 0',
 route:'M4 6h5c4 0 4 12 8 12h4m-3-3 3 3-3 3M4 18h4l2-2M14 8l2-2h5m-3-3 3 3-3 3',
 voice:'M3 10v4m4-8v12m5-16v20m5-14v8m4-6v4',
 budget:'M3 4v16h18M8 15v-4m5 4V5m5 10V8',
 journal:'M5 3h14q1 0 1 1v16q0 1-1 1H5q-1 0-1-1V4q0-1 1-1ZM8 8h8m-8 4h8m-8 4h4',
 backups:'M3 11a9 9 0 1 1 3 8M3 5v6h6m3-4v5l3 2',
 lock:'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3m-4 4v3',
 shield:'M12 2 4 5v6c0 5 3 8 8 11 5-3 8-6 8-11V5zM8.5 11.8l2.4 2.4 4.9-5',
 logout:'M11 3H5q-2 0-2 2v14q0 2 2 2h6m5-14 5 5-5 5M9 12h12',
 refresh:'M20 9a8.5 8.5 0 0 0-15-2L3 10m0-6v6h6m-5 5a8.5 8.5 0 0 0 15 2l2-3m0 6v-6h-6',
 more:'M5 12a.8.8 0 1 0 .1 0M12 12a.8.8 0 1 0 .1 0M19 12a.8.8 0 1 0 .1 0',
 down:'m6 9 6 6 6-6',right:'m9 6 6 6-6 6',arrow:'M4 12h16m-6-6 6 6-6 6',x:'M6 6l12 12M18 6 6 18',
 temp:'M14 13.5a4.6 4.6 0 1 1-5 0V5a2.5 2.5 0 0 1 5 0ZM11.5 10v7.5M18 6h2m-2 4h2',
 time:'M3 12a9 9 0 1 1 18 0 9 9 0 1 1-18 0m9-5v5l4 2',disk:'M3 13h18v7H3zm0 0 3-9h12l3 9M6 16.5h.2m3 0h.2',
 night:'M20.7 14.6A9 9 0 0 1 9.4 3.3a9 9 0 1 0 11.3 11.3Z',
 guest:'M2 20v-1a5 5 0 0 1 5-5h3a5 5 0 0 1 5 5v1M5 7a3.5 3.5 0 1 0 7 0 3.5 3.5 0 1 0-7 0m11-3a3.5 3.5 0 0 1 0 6.5M17 14a5 5 0 0 1 5 5v1',
 eco:'M4 16C2 7 12 8 20 3c2 11-3 18-13 15M3 21l12-11',
 normal:'M3 12a9 9 0 1 1 18 0 9 9 0 1 1-18 0M8 11v2m4-6v10m4-7v4',
 prev:'M5 5v14M19 5 8 12l11 7Z',next:'M19 5v14M5 5l11 7-11 7Z',pause:'M7 5h3v14H7zM14 5h3v14h-3z',
 sound:'M4 9v6h4l5 4V5L8 9ZM16 9a4 4 0 0 1 0 6m2.8-9a8 8 0 0 1 0 12',
 day:'M5 18a2.5 2.5 0 1 1 0 .1ZM10 18V5l10-2v12m-5 0a2.5 2.5 0 1 1 0 .1ZM10 9l10-2',
 liked:'M12 21 3.5 12C-1 6 7-1 12 6c5-7 13 0 8.5 6Z', blend:'M2 12a7 7 0 1 0 14 0 7 7 0 1 0-14 0M8 12a7 7 0 1 0 14 0 7 7 0 1 0-14 0',
 add:'M5 12h14M12 5v14',check:'m4 12 5 5L20 6',
 mic:'M9 5a3 3 0 0 1 6 0v7a3 3 0 0 1-6 0ZM5 11a7 7 0 0 0 14 0m-7 7v4m-4 0h8',
 server:'M3 4h18v6H3zM3 14h18v6H3zM6.5 7H7m-.5 10H7'
}
const ico=k=>`<svg class="ico" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linejoin="round" stroke-linecap="round"><path d="${paths[k]||paths.voice}"/></svg>`
const sections={home:'Обзор',tune:'Кастомизация',persona:'Личность и речь',route:'Маршрутизация',voice:'Голос и TTS',budget:'Модели и бюджет',journal:'Журнал',backups:'Бэкапы и откат'}
const names={'persona-core':'Основа','persona-primary':'Обычные ответы','persona-advanced':'Глубокий разбор',options:'Кастомизация',policy:'Параметры моделей',language:'Память и лексика',external:'Озвучка',rules:'Маршрутизация',voice:'Параметры Piper',display:'Экран и кольцо',nodes:'Доп. серверы'}
const modes={normal:'Джарвис',guest:'Гости',night:'Ночной',eco:'Экономия'}
const lists={day:'Daylist',dj:'DJ',liked:'Любимые',blend:'Синтез',prev:'Назад',next:'Дальше',pause:'Пауза'}
const hints=['Прямо и спокойно','Сухая ирония','Не более двух фраз','По-дружески','По делу','Самоирония']
const audioState={[-1]:'Нет данных',0:'Нет сессии',1:'Остановлен',2:'На паузе',3:'Играет',6:'Загрузка',7:'Ошибка'}
const date=n=>n?new Date(n*1000).toLocaleString('ru-RU',{day:'2-digit',month:'2-digit',year:'2-digit',hour:'2-digit',minute:'2-digit'}):'—'
const time=n=>n?new Date(n*1000).toLocaleTimeString('ru-RU',{hour12:false}):'—'
const unit=(n,u)=>Number.isFinite(n)?Number(n.toFixed(1)).toLocaleString('ru')+' '+u:'—'
const life=n=>Number.isFinite(n)?(n>=86400?Math.floor(n/86400)+' д ':'')+(n>=3600?Math.floor(n%86400/3600)+' ч ':'')+(n>=60?Math.floor(n%3600/60)+' мин':Math.floor(n)+' с'):'—'
const label=(s,c='off')=>`<span class="tag ${c}">${esc(s)}</span>`
const dot=c=>`<i class="dot ${c}" aria-hidden="true"></i>`
const pill=(s,c='')=>`<span class="chip ${c}">${dot('')}${esc(s)}</span>`
const info=(s,m)=>`<div class="infoRow"><span>${esc(s)}</span><span>${m}</span></div>`
const sec=(title,body,tag='',icon='')=>`<article class="card"><div class="row heading"><h2>${icon?ico(icon):''}${esc(title)}</h2>${tag}</div>${body}</article>`
const stat=(name,v,desc='')=>`<div><small>${esc(name)}</small><div class="big">${esc(v??'—')}</div>${desc?`<small>${esc(desc)}</small>`:''}</div>`
const btn=(id,s,k='',c='',attr='')=>`<button class="${c}" data-action="${id}" ${attr}>${k?ico(k):''}${esc(s)}</button>`
const input=(id,caption,value,attrs='')=>`<label class="field">${esc(caption)}<input id="${id}" value="${esc(value)}" ${attrs}></label>`
const intInput=(id,caption,v,min,max)=>input(id,caption,v,`type="number" min="${min}" max="${max}" step="1" required`)
const opts=(choices,v)=>Object.entries(choices).map(([k,l])=>`<option value="${esc(k)}" ${v===k?'selected':''}>${esc(l)}</option>`).join('')
const select=(id,s,v,choices)=>`<label class="field">${esc(s)}<select id="${id}">${opts(choices,v)}</select></label>`
const toggle=(id,v,s)=>`<label class="switch"><input type="checkbox" role="switch" aria-label="${esc(s)}" id="${id}" ${v?'checked':''}></label>`
const setting=(id,v,title,desc)=>`<div class="setting"><div><h3>${esc(title)}</h3><small>${esc(desc)}</small></div>${toggle(id,v,title)}</div>`
const range=(id,caption,v,min,max,step=1)=>`<label class="field"><span class="row">${esc(caption)}<output for="${id}" class="number cyan">${v}</output></span><input id="${id}" type="range" min="${min}" max="${max}" step="${step}" value="${v}"></label>`
const tabs=(k,opts,active,cls='')=>`<div class="tabs ${cls}">${Object.entries(opts).map(([id,v])=>btn(k+':'+id,v,'',active===id?'on':'',`aria-pressed="${active===id}"`)).join('')}</div>`
const save=(k,n='Сохранить',d='')=>`<div class="footerbtn"><small>${esc(d)}</small>${btn('save:'+k,n,'check','primary')}</div>`
const empty=s=>`<div class="empty">${esc(s)}</div>`
const val=id=>$('#'+id).value, checked=id=>$('#'+id).checked
const number=id=>{const el=$('#'+id);if(!el.reportValidity())throw Error('Проверьте значение поля');return el.valueAsNumber}
const txt=(id,s)=>{const el=$(id);if(el)el.textContent=s}
const html=(id,s)=>{const el=$(id);if(el)el.innerHTML=s}
const newView=s=>html('#view',s)
const copy=v=>JSON.parse(JSON.stringify(v))
let csrf='',signed=false,current='home',docs={},board={},generation=0,pollTimer=0,busy=false,url='',dirty=false,shown=0,tab='persona-core',svc='*',period='0',source='all',latest={},filter='all',flag=false,editing=false,activate=0
let foreground=null
function toast(text,bad=false){
 clearTimeout(shown);let el=$('#toast');el.textContent=text;el.hidden=false;el.className=bad?'bad':''
 shown=setTimeout(()=>el.hidden=true,bad?7300:3100)
}
function confirmAction(title,message,action='Подтвердить',risk=false,detail=''){
 const d=$('#dialog');if(d.open)return Promise.resolve(false)
 d.classList.toggle('wide',!!detail)
 txt('#confirmTitle',title);txt('#message',message);html('#details',detail)
 txt('#ok',action);$('#ok').className=risk?'caution':'primary';d.returnValue='cancel'
 return new Promise(resolve=>{d.addEventListener('close',()=>{html('#details','');resolve(d.returnValue==='ok')},{once:true});d.showModal()})
}
async function call(path,body,signal){
 const opt={method:body?'POST':'GET',cache:'no-store',credentials:'same-origin',redirect:'error',signal}
 if(body){opt.headers={'Content-Type':'application/json','X-Jarvis-CSRF':csrf};opt.body=JSON.stringify(body)}
 let res
 try{res=await fetch('/api/'+path,opt)}catch(e){throw e.name==='AbortError'?e:Error('Связь с панелью потеряна. Проверьте проброс порта.')}
 if(res.status===401&&path==='run'){await start();throw Error('Сессия закончилась. Войдите ещё раз.')}
 if(res.ok&&res.headers.get('Content-Type')==='audio/wav')return await res.blob()
 const v=await res.json()
 if(!res.ok||!v.ok)throw Error(v.error||'Сервис не подтвердил действие')
 return v
}
const run=async(op,fields={},signal)=>(await call('run',{op,...fields},signal)).data
const write=(op,args={})=>run(op,{...args,confirm:op})
const read=async item=>run('read',{item})
function revoke(){if(url){URL.revokeObjectURL(url);url=''}}
function clearSession(){
 signed=false;generation++;dirty=false;csrf='';docs={};latest={};board={};revoke();stop()
 $('#shell').hidden=true;$('#lock').hidden=false;newView('');$('#password').value=''
 $$('dialog[open]').forEach(d=>d.close());$('#login').hidden=true;$('#check').hidden=true
}
async function start(){
 clearSession();txt('#accessError','')
 try{
  const v=await call('session');csrf=v.csrf
  if(v.signed){await open();return}
  $('#login').hidden=!v.ready;$('#check').hidden=v.ready
  txt('#welcome',v.ready?'Используйте пароль этого устройства.':'Панель закрыта. Задайте первый пароль через утилиту на Mac и проверьте соединение ещё раз.')
 }catch(e){txt('#accessError',e.message);$('#check').hidden=false}
}
async function open(){
 signed=true;$('#lock').hidden=true;$('#shell').hidden=false
 const k=location.hash.slice(1)
 await navigate(Object.hasOwn(sections,k)?k:'home',true)
}
$('#login').onsubmit=async e=>{
 e.preventDefault(); const b=$('#login button');b.disabled=true;txt('#accessError','')
 try{const v=await call('login',{password:val('password')});csrf=v.csrf;$('#password').value='';await open()}
 catch(e){txt('#accessError',e.message);$('#password').select();$('#check').hidden=false}
 finally{b.disabled=false}
}
$('#check').onclick=start
async function signOut(){if(!await discard())return
 try{await call('logout',{});clearSession();await start()}catch(e){toast(e.message,true)}
}
$('#logout').onclick=signOut
const navbtn=(k,v,active)=>btn('nav:'+k,v,k,active?'active':'',active?'aria-current="page"':'')
function menu(){
 const row=([k,v])=>navbtn(k,v,k===current)
 html('#navigation',Object.entries(sections).map(([k,v],i)=>(i===1?'<div class="overline">Настройка</div>':i===6?'<div class="overline">Система</div>':'')+row([k,v])).join(''))
 const fast={home:'Обзор',tune:'Режимы',voice:'Голос',journal:'Журнал'}
 html('#dock',Object.entries(fast).map(row).join('')+btn('more','Ещё','more',Object.hasOwn(fast,current)?'':'active'))
 html('#extra',Object.entries(sections).map(row).join('')+btn('logout','Выйти','logout'))
 html('#trust',ico('shield')+'<span>Локальный доступ<br><small>Jarvis Control · v1.0</small></span>')
 txt('#title',sections[current]);document.title=sections[current]+' · Jarvis Control'
}
$$('button[aria-label="Закрыть"]').forEach(b=>b.innerHTML=ico('x'))
html('#refresh',ico('refresh'));html('#logout',ico('logout')+'Выйти')
function stop(){clearTimeout(pollTimer);if(foreground){foreground.abort();foreground=null}}
const visible=()=>document.visibilityState==='visible'&&signed
function schedule(){clearTimeout(pollTimer);if(visible())pollTimer=setTimeout(refresh,4800)}
document.addEventListener('visibilitychange',()=>{if(visible())refresh();else stop()})
window.addEventListener('pagehide',stop);window.addEventListener('pageshow',e=>{if(e.persisted)start()})
window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue=''}})
async function discard(){return !dirty||confirmAction('Оставить изменения?','На этом экране остались несохранённые поля. При переходе они будут потеряны.','Не сохранять',true)}
const v=k=>docs[k].value
const meta=()=>board.station?.meta||{}
const nodeList=()=>board.nodes||[]
const service=id=>nodeList().filter(n=>n.probe!=='http').flatMap(n=>n.services).find(s=>s.id===id)
const nodeState={online:['В сети',''],degraded:['Проверить','warn'],offline:['Нет связи','err']}
const activeMode=()=>board.station?.bridge?.routing_default_route==='yandex'?'eco':meta().mode
function updateTop(error){
 const has=!error&&board.online,ok=has&&board.station?.mic&&board.station?.bridge&&board.station?.meta?.ok&&nodeList().every(n=>n.status==='online')
 const s=error?'Нет связи':!has?'Станция недоступна':ok?'Система в норме':'Есть предупреждения'
 html('#link',`<span class="status">${dot(error?'danger':ok?'good':'warning')}${s}</span>`)
 txt('#stamp',board.ts?'Обновлено в '+time(board.ts):'')
 const msg=error||(!has?'Проверьте отдельный SSH-канал панели. Данные Станции сейчас недоступны.':board.nodes_error?'Список доп. серверов: '+board.nodes_error:'')
 $('#warn').hidden=!msg;txt('#warn',msg)
 if(current==='home')html('#actions',btn('nav:tune',modes[activeMode()]||'Режимы',activeMode()||'tune','ghost'))
}
async function refresh(){
 if(!visible()||busy||editing){schedule();return}
 if(foreground)return
 const c=new AbortController(),turn=generation;foreground=c
 try{
  const a=await run('board',{},c.signal)
  if(!visible()||turn!==generation)return
  board=a;updateTop()
  if(current==='home')home()
  if(current==='persona')renderHints()
  if(current==='budget')modelState()
  const op=current==='journal'||current==='voice'?'events':current==='budget'?'budget':''
  if(op){const data=await run(op,{},c.signal);if(!visible()||turn!==generation)return;latest=data;dynamic()}
 }catch(e){if(e.name!=='AbortError'&&turn===generation)updateTop(e.message)}
 finally{if(foreground===c){foreground=null;schedule()}}
}
$('#refresh').onclick=()=>{if(!$('#view').childElementCount||$('#retry'))navigate(current,true);else refresh()}


function meter(caption,l,p,c=''){
 const ok=Number.isFinite(p)
 return `<div class="meter"><div class="row"><span>${caption}</span><span class="number">${esc(l)}</span></div><progress aria-label="${caption}" class="${c}" max="100" value="${ok?Math.max(0,Math.min(100,p)):0}"></progress></div>`
}
function host(n){
 const m=n.metrics,station=n.kind==='primary-speaker'
 const part=(x,y)=>x===null||!y?NaN:100*x/y
 const ramPart=part(m.ram_avail_mib,m.ram_total_mib)
 return `<article class="card node ${station?'':'server'}"><div class="row"><h2>${esc(n.title)}</h2>${pill(...(nodeState[n.status]||nodeState.offline))}</div>
 <div class="nodebody"><div class="device"><img width="160" height="172" src="/${station?'speaker':'server'}.svg" alt="">${station&&board.ts?`<time>${time(board.ts).slice(0,5)}</time>`:''}</div>
 <div class="meters">${meter('Процессор',unit(m.cpu_pct,'%'),m.cpu_pct,m.cpu_pct>82?'amber':'')}
 ${meter('Свободно ОЗУ',unit(m.ram_avail_mib,'МиБ'),ramPart,ramPart<10?'amber':'blue')}
 ${meter('Свободно swap',m.swap_total_mib===0?'Нет swap':unit(m.swap_free_mib,'МиБ'),part(m.swap_free_mib,m.swap_total_mib),'gray')}</div></div>
 <div class="nodefoot">${[['temp',m.temp_source==='battery'?'Температура аккумулятора':'Термодатчик',unit(m.temp_c,'°C')],['disk','Свободно на диске',unit(m.disk_free_mib===null?NaN:m.disk_free_mib/1024,'ГиБ')],['time','Время работы',life(m.uptime_s)]].map(([i,s,z])=>`<span title="${s}" class="number">${ico(i)}${esc(z)}</span>`).join('')}</div></article>`
}
const health={ok:['good','good','OK'],down:['danger','warning','Сбой'],unknown:['warning','warning','—']}
function serviceList(){
 const list=nodeList(),all=list.flatMap(n=>n.services),pick=list.some(n=>n.id===svc)?svc:'*'
 const rows=list.filter(n=>pick==='*'||n.id===pick).flatMap(n=>n.services).map(s=>{
  const [mark,tone,word]=health[s.health]||health.unknown
  return `<tr><td><span class="smflex">${dot(mark)}<strong>${esc(s.title)}</strong></span></td><td class="number">${s.pid??'—'}</td><td class="number hideMd">${s.rss_mib??'—'}</td><td class="number hideXS">${life(s.uptime_s)}</td><td class="number"><span class="${tone}">${s.http_code??word}</span></td></tr>`}).join('')
 const names=Object.fromEntries([['*','Все'],...list.map(n=>[n.id,n.kind==='primary-speaker'?n.title:n.name])])
 return `<article class="card servicebox"><div class="row"><h2>Сервисы</h2><span class="summary">${all.filter(s=>s.health==='ok').length}/${all.length}</span>${tabs('svc',names,pick)}</div>
 <table class="table"><thead><tr><th>Процесс</th><th>PID</th><th class="hideMd">RSS, МиБ</th><th class="hideXS">В работе</th><th>Статус</th></tr></thead>
 <tbody>${rows}</tbody></table><div class="row bottom"><span>${board.station?.mic?'Микрофон в норме · '+board.station.takes+' образцов':'Нет подтверждения микрофона'}</span>${btn('nav:journal','Журнал','right','flat')}</div></article>`
}
function presets(full=false){
 const m=meta().mode,eco=board.station?.bridge?.routing_default_route==='yandex'
 return `<div class="modes ${full?'full':''}">${Object.entries(modes).map(([key,name])=>{
 const on=key==='eco'?eco:m===key
 return btn('mode:'+key,name,key,on?'on':'',`aria-pressed="${on}" ${!board.online?'disabled':''}`)
 }).join('')}</div>`
}
function spotify(){
 const a=board.station?.audio||{},offline=service('router')?.health!=='ok', vol=a.volume>=0?a.volume:null
 const logo='<svg class="logo" aria-hidden="true" viewBox="0 0 32 32"><circle cx="16" cy="16" r="15" fill="currentColor"/><g stroke="#102221" fill="none" stroke-linecap="round"><path d="M6.8 11.6Q16 8.6 25.2 13.3" stroke-width="2.8"/><path d="M8.4 16.2Q16 13.8 23.8 18.1" stroke-width="2.4"/><path d="M9 20.8Q15 18.7 22.2 22.4" stroke-width="2"/></g></svg>'
 const locked=offline?'disabled':''
 return `<article class="card spotify"><div class="row"><h2>${logo}Spotify TV</h2>${pill(audioState[a.state]||'Нет данных',a.state===3?'':'off')}</div>
 <div class="control">${['prev','pause','next'].map(k=>btn('transport:'+k,'',k,'icon '+k,`title="${lists[k]}" aria-label="${lists[k]}" ${locked}`)).join('')}</div>
 <div class="loud" title="Громкость динамика">${ico('sound')}<progress max="100" value="${vol??0}" aria-label="Громкость"></progress><span class="number">${a.mute?'Выкл.':vol===null?'—':vol+'%'}</span></div>
 <div class="playlists">${['day','dj','liked','blend'].map(k=>btn('transport:'+k,lists[k],k,'',locked)).join('')}</div></article>`
}
function home(){
 const old=document.activeElement?.dataset?.action
 const h=board.station?.bridge,r=board.tts
 newView(`<div class="cards">${nodeList().map(host).join('')}</div><div class="panelrow">${serviceList()}<div class="stack mini-col">${spotify()}
 <article class="card minimodes"><div class="row"><h2>Быстрые режимы</h2>${btn('nav:tune','','tune','flat icon','aria-label="Настроить режимы"')}</div>${presets()}</article>
 <article class="card"><div class="row"><h2>Озвучка</h2>${label(h?.external_tts_enabled?'Piper':'Яндекс',h?.external_tts_enabled?'info':'off')}</div>
 ${info('Голос',esc(h?.external_tts_enabled?(r?.voice==='puriso'?'Puriso Medium':r?.voice==='dmitri'?'Дмитрий Medium':'—'):(h?'Алиса':'—')))}
 ${info('Ответы Яндекса',h?.replace_yandex_tts?'По содержанию':h?'Алиса':'—')}
 ${info('Маршруты',h?`<span class="number">${h.routing_rules} правил</span>`:'—')}</article></div></div>`)
 if(old)$$('#view button').find(el=>el.dataset.action===old)?.focus({preventScroll:true})
}
function dictRow(x){
 return `<div class="fieldrow pair"><input value="${esc(x.from)}" maxlength="32" placeholder="Слово" aria-label="Исходное слово"><input value="${esc(x.to)}" maxlength="48" placeholder="Произношение" aria-label="Произношение">${btn('del','','x','flat icon','aria-label="Удалить слово"')}</div>`
}
const phrases=['проверка связи','ты на связи','дай знак','слышно меня'],replies=['Я на связи.','Слышу вас.','На связи.','Я здесь.']
const arrayOptions=(x,v)=>opts(Object.fromEntries(x.map(t=>[t,t])),v)
function macroRow(x){
 return `<div class="fieldrow four macro">${toggle('macro'+activate++,x.enabled,'Включить макрос')}<select aria-label="Фраза">${arrayOptions(phrases,x.phrase)}</select><select aria-label="Ответ">${arrayOptions(replies,x.reply)}</select>${btn('del','','x','flat icon','aria-label="Удалить макрос"')}</div>`
}
function customization(){
 const o=v('options'),p=o.preview,n=o.night
 const preview=`<div class="preview"><svg role="img" aria-label="Кольцо" viewBox="0 0 140 54"><ellipse cx="70" cy="27" rx="64" ry="21" fill="none" stroke-width="6" id="ring"/></svg><output id="clockPreview">${time(board.ts).slice(0,5)}</output></div>`
 newView(`<article class="card fields"><h2>Быстрые режимы</h2>${presets(true)}<small>Гости и ночной стиль сменяют друг друга. Экономия независимо переводит обычные разговоры в Яндекс. Явный запрос «подумай» остаётся в DeepSeek.</small></article>
 <div class="equal"><div class="section">
 ${sec('Поведение',setting('guest',o.guest.enabled,'Гостевой режим','Нейтральная речь без мата и зеркальных ответов.')+
 setting('greeting',o.greeting.enabled,'Приветствие','Локальный ответ на «поприветствуй гостей».')+
 setting('speech',o.speech.enabled,'Стиль ответа','Дополнительная инструкция для языковых моделей.')+select('style','Длина ответа',o.speech.style,{brief:'Коротко',detailed:'Подробнее'}))}
 ${sec('Ночной режим',setting('night',n.enabled,'Только стиль речи','По часам Станции. Звук, подсветка и музыка не изменятся.')+`<div class="duo">${input('start','Начало',n.start,'type="time"') }${input('end','Конец',n.end,'type="time"')}</div>`,'','night')}
 ${sec('Вид Станции',`<div class="fields">${preview}
 <div class="duo">${input('ringColor','Кольцо · fb5',p.ring_color,'type="color"')}${input('clockColor','Часы · fb4',p.clock_color,'type="color"')}</div>
 ${range('light','Яркость, %',p.brightness_pct,0,100)}
 ${range('nightLight','Ночная яркость, %',n.brightness_preview_pct,0,35)}
 ${range('nightVol','Ночная громкость, %',n.volume_preview_pct,0,35)}
 <small>Образец хранится в настройках. Физические fb4, fb5 и громкость не меняются.</small></div>`,label('Предпросмотр','warn'))}
 </div><div class="section">
 ${sec('Произношение',setting('pronunciation',o.pronunciation.enabled,'Словарь роутера','До 32 замен для голосовых ответов. Системный словарь моста сохраняется.')+`<div class="stack"><div class="stack" id="pairs">${o.pronunciation.words.map(dictRow).join('')}</div><div>${btn('word','Добавить слово','add')}</div></div>`)}
 ${sec('Голосовые макросы',setting('macros',o.macros.enabled,'Локальные ответы','Только точные фразы из разрешённого списка. Музыку и устройства не затрагивают.')+`<div class="stack"><div id="macroList" class="stack">${o.macros.items.map(macroRow).join('')}</div><div>${btn('macro','Добавить макрос','add')}</div></div>`,label('Без API','ok'))}
 <article class="card stack"><h2>Сохранение</h2><p>Настройки проверяются целиком. Перед записью создаётся снимок.</p>${save('options','Сохранить настройки')}</article>
 </div></div>`)
 previewColors()
}
function previewColors(){
 const a=$('#ring');if(!a)return
 a.setAttribute('stroke',val('ringColor'));a.setAttribute('opacity',number('light')/100)
 const time=$('#clockPreview');time.style.color=val('clockColor');time.style.opacity=Math.max(.05,number('nightLight')/35)
}
function getOptions(){
 const o=copy(v('options'))
 for(const k of ['guest','greeting','night','speech','pronunciation','macros'])o[k].enabled=checked(k)
 Object.assign(o.night,{start:val('start'),end:val('end'),brightness_preview_pct:number('nightLight'),volume_preview_pct:number('nightVol')})
 Object.assign(o.preview,{clock_color:val('clockColor').toUpperCase(),ring_color:val('ringColor').toUpperCase(),brightness_pct:number('light')})
 o.speech.style=val('style')
 o.pronunciation.words=$$('.pair').map(el=>({from:el.children[0].value.trim(),to:el.children[1].value.trim()}))
 o.macros.items=$$('.macro').map(el=>({enabled:el.querySelector('input').checked,phrase:el.children[1].value,reply:el.children[2].value}))
 return o
}


const pending=new Set()
function mark(key){pending.add(key);dirty=true}
function clearMark(key){pending.delete(key);dirty=pending.size!==0}
function persona(){
 const lang=v('language'),policy=v('policy')
 const show=`<div class="stack"><div id="turn"></div><div id="memory"></div>${btn('forget','Очистить повторы','backups')}</div>`
 newView(`<div class="columns"><div class="section">
 ${sec('Системные инструкции',`<div class="fields" data-key="prompt"><div id="editTabs"></div><label class="field"><span class="row"><span class="number" id="file"></span><small id="size"></small></span><textarea id="textEdit" autocorrect="off" spellcheck="false" autocomplete="off" maxlength="65000"></textarea></label><p class="thin">Оценка по длине русского текста. Фактические токены зависят от модели и контекста.</p><div id="promptBtns"></div></div>`)}
 ${sec('Зеркальный режим',`<div class="fields" data-key="policy">${intInput('sticky','Сколько следующих реплик сохраняют тон',policy.profanity_sticky_turns,0,100)}
 <div>${setting('direct',policy.route_profanity_to_think,'Сразу отправлять в DeepSeek','Для фраз с матом при активном зеркале.') }
 ${setting('fallback',policy.profanity_fallback_to_think,'Повторить в DeepSeek после отказа','При блокировке GigaChat возможен дополнительный платный запрос.')}</div>
 ${save('policy','Сохранить маршруты')}</div>`)}
 </div><div class="section">
 ${sec('Лексика',`<div class="fields" data-key="language">${select('lang','Допустимая речь',lang.profanity,{mirror:'Зеркально',off:'Без мата',contextual:'По контексту',free:'Свободно'})}<p class="thin">В гостевом режиме действует запрет на мат независимо от выбранного значения.</p>${save('language','Сохранить лексику')}</div>`)}
 ${sec('Память речи',show,'','persona')}
 </div></div>`)
 editPrompt();renderHints()
}
function editPrompt(){
 const opts={'persona-core':'Основа','persona-primary':'Обычный','persona-advanced':'Глубокий'}
 html('#editTabs',tabs('prompt',opts,tab,'wide'))
 txt('#file',({'persona-core':'core_jarvis.md','persona-primary':'primary_core.md','persona-advanced':'advanced_core.md'})[tab])
 $('#textEdit').value=v(tab)
 html('#promptBtns',save(tab,'Сохранить текст'));countChars()
}
function countChars(){
 const chars=Array.from(val('textEdit')).length
 txt('#size',chars+' зн. · ≈ '+Math.ceil(chars/3.3)+' ток.')
}
function renderHints(){
 const a=meta(),l=v('language'),hint=hints[a.hint]
 html('#turn',`<div class="inset"><small>Последняя подсказка тона</small><h3 class="cyan">${esc(hint||'Пока нет данных')}</h3></div>`)
 html('#memory',info('Начала ответов',esc((a.openings??l.openings)+' / 8'))+info('Шутки',esc((a.jokes??l.jokes)+' / 5'))+info('Обращение',esc(a.address??l.address)||'—')+info('Осталось ходов',esc(a.remaining??'—')))
}
const editable=i=>[2,5,6,7,8,9].includes(i)
function routing(){
 const r=v('rules')
 const rows=r.rules.map((x,i)=>`<details><summary><span class="idx number">${String(i).padStart(2,'0')}</span><code>${esc(x.name)}</code>
 ${x.disabled?label('Выкл.','warn'):x.priority?'<span class="hideSm">'+label('Приоритет','info')+'</span>':''}
 <span class="hideSm">${label(x.regex?'regex':'словарь')}</span>${label(x.route,x.route==='llm'?'info':'off')}${ico('down')}</summary>
 <div class="rulebody">${x.regex?`<textarea class="code" spellcheck="false" aria-label="Условие ${i}" id="rx${i}" ${editable(i)?'':'readonly'}>${esc(x.regex)}</textarea>`:`<pre>${esc((x.contains_any||[]).join(' · '))}</pre>`}
 <small>${editable(i)?'Регулярное выражение Go. Перед записью выполняются проверка обязательных маршрутов и валидатор моста.':'Защищённое правило. Доступен просмотр.'}</small></div></details>`).join('')
 newView(sec('Песочница',`<div class="stack"><form id="sandbox"><input id="phrase" aria-label="Тестовая фраза" maxlength="420" required placeholder="Какая температура на улице?" autocomplete="off">${btn('try','Проверить','route','primary','type="submit" id="try"')}</form>
 <div class="chipstrip">${['Который сейчас час','Дневной плейлист','Подумай, почему','Кто такой диджей'].map(x=>btn('example',x,'','',`data-sample="${x}"`)).join('')}</div><div aria-live="polite" id="strategy"></div>
 <p class="thin">Используются условия из редактора. Тест не запускает музыку, не отправляет команды и не вызывает API.</p></div>`,label('Dry-Run','ok'))+
 `<article class="card routing" data-key="rules"><div class="row wrap"><h2>Правила <span class="counter">${r.rules.length}</span></h2>${label(board.station?.bridge?.routing_revision||'—')}</div><div class="rulebody"><p>Сначала проверяются правила 0, 1, 3 и 4 с системными инструкциями. Затем остальные по порядку. Классификатор выключен.</p></div>${rows}<div class="rulebody">${save('rules','Проверить и сохранить','Изменения применяются через SIGHUP.')}</div></article>`)
 $('#sandbox').onsubmit=e=>{e.preventDefault();testRoute()}
}
function getRules(){
 const draft=copy(v('rules'))
 draft.rules.forEach((x,i)=>{if(editable(i)&&$('#rx'+i))x.regex=val('rx'+i)})
 return draft
}
async function testRoute(){
 if(!val('phrase').trim()||busy)return
 const key=++activate;$('#try')?.setAttribute('disabled','')
 html('#strategy',label('Проверка…'))
 const data={text:val('phrase')}
 if(pending.has('rules'))data.draft=getRules()
 try{
  const a=await run('dry',{data});if(activate!==key)return
  html('#strategy',`<div class="inset flex wrap">${label('№ '+a.index,'info')}<span class="number">${esc(a.rule)}</span>${ico('arrow')}${label(a.route)}<strong>${esc(a.provider)}</strong><span class="spacer"></span>${label('API · '+a.api_calls,'ok')}</div>`)
 }catch(e){txt('#strategy',e.message)}finally{$('#try')?.removeAttribute('disabled')}
}
function voice(){
 const p=v('voice'),e=v('external')
 newView(`<div class="card stats short" id="vitals"></div>
 <div class="equal"><div class="section">
 ${sec('Синтезатор Piper',`<div class="fields" data-key="voice">
 ${select('model','Модель Piper',p.voice,{puriso:'Puriso Medium',dmitri:'Дмитрий Medium'})}
 ${range('length','Длительность · length_scale',p.length_scale,.8,1.4,.01)}
 ${range('noise','Интонация · noise_scale',p.noise_scale,0,1.2,.01)}
 ${range('width','Ритм · noise_w',p.noise_w,0,1.2,.01)}
 ${save('voice','Применить голос','Перезапуск только синтезатора.')}</div>`,label('4 потока'))}
 ${sec('Проверка голоса',`<div class="fields"><label class="field">Короткая фраза<textarea id="say" rows="2" maxlength="82" autocomplete="off">Проверка связи. Система в норме.</textarea></label><small>Используется уже применённый голос. До 82 знаков в браузере или до 40 на Станции.</small>
 <div class="buttons start">${btn('wav','В браузер','voice','primary')+btn('speaker','На Станции','sound')}</div><audio id="audio" hidden controls preload="none"></audio><small id="audioInfo"></small></div>`)}
 </div><div class="section">
 ${sec('Маршрут озвучки',`<div class="fields" data-key="external"><div>${setting('ext',e.enabled,'Локальная озвучка','Для модели используется Piper. При ошибке отвечает Яндекс.')}
 ${setting('replace',e.replace_yandex_tts,'Информационные ответы Алисы','Только с готовым текстом и без управляющих директив. Сигналы и таймеры остаются у Яндекса.')}</div>
 ${intInput('chars','Общий предел, символов',e.max_chars,136,480)}
 ${intInput('timeout','Запрос к Piper, мс',e.timeout_ms,1000,5500)}
 ${intInput('budget','Общий бюджет, мс',e.buffered_reply_ms,e.timeout_ms,14000)}
 <div>${info('Часть ответа','до 136 знаков')+info('Резерв на отказ','6 с')+info('Формат','WAV → Ogg/Opus')}</div>
 ${save('external','Сохранить озвучку','Проверка моста и SIGHUP.')}</div>`)}
 </div></div>`)
 voiceState()
}
function voiceState(){
 const r=board.tts||{},p=service('piper'),h=board.station?.bridge
 html('#vitals',stat('Piper',p?.health==='ok'?'Прогрет':p?.pid?'Проверить':'Нет данных',r.voice==='puriso'?'Puriso Medium':r.voice==='dmitri'?'Дмитрий Medium':'')+stat('RSS',unit(p?.rss_mib,'МиБ'),'процесс синтеза')+stat('Последний RTF',Number.isFinite(r.rtf)?r.rtf.toFixed(3):'—',h?.external_tts_enabled?'Локальный голос':'Внешний голос выключен')+stat('Откат к Яндексу',latest.count?unit(100*latest.failures/latest.count,'%'):'—',latest.count?latest.failures+' из '+latest.count+' попыток':'Нет попыток в журнале'))
}
function getPolicy(){
 const a=copy(v('policy'))
 if(current==='budget')Object.assign(a,{primary_timeout_s:number('primaryTime'),voice_budget_ms:number('modelTime'),think_reasoning_effort:val('effort')})
 else Object.assign(a,{profanity_sticky_turns:number('sticky'),route_profanity_to_think:checked('direct'),profanity_fallback_to_think:checked('fallback')})
 return a
}


function models(){
 const p=v('policy')
 newView(`<div class="equal">${sec('GigaChat-2-Pro','<div id="giga"></div>',label('Основная','info'))}
 ${sec('DeepSeek V4.1 Flash','<div id="deep"></div>',label('Подумай','info'))}</div>
 <div id="usage"></div>
 ${sec('Параметры запросов',`<div class="fields" data-key="policy"><div class="trio">
 ${intInput('primaryTime','Таймаут GigaChat, с',p.primary_timeout_s,2,30)}
 ${intInput('modelTime','Общий бюджет, мс',p.voice_budget_ms,5000,45000)}
 ${select('effort','Глубина рассуждения',p.think_reasoning_effort,{'':'По умолчанию',none:'Отключено',low:'Низкая',medium:'Средняя',high:'Высокая'})}
 </div><p id="retired"></p>${save('policy','Сохранить параметры')}</div>`)}
 <div class="infoBox calm">Показаны сохранённые метрики роутера по московскому времени. Суммы при переходе между моделями выделены отдельно. После ротации журнала данные могут быть неполными.</div>`)
 modelState()
}
function modelState(){
 const m=meta(),s=board.station||{},status=latest.status||{}
 html('#giga',info('Доступ',m.configured?label('Настроен','ok'):label('Нет данных','warn'))+info('Сертификат Минцифры',s.ca?label('Проверен','ok'):label('Не подтверждён','warn'))+info('OAuth TTL',m.ttl>0?life(m.ttl):'Нет токена в кэше')+info('До обновления',m.refreshing?'Идёт обновление':m.refresh>0?life(m.refresh):'По запросу')+info('Последний HTTP',esc(status.gigachat||'—')))
 html('#deep',info('Провайдер','Polza.ai')+info('Маршрут',label('jarvis_think'))+info('Рассуждение',esc(m.effort||'По умолчанию'))+info('Бюджет',unit(m.budget_ms/1000,'с'))+info('Последний HTTP',esc(status.polza||'—')))
 html('#retired',m.safe_models?`<span class="status good">${ico('shield')}claude-haiku-4-5 и gpt-5.4 отключены</span>`:'Модели пока не подтверждены роутером.')
 const x=latest.periods?.[source]?.[Number(period)];if(!x)return
 const f=x=>Number(x||0).toLocaleString('ru')
 html('#usage',sec('Расход за период',`<div class="section">${tabs('source',{all:'Вместе',gigachat:'GigaChat',polza:'DeepSeek',combined:'С переходом'},source)}
 <div class="stats">${stat('Вызовы API',f(x.calls),f(x.responses)+' ответов')+stat('Входные токены',f(x.in))+stat('Выходные токены',f(x.out))+stat('Среднее время',x.responses?unit(x.ms/x.responses/1000,'с'):'—','на ответ')}</div>
 <div class="flex wrap">${label('Модерация · '+f(x.moderated),x.moderated?'warn':'off')}${label('Переход по лексике · '+f(x.fallback))}<span class="spacer"></span><small>Начало журнала · ${date(latest.first)}</small></div></div>`,tabs('period',{0:'Сегодня',1:'Неделя',2:'Месяц'},period)))
}
function events(){
 const rows=(latest.events||[]).filter(x=>filter==='all'||filter==='tts'&&x.tts||filter==='api'&&x.calls>0||filter==='local'&&x.route.startsWith('local')||filter==='bad'&&(x.http>=400||x.moderated||x.tts==='yandex_fallback'))
 const list=rows.map(r=>{
  const name={polza:'DeepSeek',gigachat:'GigaChat',none:'Локально',tts:'Озвучка'}[r.provider]||'—'
  return `<tr><td class="number" title="${date(r.at)}">${date(r.at).slice(0,5)} ${time(r.at)}</td><td class="mainCell">${label(r.route,r.tts?'info':'off')} ${name}</td><td class="number">${esc(r.ms)} мс</td><td class="number hideMd" data-caption="Знаков · ">${r.length??'—'}</td><td>${r.tts?label(r.tts,r.tts==='piper'?'ok':r.tts==='yandex_fallback'?'warn':'off'):r.http?label('HTTP '+r.http,r.http>=400?'err':'ok'):label('Без API')}</td>
 <td title="${esc(r.rule||'')}">${r.matched?label('Зеркало','info'):''}${r.fallback?label('Переход','warn'):''}${r.reason?label(r.reason):r.matched||r.fallback?'':'—'}</td></tr>`
 }).join('')
 newView(`<div class="card feed"><div class="row feedHead">${tabs('filter',{all:'Все',api:'Модели',tts:'Голос',local:'Локально',bad:'Отказы'},filter)}<small>${rows.length} событий</small></div>
 ${rows.length?`<table class="table"><thead><tr><th>Время</th><th>Маршрут</th><th>Задержка</th><th class="hideMd">Знаки</th><th>Результат</th><th>Признак</th></tr></thead><tbody>${list}</tbody></table>`:empty('В этой группе пока нет событий')}</div><p class="small">Только метаданные последних 96 событий. Синтез и обращение к модели показываются отдельными строками. Текст диалога и авторизация исключены.</p>`)
}
const why={edit:'Перед записью',reset:'Очистка',restore:'До отката',manual:'Вручную',mode:'Режим',restart:'Перезапуск',install:'Установка',reload:'Перечитывание'}
function backups(){
 html('#actions',btn('snap','Снимок','add','primary'))
 const rows=(latest||[]).map(x=>`<div class="snaprow"><div class="snapname"><strong>${esc(names[x.item])}</strong><code>${esc(x.hash.slice(0,16))}…</code></div><div class="at number small">${date(x.at)}</div><div class="why">${label(why[x.why]||x.why)}</div>${btn('diff:'+x.item,'Сравнить','','',`data-id="${esc(x.id)}"`)}</div>`).join('')
 newView(`<div class="infoBox calm">Здесь только снимки панели. До семи версий каждого файла. Защищённые бэкапы установки и секреты в браузер не передаются.</div>
 <div class="card snapshot">${rows||empty('Снимков пока нет. Создайте первый или сохраните настройку.')}</div>
 ${sec('Обслуживание',`<div class="buttons start">${btn('reload','Перечитать правила','refresh')+btn('router-restart','Перезапустить роутер','server')+btn('piper-restart','Перезапустить Piper','voice')}</div>`)}
 `)
}
function diff(x){
 const lines=v=>(typeof v==='string'?v:JSON.stringify(v,null,2)).split('\n')
 const a=lines(x.before),b=lines(x.after)
 let start=0,end=0
 while(start<Math.min(a.length,b.length)&&a[start]===b[start])start++
 while(end<Math.min(a.length,b.length)-start&&a[a.length-end-1]===b[b.length-end-1])end++
 const range=(v,p)=>v.slice(start,v.length-end).map(t=>esc(p+' '+t)).join('\n')
 return `<div class="stack"><small>SHA-256 · <code>${esc(x.hash)}</code></small><div class="diff"><span class="removed">${range(a,'−')}</span>\n<span class="added">${range(b,'+')}</span>${start===a.length&&start===b.length?'Значения в предпросмотре совпадают.':''}</div></div>`
}
function dynamic(){
 if(current==='budget')modelState();if(current==='journal')events();if(current==='voice')voiceState()
}


const need={home:[],tune:['options','rules'],persona:['persona-core','persona-primary','persona-advanced','policy','language'],route:['rules'],voice:['voice','external'],budget:['policy'],journal:[],backups:[]}
async function navigate(k,force=false){
 if(!Object.hasOwn(sections,k)||(!force&&busy))return
 if(!force&&!await discard())return
 stop();revoke();$('#toast').hidden=true;activate++;dirty=false;pending.clear();editing=true
 if($('#more').open)$('#more').close()
 const turn=++generation;current=k;docs={};latest={}
 history.replaceState(null,'','#'+k);menu();html('#actions','');newView('')
 window.scrollTo(0,0);$('#view').setAttribute('aria-busy','true')
 try{
  if(!board.ts||k==='home'||force){const a=await run('board');if(turn!==generation)return;board=a}
  updateTop()
  for(const key of need[k]){
   if(turn!==generation)return
   const x=await read(key);if(turn!==generation)return;docs[key]=x
  }
  const op={journal:'events',voice:'events',budget:'budget',backups:'catalog'}[k]
  if(op){const data=await run(op);if(turn!==generation)return;latest=data}
  if(turn!==generation)return
  ;({home,tune:customization,persona,route:routing,voice,budget:models,journal:events,backups})[k]()
 }catch(e){
  if(turn!==generation)return
  newView(`<div class="card stack"><h2>Не удалось прочитать раздел</h2><p>${esc(e.message)}</p><div>${btn('retry','Попробовать снова','refresh','','id="retry"')}</div></div>`)
 }finally{if(turn===generation){editing=false;$('#view').removeAttribute('aria-busy');schedule()}}
}
function readForm(key){
 switch(key){
  case 'options':return getOptions()
  case 'rules':return getRules()
  case 'language':return {profanity:val('lang')}
  case 'policy':return getPolicy()
  case 'voice':return {voice:val('model'),length_scale:number('length'),noise_scale:number('noise'),noise_w:number('width')}
  case 'external':return {enabled:checked('ext'),replace_yandex_tts:checked('replace'),timeout_ms:number('timeout'),max_chars:number('chars'),buffered_reply_ms:number('budget')}
  default:if(key===tab)return val('textEdit')
 }
 throw Error('Неизвестный редактор')
}
const effect=k=>({
 voice:'Модель перезагрузится. На время запуска возможен штатный голос Алисы. Туннель и Home Assistant останутся запущены.',
 external:'Мост проверит новый профиль и перечитает его через SIGHUP. Изменится голос следующих ответов.',
 rules:'Валидатор проверит условия. Мост перечитает тестовый профиль через SIGHUP.',
 language:'Изменится лексика будущих ответов. При гостях действует нейтральный режим.',
 policy:'Новые параметры затронут следующие запросы, в том числе выбор платного маршрута.',
 display:'Изменятся сцены и кольцо в предпросмотре. На сам экран Станции панель не выводит.',
 nodes:'Изменится список доп. серверов на панели. Сами серверы не затрагиваются.',
 options:'Новые режимы, словарь и локальные реплики заменят текущую настройку. Показанные цвета и громкость остаются только в предпросмотре.'
}[k]||'Новая инструкция будет использована при следующем обращении к модели.')
async function persist(key){
 const data=readForm(key)
 if(!await confirmAction('Сохранить · '+names[key]+'?',effect(key),'Сохранить'))return
 const updated=await write('save',{item:key,data,rev:docs[key].rev})
 docs[key]=updated
 clearMark(key.startsWith('persona-')?'prompt':key)
 if(key==='language')renderHints()
 if(key==='external')$('#budget').min=$('#timeout').value
 if(key==='rules'){html('#strategy','')}
 toast('Применено · '+names[key])
}
async function setMode(key){
 if(!await discard())return
 const eco=key==='eco',doc=await read(eco?'rules':'options')
 const enable=!eco||!doc.value.eco
 const consequences={normal:'Выключатся гостевой и ночной режимы. Экономия управляется отдельно.',night:'До начала ночного интервала стиль будет обычным. Гостевой режим выключится. Громкость останется прежней.',guest:'Лексика станет нейтральной. Ночной режим выключится.',eco:enable?'Обычные диалоги перейдут в Яндекс. «Подумай» и Spotify останутся в своих маршрутах. Мост перечитает правила.':'Обычные диалоги снова пойдут в GigaChat. Возможен расход квоты. Мост перечитает правила.'}
 if(!await confirmAction((enable?'Включить':'Отключить')+' режим «'+modes[key]+'»?',consequences[key],'Применить'))return
 await write('mode',{item:key,data:enable,rev:doc.rev})
 await navigate(current,true);toast('Режим подтверждён')
}
async function command(key){
 if(!await confirmAction(lists[key]+' · Spotify TV','Команда будет отправлена в локальную сессию Spotify на Станции. '+(!['prev','next','pause'].includes(key)?'Подборка заменит очередь и может включить звук.':'Состояние воспроизведения изменится.'),'Отправить'))return
 await write('transport',{item:key});toast(key==='pause'?'Пауза подтверждена':'Команда отправлена в Spotify')
}
async function play(k){
 const text=val('say')
 if(!text.trim())throw Error('Введите фразу')
 if(k==='speaker'){
  if(Array.from(text).length>40)throw Error('Для Станции сократите фразу до 40 знаков')
  if(!await confirmAction('Проиграть на Станции?','Будет слышна одна короткая фраза на встроенном динамике. Проба требует паузы Spotify, отключённого HDMI и громкости от 1 до 55.','Проиграть'))return
  await write('speaker',{data:{text}});toast('Воспроизведение завершено')
 }else{
  txt('#audioInfo','Готовлю WAV в локальном Piper…')
  try{
   const blob=await call('run',{op:'wav',confirm:'wav',data:{text}})
   const a=$('#audio');if(!a||!(blob instanceof Blob))throw Error('Нет аудиоданных')
   revoke();url=URL.createObjectURL(blob);a.src=url;a.hidden=false
   txt('#audioInfo',Math.round(blob.size/1024)+' КиБ · Воспроизведение только в этой вкладке. Нажмите Play.')
  }catch(e){txt('#audioInfo','');throw e}
 }
}
async function maintenance(k){
 const [title,msg,ok]={
  'reload':['Перечитать профиль?','Мост получит SIGHUP после валидации. Перезагрузки устройств не будет.','Перечитать'],
  'router-restart':['Перезапустить роутер?','Текущая фраза может оборваться. Запуск через локальный наблюдатель занимает до 38 секунд.','Перезапустить'],
  'piper-restart':['Перезапустить Piper?','Во время запуска может ответить Алиса. Сессия SSH и Home Assistant сохранятся.','Перезапустить'],
  snap:['Создать снимок?','Сохраняются только управляемые файлы панели на соответствующих устройствах. После седьмого снимка заменяется старейший в этой группе.','Создать']
 }[k]
 if(!await confirmAction(title,msg,ok,k!=='snap'))return
 await write(k);await navigate('backups',true);toast(k==='snap'?'Снимок сохранён':'Действие подтверждено')
}
async function handle(el){
 const [action,key]=el.dataset.action.split(':')
 if(action==='try')return
 if(action==='close'){$('#more').close();return}
 if(action==='more'){$('#more').showModal();return}
 if(action==='logout'){$('#more').close();await signOut();return}
 if(action==='nav'){await navigate(key,true);return}
 if(action==='retry'){await navigate(current,true);return}
 if(action==='svc'){svc=key;home();return}
 if(action==='filter'){filter=key;events();return}
 if(action==='period'||action==='source'){if(action==='period')period=key;else source=key;modelState();return}
 if(action==='prompt'){
  if(tab===key)return
  if(pending.has('prompt')&&!await confirmAction('Сменить инструкцию?','Несохранённый текст будет потерян.','Продолжить',true))return
  clearMark('prompt');tab=key;editPrompt();return
 }
 if(action==='word'){if($$('.pair').length>=32)throw Error('Не более 32 замен');$('#pairs').insertAdjacentHTML('beforeend',dictRow({from:'',to:''}));mark('options');return}
 if(action==='macro'){
  const used=$$('.macro').map(row=>row.children[1].value),phrase=phrases.find(v=>!used.includes(v))
  if(!phrase||used.length>=4)throw Error('Доступно четыре макроса')
  $('#macroList').insertAdjacentHTML('beforeend',macroRow({phrase,reply:replies[0],enabled:true}));mark('options');return
 }
 if(action==='del'){el.closest('.fieldrow').remove();mark('options');return}
 if(action==='example'){$('#phrase').value=el.dataset.sample;return}
 if(action==='mode'){await setMode(key);return}
 if(action==='save'){await persist(key);return}
 if(action==='transport'){await command(key);return}
 if(action==='forget'){
  if(pending.has('language'))throw Error('Сперва сохраните выбранную лексику.')
  const live=await read('language')
  if(!await confirmAction('Очистить повторы?','Будут сброшены только недавние начала фраз, шутки и последнее обращение. Закрытый снимок сохранится.','Очистить',true))return
  docs.language=await write('forget',{rev:live.rev});toast('Счётчики очищены');return
 }
 if(action==='diff'){
  const id=el.dataset.id,x=await run('diff',{item:key,data:id})
  const extra=key==='language'?' Восстановится и скрытая память повторов. Её тексты в браузер не передаются.':''
  if(!await confirmAction('Вернуть · '+names[key]+'?',effect(key)+extra+'\nМинус обозначает текущие значения, плюс — снимок.','Восстановить',true,diff(x)))return
  await write('restore',{item:key,data:id,rev:x.rev});await navigate('backups',true);toast('Снимок восстановлен');return
 }
 if(['wav','speaker'].includes(action)){await play(action);return}
 if(['snap','reload','router-restart','piper-restart'].includes(action))await maintenance(action)
}
document.addEventListener('click',async e=>{
 const el=e.target.closest('button[data-action]');if(!el||el.disabled)return
 const [k,key]=el.dataset.action.split(':')
 if(k==='try')return
 if(busy){e.preventDefault();return}
 if(k==='example'){
  $('#phrase').value=el.dataset.sample;await testRoute();return
 }
 if(k==='nav'&&$('#more').open)$('#more').close()
 if(k==='nav'&&key===current)return
 busy=true;stop();el.setAttribute('aria-busy','true')
 try{
  if(k==='nav'&&!await discard())return
  await handle(el)
 }catch(error){if(error.name!=='AbortError')toast(error.message,true)}
 finally{
  el.removeAttribute('aria-busy');busy=false
  if(signed&&['mode','save','transport','forget','reload','piper-restart','router-restart','diff'].includes(k))refresh();else schedule()
 }
})
function formChanged(e){
 const x=e.target
 if(x.type==='range')txt('output[for="'+x.id+'"]',x.value)
 if(x.id==='phrase'||x.id==='say')return
 const k=x.closest('[data-key]')?.dataset.key||(current==='tune'?'options':'')
 if(k)mark(k)
 if(x.id==='textEdit')countChars()
 if(x.id==='timeout')$('#budget').min=x.value
 if(current==='tune')previewColors()
}
$('#view').addEventListener('input',formChanged)
$('#view').addEventListener('change',formChanged)
start()
})()

