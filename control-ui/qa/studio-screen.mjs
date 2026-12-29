import {strict as assert} from 'node:assert'
import {readFileSync} from 'node:fs'
import {registerHooks} from 'node:module'
import test from 'node:test'

const root=new URL('../src/web/',import.meta.url)
registerHooks({resolve(name,ctx,next){
 return next(name.startsWith('/')?new URL(name.slice(1),root).href:name,ctx)
}})
const {createShow,arrange,N}=await import('/scene.js')
const {createSound}=await import('/sound-source.js')
const {studioClip}=await import('/studio-output.js')
const read=name=>JSON.parse(readFileSync(new URL(name+'.json',root)))
const face=read('studio'),lib=arrange(['weather','music','jarvis'].map(x=>read('pack-'+x)))
const sound=createSound()
sound.step(.1,false)
const ctx={now:new Date(2026,0,1,11,22,33),wind:5,temp:-4,state:'idle',track:sound.track,timer:{left:240,total:300},fraction:.8,volume:40,audio:sound.audio}
const base={face,speed:50,gain:1,ctx,key:'face',still:false,ring:face.states.idle.ring,ringGain:1}
function clip(x){
 const v=studioClip(x,createShow(),sound)
 assert.equal(v.frames.length,v.delays.length)
 assert.ok(v.frames.length>=1&&v.frames.length<=300)
 assert.ok(v.delays.every(x=>Number.isInteger(x)&&x>=2&&x<=1000))
 assert.ok(v.delays.reduce((a,b)=>a+b)<=6000)
 assert.ok(JSON.stringify(v).length<224*1024)
 for(const f of v.frames)assert.equal(atob(f).length,N)
 return v
}
const decode=s=>Buffer.from(s,'base64')
test('25 × 16 row order, corners and brightness',()=>{
 const a=new Float32Array(N)
 a[0]=1;a[24]=.75;a[15*25]=.5;a[399]=.25;a[6*25+4]=.875
 const x={...base,key:'frames',frames:{list:[a],fps:6,fade:60},gain:.5}
 const v=clip(x)
 assert.equal(v.frames.length,1)
 assert.deepEqual(decode(v.frames[0]),Buffer.from(Array.from(a,p=>Math.round((p*x.gain)**1.5*255))))
})
test('editor frame order, timing and fade',()=>{
 const list=Array.from({length:8},(_,i)=>{const a=new Float32Array(N);a[i]=1;return a})
 for(let fps=1;fps<=30;fps++){
  for(const fade of [0,80]){
   const x={...base,key:'frames',frames:{list,fps,fade}}
   const {frames,delays}=clip(x)
   assert.equal(delays.reduce((a,b)=>a+b),Math.round(100*list.length/fps))
   const step=fade?Math.floor(30/fps):1
   for(let i=0;i<list.length;i++)assert.equal(decode(frames[i*step])[i],255)
   if(step>1)assert.ok(decode(frames[step-1])[1]>0)
  }
 }
})
test('all bundled scenes fit transport and use the same renderer',()=>{
 for(const x of lib.map.values()){
  const input={...base,key:x.key,scene:x,speed:x.speed,gain:x.brightness/100}
  const v=clip(input)
  if(x.key==='weather/rain'||x.key==='jarvis/thinking'||x.key==='music/bars')assert.ok(new Set(v.frames).size>20)
  const live=createShow()
  live.step(.58,input)
  const paused={...input,still:true}
  const expected=live.step(0,paused).screen
  const shot=studioClip(paused,live,sound)
  assert.equal(shot.frames.length,1)
  assert.deepEqual(decode(shot.frames[0]),Buffer.from(Array.from({length:N},(_,i)=>Math.round(expected[i*3]*255))))
 }
})
test('clock snapshot, empty drawings and low brightness',()=>{
 assert.equal(clip(base).frames.length,1)
 assert.throws(()=>clip({...base,frames:{list:[]}}),/рисунка/)
 assert.throws(()=>clip({...base,gain:0}),/яркость/)
})
test('four themes preserve all six frames and timing in eleven states',async()=>{
 const {themes}=await import('/themes.js')
 assert.equal(themes.length,4)
 for(const pack of themes){
  assert.ok(JSON.stringify(pack).length<49152)
  assert.equal(pack.scenes.length,11)
  for(const scene of arrange([pack]).map.values()){
   const {frames,delays}=clip({...base,key:scene.key,scene})
   assert.equal(frames.length,6,scene.key)
   assert.ok(new Set(frames).size>1,scene.key)
   assert.equal(delays.reduce((a,b)=>a+b),Math.round(scene.layers[0].ms*.6))
  }
 }
})
test('ring format has 24 RGB values and a 20 ms delay per line',async()=>{
 const {ringPattern}=await import('/ring-output.js')
 const {themes}=await import('/themes.js')
 for(const {scenes} of themes)for(const {ring} of scenes){
  const [loop,...rows]=ringPattern(ring,ring.brightness,ctx).trimEnd().split('\n')
  assert.equal(loop,'loop')
  assert.ok(rows.length>0&&rows.length<=2500)
  assert.ok(rows.every(row=>/^(?:[0-9a-f]{6} ){24}20$/.test(row)))
 }
})
test('full height and width for every theme and visible countdown',async()=>{
 const {themes}=await import('/themes.js')
 const {drawScene}=await import('/scene.js')
 for(const {scenes,id} of themes){
  for(const s of scenes.slice(0,4)){
   const rows=s.layers[0].items.flat()
   assert.ok(rows.some(row=>row[0]!=='.')&&rows.some(row=>row[24]!=='.'),id+s.id)
   assert.ok(rows.some((r,i)=>i%16===0&&/[^.]/.test(r))&&rows.some((r,i)=>i%16===15&&/[^.]/.test(r)),id+s.id)
  }
  const scene={...scenes[4],pack:id},a=new Float32Array(400)
  drawScene(a,scene,0,{timer:{left:60}})
  const b=a.slice()
  drawScene(a,scene,0,{timer:{left:59}})
  assert.deepEqual(a.slice(0,225),b.slice(0,225))
  assert.notDeepEqual(a.slice(250),b.slice(250))
 }
})
