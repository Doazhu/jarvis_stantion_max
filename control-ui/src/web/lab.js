import {app,h,clear,panel,line,note,empty,key,plain,seg,toggle,select,input,slider,color,copy,stamp,icon,fin,NA,STATES,SCENES,PATTERNS,TIME,timeField} from '/kit.js'
import {twin} from '/twin.js'
import {bitmapEditor,checkBitmap} from '/editor.js'
import {compare,WHY} from '/system.js'

const DRAFT='jc.lab.draft'
const TABS={scenes:'Сцены',editor:'Редактор',ring:'Кольцо',night:'Яркость и ночь'}
const FIELDS={model:'Модель',tts:'Голос',spotify:'Spotify'}
const OUTPUT={preview:'Предпросмотр',sdk_native:'Штатный экран Алисы',hardware_disabled:'Вывод выключен'}
const sceneChoices=Object.fromEntries(Object.entries(SCENES).filter(([k])=>k!=='off'))
let tab='scenes',sceneFocus='clock',ringState='idle'

const stable=v=>Array.isArray(v)?'['+v.map(stable).join()+']':v&&typeof v==='object'?'{'+Object.keys(v).sort().map(k=>JSON.stringify(k)+':'+stable(v[k])).join()+'}':JSON.stringify(v)
const stored=()=>{try{const x=JSON.parse(localStorage.getItem(DRAFT));return x?.config?.display&&x.config.ring?x:null}catch{return null}}

export async function lab(root,{alive}){
 let base=await app.api('display/config'),snapshots=[],editor=null,debounce=0,draftRev=base.rev,broken=''
 let cfg=copy(base.config)
 const saved=stored()
 if(saved&&stable(saved.config)!==stable(base.config)){cfg=saved.config;draftRev=saved.rev}
 const dirty=()=>stable(cfg)!==stable(base.config)
 const previewDraft=()=>{
  const d=copy(cfg)
  const focus=tab==='editor'?'custom_bitmap':tab==='scenes'?forced:''
  if(focus&&(focus!=='custom_bitmap'||d.display.custom_bitmap.frames.length)){d.display.auto_scene=false;d.display.scene=focus}
  return d
 }
 let forced=''
 const tw=twin({view:'front',draft:previewDraft,onState:v=>{forced='';if(tab==='ring'&&v!=='live'){ringState=v;render()}describe(v)}})
 const body=h('div',{class:'tab-body'}),notice=h('div',{class:'lab-notice','aria-live':'polite'}),state=h('div',{class:'save-state'}),history=h('div'),shown=h('p',{class:'hint preview-note'})
 const tabs=seg('Разделы экрана',TABS,tab,v=>open(v),{cls:'tabs'})
 function open(v){
  app.hush();tab=v;tabs.set(v);render();tw.setView(v==='ring'?'ring':'front');preview(0)
 }
 const scheduleError=()=>{
  const x=cfg.display.schedule
  if(!TIME.test(x.start)||!TIME.test(x.end))return 'Время начала и конца: ЧЧ:ММ, от 00:00 до 23:59.'
  return x.start===x.end?'Начало и конец расписания совпадают.':''
 }

 function persist(){
  try{if(dirty())localStorage.setItem(DRAFT,JSON.stringify({rev:draftRev,config:cfg}));else localStorage.removeItem(DRAFT);broken=''}
  catch{broken='Браузер не даёт сохранить черновик: не перезагружайте страницу.'}
 }
 function status(){
  const d=dirty()
  clear(state,h('span',{},d?'Черновик: только в этом браузере':base.configured?'Сохранено на Станции':'Настройка по умолчанию'),
   h('span',{},base.hardware_active?'Экран Станции: выводит панель':'Экран Станции: штатная прошивка'))
  state.classList.toggle('dirty',d)
  saveKey.disabled=!d;revertKey.disabled=!d
  const stale=d&&draftRev!==base.rev
  clear(notice,
   broken?h('p',{class:'banner warn'},broken):null,
   stale?h('div',{class:'banner warn'},h('span',{},'Настройка изменилась после того, как начат этот черновик. Сравните перед сохранением.'),
    plain('Сравнить',()=>app.confirm({title:'Сохранённое и черновик',message:'Слева сохранённая настройка, справа черновик.',ok:'Понятно',detail:compare(base.config,cfg)})),
    plain('Оставить черновик',()=>{draftRev=base.rev;persist();status()})):null,
   base.notice?h('p',{class:'banner warn'},base.notice):null)
 }
 function preview(delay=220){
  clearTimeout(debounce)
  debounce=setTimeout(()=>{
   if(!alive())return
   const wanted=tab==='ring'?ringState:tab==='night'?'night':tw.state==='live'?'idle':tw.state
   describe(wanted)
   if(tw.state!==wanted)tw.setState(wanted);else tw.load()
  },delay)
 }
 function describe(wanted){
  clear(shown,(tab==='editor'||tab==='scenes'&&forced==='custom_bitmap')&&!cfg.display.custom_bitmap.frames.length?'Своих кадров пока нет. Нарисуйте первый в редакторе — он появится здесь.':tab==='editor'?'На модели: свой кадр из черновика.':tab==='scenes'&&forced?'На модели: сцена «'+SCENES[forced]+'» из черновика.':wanted==='live'?'На модели: расчёт по записанной настройке.':'На модели: состояние «'+STATES[wanted]+'» из черновика.')
 }
 function changed(redraw){persist();status();if(redraw)render();preview()}

 const d=()=>cfg.display,r=()=>cfg.ring

 function sceneSettings(){
  const k=sceneFocus,c=d()[k]
  if(k==='clock')return h('div',{class:'form-grid'},
   select('Шрифт',c.font,{'3x5':'3×5','4x6':'4×6'},v=>{c.font=v;changed()}),
   toggle('Мигающее двоеточие',c.blink,v=>{c.blink=v;changed()}),
   toggle('Показывать дату',c.show_date,v=>{c.show_date=v;changed()}))
  if(k==='weather')return h('div',{},h('div',{class:'form-grid'},note('Экран монохромный: настраивается только яркость.')),
   line('Источник погоды',base.capabilities?.sources?.weather?'подключён':NA))
  if(k==='jarvis_state')return note('Сцена рисует текущее состояние Джарвиса. Отдельных параметров нет, цвета состояний настраиваются на вкладке «Кольцо».')
  if(k==='audio_level')return h('div',{},h('div',{class:'form-grid'},
   select('Вид',c.style,{bars:'Столбики',wave:'Волна'},v=>{c.style=v;changed()}),
   slider('Число столбиков',c.bars,8,12,1,v=>{c.bars=v;changed()})),
   base.capabilities?.sources?.audio_level?null:note('Настоящего сигнала уровня нет: на модели идёт тестовый.'))
  if(k==='ticker')return h('div',{},
   h('fieldset',{class:'checks'},h('legend',{},'Поля строки'),Object.entries(FIELDS).map(([f,name])=>{
    const box=h('input',{type:'checkbox',checked:c.fields.includes(f)})
    box.addEventListener('change',()=>{c.fields=Object.keys(FIELDS).filter(x=>x===f?box.checked:c.fields.includes(x));changed()})
    return h('label',{},box,name)
   })),
   h('div',{class:'form-grid'},
    input('Свой текст',c.text,v=>{c.text=v;changed()},{maxlength:80,hint:'До 80 знаков: буквы, цифры, пробел и . , : ! ? + - % ° ·'}),
    slider('Скорость',c.speed_px_s,2,20,1,v=>{c.speed_px_s=v;changed()},v=>v+' пикс/с')))
  return h('div',{},note('Кадры рисуются в редакторе. Сейчас кадров: '+d().custom_bitmap.frames.length+' из 4.'),plain('Открыть редактор',()=>open('editor'),{icon:'pencil'}))
 }

 function scenes(){
  return h('div',{},
   h('div',{class:'form-grid'},
    select('Что показывать',d().output_mode,OUTPUT,v=>{d().output_mode=v;changed()}),
    toggle('Экран включён',d().enabled,v=>{d().enabled=v;changed()}),
    toggle('Сцена по состоянию',d().auto_scene,v=>{d().auto_scene=v;changed(true)},'Для каждого состояния Джарвиса своя сцена.')),
   d().auto_scene?h('div',{class:'state-map'},Object.entries(STATES).map(([k,name])=>select(name,d().states[k],sceneChoices,v=>{d().states[k]=v;changed()})))
    :h('div',{class:'form-grid'},select('Постоянная сцена',d().scene,sceneChoices,v=>{d().scene=v;sceneFocus=forced=v;changed(true)})),
   h('h3',{},'Параметры сцены'),
   seg('Сцена для настройки',sceneChoices,sceneFocus,v=>{sceneFocus=forced=v;render();preview(0)},{cls:'wrap'}),
   h('div',{oninput:()=>forced=sceneFocus,onchange:()=>forced=sceneFocus},sceneSettings()))
 }
 function ring(){
  const c=r(),x=c.states[ringState]
  return h('div',{},
   h('div',{class:'form-grid'},
    toggle('Кольцо включено',c.enabled,v=>{c.enabled=v;changed()}),
    toggle('Гасить ночью',c.off_at_night,v=>{c.off_at_night=v;changed()}),
    slider('Кольцо днём',c.brightness.day_pct,0,100,1,v=>{c.brightness.day_pct=v;changed()},v=>v+'%'),
    slider('Потолок кольца ночью',c.brightness.night_max_pct,0,35,1,v=>{c.brightness.night_max_pct=v;changed()},v=>v+'%')),
   h('h3',{},'По состояниям'),
   h('div',{class:'ring-states',role:'group','aria-label':'Состояние кольца'},Object.entries(STATES).map(([k,name])=>{
    const dot=h('i',{class:'dot','aria-hidden':'true',style:{'--dot':c.states[k].color}})
    return h('button',{type:'button',class:'ring-state','aria-pressed':String(k===ringState),'data-state':k,onclick:()=>{ringState=k;render();preview(0);body.querySelector(`[data-state="${k}"]`).focus()}},dot,h('b',{},name),h('small',{},PATTERNS[c.states[k].pattern]||c.states[k].pattern))
   })),
   h('div',{class:'form-grid'},
    select('Рисунок · '+STATES[ringState],x.pattern,PATTERNS,v=>{x.pattern=v;changed(true)}),
    color('Цвет',x.color,v=>{x.color=v;body.querySelector(`[data-state="${ringState}"] .dot`).style.setProperty('--dot',v);changed()}),
    slider('Скорость',x.speed,1,10,1,v=>{x.speed=v;changed()}),
    slider('Яркость состояния',x.brightness_pct,0,100,1,v=>{x.brightness_pct=v;changed()},v=>v+'%')))
 }
 function night(){
  const b=d().brightness,s=d().schedule
  const problem=h('p',{class:'error',role:'alert'},scheduleError())
  const check=()=>clear(problem,scheduleError())
  return h('div',{},
   h('div',{class:'form-grid'},
    slider('Яркость днём',b.day_pct,0,100,1,v=>{b.day_pct=v;changed()},v=>v+'%'),
    slider('Потолок яркости ночью',b.night_max_pct,0,35,1,v=>{b.night_max_pct=v;changed()},v=>v+'%')),
   h('h3',{},'Ночное расписание экрана'),
   h('div',{class:'form-grid'},
    toggle('По расписанию',s.enabled,v=>{s.enabled=v;changed()}),
    toggle('Гасить экран ночью',s.off_at_night,v=>{s.off_at_night=v;changed()}),
    timeField('Начало',s.start,v=>{s.start=v;changed();check()}),
    timeField('Конец',s.end,v=>{s.end=v;changed();check()})),
   problem,
   note('Начало и конец должны различаться. Ночью яркость не поднимается выше потолка.'))
 }
 function render(){
  editor?.destroy();editor=null
  if(tab==='editor'){editor=bitmapEditor(d().custom_bitmap,next=>{d().custom_bitmap=next;changed()});clear(body,editor.el)}
  else clear(body,tab==='scenes'?scenes():tab==='ring'?ring():night())
 }

 async function refreshBase(){
  base=await app.api('display/config')
 }
 async function save(){
  const wrong=scheduleError()
  if(wrong){
   if(tab!=='night')open('night')
   body.querySelector('input[data-time]')?.focus()
   throw Error(wrong+' Черновик сохранён в браузере.')
  }
  try{
   if(d().custom_bitmap.frames.length)checkBitmap(d().custom_bitmap)
   if(!await app.confirm({title:'Сохранить настройку?',message:'Изменятся сцены и кольцо в предпросмотре. На экран Станции панель не выводит. Прошлая версия сохранится, к ней можно вернуться.',ok:'Сохранить'}))return
   await app.api('display/config',{rev:draftRev,config:cfg})
  }catch(e){
   if(e.status===409){await refreshBase();status();throw Error('Настройка уже изменилась на Станции. Черновик сохранён — сравните и сохраните снова.')}
   throw Error(e.message+'. Черновик сохранён в браузере.')
  }
  await refreshBase();cfg=copy(base.config);draftRev=base.rev;persist();status();render();await loadSnapshots();tw.load();app.toast('Настройка сохранена')
 }
 async function revert(){
  if(!await app.confirm({title:'Отбросить черновик?',message:'Все несохранённые изменения экрана и кольца пропадут.',ok:'Отбросить',risk:true}))return
  await refreshBase();cfg=copy(base.config);draftRev=base.rev;persist();status();render();preview(0)
 }
 async function reset(){
  if(!await app.confirm({title:'Сбросить настройки экрана и кольца?',message:'Вернутся значения по умолчанию. Прошлая версия сохранится, к ней можно вернуться.',ok:'Сбросить',risk:true}))return
  await app.api('display/config',{rev:base.rev,reset:true})
  await refreshBase();cfg=copy(base.config);draftRev=base.rev;persist();status();render();await loadSnapshots();preview(0);app.toast('Настройки сброшены')
 }
 async function restore(entry){
  const x=await app.run('diff',{item:'display',data:entry.id})
  if(!await app.confirm({title:'Вернуть версию от '+stamp(entry.at)+'?',message:'Слева сейчас, справа после возврата. Несохранённый черновик будет отброшен.',ok:'Вернуть',risk:true,detail:compare(x.before,x.after)}))return
  await app.write('restore',{item:'display',data:entry.id,rev:x.rev})
  await refreshBase();cfg=copy(base.config);draftRev=base.rev;persist();status();render();await loadSnapshots();preview(0);app.toast('Версия возвращена')
 }
 async function loadSnapshots(){
  try{
   snapshots=(await app.run('catalog')||[]).filter(x=>x.item==='display')
   if(!alive())return
   clear(history,snapshots.length?h('ul',{class:'snap-list'},snapshots.slice(0,7).map(x=>h('li',{},h('span',{},stamp(x.at)),h('span',{class:'dim'},WHY[x.why]||x.why),h('code',{},String(x.hash).slice(0,8)),key('Сравнить и вернуть',()=>restore(x),{act:'restore-display'})))):empty('Сохранённых версий пока нет.'))
  }catch(e){if(alive())clear(history,note('Список версий не получен: '+e.message))}
 }

 const saveKey=key('Сохранить настройку',save,{kind:'primary',act:'save-display'})
 const revertKey=key('Отбросить черновик',revert,{act:'revert-display'})
 const hw=base.hardware||{}
 const known=v=>v===true?'да':v===false?'нет':v||NA

 root.append(
  h('div',{class:'lab'},
   h('div',{class:'lab-twin'},panel('Двойник',{},tw.el,shown)),
   h('div',{class:'lab-work'},
    notice,tabs,
    h('section',{class:'panel'},h('div',{class:'panel-b'},body),h('div',{class:'savebar'},state,revertKey,saveKey)))),
  h('div',{class:'lab-low'},
   panel('Экран и кольцо Станции',{},
    note(base.hardware_active?'Панель выводит на устройство.':'Экраном и кольцом управляет прошивка Станции. Всё, что вы видите здесь, — симуляция.'),
    h('details',{class:'more'},h('summary',{},'Подробности'),
     line('Экран',known(hw.screen)),line('Кольцо',known(hw.ring)),line('Устройства найдены',known(hw.present)),line('Владелец',known(hw.owner)),line('Занято только прошивкой',known(hw.exclusive)),line('Панель пишет в устройство',known(hw.writer)))),
   panel('Прошлые версии',{aside:plain('Сбросить настройки',()=>app.act(reset),{kind:'quiet',disabled:!base.configured})},history)))
 render();status()
 return {
  mounted(){if(tab==='ring')tw.setView('ring');if(dirty()||tab!=='scenes')preview(0);else{tw.load();describe('live')}loadSnapshots()},
  refresh(){tw.refresh()},
  destroy(){clearTimeout(debounce);editor?.destroy();tw.destroy()}
 }
}
