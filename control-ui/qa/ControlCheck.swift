import Cocoa
import WebKit

@main struct CheckControl {
    @MainActor static var agent: ControlAgent?
    @MainActor static func main(){
        let app=NSApplication.shared
        app.setActivationPolicy(.accessory)
        let a=ControlAgent()
        agent=a
        a.next()
        DispatchQueue.main.asyncAfter(deadline:.now()+340){print("timeout");exit(21)}
        app.run()
    }
}

let probeScript = #"""
window.__calls=0;window.__frames=0;window.__bad=[];window.__gls=[];
const context=HTMLCanvasElement.prototype.getContext
HTMLCanvasElement.prototype.getContext=function(t,o){const c=context.call(this,t,o);if(t==='webgl2'&&c&&!__gls.includes(c))__gls.push(c);return c};
(()=>{
let hidden=false
Object.defineProperty(document,'hidden',{get:()=>hidden,configurable:true})
Object.defineProperty(document,'visibilityState',{get:()=>hidden?'hidden':'visible',configurable:true})
document.hasFocus=()=>true
window.__show=v=>{hidden=!v;document.dispatchEvent(new Event('visibilitychange'))}
addEventListener('error',e=>__bad.push('error:'+(e.message||e.target?.src||e.target?.href||'resource')),true)
addEventListener('unhandledrejection',e=>__bad.push('rejection:'+String(e.reason)))
addEventListener('securitypolicyviolation',e=>__bad.push('csp:'+e.violatedDirective))
const log=console.error.bind(console);console.error=(...a)=>{__bad.push('console:'+a.join(' '));log(...a)}
const original=fetch
const fake=v=>new Response(JSON.stringify(v),{status:200,headers:{'Content-Type':'application/json'}})
const media=window.matchMedia.bind(window)
window.matchMedia=q=>window.__reduced&&q.includes('prefers-reduced-motion')?{matches:true,media:q,addEventListener(){},removeEventListener(){}}:media(q)
window.fetch=async(u,o)=>{__calls++
const body=String(o?.body||'')
if(window.__notice&&body.includes('"op":"mode"'))return fake({ok:true,data:{notice:__notice}})
if(window.__listenConflict&&body.includes('"op":"studio-status"'))return fake({ok:true,data:{available:true,active:true,fetched:true,theme:'jc-cats',auto:'clock',clock:true,listening_sync:'conflict'}})
if(window.__listening&&body.includes('"op":"studio-status"'))return fake({ok:true,data:{available:true,active:true,fetched:true,theme:'jc-cats',auto:'listening',overlay:'listening',matrix_match:false,follow_up:true,reason:'Джарвис ждёт продолжения.',changes:[{scene:'listening',follow_up:true,at:Date.now(),fetched:true,matrix_match:false}]}})
if(window.__tools&&String(u).endsWith('/api/tools'))return fake({ok:true,data:__tools})
if(window.__speech&&body.includes('"op":"events"')){const v=await (await original(u,o)).json();let n=0;for(const x of v.data.events)if(x.tts)Object.assign(x,n++?{end:'complete',first_audio_ms:410,underruns:0,played_ms:2200,interruption_spotted:false,player_start_after_last_chunk:-30}:{end:'cancelled',underruns:0,played_ms:640,interruption_spotted:true});return fake(v)}
const r=await original(u,o);if(!r.ok&&!window.__expect)__bad.push('net:'+r.status+':'+u);return r}
const raf=requestAnimationFrame.bind(window)
window.requestAnimationFrame=f=>{__frames++;return raf(f)}
})()
"""#

let helpers = #"""
const $=q=>document.querySelector(q),$$=q=>[...document.querySelectorAll(q)]
const wait=n=>new Promise(r=>setTimeout(r,n))
const must=(b,why)=>{if(!b)throw Error('QC-'+why)}
const until=async(fn,why)=>{for(let i=0;i<120;i++){if(fn())return;await wait(50)}throw Error('QC-'+why)}
const click=q=>{must($(q),'selector '+q);$(q).click()}
const press=(el,key,o={})=>el.dispatchEvent(new KeyboardEvent('keydown',{key,bubbles:true,cancelable:true,...o}))
const byText=(q,t)=>$$(q).find(x=>x.textContent.trim()===t)
const go=async s=>{if(s==='legacy'){location.hash=s;await until(()=>$('.screen-legacy'),'legacy')}else click('#navigation [data-nav="'+s+'"]');await until(()=>location.hash==='#'+s&&!$('#view[aria-busy]')&&$('#view .screen'),'load-'+s);must(!$('#view .failure'),'failure-'+s);await wait(350)}
const ok=async()=>{await until(()=>$('#dialog').open,'confirm');click('#ok')}
"""#

let audit = #"""
const wide=innerWidth
const scrollable=e=>{for(let p=e.parentElement;p&&p.id!=='view';p=p.parentElement){const s=getComputedStyle(p).overflowX;if(s==='auto'||s==='scroll'||s==='hidden')return true}return false}
const over=$$('#view .panel,#view .key,#view input,#view select,#view textarea,#view h2,#view h3,.top>*,.title>*,#dock>*').filter(b=>{const r=b.getBoundingClientRect();return r.width&&(r.right>wide+1||r.left<-1)&&!scrollable(b)})
const nameless=$$('button,a[href],input,select,textarea').filter(e=>e.offsetParent&&!e.textContent.trim()&&!e.getAttribute('aria-label')&&!e.labels?.length&&!e.placeholder)
const banned=(document.body.innerText.match(/redmi|телефон|смартфон|phone(?![a-z])/gi)||[]).length
const junk=(document.body.innerText.match(/\[object |\bundefined\b|\bNaN\b|\bnull\b/g)||[]).length
const rgb=c=>(c.match(/[\d.]+/g)||[]).map(Number)
const lum=c=>{const f=v=>{v/=255;return v<=.03928?v/12.92:((v+.055)/1.055)**2.4};return .2126*f(c[0])+.7152*f(c[1])+.0722*f(c[2])}
const back=e=>{for(let p=e;p;p=p.parentElement){const c=rgb(getComputedStyle(p).backgroundColor);if(c.length===3||c[3]>.9)return c}return [17,18,20]}
const low=new Set()
for(const e of $$('#shell *')){
 if(!e.offsetParent||![...e.childNodes].some(n=>n.nodeType===3&&n.textContent.trim())||e.closest('[disabled],option,svg,.sr-only,.skip'))continue
 const s=getComputedStyle(e),a=lum(rgb(s.color)),b=lum(back(e)),ratio=(Math.max(a,b)+.05)/(Math.min(a,b)+.05)
 if(ratio<(parseFloat(s.fontSize)>=24?3:4.5))low.add(e.tagName.toLowerCase()+'.'+e.className+'='+ratio.toFixed(2))
}
const small=new Set()
for(const e of $$('#shell *'))if(e.offsetParent&&!e.closest('.sr-only,.skip,svg,option')&&[...e.childNodes].some(n=>n.nodeType===3&&n.textContent.trim())){const f=parseFloat(getComputedStyle(e).fontSize);if(f<11.5)small.add(e.tagName.toLowerCase()+'.'+e.className+'='+f)}
const cut=$$('#view .key,#view .readout strong,#view .nav,#dock>*').filter(e=>e.offsetParent&&e.scrollWidth>e.clientWidth+1).map(e=>e.textContent.trim().slice(0,24))
return JSON.stringify({scroll:document.documentElement.scrollWidth-innerWidth,over:over.map(e=>e.className||e.tagName).slice(0,6),nameless:nameless.length,banned,junk,contrast:[...low].slice(0,8),clipped:cut.slice(0,8),small:[...small].slice(0,6),bad:__bad.slice(0,6)})
"""#

@MainActor final class ControlAgent: NSObject, WKNavigationDelegate {
    let addr=CommandLine.arguments[1]
    let local=CommandLine.arguments[2]=="fixture"
    let first=CommandLine.arguments.count>3 ? Int(CommandLine.arguments[3]) : nil
    let secret=String(decoding:FileHandle.standardInput.readDataToEndOfFile(),as:UTF8.self)
    var pages:[(Int,Int)]=[(1440,900),(1280,800),(375,812)]
    var web:WKWebView!
    var window:NSWindow!
    var width=0
    var height=0
    var errs=0
    var loaded:(()->Void)?

    func next(){
        if pages.isEmpty{print("WebKit done error_count=\(errs)");exit(errs==0 ? 0:1)}
        let (w,h)=pages.removeFirst()
        if let only=first, only != w {next();return}
        width=w;height=h
        let config=WKWebViewConfiguration()
        config.websiteDataStore=WKWebsiteDataStore.nonPersistent()
        config.userContentController.addUserScript(WKUserScript(source:probeScript,injectionTime:.atDocumentStart,forMainFrameOnly:true))
        if ProcessInfo.processInfo.environment["QA_NOGL"] != nil {
            config.userContentController.addUserScript(WKUserScript(source:"const g=HTMLCanvasElement.prototype.getContext;HTMLCanvasElement.prototype.getContext=function(t,o){return t==='webgl2'?null:g.call(this,t,o)}",injectionTime:.atDocumentStart,forMainFrameOnly:true))
        }
        web=WKWebView(frame:NSRect(x:0,y:0,width:w,height:h),configuration:config)
        web.navigationDelegate=self
        if web.responds(to:NSSelectorFromString("_setWindowOcclusionDetectionEnabled:")){web.setValue(false,forKey:"windowOcclusionDetectionEnabled")}
        window?.orderOut(nil)
        window=NSWindow(contentRect:NSRect(x:-6000,y:-6000,width:w,height:h),styleMask:[.borderless],backing:.buffered,defer:false)
        window.isReleasedWhenClosed=false
        window.contentView=web
        window.orderFrontRegardless()
        guard addr.hasPrefix("127.0.0.1:"),let url=URL(string:"http://"+addr+"/") else {exit(80)}
        loaded={ Task{@MainActor in
            do{ try await self.test() }
            catch { let e=error as NSError;let why=e.userInfo["WKJavaScriptExceptionMessage"] as? String ?? "native"
                print("FAIL",self.width,why.prefix(200))
                try? await self.shot("failure")
                exit(5)
            }
        }}
        web.load(URLRequest(url:url))
    }
    func webView(_ w:WKWebView,didFail navigation:WKNavigation!,withError error:any Error){print("FAIL nav");exit(2)}
    func webView(_ w:WKWebView,didFinish navigation:WKNavigation!){let f=loaded;loaded=nil;f?()}
    func reload() async{
        await withCheckedContinuation{ (c:CheckedContinuation<Void,Never>) in loaded={c.resume()};web.reload() }
    }
    @discardableResult func js(_ code:String,_ fields:[String:Any]=[:])async throws->String{
        return try await withCheckedThrowingContinuation { continuation in
            web.callAsyncJavaScript(helpers+"\n"+code,arguments:fields,in:nil,in:.page) { outcome in
             switch outcome{
             case .success(let x):continuation.resume(returning:(x as? String) ?? "ok")
             case .failure(let e):continuation.resume(throwing:e)
             }
            }
        }
    }
    func check(_ name:String)async throws{
        let value=try await js(audit)
        let clean=value.contains("\"scroll\":0")&&value.contains("\"over\":[]")&&value.contains("\"nameless\":0")&&value.contains("\"banned\":0")&&value.contains("\"junk\":0")&&value.contains("\"contrast\":[]")&&value.contains("\"clipped\":[]")&&value.contains("\"small\":[]")&&value.contains("\"bad\":[]")
        if !clean{errs+=1}
        print(width,name,clean ? "clean":value)
    }
    func native(_ code:UInt16,_ chars:String){
        window.makeFirstResponder(web)
        for type in [NSEvent.EventType.keyDown,.keyUp]{
            if let e=NSEvent.keyEvent(with:type,location:.zero,modifierFlags:[],timestamp:ProcessInfo.processInfo.systemUptime,windowNumber:window.windowNumber,context:nil,characters:chars,charactersIgnoringModifiers:chars,isARepeat:false,keyCode:code){window.sendEvent(e)}
        }
    }
    func shot(_ key:String)async throws{
        try await Task.sleep(nanoseconds:250_000_000)
        let cfg=WKSnapshotConfiguration()
        cfg.snapshotWidth=NSNumber(value:ProcessInfo.processInfo.environment["QA_ONLY"] == "tour" ? min(width,840) : width)
        let img=try await web.takeSnapshot(configuration:cfg)
        guard let data=img.tiffRepresentation, let rep=NSBitmapImageRep(data:data),let png=rep.representation(using:.png,properties:[:]) else{exit(4)}
        try png.write(to:URL(fileURLWithPath:(local ? "preview-":"device-")+key+"-"+String(width)+".png"))
    }
    func pagesShot(_ key:String)async throws{
        try await shot(key)
        for n in 1...3{
            let more=try await js("if(document.documentElement.scrollHeight<=innerHeight*n+40)return 'no';scrollTo(0,n*(innerHeight-60));await wait(120);return 'yes'",["n":n])
            if more != "yes"{break}
            try await shot(key+"-"+String(n+1))
        }
        try await js("scrollTo(0,0)")
    }
    func test() async throws{
        try await js(#"""
        await until(()=>!$('#login').hidden,'ready')
        """#)
        try await shot("login")
        try await js(#"""
        $('#password').value=pass;$('#login button').click()
        await until(()=>$('#lock').hidden&&$('#view .screen')&&!$('#view[aria-busy]'),'login')
        if(location.hash!=='#home'){click('#navigation [data-nav="home"]');await until(()=>$('.screen-home'),'home')}
        """#,["pass":secret])
        if ProcessInfo.processInfo.environment["QA_ONLY"] == "twin" {
            for key in ["home","lab"]{
                try await js("await go(page);await wait(600)",["page":key])
                try await check(key)
                try await pagesShot(key)
            }
            web.navigationDelegate=nil;web=nil;next();return
        }
        if ProcessInfo.processInfo.environment["QA_ONLY"] == "lab" {
            try await js("await go('legacy');await wait(350)")
            for (tab,key) in [("Сцены","lab-scenes"),("Редактор","lab-editor"),("Кольцо","lab-ring"),("Яркость и ночь","lab-night")]{
                try await js("byText('.tabs .key',tab).click();await wait(400);scrollTo(0,0)",["tab":tab])
                print(width,key,"selected",try await js("return $$('.tabs .key').filter(x=>x.getAttribute('aria-selected')==='true'||x.getAttribute('aria-pressed')==='true').map(x=>x.textContent.trim()).join()"))
                try await check(key)
                try await pagesShot(key)
            }
            web.navigationDelegate=nil;web=nil;next();return
        }
        if local && ProcessInfo.processInfo.environment["QA_ONLY"] == "tour" {
            try await js(#"""
            await go('studio');byText('.tabs .key','Темы').click()
            click('[data-theme="jc-drake"]');click('[data-event="speaking"]')
            click('[data-act="theme-use"]');await wait(750)
            window.sharedCaption=$('.twin-info').textContent
            must(sharedCaption.includes('Огненное дыхание'),'theme')
            """#)
            for key in ["studio","lab","home","servers","voice","modes","persona","routes","models","log","sound"]{
                try await js(#"""
                await go(page);await wait(400)
                if(page==='home'){
                    await until(()=>$('.twin-info').textContent.includes('Штатные часы'),'native-clock')
                    click('[data-act="follow"]');await wait(350)
                }
                if(['studio','home','lab'].includes(page))must($('.twin-info').textContent===sharedCaption,'shared-'+page)
                """#,["page":key])
                try await check(key)
                try await shot("tour-"+key)
            }
            try await js("await go('studio');if(localStorage.getItem('jc.studio.draft')){click('[data-act=\"save-studio\"]');await ok();await until(()=>!localStorage.getItem('jc.studio.draft'),'save-theme')}")
            try await js(#"""
            click('[data-event="timer"]');await wait(850)
            """#)
            try await check("timer")
            try await shot("tour-timer")
            for (tab,key) in [("Циферблат","clock"),("Галерея","gallery"),("Кольцо","ring"),("Кадры","frames"),("Дополнения","addons")]{
                try await js("byText('.tabs .key',tab).click();await wait(850);scrollTo(0,0)",["tab":tab])
                try await check(key)
                try await shot("tour-"+key)
            }
            web.navigationDelegate=nil;web=nil;next();return
        }
        if local && ProcessInfo.processInfo.environment["QA_ONLY"] == "studio-output" {
            try await js(#"""
            await go('studio');await until(()=>!$('[data-act="studio-show"]').disabled,'show-ready')
            byText('.tabs .key','Циферблат').click()
            const dial=$('[data-act="studio-clock"]')
            await until(()=>!dial.hidden&&!dial.disabled&&$('[data-act="studio-show"]').hidden,'clock-ready')
            must(dial.textContent==='Применить на Станции'&&dial.scrollWidth<=dial.clientWidth+1,'clock-button')
            dial.click()
            await until(()=>$('.studio-output').textContent.includes('Сайт можно закрыть'),'clock-applied')
            await go('home')
            await until(()=>$('.studio-twin .sim')?.textContent.includes('Живой циферблат'),'clock-follow')
            window.__listenConflict=true
            await until(()=>$('.studio-deck [role="alert"]:not([hidden])')?.textContent.includes('прошивки'),'listen-conflict')
            window.__listenConflict=false
            await until(()=>$('.studio-deck [role="alert"]')?.hidden,'listen-restored')
            window.__listening=true
            await until(()=>$('.studio-twin .sim')?.textContent.includes('Слушаю'),'sdk-overlay')
            must($('.studio-deck details').textContent.includes('Жду продолжения · индикатор SDK'),'sdk-journal')
            await until(()=>$('.studio-twin .twin-info').textContent.includes('Штатный индикатор'),'sdk-badge')
            window.__listening=false
            await until(()=>$('.studio-twin .sim')?.textContent.includes('Живой циферблат'),'clock-after-listening')
            await go('studio')
            await until(()=>!$('[data-act="studio-stop"]').disabled,'clock-active')
            click('[data-act="studio-stop"]')
            await until(()=>!$('[aria-busy=true]')&&!$('.studio-output').textContent.includes('Сайт можно закрыть'),'clock-stop')
            byText('.tabs .key','Темы').click()
            for(const [id,title] of [['cats','Котики'],['sora','Аниме'],['drake','Драконы'],['arcade','Игры']]){
              click('[data-theme="jc-'+id+'"]')
              must($$('[data-event]').length===11,'scene-count')
              const idle=byText('label','В ожидании').control
              idle.value='scene';idle.dispatchEvent(new Event('change'))
              await until(()=>!$('[data-act="studio-auto"]').hidden&&$('[data-act="studio-show"]').hidden,'whole-theme')
              click('[data-act="studio-auto"]')
              await until(()=>$('.studio-output').textContent.includes('Авто · '+title)&&!$('[aria-busy=true]'),'auto-'+id)
              await until(()=>$('.studio-output').textContent.includes('GIF слушания обновлены'),'listen-'+id)
              must(!localStorage.getItem('jc.studio.draft'),'theme-saved-'+id)
              must(/Ожидание|Ночной сон/.test($('.studio-deck details').textContent),'history')
            }
            await go('home');await go('studio')
            await until(()=>$('[data-theme="jc-arcade"][aria-pressed="true"]')&&$('.studio-output').textContent.includes('Авто · Игры'),'theme-reopened')
            click('[data-act="studio-stop"]');await until(()=>!$('.studio-output').textContent.includes('Авто ·'),'auto-stop')
            await until(()=>!$('[aria-busy=true]'),'ready')
            byText('.tabs .key','Галерея').click();await wait(300)
            click('[data-act="studio-show"]');await until(()=>$('.studio-output').textContent.includes('запросила GIF'),'show')
            click('[data-act="studio-stop"]');await until(()=>$('.studio-output').textContent.includes('возврат'),'stop')
            """#)
            try await check("studio-output")
            web.navigationDelegate=nil;web=nil;next();return
        }
        if ProcessInfo.processInfo.environment["QA_ONLY"] == "studio" {
            try await studio()
            print(width,"logout skipped")
            web.navigationDelegate=nil;web=nil;next();return
        }
        for key in ["home","lab","servers","voice","modes","persona","routes","models","log"]{
            try await js("await go(page);await wait(350)",["page":key])
            try await check(key)
            try await pagesShot(key)
        }
        if local{
            print(width,"raf",try await js(#"""
            const got=await new Promise(r=>{requestAnimationFrame(()=>r('fires'));setTimeout(()=>r('silent'),1500)})
            return got
            """#))
            print(width,"orbit",try await js(#"""
            await go('home')
            const c=$('.station-canvas');must(c,'canvas')
            const before=__frames
            const at=(t,x,y,id=1)=>c.dispatchEvent(new PointerEvent(t,{pointerId:id,clientX:x,clientY:y,bubbles:true}))
            at('pointerdown',300,300);for(let i=1;i<9;i++){at('pointermove',300-i*14,300+i*3);await wait(16)}at('pointerup',188,324)
            at('pointerdown',200,300,1);at('pointerdown',260,300,2);at('pointermove',180,300,1);at('pointermove',290,300,2);at('pointerup',180,300,1);at('pointerup',290,300,2)
            c.dispatchEvent(new WheelEvent('wheel',{deltaY:-60,ctrlKey:true,bubbles:true,cancelable:true}))
            await wait(500);if(!$('.twin-mode').textContent)must(__frames>before,'raf-orbit')
            if(!nogl)must(!$('[data-gl-error]')&&!$('.twin-mode').textContent,'shader '+($('[data-gl-error]')?.dataset.glError||''))
            return 'frames='+(__frames-before)+' mode='+($('.twin-mode').textContent||'webgl2')
            """#,["nogl":ProcessInfo.processInfo.environment["QA_NOGL"] != nil]))
            try await shot("orbit")
            print(width,"fps",try await js(#"""
            const c=$('.station-canvas'),gl=c.getContext('webgl2'),px=new Uint8Array(4)
            const at=(t,x,y)=>c.dispatchEvent(new PointerEvent(t,{pointerId:7,clientX:x,clientY:y,bubbles:true}))
            const next=()=>new Promise(r=>{requestAnimationFrame(()=>r(true));setTimeout(()=>r(false),300)})
            at('pointerdown',300,300)
            let n=0,x=300;const start=performance.now()
            while(performance.now()-start<3000){x=300+Math.sin(n/12)*90;at('pointermove',x,300);if(!await next())return 'rAF не идёт, замера нет';gl?.readPixels(0,0,1,1,gl.RGBA,gl.UNSIGNED_BYTE,px);n++}
            const seconds=(performance.now()-start)/1000
            at('pointerup',x,300)
            return (n/seconds).toFixed(1)+' canvas='+c.width+'x'+c.height+' dpr='+devicePixelRatio+(gl?' webgl2+readPixels':' 2d')
            """#))
            try await js("await go('legacy');click('.views [data-v=\"led\"]');click('.states [data-v=\"speaking\"]');await wait(900)")
            try await shot("view-led")
            try await js("click('.views [data-v=\"ring\"]');click('.states [data-v=\"listening\"]');await wait(900)")
            try await shot("view-ring")
            try await js("click('.views [data-v=\"front\"]');click('.states [data-v=\"error\"]');await wait(900);must($('.twin-info').textContent.length>10,'state-info')")
            try await shot("view-front")
            try await js(#"""
            click('.views [data-v="iso"]');click('.states [data-v="live"]')
            await go('legacy')
            byText('.tabs .key','Редактор').click()
            await until(()=>$('.editor-grid')&&$('.editor-grid').width>0,'editor')
            const c=$('.editor-grid'),r=c.getBoundingClientRect(),cell=r.width/25
            const at=(t,x,y)=>c.dispatchEvent(new PointerEvent(t,{pointerId:3,button:0,clientX:r.left+(x+.5)*cell,clientY:r.top+(y+.5)*cell,bubbles:true,cancelable:true}))
            must($$('.swab-key').length===4&&!$('.editor input[type="color"]'),'mono-palette')
            const swab=n=>click('.swab-key[data-k="c'+(n%$$('.swab-key').length)+'"]')
            swab(1);at('pointerdown',4,3);at('pointermove',12,11);at('pointerup',12,11)
            click('[data-act="tool-mirror"]');swab(2);at('pointerdown',3,13);at('pointermove',9,13);at('pointerup',9,13)
            c.focus();press(c,'ArrowDown');press(c,' ')
            press(c,'f');at('pointerdown',0,0);at('pointerup',0,0);press(c,'z',{ctrlKey:true});press(c,'p')
            for(let i=0;i<3;i++){click('[data-act="frame-copy"]');swab(3+i);at('pointerdown',12,1+i);at('pointerup',12,1+i)}
            must($$('.frames [data-frame]').length===4,'four-frames')
            must($('[data-act="frame-copy"]').disabled,'frame-limit')
            const draft=localStorage.getItem('jc.lab.draft');must(draft&&JSON.parse(draft).config.display.custom_bitmap.frames.length===4,'draft-stored')
            const text=$('.editor textarea');text.value='{"fps":99';click('[data-act="import"]')
            must($('.editor .error').textContent.includes('отклонён'),'bad-import-message')
            must(localStorage.getItem('jc.lab.draft')===draft,'bad-import-keeps-draft')
            click('[data-act="export"]');must(JSON.parse(text.value).frames.length===4,'export')
            click('[data-act="import"]');click('[data-act="undo"]');click('[data-act="redo"]')
            await wait(700)
            """#)
            try await check("editor")
            try await pagesShot("editor")
            await reload()
            try await js(#"""
            await until(()=>$('.screen-lab')&&!$('#view[aria-busy]'),'reload-lab')
            byText('.tabs .key','Редактор').click()
            await until(()=>$$('.frames [data-frame]').length===4,'draft-after-reload')
            byText('.tabs .key','Яркость и ночь').click()
            const times=$$('.tab-body input[data-time]');must(times.length===2,'times')
            const type=(el,v)=>{el.value=v;el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}))}
            type(times[1],'2315');must(times[1].value==='23:15','time-colon');type(times[1],'930');must(times[1].value==='09:30','time-pad')
            type(times[1],'25:00');click('[data-act="save-display"]')
            await until(()=>!$('#toast').hidden&&$('#toast').textContent.includes('ЧЧ:ММ'),'bad-time');$('#toast').hidden=true
            times[1].value=times[0].value;times[1].dispatchEvent(new Event('input',{bubbles:true}))
            click('[data-act="save-display"]')
            await until(()=>!$('#toast').hidden&&$('#toast').classList.contains('bad'),'bad-schedule')
            must(JSON.parse(localStorage.getItem('jc.lab.draft')).config.display.custom_bitmap.frames.length===4,'bad-input-keeps-draft')
            times[1].value=times[0].value==='07:00'?'08:00':'07:00';times[1].dispatchEvent(new Event('input',{bubbles:true}))
            byText('.tabs .key','Кольцо').click();click('.ring-state[data-state="thinking"]')
            await wait(500)
            """#)
            try await check("ring-tab")
            try await shot("ring-tab")
            try await js("byText('.tabs .key','Сцены').click();await wait(500)")
            try await js("click('[data-act=\"save-display\"]');await ok();await until(()=>!$('#toast').hidden&&$('#toast').textContent.includes('Настройка сохранена'),'save-display');must(!localStorage.getItem('jc.lab.draft'),'draft-cleared')")
            print(width,"editor","frames=4 reload=kept bad_import=kept bad_schedule=kept saved=ok")
            try await js(#"""
            await go('modes')
            const sw=byText('.switch-label','Гостевой режим').closest('.switch-row').querySelector('input'),prev=sw.checked
            sw.click();click('[data-act="save-options"]');await ok()
            await until(()=>!$('#toast').hidden&&$('#toast').textContent.includes('Применено'),'save-options')
            await go('routes')
            $('.sandbox input').value='какая температура на улице';$('.sandbox button').click()
            await until(()=>$('.dry-result').textContent.includes('Вызовов API'),'dry')
            const rx=$('textarea[data-rule="2"]');rx.closest('details').open=true;rx.value='(';rx.dispatchEvent(new Event('input',{bubbles:true}))
            window.__expect=1
            click('[data-act="save-rules"]');await ok()
            await until(()=>!$('#toast').hidden&&$('#toast').classList.contains('bad'),'invalid-rx')
            window.__expect=0
            must(rx.value==='(','rx-kept')
            click('#navigation [data-nav="voice"]');await ok()
            await until(()=>$('.screen-voice')&&!$('#view[aria-busy]'),'discard')
            click('[data-act="speaker"]');await wait(80);must($('[data-act="speaker"]').classList.contains('armed'),'armed');must(!$('#dialog').open,'single-press')
            click('[data-act="speaker"]');await until(()=>$('#dialog').open,'second');must($('#ok').disabled,'ack-required');$('#dialog').close();await wait(150)
            await go('log')
            const tops=new Set($$('.filters .key').map(b=>Math.round(b.getBoundingClientRect().top)));must(tops.size===1,'filters-one-row')
            byText('.filters .key','Отказы').click();await wait(60)
            must($$('.filters .key').every(b=>b.scrollWidth<=b.clientWidth+1),'filters-words')
            click('[data-act="restore"]');await until(()=>$('#dialog').open&&$('.compare'),'compare');$('#dialog').close();await wait(150)
            """#)
            print(width,"actions","guest=saved dry=ok invalid_rx=kept speaker=double filters=one_row compare=ok")
            try await js("click('[data-act=\"restore\"]');await until(()=>$('#dialog').open&&$('.compare'),'compare')")
            try await shot("compare")
            try await js("must($('#dialog').scrollTop===0,'dialog-top');must($('.change-list')&&!$('#dialog details').open,'summary-first')")
            try await js("$('#dialog').close();await wait(150)")
            print(width,"keys",try await js(#"""
            await go('home');document.activeElement?.blur()
            press(document.body,'4');await until(()=>$('.screen-voice')&&!$('#view[aria-busy]'),'digit')
            press(document.body,'9');await until(()=>$('.screen-log')&&!$('#view[aria-busy]'),'digit9')
            const list=$$('#shell a[href],#shell button,#shell input,#shell select,#shell textarea').filter(e=>e.offsetParent&&!e.disabled)
            must(list.every(e=>e.tabIndex>=0),'tabbable')
            return 'digits=ok focusable='+list.length
            """#))
            print(width,"extra",try await js(#"""
            window.__notice='Режим изменён в роутере, но мост не переключён. Перезапустите мост.'
            await go('modes');click('[data-act="mode-night"]');await ok()
            await until(()=>!$('#notice').hidden&&$('#notice').textContent.includes('мост не переключён')&&!$('#view[aria-busy]'),'mode-notice')
            must(!$('#toast').textContent.includes('Режим подтверждён')||$('#toast').hidden,'no-false-success')
            await go('log');must(!$('#notice').hidden,'notice-stays');click('#notice button');must($('#notice').hidden,'notice-close');window.__notice=''
            window.__speech=true;await go('home');await go('log');byText('.filters .key','Все').click();await wait(80)
            const flags=$('.journal').textContent
            must(flags.includes('фраза: оборвано')&&flags.includes('перебивание: да')&&flags.includes('задержек подачи: 0'),'speech-journal '+[...$$('.journal .flags')].map(x=>x.textContent).join('|').slice(0,150))
            await go('voice');await until(()=>$('.data tr.sub'),'speech-voice');must($('.data tr.sub').textContent.includes('фраза:'),'speech-voice-text');window.__speech=false
            window.__tools={configured:true,home_assistant:{enabled:true,ok:false,latency_ms:null},notes:{enabled:true,notes:1,shopping:0,reminders:2},mcp:{enabled:true,servers:[{name:'a',ok:false},{name:'b',ok:false,latency_ms:0},'c']},servers:{enabled:false},pin:{}}
            await go('routes');await until(()=>$('.tool-grid'),'tools')
            const tools=$('.tool-grid').textContent
            must(tools.includes('ещё не проверялся')&&tools.includes('не отвечает')&&tools.includes('нет данных')&&tools.includes('только попадают в брифинг'),'tools-null');window.__tools=null
            window.__reduced=true;await go('home');await wait(1800);const frames=__frames;await wait(2200);must(__frames===frames,'reduced-raf');window.__reduced=false
            return 'notice=sticky speech=shown tools_null=ok reduced_motion_raf=0'
            """#))
            print(width,"history",try await js(#"""
            await go('servers');await go('log')
            history.back();await until(()=>location.hash==='#servers'&&$('.screen-servers')&&!$('#view[aria-busy]'),'back')
            history.forward();await until(()=>location.hash==='#log'&&$('.screen-log')&&!$('#view[aria-busy]'),'forward')
            click('[data-act="restore"]');await until(()=>$('#dialog').open,'confirm')
            history.back();await until(()=>!$('#dialog').open,'back-closes');await wait(300);must(location.hash==='#log'&&$('.screen-log'),'back-stays')
            press(document.body,'1');await until(()=>$('.screen-home')&&!$('#view[aria-busy]'),'digit1')
            click('#navigation [data-nav="routes"]');await until(()=>$('.screen-routes')&&!$('#view[aria-busy]'),'routes')
            const field=$('.sandbox input');field.focus();press(field,'1');await wait(200);must(location.hash==='#routes','digit-in-input')
            await go('log');click('[data-act="restore"]');await until(()=>$('#dialog').open,'confirm')
            press(document.body,'1');await wait(200);must(location.hash==='#log','digit-in-dialog')
            const seen=new Set()
            for(let i=0;i<8;i++){press(document.activeElement,'Tab');must($('#dialog').contains(document.activeElement),'tab-trap');seen.add(document.activeElement)}
            must(seen.size>=2,'tab-cycle');$('#dialog').close();await wait(150)
            return 'back=ok forward=ok back_in_dialog=closes digits_blocked=input,dialog tab=trapped'
            """#))
            try await js("await go('log');const b=$('[data-act=\"restore\"]');b.focus();b.click();await until(()=>$('#dialog').open,'confirm');await wait(100)")
            native(48,"\t");native(48,"\t");native(48,"\t")
            try await Task.sleep(nanoseconds:200_000_000)
            let trapped=try await js("return $('#dialog').contains(document.activeElement)?'inside':'outside'")
            native(53,"\u{1b}")
            try await Task.sleep(nanoseconds:400_000_000)
            let escaped=try await js("return ($('#dialog').open?'open':'closed')+' focus='+(document.activeElement===$('[data-act=\"restore\"]')?'returned':document.activeElement.tagName)")
            print(width,"native keys tab="+trapped,"esc="+escaped)
            try await js("if($('#dialog').open)$('#dialog').close();await wait(150)")
            print(width,"contexts",try await js(#"""
            const hop=async s=>{click('#navigation [data-nav="'+s+'"]');await until(()=>$('.screen-'+s)&&!$('#view[aria-busy]'),'hop-'+s);await wait(120)}
            let most=0
            for(let i=0;i<20;i++){await hop(i%2?'lab':'home');most=Math.max(most,__gls.filter(g=>!g.isContextLost()).length)}
            await hop('servers');await wait(100)
            const left=__gls.filter(g=>!g.isContextLost()).length
            must(most<=1&&left===0,'contexts '+most+' '+left)
            return 'hops=20 created='+__gls.length+' live_max='+most+' after_leave='+left
            """#))
            print(width,"offscreen",try await js(#"""
            await go('legacy');click('.states [data-v="speaking"]');await wait(900)
            const before=__frames;await wait(600);const running=__frames-before
            scrollTo(0,document.documentElement.scrollHeight);await wait(200)
            let how='scroll'
            if($('#view .stage').getBoundingClientRect().bottom>0){how='shift';$('#view .stage').style.transform='translateY(-4000px)'}
            await wait(300);const at=__frames;await wait(1500);const off=__frames-at
            $('#view .stage').style.transform='';scrollTo(0,0);await wait(700)
            must(off===0,'offscreen-raf '+off);must(nogl||running===0||__frames>at,'onscreen-resume')
            click('.states [data-v="live"]')
            return how+' raf_onscreen='+running+' raf_offscreen=0 raf_back='+(__frames-at)
            """#,["nogl":ProcessInfo.processInfo.environment["QA_NOGL"] != nil]))
            print(width,"pause",try await js(#"""
            await go('home');await wait(600)
            __show(false);await wait(150);const calls=__calls,frames=__frames
            await wait(5300);must(__calls===calls,'paused-fetch');must(__frames===frames,'paused-raf')
            __show(true);await until(()=>__calls>calls,'resumed')
            return 'hidden_fetch=0 hidden_raf=0 resumed=1'
            """#))
        }
        if width<600{
            for key in ["home","lab","editor","servers","modes","log","routes"]{
                print(width,"touch",key,try await js(#"""
                await go(page==='editor'?'legacy':page)
                if(page==='editor'){byText('.tabs .key','Редактор').click();await wait(200)}
                const changed=[]
                for(const sheet of document.styleSheets)for(const rule of sheet.cssRules)if(rule.media&&rule.media.mediaText.includes('pointer')){changed.push([rule,rule.media.mediaText]);rule.media.mediaText='all'}
                must(changed.length,'coarse-rule')
                const bad=$$('#shell button,#shell input:not([type=checkbox]),#shell select,#shell summary').filter(e=>{const r=e.getBoundingClientRect();return e.offsetParent&&r.height&&r.height<43.5&&!e.closest('.sr-only')}).map(e=>(e.textContent.trim()||e.getAttribute('aria-label')||e.tagName).slice(0,20)+'='+Math.round(e.getBoundingClientRect().height))
                for(const [rule,text] of changed)rule.media.mediaText=text
                return bad.length?'small '+bad.slice(0,6).join(', '):'targets>=44'
                """#,["page":key]))
            }
        }
        try await studio()
        try await check("end")
        try await js("click('#logout');await until(()=>!$('#lock').hidden,'logout')")
        print(width,"logout ok")
        web.navigationDelegate=nil;web=nil;next()
    }
    func studio() async throws{
        try await js("await go('studio');await wait(700)")
        try await check("studio")
        try await pagesShot("studio-face")
        print(width,"camera",try await js(#"""
        const c=$('.station-canvas'),at=(t,x,y,time)=>c.dispatchEvent(new PointerEvent(t,{pointerId:1,button:0,clientX:x,clientY:y,bubbles:true}))
        const before=__frames,t0=performance.now();await wait(1000);const fps=(__frames-before)/(performance.now()-t0)*1000
        for(const v of ['ring','iso','back','led','front']){click('.views [data-v="'+v+'"]');await wait(60)}
        at('pointerdown',200,200);for(let i=1;i<=10;i++){at('pointermove',200+i*10,200-i*14);await wait(16)}at('pointerup',300,60)
        await wait(400);press(c,'ArrowUp');press(c,'+');c.dispatchEvent(new MouseEvent('dblclick',{bubbles:true}));must($('.views [data-v="front"]').getAttribute('aria-pressed')==='true','reset-view')
        const action=getComputedStyle(c).touchAction;if($('[data-act="hold"]')){click('[data-act="hold"]');must(getComputedStyle(c).touchAction==='none','hold');click('[data-act="hold"]')}
        must(action==='pan-y','touch-action '+action)
        __show(false);await wait(120);const h=__frames;await wait(900);must(__frames===h,'hidden-raf');__show(true);await wait(300);must(__frames>h,'resume-raf')
        click('[data-act="play"]');await wait(1500);const p=__frames;await wait(600);must(__frames-p<4,'paused-raf '+(__frames-p));click('[data-act="play"]')
        return 'fps='+fps.toFixed(0)+' touch='+action+' hidden_raf=0 paused_raf='+(__frames-p<4?0:1)
        """#))
        for view in ["ring","iso","back","led"]{
            try await js("click('.views [data-v=\"'+v+'\"]');await wait(900)",["v":view])
            try await shot("studio-"+view)
        }
        try await js(#"""
        const c=$('.station-canvas'),at=(t,x,y)=>c.dispatchEvent(new PointerEvent(t,{pointerId:1,button:0,clientX:x,clientY:y,bubbles:true}))
        click('.views [data-v="iso"]');await wait(500);at('pointerdown',200,300);for(let i=1;i<=12;i++){at('pointermove',200+i*4,300-i*9);await wait(16)}await wait(120);at('pointerup',248,192);await wait(700)
        """#)
        try await shot("studio-below")
        try await js(#"""
        click('.views [data-v="front"]');byText('.tabs .key','Галерея').click();await wait(200);click('[data-scene="weather/storm"]');await wait(1200)
        """#)
        try await check("studio-weather")
        try await pagesShot("studio-weather")
        try await js(#"""
        byText('.tab-body .seg .key','Музыка').click();await wait(200);click('[data-scene="music/bars"]');click('[data-act="react"]');await wait(1500)
        must($('.twin-info').textContent.includes('Полос')||$('.twin-info').textContent.length>20,'music-caption')
        """#)
        try await check("studio-music")
        try await pagesShot("studio-music")
        try await js("byText('.tab-body .seg .key','Джарвис').click();await wait(900)")
        try await pagesShot("studio-jarvis")
        try await js(#"""
        byText('.tabs .key','Кольцо').click();await wait(200);click('[data-state="listening"]');await wait(1100)
        """#)
        try await check("studio-ring")
        try await pagesShot("studio-ringtab")
        print(width,"ring",try await js(#"""
        const pick=$$('.tab-body select').find(s=>[...s.options].some(o=>o.value==='countdown_ring'));must(pick.options.length===11,'patterns')
        const n=$('.tab-body .stepper input[type=number]');n.value='37';n.dispatchEvent(new Event('input',{bubbles:true}))
        $$('.tab-body .stepper-k .key').find(b=>b.textContent==='+1').click();await wait(250)
        const d=JSON.parse(localStorage.getItem('jc.studio.draft'));must(d.config.states.listening.ring.brightness===38,'step-one '+d.config.states.listening.ring.brightness)
        return 'patterns=11 brightness=37+1=38'
        """#))
        print(width,"frames",try await js(#"""
        byText('.tabs .key','Кадры').click();await wait(400)
        const c=$('.editor-grid'),r=c.getBoundingClientRect(),q=r.width/25,at=(t,x,y)=>c.dispatchEvent(new PointerEvent(t,{pointerId:3,button:0,clientX:r.left+(x+.5)*q,clientY:r.top+(y+.5)*q,bubbles:true,cancelable:true}))
        click('.tools [aria-label="Градиент"]');at('pointerdown',0,0);at('pointermove',12,8);at('pointermove',24,15);at('pointerup',24,15);await wait(100)
        byText('.tab-body .key','Новый кадр').click();click('.tools [aria-label="Карандаш"]');byText('.swab-key span','50').parentElement.click()
        at('pointerdown',3,3);at('pointermove',20,12);at('pointerup',20,12);await wait(250)
        const d=JSON.parse(localStorage.getItem('jc.studio.draft')).config.frames;must(d.items.length===2,'two-frames')
        const a=[...atob(d.items[0])].map(x=>x.charCodeAt(0)),b=[...atob(d.items[1])].map(x=>x.charCodeAt(0)),levels=new Set(a)
        must(a[0]===0&&a[399]===100&&levels.size>30,'gradient '+levels.size);must(b[3*25+3]===50,'half')
        const area=$('.tab-body textarea');area.closest('details').open=true;area.value='{"format":"jarvis-frames","version":1,"fps":5,"fade":0,"frames":[[[101]]]}';byText('.tab-body .key','Применить').click()
        must($('.tab-body .error').textContent&&JSON.parse(localStorage.getItem('jc.studio.draft')).config.frames.items.length===2,'bad-import')
        byText('.tab-body .key','Показать').click();const text=area.value;byText('.tab-body .key','Применить').click();await wait(250)
        const again=JSON.parse(localStorage.getItem('jc.studio.draft')).config.frames;must(again.items.join()===d.items.join(),'roundtrip')
        area.closest('details').open=false
        return 'frames=2 levels='+levels.size+' roundtrip=1 bad_import=rejected'
        """#))
        try await check("studio-frames")
        try await pagesShot("studio-frames")
        print(width,"addon",try await js(#"""
        byText('.tabs .key','Дополнения').click();await wait(300)
        const area=$('.tab-body textarea');window.__expect=1
        area.value='{"format":"jarvis-pack","version":1,"id":"qa","title":"Проверка","scenes":[{"id":"a","title":"А","group":"own","speed":50,"brightness":80,"layers":[{"type":"script","code":"alert(1)"}]}]}'
        click('[data-act="pack-add"]');await until(()=>$('.tab-body .error').textContent.includes('type'),'bad-pack');const why=$('.tab-body .error').textContent
        window.__expect=0
        area.value='{"format":"jarvis-pack","version":1,"id":"qa","title":"Проверка","scenes":[{"id":"rings","title":"Круги","group":"own","speed":50,"brightness":80,"layers":[{"type":"ripple","x":12.5,"y":8,"r":12,"ms":2600,"count":3}]}]}'
        await until(()=>!$('[aria-busy=true]'),'idle');click('[data-act="pack-add"]');await ok();await until(()=>$$('.pack-list li').length===9,'added')
        byText('.tabs .key','Галерея').click();await wait(150);byText('.tab-body .seg .key','Дополнения').click();await wait(500);must($('[data-scene="qa/rings"]'),'own-card');click('[data-scene="qa/rings"]');await wait(600)
        return 'rejected: '+why
        """#))
        try await shot("studio-own")
        print(width,"save",try await js(#"""
        byText('.tabs .key','Дополнения').click();await wait(200)
        click('[data-act="save-studio"]');await ok();await until(()=>$('#toast').textContent.includes('Студия сохранена'),'saved');must(!localStorage.getItem('jc.studio.draft'),'draft-cleared');return 'ok'
        """#))
        try await check("studio-addons")
        try await pagesShot("studio-addons")
        try await js("await go('sound');await wait(800)")
        try await check("sound")
        try await pagesShot("sound")
        print(width,"volume",try await js(#"""
        const n=$('.vol input[type=number]'),r=$('.vol input[type=range]'),k=t=>$$('.vol .stepper-k .key').find(b=>b.textContent===t)
        must(r.min==='0'&&r.max==='100'&&r.step==='1','range')
        k('+1').click();must(n.value==='38','plus');k('−1').click();k('−1').click();must(n.value==='36','minus');k('+5').click();must(n.value==='41','five')
        for(let v=0;v<=100;v++){r.value=v;r.dispatchEvent(new Event('input',{bubbles:true}));must(n.value===String(v),'step '+v)}
        n.value='37';n.dispatchEvent(new Event('input',{bubbles:true}));await wait(900);must($('.vol-track i').style.width==='37%','ramp '+$('.vol-track i').style.width)
        byText('.seg .key','Ровная').click();await wait(200);const even=$('.vol-fact').textContent
        const s=$('.vol-side input');s.click();await ok();await until(()=>$('.vol-side').textContent.includes('Управляет Станцией'),'real');must(n.value==='42','takes-station '+n.value)
        k('+1').click();await until(()=>$('.vol-side').textContent.includes('43 из 100'),'sent');$('.vol-side input').click();await wait(200)
        return 'steps=101 '+even.replace(/\s+/g,' ')
        """#))
        try await shot("sound-even")
        try await js(#"""
        click('[data-act="save-audio"]');await ok();await until(()=>$('#toast').textContent.includes('громкость сохранена'),'audio-saved')
        """#)
        if width<600{
            for key in ["studio","sound"]{
                print(width,"touch",key,try await js(#"""
                await go(page);await wait(200)
                const small=[],changed=[]
                for(const sheet of document.styleSheets)for(const rule of sheet.cssRules)if(rule.media&&rule.media.mediaText.includes('pointer')){changed.push([rule,rule.media.mediaText]);rule.media.mediaText='all'}
                for(const t of page==='studio'?['Циферблат','Галерея','Кольцо','Кадры','Дополнения']:['']){
                 if(t){byText('.tabs .key',t).click();await wait(200)}
                 for(const e of $$('#shell button,#shell input:not([type=checkbox]),#shell select,#shell summary')){const r=e.getBoundingClientRect();if(e.offsetParent&&r.height&&r.height<43.5&&!e.closest('.sr-only'))small.push(t+':'+(e.textContent.trim()||e.getAttribute('aria-label')||e.tagName).slice(0,20)+'='+Math.round(r.height))}
                }
                for(const [rule,text] of changed)rule.media.mediaText=text
                return small.length?'small '+small.slice(0,8).join(', '):'targets>=44'
                """#,["page":key]))
            }
        }
    }
}
