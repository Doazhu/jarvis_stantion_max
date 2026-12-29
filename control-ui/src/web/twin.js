import {h,clear,plain,seg,led,player,bytes,app,fin,STATES,SCENES,PATTERNS,NA,reduced} from '/kit.js'
import {createStation,VIEW_NAMES} from '/station3d.js'

const DATA={ok:'',missing:'нет данных',synthetic:'тестовый сигнал'}

export function twin({view='iso',draft=()=>undefined,onState}={}){
 let state='live',timer=0,sequence=0,dead=false,abort=null,views
 const stage=h('div',{class:'stage'})
 const simText=h('span',{},'Симуляция')
 const badge=h('p',{class:'sim',role:'status'},led('warn'),simText)
 const info=h('p',{class:'twin-info'},'Жду кадр')
 const mode=h('span',{class:'twin-mode'})
 const station=createStation(stage,{view,onMode:m=>mode.textContent=m==='webgl'?'':'2D: WebGL 2 недоступен'})
 views=seg('Вид модели',VIEW_NAMES,view,v=>station.setView(v),{cls:'views'})
 stage.addEventListener('station-reset',()=>views.set('iso'))
 const zoom=h('div',{class:'zoom'},plain('',()=>station.zoom?.(.85),{icon:'plus',kind:'icon',label:'Приблизить'}),plain('',()=>station.zoom?.(1.18),{icon:'minus',kind:'icon',label:'Отдалить'}))
 const states=seg('Состояние на модели',{live:'Авто',...STATES},state,v=>{state=v;onState?.(v);load()},{cls:'states'})
 const loop=player(station)
 const el=h('div',{class:'twin'},
  h('div',{class:'twin-view'},stage,h('div',{class:'twin-top'},badge,mode),station.mode==='webgl'?zoom:null),
  h('div',{class:'twin-bar'},views,info),
  states)

 function describe(x,frame){
  badge.hidden=x.hardware_active===true
  clear(simText,frame.screen?.data_status==='synthetic'?'Симуляция · тестовый сигнал':'Симуляция')
  const off=x.output_mode==='sdk_native'?'Режим «Штатный экран Алисы»: панель не знает, что на экране':x.output_mode==='hardware_disabled'?'Вывод выключен в настройке':''
  if(off){clear(info,off);return}
  const sc=frame.screen,ring=frame.ring
  clear(info,[x.state_source==='preview'?null:(STATES[x.state]||x.state),SCENES[sc.scene]||sc.scene||NA,'экран '+(fin(sc.brightness_pct)?sc.brightness_pct+'%':NA),'кольцо: '+(PATTERNS[ring.pattern]||ring.pattern||NA).toLowerCase(),sc.data_status==='synthetic'?'':DATA[sc.data_status]].filter(Boolean).join(' · '))
 }
 const awake=()=>!dead&&!document.hidden&&document.hasFocus()
 function halt(){clearTimeout(timer);abort?.abort();abort=null}
 async function load(){
  if(dead||document.hidden)return
  halt()
  const turn=++sequence,c=new AbortController();abort=c
  try{
   if(state==='live'){
    loop.stop()
    const x=await app.api('display/frame',undefined,c.signal)
    if(turn!==sequence||dead)return
    station.setFrame(bytes(x.screen.data),bytes(x.ring.data));describe(x,x)
    if(awake()&&!reduced())timer=setTimeout(load,Math.max(250,Math.min(5000,x.refresh_ms||1000)))
   }else{
    const d=draft(),x=await app.api('display/preview-state',{state,frames:24,fps:10,...(d?{draft:d}:{})},c.signal)
    if(turn!==sequence||dead)return
    if(x.frames?.length){loop.play(x.frames,x.fps);describe(x,x.frames[0])}
   }
  }catch(e){
   if(e.name!=='AbortError'&&turn===sequence&&!dead)clear(info,'Кадр не получен: '+e.message)
  }
 }
 const visibility=()=>{if(document.hidden)halt();else load()}
 const wake=()=>{if(state==='live')load()}
 const sleep=()=>clearTimeout(timer)
 document.addEventListener('visibilitychange',visibility);addEventListener('focus',wake);addEventListener('blur',sleep)
 return {
  el,
  station,
  get state(){return state},
  setState(v){state=v;states.set(v);load()},
  setView(v){views.set(v);station.setView(v)},
  load,
  refresh(){if(state==='live'&&(reduced()||!document.hasFocus()))load()},
  destroy(){
   dead=true;halt();loop.destroy();station.destroy()
   document.removeEventListener('visibilitychange',visibility);removeEventListener('focus',wake);removeEventListener('blur',sleep)
  }
 }
}
