import {app,h,patch,panel,readout,line,led,tag,seg,note,meter,empty,num,unit,text,span,clock,fin,NA} from '/kit.js'

const STATUS={online:['ok','на связи'],degraded:['warn','с ошибками'],offline:['bad','нет связи']}
const REASON={pending:'первый опрос ещё не прошёл',unreachable:'адрес не отвечает',no_data:'данных нет',no_token:'нет файла с токеном'}
const ROLE={tts:'озвучка','home-assistant':'Home Assistant','control-ui':'панель',tunnel:'туннели'}
let filter='all'

const PROC={bridge:'Мост',router:'Роутер',wake:'Ключевое слово'}
const node=id=>app.nodes().find(n=>n.id===id)
const title=n=>n.title||n.name||n.id
const root=()=>app.nodes().find(n=>n.kind==='primary-speaker'||n.id==='station')
const status=n=>STATUS[n?.status]||['',NA]
const ms=v=>unit(v,'мс',0)
const service=id=>app.nodes().flatMap(n=>n.services||[]).find(x=>x.id===id)

function head(n){
 const [tone,label]=status(n)
 return h('div',{class:'node-head'},led(tone),h('div',{},h('h3',{},title(n)),h('p',{class:'dim'},[n.host_label,(n.role||[]).map(x=>ROLE[x]||x).join(', ')].filter(Boolean).join(' · '))),h('span',{class:'node-status '+tone},label))
}
function link(port,name,id,rtt){
 const x=id?service(id):null
 const health=x?x.health:fin(rtt)?'ok':'unknown'
 const tone=health==='ok'?'ok':health==='down'?'bad':''
 const value=fin(rtt)?rtt:x?.latency_ms
 return h('li',{class:'link '+tone},h('code',{},port),h('span',{},name),h('span',{class:'link-health'},health==='ok'?'открыт':health==='down'?'не отвечает':NA),h('b',{class:fin(value)?'':'na'},fin(value)?'задержка '+ms(value):'задержка: '+NA))
}
function topology(){
 const st=root(),hub=app.nodes().find(n=>n.probe==='local')||node('edge-01'),others=app.nodes().filter(n=>n!==st&&n!==hub)
 if(!st)return empty('Список узлов не получен.')
 const panelLink=service('control-tunnel')
 return h('div',{class:'topology'},
  h('div',{class:'topo-node root'},head(st)),
  hub?h('div',{class:'topo-branch'},
   h('ul',{class:'links','aria-label':'Каналы SSH между Станцией и узлом «'+title(hub)+'»'},
    link('18090','Home Assistant','ha-tunnel'),
    link('18095','Piper TTS','tts-tunnel'),
    link('18097','Панель, защищённая связь','control-tunnel',st.latency_ms??panelLink?.latency_ms)),
   h('div',{class:'topo-node'},head(hub)),
   others.length?h('ul',{class:'topo-children'},others.map(n=>h('li',{},h('p',{class:'topo-via'},(n.probe==='http'?'Проверка по HTTP':'Проверка')+' с узла «'+title(hub)+'»',h('b',{class:fin(n.latency_ms)?'':'na'},fin(n.latency_ms)?ms(n.latency_ms):NA)),h('div',{class:'topo-node'},head(n))))):null):null)
}
function card(n){
 const off=n.status==='offline',m=off?{}:n.metrics||{}
 const used=fin(m.ram_total_mib)&&fin(m.ram_avail_mib)?m.ram_total_mib-m.ram_avail_mib:null
 const swapUsed=fin(m.swap_total_mib)&&fin(m.swap_free_mib)?m.swap_total_mib-m.swap_free_mib:null
 return h('section',{class:'panel node-card','data-node':n.id},
  h('div',{class:'panel-b'},
   head(n),
   n.reason?h('p',{class:'banner warn'},REASON[n.reason]||n.reason):null,
   h('div',{class:'meters'},
    meter('CPU',m.cpu_pct,unit(m.cpu_pct,'%')),
    meter('RAM занято',fin(used)&&m.ram_total_mib?used/m.ram_total_mib*100:null,fin(used)?num(used,0)+' / '+num(m.ram_total_mib,0)+' МиБ':NA),
    meter('Swap занято',fin(swapUsed)&&m.swap_total_mib?swapUsed/m.swap_total_mib*100:null,fin(swapUsed)?num(swapUsed,0)+' / '+num(m.swap_total_mib,0)+' МиБ':NA)),
   line('Температура',fin(m.temp_c)?num(m.temp_c)+' °C'+(m.temp_source?' · '+(m.temp_source==='battery'?'батарея':'SoC'):''):NA),
   line('Сеть, приём',unit(m.net_rx_kib_s,'КиБ/с')),
   line('Сеть, отдача',unit(m.net_tx_kib_s,'КиБ/с')),
   line('Нагрузка',Array.isArray(m.load)?m.load.map(v=>num(v,2)).join(' · '):num(m.load,2)),
   line('Диск свободно',fin(m.disk_free_mib)?num(m.disk_free_mib/1024)+' ГиБ':NA),
   line('Аптайм',span(m.uptime_s)),
   line('Задержка опроса',ms(n.latency_ms)),
   line('Последний ответ',clock(n.seen_at))))
}
function processes(){
 const list=app.nodes().filter(n=>filter==='all'||n.id===filter).flatMap(n=>(n.services||[]).map(x=>({n,x})))
 if(!list.length)return empty('Процессов в этом фильтре нет.')
 const health={ok:['ok','работает'],down:['bad','не отвечает'],unknown:['','неизвестно']}
 return h('table',{class:'data procs'},
  h('thead',{},h('tr',{},['Процесс','Узел','PID','Порт','Память','Аптайм','Состояние'].map(x=>h('th',{scope:'col'},x)))),
  h('tbody',{},list.map(({n,x})=>{
   const [tone,label]=n.status==='offline'?['',NA]:health[x.health]||health.unknown
   return h('tr',{},
    h('th',{scope:'row'},PROC[x.id]||x.title||x.id),h('td',{'data-l':'Узел'},title(n)),h('td',{'data-l':'PID'},x.pid?String(x.pid):NA),h('td',{'data-l':'Порт'},x.port?String(x.port):'—'),
    h('td',{'data-l':'Память'},unit(x.rss_mib,'МиБ')),h('td',{'data-l':'Аптайм'},span(x.uptime_s)),
    h('td',{'data-l':'Состояние'},led(tone),label,x.http_code>0?h('span',{class:'dim'},' HTTP '+x.http_code):null,fin(x.latency_ms)?h('span',{class:'dim'},' '+ms(x.latency_ms)):null))
  })))
}

export async function servers(box){
 const topo=h('div'),cards=h('div',{class:'node-cards'}),table=h('div',{class:'table-wrap'}),filters=h('div')
 let known=''
 function paint(){
  patch(topo,topology())
  patch(cards,app.nodes().length?app.nodes().map(card):empty('Узлы не получены.'))
  patch(table,processes())
  const ids=app.nodes().map(n=>n.id).join()
  if(ids!==known){
   known=ids
   if(filter!=='all'&&!node(filter))filter='all'
   filters.textContent=''
   filters.append(seg('Узел в таблице процессов',{all:'Все',...Object.fromEntries(app.nodes().map(n=>[n.id,title(n)]))},filter,v=>{filter=v;patch(table,processes())}))
  }
 }
 paint()
 box.append(
  h('div',{class:'srv-top'},panel('Связи',{},topo,note('Станция — корень схемы. Задержку измеряет панель, «нет данных» значит, что замера не было.')),cards),
  panel('Процессы',{aside:filters},table))
 return {refresh(){paint()}}
}
