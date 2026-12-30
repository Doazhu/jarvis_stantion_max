import {createShow,rate,N} from '/scene.js'
import {createSound} from '/sound-source.js'

const encode=row=>btoa(String.fromCharCode(...row))
function pixels({screen}){
 const row=new Uint8ClampedArray(N)
 for(let i=0;i<N;i++)row[i]=Math.round(screen[i*3]*255)
 return row
}

export function dialPayload({clock,widgets,rotate_s,text,screen}){
 return {clock,widgets,rotate_s,text:widgets.includes('text')?text:{value:'',speed:45},screen}
}

export function themeProgram(pack,cfg,idle_clock,music_clock){
 const clips={}
 for(const scene of pack.scenes){
  const key=pack.id+'/'+scene.id,t=cfg.tunes[key]||scene
  clips[scene.id]=studioClip({scene,key,speed:t.speed,gain:t.brightness/100,
   ring:scene.ring,ringGain:0,ctx:{wind:0,fraction:1}})
 }
 return {theme:pack.id,dial:dialPayload(cfg),idle_clock,music_clock,clips}
}

export function studioClip(x,live,sound){
 if(!x.scene&&!x.frames)throw Error('Для часов нажмите «Применить на Станции» или верните штатный экран.')
 const rows=[],delays=[]
 if(x.frames&&!x.frames.list.length)throw Error('В редакторе пока нет рисунка.')
 const dynamic=x.scene?.layers.some(l=>l.type==='bars'||l.source==='audio'||l.value==='track'||['level','beat'].includes(l.mod?.wave))
 if(x.still||dynamic&&sound.kind==='file'){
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

// The SDK fetch time anchors the loop. No wall clock synchronisation needed.
export function liveClip(status,previous,now){
 if(!status?.available||!status.active||!status.fetched||!status.revision)return null
 const start=now-status.elapsed_ms
 if(!Number.isFinite(start))return null
 if(previous?.revision===status.revision){
  previous.start=start
  return previous
 }
 const {frames,delays}=status.clip||{}
 if(!frames?.length||frames.length!==delays?.length||frames.length>300)return null
 let duration=0
 const ends=delays.map(d=>duration+=d*10)
 const rows=frames.map(atobFrame)
 return {revision:status.revision,start,animated:rows.length>1,screen(time){
  const elapsed=Math.max(0,time-this.start)
  const phase=status.clock?Math.min(duration-1,elapsed):elapsed%duration
  return rows[ends.findIndex(end=>phase<end)]
 }}
}

function atobFrame(data){
 const raw=atob(data),rgb=new Float32Array(N*3)
 if(raw.length!==N)throw Error('Неверный размер кадра')
 for(let i=0;i<N;i++)rgb.fill(raw.charCodeAt(i)/255,i*3,i*3+3)
 return rgb
}

// Native time is rendered independently of the editor, its mocked widgets and pause.
export const nativeClock={clock:{hours:24,font:'large',colon:'blink'},widgets:[]}

export function liveRing(config,station,auto,dark){
 const mode=station?.meta?.mode
 if(auto==='music')return {state:auto,ring:config.music.ring}
 const state=auto&&auto!=='clock'?auto:(mode==='guest'?'guest':dark||mode==='night'?'night':'idle')
 const ring=config.states[state]?.ring||config.states.idle.ring
 return {state,ring}
}
