import {ringPattern} from '/ring-output.js'
import {themes} from '/themes.js'
import {app,h,clear,plain,key,seg,toggle,select,input,slider,color,stepper,timeField,note,led,tag,copy,reduced,TIME,nextId} from '/kit.js'
import {createStation,VIEW_NAMES} from '/station3d.js'
import {createShow,previewRingGain,arrange,drawScene,paintDots,rate,unpack,N,W,H,DUAL} from '/scene.js'
import {createSound} from '/sound-source.js'
import {themeProgram,dialPayload,studioClip,liveClip,nativeClock,liveRing} from '/studio-output.js'
import {framesEditor,selectedFrame,download} from '/frames.js'
import {compare} from '/system.js'

const DRAFT='jc.studio.draft',BUILTIN=['weather','music','jarvis','faces']
const TABS={themes:'Темы',face:'Циферблат',gallery:'Галерея',ring:'Кольцо',frames:'Кадры',addons:'Дополнения'}
const VIEW={...VIEW_NAMES,ring:'Сверху / Кольцо',back:'3/4 Сзади'}
export const STATES={idle:'Ожидание',listening:'Слушаю',thinking:'Думаю',speaking:'Говорю',timer:'Таймер',notify:'Уведомление',fallback:'Ошибка',guest:'Гости',night:'Ночной сон',mute:'Звук выключен'}
const PATTERNS={solid:'Ровный свет',breathe:'Дыхание',comet:'Комета',dual_orbit:'Две орбиты',rainbow_soft:'Мягкая радуга',gradient_spin:'Вращение градиента',vu_arc:'Дуга уровня',stereo_balance:'Стереобаланс',countdown_ring:'Обратный отсчёт',pulse_alert:'Тревожный пульс',off:'Выключено'}
const FONTS={'3x5':'3×5','4x6':'4×6',large:'Крупный',compact:'Компактный'},COLONS={blink:'Мигает',breathe:'Дышит',steady:'Горит'}
const WIDGETS={date:'Дата',weekday:'День недели',seconds:'Секунды',minute:'Полоса минуты',temp:'Температура',status:'Статус Джарвиса',timer:'Таймер',track:'Текущий трек',text:'Свой текст'}
const GROUPS={weather:'Погода',music:'Музыка',jarvis:'Джарвис',own:'Дополнения'}
const DAY={auto:'По расписанию',day:'День',night:'Ночь'},SOURCES={demo:'Демо-ритм',file:'Свой файл',off:'Тишина'}
const LIVE={...STATES,clock:'Циферблат',music:'Музыка'}
const ringHint='Кольцо 24×1 — макет. Цвет на Станции задаёт SDK.'
let camera='front',selection=null,paused=null,eventID='idle',themeID='',custom=new Map(),tab='',group='weather',ringState='idle',picked='weather/rain',sim={temp:-4,wind:5,day:'auto'}

const stable=v=>Array.isArray(v)?'['+v.map(stable).join()+']':v&&typeof v==='object'?'{'+Object.keys(v).sort().map(k=>JSON.stringify(k)+':'+stable(v[k])).join()+'}':JSON.stringify(v)
const stored=()=>{try{const x=JSON.parse(localStorage.getItem(DRAFT));return x?.config?.clock&&x.config.states?.idle&&x.config.music?.ring&&typeof x.rev==='string'?x:null}catch{return null}}
const asset=async name=>{const r=await fetch('/'+name,{cache:'no-cache',credentials:'same-origin',redirect:'error'});if(!r.ok)throw Error('Не прочитан набор '+name);return r.json()}
let shipped=null
export const builtin=()=>shipped||(shipped=Promise.all(BUILTIN.map(x=>asset('pack-'+x+'.json'))).catch(e=>{shipped=null;throw e}))
const minutes=s=>{const [a,b]=s.split(':').map(Number);return a*60+b}
const night=(x,d)=>{if(!x.enabled||!TIME.test(x.start)||!TIME.test(x.end))return false;const n=d.getHours()*60+d.getMinutes(),a=minutes(x.start),b=minutes(x.end);return a<b?n>=a&&n<b:n>=a||n<b}

export async function studio(root,{alive,compact=false}){
 let [base,addons,packs]=await Promise.all([app.read('studio'),app.read('addons'),builtin()])
 let cfg=copy(base.value),rev=base.rev,broken='',lib=null,editor=null,cards=[],still=paused??reduced(),shown={kind:'state',state:'idle'},timer=228,realTimer=false,seen=0,frameCache={src:null,list:[]}
 const saved=stored();if(saved&&stable(saved.config)!==stable(base.value)){cfg=saved.config;rev=saved.rev}
 const themeSets=themes.map(p=>({...p}))
 let reel=null
 const endDemo=()=>{clearInterval(reel);reel=null}
 const index=()=>{
  for(const p of themeSets)while(addons.value.packs.some(a=>a.id===p.id))p.id+='x'
  lib=arrange([...packs,...themeSets,...addons.value.packs])
 };index()
 const setTheme=()=>{themeID=themeSets.find(p=>cfg.states.idle.scene===p.id+'/idle')?.id||themeSets[0].id}
 if(!themeSets.some(p=>p.id===themeID))setTheme()
 if(!tab)tab=cfg.states.idle.scene==='face'?'face':cfg.states.idle.scene===themeID+'/idle'?'themes':'addons'
 function themeRing(x){
  const slot=x.id==='music'?cfg.music:cfg.states[x.id]
  if(slot.scene===x.key)return slot.ring
  if(!custom.has(x.key))custom.set(x.key,copy(x.ring))
  return custom.get(x.key)
 }
 const sound=createSound(),show=createShow()
 const dirty=()=>stable(cfg)!==stable(base.value)

 const stage=h('div',{class:'stage'}),mode=h('span',{class:'twin-mode'})
 const station=createStation(stage,{view:camera,free:true,onMode:m=>mode.textContent=m==='webgl'?'':'2D: WebGL 2 недоступен',label:'3D-модель Станции. Перетаскивание и стрелки вращают на 360°, плюс и минус меняют масштаб, двойной клик или 0 сбрасывает вид.'})
 const caption=h('p',{class:'twin-info','aria-live':'polite'})
 const body=h('div',{class:'tab-body'}),notice=h('div',{class:'lab-notice','aria-live':'polite'}),state=h('div',{class:'save-state'})
 const views=seg('Ракурс',VIEW,camera,v=>station.setView(camera=v),{cls:'views wrap'})
 stage.addEventListener('station-reset',()=>views.set(camera='front'))
 const flag=(name,label,on,fn,o={})=>{const b=plain(label,()=>{const v=b.getAttribute('aria-pressed')!=='true';b.setAttribute('aria-pressed',String(v));fn(v)},{...o,pressed:on,act:name});return b}
 let mirror=null,follow=compact,freeze=0,activeScene='',auto='',native=false,active=false,ready=false
 const liveShow=createShow()
 // Pausing a drawing in the editor must not freeze the live dashboard.
 let livePaused=reduced()
 const run=flag('play','Движение',follow?!livePaused:!still,v=>{
  if(follow)livePaused=!v
  else paused=still=!v
  freeze=performance.now();station.kick()
 },{title:'Пуск и пауза анимации'})
 const orbit=flag('orbit','Облёт',false,v=>station.orbit(v),{title:'Медленный автоматический облёт'})
 const hold=flag('hold','Захват касания',false,v=>{station.hold(v);stage.classList.toggle('held',v)},{title:'Вращать модель без прокрутки страницы'})
 const badge=h('p',{class:'sim'},'25×16'),delivery=h('p',{class:'hint',role:'status'},'Проверяю связь со Станцией…')
 const journal=h('div',{class:'hint'}),history=h('details',{hidden:true},h('summary',{},'Отчёт о смене сцен'),journal)
 const sendKey=key('Показать на Станции',sendScene,{kind:'primary',act:'studio-show',disabled:true})
 const applyKey=key('Применить на Станции',applyDial,{kind:'primary',act:'studio-clock',disabled:true})
 const themeKey=key('Применить на Станции',applyTheme,{kind:'primary',act:'studio-auto',disabled:true})
 const listenWarning=h('p',{class:'banner warn',role:'alert',hidden:true})
 applyKey.hidden=themeKey.hidden=true
 let temperature,icon,clockOn=false,overlay='',activePack,chosenModes=false,chosenTheme=false
 const modes={clock:'Живые часы',scene:'Сцена темы'}
 const pickMode=(name,v)=>select(name,v,modes,()=>{chosenModes=true})
 const idleMode=pickMode('В ожидании','clock'),musicMode=pickMode('При музыке',cfg.music.scene==='face'?'clock':'scene')
 const field=x=>x.querySelector('select')
 const blank=new Float32Array(N*3)
 function indicator(t){
  blank.fill(0)
  if(overlay==='listening')for(let i=0;i<24;i++){
   const a=Math.PI*i/12,j=3*(25*Math.round(7.5+5*Math.sin(a))+12+Math.round(5*Math.cos(a)))
   blank.fill(.55+.4*Math.cos(a-t/250),j,j+3)
  }
  return blank
 }
 const weather=h('span')
 const stopKey=key('Вернуть штатный экран',()=>output('studio-stop'),{act:'studio-stop'})
 const simKeys=seg('Время суток на модели',DAY,sim.day,v=>{sim.day=v;touch()},{cls:'wrap studio-sim'})
 const switchView=plain('Предпросмотр',()=>{follow=!follow;syncView()},{act:'follow'})
 switchView.hidden=!compact
 function syncView(){
  switchView.textContent=follow?'Открыть предпросмотр':'Следить за Станцией'
  simKeys.hidden=state.hidden=follow
  run.setAttribute('aria-pressed',String(follow?!livePaused:!still))
  stopKey.disabled=!ready||native
  const label=follow?(overlay?STATES[overlay]:mirror?clockOn?'Живой циферблат':'Сцена Станции':native?'Штатные часы':active?'Загрузка GIF':ready?'Возврат к часам':'Нет данных'):ready?'Предпросмотр':'Макет'
  clear(badge,led(ready&&(!follow||mirror||native)?'ok':'warn'),label+' · 25×16')
  station.kick()
 }
 const twin=h('div',{class:'lab-twin twin studio-twin'},
  h('div',{class:'twin-view studio-view'},stage,h('div',{class:'twin-top'},badge,mode),
   station.mode==='webgl'?h('div',{class:'zoom'},plain('',()=>station.zoom(.85),{icon:'plus',kind:'icon',label:'Приблизить'}),plain('',()=>station.zoom(1.18),{icon:'minus',kind:'icon',label:'Отдалить'})):null),
  h('div',{class:'studio-deck'},h('div',{class:'studio-output'},switchView,sendKey,applyKey,themeKey,stopKey,delivery),listenWarning,history,views,h('div',{class:'tools'},run,station.mode==='webgl'?[orbit,hold,plain('Сброс вида',()=>{views.set(camera='front');station.setView('front')})]:null),
   simKeys,caption))

 const sceneOf=name=>name==='face'?'Циферблат':name==='frames'?'Свои кадры':lib.map.get(name)?.title||'Нет сцены: '+name
 const tune=x=>cfg.tunes[x.key]||{speed:x.speed,brightness:x.brightness}
 const isNight=now=>sim.day==='night'||sim.day==='auto'&&night(cfg.screen.schedule,now)
 function frameList(){if(frameCache.src!==cfg.frames.items){frameCache={src:cfg.frames.items,list:cfg.frames.items.map(unpack)}}return frameCache.list}
 function plan(now){
  const dark=isNight(now)
  let who=shown.state||'idle',scene,ring,ringKey
  if(shown.kind==='state'&&who==='idle'&&dark)who='night'
  if(shown.kind==='theme'&&lib.map.has(shown.id)){scene=shown.id;ring=themeRing(lib.map.get(scene));ringKey=scene}
  else if(shown.kind==='music'){
   scene=!sound.playing&&sound.kind!=='off'?'music/pause':sound.skipping?'music/skip':cfg.music.scene;ring=cfg.music.ring;ringKey='music'
  }else if(shown.kind==='state'){scene=cfg.states[who].scene;ring=cfg.states[who].ring;ringKey=who}
  else{
   scene=shown.kind==='scene'?shown.id:shown.kind
   const own=lib.map.get(scene)
   ring=own?.ring||(own?.group==='music'&&cfg.music.react?cfg.music.ring:cfg.states[own?.group==='jarvis'&&cfg.states[scene.split('/')[1]]?scene.split('/')[1]:dark?'night':'idle'].ring);ringKey=scene
  }
  const x=lib.map.get(scene),t=x?tune(x):null
  if(!x&&scene!=='frames')scene='face'
  const cap=dark?Math.min(cfg.screen.brightness,cfg.screen.night_max):cfg.screen.brightness
  return {scene,x,ring,ringKey,dark,who,speed:t?t.speed:50,gain:cap/100*(t?t.brightness:100)/100,screenPct:cap,ringPct:dark?Math.min(ring.brightness,ring.night_max):ring.brightness}
 }
 const context=(now,p)=>({now,temp:p?.scene==='face'?temperature:sim.temp,icon:p?.scene==='face'&&icon,wind:sim.wind,track:sound.track,timer:{left:timer,total:300},fraction:timer/300,state:p?.x?.group==='jarvis'?p.scene.split('/')[1]:p?.who||'idle',volume:40,audio:sound.audio})
 function inputFor(now,p){
  let frames=null
  if(p.scene==='frames'){
   let list=frameList()
   if(still&&list.length)list=[list[Math.min(selectedFrame(),list.length-1)]]
   frames={...cfg.frames,list}
  }
  return {key:p.scene,still,scene:p.x,frames,face:cfg,speed:p.speed,gain:p.gain,ring:p.ring,ringKey:p.ringKey,ringGain:previewRingGain(p.ring,p.ringPct),ctx:context(now,p)}
 }
 let last=''
 function liveFrame(dt,now){
  const saved=base.value,station=app.board.station
  const dark=station?.meta?.mode==='night'||night(saved.screen.schedule,now)
  const {state:who,ring:defaultRing}=liveRing(saved,station,auto,dark)
  const key=activePack?.id+'/'+who,slot=who==='music'?saved.music:saved.states[who]
  const ring=activePack&&slot?.scene!==key?lib.map.get(key)?.ring||defaultRing:defaultRing
  const pct=dark?Math.min(ring.brightness,ring.night_max):ring.brightness
  const ctx=context(now,{who})
  const out=liveShow.step(livePaused?0:dt,{key:'native',face:nativeClock,still:livePaused,
   gain:.8,speed:50,ring,ringKey:who,ringGain:previewRingGain(ring,pct),ctx})
  const origin=overlay?'Штатный индикатор (макет) · '+STATES[overlay]:mirror?activeScene+' · по загруженному GIF':native?'Штатные часы · время браузера':'Часы модели · нет подтверждения'
  const label=origin+' · кольцо (макет) '+PATTERNS[ring.pattern].toLowerCase()+' '+pct+'%'+(livePaused?' · анимация на паузе':'')
  if(last!==label)clear(caption,last=label)
  return {screen:overlay?indicator(livePaused?freeze:performance.now()):mirror?mirror.screen(livePaused?freeze:performance.now()):out.screen,ring:out.ring,moving:!livePaused}
 }
 station.drive(dt=>{
  const frozen=follow?livePaused:still,step=frozen?0:dt,now=new Date()
  sound.step(frozen?.016:dt,frozen)
  timer=Math.max(0,timer-step);if(!timer&&!realTimer)timer=300
  if(follow){
   if(!sendKey.hidden||!applyKey.hidden||!themeKey.hidden)sendKey.hidden=applyKey.hidden=themeKey.hidden=true
   return liveFrame(dt,now)
  }
  const p=plan(now),x=inputFor(now,p),c=x.ctx
  const pack=shown.kind==='theme'&&!!p.x
  if(sendKey.hidden!==(pack||p.scene==='face'))sendKey.hidden=pack||p.scene==='face'
  if(applyKey.hidden!==(pack||p.scene!=='face'))applyKey.hidden=pack||p.scene!=='face'
  if(themeKey.hidden===pack)themeKey.hidden=!pack
  const out=show.step(step,x)
  if(cards.length&&(still||(seen+=dt)>.045)){for(const k of cards)k.draw(still?0:seen,c);seen=0}
  const text='На модели: '+(shown.kind==='theme'?themeSets.find(q=>q.id===p.x?.pack)?.title+' · '+(STATES[p.who]||'Музыка')+' · ':'')+(shown.kind==='state'?STATES[p.who]+' · ':'')+sceneOf(p.scene)+' · экран '+Math.round(p.gain*100)+'%'+(p.scene==='face'?' · после применения часы идут без сайта':still?' · один кадр':'')+' · кольцо (макет) '+PATTERNS[p.ring.pattern].toLowerCase()+' '+p.ringPct+'%'+(p.dark?' · ночь':'')
  if(text!==last)clear(caption,last=text)
  return {...out,moving:!still}
 })
 const touch=()=>station.kick()

 let seq=0
 function report(x){
  ready=x?.available===true
  active=ready&&x.active===true
  native=ready&&x.active===false&&!x.reason
  clockOn=active&&x.clock
  overlay=active&&STATES[x.overlay]?x.overlay:''
  temperature=x?.temperature?.temp_c
  icon=x?.temperature?.icon
  activePack=themeSets[themes.findIndex(p=>p.id===x?.theme)]
  if(activePack&&!compact&&!chosenTheme&&!dirty()&&themeID!==activePack.id){
   themeID=activePack.id
   if(tab==='themes')render()
  }
  if(activePack&&!chosenModes){
   field(idleMode).value=x.idle_clock?'clock':'scene'
   field(musicMode).value=x.music_clock?'clock':'scene'
  }
  clear(weather,Number.isFinite(temperature)?x.temperature.condition+' · '+Math.round(temperature)+' °C · '+new Date(x.temperature.at*1000).toLocaleTimeString('ru-RU',{hour:'2-digit',minute:'2-digit'}):'Нет свежих данных · на часах —°')
  applyKey.disabled=sendKey.disabled=themeKey.disabled=!ready
  if(x?.listening_sync){
   const warn=x.listening_sync==='conflict'
   if(warn&&listenWarning.hidden)clear(listenWarning,'GIF слушания не прошли проверку. Неизвестные файлы прошивки не заменены.')
   listenWarning.hidden=!warn
  }
  if(compact){
   const prev=mirror
   mirror=overlay?null:liveClip(x,prev,performance.now())
   if(mirror!==prev)freeze=performance.now()
   auto=active?overlay||x.auto:''
   activeScene=clockOn?'Живой циферблат':(activePack?activePack.title+' · ':'')+(LIVE[auto]||'Своя сцена')
  }
  syncView()
  const events=x?.changes||[]
  history.hidden=!events.length
  clear(journal,...events.slice().reverse().map(v=>h('div',{},new Date(v.at).toLocaleTimeString('ru-RU')+' · '+(v.follow_up?'Жду продолжения':LIVE[v.scene])+' · '+(v.matrix_match?'кадр совпал':v.matrix_match===false?v.scene==='listening'?'индикатор SDK':'другой кадр':v.fetched?'GIF загружен':'загрузка не подтверждена'))),note('Последние 12 сцен. Совпадение проверяется на матрице.'))
  const countdown=x?.left>=0?' · таймер '+Math.floor(x.left/60)+':'+String(x.left%60).padStart(2,'0'):''
  realTimer=!!x?.auto&&x.left>=0
  if(realTimer){timer=x.left;touch()}
  const msg=x?.reason||(activePack?'Авто · '+activePack.title+' · '+LIVE[x.auto]+countdown+(x.matrix_match?' · на матрице':x.fetched?' · GIF загружен':' · отправлено')+(clockOn&&x.fetched?'. Сайт можно закрыть.':''):overlay?'После диалога вернутся часы.':clockOn?(x.fetched?'Живой циферблат загружен. Сайт можно закрыть.':'Обновляю циферблат…'):x?.auto?'Авто · '+STATES[x.auto]+countdown+(x.fetched?' · GIF загружен':' · отправлено'):!ready?'Вывод недоступен. Доступен редактор.':x.active?x.fetched?'Станция запросила GIF. Проверьте экран.':'Жду загрузки GIF.':'Показ GIF выключен. Экраном управляет Яндекс.')
  const brightness=Number.isInteger(x?.brightness)?' · яркость '+x.brightness+'%':''
  const sync=x?.listening_sync==='ready'?' · GIF слушания обновлены':x?.listening_sync==='pending'?' · проверяю GIF слушания…':''
  const line=msg+brightness+sync+(x?.clock_ring_quiet?' · кольцо на Станции погашено':'')
  if(delivery.textContent!==line)clear(delivery,line)
 }
 let nextPoll,reading=null,disposed=false,writing=false
 async function refresh(signal){
  if(disposed||reading||writing||document.hidden)return
  clearTimeout(nextPoll)
  const id=++seq,request=new AbortController()
  reading=request
  const cancel=()=>request.abort(),deadline=setTimeout(cancel,5000)
  signal?.addEventListener('abort',cancel,{once:true})
  try{
   const x=await app.run('studio-status',compact?{rev:mirror?.revision||'live'}:{},request.signal)
   if(alive()&&id===seq)report(x)
  }catch(e){
   if(!disposed&&!signal?.aborted&&!document.hidden&&alive()&&id===seq)
    report({reason:e.name==='AbortError'?'Экран не ответил. Повторяю запрос…':e.message})
  }finally{
   clearTimeout(deadline)
   signal?.removeEventListener('abort',cancel)
   reading=null
   if(compact&&!disposed&&alive()&&!document.hidden)nextPoll=setTimeout(refresh,auto&&['listening','thinking','speaking'].includes(auto)?400:1000)
  }
 }
 async function output(op,args){
  ++seq;writing=true;clearTimeout(nextPoll);reading?.abort()
  clear(delivery,'Отправляю команду…')
  try{
   const x=await app.write(op,args)
   if(!alive())return
   follow=compact;report(x)
   app.toast(op==='studio-stop'?'Запрошен штатный экран.':x?.theme?'Тема сохранена на Станции.':x?.clock?'Циферблат отправлен.':'Сцена отправлена.')
  }catch(e){clear(delivery,e.message);throw e}
  finally{writing=false;if(!disposed)refresh()}
 }
 async function autoScene(pack,clock=false){
  endDemo()
  if(timeError())throw Error(timeError())
  if(clock)field(idleMode).value='clock'
  const data=themeProgram(pack,copy(cfg),field(idleMode).value==='clock',field(musicMode).value==='clock')
  data.theme=themes[themeSets.indexOf(pack)].id
  bindTheme(pack)
  await rememberSettings()
  await output('studio-program',{data})
  chosenModes=false
  chosenTheme=false
 }
 function bindTheme(pack){
  themeID=pack.id
  for(const q of pack.scenes){
   const scene=lib.map.get(pack.id+'/'+q.id),saved=copy(themeRing(scene))
   const slot=q.id==='music'?cfg.music:cfg.states[q.id]
   slot.scene=scene.key;slot.ring=saved
  }
 }
 async function rememberSettings(){
  if(!dirty())return
  clearTimeout(wait);wait=0;persist();status()
  try{base=await app.write('save',{item:'studio',data:copy(cfg),rev})}
  catch(e){
   if(e.status===409){await reload();status();throw Error('Настройки изменились. Сравните черновик.')}
   throw Error(e.message+'. Черновик сохранён. Показ не изменён.')
  }
  rev=base.rev
  persist();status()
  if(!compact&&alive())render()
 }
 function applyTheme(){
  const pack=themeSets.find(p=>shown.id===p.id+'/'+shown.state)
  if(!pack)throw Error('Выберите тему.')
  return autoScene(pack)
 }
 async function applyDial(){
  endDemo()
  const error=timeError()
  if(error)throw Error(error)
  const selected=themeSets.find(p=>cfg.states.listening.scene===p.id+'/listening')
  const pack=cfg.states.listening.scene!==base.value.states.listening.scene?selected:activePack||selected
  if(pack)return autoScene(pack,true)
  const data=copy(dialPayload(cfg))
  await rememberSettings()
  return output('studio-clock',{data})
 }
 async function sendScene(){
  endDemo();const now=new Date(),p=plan(now),x=inputFor(now,p)
  if(shown.kind==='theme')return applyTheme()
  if(p.scene==='face')return applyDial()
  return output('studio-show',{data:studioClip(x,show,sound)})
 }

 function persist(){
  try{if(dirty())localStorage.setItem(DRAFT,JSON.stringify({rev,config:cfg}));else localStorage.removeItem(DRAFT);broken=''}
  catch{broken='Браузер не даёт сохранить черновик: не перезагружайте страницу.'}
 }
 function status(){
  const d=dirty()
  clear(state,h('span',{},d?'Черновик: только в этом браузере':'Сохранено на панели'),h('span',{},'Сохранение не запускает показ'))
  state.classList.toggle('dirty',d);saveKey.disabled=revertKey.disabled=!d
  const lost=[...new Set([...Object.values(cfg.states).map(x=>x.scene),cfg.music.scene])].filter(x=>x!=='face'&&x!=='frames'&&!lib.map.has(x))
  clear(notice,broken?h('p',{class:'banner warn'},broken):null,
   d&&rev!==base.rev?h('div',{class:'banner warn'},h('span',{},'Настройка изменилась после того, как начат этот черновик. Сравните перед сохранением.'),
    plain('Сравнить',()=>app.confirm({title:'Сохранённое и черновик',message:'Слева сохранённая настройка, справа черновик.',ok:'Понятно',detail:compare(base.value,cfg)})),plain('Оставить черновик',()=>{rev=base.rev;persist();status()})):null,
   base.notice?h('p',{class:'banner warn'},base.notice):null,addons.notice?h('p',{class:'banner warn'},addons.notice):null,
   lost.length?h('p',{class:'banner warn'},'Нет сцен: '+lost.join(', ')+'. Вместо них показан циферблат.'):null)
 }
 let wait=0
 function changed(redraw){clearTimeout(wait);wait=setTimeout(()=>{wait=0;persist();status()},120);if(redraw)render();touch()}
 function look(x){selection=shown=x;touch()}

 function face(){
  const s=cfg.screen,w=cfg.widgets,wrong=h('p',{class:'error',role:'alert'})
  const check=()=>clear(wrong,timeError());check()
  return h('div',{},
   h('div',{class:'chips',role:'group','aria-label':'Готовые циферблаты'},lib.faces.map(f=>plain(f.title,()=>{cfg.clock=copy(f.clock);cfg.widgets=[...f.widgets];cfg.rotate_s=f.rotate_s;changed(true)},{kind:'chip',pressed:stable(f.clock)===stable(cfg.clock)&&stable(f.widgets)===stable(w)}))),
   h('div',{class:'form-grid'},select('Шрифт часов',cfg.clock.font,FONTS,v=>{cfg.clock.font=v;changed(true)}),
    h('div',{class:'field'},h('span',{class:'cap'},'Формат'),seg('Формат часов',{24:'24 ч',12:'12 ч'},cfg.clock.hours,v=>{cfg.clock.hours=Number(v);changed()})),
    h('div',{class:'field'},h('span',{class:'cap'},'Двоеточие'),seg('Двоеточие',COLONS,cfg.clock.colon,v=>{cfg.clock.colon=v;changed()},{cls:'wrap'}))),
   h('h3',{},'Что ещё на экране'),
   h('div',{class:'chips',role:'group','aria-label':'Виджеты'},Object.entries(WIDGETS).map(([k,name])=>{const at=w.filter(x=>x!=='minute').indexOf(k);return plain((at>=0&&w.length>1?at+1+'. ':'')+name,()=>{cfg.widgets=w.includes(k)?w.filter(x=>x!==k):[...w,k];changed(true)},{kind:'chip',pressed:w.includes(k)})})),
   h('div',{class:'form-grid'},slider('Смена виджетов',cfg.rotate_s,2,60,1,v=>{cfg.rotate_s=v;changed()},v=>'каждые '+v+' с'),
    w.includes('text')?[input('Текст',cfg.text.value,v=>{cfg.text.value=v;changed()},{maxlength:80,hint:'До 80 знаков. Длинный текст идёт бегущей строкой.'}),slider('Скорость строки',cfg.text.speed,1,100,1,v=>{cfg.text.speed=v;changed()})]:null,
    w.includes('temp')?h('div',{class:'field'},weather,document.getElementById('weather-credit').content.cloneNode(true)):null),
   h('h3',{},'Яркость экрана'),
   note('Общее расписание часов и анимаций по Москве.'),
   h('div',{class:'form-grid wide'},stepper('Днём',s.brightness,v=>{s.brightness=v;changed()}),stepper('Потолок ночью',s.night_max,v=>{s.night_max=v;changed()})),
   h('div',{class:'form-grid'},toggle('Ночь по расписанию',s.schedule.enabled,v=>{s.schedule.enabled=v;changed()}),timeField('Начало',s.schedule.start,v=>{s.schedule.start=v;changed();check()}),timeField('Конец',s.schedule.end,v=>{s.schedule.end=v;changed();check()})),wrong)
 }
 const timeError=()=>{const x=cfg.screen.schedule;return !TIME.test(x.start)||!TIME.test(x.end)?'Время начала и конца: ЧЧ:ММ, от 00:00 до 23:59.':x.start===x.end?'Начало и конец расписания совпадают.':''}

 function player(redraw=render){
  const name=h('p',{class:'hint'},sound.kind==='file'?'Играет: '+sound.fileName:sound.kind==='demo'?'Беззвучный ритм 112 ударов в минуту.':'Уровень на нуле.')
  const file=h('input',{type:'file',accept:'audio/*',hidden:true,'aria-label':'Аудиофайл'})
  file.addEventListener('change',()=>app.act(async()=>{if(file.files[0])await sound.open(file.files[0]);if(alive())redraw()}))
  const pick=seg('Источник ритма',SOURCES,sound.kind,v=>{if(v==='file'){file.click();return false}sound.use(v);redraw();touch()})
  return h('div',{class:'source'},pick,file,h('div',{class:'tools'},plain('Реакция на музыку',()=>{const on=!(cfg.music.react&&shown.kind==='music');cfg.music.react=on;look(on?{kind:'music'}:{kind:'state',state:'idle'});changed();redraw()},{act:'react',pressed:cfg.music.react&&shown.kind==='music',title:'Экран и кольцо идут под один уровень и ритм'}),plain('',()=>{sound.toggle();redraw();touch()},{icon:sound.playing?'pause':'play',kind:'icon',label:sound.playing?'Пауза':'Играть',disabled:sound.kind==='off'}),plain('',()=>{sound.next();touch()},{icon:'next',kind:'icon',label:'Следующий трек',disabled:sound.kind==='off'})),name,
   note('Аудио остаётся в браузере. Для сцены с откликом на файл отправится один кадр. Уровень звука Станции недоступен.'))
 }
 function themeScreen(){
  const pack=themeSets.find(p=>p.id===themeID)||themeSets[0]
  const x=lib.map.get(pack.id+'/'+eventID),v=tune(x)
  const binding=id=>id==='music'?cfg.music:cfg.states[id]
  const applied=pack.scenes.every(q=>binding(q.id).scene===pack.id+'/'+q.id)
  const chosen=binding(eventID).scene===x.key
  const r=themeRing(x),name=STATES[eventID]||'Музыка'
  function focus(){
   look({kind:'theme',id:x.key,state:eventID})
  }
  function pick(id,event){
   chosenTheme=true;themeID=id;eventID=event;render()
  }
  function tile(p){
   const scene=lib.map.get(p.id+'/'+eventID),c=h('canvas',{width:W,height:H,'aria-hidden':'true'}),g=c.getContext('2d'),a=new Float32Array(N)
   let t=0
   cards.push({draw(dt,ctx){t+=dt*rate(tune(scene).speed);drawScene(a,scene,t,ctx);paintDots(g,a)}})
   return h('button',{type:'button',class:'card character','data-theme':p.id,style:{'--accent':scene.ring.from},'aria-pressed':String(p.id===pack.id),onclick:()=>{endDemo();pick(p.id,eventID)}},c,h('b',{},p.title),h('small',{},p.rings[0].title))
  }
  function apply(){
   bindTheme(pack)
   changed(true);app.toast('Тема в черновике. Нажмите «Сохранить».')
  }
  function setTune(k,val){cfg.tunes[x.key]={...tune(x),[k]:val};changed()}
  function update(k,val,redraw=false){
   r[k]=val
   if(chosen)binding(eventID).ring=copy(r)
   changed(redraw)
  }
  focus()
  const seq=['idle','listening','thinking','speaking','idle']
  return h('div',{},h('div',{class:'cards cast'},themeSets.map(tile)),
   h('div',{class:'theme-head'},h('h3',{},pack.title),tag(applied?'Назначена':'11 сцен'),plain('Скачать пак',()=>download(pack.id+'.json',{...pack,id:'my-'+pack.id}))),
   h('div',{class:'tools'},key('В черновик',apply,{act:'theme-use'}),plain(reel?'Остановить диалог':'Пример диалога',()=>{
    if(reel){endDemo();render();return}
    let i=0
    reel=setInterval(()=>{if(++i===seq.length-1)endDemo();pick(pack.id,seq[i])},2400)
    pick(pack.id,seq[0])
   })),
   h('div',{class:'form-grid wide'},idleMode,musicMode),
   note('Применение сохраняет все 11 сцен. Яркость меняется по расписанию часов.'),
   h('div',{class:'ring-states'},pack.scenes.map(q=>h('button',{type:'button',class:'ring-state','data-event':q.id,'aria-pressed':String(eventID===q.id),onclick:()=>{endDemo();pick(pack.id,q.id)}},h('i',{class:'dot',style:{'--dot':themeRing(lib.map.get(pack.id+'/'+q.id)).from}}),h('b',{},STATES[q.id]||'Музыка'),h('small',{},q.title)))),
   h('h3',{},name+' · '+x.title),
   h('div',{class:'form-grid'},slider('Скорость',v.speed,1,100,1,n=>setTune('speed',n)),slider('Яркость сцены',v.brightness,1,100,1,n=>setTune('brightness',n))),
   note(ringHint),h('div',{class:'theme-head'},h('h3',{},'Верхнее кольцо · макет'),plain('Скачать .led',()=>{
    const now=new Date(),p=plan(now)
    download(pack.id+'-'+x.id+'.led',ringPattern(r,p.ringPct,context(now,p)))
   }),plain('Вид сверху',()=>{station.setView('ring');views.set(camera='ring')})),
   h('div',{class:'form-grid'},select('Рисунок',r.pattern,PATTERNS,n=>update('pattern',n,true)),
    color('Первый цвет',r.from,n=>update('from',n)),color('Второй цвет',r.to,n=>update('to',n)),
    slider('Яркость кольца',r.brightness,0,100,1,n=>update('brightness',n)),slider('Скорость кольца',r.speed,1,100,1,n=>update('speed',n)),slider('Длина хвоста',r.tail,1,100,1,n=>update('tail',n)),slider('Потолок ночью',r.night_max,0,100,1,n=>update('night_max',n)),toggle('Обратное вращение',r.reverse,n=>update('reverse',n))),
   !chosen?note('Чтобы сохранить это кольцо, сначала примените тему.'):null)
 }
 function gallery(){
  const list=[...lib.map.values()].filter(x=>group==='own'?addons.value.packs.some(p=>p.id===x.pack):x.group===group&&BUILTIN.includes(x.pack))
  if(list.length&&!list.some(x=>x.key===picked))picked=list[0].key
  const x=lib.map.get(picked),mine=x&&list.includes(x)
  cards=[]
  const grid=h('div',{class:'cards'},list.map(q=>{
   const c=h('canvas',{width:W,height:H,'aria-hidden':'true'}),g=c.getContext('2d'),v=new Float32Array(N),m={drift:0,peaks:new Map()};let t=1.35
   cards.push({draw(dt,ctx){const u=tune(q),r=2**((u.speed-50)/25);t+=dt*r;m.drift+=dt*r*ctx.wind;drawScene(v,q,t,q.group==='jarvis'?{...ctx,state:q.id}:ctx,m,dt);paintDots(g,v,.25+.75*u.brightness/100)}})
   return h('button',{type:'button',class:'card','aria-pressed':String(q.key===picked),'data-scene':q.key,onclick:()=>{picked=q.key;look({kind:'scene',id:q.key});render();body.querySelector(`[data-scene="${q.key}"]`)?.focus({preventScroll:true})}},c,h('span',{},q.title))
  }))
  return h('div',{},seg('Раздел галереи',GROUPS,group,v=>{group=v;render();look({kind:'scene',id:picked})},{cls:'wrap'}),
   group==='weather'?h('div',{class:'form-grid'},slider('Температура для сцены',sim.temp,-40,45,1,v=>{sim.temp=v;touch()},v=>v+'°'),slider('Ветер для сцены',sim.wind,0,30,1,v=>{sim.wind=v;touch()},v=>v+' м/с')):null,
   group==='music'?player():null,
   list.length?grid:note('Дополнений с анимациями пока нет. Файл добавляется на вкладке «Дополнения».'),
   mine?[h('h3',{},x.title),h('div',{class:'form-grid wide'},stepper('Скорость',tune(x).speed,v=>{cfg.tunes[x.key]={...tune(x),speed:v};changed()},{min:1,suffix:''}),stepper('Яркость сцены',tune(x).brightness,v=>{cfg.tunes[x.key]={...tune(x),brightness:v};changed()})),
    h('div',{class:'form-grid'},select('Показывать в состоянии','',{'':'Не назначать',...STATES,music:'Музыка'},v=>{if(!v)return;if(v==='music')cfg.music.scene=x.key;else cfg.states[v].scene=x.key;changed();app.toast(x.title+' → '+(STATES[v]||'Музыка'))}),
     cfg.tunes[x.key]?h('div',{class:'field'},h('span',{class:'cap'},'Скорость и яркость изменены'),plain('Как в наборе',()=>{delete cfg.tunes[x.key];changed(true)})):null)]:null)
 }
 function sceneChoice(current){
  const all={face:'Циферблат',frames:'Свои кадры'};for(const x of lib.map.values())all[x.key]=x.title+' · '+(themeSets.find(p=>p.id===x.pack)?.title||GROUPS[x.group]||'Дополнение')
  if(!all[current])all[current]='Нет сцены: '+current
  return all
 }
 function ring(){
  const music=ringState==='music',own=music?cfg.music:cfg.states[ringState],r=own.ring,name=music?'Музыка':STATES[ringState]
  const choose=k=>{ringState=k;look(k==='music'?{kind:'music'}:{kind:'state',state:k});render();body.querySelector(`[data-state="${k}"]`).focus({preventScroll:true})}
  const dot=k=>{const q=k==='music'?cfg.music.ring:cfg.states[k].ring;return {'--dot':q.pattern==='off'?'#3a3f48':q.from}}
  return h('div',{},
   note(ringHint),h('div',{class:'ring-states',role:'group','aria-label':'Состояние кольца'},Object.entries({...STATES,music:'Музыка'}).map(([k,n])=>h('button',{type:'button',class:'ring-state','aria-pressed':String(k===ringState),'data-state':k,onclick:()=>choose(k)},h('i',{class:'dot','aria-hidden':'true',style:dot(k)}),h('b',{},n),h('small',{},PATTERNS[(k==='music'?cfg.music.ring:cfg.states[k].ring).pattern])))),
   music?player():null,
   h('div',{class:'form-grid'},select('Рисунок · '+name,r.pattern,PATTERNS,v=>{r.pattern=v;changed(true)}),select('Экран · '+name,own.scene,sceneChoice(own.scene),v=>{own.scene=v;changed()})),
   h('div',{class:'chips',role:'group','aria-label':'Готовые кольца'},lib.rings.map(p=>plain(p.title,()=>{own.ring=copy(p.ring);changed(true)},{kind:'chip',pressed:stable(p.ring)===stable(r)}))),
   h('div',{class:'form-grid'},r.pattern==='rainbow_soft'||r.pattern==='off'?null:color(DUAL.has(r.pattern)?'Первый цвет':'Цвет',r.from,v=>{r.from=v;body.querySelector(`[data-state="${ringState}"] .dot`)?.style.setProperty('--dot',v);changed()}),
    DUAL.has(r.pattern)?color('Второй цвет',r.to,v=>{r.to=v;changed()}):null,
    slider('Скорость',r.speed,1,100,1,v=>{r.speed=v;changed()}),slider('Плавность и хвост',r.tail,1,100,1,v=>{r.tail=v;changed()}),
    h('div',{class:'field'},h('span',{class:'cap'},'Вращение'),seg('Направление вращения',{false:'По часовой',true:'Против'},r.reverse,v=>{r.reverse=v==='true';changed()}))),
   h('div',{class:'form-grid wide'},stepper('Яркость кольца',r.brightness,v=>{r.brightness=v;changed()}),stepper('Потолок ночью',r.night_max,v=>{r.night_max=v;changed()})))
 }
 function framesTab(){
  editor=framesEditor(cfg.frames,next=>{cfg.frames=next;changed()},touch)
  return editor.el
 }
 async function saveAddons(packs,done){
  try{addons=await app.write('save',{item:'addons',data:{version:1,packs},rev:addons.rev})}
  catch(e){if(e.status===409)addons=await app.read('addons');throw e}
  index();render();status();touch();app.toast(done)
 }
 function addonsTab(){
  const problem=h('p',{class:'error',role:'alert'}),area=h('textarea',{id:nextId(),rows:'6',spellcheck:'false','aria-label':'JSON дополнения',placeholder:'{"format":"jarvis-pack","version":1,…}'}),file=h('input',{type:'file',accept:'.json,application/json',hidden:true,'aria-label':'Файл дополнения'})
  file.addEventListener('change',async()=>{const f=file.files[0];if(f&&f.size>48*1024)clear(problem,'Размер дополнения: до 48 КиБ');else if(f){area.value=await f.text();clear(problem)}file.value=''})
  const count=p=>['сцен '+(p.scenes||[]).length,'циферблатов '+(p.faces||[]).length,'колец '+(p.rings||[]).length].filter(x=>!x.endsWith(' 0')).join(' · ')
  const add=async()=>{
   clear(problem)
   try{
    let x;try{x=JSON.parse(area.value)}catch{throw Error('Это не JSON')}
    const p=await app.run('pack-check',{data:x}),old=addons.value.packs.find(q=>q.id===p.id)
    if(!await app.confirm({title:(old?'Обновить «':'Добавить «')+p.title+'»?',message:'В дополнении: '+count(p)+'. Это только описание сцен, код в нём не выполняется. Прошлый список сохранится в копиях.',ok:old?'Обновить':'Добавить'}))return
    await saveAddons([...addons.value.packs.filter(q=>q.id!==p.id),p],'Дополнение добавлено')
   }catch(e){if(area.isConnected)clear(problem,e.message);throw e}
  }
  const row=(p,own)=>h('li',{},h('b',{},p.title),h('span',{class:'dim'},count(p)),own?h('span',{class:'tools'},plain('Скачать',()=>download(p.id+'.json',p)),key('Удалить',async()=>{
   if(!await app.confirm({title:'Удалить «'+p.title+'»?',message:'Состояния, где выбраны его сцены, покажут циферблат. Вернуть список можно из копий.',ok:'Удалить',risk:true}))return
   await saveAddons(addons.value.packs.filter(q=>q!==p),'Дополнение удалено')},{kind:'danger'})):h('span',{class:'tools'},tag('встроенный'),plain('Скачать',()=>download('jarvis-'+p.id+'.json',themeSets.includes(p)?{...p,id:'my-'+p.id}:p))))
  return h('div',{},h('ul',{class:'pack-list'},[...packs,...themeSets].map(p=>row(p,false)),addons.value.packs.map(p=>row(p,true))),
   h('h3',{},'Добавить дополнение'),area,h('div',{class:'tools'},key('Проверить и добавить',add,{kind:'primary',act:'pack-add'}),plain('Открыть файл',()=>file.click()),file,plain('Скачать мои настройки как набор',()=>download('my-faces.json',mine()))),problem,
   note('Дополнение — один JSON-файл до 48 КиБ: сцены из готовых слоёв, циферблаты и кольца. Скачанный встроенный набор можно взять за образец.'))
 }
 function mine(){
  return {format:'jarvis-pack',version:1,id:'my-set',title:'Мой набор',scenes:[],faces:[{id:'face',title:'Мой циферблат',clock:copy(cfg.clock),widgets:[...cfg.widgets],rotate_s:cfg.rotate_s}],rings:[...Object.entries(STATES),['music','Музыка']].map(([k,n])=>({id:k,title:n,ring:copy(k==='music'?cfg.music.ring:cfg.states[k].ring)}))}
 }

 function render(){
  editor?.destroy();editor=null;cards=[]
  clear(body,{themes:themeScreen,face,gallery,ring,frames:framesTab,addons:addonsTab}[tab]())
  touch()
 }
 const focusOf={themes:()=>shown,face:()=>({kind:'face'}),gallery:()=>({kind:'scene',id:picked}),ring:()=>ringState==='music'?{kind:'music'}:{kind:'state',state:ringState},frames:()=>({kind:'frames'}),addons:()=>({kind:'state',state:'idle'})}
 const tabs=seg('Разделы студии',TABS,tab,v=>{endDemo();app.hush();tab=v;const w=v==='ring'?'ring':'front';if(v!=='addons'){views.set(camera=w);station.setView(w)}render();look(focusOf[v]())},{cls:'tabs'})

 async function reload(){base=await app.read('studio')}
 const settle=()=>{endDemo();custom.clear();cfg=copy(base.value);if(tab!=='themes')setTheme();rev=base.rev;clearTimeout(wait);persist();status();render()}
 async function save(){
  const wrong=timeError();if(wrong){if(tab!=='face'){tab='face';tabs.set(tab);render()}throw Error(wrong+' Черновик сохранён в браузере.')}
  if(!await app.confirm({title:'Сохранить студию?',message:'Сохранить настройки на панели без изменения показа?',ok:'Сохранить'}))return
  await rememberSettings()
  app.toast('Студия сохранена')
 }
 async function revert(){if(await app.confirm({title:'Отбросить черновик?',message:'Все несохранённые изменения студии пропадут.',ok:'Отбросить',risk:true})){await reload();settle()}}
 async function defaults(){if(await app.confirm({title:'Взять заводские значения?',message:'Изменится только черновик.',ok:'Взять'})){cfg=await asset('studio.json');custom.clear();setTheme();changed(true)}}
 const saveKey=key('Сохранить',save,{kind:'primary',act:'save-studio'}),revertKey=key('Отбросить',revert),resetKey=key('Заводские',defaults)
 if(compact)root.append(twin,h('div',{class:'savebar'},state),notice)
 else root.append(h('div',{class:'lab studio'},twin,h('div',{class:'lab-work'},notice,tabs,body,h('div',{class:'sticky-save'},h('div',{class:'savebar'},state,resetKey,revertKey,saveKey)),plain('Архив прежних макетов',()=>app.go('legacy')))))
 status()
 if(!compact)render()
 look(selection||focusOf[tab]())
 const hidden=()=>{if(document.hidden){clearTimeout(nextPoll);reading?.abort();sound.hush()}else if(compact)refresh()};document.addEventListener('visibilitychange',hidden)
 return {mounted:refresh,refresh,destroy(){disposed=true;clearTimeout(nextPoll);reading?.abort();endDemo();if(wait){clearTimeout(wait);persist()}document.removeEventListener('visibilitychange',hidden);editor?.destroy();sound.destroy();station.destroy()}}
}
