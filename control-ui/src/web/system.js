import {app,h,patch,panel,note,empty,key,seg,led,num,stamp,clock,fin,NA,NAMES,effect} from '/kit.js'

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

export function compare(before,after){
 const lines=v=>(typeof v==='string'?v:JSON.stringify(v??null,null,1)).split('\n')
 const a=lines(before),b=lines(after)
 const side=(title,mine,other,cls)=>{
  const left=new Map()
  for(const l of other)left.set(l,(left.get(l)||0)+1)
  return h('div',{},h('h3',{},title),h('pre',{tabindex:'0','aria-label':title},mine.map(l=>{
   const n=left.get(l)||0
   if(n){left.set(l,n-1);return h('span',{},l+'\n')}
   return h('span',{class:cls},l+'\n')
  })))
 }
 return h('div',{class:'compare'},side('Было',a,b,'gone'),side('Станет',b,a,'added'))
}

const END={complete:'до конца',cancelled:'отменено',cut:'оборвано',fallback:'запасным голосом'}
const speech=r=>[
 END[r.end]?'фраза: '+END[r.end]:null,
 fin(r.first_audio_ms)?'первый звук '+num(r.first_audio_ms,0)+' мс':null,
 fin(r.underruns)?'задержек подачи: '+num(r.underruns,0):null,
 fin(r.played_ms)?'сыграно '+num(r.played_ms,0)+' мс':null,
 typeof r.interruption_spotted==='boolean'?'перебивание: '+(r.interruption_spotted?'да':'нет'):null,
 fin(r.player_start_after_last_chunk)?'старт плеера после последней части: '+num(r.player_start_after_last_chunk,0):null
]

function journalRow(r){
 const bad=r.http>=400||r.moderated||r.tts==='yandex_fallback'
 const result=r.tts?r.tts:r.http?'HTTP '+r.http:'без API'
 const flags=[r.matched?'зеркало':null,r.fallback?'переход':null,r.moderated?'модерация':null,r.reason||null,...speech(r)].filter(Boolean)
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
  if(!await app.confirm({title:'Вернуть «'+(NAMES[entry.item]||entry.item)+'» от '+stamp(entry.at)+'?',message:effect(entry.item)+extra+' Перед откатом создаётся новый снимок.',ok:'Вернуть снимок',risk:true,detail:compare(x.before,x.after)}))return
  await app.write('restore',{item:entry.item,data:entry.id,rev:x.rev})
  app.toast('Снимок возвращён');await reloadCatalog()
 }
 function paintCatalog(){
  patch(list,catalog?.length?h('ul',{class:'snap-list full'},[...catalog].sort((a,b)=>b.at-a.at).map(x=>h('li',{},
   h('b',{},NAMES[x.item]||x.item),h('span',{},stamp(x.at)),h('span',{class:'dim'},WHY[x.why]||x.why),h('code',{title:x.hash},String(x.hash).slice(0,8)),
   key('Сравнить и вернуть',()=>restore(x),{act:'restore'})))):empty('Снимков ещё нет.'))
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
   panel('Снимки и откат',{aside:key('Создать снимок',maintain('snap','Создать снимок?','Сохраняются только управляемые файлы панели на своих устройствах. После седьмого снимка заменяется старейший в группе.','Создать','Снимок сохранён',false),{kind:'primary',act:'snap'})},list),
   panel('Обслуживание',{},
    h('div',{class:'maintain'},
     h('div',{},h('h3',{},'Правила маршрутов'),h('p',{class:'hint'},'Мост получит SIGHUP после проверки. Устройства не перезагружаются.'),key('Перечитать правила',maintain('reload','Перечитать профиль?','Мост получит SIGHUP после валидации. Перезагрузки устройств не будет.','Перечитать','Профиль перечитан',false),{act:'reload'})),
     h('div',{},h('h3',{},'Роутер'),h('p',{class:'hint'},'Текущая фраза может оборваться. Запуск занимает до 38 секунд.'),key('Перезапустить роутер',maintain('router-restart','Перезапустить роутер?','Текущая фраза может оборваться. Запуск через локальный наблюдатель занимает до 38 секунд.','Перезапустить','Роутер перезапущен'),{kind:'danger',act:'router-restart'})),
     h('div',{},h('h3',{},'Piper'),h('p',{class:'hint'},'Во время запуска может ответить Алиса.'),key('Перезапустить Piper',maintain('piper-restart','Перезапустить Piper?','Во время запуска может ответить Алиса. Сессия SSH и Home Assistant сохранятся.','Перезапустить','Piper перезапущен'),{kind:'danger',act:'piper-restart'}))))))
 return {async refresh(signal){const next=await app.run('events',{},signal);if(!alive())return;events=next;paintRows()}}
}
