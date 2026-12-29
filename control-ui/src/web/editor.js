import {app,h,clear,key,plain,slider,copy,note,nextId} from '/kit.js'

const W=25,H=16
const TOOLS={pencil:['Карандаш','p','з'],erase:['Ластик','e','у'],fill:['Заливка','f','а'],pick:['Пипетка','i','ш']}
const LEVELS=['#000000','#555555','#AAAAAA','#FFFFFF']
const LEVEL_NAMES=['выкл.','33%','66%','100%']
const HEX=/^#[0-9A-Fa-f]{6}$/
const bright=c=>Math.max(parseInt(c.slice(1,3),16),parseInt(c.slice(3,5),16),parseInt(c.slice(5,7),16))
const percent=c=>Math.round(bright(c)/2.55)
const tint=(c,off)=>bright(c)<8?off:`rgba(237,245,255,${(.15+.85*bright(c)/255).toFixed(3)})`
const nearest=(list,y)=>list.reduce((best,c,i)=>Math.abs(bright(c)-y)<Math.abs(bright(list[best])-y)?i:best,0)
let past=[],future=[],tool='pencil',mirror=false,level=3,frameAt=0,cx=12,cy=7

export function checkBitmap(x){
 if(!x||typeof x!=='object'||Array.isArray(x))throw Error('Ожидается объект с полями fps, palette и frames')
 if(!Number.isInteger(x.fps)||x.fps<1||x.fps>10)throw Error('fps: целое число от 1 до 10')
 if(!Array.isArray(x.palette)||x.palette.length<1||x.palette.length>16||!x.palette.every(c=>typeof c==='string'&&HEX.test(c)))throw Error('palette: от 1 до 16 цветов вида #RRGGBB')
 if(!Array.isArray(x.frames)||x.frames.length<1||x.frames.length>4)throw Error('frames: от 1 до 4 кадров')
 x.frames.forEach((f,n)=>{
  if(!Array.isArray(f)||f.length!==H)throw Error('Кадр '+(n+1)+': нужно 16 строк')
  f.forEach((row,y)=>{
   if(typeof row!=='string'||row.length!==W||!/^[0-9a-fA-F]+$/.test(row))throw Error('Кадр '+(n+1)+', строка '+(y+1)+': нужно 25 шестнадцатеричных знаков')
   for(const ch of row)if(parseInt(ch,16)>=x.palette.length)throw Error('Кадр '+(n+1)+', строка '+(y+1)+': цвет '+ch+' отсутствует в палитре')
  })
 })
 return {fps:x.fps,palette:x.palette.map(c=>c.toUpperCase()),frames:x.frames.map(f=>f.map(r=>r.toLowerCase()))}
}
const blank=()=>Array(H).fill('0'.repeat(W))

export function bitmapEditor(initial,onchange){
 let doc=copy(initial)
 if(!doc.palette.length||(doc.palette.length===1&&!doc.frames.length))doc.palette=[...LEVELS]
 if(!doc.frames.length)doc.frames=[blank()]
 frameAt=Math.min(frameAt,doc.frames.length-1)
 let drawing=false,last=null,timer=0,playing=false,playAt=0

 const canvas=h('canvas',{class:'editor-grid',tabindex:'0',role:'application'})
 const where=h('p',{class:'sr-only','aria-live':'polite'})
 const toolBox=h('div',{class:'tools',role:'toolbar','aria-label':'Инструменты'}),palette=h('div',{class:'palette',role:'group','aria-label':'Яркость'}),frames=h('div',{class:'frames',role:'group','aria-label':'Кадры'}),limit=h('p',{class:'hint'}),problem=h('p',{class:'error',role:'alert'})
 const text=h('textarea',{id:nextId(),rows:'5',spellcheck:'false','aria-label':'JSON кадров'})
 const file=h('input',{type:'file',accept:'.json,application/json',hidden:true,'aria-label':'Файл кадров'})

 const push=()=>{past.push(JSON.stringify(doc));if(past.length>60)past.shift();future=[]}
 const commit=()=>{onchange(copy(doc));chrome()}
 const get=(x,y)=>parseInt(doc.frames[frameAt][y][x],16)
 const put=(x,y,v)=>{const f=doc.frames[frameAt];f[y]=f[y].slice(0,x)+v.toString(16)+f[y].slice(x+1)}
 const dot=(x,y,v)=>{put(x,y,v);if(mirror)put(W-1-x,y,v)}
 function indexOf(want){
  const found=doc.palette.findIndex(c=>c.toUpperCase()===LEVELS[want])
  if(found>=0)return found
  if(doc.palette.length<16)return doc.palette.push(LEVELS[want])-1
  return nearest(doc.palette,bright(LEVELS[want]))
 }
 function flood(x,y,v){
  const from=get(x,y);if(from===v)return
  const queue=[[x,y]]
  while(queue.length){
   const [a,b]=queue.pop()
   if(a<0||b<0||a>=W||b>=H||get(a,b)!==from)continue
   put(a,b,v);queue.push([a+1,b],[a-1,b],[a,b+1],[a,b-1])
  }
 }
 function apply(x,y){
  if(tool==='pick'){level=nearest(LEVELS,bright(doc.palette[get(x,y)]));tool='pencil';chrome();return false}
  const v=indexOf(tool==='erase'?0:level)
  if(tool==='fill'){flood(x,y,v);if(mirror)flood(W-1-x,y,v)}else dot(x,y,v)
  return true
 }
 function line(x0,y0,x1,y1){
  const steps=Math.max(Math.abs(x1-x0),Math.abs(y1-y0),1)
  for(let i=1;i<=steps;i++)apply(Math.round(x0+(x1-x0)*i/steps),Math.round(y0+(y1-y0)*i/steps))
 }
 function draw(){
  const width=canvas.clientWidth;if(!width)return
  const dpr=Math.min(2,devicePixelRatio||1),cell=width/W
  const pw=Math.round(width*dpr),ph=Math.round(cell*H*dpr)
  if(canvas.width!==pw||canvas.height!==ph){canvas.width=pw;canvas.height=ph}
  const g=canvas.getContext('2d');g.setTransform(dpr,0,0,dpr,0,0)
  g.fillStyle='#0c0d0f';g.fillRect(0,0,width,cell*H)
  const f=doc.frames[playing?playAt%doc.frames.length:frameAt]
  for(let y=0;y<H;y++)for(let x=0;x<W;x++){
   const v=parseInt(f[y][x],16),gap=Math.max(1,cell*.08),box=[x*cell+gap/2,y*cell+gap/2,cell-gap,cell-gap]
   g.fillStyle='#1c1e23';g.fillRect(...box)
   g.fillStyle=tint(doc.palette[v],'transparent');g.fillRect(...box)
  }
  if(mirror){g.fillStyle='#e86f2c';g.fillRect(12.5*cell-.5,0,1,cell*H)}
  if(document.activeElement===canvas&&!playing){g.strokeStyle='#e86f2c';g.lineWidth=2;g.strokeRect(cx*cell+1,cy*cell+1,cell-2,cell-2)}
 }
 function describe(){
  const here='Столбец '+(cx+1)+', строка '+(cy+1)+', яркость '+percent(doc.palette[get(cx,cy)])+'%'
  const label='Матрица 25 на 16. '+here+'. Стрелки — курсор, пробел — нанести, P, E, F, I — инструменты, M — зеркало.'
  canvas.setAttribute('aria-label',label);clear(where,here)
 }
 function undo(){if(!past.length)return;future.push(JSON.stringify(doc));doc=JSON.parse(past.pop());after()}
 function redo(){if(!future.length)return;past.push(JSON.stringify(doc));doc=JSON.parse(future.pop());after()}
 function after(){frameAt=Math.min(frameAt,doc.frames.length-1);commit()}
 function chrome(){
  const at=el.contains(document.activeElement)?document.activeElement.dataset:null
  const focused=at?.k?`[data-k="${at.k}"]`:at?.act?`[data-act="${at.act}"]`:''
  fpsInput.value=doc.fps;clear(fps.querySelector('output'),doc.fps+' кадр/с')
  clear(toolBox,
   Object.entries(TOOLS).map(([k,[name,letter]])=>plain('',()=>{tool=k;chrome()},{icon:k,kind:'icon',label:name,title:name+' ('+letter.toUpperCase()+')',pressed:tool===k,act:'tool-'+k})),
   plain('',()=>{mirror=!mirror;chrome()},{icon:'mirror',kind:'icon',label:'Зеркало по горизонтали',title:'Зеркало (M)',pressed:mirror,act:'tool-mirror'}),
   h('span',{class:'gap'}),
   plain('',undo,{icon:'undo',kind:'icon',label:'Отменить',title:'Отменить (Ctrl+Z)',disabled:!past.length,act:'undo'}),
   plain('',redo,{icon:'redo',kind:'icon',label:'Повторить',title:'Повторить (Ctrl+Shift+Z)',disabled:!future.length,act:'redo'}))
  clear(palette,LEVELS.map((c,i)=>h('button',{type:'button',class:'swab-key','aria-pressed':String(i===level),'aria-label':i?'Яркость '+LEVEL_NAMES[i]:'Выключенный пиксель',title:i?'Яркость '+LEVEL_NAMES[i]:'Выключенный пиксель','data-k':'c'+i,style:{'--dot':tint(c,'#1c1e23')},onclick:()=>{level=i;if(tool==='erase'||tool==='pick')tool='pencil';chrome()}},h('span',{},LEVEL_NAMES[i]))))
  clear(frames,
   doc.frames.map((f,i)=>h('button',{type:'button',class:'key','aria-pressed':String(i===frameAt),'data-k':'f'+i,'data-frame':i+1,onclick:()=>{frameAt=i;stopPlay();chrome()}},'Кадр '+(i+1))),
   plain('Копия',()=>{push();doc.frames.splice(frameAt+1,0,[...doc.frames[frameAt]]);frameAt++;commit()},{icon:'plus',disabled:doc.frames.length>=4,act:'frame-copy'}),
   plain('Пустой',()=>{push();doc.frames.push(blank());frameAt=doc.frames.length-1;commit()},{icon:'plus',disabled:doc.frames.length>=4,act:'frame-new'}),
   plain('Удалить',()=>{push();doc.frames.splice(frameAt,1);frameAt=Math.max(0,frameAt-1);commit()},{icon:'x',disabled:doc.frames.length<=1,act:'frame-delete'}),
   plain(playing?'Стоп':'Проиграть',()=>{playing?stopPlay():startPlay();chrome()},{disabled:doc.frames.length<2,pressed:playing,act:'frame-play'}))
  clear(limit,doc.frames.length>=4?'Кадров 4 из 4: копия и пустой кадр недоступны.':'Кадров '+doc.frames.length+' из 4.')
  if(focused)el.querySelector(focused)?.focus()
  describe();draw()
 }
 function startPlay(){
  playing=true;playAt=0
  const tick=()=>{clearTimeout(timer);if(!playing)return;if(!document.hidden&&document.hasFocus()){playAt++;draw()}timer=setTimeout(tick,1000/doc.fps)}
  tick()
 }
 function stopPlay(){playing=false;clearTimeout(timer)}

 function importText(source){
  clear(problem)
  let next
  try{
   let parsed
   try{parsed=JSON.parse(source)}catch{throw Error('Это не JSON')}
   next=checkBitmap(parsed?.custom_bitmap||parsed)
  }catch(e){clear(problem,'Импорт отклонён. '+e.message+'. Черновик не изменён.');return}
  push();doc=next;after();app.toast('Кадры импортированы')
 }
 function exportJSON(){
  const source=JSON.stringify({fps:doc.fps,palette:doc.palette,frames:doc.frames},null,1)
  text.value=source
  const url=URL.createObjectURL(new Blob([source],{type:'application/json'}))
  const a=h('a',{href:url,download:'jarvis-frames.json'})
  document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)
  clear(problem)
 }
 file.addEventListener('change',async()=>{
  const f=file.files[0];if(!f)return
  if(f.size>24576){clear(problem,'Импорт отклонён. Файл больше 24 КиБ. Черновик не изменён.')}
  else{const source=await f.text();text.value=source;importText(source)}
  file.value=''
 })

 const point=e=>{const r=canvas.getBoundingClientRect(),cell=r.width/W;return [Math.max(0,Math.min(W-1,Math.floor((e.clientX-r.left)/cell))),Math.max(0,Math.min(H-1,Math.floor((e.clientY-r.top)/cell)))]}
 canvas.addEventListener('pointerdown',e=>{
  if(e.button)return
  e.preventDefault();canvas.focus({preventScroll:true});stopPlay()
  try{canvas.setPointerCapture(e.pointerId)}catch{}
  const [x,y]=point(e);cx=x;cy=y
  if(tool==='pick'){apply(x,y);return}
  push();apply(x,y);last=[x,y];drawing=tool!=='fill'
  if(!drawing)commit();else{describe();draw()}
 })
 canvas.addEventListener('pointermove',e=>{
  if(!drawing)return
  const [x,y]=point(e);if(x===last[0]&&y===last[1])return
  line(last[0],last[1],x,y);last=[x,y];cx=x;cy=y;draw()
 })
 const end=()=>{if(drawing){drawing=false;commit()}}
 canvas.addEventListener('pointerup',end);canvas.addEventListener('pointercancel',end)
 canvas.addEventListener('focus',draw);canvas.addEventListener('blur',draw)
 canvas.addEventListener('keydown',e=>{
  const move={ArrowLeft:[-1,0],ArrowRight:[1,0],ArrowUp:[0,-1],ArrowDown:[0,1]}[e.key]
  if(move){
   e.preventDefault();cx=(cx+move[0]+W)%W;cy=(cy+move[1]+H)%H
   if(e.shiftKey&&tool!=='pick'&&tool!=='fill'){push();apply(cx,cy);commit()}else{describe();draw()}
   return
  }
  if(e.key===' '||e.key==='Enter'){e.preventDefault();if(tool!=='pick'){push();apply(cx,cy);commit()}else apply(cx,cy);return}
  if(e.ctrlKey||e.metaKey)return
  const k=e.key.toLowerCase()
  const found=Object.entries(TOOLS).find(([,v])=>v[1]===k||v[2]===k)
  if(found){e.preventDefault();tool=found[0];chrome()}
  else if(k==='m'||k==='ь'){e.preventDefault();mirror=!mirror;chrome()}
 })

 const fps=slider('Частота кадров',doc.fps,1,10,1,v=>{doc.fps=v;onchange(copy(doc))},v=>v+' кадр/с'),fpsInput=fps.querySelector('input')
 const el=h('div',{class:'editor'},
  toolBox,canvas,where,h('h3',{},'Яркость'),palette,
  h('h3',{},'Кадры'),frames,limit,fps,
  h('h3',{},'Экспорт и импорт'),
  h('div',{class:'keys'},plain('Экспорт JSON',exportJSON,{act:'export'}),plain('Выбрать файл',()=>file.click()),plain('Импортировать из поля',()=>importText(text.value),{act:'import'})),
  text,problem,file,
  note('Отмена и повтор: Ctrl+Z и Ctrl+Shift+Z. С зажатым Shift стрелки рисуют. Экран монохромный: цветные кадры показаны яркостью и не меняются, пока вы их не правите.'))
 el.addEventListener('keydown',e=>{
  if(!(e.ctrlKey||e.metaKey)||e.target===text)return
  const k=e.key.toLowerCase()
  if(k==='z'||k==='я'){e.preventDefault();e.shiftKey?redo():undo()}
  else if(k==='y'){e.preventDefault();redo()}
 })
 const resize=new ResizeObserver(draw);resize.observe(canvas)
 chrome()
 return {el,destroy(){stopPlay();resize.disconnect()}}
}
