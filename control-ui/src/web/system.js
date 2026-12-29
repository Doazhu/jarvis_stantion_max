import {app,h,patch,panel,note,empty,key,seg,led,num,stamp,clock,fin,NA,NAMES,effect,STATES} from '/kit.js'

export const WHY={edit:'Перед записью',reset:'Очистка',restore:'До отката',manual:'Вручную',mode:'Режим',restart:'Перезапуск',install:'Установка',reload:'Перечитывание'}
const PROVIDER={polza:'DeepSeek',gigachat:'GigaChat',none:'Локально',tts:'Озвучка'}
const FILTERS={
 all:['Все',()=>true],
 api:['Модели',x=>x.calls>0],
 tts:['Голос',x=>!!x.tts],
 local:['Локально',x=>String(x.route).startsWith('local')],
 bad:['Отказы',x=>x.http>=400||x.moderated||x.tts==='yandex_fallback']
}
let filter='all'

const WORDS={night:'Ночной режим',guest:'Гостевой режим',speech:'Стиль ответа',greeting:'Приветствие',pronunciation:'Произношение',macros:'Голосовые макросы',preview:'Образец вида',display:'Экран',ring:'Кольцо',brightness:'яркость',schedule:'расписание',states:'состояния',clock:'часы',weather:'погода',audio_level:'уровень звука',ticker:'бегущая строка',custom_bitmap:'свой кадр',
 start:'начало',end:'конец',style:'вид',day_pct:'днём, %',night_max_pct:'ночной потолок, %',auto_scene:'сцена по состоянию',scene:'постоянная сцена',output_mode:'что показывать',off_at_night:'гасить ночью',profanity:'мат',profanity_sticky_turns:'сколько реплик держать тон',route_profanity_to_think:'сразу в DeepSeek',profanity_fallback_to_think:'повтор в DeepSeek',primary_timeout_s:'таймаут GigaChat, с',voice_budget_ms:'общий бюджет, мс',think_reasoning_effort:'глубина рассуждения',max_chars:'предел знаков',timeout_ms:'запрос к Piper, мс',buffered_reply_ms:'общий бюджет, мс',replace_yandex_tts:'ответы Алисы своим голосом',length_scale:'длительность речи',noise_scale:'живость',noise_w:'разброс длительности',model:'модель',items:'список',words:'список',brightness_pct:'яркость, %',brightness_preview_pct:'ночная яркость, %',volume_preview_pct:'ночная громкость, %',color:'цвет',ring_color:'цвет кольца',clock_color:'цвет часов',pattern:'рисунок',speed:'скорость',frames:'кадры',palette:'палитра',text:'текст',fields:'поля',bars:'столбики',blink:'мигание',show_date:'дата',font:'шрифт',fps:'кадров в секунду',speed_px_s:'скорость строки',rules:'правила',eco:'экономия'}
const spoken=v=>v===true?'включено':v===false?'выключено':v===undefined?'не задано':Array.isArray(v)||v&&typeof v==='object'?null:String(v).length>40?String(v).slice(0,40)+'…':v===''?'пусто':String(v)
function changes(a,b,path=[],out=[]){
 if(JSON.stringify(a)===JSON.stringify(b))return out
 if(a&&b&&typeof a==='object'&&typeof b==='object'&&!Array.isArray(a)&&!Array.isArray(b)){
  for(const k of new Set([...Object.keys(a),...Object.keys(b)]))changes(a[k],b[k],[...path,k],out)
  return out
 }
 const name=path.filter(k=>k!=='enabled').map(k=>WORDS[k]||STATES[k]||k).join(', ')||'Включено'
 const was=spoken(a),now=spoken(b)
 out.push(name[0].toUpperCase()+name.slice(1)+(was===null||now===null?': список изменится':': сейчас '+was+', станет '+now))
 return out
}
export function compare(before,after){
 const parse=v=>{if(typeof v!=='string')return v;try{return JSON.parse(v)}catch{return v}}
 const lines=v=>(typeof v==='string'?v:JSON.stringify(v??null,null,1)).split('\n')
 const a=lines(before),b=lines(after),n=a.length,m=b.length
 const same=[new Set(),new Set()]
 if(n*m<=4e6){
  const L=Array.from({length:n+1},()=>new Uint16Array(m+1))
  for(let i=n-1;i>=0;i--)for(let j=m-1;j>=0;j--)L[i][j]=a[i]===b[j]?L[i+1][j+1]+1:Math.max(L[i+1][j],L[i][j+1])
  for(let i=0,j=0;i<n&&j<m;){if(a[i]===b[j]){same[0].add(i++);same[1].add(j++)}else if(L[i+1][j]>=L[i][j+1])i++;else j++}
 }
 const side=(title,mine,kept,cls)=>h('div',{},h('h3',{},title),h('pre',{tabindex:'0','aria-label':title},mine.map((l,i)=>h('span',{class:kept.has(i)?null:cls},l+'\n'))))
 const x=parse(before),y=parse(after),found=x&&y&&typeof x==='object'&&typeof y==='object'?changes(x,y):[]
 return h('div',{},
  found.length?h('ul',{class:'change-list'},found.slice(0,12).map(t=>h('li',{},t)),found.length>12?h('li',{},'И ещё изменений: '+(found.length-12)):null):null,
  h('details',{class:'more',open:!found.length},h('summary',{},'Подробности: JSON'),h('div',{class:'compare'},side('Было',a,same[0],'gone'),side('Станет',b,same[1],'added'))))
}

const END={complete:'до конца',cancelled:'отменено',cut:'оборвано',fallback:'запасным голосом'}
const lead=(v,part)=>fin(v)?'звук начался '+(v<0?'за '+num(-v,0)+' мс до '+part+' части':'через '+num(v,0)+' мс после '+part+' части'):null
export const speech=r=>[
 END[r.end]?'фраза: '+(r.end==='cancelled'&&fin(r.played_ms)&&r.played_ms<1000?END.cut:END[r.end]):null,
 fin(r.first_audio_ms)?'первый звук '+num(r.first_audio_ms,0)+' мс':null,
 fin(r.underruns)?'задержек подачи: '+num(r.underruns,0):null,
 fin(r.played_ms)?'сыграно '+num(r.played_ms,0)+' мс':null,
 typeof r.interruption_spotted==='boolean'?'перебивание: '+(r.interruption_spotted?'да':'нет'):null,
 lead(r.player_start_after_first_chunk,'первой'),
 lead(r.player_start_after_last_chunk,'последней')
]

function journalRow(r){
 const bad=r.http>=400||r.moderated||r.tts==='yandex_fallback'
 const result=r.tts?r.tts:r.http?'HTTP '+r.http:'без API'
 const flags=[r.matched?'зеркало':null,r.fallback?'переход':null,r.moderated?'модерация':null,r.reason&&r.reason!=='ok'?r.reason:null,...speech(r)].filter(Boolean)
 return h('tr',{class:bad?'bad':''},
  h('td',{class:'when',title:stamp(r.at)},h('time',{},clock(r.at))),
  h('td',{class:'what'},h('code',{},r.route),h('span',{class:'dim'},PROVIDER[r.provider]||NA)),
  h('td',{class:'ms','data-l':'Задержка'},fin(r.ms)?num(r.ms,0)+' мс':NA),
  h('td',{class:'len','data-l':'Знаков'},fin(r.length)?num(r.length,0):'—'),
  h('td',{class:'res'},led(bad?'bad':r.tts==='piper'||r.http?'ok':''),result),
  h('td',{class:'flags',title:r.rule||null},flags.length?flags.join(' · '):'—'))
}

export async function log(root,{alive}){
 let [events,catalog]=await Promise.all([app.run('events'),app.run('catalog')])
 const rows=h('div'),count=h('span',{class:'dim','aria-live':'polite'}),list=h('div')
 function paintRows(){
  const found=(events?.events||[]).filter(FILTERS[filter][1]).slice().sort((a,b)=>b.at-a.at)
  patch(count,'событий: '+found.length)
  patch(rows,found.length?h('table',{class:'data journal'},
   h('thead',{},h('tr',{},['Время','Маршрут','Задержка','Знаков','Результат','Признаки'].map(x=>h('th',{scope:'col'},x)))),
   h('tbody',{},found.map(journalRow))):empty('В этой группе событий нет.'))
 }
 async function restore(entry){
  const x=await app.run('diff',{item:entry.item,data:entry.id})
  const extra=entry.item==='language'?' Вернётся и скрытая память повторов.':''
  if(!await app.confirm({title:'Вернуть «'+(NAMES[entry.item]||entry.item)+'» от '+stamp(entry.at)+'?',message:effect(entry.item)+extra+' Перед откатом сохраняется текущая версия.',ok:'Вернуть версию',risk:true,detail:compare(x.before,x.after)}))return
  await app.write('restore',{item:entry.item,data:entry.id,rev:x.rev})
  app.toast('Версия возвращена');await reloadCatalog()
 }
 function paintCatalog(){
  patch(list,catalog?.length?h('ul',{class:'snap-list full'},[...catalog].sort((a,b)=>b.at-a.at).map(x=>h('li',{},
   h('b',{},NAMES[x.item]||x.item),h('span',{},stamp(x.at)),h('span',{class:'dim'},WHY[x.why]||x.why),h('code',{title:x.hash},String(x.hash).slice(0,8)),
   key('Сравнить и вернуть',()=>restore(x),{act:'restore'})))):empty('Сохранённых версий пока нет.'))
 }
 async function reloadCatalog(){catalog=await app.run('catalog');if(alive())paintCatalog()}
 const maintain=(op,title,message,ok,done,risk=true)=>async()=>{
  if(!await app.confirm({title,message,ok,risk}))return
  await app.write(op);app.toast(done);await reloadCatalog()
 }
 const filters=seg('Фильтр журнала',Object.fromEntries(Object.entries(FILTERS).map(([k,v])=>[k,v[0]])),filter,v=>{filter=v;paintRows()},{cls:'filters'})
 paintRows();paintCatalog()
 root.append(
  panel('Журнал',{aside:count,cls:'journal-panel'},filters,rows,
   note('Только метаданные последних 96 событий. Синтез и обращение к модели идут отдельными строками. Текста диалогов и авторизации здесь нет.')),
  h('div',{class:'two'},
   panel('Прошлые версии',{aside:key('Сохранить версию',maintain('snap','Сохранить версию?','Копируются только управляемые файлы панели на своих устройствах. После седьмой версии заменяется самая старая в группе.','Сохранить','Версия сохранена',false),{kind:'primary',act:'snap'})},list),
   panel('Обслуживание',{},
    h('div',{class:'maintain'},
     h('div',{},h('h3',{},'Правила маршрутов'),h('p',{class:'hint'},'Мост перечитает настройки после проверки. Устройства не перезагружаются.'),key('Перечитать правила',maintain('reload','Перечитать профиль?','Мост перечитает настройки после проверки. Перезагрузки устройств не будет.','Перечитать','Профиль перечитан',false),{act:'reload'})),
     h('div',{},h('h3',{},'Роутер'),h('p',{class:'hint'},'Текущая фраза может оборваться. Запуск занимает до 38 секунд.'),key('Перезапустить роутер',maintain('router-restart','Перезапустить роутер?','Текущая фраза может оборваться. Запуск через локальный наблюдатель занимает до 38 секунд.','Перезапустить','Роутер перезапущен'),{kind:'danger',act:'router-restart'})),
     h('div',{},h('h3',{},'Piper'),h('p',{class:'hint'},'Во время запуска может ответить Алиса.'),key('Перезапустить Piper',maintain('piper-restart','Перезапустить Piper?','Во время запуска может ответить Алиса. Сессия SSH и Home Assistant сохранятся.','Перезапустить','Piper перезапущен'),{kind:'danger',act:'piper-restart'}))))))
 return {async refresh(signal){const next=await app.run('events',{},signal);if(!alive())return;events=next;paintRows()}}
}
