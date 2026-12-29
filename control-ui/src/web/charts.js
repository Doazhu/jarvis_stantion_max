import {h,s,clear,fin,num,NA} from '/kit.js'

const hhmm=ts=>new Date(ts*1000).toLocaleTimeString('ru-RU',{hour:'2-digit',minute:'2-digit'})

function nice(v){
 if(!(v>0))return 1
 const base=10**Math.floor(Math.log10(v))
 for(const m of [1,2,2.5,4,5,8,10])if(v<=m*base)return m*base
 return 10*base
}

export function chart({title,unit='',digits=0,series,start,step,max}){
 const count=Math.max(0,...series.map(x=>x.values?.length||0))
 const known=series.flatMap(x=>(x.values||[]).filter(fin))
 const top=max||nice(Math.max(0,...known)*1.08)
 const X=i=>count>1?i/(count-1)*1000:500
 const Y=v=>100-Math.max(0,Math.min(1,v/top))*100
 const format=v=>fin(v)?num(v,digits)+(unit?' '+unit:''):NA
 const last=a=>{for(let i=(a?.length||0)-1;i>=0;i--)if(fin(a[i]))return a[i];return null}
 const lines=series.map((x,n)=>{
  let d='',pen=false
  const sparse=(x.values||[]).filter(fin).length<(x.values?.length||0)/2
  ;(x.values||[]).forEach((v,i,a)=>{
   if(!fin(v)){pen=false;return}
   if(sparse){d+='M'+X(i).toFixed(1)+' '+Y(v).toFixed(2)+'h.01';return}
   d+=(pen?'L':'M')+X(i).toFixed(1)+' '+Y(v).toFixed(2)
   if(!pen&&!fin(a[i+1]))d+='h.01'
   pen=true
  })
  return s('path',{d,class:'trace t'+(x.tone??n)+(sparse?' pts':''),'vector-effect':'non-scaling-stroke'})
 })
 const cursor=s('line',{class:'cursor',x1:0,x2:0,y1:0,y2:100,'vector-effect':'non-scaling-stroke'})
 cursor.setAttribute('visibility','hidden')
 const values=series.map(x=>h('b',{},format(last(x.values))))
 const when=h('span',{class:'when'},'последнее')
 const summary=title+'. '+(known.length?series.map(x=>x.name+': '+format(last(x.values))).join(', '):NA)
 const svg=s('svg',{viewBox:'0 0 1000 100',preserveAspectRatio:'none',role:'img','aria-label':summary},
  [0,50,100].map(y=>s('line',{class:'grid',x1:0,x2:1000,y1:y,y2:y,'vector-effect':'non-scaling-stroke'})),lines,cursor)
 const plot=h('div',{class:'plot'},svg,known.length?null:h('span',{class:'plot-empty'},NA))
 const show=i=>{
  const on=i>=0
  cursor.setAttribute('visibility',on?'visible':'hidden')
  if(on){cursor.setAttribute('x1',X(i));cursor.setAttribute('x2',X(i))}
  clear(when,on&&fin(start)?hhmm(start+i*step):'последнее')
  series.forEach((x,n)=>clear(values[n],format(on?x.values?.[i]:last(x.values))))
 }
 plot.addEventListener('pointermove',e=>{
  if(!known.length)return
  const r=svg.getBoundingClientRect()
  show(Math.max(0,Math.min(count-1,Math.round((e.clientX-r.left)/r.width*(count-1)))))
 })
 plot.addEventListener('pointerleave',()=>show(-1))
 return h('figure',{class:'chart'},
  h('figcaption',{},h('span',{class:'cap'},title+(unit?', '+unit:'')),when),
  h('div',{class:'legend'},series.map((x,n)=>h('span',{},h('i',{class:'swab t'+(x.tone??n),'aria-hidden':'true'}),x.name+' ',values[n]))),
  h('div',{class:'chart-body'},
   h('div',{class:'yaxis','aria-hidden':'true'},h('span',{},known.length?num(top,digits):''),h('span',{},known.length?num(top/2,digits||(top<10?1:0)):''),h('span',{},'0')),
   plot),
  h('div',{class:'xaxis','aria-hidden':'true'},fin(start)&&count>1?[0,.5,1].map(k=>h('span',{},hhmm(start+Math.round((count-1)*k)*step))):null))
}

export function bars({title,values,start,step}){
 const known=(values||[]).filter(fin),top=Math.max(1,...known),count=values?.length||0
 const total=known.reduce((a,b)=>a+b,0)
 const d=(values||[]).map((v,i)=>fin(v)&&v>0?`M${((i+.5)/count*1000).toFixed(1)} 100V${(100-v/top*100).toFixed(1)}`:'').join('')
 return h('figure',{class:'chart mini'},
  h('figcaption',{},h('span',{class:'cap'},title),h('span',{class:'when'},known.length?'всего '+num(total,0):NA)),
  h('div',{class:'plot'},s('svg',{viewBox:'0 0 1000 100',preserveAspectRatio:'none',role:'img','aria-label':title+': '+(known.length?num(total,0):NA)},s('path',{d,class:'bar'})),known.length?null:h('span',{class:'plot-empty'},NA)),
  h('div',{class:'xaxis','aria-hidden':'true'},fin(start)&&count>1?[0,1].map(k=>h('span',{},hhmm(start+Math.round((count-1)*k)*step))):null))
}
