import {app,h,s,clear,patch,panel,readout,line,led,tag,key,plain,seg,toggle,select,input,slider,meter,note,empty,copy,num,unit,text,span,clock,stamp,fin,nextId,saveBar,effect,NA,TIME,timeField} from '/kit.js'
import {speech} from '/system.js'
import {modeKeys} from '/home.js'
import {chart} from '/charts.js'

const VOICES={puriso:'Puriso Medium',dmitri:'Дмитрий Medium'}
const AUDIO={'-1':NA,0:'нет сеанса',1:'остановлено',2:'пауза',3:'играет',6:'загрузка',7:'ошибка'}
const PROMPTS={'persona-core':['Основа','core_jarvis.md'],'persona-primary':['Обычные ответы','primary_core.md'],'persona-advanced':['Глубокий разбор','advanced_core.md']}
const HINTS=['Прямо и спокойно','Сухая ирония','Не более двух фраз','По-дружески','По делу','Самоирония']
const PHRASES=['проверка связи','ты на связи','дай знак','слышно меня'],REPLIES=['Я на связи.','Слышу вас.','На связи.','Я здесь.']
const same=list=>Object.fromEntries(list.map(x=>[x,x]))
const whole=n=>fin(n)?num(n,0):NA
const life=v=>fin(v)&&v>0?span(v):NA
let promptTab='persona-core'

const plural=(n,one,few,many)=>{const d=n%10,t=n%100;return d===1&&t!==11?one:d>1&&d<5&&(t<12||t>14)?few:many}
const VOICE_NAME={piper:'Piper',yandex_fallback:'запасной'}
const form=(...kids)=>h('div',{class:'form-grid'},...kids)
const guardNumber=(v,label)=>{if(!fin(v))throw Error('Заполните число: '+label)}

export async function voice(root,{alive}){
 let [voiceDoc,routeDoc]=await Promise.all([app.read('voice'),app.read('external')])
 const p=copy(voiceDoc.value),e=copy(routeDoc.value)
 const vitals=h('div',{class:'readouts'}),bench=h('div'),readiness=h('div')
 let url='',armed=0,events=null
 const mark=k=>()=>app.mark(k)

 function paintVitals(){
  const x=app.service('piper'),t=app.board.tts||{},up=app.board.online
  patch(vitals,
   readout('Piper',x?(x.health==='ok'?'работает':x.health==='down'?'не отвечает':NA):NA,up?VOICES[t.voice]||t.voice||null:null,x?.health==='ok'?'ok':x?.health==='down'?'bad':''),
   readout('Память',unit(x?.rss_mib,'МиБ'),'процесс синтеза'),
   readout('Скорость синтеза',fin(t.rtf)&&t.rtf>0?num(t.rtf,3):NA,'меньше 1 — быстрее речи'),
   readout('Запасной голос',events?.count?unit(100*events.failures/events.count,'%'):NA,events?.count?events.failures+' из '+events.count+' в журнале':'нет попыток в журнале'))
 }
 function paintReady(){
  const a=app.board.station?.audio,known=a&&app.board.online&&a.state!==-1
  patch(readiness,
   line('Spotify',known?AUDIO[a.state]||NA:NA,known&&a.state===3?'warn':''),
   line('Громкость (нужна 1–55)',known&&fin(a.volume)?String(a.volume):NA,known&&(a.volume<1||a.volume>55)?'warn':''),
   line('HDMI','должен быть отключён'))
 }
 async function paintBench(signal){
  const [m,ev]=await Promise.all([app.api('metrics?range=24h',undefined,signal).catch(x=>{if(x.name==='AbortError')throw x;return null}),app.run('events',{},signal).catch(x=>{if(x.name==='AbortError')throw x;return null})])
  if(!alive())return
  events=ev;paintVitals()
  const reasons=Object.entries(m?.summary?.reasons||{}).filter(([k])=>k!=='ok')
  const sum=m?.summary?.tts||{},recent=(ev?.events||[]).filter(x=>x.tts).slice(-8).reverse()
  patch(bench,
   h('div',{class:'readouts'},
    readout('Синтез обычно',unit(sum.piper_ms?.p50,'мс',0),'в худших 5%: '+unit(sum.piper_ms?.p95,'мс',0)),
    readout('Кодирование обычно',unit(sum.opus_encode_ms?.p50,'мс',0),'в худших 5%: '+unit(sum.opus_encode_ms?.p95,'мс',0)),
    readout('Первый звук обычно',unit(sum.first_audio_ms?.p50,'мс',0),'в худших 5%: '+unit(sum.first_audio_ms?.p95,'мс',0)),
    readout('Фраз за сутки',whole(sum.count),fin(sum.fallback)?'запасным голосом: '+num(sum.fallback,0):null)),
   m?chart({title:'Синтез за 24 часа',unit:'мс',start:m.start,step:m.step_s,series:[{name:'обычно',values:m.tts?.piper_ms?.p50,tone:0},{name:'худшие 5%',values:m.tts?.piper_ms?.p95,tone:1}]}):note('История метрик не получена.'),
   reasons.length?h('div',{},h('h3',{},'Причины запасного голоса'),reasons.map(([k,v])=>line(k,whole(v)))):null,
   h('h3',{},'Последние фразы'),
   recent.length?h('table',{class:'data compact'},h('thead',{},h('tr',{},['Время','Голос','Синтез','Знаков','Частей'].map(x=>h('th',{scope:'col'},x)))),
    h('tbody',{},recent.map(x=>{
     const more=speech(x).filter(Boolean)
     return [h('tr',{},h('td',{},clock(x.at)),h('td',{class:x.tts==='yandex_fallback'?'warn':''},VOICE_NAME[x.tts]||x.tts),h('td',{},unit(x.ms,'мс',0)),h('td',{},whole(x.length)),h('td',{},whole(x.chunks))),
      more.length?h('tr',{class:'sub'},h('td',{colspan:5},more.join(' · '))):null]
    }))):empty('Фраз в журнале нет.'))
 }

 const say=h('textarea',{id:nextId(),rows:'2',maxlength:'82',value:'Проверка связи. Система в норме.'})
 const counter=h('p',{class:'hint'})
 const audio=h('audio',{controls:true,preload:'none'});audio.hidden=true
 const info=h('p',{class:'hint','aria-live':'polite'})
 const count=()=>{const n=Array.from(say.value).length;clear(counter,n+' зн. · в браузер до 82, на Станцию до 40');disarm()}
 say.addEventListener('input',count)
 const phrase=max=>{const t=say.value.trim();if(!t)throw Error('Введите фразу');if(Array.from(t).length>max)throw Error('Сократите фразу до '+max+' знаков');return t}
 async function browser(){
  const t=phrase(82)
  clear(info,'Готовлю WAV в локальном Piper…')
  try{
   const blob=await app.blob('wav',{confirm:'wav',data:{text:t}})
   if(!(blob instanceof Blob))throw Error('Нет аудиоданных')
   if(url)URL.revokeObjectURL(url)
   url=URL.createObjectURL(blob);audio.src=url;audio.hidden=false
   clear(info,Math.round(blob.size/1024)+' КиБ · звучит только в этой вкладке')
  }catch(x){clear(info);throw x}
 }
 const station=plain('На Станции',()=>app.act(speak,station),{act:'speaker'})
 function disarm(){clearTimeout(armed);armed=0;station.classList.remove('armed');station.querySelector('span').textContent='На Станции'}
 async function speak(){
  const t=phrase(40)
  if(!armed){
   station.classList.add('armed');station.querySelector('span').textContent='Ещё раз: проиграть вслух'
   armed=setTimeout(disarm,6000);return
  }
  disarm()
  if(!await app.confirm({title:'Проиграть на Станции?',message:'«'+t+'» прозвучит из динамика. Нужны пауза Spotify, отключённый HDMI и громкость от 1 до 55.',ok:'Проиграть',risk:true,ack:'Да, звук услышат в комнате'}))return
  await app.write('speaker',{data:{text:t}});app.toast('Воспроизведение завершено')
 }

 const model=seg('Модель Piper',VOICES,p.voice,v=>{p.voice=v;app.mark('voice')},{cls:'wrap'})
 root.append(
  panel('Состояние синтеза',{},vitals),
  h('div',{class:'two'},
   h('div',{class:'column'},
    panel('Синтезатор Piper',{aside:tag('4 потока')},model,
     slider('Длительность речи',p.length_scale,.8,1.4,.01,v=>{p.length_scale=v;app.mark('voice')},v=>v.toFixed(2)),
     slider('Живость',p.noise_scale,0,1.2,.01,v=>{p.noise_scale=v;app.mark('voice')},v=>v.toFixed(2)),
     slider('Разброс длительности',p.noise_w,0,1.2,.01,v=>{p.noise_w=v;app.mark('voice')},v=>v.toFixed(2)),
     saveBar('voice',()=>({data:p,doc:voiceDoc}),n=>voiceDoc=n,'Перезапускается только синтезатор.')),
    panel('Проверка голоса',{},
     h('div',{class:'field'},h('label',{for:say.id},'Короткая фраза'),say,counter),
     h('p',{class:'hint'},'Используется уже применённый голос.'),
     h('div',{class:'keys'},key('В браузер',browser,{kind:'primary',act:'wav'})),audio,info,
     h('div',{class:'danger-zone'},h('h3',{},'Вслух на Станции'),readiness,h('div',{class:'keys'},station),h('p',{class:'hint'},'Два подтверждения: второе нажатие и отметка в окне.')))),
   h('div',{class:'column'},
    panel('Маршрут озвучки',{},
     toggle('Локальная озвучка',e.enabled,v=>{e.enabled=v;app.mark('external')},'Ответы Джарвиса озвучивает Piper. При ошибке отвечает Яндекс.'),
     toggle('Ответы Алисы своим голосом',e.replace_yandex_tts,v=>{e.replace_yandex_tts=v;app.mark('external')},'Только готовый текст без управляющих команд. Сигналы и таймеры остаются у Яндекса.'),
     form(
      input('Общий предел, знаков',e.max_chars,v=>{e.max_chars=v;app.mark('external')},{type:'number',min:136,max:480,step:1}),
      input('Запрос к Piper, мс',e.timeout_ms,v=>{e.timeout_ms=v;app.mark('external')},{type:'number',min:1000,max:5500,step:1}),
      input('Общий бюджет, мс',e.buffered_reply_ms,v=>{e.buffered_reply_ms=v;app.mark('external')},{type:'number',min:e.timeout_ms,max:14000,step:1})),
     line('Часть потока','до 136 знаков'),line('Резерв на отказ','6 с'),line('Формат','WAV → Ogg/Opus'),
     saveBar('external',()=>{guardNumber(e.max_chars,'предел знаков');guardNumber(e.timeout_ms,'запрос к Piper');guardNumber(e.buffered_reply_ms,'общий бюджет');return {data:e,doc:routeDoc}},n=>routeDoc=n,'Мост проверяет профиль и перечитывает его.')),
    panel('Замеры синтеза',{},bench))))
 count();paintVitals();paintReady()
 return {
  mounted(){paintBench().catch(()=>{})},
  async refresh(signal){paintVitals();paintReady();await paintBench(signal)},
  destroy(){disarm();if(url)URL.revokeObjectURL(url);audio.removeAttribute('src')}
 }
}

export async function modes(root){
 let doc=await app.read('options')
 const o=copy(doc.value),p=o.preview,n=o.night
 const touch=()=>app.mark('options')
 const head=h('div')
 const words=h('div',{class:'rows'}),macros=h('div',{class:'rows'})
 const addWord=plain('Добавить слово',()=>{o.pronunciation.words.push({from:'',to:''});touch();paintWords();words.lastChild?.querySelector('input').focus()},{icon:'plus'})
 const addMacro=plain('Добавить макрос',()=>{o.macros.items.push({enabled:true,phrase:PHRASES[0],reply:REPLIES[0]});touch();paintMacros()},{icon:'plus'})
 function paintWords(){
  addWord.disabled=o.pronunciation.words.length>=32
  clear(words,o.pronunciation.words.map((w,i)=>h('div',{class:'row-pair'},
   h('input',{'aria-label':'Исходное слово '+(i+1),maxlength:'32',placeholder:'Слово',value:w.from,oninput:ev=>{w.from=ev.target.value;touch()}}),
   h('input',{'aria-label':'Произношение '+(i+1),maxlength:'48',placeholder:'Как читать',value:w.to,oninput:ev=>{w.to=ev.target.value;touch()}}),
   plain('',()=>{o.pronunciation.words.splice(i,1);touch();paintWords();addWord.focus()},{icon:'x',kind:'icon',label:'Удалить слово '+(i+1)}))))
 }
 function paintMacros(){
  addMacro.disabled=o.macros.items.length>=4
  clear(macros,o.macros.items.map((m,i)=>h('div',{class:'row-macro'},
   h('input',{type:'checkbox','aria-label':'Макрос '+(i+1)+' включён',checked:m.enabled,onchange:ev=>{m.enabled=ev.target.checked;touch()}}),
   h('select',{'aria-label':'Фраза '+(i+1),value:m.phrase,onchange:ev=>{m.phrase=ev.target.value;touch()}},PHRASES.map(x=>h('option',{value:x},x))),
   h('select',{'aria-label':'Ответ '+(i+1),value:m.reply,onchange:ev=>{m.reply=ev.target.value;touch()}},REPLIES.map(x=>h('option',{value:x},x))),
   plain('',()=>{o.macros.items.splice(i,1);touch();paintMacros();addMacro.focus()},{icon:'x',kind:'icon',label:'Удалить макрос '+(i+1)}))))
 }
 const flag=(name,title,desc,...kids)=>h('section',{class:'panel flag'},h('div',{class:'panel-b'},toggle(title,o[name].enabled,v=>{o[name].enabled=v;touch()},desc),...kids))
 paintWords();paintMacros();patch(head,modeKeys())
 root.append(
  panel('Пресеты',{aside:plain('Настроить экран',()=>app.go('lab'))},head,note('Гости и ночной стиль сменяют друг друга. Экономия независимо переводит обычные разговоры в Яндекс. Явный запрос «подумай» остаётся в DeepSeek.')),
  h('div',{class:'flags'},
   flag('night','Ночной режим','Только стиль речи по часам Станции. Звук, подсветка и музыка не меняются.',
    form(timeField('Начало',n.start,v=>{n.start=v;touch()}),timeField('Конец',n.end,v=>{n.end=v;touch()}))),
   flag('guest','Гостевой режим','Нейтральная речь без мата и зеркальных ответов.'),
   flag('speech','Стиль ответа','Дополнительная инструкция для языковых моделей.',
    select('Длина ответа',o.speech.style,{brief:'Коротко',detailed:'Подробнее'},v=>{o.speech.style=v;touch()})),
   flag('greeting','Приветствие','Локальный ответ на «поприветствуй гостей».'),
   flag('pronunciation','Произношение','До 32 замен для голосовых ответов. Системный словарь моста сохраняется.',words,addWord),
   flag('macros','Голосовые макросы','Только точные фразы из разрешённого списка, без обращения к моделям. До 4.',macros,addMacro)),
  h('div',{class:'sticky-save'},saveBar('options',()=>{
   if(!TIME.test(n.start)||!TIME.test(n.end))throw Error('Время ночного режима: ЧЧ:ММ, от 00:00 до 23:59.')
   const data=copy(o)
   for(const w of data.pronunciation.words){w.from=w.from.trim();w.to=w.to.trim()}
   return {data,doc}
  },next=>doc=next,'Настройки проверяются целиком. Прошлая версия сохраняется.')))
 return {refresh(){patch(head,modeKeys())}}
}

export async function persona(root,{alive}){
 const [first,policyDoc0,langDoc0]=await Promise.all([app.read(promptTab),app.read('policy'),app.read('language')])
 let doc=first,policyDoc=policyDoc0,langDoc=langDoc0
 const policy=copy(policyDoc.value),lang=copy(langDoc.value)
 const area=h('textarea',{id:nextId(),class:'prompt',spellcheck:'false',autocomplete:'off',maxlength:'65000',value:doc.value})
 const file=h('code'),size=h('span',{class:'count','aria-live':'off'}),memory=h('div')
 const count=()=>{const n=Array.from(area.value).length,t=Math.ceil(n/3.3);area.rows=Math.min(24,Math.max(6,area.value.split('\n').reduce((sum,l)=>sum+Math.max(1,Math.ceil(l.length/90)),1)));clear(size,n.toLocaleString('ru-RU')+' зн. · ≈ '+t.toLocaleString('ru-RU')+' '+plural(t,'токен','токена','токенов'))}
 area.addEventListener('input',()=>{app.mark('prompt');count()})
 const bar=h('div')
 function paintBar(){
  const item=promptTab
  clear(file,PROMPTS[item][1]);count()
  clear(bar,saveBar(item,()=>({data:area.value,doc}),next=>{doc=next;app.mark('prompt',false)},'Оценка токенов по длине русского текста.'))
  bar.querySelector('button').dataset.act='save-prompt'
 }
 async function open(item){
  const next=await app.read(item)
  if(!alive())return
  promptTab=item;doc=next;area.value=doc.value;app.mark('prompt',false);tabs.set(item);paintBar()
 }
 const tabs=seg('Инструкция',Object.fromEntries(Object.entries(PROMPTS).map(([k,v])=>[k,v[0]])),promptTab,v=>{
  app.act(async()=>{
   if(app.dirty('prompt')&&!await app.confirm({title:'Переключить без сохранения?',message:'Правки этой инструкции будут потеряны.',ok:'Не сохранять',risk:true}))return
   await open(v)
  });return false
 },{cls:'wrap'})
 function paintMemory(){
  const m=app.meta(),up=app.board.online&&m.configured!==undefined
  const openings=m.openings??lang.openings,jokes=m.jokes??lang.jokes,address=m.address??lang.address
  patch(memory,
   line('Последняя подсказка тона',up&&HINTS[m.hint]?HINTS[m.hint]:NA),
   meter('Начала ответов',fin(openings)?openings/8*100:null,fin(openings)?openings+' / 8':NA),
   meter('Шутки',fin(jokes)?jokes/5*100:null,fin(jokes)?jokes+' / 5':NA),
   line('Обращение',text(address)),
   line('Осталось ходов',whole(m.remaining)))
 }
 async function forget(){
  if(app.dirty('language'))throw Error('Сначала сохраните или отмените изменения лексики')
  if(!await app.confirm({title:'Очистить повторы?',message:'Забудутся недавние начала фраз и шутки. Диалоги панель не хранит. Прошлая версия сохраняется.',ok:'Очистить',risk:true}))return
  const d=await app.read('language')
  await app.write('forget',{rev:d.rev})
  app.toast('Память повторов очищена');await app.reload()
 }
 async function saveTone(){
  const words=app.dirty('language'),route=app.dirty('policy')
  if(!words&&!route){app.toast('Изменений нет');return}
  if(route)guardNumber(policy.profanity_sticky_turns,'число реплик')
  if(!await app.confirm({title:'Сохранить · Мат и тон?',message:[words?effect('language'):'',route?effect('policy'):''].filter(Boolean).join(' '),ok:'Сохранить'}))return
  if(words){langDoc=await app.write('save',{item:'language',data:{profanity:lang.profanity},rev:langDoc.rev});app.mark('language',false);paintMemory()}
  if(route){policyDoc=await app.write('save',{item:'policy',data:policy,rev:policyDoc.rev});app.mark('policy',false)}
  app.toast('Применено · Мат и тон')
 }
 paintBar();paintMemory()
 root.append(
  panel('Системные инструкции',{aside:h('span',{class:'file'},file,size)},tabs,h('label',{for:area.id,class:'sr-only'},'Текст инструкции'),area,bar),
  h('div',{class:'two'},
   h('div',{class:'column'},
    panel('Мат и тон',{},
     select('Допустимая речь',lang.profanity,{mirror:'Зеркально',off:'Без мата',contextual:'По контексту',free:'Свободно'},v=>{lang.profanity=v;app.mark('language')}),
     h('p',{class:'hint'},'При гостях мат запрещён независимо от выбора.'),
     form(input('Сколько реплик сохранять тон',policy.profanity_sticky_turns,v=>{policy.profanity_sticky_turns=v;app.mark('policy')},{type:'number',min:0,max:100,step:1})),
     toggle('Сразу отправлять в DeepSeek',policy.route_profanity_to_think,v=>{policy.route_profanity_to_think=v;app.mark('policy')},'Для фраз с матом при активном зеркале.'),
     toggle('Повторить в DeepSeek после отказа',policy.profanity_fallback_to_think,v=>{policy.profanity_fallback_to_think=v;app.mark('policy')},'При блокировке GigaChat возможен дополнительный платный запрос.'),
     h('div',{class:'savebar'},h('span',{class:'save-state'},'Перед сохранением создаётся копия прошлой версии.'),key('Сохранить',saveTone,{kind:'primary',act:'save-tone'})))),
   h('div',{class:'column'},
    panel('Память речи',{},memory,h('div',{class:'keys'},key('Очистить повторы',forget,{act:'forget'})),
     note('Контекст диалога мост держит в памяти. Панель его не читает и не показывает: текстов разговоров здесь нет.')))))
 return {refresh(){paintMemory()}}
}

const SERVERS={tts:'озвучка'}
const action=v=>{const m=String(v||'').match(/^restart_(.+)$/);return m?'перезапуск '+(m[1]==='tts'?'озвучки':'«'+m[1]+'»'):text(v)}

export async function routes(root,{alive}){
 let doc=await app.read('rules')
 const rules=copy(doc.value)
 const EDITABLE=[2,5,6,7,8,9],FIRST=[0,1,3,4]
 const phrase=h('input',{id:nextId(),maxlength:'420',required:true,placeholder:'Какая температура на улице?',autocomplete:'off'})
 const result=h('div',{class:'dry-result','aria-live':'polite'}),tools=h('div')
 async function dry(){
  const t=phrase.value.trim()
  if(!t)throw Error('Введите фразу')
  clear(result,note('Проверяю…'))
  try{
   const a=await app.run('dry',{data:{text:t,...(app.dirty('rules')?{draft:rules}:{})}})
   clear(result,
    line('Правило','№ '+a.index+' · '+a.rule),line('Маршрут',a.route),line('Исполнитель',text(a.provider)),line('Вызовов API',String(a.api_calls),a.api_calls?'warn':'ok'),
    app.dirty('rules')?h('p',{class:'hint'},'Проверено по несохранённым правилам из редактора.'):null)
  }catch(x){clear(result,h('p',{class:'error'},x.message));throw x}
 }
 const submit=key('Проверить',null,{type:'submit',kind:'primary'})
 const sandbox=h('form',{class:'sandbox',onsubmit:ev=>{ev.preventDefault();app.act(dry,submit)}},h('label',{for:phrase.id,class:'sr-only'},'Тестовая фраза'),phrase,submit)
 const list=h('ol',{class:'rules',start:'0'},rules.rules.map((x,i)=>{
  const editable=EDITABLE.includes(i)&&!!x.regex
  const marks=()=>[FIRST.includes(i)?tag('первым'):null,x.disabled?tag('выкл.','warn'):x.priority?tag('приоритет'):null,h('span',{class:'dim kind'},x.regex?'regex':'словарь')]
  return h('li',{},h('details',{},
   h('summary',{},h('span',{class:'idx'},String(i).padStart(2,'0')),h('code',{},x.name),marks(),h('span',{class:'route'},x.route)),
   h('p',{class:'rule-marks'},marks()),
   x.regex?h('textarea',{class:'code',spellcheck:'false','aria-label':'Условие правила '+i,readonly:editable?null:true,value:x.regex,'data-rule':i,oninput:ev=>{x.regex=ev.target.value;app.mark('rules')}})
    :h('pre',{},(x.contains_any||[]).join(' · ')),
   h('p',{class:'hint'},editable?'Регулярное выражение Go. Перед записью проверяются обязательные маршруты и валидатор моста.':'Защищённое правило: только просмотр.')))
 }))
 function paintTools(t){
  if(!t){patch(tools,note('Состояние инструментов не получено.'));return}
  if(!t.configured){patch(tools,note(t.error?'Инструменты выключены: '+t.error:'Файла tools.json нет: все инструменты выключены.'));return}
  const on=v=>v?'включено':'выключено',ha=t.home_assistant||{},n=t.notes||{},sv=t.servers||{},mcp=t.mcp||{},pin=t.pin||{}
  const now=Date.now()/1000,locked=fin(pin.locked_until)&&pin.locked_until>now
  const module=(title,enabled,tone,...rows)=>h('section',{class:'tool'},h('h3',{},led(enabled?tone||'ok':''),title,h('span',{class:'dim'},on(enabled))),...rows)
  patch(tools,
   t.error?h('p',{class:'banner warn'},t.error):null,
   h('div',{class:'tool-grid'},
    module('Home Assistant',ha.enabled,ha.ok?'ok':fin(ha.latency_ms)?'bad':'warn',ha.enabled?[line('Доступ',ha.ok?'отвечает':fin(ha.latency_ms)?'не отвечает':NA,ha.ok||!fin(ha.latency_ms)?'':'bad'),line('Устройств',fin(ha.entities)?ha.entities+' из '+(ha.limit??24):NA),line('Задержка',unit(ha.latency_ms,'мс',0))]:note('Команды домом идут без модели, не больше 24 устройств.')),
    module('Заметки',n.enabled,'ok',n.enabled?[line('Заметок',whole(n.notes)),line('Покупок',whole(n.shopping)),line('Напоминаний',whole(n.reminders)),note('Напоминания сами не звучат: они только попадают в брифинг.')]:null),
    module('Веб-страницы',t.web?.enabled),
    module('Перезапуск служб',sv.enabled,'ok',sv.enabled?line('Разрешено',(sv.restart||[]).map(x=>SERVERS[x]||x).join(', ')||NA):null),
    module('Звуки',t.sounds?.enabled),
    module('Брифинг',t.briefing?.enabled),
    module('MCP',mcp.enabled,'ok',(mcp.servers||[]).length?h('ul',{class:'plain'},mcp.servers.map(x=>h('li',{},typeof x==='string'?x:[x.name,x.ok?'отвечает':x.ok===false?(fin(x.latency_ms)?'не отвечает':'ещё не проверялся'):null,fin(x.tools)?x.tools+' инстр.':null].filter(Boolean).join(' · ')))):note('Серверов нет.'))),
   h('section',{class:'pin'+(pin.pending?' pending':'')},
    h('div',{},h('h3',{},'Голосовой код'),h('p',{class:'hint'},pin.mode==='spoken'?'Код называет колонка. Это защита от случайности, а не от людей в комнате.':'Код из трёх цифр виден только здесь и только пока действует.'),
     locked?h('p',{class:'banner warn'},'Блокировка до '+clock(pin.locked_until)):null,
     pin.pending?line('Действие',action(pin.action)):line('Ожидающих действий','нет'),
     pin.pending&&fin(pin.expires_at)?line('Действует до',clock(pin.expires_at)):null),
    pin.pending&&pin.mode==='panel'&&pin.code?h('output',{class:'pin-code','aria-label':'Код '+pin.code.split('').join(' ')},pin.code):null))
 }
 async function loadTools(signal){
  try{const t=await app.api('tools',undefined,signal);if(alive())paintTools(t)}
  catch(x){if(x.name==='AbortError')throw x;if(alive())patch(tools,note(x.message==='Нужен новый роутер'?'Нужен новый роутер: этот не отдаёт состояние инструментов.':'Состояние инструментов не получено: '+x.message))}
 }
 const revision=h('code',{},text(app.board.station?.bridge?.routing_revision))
 root.append(
  h('div',{class:'routes-grid'},
   panel('Проверка без выполнения',{cls:'r-check'},sandbox,
    h('div',{class:'keys wrap'},['Который сейчас час','Дневной плейлист','Подумай, почему','Кто такой диджей'].map(x=>plain(x,()=>{phrase.value=x;app.act(dry)},{kind:'chip'}))),
    result,note('Тест не запускает музыку, не отправляет команды и не обращается к моделям.')),
   panel('Локальные инструменты и MCP',{cls:'r-tools'},tools),
   panel('Правила · '+rules.rules.length,{cls:'r-rules'},
   note('Сначала проверяются правила 0, 1, 3 и 4 с системными инструкциями, затем остальные по порядку. Классификатор выключен.'),
   list,
   saveBar('rules',()=>({data:rules,doc}),n=>doc=n,'Мост перечитает правила после проверки.'),
   h('details',{class:'more'},h('summary',{},'Подробности'),h('p',{class:'hint'},'Версия правил в мосте: ',revision)))))
 patch(tools,note('Читаю состояние…'))
 return {
  mounted(){loadTools().catch(()=>{})},
  async refresh(signal){patch(revision,text(app.board.station?.bridge?.routing_revision));await loadTools(signal)}
 }
}

const PRICES='jc.prices'
const prices=()=>{try{return JSON.parse(localStorage.getItem(PRICES))||{}}catch{return {}}}
let source='all',period='0'

export async function models(root,{alive}){
 let [doc,budget]=await Promise.all([app.read('policy'),app.run('budget')])
 const p=copy(doc.value),price=prices()
 const giga=h('div'),deep=h('div'),retired=h('div'),usage=h('div'),cost=h('div')
 const amount=(x,name)=>{const c=price[name];if(!c||!fin(c.in)||!fin(c.out)||!x)return null;return (x.in*c.in+x.out*c.out)/1e6}
 function estimate(){
  const at=name=>budget.periods?.[name]?.[Number(period)]
  if(source==='gigachat'||source==='polza')return amount(at(source),source)
  if(source==='all'){
   if(at('combined')?.calls)return null
   const a=at('gigachat')?.calls?amount(at('gigachat'),'gigachat'):0,b=at('polza')?.calls?amount(at('polza'),'polza'):0
   return a===null||b===null?null:a+b
  }
  return null
 }
 function paint(){
  const m=app.meta(),st=app.board.station||{},http=budget.status||{},up=app.board.online&&m.configured!==undefined
  patch(giga,
   line('Доступ',up?(m.configured?'настроен':'не настроен'):NA,up&&!m.configured?'warn':''),
   line('Сертификат Минцифры',up?(st.ca?'проверен':'не подтверждён'):NA,up&&!st.ca?'warn':''),
   up&&!(m.ttl>0)?line('Токен','появится при первом запросе'):line('Токен действует ещё',up?span(m.ttl):NA),
   line('До обновления',up?(m.refreshing?'идёт обновление':m.refresh>0?span(m.refresh):'по запросу'):NA),
   line('Последний HTTP',text(http.gigachat||null)))
  patch(deep,
   line('Провайдер','Polza.ai'),line('Маршрут','jarvis_think'),
   line('Рассуждение',up?m.effort||'по умолчанию':NA),
   line('Бюджет',up&&fin(m.budget_ms)?num(m.budget_ms/1000)+' с':NA),
   line('Последний HTTP',text(http.polza||null)))
  patch(retired,m.safe_models
   ?h('div',{class:'retired'},led('ok'),h('span',{},'Отключены: '),h('del',{},'claude-haiku-4-5'),h('del',{},'gpt-5.4'))
   :h('div',{class:'retired'},led('warn'),h('span',{},'Роутер не подтвердил отключение claude-haiku-4-5 и gpt-5.4.')))
  const x=budget.periods?.[source]?.[Number(period)]
  patch(usage,x?h('div',{},
   h('div',{class:'readouts'},
    readout('Вызовы API',whole(x.calls),fin(x.responses)?'ответов: '+num(x.responses,0):null),
    readout('Токены на входе',whole(x.in)),
    readout('Токены на выходе',whole(x.out)),
    readout('Среднее время ответа',x.responses?unit(x.ms/x.responses/1000,'с'):NA),
    readout('Оценка стоимости',estimate()===null?NA:num(estimate(),2)+' ₽','по вашим ценам за токены')),
   line('Отклонено модерацией',whole(x.moderated),x.moderated?'warn':''),
   line('Переходов по лексике',whole(x.fallback)),
   line('Начало журнала',stamp(budget.first))):empty('Метрики роутера не получены.'))
 }
 function priceFields(){
  return Object.entries({gigachat:'GigaChat',polza:'DeepSeek'}).flatMap(([k,name])=>['in','out'].map(side=>
   input(name+', ₽ за 1 млн токенов на '+(side==='in'?'входе':'выходе'),fin(price[k]?.[side])?price[k][side]:'',v=>{
    price[k]={...price[k],[side]:v>=0?v:undefined}
    try{localStorage.setItem(PRICES,JSON.stringify(price))}catch{}
    paint()
   },{type:'number',min:0,step:'any'})))
 }
 paint()
 root.append(
  h('div',{class:'two'},
   panel('GigaChat-2-Pro',{aside:tag('основная')},giga),
   panel('DeepSeek V4.1 Flash',{aside:tag('«подумай»')},deep)),
  retired,
  panel('Расход',{aside:h('div',{class:'keys wrap'},
     seg('Источник',{all:'Вместе',gigachat:'GigaChat',polza:'DeepSeek',combined:'С переходом'},source,v=>{source=v;paint()},{cls:'wrap'}),
     seg('Период',{0:'Сегодня',1:'Неделя',2:'Месяц'},period,v=>{period=v;paint()}))},
   usage,
   h('details',{class:'prices'},h('summary',{},'Цены для оценки'),form(priceFields()),h('p',{class:'hint'},'Цены хранятся только в этом браузере. Без них стоимость не считается.')),
   note('Метрики роутера по московскому времени. Суммы при переходе между моделями выделены отдельно. После ротации журнала данные могут быть неполными.')),
  panel('Параметры запросов',{},
   p.primary_model?line('Основная модель',p.primary_model):null,p.think_model?line('Модель «подумай»',p.think_model):null,
   form(
    input('Таймаут GigaChat, с',p.primary_timeout_s,v=>{p.primary_timeout_s=v;app.mark('policy')},{type:'number',min:2,max:30,step:1}),
    input('Общий бюджет, мс',p.voice_budget_ms,v=>{p.voice_budget_ms=v;app.mark('policy')},{type:'number',min:5000,max:45000,step:1}),
    select('Глубина рассуждения',p.think_reasoning_effort,{'':'По умолчанию',none:'Отключено',low:'Низкая',medium:'Средняя',high:'Высокая'},v=>{p.think_reasoning_effort=v;app.mark('policy')})),
   saveBar('policy',()=>{guardNumber(p.primary_timeout_s,'таймаут');guardNumber(p.voice_budget_ms,'бюджет');return {data:p,doc}},n=>doc=n)))
 return {async refresh(signal){const b=await app.run('budget',{},signal);if(!alive())return;budget=b;paint()}}
}
