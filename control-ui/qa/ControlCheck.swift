import Cocoa
import WebKit

@main struct CheckControl {
    @MainActor static var agent: ControlAgent?
    @MainActor static func main(){
        let app=NSApplication.shared
        app.setActivationPolicy(.prohibited)
        let a=ControlAgent()
        agent=a
        a.next()
        DispatchQueue.main.asyncAfter(deadline:.now()+155){print("timeout");exit(21)}
        app.run()
    }
}
@MainActor final class ControlAgent: NSObject, WKNavigationDelegate {
    let addr=CommandLine.arguments[1]
    let local=CommandLine.arguments[2]=="fixture"
    let first=CommandLine.arguments.count>3 ? Int(CommandLine.arguments[3]) : nil
    let secret=String(decoding:FileHandle.standardInput.readDataToEndOfFile(),as:UTF8.self)
    var pages:[(Int,Int)]=[(1440,1040),(375,812)]
    var web:WKWebView!
    var width=0
    var errs=0
    func next(){
        if pages.isEmpty{print("WebKit done error_count=\(errs)");exit(errs==0 ? 0:1)}
        let (w,h)=pages.removeFirst()
        if let only=first, only != w {next();return}
        width=w
        let config=WKWebViewConfiguration()
        config.websiteDataStore=WKWebsiteDataStore.nonPersistent()
        config.userContentController.addUserScript(WKUserScript(source:#"""
        window.__calls=0;window.__errors=0;
        window.addEventListener("error",e=>{window.__errors++})
        let originalFetch=window.fetch
        window.fetch=function(...a){window.__calls++;return originalFetch.apply(this,a)}
        """#,injectionTime:.atDocumentStart,forMainFrameOnly:true))
        web=WKWebView(frame:NSRect(x:0,y:0,width:w,height:h),configuration:config)
        web.navigationDelegate=self
        guard addr.hasPrefix("127.0.0.1:"),let url=URL(string:"http://"+addr+"/") else {exit(80)}
        web.load(URLRequest(url:url))
    }
    func webView(_ w:WKWebView,didFail navigation:WKNavigation!,withError error:any Error){print("FAIL nav");exit(2)}
    func webView(_ w:WKWebView,didFinish navigation:WKNavigation!){
        Task{@MainActor in
            do{ try await self.test() }
            catch { let e=error as NSError;let inner=e.userInfo["WKJavaScriptExceptionMessage"] as? String ?? String(describing:e.userInfo["WKJavaScriptExceptionDetails"] != nil)
                let safe=inner.range(of:"QC-[a-z0-9.-]+",options:.regularExpression).map{String(inner[$0])} ?? "check"
                print("FAIL",self.width,e.domain,e.code,safe)
                exit(5)
            }
        }
    }
    func js(_ code:String,_ fields:[String:Any]=[:])async throws->String{
        let common = #"""
        const $=q=>document.querySelector(q)
        const click=q=>{if(!$(q))throw Error("QC-selector"); $(q).click()}
        const wait=n=>new Promise(r=>setTimeout(r,n));
        const until=async (fn,why)=>{for(let i=0;i<155;i++){if(fn())return;await wait(60)}throw Error("QC-"+why)};
        const must=(b,why)=>{if(!b)throw Error("QC-"+why)};
        const action=s=>click('[data-action="'+s+'"]');
        const go=async s=>{action('nav:'+s);await until(()=>location.hash==='#'+s&&!$('#view[aria-busy]')&&$('#view').children.length,'load-'+s);must(!$('#retry'),'retry-'+s);await wait(85)};
        """#
        return try await withCheckedThrowingContinuation { continuation in
            web.callAsyncJavaScript(common+"\n"+code,arguments:fields,in:nil,in:.page) { outcome in
             switch outcome{
             case .success(let x):continuation.resume(returning:(x as? String) ?? "PASS")
             case .failure(let e):continuation.resume(throwing:e)
             }
            }
        }
    }
    func test() async throws{
        print(width,"login",try await js(#"""
        await until(()=>!$('#login').hidden,'ready');
        $('#password').value=pass;$('#login button').click();
        await until(()=>$('#lock').hidden&&$('.node')&&!$('#view[aria-busy]'),'login')
        must(window.__errors===0,'page-error')
        await Promise.all([...document.images].map(q=>q.decode().catch(()=>false)));
        must($('.node img').naturalWidth>0,'svg')
        return 'ok'
        """#,["pass":secret]))
        if !local {
            _ = try await js(#"""
            Object.defineProperty(document,"visibilityState",{value:'visible',configurable:true});document.dispatchEvent(new Event("visibilitychange"))
            await until(()=>!$('.node .meter .number').textContent.includes('—'),'cpu')
            """#)
        }
        for key in ["home","tune","persona","route","voice","budget","journal","backups"]{
            if key != "home" { _=try await js("await go(page)",["page":key]) }
            let value = try await js(#"""
             await wait(75)
             const overflow=[...document.querySelectorAll('#view article,#view button,#view .field, .top, .table')].filter(b=>b.getBoundingClientRect().right>innerWidth+2||b.getBoundingClientRect().left< -2)
             return [document.documentElement.scrollWidth-innerWidth,overflow.length,window.__errors,document.querySelectorAll('#view details').length].join('/')
             """#)
            if !value.hasPrefix("0/0/0/"){errs+=1}
            print(width,key,value)
            if local || key=="home"{try await shot(key)}
            if key=="route" {
                _=try await js(#"""
                 must(document.querySelectorAll('details').length===12,'rule-count')
                 $('#phrase').value='какая температура на улице'
                 $('#sandbox button').click()
                 await until(()=>$('#strategy').innerText.includes('yandex_services'),'dry')
                 must($('#strategy').innerText.includes('API · 0'),'cost')
                 """#)
                if local{
                    print(width,"validation",try await js(#"""
                    let x=$('#rx2');x.value='(';x.dispatchEvent(new Event('input',{bubbles:true}))
                    action('save:rules');await until(()=>$('#dialog').open,'confirm')
                    $('#ok').click()
                    await until(()=>!$('#toast').hidden&&$('#toast').classList.contains('bad'),'invalid-rx')
                    must(x.value==='(','persist')
                    action('nav:voice');await until(()=>$('#dialog').open,'guard');$('#ok').click()
                    await until(()=>location.hash==='#voice'&&$('#say')&&!$('#view[aria-busy]'),'discard')
                    """#))
                }
            }
            if key=="tune" && local{
                print(width,"save",try await js(#"""
                 const prev=$('#guest').checked;$('#guest').click();action('save:options');await until(()=>$('#dialog').open,'confirm')
                 $('#ok').click();await until(()=>!$('#toast').hidden&&$('#toast').innerText.includes('Применено'),'save-guest')
                 must($('#guest').checked!==prev,'guest')
                 await wait(155)
                 """#))
            }
            if key=="backups" && local{
                _=try await js(#"""
                click('[data-id]');await until(()=>$('#dialog').open,'diff')
                must($('#details').textContent.includes('SHA-256'),'hash')
                $('#dialog').close()
                """#)
            }
        }
        if local&&width>1000{
            print("pause",try await js(#"""
            await go('home')
            const show=v=>{Object.defineProperty(document,"visibilityState",{value:v,configurable:true});document.dispatchEvent(new Event("visibilitychange"))}
            show('visible');await wait(120);show('hidden');const before=__calls
            await wait(5450);must(__calls===before,'paused')
            show('visible');await until(()=>__calls>before,'resumed');return "hidden=0 resumed=1"
            """#))
        }
        print(width,"logout",try await js("click('#logout');await until(()=>!$('#lock').hidden,'logout')"))
        web.navigationDelegate=nil;web=nil;next()
    }
    func shot(_ key:String)async throws{
        let cfg=WKSnapshotConfiguration()
        cfg.snapshotWidth=NSNumber(value:Double(width)/2.0)
        let img=try await web.takeSnapshot(configuration:cfg)
        guard let data=img.tiffRepresentation, let rep=NSBitmapImageRep(data:data),let png=rep.representation(using:.png,properties:[:]) else{exit(4)}
        let target=(local ? "preview-":"device-")+key+"-"+String(width)+".png"
        try png.write(to:URL(fileURLWithPath:target))
    }
}

