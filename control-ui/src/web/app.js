'use strict'
import {app,h,clear,$,icon,led,clock,key,plain} from '/kit.js'
import {home} from '/home.js'
import {lab} from '/lab.js'
import {servers} from '/servers.js'
import {voice,modes,persona,routes,models} from '/setup.js'
import {log} from '/system.js'
import {studio} from '/studio.js'
import {sound} from '/sound.js'

const SCREENS={
 home:['Обзор',home],lab:['Экран',studio],servers:['Доп. серверы',servers],voice:['Голос и TTS',voice],modes:['Режимы',modes],
 persona:['Личность и речь',persona],routes:['Маршруты и инструменты',routes],models:['Модели и бюджет',models],log:['Журнал и копии',log],
 studio:['Студия 3D',studio],sound:['Звук 0–100',sound]
}
Object.defineProperty(SCREENS,'legacy',{value:['Архив макетов',lab]})
const DOCK={home:'Обзор',lab:'Экран',voice:'Голос',log:'Журнал'}
let csrf='',signed=false,current='home',view=null,generation=0,pollTimer=0,foreground=null,busy=false,toastTimer=0
const pending=new Set()

app.board={}
app.nodes=()=>app.board.nodes||[]
app.service=id=>app.nodes().filter(n=>n.probe!=='http').flatMap(n=>n.services).find(x=>x.id===id)
app.meta=()=>app.board.station?.meta||{}
app.activeMode=()=>app.board.station?.bridge?.routing_default_route==='yandex'?'eco':app.meta().mode
app.mark=(k,on=true)=>{on?pending.add(k):pending.delete(k)}
app.dirty=k=>k===undefined?pending.size>0:pending.has(k)

app.toast=(message,bad=false)=>{
 clearTimeout(toastTimer);const el=$('#toast');el.textContent=message;el.hidden=false;el.className=bad?'bad':''
 toastTimer=setTimeout(()=>el.hidden=true,bad?7300:3100)
}
app.notice=message=>{const el=$('#notice');el.querySelector('span').textContent=message||'';el.hidden=!message}
app.hush=()=>{clearTimeout(toastTimer);$('#toast').hidden=true}
app.confirm=({title,message,ok='Подтвердить',risk=false,detail=null,ack=''})=>{
 const d=$('#dialog');if(d.open)return Promise.resolve(false)
 d.classList.toggle('wide',!!detail)
 $('#confirmTitle').textContent=title;$('#message').textContent=message
 clear($('#details'),detail)
 const okb=$('#ok');okb.textContent=ok;okb.className='key '+(risk?'danger':'primary')
 const box=$('#ack'),check=box.querySelector('input')
 box.hidden=!ack;check.checked=false;$('#ackText').textContent=ack;okb.disabled=!!ack
 check.onchange=()=>okb.disabled=!check.checked
 d.returnValue='cancel'
 const from=document.activeElement
 return new Promise(resolve=>{d.addEventListener('close',()=>{clear($('#details'));if(from?.isConnected&&from!==document.body)from.focus({preventScroll:true});resolve(d.returnValue==='ok')},{once:true});d.showModal();d.scrollTop=0})
}

let active=0
const queue=[]
const acquire=()=>active<3?(active++,Promise.resolve()):new Promise(r=>queue.push(r))
const release=()=>{const next=queue.shift();if(next)next();else active--}
async function request(path,body,signal){
 await acquire()
 try{
  if(signal?.aborted)throw new DOMException('Отменено','AbortError')
  const opt={method:body?'POST':'GET',cache:'no-store',credentials:'same-origin',redirect:'error',signal}
  if(body){opt.headers={'Content-Type':'application/json','X-Jarvis-CSRF':csrf};opt.body=JSON.stringify(body)}
  let res
  try{res=await fetch('/api/'+path,opt)}catch(e){throw e.name==='AbortError'?e:Error('Связь с панелью потеряна. Проверьте проброс порта.')}
  if(res.status===401&&path!=='login'&&path!=='session'){start();throw Error('Сессия закончилась. Войдите ещё раз.')}
  if(res.ok&&res.headers.get('Content-Type')==='audio/wav')return await res.blob()
  let v
  try{v=await res.json()}catch{throw Object.assign(Error('Панель вернула неверный ответ'),{status:res.status})}
  if(!res.ok||v.ok===false)throw Object.assign(Error(v.error||'Сервис не подтвердил действие'),{status:res.status})
  return v
 }finally{release()}
}
app.api=async(path,body,signal)=>{const v=await request(path,body,signal);return v&&v.ok===true&&v.data!==undefined?v.data:v}
app.run=async(op,fields={},signal)=>(await request('run',{op,...fields},signal)).data
app.blob=(op,fields)=>request('run',{op,...fields})
app.write=async(op,args={})=>{
 const d=await app.run(op,{...args,confirm:op})
 if(op==='mode'||op==='save'&&args.item==='options')app.notice(d?.notice)
 return d
}
app.read=(item,signal)=>app.run('read',{item},signal)

app.act=async(fn,button)=>{
 if(busy)return
 busy=true;stop();button?.setAttribute('aria-busy','true')
 try{await fn()}
 catch(e){if(e.name!=='AbortError'&&signed)app.toast(e.message,true)}
 finally{button?.removeAttribute('aria-busy');busy=false;schedule()}
}
app.busy=()=>busy

function stop(){clearTimeout(pollTimer);if(foreground){foreground.abort();foreground=null}}
const visible=()=>document.visibilityState==='visible'&&signed
function schedule(){clearTimeout(pollTimer);if(visible())pollTimer=setTimeout(refresh,4800)}
document.addEventListener('visibilitychange',()=>{if(visible())refresh();else stop()})
addEventListener('pagehide',stop);addEventListener('pageshow',e=>{if(e.persisted)start()})
addEventListener('beforeunload',e=>{if(pending.size){e.preventDefault();e.returnValue=''}})

function updateTop(error){
 const b=app.board,has=!error&&b.online
 const ok=has&&b.station?.mic&&b.station?.bridge&&b.station?.meta?.ok&&app.nodes().every(n=>n.status==='online')
 const state=error?['bad','Нет связи с панелью']:!b.ts?['','Читаю состояние']:!has?['warn','Станция недоступна']:ok?['ok','Система в норме']:['warn','Есть предупреждения']
 clear($('#link'),led(state[0]),state[1])
 $('#stamp').textContent=b.ts?'обновлено '+clock(b.ts):''
 const msg=error||(b.ts&&!b.online?'Проверьте отдельный SSH-канал панели. Данные Станции сейчас недоступны.':b.nodes_error?'Список доп. серверов: '+b.nodes_error:'')
 $('#warn').hidden=!msg;$('#warn').textContent=msg
}
async function refresh(){
 if(!visible()||busy){schedule();return}
 if(foreground)return
 const c=new AbortController(),turn=generation;foreground=c
 try{
  const a=await app.run('board',{},c.signal)
  if(!visible()||turn!==generation)return
  app.board=a;updateTop()
  await view?.refresh?.(c.signal)
 }catch(e){if(e.name!=='AbortError'&&turn===generation&&signed)updateTop(e.message)}
 finally{if(foreground===c){foreground=null;schedule()}}
}

const discard=async()=>!pending.size||app.confirm({title:'Оставить изменения?',message:'На этом экране есть несохранённые поля. При переходе они будут потеряны.',ok:'Не сохранять',risk:true})

function navButton(k,label,index){
 const b=h('button',{type:'button',class:'nav','data-nav':k,'aria-current':k===current?'page':null},
  index?h('span',{class:'nav-n','aria-hidden':'true'},index):null,h('span',{},label))
 b.addEventListener('click',()=>{if($('#more').open)$('#more').close();go(k)})
 return b
}
function menu(){
 clear($('#navigation'),Object.entries(SCREENS).map(([k,v],i)=>navButton(k,v[0],String(i+1))))
 const more=plain('Ещё',()=>$('#more').showModal(),{kind:'nav'})
 if(!Object.hasOwn(DOCK,current))more.setAttribute('aria-current','page')
 clear($('#dock'),Object.entries(DOCK).map(([k,v])=>navButton(k,v)),more)
 clear($('#extra'),Object.entries(SCREENS).map(([k,v],i)=>navButton(k,v[0],String(i+1))),plain('Выйти',()=>{$('#more').close();signOut()},{kind:'wide'}))
 $('#channel').textContent=String(Object.keys(SCREENS).indexOf(current)+1).padStart(2,'0')
 $('#title').textContent=SCREENS[current][0];document.title=SCREENS[current][0]+' · Jarvis Control'
}

async function go(k,force=false){
 if(!Object.hasOwn(SCREENS,k))return
 if(!force&&busy){if(location.hash.slice(1)!==current)history.replaceState(null,'','#'+current);return}
 if(!force&&k===current&&view)return
 if(!force&&!await discard()){history.replaceState(null,'','#'+current);return}
 stop();app.hush();pending.clear()
 view?.destroy?.();view=null
 const turn=++generation;current=k
 const at=location.hash.slice(1)
 history[at&&at!==k?'pushState':'replaceState'](null,'','#'+k);menu()
 const root=$('#view');clear(root,h('p',{class:'loading'},'Читаю…'));root.setAttribute('aria-busy','true')
 scrollTo(0,0)
 const alive=()=>turn===generation&&signed
 try{
  if(!app.board.ts||k==='home'||k==='servers'||force){const a=await app.run('board');if(!alive())return;app.board=a}
  updateTop()
  const box=h('div',{class:'screen screen-'+k})
  const next=await SCREENS[k][1](box,{alive})
  if(!alive()){next?.destroy?.();return}
  clear(root,box);view=next||{};view.mounted?.()
 }catch(e){
  if(!alive())return
  updateTop()
  clear(root,h('div',{class:'panel failure'},h('div',{class:'panel-b'},h('h2',{},'Не удалось прочитать раздел'),h('p',{},e.message),key('Попробовать снова',()=>setTimeout(()=>go(k,true)),{act:'retry'}))))
 }finally{if(turn===generation){root.removeAttribute('aria-busy');schedule()}}
}
app.go=go
app.reload=()=>go(current,true)

function clearSession(){
 signed=false;generation++;pending.clear();csrf='';app.board={};stop()
 view?.destroy?.();view=null;app.notice('')
 $('#shell').hidden=true;$('#lock').hidden=false;clear($('#view'));$('#password').value=''
 for(const d of document.querySelectorAll('dialog[open]'))d.close()
 $('#login').hidden=true;$('#check').hidden=true
}
async function start(){
 clearSession();$('#accessError').textContent=''
 try{
  const v=await request('session');csrf=v.csrf
  if(v.signed){await open();return}
  $('#login').hidden=!v.ready;$('#check').hidden=v.ready
  $('#welcome').textContent=v.ready?'Пароль задан на этом устройстве.':'Панель закрыта. Задайте первый пароль утилитой на Mac и проверьте ещё раз.'
  if(v.ready)$('#password').focus()
 }catch(e){$('#accessError').textContent=e.message;$('#check').hidden=false}
}
async function open(){
 signed=true;$('#lock').hidden=true;$('#shell').hidden=false;updateTop()
 const k=location.hash.slice(1)
 await go(Object.hasOwn(SCREENS,k)?k:'home',true)
}
$('#login').addEventListener('submit',async e=>{
 e.preventDefault();const b=$('#login button');b.disabled=true;$('#accessError').textContent=''
 try{const v=await request('login',{password:$('#password').value});csrf=v.csrf;$('#password').value='';await open()}
 catch(err){$('#accessError').textContent=err.message;$('#password').select();$('#check').hidden=false}
 finally{b.disabled=false}
})
$('#check').addEventListener('click',start)
async function signOut(){
 if(!await discard())return
 try{await request('logout',{});clearSession();await start()}catch(e){app.toast(e.message,true)}
}
$('#logout').addEventListener('click',signOut)
$('#notice button').addEventListener('click',()=>app.notice(''))
$('#refresh').append(icon('refresh'))
$('#refresh').addEventListener('click',()=>{if($('#view .failure'))go(current,true);else refresh()})
$('#more-close').append(icon('x'))
$('#more-close').addEventListener('click',()=>$('#more').close())
addEventListener('hashchange',()=>{
 const k=location.hash.slice(1)
 if(!signed||k===current)return
 const open=document.querySelector('dialog[open]')
 if(open){open.close();history.replaceState(null,'','#'+current)}else go(k)
})
addEventListener('keydown',e=>{
 if(e.key!=='Tab')return
 const d=document.querySelector('dialog[open]')
 if(!d)return
 const list=[...d.querySelectorAll('button,input,select,textarea,summary,a[href],[tabindex="0"]')].filter(x=>!x.disabled&&(x.checkVisibility?x.checkVisibility():x.getClientRects().length))
 if(!list.length)return
 e.preventDefault()
 const at=list.indexOf(document.activeElement)
 list[at<0?0:(at+(e.shiftKey?-1:1)+list.length)%list.length].focus()
})
addEventListener('keydown',e=>{
 if(!signed||e.ctrlKey||e.metaKey||e.altKey||document.querySelector('dialog[open]'))return
 const t=e.target
 if(t.closest?.('input,textarea,select,[contenteditable],.editor-grid,.stage'))return
 const k=Object.keys(SCREENS)[Number(e.key)-1]
 if(k){e.preventDefault();go(k).then(()=>$('#title').focus())}
})
start()
