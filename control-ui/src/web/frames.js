import {app,h,clear,plain,slider,stepper,note,nextId} from '/kit.js'
import {W,H,N,pack,unpack,paintDots} from '/scene.js'

const TOOLS={pencil:['Карандаш','p','з'],erase:['Ластик','e','у'],fill:['Заливка','f','а'],gradient:['Градиент','g','п'],pick:['Пипетка','i','ш']}
const QUICK=[0,10,25,50,75,100],LIMIT=8,FORMAT='jarvis-frames'
let tool='pencil',level=100,low=0,mirror=false,at=0,past=[],future=[]

export const exportFrames=f=>({format:FORMAT,version:1,fps:f.fps,fade:f.fade,frames:f.items.map(s=>{const v=unpack(s);return Array.from({length:H},(_,y)=>Array.from({length:W},(_,x)=>Math.round(v[y*W+x]*100)))})})
export function importFrames(text){
 if(text.length>120000)throw Error('Файл больше 120 КБ')
 let x;try{x=JSON.parse(text)}catch{throw Error('Это не JSON')}
 if(!x||typeof x!=='object'||Array.isArray(x))throw Error('Ожидается объект')
 const extra=Object.keys(x).find(k=>!['format','version','fps','fade','frames'].includes(k))
 if(extra)throw Error('Лишнее поле: '+extra.slice(0,30))
 if(x.format!==FORMAT||x.version!==1)throw Error('format: нужно '+FORMAT+', version: 1')
 if(!Number.isInteger(x.fps)||x.fps<1||x.fps>30)throw Error('fps: целое число от 1 до 30')
 if(!Number.isInteger(x.fade)||x.fade<0||x.fade>100)throw Error('fade: целое число от 0 до 100')
 if(!Array.isArray(x.frames)||x.frames.length<1||x.frames.length>LIMIT)throw Error('frames: от 1 до '+LIMIT+' кадров')
 return {fps:x.fps,fade:x.fade,items:x.frames.map((f,n)=>{
  if(!Array.isArray(f)||f.length!==H)throw Error('Кадр '+(n+1)+': нужно 16 строк')
  const v=new Float32Array(N)
  f.forEach((r,y)=>{
   if(!Array.isArray(r)||r.length!==W)throw Error('Кадр '+(n+1)+', строка '+(y+1)+': нужно 25 чисел')
   r.forEach((p,i)=>{if(!Number.isInteger(p)||p<0||p>100)throw Error('Кадр '+(n+1)+', строка '+(y+1)+', столбец '+(i+1)+': целое число от 0 до 100');v[y*W+i]=p/100})
  })
  return pack(v)
 })}
}
export function download(name,value){
 const url=URL.createObjectURL(typeof value==='string'?new Blob([value],{type:'text/plain'}):new Blob([JSON.stringify(value)+'\n'],{type:'application/json'}))
 const a=h('a',{href:url,download:name});a.click();setTimeout(()=>URL.revokeObjectURL(url),2000)
}

const ink=k=>{const v=30+218*k|0;return v+','+v+','+v}
export const selectedFrame=()=>at
export function framesEditor(initial,onchange,onselect){
 const doc={fps:initial.fps,fade:initial.fade,list:initial.items.map(unpack)}
 if(!doc.list.length)doc.list=[new Float32Array(N)]
 at=Math.min(at,doc.list.length-1)
 let cx=12,cy=7,drawing=false,last=null,start=null,origin=null,before=null
 const canvas=h('canvas',{class:'editor-grid',tabindex:'0',role:'application'}),where=h('p',{class:'sr-only','aria-live':'polite'})
 const tools=h('div',{class:'tools',role:'toolbar','aria-label':'Инструменты'}),quick=h('div',{class:'palette',role:'group','aria-label':'Быстрый выбор яркости'}),strip=h('div',{class:'frames',role:'group','aria-label':'Кадры'}),acts=h('div',{class:'tools'}),tone=h('div',{class:'form-grid'}),problem=h('p',{class:'error',role:'alert'})
 const file=h('input',{type:'file',accept:'.json,application/json',hidden:true,'aria-label':'Файл кадров'})
 const area=h('textarea',{id:nextId(),rows:'4',spellcheck:'false','aria-label':'JSON кадров'})
 const frame=()=>doc.list[at],snapshot=()=>({at,list:doc.list.map(f=>f.slice())})
 const value=()=>({fps:doc.fps,fade:doc.fade,items:doc.list.length===1&&!doc.list[0].some(Boolean)?[]:doc.list.map(pack)})
 const commit=()=>{onchange(value());chrome();draw()}
 const keep=s=>{past.push(s);if(past.length>60)past.shift();future=[]}
 const change=fn=>{keep(snapshot());fn();commit()}
 const put=(x,y,v)=>{if(x<0||y<0||x>=W||y>=H)return;frame()[y*W+x]=v;if(mirror)frame()[y*W+W-1-x]=v}
 function flood(x,y,v){
  const f=frame(),from=f[y*W+x];if(Math.abs(from-v)<.004)return
  const queue=[[x,y]]
  while(queue.length){const [a,b]=queue.pop();if(a<0||b<0||a>=W||b>=H||Math.abs(f[b*W+a]-from)>.004)continue;f[b*W+a]=v;queue.push([a+1,b],[a-1,b],[a,b+1],[a,b-1])}
 }
 function gradient(a,b){
  const f=frame(),dx=b[0]-a[0],dy=b[1]-a[1],d=dx*dx+dy*dy
  f.set(origin);if(!d)return
  for(let y=0;y<H;y++)for(let x=0;x<W;x++){const k=Math.max(0,Math.min(1,((x-a[0])*dx+(y-a[1])*dy)/d));f[y*W+x]=Math.round(low+(level-low)*k)/100}
 }
 function apply(x,y){
  if(tool==='pick'){level=Math.round(frame()[y*W+x]*100);tool='pencil';return false}
  const v=tool==='erase'?0:level/100
  if(tool==='fill'){flood(x,y,v);if(mirror)flood(W-1-x,y,v)}else put(x,y,v)
  return true
 }
 function line(a,b){const n=Math.max(Math.abs(b[0]-a[0]),Math.abs(b[1]-a[1]),1);for(let i=1;i<=n;i++)put(Math.round(a[0]+(b[0]-a[0])*i/n),Math.round(a[1]+(b[1]-a[1])*i/n),tool==='erase'?0:level/100)}
 function draw(){
  const width=canvas.clientWidth;if(!width)return
  const dpr=Math.min(2,devicePixelRatio||1),cell=width/W,pw=Math.round(width*dpr),ph=Math.round(cell*H*dpr)
  if(canvas.width!==pw||canvas.height!==ph){canvas.width=pw;canvas.height=ph}
  const g=canvas.getContext('2d'),f=frame();g.setTransform(dpr,0,0,dpr,0,0);g.fillStyle='#0c0d0f';g.fillRect(0,0,width,cell*H)
  const gap=Math.max(1,cell*.08)
  for(let y=0;y<H;y++)for(let x=0;x<W;x++){
   const k=f[y*W+x]**.62;g.fillStyle=`rgb(${ink(k)})`;g.fillRect(x*cell+gap/2,y*cell+gap/2,cell-gap,cell-gap)
  }
  if(mirror){g.fillStyle='#e86f2c';g.fillRect(12.5*cell-.5,0,1,cell*H)}
  if(document.activeElement===canvas){g.strokeStyle='#e86f2c';g.lineWidth=2;g.strokeRect(cx*cell+1,cy*cell+1,cell-2,cell-2)}
 }
 function describe(){
  const here='Столбец '+(cx+1)+', строка '+(cy+1)+', яркость '+Math.round(frame()[cy*W+cx]*100)+'%'
  canvas.setAttribute('aria-label','Матрица 25 на 16. '+here+'. Стрелки — курсор, пробел — нанести, P, E, F, G, I — инструменты, M — зеркало.');clear(where,here)
 }
 const swap=(from,to)=>{if(!from.length)return;to.push(snapshot());const s=from.pop();doc.list=s.list;at=Math.min(s.at,s.list.length-1);commit()}
 const undo=()=>swap(past,future),redo=()=>swap(future,past)
 const pickTool=k=>{tool=k;chrome()}
 const strength=stepper('Яркость кисти',level,v=>{level=v;chrome(true)},{big:10}),weak=stepper('Градиент: начало',low,v=>{low=v},{big:10})
 function chrome(soft){
  clear(tools,Object.entries(TOOLS).map(([k,[name,q]])=>plain('',()=>pickTool(k),{icon:k,kind:'icon',label:name,title:name+' · '+q.toUpperCase(),pressed:k===tool})),
   plain('',()=>{mirror=!mirror;chrome();draw()},{icon:'mirror',kind:'icon',label:'Зеркало',title:'Зеркало · M',pressed:mirror}),h('span',{class:'gap'}),
   plain('',undo,{icon:'undo',kind:'icon',label:'Отменить',disabled:!past.length}),plain('',redo,{icon:'redo',kind:'icon',label:'Вернуть',disabled:!future.length}))
  clear(quick,QUICK.map(v=>{const b=h('button',{type:'button',class:'swab-key','aria-pressed':String(v===level),'aria-label':'Яркость '+v+'%',onclick:()=>{level=v;if(tool==='erase'||tool==='pick')tool='pencil';chrome()}},h('span',{},String(v)));const k=(v/100)**.62;b.style.setProperty('--dot',`rgb(${ink(k)})`);return b}))
  if(!soft)strength.set(level)
  weak.hidden=tool!=='gradient'
  clear(strip,doc.list.map((f,i)=>{
   const c=h('canvas',{width:W,height:H,'aria-hidden':'true'});paintDots(c.getContext('2d'),f)
   return h('button',{type:'button',class:'frame-key','aria-pressed':String(i===at),'aria-label':'Кадр '+(i+1),onclick:()=>{at=i;chrome();draw();onselect?.()}},c,h('span',{},String(i+1)))
  }))
  clear(acts,plain('Новый кадр',()=>change(()=>{doc.list.splice(at+1,0,new Float32Array(N));at++}),{disabled:doc.list.length>=LIMIT,icon:'plus'}),
   plain('Копия',()=>change(()=>{doc.list.splice(at+1,0,frame().slice());at++}),{disabled:doc.list.length>=LIMIT}),
   plain('Левее',()=>change(()=>{const [f]=doc.list.splice(at,1);doc.list.splice(--at,0,f)}),{disabled:!at}),
   plain('Правее',()=>change(()=>{const [f]=doc.list.splice(at,1);doc.list.splice(++at,0,f)}),{disabled:at>=doc.list.length-1}),
   plain('Очистить',()=>change(()=>frame().fill(0))),
   plain('Удалить',()=>change(()=>{doc.list.splice(at,1);at=Math.max(0,at-1)}),{disabled:doc.list.length<2}))
  describe()
 }
 const point=e=>{const r=canvas.getBoundingClientRect();return [Math.max(0,Math.min(W-1,Math.floor((e.clientX-r.left)/r.width*W))),Math.max(0,Math.min(H-1,Math.floor((e.clientY-r.top)/r.height*H)))]}
 canvas.addEventListener('pointerdown',e=>{
  if(e.button)return
  const p=point(e);[cx,cy]=p;try{canvas.setPointerCapture(e.pointerId)}catch{}
  before=snapshot();origin=frame().slice();start=last=p;drawing=tool==='gradient'||tool==='pencil'||tool==='erase'
  if(tool!=='gradient'&&apply(...p)&&!drawing){keep(before);before=null;commit()}else if(!drawing){before=null;chrome()}
  draw()
 })
 canvas.addEventListener('pointermove',e=>{
  if(!drawing)return
  const p=point(e);if(p[0]===last[0]&&p[1]===last[1])return
  if(tool==='gradient')gradient(start,p);else line(last,p)
  last=p;draw();onchange(value())
 })
 const stop=()=>{if(!drawing)return;drawing=false;if(before)keep(before);before=null;commit()}
 canvas.addEventListener('pointerup',stop);canvas.addEventListener('pointercancel',stop)
 canvas.addEventListener('focus',draw);canvas.addEventListener('blur',draw)
 canvas.addEventListener('keydown',e=>{
  if(e.metaKey||e.ctrlKey){if(e.key.toLowerCase()==='z'||e.key.toLowerCase()==='я'){e.preventDefault();e.shiftKey?redo():undo()}return}
  const move={ArrowLeft:[-1,0],ArrowRight:[1,0],ArrowUp:[0,-1],ArrowDown:[0,1]}[e.key]
  if(move){e.preventDefault();cx=Math.max(0,Math.min(W-1,cx+move[0]));cy=Math.max(0,Math.min(H-1,cy+move[1]));describe();draw();return}
  if(e.key===' '||e.key==='Enter'){e.preventDefault();if(tool==='gradient')change(()=>{origin=frame().slice();gradient([0,0],[cx,cy])});else if(tool==='pick'){apply(cx,cy);chrome()}else change(()=>apply(cx,cy));return}
  const q=e.key.toLowerCase(),hit=Object.keys(TOOLS).find(k=>TOOLS[k].includes(q))
  if(hit){e.preventDefault();pickTool(hit)}else if(q==='m'||q==='ь'){e.preventDefault();mirror=!mirror;chrome();draw()}
 })
 function load(text){
  clear(problem)
  try{const x=importFrames(text);keep(snapshot());doc.fps=x.fps;doc.fade=x.fade;doc.list=x.items.map(unpack);at=0;settings();commit();app.toast('Кадры загружены в черновик')}
  catch(e){clear(problem,e.message)}
 }
 file.addEventListener('change',async()=>{const f=file.files[0];if(f){if(f.size>120000)clear(problem,'Файл больше 120 КБ');else load(await f.text())}file.value=''})
 function settings(){clear(tone,slider('Кадров в секунду',doc.fps,1,30,1,v=>{doc.fps=v;onchange(value())}),slider('Плавность перехода',doc.fade,0,100,1,v=>{doc.fade=v;onchange(value())},v=>v?v+'%':'без перехода'))}
 const el=h('div',{class:'editor'},tools,canvas,where,quick,h('div',{class:'form-grid wide'},strength,weak),strip,acts,tone,
  h('details',{class:'more'},h('summary',{},'Обмен JSON'),h('div',{class:'exchange'},area,h('div',{class:'tools'},
   plain('Показать',()=>{area.value=JSON.stringify(exportFrames({...value(),items:doc.list.map(pack)}));clear(problem)}),plain('Применить',()=>load(area.value)),plain('Скачать',()=>download('jarvis-frames.json',exportFrames({...value(),items:doc.list.map(pack)}))),plain('Открыть файл',()=>file.click()),file),problem)),
  note('Экран монохромный: каждая точка хранит яркость от 0 до 100%.'))
 const resize=new ResizeObserver(draw);resize.observe(canvas)
 settings();chrome()
 return {el,get selected(){return at},destroy(){resize.disconnect()}}
}
