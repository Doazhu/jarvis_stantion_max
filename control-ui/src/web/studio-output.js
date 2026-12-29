import {createShow,rate,N} from '/scene.js'
import {createSound} from '/sound-source.js'

const encode=row=>btoa(String.fromCharCode(...row))
function pixels({screen}){
 const row=new Uint8ClampedArray(N)
 for(let i=0;i<N;i++)row[i]=Math.round(screen[i*3]*255)
 return row
}

export function studioClip(x,live,sound){
 const rows=[],delays=[]
 if(x.frames&&!x.frames.list.length)throw Error('В редакторе пока нет рисунка.')
 const dynamic=x.scene?.layers.some(l=>l.type==='bars'||l.source==='audio'||l.value==='track'||['level','beat'].includes(l.mod?.wave))
 if(x.still||!x.scene&&!x.frames||dynamic&&sound.kind==='file'){
  rows.push(pixels(live.step(0,{...x,still:true})))
  delays.push(100)
 }else{
  const loop=createShow(),f=x.frames
  const layer=x.scene?.layers.length===1?x.scene.layers[0]:null
  const exact=layer?.type==='frames'&&!layer.fade&&!layer.mod&&layer.ms/rate(x.speed)>=30&&layer.ms*layer.items.length/rate(x.speed)<=60000
  let count,seconds
  if(f){
   if(!Number.isInteger(f.fps)||f.fps<1||f.fps>30||f.list.length>8)throw Error('Проверьте число кадров и скорость.')
   const steps=f.fade?Math.floor(30/f.fps):1
   count=f.list.length*steps
   seconds=f.list.length/f.fps
  }else if(exact){
   count=layer.items.length
   seconds=count*layer.ms/1000/rate(x.speed)
  }else{
   const periods=x.scene.layers.map(l=>Math.max((l.ms||0)*(l.items?.length||1),l.sway_ms||0,l.mod?.period_ms||0))
   seconds=Math.min(60,Math.max(12,Math.max(...periods)/1000/rate(x.speed)))
   count=300
  }
  const demo=dynamic&&sound.kind==='demo'&&sound.playing?createSound():null
  const ctx={...x.ctx},dt=seconds/count
  let best=Infinity,end=count
  for(let i=0;i<=count;i++){
   if(demo)ctx.audio=demo.step(dt,i===0)
   const row=pixels(loop.step(i?dt:exact?dt/2:0,{...x,ctx}))
   if(!exact&&!f&&i*dt>=seconds/2){
    let error=0
    for(let j=0;j<N;j++)error+=(row[j]-rows[0][j])**2
    if(error<best){best=error;end=i}
   }
   if(i<count){
    rows.push(row)
    delays.push(Math.round((i+1)*dt*100)-Math.round(i*dt*100))
   }
  }
  rows.length=delays.length=end
 }
 if(!rows.some(row=>row.some(Boolean)))throw Error('Все точки погашены. Проверьте рисунок и яркость экрана.')
 const frames=rows.map(encode)
 if(frames.every(v=>v===frames[0]))return {frames:[frames[0]],delays:[100]}
 return {frames,delays}
}
