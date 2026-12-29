import {app,h,s,clear,panel,key,plain,seg,toggle,slider,stepper,line,note,led,copy,fin,NA} from '/kit.js'
import {createTune} from '/sound-source.js'
import {indexOf,dbOf,evenDB,stationDB,register,gainOf,stationGain} from '/volume.js'

const DRAFT='jc.sound.draft',SCALES={station:'Шкала Станции',even:'Ровная'}
const RAMPS=[['ramp_ms','Смена громкости'],['start_ms','Старт трека'],['pause_ms','Пауза'],['track_ms','Смена трека']]
const COMMANDS=['«сделай громкость 37»','«потише на 5 процентов»','«прибавь на 3 процента»','«плавно выключи музыку за 30 секунд»']
const stable=v=>v&&typeof v==='object'?'{'+Object.keys(v).sort().map(k=>JSON.stringify(k)+':'+stable(v[k])).join()+'}':JSON.stringify(v)
const db=v=>v===-Infinity?'тишина':v.toFixed(1).replace('.',',').replace('-','−')+' дБ'
const pause=v=>v?v+' мс':'сразу'
const stored=()=>{try{const x=JSON.parse(localStorage.getItem(DRAFT));return x?.config?.duck&&typeof x.rev==='string'?x:null}catch{return null}}
let target=37

export async function sound(root,{alive}){
 let base=null,cfg,rev='',missing='',live=null,liveError='',real=false,tune=null,now=0,from=0,goal=target,begin=0,span=0,raf=0,duck=0,duckFrom=0,duckGoal=0,duckBegin=0,duckSpan=0,sending=false,queued=null
 try{base=await app.read('audio')}catch(e){missing=e.message}
 cfg=base?copy(base.value):{version:1,enabled:false,scale:'station',tens:true,nudge:5,ramp_ms:400,start_ms:500,pause_ms:300,track_ms:250,sleep_s:30,ceiling:60,duck:{enabled:false,percent:35,down_ms:200,up_ms:700}}
 rev=base?.rev||'';now=target;from=target
 const saved=stored();if(base&&saved&&stable(saved.config)!==stable(base.value)){cfg=saved.config;rev=saved.rev}
 const dirty=()=>!!base&&stable(cfg)!==stable(base.value)

 const big=h('strong',{class:'vol-now'},'0'),fact=h('div',{class:'vol-fact'}),chart=h('div',{class:'curve'}),source=h('div'),notice=h('div',{class:'lab-notice'}),state=h('div',{class:'save-state'}),motion=h('i'),track=h('div',{class:'vol-track','aria-hidden':'true'},motion),listen=h('div',{class:'tools'}),tuning=h('div',{class:'tab-body'})
 const main=stepper('Целевая громкость',target,v=>aim(v),{big:5,cls:'vol'})

 const level=()=>{const w=duck*(1-cfg.duck.percent/100);return now*(1-w)}
 const gain=p=>cfg.scale==='even'?gainOf(p):p<1?gainOf(p)*stationGain(1)/gainOf(1):(()=>{const a=Math.floor(p),k=p-a,x=stationDB(a),y=stationDB(Math.min(100,a+1));return 10**((x+(y-x)*k)/20)})()
 function facts(){
  const i=indexOf(target,cfg.scale)
  clear(fact,line('Целевой',target+'%'),line('Реальный шаг железа',i+' из 100'+(live&&live.steps!==100?' · узел сообщил '+live.steps:'')),line('Уровень усилителя',db(stationDB(i))),line('Регистр усилителя',i?String(register(i)):'тишина'),line('Потолок',cfg.ceiling+' из 100 · '+db(stationDB(cfg.ceiling))+(i>cfg.ceiling?' · Станция остановится на нём':'')))
  clear(big,String(target))
  drawCurve(i)
 }
 function drawCurve(i){
  const X=p=>34+p/100*316,Y=v=>8+(-v)/54*112,path=f=>{let d='';for(let p=1;p<=100;p++)d+=(p>1?'L':'M')+X(p).toFixed(1)+' '+Y(f(p)).toFixed(1);return d}
  clear(chart,s('svg',{viewBox:'0 0 360 146',role:'img','aria-label':'Кривая громкости: сейчас '+target+'%, '+db(stationDB(i))},
   [0,-18,-36,-54].map(v=>[s('path',{d:`M34 ${Y(v)}H350`,class:'grid'}),s('text',{x:28,y:Y(v)+4,'text-anchor':'end'},String(v).replace('-','−'))]),
   [0,25,50,75,100].map(p=>s('text',{x:X(p),y:140,'text-anchor':p===100?'end':'middle'},p+'%')),
   s('path',{d:path(stationDB),class:cfg.scale==='station'?'on':'off'}),s('path',{d:path(evenDB),class:cfg.scale==='even'?'on':'off'}),
   target?s('circle',{cx:X(target),cy:Y(dbOf(target,cfg.scale)),r:4.5}):null),
   h('p',{class:'hint'},cfg.scale==='even'?'Каждый процент меняет громкость примерно на 0,54 дБ.':'Родная шкала Станции: до 10% почти не меняется, дальше растёт быстрее.'))
 }
 function frame(t){
  raf=0;if(document.hidden)return
  const k=span?Math.min(1,(t-begin)/span):1,q=duckSpan?Math.min(1,(t-duckBegin)/duckSpan):1
  now=from+(goal-from)*k;duck=duckFrom+(duckGoal-duckFrom)*q
  const v=level();motion.style.setProperty('width',v+'%');tune?.gain(gain(v))
  clear(moving,'Сейчас '+v.toFixed(v%1&&(k<1||q<1)?1:0).replace('.',',')+'%'+(k<1?' · переход к '+Math.round(goal)+'%':'')+(duck>.02?' · приглушено':''))
  if(k<1||q<1)raf=requestAnimationFrame(frame);else if(goal===0&&stopAt&&tune){stopAt=false;tune.stop()}
 }
 let stopAt=false
 const moving=h('p',{class:'hint'})
 const wake=()=>{if(!raf)raf=requestAnimationFrame(frame)}
 function glide(v,ms){from=now;goal=v;begin=performance.now();span=ms;wake()}
 function duckTo(v){duckFrom=duck;duckGoal=v;duckBegin=performance.now();duckSpan=v?cfg.duck.down_ms:cfg.duck.up_ms;wake()}
 function aim(v){target=v;stopAt=false;facts();glide(v,cfg.ramp_ms);if(real)send({percent:v})}
 async function send(order){
  if(sending){queued=order;return}
  sending=true
  try{live=await app.write('volume-set',{data:order});paintLive();if(!queued&&fin(live.target)&&'percent' in order&&live.target<order.percent){target=live.target;main.set(target);facts();glide(target,0);app.toast('Выше не пускает потолок: '+live.ceiling+' из 100')}}
  catch(e){real=false;liveError=e.message;paintLive();app.toast(e.message,true)}
  finally{sending=false;if(queued&&real){const next=queued;queued=null;send(next)}else queued=null}
 }

 function paintLive(){
  const ready=live&&live.enabled
  clear(source,h('p',{class:'sim',role:'status'},led(real?'ok':'warn'),h('span',{},real?'Управляет Станцией':'Симуляция / макет')),
   line('Громкость Станции',live&&fin(live.index)?live.index+' из '+live.steps:NA),
   ready?toggle('Управлять Станцией',real,async v=>{
    if(v&&!await app.confirm({title:'Управлять громкостью Станции?',message:'Ползунок начнёт менять настоящую громкость. Сейчас на Станции '+(live.percent??NA)+'%.',ok:'Включить'})){paintLive();return}
    real=v;if(v&&fin(live.percent)){target=live.percent;main.set(target);facts();glide(target,0)}paintLive()
   }):h('p',{class:'hint'},live?'Плавная громкость на Станции выключена в настройке. Ползунок работает как макет.':liveError||'Станция не ответила. Ползунок работает как макет.'))
 }
 let skip=0
 async function readLive(signal){
  if(!live&&skip-->0)return
  skip=6
  try{live=await app.run('volume',{},signal);liveError=''}catch(e){if(e.name==='AbortError')return;live=null;liveError=e.message+'.';real=false}
  if(alive())paintLive()
 }
 function paintListen(){
  clear(listen,plain(tune?'Остановить':'Послушать переход',()=>{
   if(tune){tune.stop();return}
   try{tune=createTune(()=>{tune=null;duckTo(0);if(alive())paintListen()})}catch{app.toast('Звук недоступен в этом браузере',true);return}
   now=from=0;glide(target,cfg.start_ms);paintListen()
  },{icon:tune?'pause':'play',pressed:!!tune,act:'listen'}),
   plain('Джарвис говорит',()=>{duckTo(duckGoal?0:1);paintListen()},{pressed:duckGoal>0,act:'duck',title:'Показать приглушение музыки'}),
   plain('Плавно выключить · '+cfg.sleep_s+' с',async()=>{stopAt=true;glide(0,cfg.sleep_s*1000);if(real)send({fade_s:cfg.sleep_s})},{act:'fade'}))
 }
 const ramp=(o,k,name)=>slider(name,o[k]||100,100,1500,50,v=>{o[k]=v<150?0:v;changed()},v=>pause(v<150?0:v))
 function paintTuning(){
  clear(tuning,h('div',{},
   toggle('Плавная громкость на Станции',cfg.enabled,v=>{cfg.enabled=v;changed()},'Заработает после обновления роутера и моста.'),
   h('div',{class:'form-grid'},h('div',{class:'field'},h('span',{class:'cap'},'Кривая'),seg('Кривая громкости',SCALES,cfg.scale,v=>{cfg.scale=v;changed();facts();wake()})),slider('Шаг «тише / громче»',cfg.nudge,1,20,1,v=>{cfg.nudge=v;changed()},v=>v+'%'),slider('Таймер выключения',cfg.sleep_s,5,600,5,v=>{cfg.sleep_s=v;changed();paintListen()},v=>v<60?v+' с':Math.floor(v/60)+' мин'+(v%60?' '+v%60+' с':''))),
   toggle('«Громкость 6» значит 60%',cfg.tens,v=>{cfg.tens=v;changed()},'Как у Алисы: число от 1 до 10 без слова «процентов» считается десятками.'),
   slider('Потолок громкости',cfg.ceiling,10,100,1,v=>{cfg.ceiling=v;changed();facts()},v=>v+' из 100 · '+db(stationDB(v))),
   h('p',{class:'hint'},'Голос и панель не поднимут громкость выше. Колонкой вручную — можно. Подъём всегда плавный, даже «сразу».'),
   h('h3',{},'Плавные переходы'),h('div',{class:'form-grid'},RAMPS.map(([k,n])=>ramp(cfg,k,n))),
   h('h3',{},'Пока Джарвис слушает и говорит'),
   toggle('Приглушать музыку',cfg.duck.enabled,v=>{cfg.duck.enabled=v;changed()}),
   h('div',{class:'form-grid'},slider('Оставить громкости',cfg.duck.percent,0,100,1,v=>{cfg.duck.percent=v;changed();wake()},v=>v+'%'),ramp(cfg.duck,'down_ms','Приглушение'),ramp(cfg.duck,'up_ms','Возврат'))))
 }
 function persist(){try{if(dirty())localStorage.setItem(DRAFT,JSON.stringify({rev,config:cfg}));else localStorage.removeItem(DRAFT)}catch{}}
 function changed(){persist();status()}
 function status(){
  const d=dirty()
  clear(state,h('span',{},!base?'Настройка Станции недоступна':d?'Черновик: только в этом браузере':'Сохранено на Станции'));state.classList.toggle('dirty',d)
  saveKey.disabled=revertKey.disabled=!d
  clear(notice,missing?h('p',{class:'banner warn'},'Настройка не прочитана: '+missing+'. Показаны значения по умолчанию.'):null,base?.notice?h('p',{class:'banner warn'},base.notice):null,
   d&&rev!==base.rev?h('div',{class:'banner warn'},h('span',{},'Настройка изменилась после того, как начат этот черновик.'),plain('Оставить черновик',()=>{rev=base.rev;changed()})):null)
 }
 const settle=()=>{cfg=copy(base.value);rev=base.rev;persist();status();paintTuning();paintListen();facts()}
 const saveKey=key('Сохранить',async()=>{
  if(!await app.confirm({title:'Сохранить плавную громкость?',message:'Роутер перечитает настройку. Сама громкость от сохранения не изменится. Прошлая версия останется в копиях.',ok:'Сохранить'}))return
  try{base=await app.write('save',{item:'audio',data:cfg,rev})}
  catch(e){if(e.status===409){base=await app.read('audio');status()}throw Error(e.message+'. Черновик сохранён в браузере.')}
  skip=0;settle();await readLive();app.toast('Плавная громкость сохранена')
 },{kind:'primary',act:'save-audio'}),revertKey=key('Отбросить',async()=>{base=await app.read('audio');settle()})

 root.append(h('div',{class:'sound'},notice,h('div',{class:'sound-top'},
  panel('Громкость 0–100',{cls:'vol-panel'},h('div',{class:'vol-head'},big,h('span',{class:'vol-pc','aria-hidden':'true'},'%'),h('div',{class:'vol-side'},source)),main,track,moving,listen,note('Проверка на слух играет только в этом браузере.')),
  panel('Что получит усилитель',{},fact,chart)),
  h('div',{class:'sound-low'},panel('Настройка',{},tuning),panel('Голосом',{},h('ul',{class:'says'},COMMANDS.map(x=>h('li',{},x))),note('Команды готовы в роутере. На Станции заработают после обновления и нового правила моста.'))),
  h('div',{class:'sticky-save'},h('div',{class:'savebar'},state,revertKey,saveKey))))
 paintLive();paintTuning();paintListen();facts();status();readLive()
 const visibility=()=>{if(!document.hidden)wake()};document.addEventListener('visibilitychange',visibility)
 return {mounted:wake,refresh:readLive,destroy(){cancelAnimationFrame(raf);tune?.stop();document.removeEventListener('visibilitychange',visibility);persist()}}
}
