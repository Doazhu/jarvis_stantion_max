import {strict as assert} from 'node:assert'
import {createHash} from 'node:crypto'
import {readFileSync} from 'node:fs'
import {registerHooks} from 'node:module'
import test from 'node:test'

const root=new URL('../src/web/',import.meta.url)
registerHooks({resolve(name,ctx,next){
 return next(name.startsWith('/')?new URL(name.slice(1),root).href:name,ctx)
}})
const {createShow,previewRingGain,arrange,N,drawFace}=await import('/scene.js')
const {createSound}=await import('/sound-source.js')
const {studioClip,dialPayload,themeProgram,liveClip,nativeClock,liveRing}=await import('/studio-output.js')
const {themes}=await import('/themes.js')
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
test('four packs send every reaction, independent of a paused preview',()=>{
 assert.deepEqual(themes.map(p=>p.id),['jc-cats','jc-sora','jc-drake','jc-arcade'])
 const reactions=new Set()
 for(const pack of themes){
  const p=themeProgram(pack,face,true,false)
  assert.equal(p.idle_clock,true)
  assert.equal(p.music_clock,false)
  assert.deepEqual(Object.keys(p.clips).sort(),[...Object.keys(face.states),'music'].sort())
  assert.ok(JSON.stringify(p).length<164*1024)
  for(const [id,c] of Object.entries(p.clips)){
   assert.equal(c.frames.length,6)
   assert.equal(c.delays.length,c.frames.length)
   assert.ok(c.delays.every(n=>n>=2&&n<=1000))
   assert.ok(new Set(c.frames).size>1,pack.id+'/'+id)
   for(const f of c.frames){
    assert.equal(decode(f).length,400)
    assert.ok(decode(f).some(Boolean))
   }
   reactions.add(c.frames.join(''))
  }
 }
 assert.equal(reactions.size,44)
})
test('condition icon fits next to a signed temperature and leaves the clock intact',()=>{
 const cfg={clock:{font:'large',hours:24,colon:'steady'},widgets:['temp'],rotate_s:5}
 const raw=new Float32Array(N),withIcon=new Float32Array(N)
 drawFace(raw,cfg,{...ctx,temp:-25})
 drawFace(withIcon,cfg,{...ctx,temp:-25,icon:[12,18,49,65,62]})
 assert.deepEqual(raw.slice(0,275),withIcon.slice(0,275))
 assert.equal(withIcon.slice(275).filter(Boolean).length,raw.slice(275).filter(Boolean).length+14)
})
test('dial applies settings only, never a paused frame or unused text',()=>{
 const input={...face,widgets:['temp'],text:{value:'ABC',speed:10}}
 const p=dialPayload(input)
 assert.deepEqual(Object.keys(p),['clock','widgets','rotate_s','text','screen'])
 assert.deepEqual(p.text,{value:'',speed:45})
 input.widgets=['text']
 assert.deepEqual(dialPayload(input).text,input.text)
})
test('dial and station render matching date, weekday, temperature and next minute',()=>{
 const cfg={clock:{font:'large',hours:24,colon:'breathe'},widgets:['date','weekday','temp'],rotate_s:5}
 const frame=(sec,temp)=>{
  const a=new Float32Array(N)
  drawFace(a,cfg,{now:new Date(2026,11,30,14,39,sec),temp})
  return createHash('sha256').update(Buffer.from([...a].map(v=>Math.round(255*(v*.9)**1.5)))).digest('hex').slice(0,18)
 }
 for(const [s,want] of [[1,'c42beefaab13720088'],[6,'78b4a5725503c1a67e'],[11,'f9e77a64c9313e2045'],[61,'3ec2c10557adcfe2d3']])assert.equal(frame(s,1.6),want)
 assert.notEqual(frame(11,0),frame(11,undefined))
})
test('finite live clock cannot rewind while waiting for the next revision',()=>{
 const frames=[1,255].map(x=>Buffer.alloc(N,x).toString('base64'))
 const live=liveClip({clock:true,revision:'a',active:true,available:true,fetched:true,elapsed_ms:0,clip:{frames,delays:[20,20]}},null,0)
 assert.equal(live.screen(400)[0],1)
 assert.equal(live.screen(801)[0],1)
})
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
test('clock faces cannot be sent as a frozen GIF',()=>{
 assert.throws(()=>clip(base),/штатный экран/)
 assert.throws(()=>clip({...base,still:true}),/штатный экран/)
})
test('empty drawings and low brightness',()=>{
 assert.throws(()=>clip({...base,frames:{list:[]}}),/рисунка/)
 assert.throws(()=>clip({...base,frames:{list:[new Float32Array(N).fill(1)],fps:6,fade:0},gain:0}),/яркость/)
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

test('live twin follows the fetched clip and resynchronises without a second download',()=>{
 const frames=[0,180].map(v=>btoa(String.fromCharCode(...new Uint8Array(N).fill(v))))
 const status={available:true,active:true,fetched:true,revision:'a',elapsed_ms:50,clip:{frames,delays:[10,20]}}
 const live=liveClip(status,null,1000)
 assert.equal(live.screen(1000)[0],0)
 assert.equal(live.screen(1050)[N*3-1],Math.fround(180/255))
 assert.equal(live.screen(1250)[0],0)
 assert.equal(liveClip({...status,clip:null,elapsed_ms:160},live,3000),live)
 assert.ok(live.screen(3000)[0]>0)
 for(const change of [{available:false},{active:false},{fetched:false},{revision:'b',clip:null}]){
  assert.equal(liveClip({...status,...change},live,3100),null)
 }
})

test('native clock tracks minute changes and midnight even with motion paused',()=>{
 const show=createShow()
 const at=(h,m)=>show.step(0,{...base,face:nativeClock,still:true,ctx:{...ctx,
  now:new Date(2026,0,1,h,m,15,250)}}).screen.slice()
 assert.notDeepEqual(at(22,33),at(22,34))
 assert.notDeepEqual(at(23,59),at(0,0))
 assert.notDeepEqual(at(10,26),at(22,26))
 assert.ok(at(0,0).some(v=>v>0))
})
test('live ring follows state, pulses at night and is independent of the preview',()=>{
 for(const [state,mode,auto,dark] of [['night','normal','',true],['idle','normal','',false],
  ['guest','guest','',false],['speaking','normal','speaking',true],['timer','night','timer',false]]){
  const {ring}=liveRing(face,{meta:{mode}},auto,dark)
  assert.deepEqual(ring,face.states[state].ring)
  const show=createShow(),demo=createSound()
  const input={...base,face:nativeClock,ring,ringGain:previewRingGain(ring,dark?Math.min(ring.brightness,ring.night_max):ring.brightness),ctx:{...ctx,audio:demo.step(.01,false)}}
  const first=show.step(.01,input).ring.slice()
  for(let i=0;i<70;i++){
   input.ctx.audio=demo.step(.05,false)
   input.ctx.fraction=1-i/70
   show.step(.05,input)
  }
  const last=show.step(.01,input).ring
  assert.ok(last.some(v=>v>0))
  assert.notDeepEqual(first,last)
 }
})

test('night ring has visible contrast on a monitor and can still be turned off',()=>{
 const ring=face.states.night.ring
 const show=createShow()
 function peak(pct){
  const x={...base,ring,ringGain:previewRingGain(ring,pct),still:true}
  return Math.max(...show.step(0,x).ring)
 }
 assert.equal(peak(0),0)
 assert.ok(peak(6)>.025 && peak(6)<peak(30))
})
