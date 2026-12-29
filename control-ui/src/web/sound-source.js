import {gainOf} from '/volume.js'

const BPM=112,BANDS=24,WAVE=64
const clamp=(v,a=0,b=1)=>v<a?a:v>b?b:v
export const SONGS=[{title:'Демо-ритм',length:96},{title:'Ночная линия',length:128},{title:'Тёплый бас',length:80}]
const NOTES=[[220,277.2,329.6,440],[196,246.9,293.7,392],[174.6,220,261.6,349.2],[196,246.9,329.6,392]]

function analyse(node,ctx){
 const split=ctx.createChannelSplitter(2),side=[0,1].map(()=>{const a=ctx.createAnalyser();a.fftSize=512;return a}),main=ctx.createAnalyser()
 main.fftSize=2048;main.smoothingTimeConstant=.55
 node.connect(main);node.connect(split);side.forEach((a,i)=>split.connect(a,i))
 const freq=new Uint8Array(main.frequencyBinCount),time=new Float32Array(2048),part=new Float32Array(512)
 const rms=(a,b)=>{a.getFloatTimeDomainData(b);let s=0;for(const v of b)s+=v*v;return Math.sqrt(s/b.length)}
 return out=>{
  main.getByteFrequencyData(freq);main.getFloatTimeDomainData(time)
  const top=ctx.sampleRate/2
  for(let i=0;i<BANDS;i++){
   const lo=45*(13000/45)**(i/BANDS),hi=45*(13000/45)**((i+1)/BANDS)
   let a=Math.floor(lo/top*freq.length),b=Math.max(a+1,Math.ceil(hi/top*freq.length)),m=0
   for(;a<b;a++)m=Math.max(m,freq[a])
   out.bands[i]=clamp((m/255-.18)*1.25)
  }
  let s=0;while(s<900&&!(time[s]<=0&&time[s+1]>0))s++
  let peak=.02;for(let i=0;i<WAVE*12;i++)peak=Math.max(peak,Math.abs(time[s+i]||0))
  for(let i=0;i<WAVE;i++)out.wave[i]=clamp((time[s+i*12]||0)/Math.max(.25,peak),-1,1)
  out.left=clamp(rms(side[0],part)*3.4);out.right=clamp(rms(side[1],part)*3.4);out.level=clamp(Math.max(out.left,out.right))
 }
}

export function createSound(){
 const audio={level:0,left:0,right:0,beat:0,progress:0,bands:new Float32Array(BANDS),wave:new Float32Array(WAVE)}
 const raw={level:0,left:0,right:0,bands:new Float32Array(BANDS),wave:new Float32Array(WAVE)}
 const track={title:SONGS[0].title,at:0,length:SONGS[0].length}
 let kind='demo',playing=true,time=0,song=0,skipped=9,presence=1,mean=0,element=null,context=null,read=null,gain=null,url='',name=''
 function demo(dt){
  if(playing){time+=dt;track.at+=dt;if(track.at>=track.length)next()}
  const beat=time*BPM/60,p=beat-Math.floor(beat),half=(beat*2)%1,bar=Math.floor(beat/4),kick=Math.exp(-p*7),hat=Math.exp(-half*11),pad=.5+.5*Math.sin(beat*.39)
  for(let i=0;i<BANDS;i++){
   const u=i/(BANDS-1),low=Math.exp(-u*7)*kick*.95,mid=Math.exp(-(((u-.42-.12*Math.sin(beat*.7+song))/.17)**2))*(.35+.4*Math.exp(-((beat*2+i*.13)%1)*2.4)),high=Math.max(0,u-.62)*1.7*hat
   raw.bands[i]=clamp(low+mid+high+.07*pad+.05*Math.sin(beat*5+i*1.9))
  }
  for(let i=0;i<WAVE;i++){const u=i/WAVE*Math.PI*2;raw.wave[i]=(Math.sin(u*2+time*2.1)*.55+Math.sin(u*(3+bar%3)+time*3.7)*.3+Math.sin(u*9-time*6)*.12*hat)*(.45+.55*kick)}
  const pan=Math.sin(beat*Math.PI/4)*.32
  raw.level=clamp(.34+.55*kick+.1*hat);raw.left=clamp(raw.level*(1-pan));raw.right=clamp(raw.level*(1+pan));raw.beat=kick
 }
 function next(step=1){
  if(kind==='file'){if(element){element.currentTime=0;track.at=0}}
  else{song=(song+step+SONGS.length)%SONGS.length;track.title=SONGS[song].title;track.length=SONGS[song].length;track.at=0}
  skipped=0
 }
 function step(dt,frozen){
  if(kind==='file'&&read){
   read(raw)
   const low=(raw.bands[0]+raw.bands[1]+raw.bands[2])/3
   mean+=(low-mean)*(1-Math.exp(-dt*2.4));raw.beat=clamp((low-mean)*4)
   track.at=element.currentTime;track.length=Number.isFinite(element.duration)?element.duration:0
  }else if(kind==='off'){raw.level=raw.left=raw.right=raw.beat=0;raw.bands.fill(0);raw.wave.fill(0)}
  else demo(frozen?0:dt)
  skipped+=dt
  presence+=((playing&&kind!=='off'?1:0)-presence)*(1-Math.exp(-dt*5))
  const up=1-Math.exp(-dt*38),down=1-Math.exp(-dt*9),go=(a,b)=>frozen?b:a+(b-a)*(b>a?up:down)
  for(const k of ['level','left','right','beat'])audio[k]=go(audio[k],raw[k]*presence)
  for(let i=0;i<BANDS;i++)audio.bands[i]=go(audio.bands[i],raw.bands[i]*presence)
  for(let i=0;i<WAVE;i++)audio.wave[i]+=(raw.wave[i]*presence-audio.wave[i])*(frozen?1:1-Math.exp(-dt*26))
  audio.progress=track.length?clamp(track.at/track.length):0
  return audio
 }
 function drop(){element?.pause();element?.removeAttribute('src');element=null;if(url)URL.revokeObjectURL(url);url='';read=null;context?.close().catch(()=>{});context=null;gain=null}
 async function open(file){
  if(!file.type.startsWith('audio/'))throw Error('Нужен аудиофайл')
  if(file.size>80<<20)throw Error('Файл больше 80 МБ')
  drop();url=URL.createObjectURL(file);element=new Audio();element.src=url;element.loop=true
  context=new AudioContext()
  const node=context.createMediaElementSource(element);gain=context.createGain();gain.gain.value=gainOf(35)
  read=analyse(node,context);node.connect(gain).connect(context.destination)
  try{await context.resume();await element.play()}catch{drop();kind='demo';throw Error('Браузер не смог проиграть этот файл')}
  name=[...file.name.replace(/\.[^.]+$/,'')].slice(0,60).join('');track.title=name;kind='file';playing=true;skipped=0;mean=0
 }
 return {
  audio,track,step,next,open,
  get kind(){return kind},get playing(){return playing&&kind!=='off'},get skipping(){return skipped<1.3},get fileName(){return name},
  use(v){if(v===kind)return;if(kind==='file')drop();kind=v;track.at=0;track.title=SONGS[song].title;track.length=SONGS[song].length;if(v==='demo')playing=true},
  toggle(){playing=!playing;if(kind==='file')playing?element.play().catch(()=>{}):element.pause()},
  volume(p,ms=250){if(gain){const g=gain.gain,t=context.currentTime;g.cancelScheduledValues(t);g.setTargetAtTime(gainOf(p),t,ms/4000)}},
  hush(){if(kind==='file'&&playing){playing=false;element.pause()}},
  destroy(){drop()}
 }
}

export function createTune(onend){
 const context=new AudioContext(),bus=context.createGain(),limit=context.createDynamicsCompressor()
 bus.gain.value=0;bus.connect(limit).connect(context.destination)
 let at=context.currentTime+.08,beat=0,timer=0
 const tone=(f,t,len,level,type='triangle')=>{const o=context.createOscillator(),g=context.createGain();o.type=type;o.frequency.setValueAtTime(f,t);g.gain.setValueAtTime(0,t);g.gain.linearRampToValueAtTime(level,t+.012);g.gain.exponentialRampToValueAtTime(.0008,t+len);o.connect(g).connect(bus);o.start(t);o.stop(t+len+.02);return o}
 const plan=()=>{
  while(at<context.currentTime+.6){
   const chord=NOTES[Math.floor(beat/8)%4],n=beat%8
   if(n%2===0){const o=tone(130,at,.24,.75,'sine');o.frequency.exponentialRampToValueAtTime(44,at+.13)}
   tone(chord[[0,2,1,3,2,1,3,2][n]]*2,at,.42,.2)
   if(n===0)for(const f of chord)tone(f/2,at,2.05,.11,'sine')
   at+=30/BPM;beat++
  }
  timer=setTimeout(plan,180)
 }
 const hidden=()=>{if(document.hidden)stop()}
 let ended=false
 function stop(){if(ended)return;ended=true;clearTimeout(timer);document.removeEventListener('visibilitychange',hidden);context.close().catch(()=>{});onend?.()}
 document.addEventListener('visibilitychange',hidden)
 context.resume();plan()
 return {gain:v=>{bus.gain.setTargetAtTime(v,context.currentTime,.012)},stop}
}
