import {glyphs} from '/glyphs.js'

export const W=25,H=16,N=W*H
export const SAY={idle:'Жду',listening:'Слушаю',thinking:'Думаю',speaking:'Говорю',timer:'Таймер',notify:'Важно',fallback:'Сбой',guest:'Гости',night:'Сплю',mute:'Мик. выкл'}
const DAYS=['воскресенье','понедельник','вторник','среда','четверг','пятница','суббота'],DAY2=['вс','пн','вт','ср','чт','пт','сб']
const TAU=Math.PI*2
const clamp=(v,a=0,b=1)=>v<a?a:v>b?b:v
const mod1=v=>v-Math.floor(v)
const mix=(a,b,k)=>a+(b-a)*k
const ease=k=>k*k*(3-2*k)
const hash=(n,s=0)=>mod1(Math.sin(n*127.1+s*311.7+17.3)*43758.5453)
export const rate=speed=>2**((clamp(speed??50,1,100)-50)/25)
export const two=n=>String(n).padStart(2,'0')
const minutes=s=>Math.floor(s/60)+':'+two(Math.floor(s%60))

const screen=(a,x,y,v)=>{if(x>=0&&x<W&&y>=0&&y<H&&v>0){const i=y*W+x;a[i]=1-(1-a[i])*(1-clamp(v))}}
function splat(a,x,y,v,area){
 const px=x-.5,py=y-.5,x0=Math.floor(px),y0=Math.floor(py),fx=px-x0,fy=py-y0
 for(const [i,j,w] of [[x0,y0,(1-fx)*(1-fy)],[x0+1,y0,fx*(1-fy)],[x0,y0+1,(1-fx)*fy],[x0+1,y0+1,fx*fy]])
  if(w>.004&&(!area||i>=area[0]&&i<area[2]&&j>=area[1]&&j<area[3]))screen(a,i,j,v*w)
}
const cache=new WeakMap()
function bitmap(rows){
 let b=cache.get(rows)
 if(!b){
  const w=rows[0].length,h=rows.length,v=new Float32Array(w*h),c=new Uint8Array(w*h)
  rows.forEach((r,y)=>{for(let x=0;x<w;x++){const ch=r[x];if(ch!=='.'){c[y*w+x]=1;v[y*w+x]=ch==='#'?1:Number(ch)/10}}})
  cache.set(rows,b={w,h,v,c})
 }
 return b
}
function stamp(a,b,x,y,k,wrap){
 const x0=Math.floor(x),y0=Math.floor(y),fx=x-x0,fy=y-y0,ws=[[0,0,(1-fx)*(1-fy)],[1,0,fx*(1-fy)],[0,1,(1-fx)*fy],[1,1,fx*fy]]
 for(let j=0;j<=b.h;j++)for(let i=0;i<=b.w;i++){
  let cover=0,value=0
  for(const [dx,dy,w] of ws){
   const u=i-dx,v=j-dy
   if(w<.002||u<0||v<0||u>=b.w||v>=b.h)continue
   const q=v*b.w+u;if(b.c[q]){cover+=w;value+=b.v[q]*w}
  }
  if(!cover)continue
  let px=x0+i;const py=y0+j
  if(wrap)px=((px%W)+W)%W
  if(px<0||px>=W||py<0||py>=H)continue
  const q=py*W+px;a[q]=a[q]*(1-cover)+value*k
 }
}
export function write(a,text,{font='3x5',x=0,y=0,w=W,align='center',k=1,scroll=0,t=0,colon=1,knock=true,icon}={}){
 const g=glyphs(text,font)
 if(icon){g.list=g.list.map(([m,x])=>[m,x+8]);g.list.unshift([{w:7,rows:icon},0]);g.w+=8}
 let from=align==='left'?x:align==='right'?x+w-g.w:x+Math.floor((w-g.w)/2),loop=0
 if(g.w>w){loop=g.w+8;from=x+w-mod1((t*(2+(scroll||45)*.3)+w*.72)/(loop+w-8))*(loop+w-8)}
 if(knock)for(let j=Math.max(0,y-1);j<Math.min(H,y+g.h+1);j++)for(let i=Math.max(0,x,Math.floor(from)-1);i<Math.min(W,x+w,Math.ceil(from+g.w)+1);i++)a[j*W+i]*=1-.82*k
 for(const [m,at] of g.list){
  const left=from+at,x0=Math.floor(left),f=left-x0,level=m.w===1&&m.rows.length>5&&g.h>5?k*colon:k
  if(x0>=x+w||left+m.w<x)continue
  for(let j=0;j<m.rows.length;j++){
   const row=m.rows[j];if(!row)continue
   for(let i=0;i<m.w;i++)if(row>>(m.w-1-i)&1){
    if(x0+i>=x&&x0+i<x+w)screen(a,x0+i,y+j,level*(1-f))
    if(f>.01&&x0+i+1>=x&&x0+i+1<x+w)screen(a,x0+i+1,y+j,level*f)
   }
  }
 }
 return g.w
}
const fits=(text,w)=>{const g=glyphs(text);return g.w>w?text.slice(0,-1):text}
function value(name,c,w=W){
 const d=c.now
 switch(name){
  case 'time':return two(d.getHours())+':'+two(d.getMinutes())
  case 'date':return two(d.getDate())+'.'+two(d.getMonth()+1)
  case 'weekday':return glyphs(DAYS[d.getDay()]).w>w?DAY2[d.getDay()]:DAYS[d.getDay()]
  case 'seconds':return two(d.getSeconds())
  case 'temp':return Number.isFinite(c.temp)?fits(Math.round(c.temp)+'°',w):'--°'
  case 'wind':return fits(Math.round(c.wind)+'м',w)
  case 'track':return c.track.title
  case 'timer':return minutes(Math.max(0,c.timer.left))
  case 'status':return SAY[c.state]||''
  case 'volume':return String(c.volume)
 }
 return ''
}
function share(name,c,t,l){
 const d=c.now
 return clamp(name==='track'?c.track.at/Math.max(1,c.track.length):name==='minute'?(d.getSeconds()+d.getMilliseconds()/1000)/60:name==='timer'?c.timer.left/Math.max(1,c.timer.total):name==='volume'?c.volume/100:mod1(t*1000/(l?.ms||4000)))
}
function bar(a,x,y,w,h,v,k,back=.13){
 for(let i=0;i<w;i++)for(let j=0;j<h;j++){const q=(y+j)*W+x+i;if(q>=0&&q<N&&x+i<W)a[q]=Math.max(back,clamp(v*w-i))*k}
}
function envelope(m,t,c){
 if(!m)return 1
 const lo=(m.min??0)/100,p=mod1(t*1000/(m.period_ms||1000)+(m.phase||0)/100)
 let v=1
 if(m.wave==='sine')v=.5-.5*Math.cos(TAU*p)
 else if(m.wave==='triangle')v=1-Math.abs(p*2-1)
 else if(m.wave==='blink')v=p<(m.duty||50)/100?1:0
 else if(m.wave==='beat')v=c.audio.beat
 else if(m.wave==='level')v=c.audio.level
 else if(m.wave==='flash'){
  const n=Math.floor(t*1000/(m.period_ms||1000)),at=.1+hash(n,3)*.55,q=(p-at)*(m.period_ms||1000)/1000
  v=q<0?0:Math.max(Math.exp(-q*13),q>.13?.8*Math.exp(-(q-.13)*9):0)
 }
 return lo+(1-lo)*v
}
const smooth2=(x,y,s)=>{const i=Math.floor(x),j=Math.floor(y),f=ease(x-i),g=ease(y-j),q=(a,b)=>hash(a+b*57,s);return mix(mix(q(i,j),q(i+1,j),f),mix(q(i,j+1),q(i+1,j+1),f),g)}

const paint={
 sprite(a,l,k,t,c,m){
  const b=bitmap(l.rows),s=Math.sin(TAU*t*1000/(l.sway_ms||4000))
  let x=(l.x||0)+(l.vx||0)*t+(l.wind?m.drift*.45:0)+(l.sway_x||0)*s,y=(l.y||0)+(l.vy||0)*t+(l.sway_y||0)*s
  if(l.vx&&!l.wrap)x=mod1((x+b.w)/(W+b.w))*(W+b.w)-b.w
  if(l.vy)y=mod1((y+b.h)/(H+b.h))*(H+b.h)-b.h
  stamp(a,b,x,y,k,l.wrap)
 },
 frames(a,l,k,t){
  const p=t*1000/l.ms,n=l.items.length,i=Math.floor(p)%n,f=l.fade?ease(clamp((mod1(p)-.55)/.45)):0
  const at=[l.x||0,l.y||0]
  if(f<1)stampAdd(a,bitmap(l.items[i]),...at,k*(1-f))
  if(f>0)stampAdd(a,bitmap(l.items[(i+1)%n]),...at,k*f)
 },
 particles(a,l,k,t,c,m){
  const x0=l.x||0,y0=l.y||0,w=l.w||W,h=l.h||H,area=[x0,y0,x0+w,y0+h],seed=l.seed||0,len=l.length||1
  const still=!l.vx&&!l.vy,vx=l.vx+(l.wind?c.wind*.45:0),speed=Math.hypot(vx,l.vy)||1
  for(let i=0;i<l.count;i++){
   const own=.8+.4*hash(i,seed+2),pad=len+1
   let x=hash(i,seed)*(w+pad)+(l.vx*t+(l.wind?m.drift*.45:0))*own+(l.sway_x||0)*Math.sin(TAU*(t*1000/(l.sway_ms||3000)+hash(i,seed+5)))
   let y=hash(i,seed+1)*(h+pad)+l.vy*t*own
   x=x0-pad/2+mod1(x/(w+pad))*(w+pad);y=y0-pad/2+mod1(y/(h+pad))*(h+pad)
   if(still){x=Math.floor(x)+.5;y=Math.floor(y)+.5}
   const v=k*(l.twinkle?.25+.75*(.5+.5*Math.sin(TAU*(t*.35+hash(i,seed+7))))**2:1)
   for(let j=0;j<len;j++)splat(a,x-vx/speed*j,y-l.vy/speed*j,v*(1-j/len*.75),area)
  }
 },
 noise(a,l,k,t,c,m){
  const s=l.scale,cut=(l.cut||0)/100,x0=l.x||0,y0=l.y||0,w=l.w||W,h=l.h||H,dx=(l.vx||0)*t+(l.wind?m.drift*.45:0),dy=(l.vy||0)*t,z=t*.22,q=Math.floor(z),f=ease(z-q),seed=l.seed||0
  for(let j=0;j<h;j++)for(let i=0;i<w;i++){
   const u=(i-dx)/s,v=(j-dy)/(s*.6),n=mix(smooth2(u,v,seed+q),smooth2(u,v,seed+q+1),f)
   screen(a,x0+i,y0+j,clamp((n-cut)/(1-cut))*k)
  }
 },
 fill(a,l,k){
  const x0=l.x||0,y0=l.y||0,w=l.w||W,h=l.h||H,dir=l.dir||'down'
  for(let j=0;j<h;j++)for(let i=0;i<w;i++){
   const p=dir==='down'?j/Math.max(1,h-1):dir==='up'?1-j/Math.max(1,h-1):dir==='right'?i/Math.max(1,w-1):1-i/Math.max(1,w-1)
   screen(a,x0+i,y0+j,mix(l.from,l.to,p)/100*k)
  }
 },
 bars(a,l,k,t,c,m,dt){
  const x0=l.x||0,y0=l.y||0,w=l.w||W,h=l.h||H,gap=l.gap??1,pitch=(w+gap)/l.count,wide=Math.max(1,Math.floor(pitch-gap+.001)),anchor=l.anchor||'bottom',b=c.audio.bands
  let top=m.peaks.get(l);if(!top||top.length!==l.count)m.peaks.set(l,top=new Float32Array(l.count))
  for(let i=0;i<l.count;i++){
   const u=i/Math.max(1,l.count-1)*(b.length-1),n=Math.floor(u),v=clamp(mix(b[n],b[Math.min(b.length-1,n+1)],u-n)),x=x0+Math.round(i*pitch)
   top[i]=Math.max(v,top[i]-dt*.38)
   for(let j=0;j<h;j++){
    const d=anchor==='bottom'?h-1-j:anchor==='top'?j:Math.abs(j+.5-h/2)-.5,len=anchor==='center'?Math.max(.6,v*h/2):Math.max(.35,v*h)
    let q=clamp(len-d)*(.5+.5*d/Math.max(1,anchor==='center'?h/2:h))
    if(l.peaks&&anchor!=='center')q=Math.max(q,clamp(1-Math.abs(d-(top[i]*h-.5)))*.9*clamp(top[i]*6))
    for(let e=0;e<wide;e++)screen(a,x+e,y0+j,q*k)
   }
  }
 },
 wave(a,l,k,t,c){
  const x0=l.x||0,w=l.w||W,thick=l.thick||1,s=c.audio.wave
  const at=u=>{
   if(l.source==='audio'){const p=clamp(u/w)*(s.length-1),n=Math.floor(p);return l.y-l.amp*mix(s[n],s[Math.min(s.length-1,n+1)],p-n)}
   return l.y+l.amp*Math.sin(TAU*(u/w*l.cycles+t*1000/(l.ms||4000)))
  }
  for(let i=0;i<w;i++){
   const p=at(i),q=at(i+1),lo=Math.min(p,q),hi=Math.max(p,q)
   for(let j=0;j<H;j++){const yy=j+.5,d=yy<lo?lo-yy:yy>hi?yy-hi:0;screen(a,x0+i,j,clamp(thick/2+.5-d)*k)}
  }
 },
 ripple(a,l,k,t){
  const n=l.count||1,th=l.thick||1
  for(let q=0;q<n;q++){
   const p=mod1(t*1000/l.ms+q/n),r=p*l.r,v=k*(1-p)*clamp(p*6)
   disc(a,l.x,l.y,d=>clamp(th/2+.5-Math.abs(d-r))*v)
  }
 },
 circle(a,l,k){disc(a,l.x,l.y,d=>(l.fill?clamp(l.r+.5-d):clamp((l.thick||1)/2+.5-Math.abs(d-l.r)))*k)},
 orbit(a,l,k,t){
  const n=Math.round((l.tail||0)/7)
  for(let i=0;i<l.count;i++)for(let j=0;j<=n;j++){
   const p=TAU*(t*1000/l.ms+i/l.count-j*.022);splat(a,l.x+Math.cos(p)*l.rx,l.y+Math.sin(p)*l.ry,k*(1-j/(n+1))**1.6)
  }
 },
 text(a,l,k,t,c){write(a,l.value?value(l.value,c,l.w||W):l.text,{font:l.font,x:l.x||0,y:l.y||0,w:l.w||W,align:l.align,k,scroll:l.scroll,t})},
 progress(a,l,k,t,c){bar(a,l.x,l.y,l.w,l.h,share(l.value,c,t,l),k)}
}
function stampAdd(a,b,x,y,k){for(let j=0;j<b.h;j++)for(let i=0;i<b.w;i++)if(b.v[j*b.w+i])screen(a,Math.round(x)+i,Math.round(y)+j,b.v[j*b.w+i]*k)}
function disc(a,x,y,f){for(let j=0;j<H;j++)for(let i=0;i<W;i++)screen(a,i,j,f(Math.hypot(i+.5-x,j+.5-y)))}

const timerFont=[[15,9,9,9,15],[2,6,2,2,7],[15,1,15,8,15],[15,1,7,1,15],[9,9,15,1,1],[15,8,15,1,15],[15,8,15,9,15],[15,1,2,4,4],[15,9,15,9,15],[15,9,15,1,15]]
function themeClock(a,left){
 const n=Math.max(0,Math.ceil(left)),hours=n>=6000,v=hours?Math.floor(n/60):n
 const str=two(Math.min(99,Math.floor(v/60)))+two(v%60)
 a.fill(0,225)
 for(let j=0;j<4;j++)for(let y=0;y<5;y++)for(let x=0;x<4;x++){
  if(timerFont[str[j]][y]&(8>>x))a[(10+y)*25+[1,6,15,20][j]+x]=1
 }
 a[287]=a[337]=1
 if(hours)a[399]=1
}
export function drawScene(a,scene,t,c,m,dt=0){
 a.fill(0)
 for(const l of scene.layers){
  const k=(l.level??100)/100*envelope(l.mod,t,c),f=paint[l.type]
  if(k>.002&&f)f(a,l,k,t,c,m,dt)
 }
 if(scene.id==='timer'&&scene.pack?.startsWith('jc-')&&c.timer)themeClock(a,c.timer.left)
}

function lineOf(name,cfg,c,w){return name==='text'?cfg.text.value||'':value(name,c,w)}
function rotation(list,cfg,c,w,rows){
 const groups=[]
 for(let i=0;i<list.length;i+=rows)groups.push(list.slice(i,i+rows))
 const last=groups.map(g=>Math.max(cfg.rotate_s,...g.map(n=>{const len=glyphs(lineOf(n,cfg,c,w)).w+(n==='temp'&&c.icon?8:0);return len>w?(len+w)/(2+(n==='text'?cfg.text.speed:45)*.3):0})))
 const sum=last.reduce((a,b)=>a+b,0)
 let at=(c.now.getTime()/1000)%sum,i=0
 while(i<last.length-1&&at>=last[i]){at-=last[i];i++}
 const out=groups.length>1?clamp((last[i]-at)/.45):1,into=groups.length>1?clamp(at/.45):1
 return {show:groups[i]||[],k:ease(Math.min(out,into)),t:at}
}
export function drawFace(a,cfg,c){
 a.fill(0)
 const {font,hours,colon}=cfg.clock,d=c.now,ms=d.getMilliseconds()/1000
 const hh=hours===12?d.getHours()%12||12:d.getHours(),hs=hours===12?String(hh):two(hh),mm=two(d.getMinutes())
 const dots=colon==='steady'?1:colon==='blink'?clamp(ms<.5?ms*14:1-(ms-.5)*14):.2+.8*(.5+.5*Math.cos(TAU*ms))
 const list=cfg.widgets.filter(x=>x!=='minute'&&lineOf(x,cfg,c,W)),minute=cfg.widgets.includes('minute'),plain={knock:false}
 if(font==='compact'){
  const pad=hs.length<2?5:0
  write(a,hs,{...plain,font:'4x6',x:pad,y:0,w:9-pad,align:'left'});write(a,mm,{...plain,font:'4x6',x:0,y:9,w:9,align:'left'})
  screen(a,2,7,dots);screen(a,6,7,dots)
  const r=rotation(list,cfg,c,14,2)
  r.show.forEach((n,i)=>write(a,lineOf(n,cfg,c,14),{...plain,icon:n==='temp'&&c.icon,x:11,y:r.show.length>1?1+i*8:5,w:14,align:'center',k:r.k*.8,t:r.t,scroll:n==='text'?cfg.text.speed:45}))
  if(minute)bar(a,11,15,14,1,share('minute',c),.6)
  return
 }
 const size=font==='large'?10:font==='4x6'?6:5,low=list.length>0
 const y=low?font==='large'?0:1:Math.floor((16-size-(minute?2:0))/2)
 const g=glyphs(hs+':'+mm,font),x=Math.floor((W-g.w)/2),tail=glyphs(hs,font).w+1
 write(a,hs,{...plain,font,x,y,w:W-x,align:'left'})
 write(a,':',{...plain,font,x:x+tail,y,w:1,align:'left',k:dots})
 write(a,mm,{...plain,font,x:x+tail+2,y,w:W-x-tail-2,align:'left'})
 if(low){
  const r=rotation(list,cfg,c,W,1),n=r.show[0]
  if(n)write(a,lineOf(n,cfg,c,W),{...plain,icon:n==='temp'&&c.icon,x:0,y:font==='large'?11:9,w:W,k:r.k*.8,t:r.t,scroll:n==='text'?cfg.text.speed:45})
 }
 if(minute)bar(a,0,font==='large'?10:15,W,1,share('minute',c),.55)
}
export const unpack=s=>{const raw=atob(s),v=new Float32Array(N);for(let i=0;i<N;i++)v[i]=raw.charCodeAt(i)/100;return v}
export const pack=v=>{let s='';for(let i=0;i<N;i++)s+=String.fromCharCode(Math.round(clamp(v[i])*100));return btoa(s)}
export function drawFrames(a,f,t){
 if(!f.list.length){a.fill(0);return}
 const p=t*f.fps+1e-8,n=f.list.length,i=Math.floor(p)%n,part=f.fade/100,k=part?ease(clamp((mod1(p)-(1-part))/part)):0,x=f.list[i],y=f.list[(i+1)%n]
 for(let q=0;q<N;q++)a[q]=x[q]+(y[q]-x[q])*(n>1?k:0)
}

const linear=v=>(parseInt(v,16)/255)**2.2
const rgb=new Map()
const colour=s=>{let c=rgb.get(s);if(!c){if(rgb.size>300)rgb.clear();rgb.set(s,c=[linear(s.slice(1,3)),linear(s.slice(3,5)),linear(s.slice(5,7))])}return c}
const hue=h=>[0,2/3,1/3].map(o=>{const p=mod1(h+o)*6;return clamp(Math.abs(p-3)-1)})
export const DUAL=new Set(['comet','dual_orbit','gradient_spin','vu_arc','stereo_balance','countdown_ring','pulse_alert'])
export const spin=speed=>.04*2**((clamp(speed,1,100)-1)/99*5.4)

// Display exposure only. Keep the hue and pulse envelope of a dim night
// preset visible on a monitor without changing the exported LED pattern.
export function previewRingGain(ring,pct){
 const peak=ring.pattern==='rainbow_soft'?1:Math.max(.05,...colour(ring.from),
  ...(DUAL.has(ring.pattern)?colour(ring.to):[]))
 return Math.sqrt(pct/100)/peak**(2/3)
}

export function drawRing(o,s,t,c){
 const a=colour(s.from),b=colour(s.to),tail=s.tail/100,dir=s.reverse?1:-1,head=t*24
 for(let i=0;i<24;i++){
  let v=[0,0,0]
  const put=(k,x,y=x,m=0)=>{for(let q=0;q<3;q++)v[q]+=mix(x[q],y[q],m)*k}
  const behind=at=>{const d=((at-i*dir)%24+24)%24,k=Math.exp(-d/(.6+tail*7));return d>23?Math.max(k,d-23):k}
  switch(s.pattern){
   case 'solid':put(1,a);break
   case 'breathe':{const k=.5-.5*Math.cos(TAU*t);put(.1+.9*k**(1.2+(1-tail)*2),a);break}
   case 'comet':{const k=behind(head);put(k,b,a,k);break}
   case 'dual_orbit':put(behind(head),a);put(behind(head+12),b);break
   case 'rainbow_soft':{const x=hue(i/24*dir+t*.5),w=.12+tail*.5;put(1,x,[1,1,1],w*.6);break}
   case 'gradient_spin':{const k=.5-.5*Math.cos(TAU*(i/24-t*dir)),e=clamp((k-.5)/(.12+tail*.88)+.5);put(1,a,b,ease(e));break}
   case 'vu_arc':{const d=Math.min(i,24-i),k=clamp(c.audio.level*13-d+.5);put(.04+.96*k,a,b,d/12);break}
   case 'stereo_balance':{const right=i<12,d=right?i:23-i,k=clamp((right?c.audio.right:c.audio.left)*12.5-d+.5);put(.04+.96*k,right?b:a);break}
   case 'countdown_ring':{const n=((-i*dir)%24+24)%24,k=clamp(c.fraction*24-n);put(k,a);put(1-k,b);break}
   case 'pulse_alert':{const p=mod1(t),k=Math.max(Math.exp(-p*9),p>.24?Math.exp(-(p-.24)*(4+10*(1-tail))):0);put(1,b,a,k);break}
  }
  o[i*3]=clamp(v[0]);o[i*3+1]=clamp(v[1]);o[i*3+2]=clamp(v[2])
 }
}

export function createShow(){
 const raw=new Float32Array(N),shown=new Float32Array(N),old=new Float32Array(N),out=new Float32Array(N*3)
 const ringRaw=new Float32Array(72),ringShown=new Float32Array(72),ringOld=new Float32Array(72),ring=new Float32Array(72)
 const m={drift:0,peaks:new Map()}
 let t=0,spun=0,key='',ringKey='',blend=1,ringBlend=1,gain=0,ringGain=0,first=true
 return {
  levels:shown,ring:ringShown,
  step(dt,x){
   if(x.key!==key){old.set(shown);blend=first?1:0;key=x.key;t=x.still?1.35:0;m.drift=0;m.peaks.clear()}
   const sk=x.ring.pattern+(x.ringKey||'');if(sk!==ringKey){ringOld.set(ringShown);ringBlend=first?1:0;ringKey=sk;spun=x.still?.35:x.ring.pattern==='breathe'?.25:0}
   const r=rate(x.speed);t+=dt*r;m.drift+=dt*r*x.ctx.wind;spun+=dt*spin(x.ring.speed)
   if(x.scene)drawScene(raw,x.scene,t,x.ctx,m,dt);else if(x.frames)drawFrames(raw,x.frames,t);else drawFace(raw,x.face,x.ctx)
   drawRing(ringRaw,x.ring,spun,x.ctx)
   blend=x.still?1:Math.min(1,blend+dt/.45);ringBlend=x.still?1:Math.min(1,ringBlend+dt/.5)
   const a=ease(blend),b=ease(ringBlend),g=first||x.still?1:1-Math.exp(-dt*9)
   gain+=(x.gain-gain)*g;ringGain+=(x.ringGain-ringGain)*g
   if(Math.abs(x.gain-gain)<.0005)gain=x.gain
   if(Math.abs(x.ringGain-ringGain)<.0005)ringGain=x.ringGain
   for(let i=0;i<N;i++){const v=shown[i]=old[i]+(raw[i]-old[i])*a;out[i*3]=out[i*3+1]=out[i*3+2]=(v*gain)**1.5}
   for(let i=0;i<72;i++){ringShown[i]=ringOld[i]+(ringRaw[i]-ringOld[i])*b;ring[i]=ringShown[i]*ringGain**1.5}
   first=false
   return {screen:out,ring}
  }
 }
}

export function paintDots(ctx,v,gain=1){
 const img=ctx.dots||(ctx.dots=ctx.createImageData(W,H)),d=img.data
 for(let i=0;i<N;i++){const k=(v[i]*gain)**.62;d[i*4]=d[i*4+1]=d[i*4+2]=30+218*k;d[i*4+3]=255}
 ctx.putImageData(img,0,0)
}
export function arrange(raw){
 const map=new Map(),faces=[],rings=[]
 for(const p of raw){
  for(const x of p.scenes||[])map.set(p.id+'/'+x.id,{...x,key:p.id+'/'+x.id,pack:p.id})
  for(const x of p.faces||[])faces.push({...x,pack:p.id})
  for(const x of p.rings||[])rings.push({...x,pack:p.id})
 }
 return {map,faces,rings}
}
