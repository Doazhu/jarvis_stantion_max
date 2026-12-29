import {app,h,clear,patch,panel,readout,line,led,tag,key,plain,seg,note,meter,num,unit,text,span,clock,fin,NA,MODES} from '/kit.js'
import {studio} from '/studio.js'
import {chart,bars} from '/charts.js'

const AUDIO={'-1':NA,0:'нет сеанса',1:'остановлено',2:'пауза',3:'играет',6:'загрузка',7:'ошибка'}
const COMMANDS={prev:'Предыдущий трек',pause:'Пауза',next:'Следующий трек',day:'Daylist',dj:'DJ',liked:'Любимые',blend:'Синтез'}
const HEALTH={ok:['ok','работает'],down:['bad','не отвечает'],unknown:['','неизвестно']}
let range='1h'

export const transport=k=>async()=>{
 const list=!['prev','next','pause'].includes(k)
 if(!await app.confirm({title:COMMANDS[k]+' · Spotify TV',message:'Команда будет отправлена в локальную сессию Spotify на Станции. '+(list?'Подборка заменит очередь и может включить звук.':'Состояние воспроизведения изменится.'),ok:'Отправить'}))return
 await app.write('transport',{item:k});app.toast(k==='pause'?'Пауза подтверждена':'Команда отправлена в Spotify')
}

export async function setMode(k){
 if(app.dirty()&&!await app.confirm({title:'Оставить изменения?',message:'Несохранённые поля на этом экране будут потеряны.',ok:'Не сохранять',risk:true}))return
 const eco=k==='eco',doc=await app.read(eco?'rules':'options'),enable=!eco||!doc.value.eco
 const message={normal:'Выключатся гостевой и ночной режимы. Экономия управляется отдельно.',night:'До начала ночного интервала стиль будет обычным. Гостевой режим выключится. Громкость останется прежней.',guest:'Лексика станет нейтральной. Ночной режим выключится.',eco:enable?'Обычные диалоги перейдут в Яндекс. «Подумай» и Spotify останутся в своих маршрутах. Мост перечитает правила.':'Обычные диалоги снова пойдут в GigaChat. Возможен расход квоты. Мост перечитает правила.'}[k]
 if(!await app.confirm({title:(enable?'Включить':'Отключить')+' режим «'+MODES[k]+'»?',message,ok:'Применить'}))return
 const done=await app.write('mode',{item:k,data:enable,rev:doc.rev})
 await app.reload()
 if(!done?.notice)app.toast('Режим подтверждён')
}

export function modeKeys(){
 const active=app.activeMode()
 return h('div',{class:'mode-keys',role:'group','aria-label':'Быстрый режим'},Object.entries(MODES).map(([k,name])=>key(name,()=>setMode(k),{pressed:active===k,act:'mode-'+k,disabled:!app.board.station?.meta?.configured})))
}

function serviceRow(name,tone,state,detail){
 return h('li',{class:'svc'},led(tone),h('span',{class:'svc-name'},name),h('span',{class:'svc-state'+(state===NA?' na':'')},state),h('span',{class:'svc-detail'},detail||''))
}
function proc(name,id){
 const x=app.service(id)
 if(!x)return serviceRow(name,'',NA)
 const [tone,label]=HEALTH[x.health]||HEALTH.unknown
 const up=app.board.online
 return serviceRow(name,up?tone:'',up?label:NA,up?[x.pid?'PID '+x.pid:null,fin(x.uptime_s)?span(x.uptime_s):null,fin(x.rss_mib)?num(x.rss_mib)+' МиБ':null].filter(Boolean).join(' · '):'')
}
function external(){
 const b=app.board.station?.bridge,x=app.service('piper-http')||app.service('tts-tunnel')||app.service('piper')
 if(!b||!app.board.online||typeof b.external_tts_enabled!=='boolean')return serviceRow('Внешний TTS','',NA)
 const on=b.external_tts_enabled,down=x&&x.health==='down'
 return serviceRow('Внешний TTS',on?(down?'bad':'ok'):'',on?(down?'не отвечает':'включён'):'выключен',on&&b.replace_yandex_tts?'озвучивает и ответы Алисы':on?'только ответы Джарвиса':'отвечает Алиса')
}
function spotify(){
 const a=app.board.station?.audio
 if(!a||!app.board.online||a.state===-1)return serviceRow('Spotify','',NA)
 return serviceRow('Spotify',a.state===7?'bad':a.state===3?'ok':'',AUDIO[a.state]||NA,fin(a.volume)?'громкость '+a.volume+(a.mute?', звук выключен':''):'')
}

function services(){
 return h('ul',{class:'svc-list'},proc('Мост','bridge'),proc('Роутер','router'),proc('Ключевое слово','wake'),external(),spotify())
}
function station(){
 const n=app.nodes().find(x=>x.probe!=='http'),m=n&&n.status!=='offline'?n.metrics||{}:{}
 const used=fin(m.ram_total_mib)&&fin(m.ram_avail_mib)?m.ram_total_mib-m.ram_avail_mib:null
 return h('div',{class:'readouts'},
  readout('CPU',unit(m.cpu_pct,'%')),
  readout('RAM свободно',unit(m.ram_avail_mib,'МиБ',0),fin(used)?'занято '+num(used,0)+' из '+num(m.ram_total_mib,0):null),
  readout('Swap свободно',unit(m.swap_free_mib,'МиБ',0),fin(m.swap_total_mib)?'из '+num(m.swap_total_mib,0):null),
  readout('Температура',unit(m.temp_c,'°C'),m.temp_source==='battery'?'датчик батареи':m.temp_source==='soc'?'датчик SoC':null),
  readout('Диск свободно',unit(fin(m.disk_free_mib)?m.disk_free_mib/1024:null,'ГиБ'),fin(m.disk_total_mib)?'из '+num(m.disk_total_mib/1024):null),
  readout('Аптайм',span(m.uptime_s),n?'опрос '+clock(n.seen_at||app.board.ts):null))
}
function spotifyPanel(){
 const ready=app.service('router')?.health==='ok'&&app.board.online
 return h('div',{},
  h('div',{class:'transport'},['prev','pause','next'].map(k=>key('',transport(k),{icon:k,kind:'icon',label:COMMANDS[k],title:COMMANDS[k],act:'transport-'+k,disabled:!ready}))),
  h('div',{class:'playlists'},['day','dj','liked','blend'].map(k=>key(COMMANDS[k],transport(k),{act:'transport-'+k,disabled:!ready}))),
  ready?null:note('Команды недоступны: роутер не отвечает.'))
}
function summary(){
 const s=app.board.station||{},t=app.board.tts||{},b=s.bridge,up=app.board.online
 return h('div',{},
  line('Голос Piper',up?text(t.voice):NA),
  line('Информационные ответы Яндекса',up&&b?(b.replace_yandex_tts?'озвучивает Piper':'голос Алисы'):NA),
  line('Правил маршрутизации',up&&fin(b?.routing_rules)?num(b.routing_rules,0):NA),
  line('Микрофон',up?(s.mic?'в норме':'нет подтверждения'):NA,up&&!s.mic?'warn':''),
  line('Записей ключевого слова',up&&fin(s.takes)?num(s.takes,0):NA),
  plain('Открыть журнал',()=>app.go('log'),{kind:'wide'}))
}

function graphs(m){
 if(!m)return note('История метрик не получена.')
 const {start,step_s:step}=m,sm=m.summary?.tts||{},station=m.nodes?.station||{}
 const ids=Object.keys(m.nodes||{})
 return h('div',{class:'charts'},
  chart({title:'Синтез Piper',unit:'мс',start,step,series:[{name:'обычно',values:m.tts?.piper_ms?.p50,tone:0},{name:'худшие 5%',values:m.tts?.piper_ms?.p95,tone:1}]}),
  chart({title:'Память процессов',unit:'МиБ',digits:1,start,step,series:[['piper','Piper'],['bridge','мост'],['router','роутер'],['panel','панель']].map(([id,name],i)=>({name,values:m.services?.[id]?.rss_mib,tone:i}))}),
  chart({title:'CPU узлов',unit:'%',digits:1,start,step,series:(ids.length?ids:['station']).slice(0,4).map((id,i)=>({name:id==='station'?'Станция':id,values:m.nodes?.[id]?.cpu_pct,tone:i}))}),
  chart({title:'RAM свободно на Станции',unit:'МиБ',start,step,series:[{name:'доступно',values:station.ram_avail_mib,tone:0},{name:'занято',values:station.ram_used_mib,tone:1}]}),
  chart({title:'Доля запасного голоса',unit:'%',digits:1,max:100,start,step,series:[{name:'запасной',values:m.tts?.fallback_pct,tone:0}]}),
  bars({title:'Фразы озвучки',values:m.tts?.count,start,step}),
  h('div',{class:'readouts metrics-sum'},
   readout('Синтез обычно',unit(sm.piper_ms?.p50,'мс',0),'в худших 5%: '+unit(sm.piper_ms?.p95,'мс',0)),
   readout('Первый звук обычно',unit(sm.first_audio_ms?.p50,'мс',0),'в худших 5%: '+unit(sm.first_audio_ms?.p95,'мс',0)),
   readout('Кодирование обычно',unit(sm.opus_encode_ms?.p50,'мс',0),'в худших 5%: '+unit(sm.opus_encode_ms?.p95,'мс',0)),
   readout('Запасной голос',unit(sm.fallback_pct,'%'),fin(sm.fallback)&&fin(sm.count)?num(sm.fallback,0)+' из '+num(sm.count,0):null)))
}

export async function home(root,{alive}){
 const el=h('div',{class:'studio'});let tw
 try{tw=await studio(el,{alive,compact:true})}catch(e){clear(el,note('Предпросмотр недоступен. '+e.message))}
 const svc=h('div'),st=h('div'),sp=h('div'),sum=h('div'),modes=h('div'),hist=h('div',{class:'history'},note('Читаю историю…'))
 let fetched=0,loading=false
 async function metrics(signal){
  if(loading)return
  loading=true
  const wanted=range
  try{
   const m=await app.api('metrics?range='+wanted,undefined,signal)
   if(alive()&&wanted===range){clear(hist,graphs(m));fetched=Date.now()}
  }catch(e){if(alive()&&e.name!=='AbortError')clear(hist,note('История метрик не получена: '+e.message))}
  finally{loading=false}
 }
 const paint=()=>{patch(svc,services());patch(st,station());patch(sum,summary())}
 const paintStatic=()=>{patch(sp,spotifyPanel());patch(modes,modeKeys())}
 paint();paintStatic()
 const ranges=seg('Период графиков',{'1h':'1 час','24h':'24 часа'},range,v=>{range=v;clear(hist,note('Читаю историю…'));loading=false;metrics()})
 root.append(
  h('div',{class:'home-top'},
   panel('Двойник Станции',{cls:'hero',aside:plain('Настроить экран',()=>app.go('lab'))},el),
   h('div',{class:'column'},
    panel('Службы',{aside:plain('Процессы',()=>app.go('servers'))},svc),
    panel('Режим',{},modes),
    panel('Spotify TV',{},sp))),
  panel('Станция сейчас',{},st),
  h('div',{class:'home-low'},
   panel('История',{aside:ranges,cls:'history-panel'},hist),
   panel('Сводка',{},sum)))
 return {
  mounted(){tw?.mounted();metrics()},
  async refresh(signal){
   paint();paintStatic();await tw?.refresh(signal)
   if(Date.now()-fetched>30000)await metrics(signal)
  },
  destroy(){tw?.destroy()}
 }
}
