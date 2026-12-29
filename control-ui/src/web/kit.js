export const NA='нет данных'
export const app={}
const SVG='http://www.w3.org/2000/svg'

function fill(el,kids){
 for(const k of kids){
  if(k===null||k===undefined||k===false)continue
  if(Array.isArray(k))fill(el,k)
  else el.append(k instanceof Node?k:document.createTextNode(String(k)))
 }
 return el
}
function props(el,p){
 for(const [k,v] of Object.entries(p||{})){
  if(v===null||v===undefined||v===false)continue
  if(k.startsWith('on'))el.addEventListener(k.slice(2),v)
  else if(k==='style')for(const [a,b] of Object.entries(v))el.style.setProperty(a,b)
  else if(k==='value')el.value=v
  else if(k==='checked')el.checked=true
  else el.setAttribute(k,v===true?'':v)
 }
}
export function h(tag,p,...kids){
 const el=document.createElement(tag)
 const value=p&&Object.hasOwn(p,'value')?p.value:undefined
 props(el,p);fill(el,kids)
 if(value!==undefined&&value!==null)el.value=value
 return el
}
export function s(tag,p,...kids){
 const el=document.createElementNS(SVG,tag)
 props(el,p);return fill(el,kids)
}
export const clear=(el,...kids)=>{el.textContent='';return fill(el,kids)}
export const $=(q,root=document)=>root.querySelector(q)
export function patch(box,...kids){
 const next=h('div',{},...kids).childNodes
 if(next.length===box.childNodes.length&&[...next].every((n,i)=>n.isEqualNode(box.childNodes[i])))return
 clear(box,...next)
}

const paths={
 refresh:'M20 9a8.5 8.5 0 0 0-15-2L3 10m0-6v6h6m-5 5a8.5 8.5 0 0 0 15 2l2-3m0 6v-6h-6',
 prev:'M6 5v14M19 5 9 12l10 7Z',next:'M18 5v14M5 5l10 7-10 7Z',pause:'M8 5v14M16 5v14',
 x:'M6 6l12 12M18 6 6 18',plus:'M5 12h14M12 5v14',minus:'M5 12h14',
 pencil:'M4 20l1-4L16 5l3 3L8 19ZM14 7l3 3',erase:'M8 19h12M4 14l9-9 7 7-7 7H9Z',
 fill:'M5 11 12 4l7 7-7 7ZM5 11h14M20 16c2 3 2 4 0 4s-2-1 0-4',
 play:'M8 5v14l11-7Z',gradient:'M4 5v14M8 5v14M13 6v2m0 3v2m0 3v2M19 7v1m0 4v1m0 4v1',
 mirror:'M12 3v18M9 7 3 17h6ZM15 7l6 10h-6Z',pick:'M14 5l5 5M16 3a2.8 2.8 0 0 1 5 5l-3 3-5-5ZM13 8 4 17v3h3l9-9',
 undo:'M9 14 4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3',redo:'m15 14 5-5-5-5m5 5H10a6 6 0 0 0 0 12h3'
}
export const icon=name=>s('svg',{class:'ico',viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','stroke-width':'1.6','stroke-linecap':'square','aria-hidden':'true'},s('path',{d:paths[name]}))

export const fin=v=>typeof v==='number'&&Number.isFinite(v)
export const num=(v,d=1)=>fin(v)?v.toLocaleString('ru-RU',{maximumFractionDigits:d}):NA
export const unit=(v,u,d=1)=>fin(v)?num(v,d)+' '+u:NA
export const text=v=>v===null||v===undefined||v===''?NA:String(v)
export function span(v){
 if(!fin(v))return NA
 if(v<60)return Math.floor(v)+' с'
 const d=Math.floor(v/86400),hh=Math.floor(v%86400/3600),m=Math.floor(v%3600/60)
 return [d?d+' д':'',hh?hh+' ч':'',!d&&m?m+' мин':''].filter(Boolean).join(' ')
}
export const stamp=n=>n?new Date(n*1000).toLocaleString('ru-RU',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit'}):NA
export const clock=n=>n?new Date(n*1000).toLocaleTimeString('ru-RU',{hour12:false}):NA
export const copy=v=>JSON.parse(JSON.stringify(v))
export const reduced=()=>matchMedia('(prefers-reduced-motion: reduce)').matches

export const led=tone=>h('i',{class:'led '+(tone||''),'aria-hidden':'true'})
export const tag=(label,tone='')=>h('span',{class:'tag '+tone},label)
export const note=(...kids)=>h('p',{class:'note'},...kids)
export const empty=(msg)=>h('div',{class:'empty'},msg)

export function panel(title,opts,...body){
 const {aside,cls='',id}=opts||{}
 return h('section',{class:'panel '+cls,id},
  h('header',{class:'panel-h'},h('h2',{},title),aside?h('div',{class:'panel-a'},aside):null),
  h('div',{class:'panel-b'},...body))
}
export function readout(label,value,sub,tone=''){
 const missing=value===NA
 return h('div',{class:'readout '+tone},h('span',{class:'cap'},label),h('strong',{class:missing?'na':''},value),sub?h('span',{class:'sub'},sub):null)
}
export const line=(label,value,tone='')=>h('div',{class:'line'},h('span',{},label),h('span',{class:(value===NA?'na ':'')+tone},value))

export function key(label,onclick,o={}){
 const attrs={type:o.type||'button',class:'key '+(o.kind||''),title:o.title,'aria-label':o.label,disabled:o.disabled,'data-act':o.act}
 if(o.pressed!==undefined)attrs['aria-pressed']=String(!!o.pressed)
 const b=h('button',attrs,o.icon?icon(o.icon):null,label?h('span',{},label):null)
 if(onclick)b.addEventListener('click',()=>app.act(()=>onclick(b),b))
 return b
}
export function plain(label,onclick,o={}){
 const b=key(label,null,o)
 b.addEventListener('click',()=>onclick(b))
 return b
}

export function seg(label,choices,value,onchange,o={}){
 const box=h('div',{class:'seg '+(o.cls||''),role:'group','aria-label':label})
 let now=value
 const paint=()=>{for(const b of box.children)b.setAttribute('aria-pressed',String(b.dataset.v===String(now)))}
 for(const [v,name] of Object.entries(choices)){
  box.append(h('button',{type:'button','data-v':v,class:'key',onclick:()=>{if(v===String(now))return;const prev=now;now=v;paint();if(onchange(v,prev)===false){now=prev;paint()}}},name))
 }
 box.set=v=>{now=v;paint()}
 paint();return box
}

let uid=0
export const nextId=()=>'f'+(++uid)

export function toggle(label,checked,onchange,desc){
 const id=nextId()
 const input=h('input',{type:'checkbox',role:'switch',id,checked:!!checked,'aria-describedby':desc?id+'d':null})
 input.addEventListener('change',()=>onchange(input.checked))
 return h('div',{class:'switch-row'},
  h('div',{},h('label',{for:id,class:'switch-label'},label),desc?h('p',{id:id+'d',class:'hint'},desc):null),
  h('span',{class:'switch'},input,h('span',{'aria-hidden':'true'})))
}
export function select(label,value,choices,onchange,o={}){
 const id=nextId()
 const el=h('select',{id,value,disabled:o.disabled,onchange:()=>onchange(el.value)},Object.entries(choices).map(([v,n])=>h('option',{value:v},n)))
 el.value=value
 return h('div',{class:'field'},h('label',{for:id},label),el)
}
export function input(label,value,onchange,o={}){
 const id=nextId()
 const el=h('input',{id,type:o.type||'text',value,min:o.min,max:o.max,step:o.step,maxlength:o.maxlength,placeholder:o.placeholder,autocomplete:'off',required:o.required,disabled:o.disabled})
 el.addEventListener(o.live===false?'change':'input',()=>onchange(o.type==='number'?el.valueAsNumber:el.value,el))
 return h('div',{class:'field'},h('label',{for:id},label),el,o.hint?h('p',{class:'hint'},o.hint):null)
}
export const TIME=/^([01]\d|2[0-3]):[0-5]\d$/
export function timeField(label,value,onchange){
 const id=nextId()
 const el=h('input',{id,type:'text',value,inputmode:'numeric',maxlength:'5',placeholder:'ЧЧ:ММ',pattern:'([01][0-9]|2[0-3]):[0-5][0-9]',title:'24 часа, ЧЧ:ММ',autocomplete:'off',required:true,'data-time':true})
 el.addEventListener('input',()=>{if(/^\d{4}$/.test(el.value))el.value=el.value.slice(0,2)+':'+el.value.slice(2);onchange(el.value)})
 el.addEventListener('change',()=>{const m=el.value.match(/^(\d{1,2})[:.]?(\d{2})$/);if(m){el.value=m[1].padStart(2,'0')+':'+m[2];onchange(el.value)}})
 return h('div',{class:'field'},h('label',{for:id},label),el)
}
export function slider(label,value,min,max,step,onchange,format=v=>String(v)){
 const id=nextId()
 const out=h('output',{for:id},format(value))
 const el=h('input',{id,type:'range',min,max,step,value,oninput:()=>{const v=Number(el.value);clear(out,format(v));onchange(v)}})
 return h('div',{class:'fader'},h('div',{class:'fader-h'},h('label',{for:id},label),out),el)
}
export function stepper(label,value,onchange,{min=0,max=100,big=0,suffix='%',cls=''}={}){
 const id=nextId()
 let now=value
 const range=h('input',{id,type:'range',min,max,step:1,value,oninput:()=>go(Number(range.value))})
 const field=h('input',{type:'number',min,max,step:1,value,inputmode:'numeric','aria-label':label+', число'})
 const show=()=>{range.value=now;if(document.activeElement!==field)field.value=now}
 const go=v=>{v=Math.max(min,Math.min(max,Math.round(v)));if(!Number.isFinite(v))return;const same=v===now;now=v;show();if(!same)onchange(v)}
 field.addEventListener('input',()=>{const v=field.valueAsNumber;if(Number.isInteger(v)&&v>=min&&v<=max)go(v)})
 field.addEventListener('blur',show)
 const by=n=>h('button',{type:'button',class:'key',onclick:()=>go(now+n),'aria-label':label+': '+(n>0?'плюс ':'минус ')+Math.abs(n)},(n>0?'+':'−')+Math.abs(n))
 const box=h('div',{class:'stepper '+cls},h('label',{for:id},label),h('div',{class:'stepper-n'},field,suffix?h('span',{'aria-hidden':'true'},suffix):null),range,h('div',{class:'stepper-k'},big?by(-big):null,by(-1),by(1),big?by(big):null))
 box.set=v=>{now=v;show()}
 return box
}
export function color(label,value,onchange){
 const id=nextId()
 const out=h('code',{},value.toUpperCase())
 const el=h('input',{id,type:'color',value:value.toLowerCase(),oninput:()=>{const v=el.value.toUpperCase();clear(out,v);onchange(v)}})
 return h('div',{class:'field swatch'},h('label',{for:id},label),h('div',{},el,out))
}
export function meter(label,pct,value,tone=''){
 const known=fin(pct)
 return h('div',{class:'meter '+tone+(known?'':' unknown')},
  h('div',{class:'meter-h'},h('span',{},label),h('span',{class:value===NA?'na':''},value)),
  h('div',{class:'meter-bar',role:known?'meter':null,'aria-label':known?label:null,'aria-valuemin':known?0:null,'aria-valuemax':known?100:null,'aria-valuenow':known?Math.round(pct):null},
   h('i',{style:{width:(known?Math.max(0,Math.min(100,pct)):0)+'%'}})))
}

export function bytes(b64){
 const raw=atob(b64||''),out=new Uint8Array(raw.length)
 for(let i=0;i<raw.length;i++)out[i]=raw.charCodeAt(i)
 return out
}
export function player(target){
 let list=[],fps=10,at=0,timer=0,dead=false
 const show=()=>{const f=list[at];if(f)target.setFrame(bytes(f.screen.data),bytes(f.ring.data))}
 const weight=f=>bytes(f.ring.data).reduce((a,b)=>a+b,0)
 const brightest=()=>list.reduce((best,f,i)=>weight(f)>weight(list[best])?i:best,0)
 const still=()=>document.hidden||!document.hasFocus()||reduced()||list.length<2
 const tick=()=>{clearTimeout(timer);if(dead||still())return;timer=setTimeout(()=>{at=(at+1)%list.length;show();tick()},1000/fps)}
 const wake=()=>tick()
 const sleep=()=>clearTimeout(timer)
 document.addEventListener('visibilitychange',wake);addEventListener('focus',wake);addEventListener('blur',sleep)
 return {
  play(frames,rate){list=frames||[];fps=rate||10;at=reduced()?brightest():0;show();tick()},
  stop(){clearTimeout(timer);list=[]},
  destroy(){dead=true;clearTimeout(timer);document.removeEventListener('visibilitychange',wake);removeEventListener('focus',wake);removeEventListener('blur',sleep)}
 }
}

export const STATES={idle:'Покой',listening:'Слушает',thinking:'Думает',speaking:'Говорит',fallback:'Откат',mute:'Без звука',error:'Ошибка',night:'Ночь',guest:'Гости'}
export const SCENES={clock:'Часы',weather:'Погода',jarvis_state:'Значок состояния',audio_level:'Уровень звука',ticker:'Бегущая строка',custom_bitmap:'Свой кадр',off:'Выключено'}
export const PATTERNS={solid:'Ровный свет',breathe:'Дыхание',comet:'Комета',vu_arc:'Дуга уровня',split_stereo:'Стерео пополам',pulse_alert:'Тревожный пульс',off:'Выключено'}
export const MODES={normal:'Джарвис',guest:'Гости',night:'Ночной',eco:'Экономия'}
export const NAMES={'persona-core':'Основа личности','persona-primary':'Обычные ответы','persona-advanced':'Глубокий разбор',options:'Режимы',policy:'Параметры моделей',language:'Память и лексика',external:'Озвучка',rules:'Маршруты',voice:'Параметры Piper',display:'Архив макетов',nodes:'Доп. серверы',studio:'Студия',addons:'Дополнения',audio:'Плавная громкость'}
export const EFFECT={
 voice:'Модель перезагрузится. На время запуска возможен штатный голос Алисы. Туннель и Home Assistant останутся запущены.',
 external:'Мост проверит новый профиль и перечитает его. Изменится голос следующих ответов.',
 rules:'Валидатор проверит условия. Мост перечитает профиль.',
 language:'Изменится лексика будущих ответов. При гостях действует нейтральный режим.',
 policy:'Новые параметры затронут следующие запросы, включая выбор платного маршрута.',
 display:'Изменятся сцены и кольцо в архиве. Это макет. Показ из Студии не изменится.',
 nodes:'Изменится список доп. серверов на панели. Сами серверы не затрагиваются.',
 studio:'Изменятся настройки Студии, Экрана и Обзора. Чтобы отправить сцену на экран, нажмите «Показать на Станции».',
 addons:'Изменится список дополнений в Студии. Текущий показ на Станции сохранится.',
 audio:'Роутер перечитает настройку плавной громкости. Если управление Станцией включено, она подействует на следующую команду.',
 options:'Новые режимы, словарь и локальные реплики заменят текущую настройку.'
}
export const effect=k=>EFFECT[k]||'Новая инструкция будет использована при следующем обращении к модели.'

export async function saveDoc(key,data,doc){
 if(!await app.confirm({title:'Сохранить · '+NAMES[key]+'?',message:effect(key),ok:'Сохранить'}))return null
 const next=await app.write('save',{item:key,data,rev:doc.rev})
 app.mark(key,false);if(!next?.notice)app.toast('Применено · '+NAMES[key])
 return next
}
export function saveBar(key,read,onsaved,hint){
 const b=key_('Сохранить',async()=>{
  const {data,doc}=read()
  const next=await saveDoc(key,data,doc)
  if(next)onsaved(next)
 },'save-'+key)
 return h('div',{class:'savebar'},h('span',{class:'save-state'},hint||'Перед сохранением создаётся копия прошлой версии.'),b)
}
const key_=(label,fn,act)=>key(label,fn,{kind:'primary',act})
