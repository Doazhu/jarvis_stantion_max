import base64,copy,getpass,http.client,json,re,sys,time

ADDR='127.0.0.1:18181'
RULES=[('стоп',0),('подумай, который сейчас час',1),('который сейчас час',2),('продолжи в spotify',3),('продолжи',4),('слышь, привет',5),
       ('повтори за мной доброе утро',6),('включи блютуз',7),('включи ютуб',8),('подскажи, как сварить суп',9),('какая температура в спальне',10),('кто такой диджей',11)]
FLAGS=('guest','night','speech','greeting','pronunciation','macros')
KEEP=7
BANNED=re.compile(r'redmi|телефон|смартфон|phone\b',re.I)
SPANS={'1h':120,'24h':144}
WAITS=('Нужен новый роутер','Нужен новый агент Станции')

class Panel:
    def __init__(self,addr=ADDR):
        self.addr=addr;self.cookie='';self.csrf=''
    def http(self,method,path,body=None):
        c=http.client.HTTPConnection(self.addr,timeout=80)
        h={'Host':self.addr}
        if self.cookie:h['Cookie']=self.cookie
        data=None
        if method=='POST':
            h.update({'Origin':'http://'+self.addr,'Content-Type':'application/json','X-Jarvis-CSRF':self.csrf})
            data=json.dumps(body).encode()
        try:
            c.request(method,path,data,h);r=c.getresponse();b=r.read()
        finally:c.close()
        s=r.getheader('Set-Cookie')
        if s:self.cookie=s.split(';')[0]
        return r.status,r.getheader('Content-Type') or '',b
    def login(self,password):
        self.csrf=json.loads(self.http('GET','/api/session')[2])['csrf']
        s,_,b=self.http('POST','/api/login',{'password':password})
        if s!=200:return s,json.loads(b).get('error','')
        self.csrf=json.loads(b)['csrf']
        return s,''
    def run(self,op,**k):return self.http('POST','/api/run',{'op':op,**k})
    def get(self,path):return self.http('GET','/api/'+path)
    def preview(self,state):return self.http('POST','/api/display/preview-state',{'state':state})

class Report:
    def __init__(self):self.bad=0
    def line(self,name,ok,text=''):
        self.bad+=not ok
        print(('ok   ' if ok else 'FAIL ')+name+(' | '+text if text else ''),flush=True)

def blank(v,p=''):
    if isinstance(v,dict):
        for k,x in v.items():yield from blank(x,p+'.'+k if p else k)
    elif v is None or v=='' or v==-1:yield p

def size(x):
    try:return len(base64.b64decode((x or {}).get('data') or '',validate=True))
    except ValueError:return -1

def series(v):
    if isinstance(v,list):yield v
    elif isinstance(v,dict):
        for x in v.values():yield from series(x)

def words(b):return sorted({m.group().lower() for m in BANNED.finditer(b.decode('utf-8','replace'))})

def drawn(f):return size(f.get('screen'))==1200 and size(f.get('ring'))==72

def main(argv):
    p=Panel();r=Report()
    s,e=p.login(getpass.getpass('Пароль панели: '))
    r.line('login',s==200,'%d %s'%(s,e))
    if s!=200:return 1
    def ask(op,label=None,**k):return tell(p.run,op,**k)
    def tell(call,*a,**k):
        t=time.monotonic();s,ct,b=call(*a,**k);ms=round((time.monotonic()-t)*1000)
        d=None;why=''
        if ct.startswith('application/json'):
            j=json.loads(b);d=j.get('data');why=j.get('error','')
        ok=s==200 and (ct=='audio/wav' or d not in (None,{},''))
        return ok,'%d %dms %db %s'%(s,ms,len(b),why),d,b
    found=set()
    def show(path):
        ok,t,d,b=tell(p.get,path);found.update(words(b));return ok,t,d or {}
    ok,t,board,b=ask('board');board=board or {};found.update(words(b))
    st,tts,nodes=board.get('station') or {},board.get('tts') or {},board.get('nodes') or []
    r.line('board',ok and board.get('online') is True and bool(nodes) and not board.get('nodes_error'),t+' nodes=%d %s'%(len(nodes),board.get('nodes_error') or ''))
    for x in nodes:
        sv=x.get('services') or []
        good=x.get('status') in ('online','degraded') and (bool(sv) or x.get('probe')=='http')
        r.line('node '+str(x.get('id')),good,'status=%s reason=%s %s'%(x.get('status'),x.get('reason') or '-',' '.join('%s=%s/%s'%(v.get('id'),v.get('pid'),v.get('health')) for v in sv)))
        m=x.get('metrics') or {}
        if x.get('probe') in ('local','link'):r.line('cpu '+str(x.get('id')),m.get('cpu_pct') is not None,'cpu=%s rx=%s tx=%s'%tuple(m.get(k) for k in ('cpu_pct','net_rx_kib_s','net_tx_kib_s')))
        print('     empty: '+(', '.join(blank(m)) or '-'))
    print('     station empty: '+(', '.join(blank(st)) or '-'))
    print('     tts voice=%s rtf=%s vosk_pid=%s'%tuple(tts.get(k) for k in ('voice','rtf','vosk_pid')))
    ok,t,d=show('nodes')
    r.line('nodes',ok and [x.get('id') for x in d.get('nodes') or []]==[x.get('id') for x in nodes],t)
    for k,n in SPANS.items():
        ok,t,d=show('metrics?range='+k);rows=list(series({x:d.get(x) for x in ('nodes','services','tts')}))
        local=[(d.get('nodes') or {}).get(x.get('id'),{}).get('online') or [None] for x in nodes if x.get('probe')=='local']
        good=ok and d.get('range')==k and d.get('points')==n and bool(rows) and all(len(x)==n for x in rows) and set(d.get('nodes') or {})=={x.get('id') for x in nodes}
        good=good and 0<d.get('memory_kib',0)<=256 and any(1 in x for x in local)
        tts=(d.get('summary') or {}).get('tts') or {}
        r.line('metrics '+k,good,t+' series=%d memory=%sKiB tts=%s fallback=%s'%(len(rows),d.get('memory_kib'),tts.get('count'),tts.get('fallback')))
    ok,t,d=show('tools')
    if any(x in t for x in WAITS):print('skip tools: '+t)
    else:r.line('tools',ok and 'configured' in d and 'pin' in d,t+' configured=%s error=%s'%(d.get('configured'),d.get('error') or '-'))
    ok,t,d=show('display/config')
    states=(d.get('capabilities') or {}).get('states') or []
    r.line('display config',ok and bool(states) and d.get('hardware_active') is False,t+' source=%s states=%d'%(d.get('source'),len(states)))
    ok,t,d=show('display/frame')
    r.line('display frame',ok and drawn(d) and d.get('hardware_active') is False,t+' screen=%d ring=%d'%(size(d.get('screen')),size(d.get('ring'))))
    got=[]
    for x in states:
        ok,t,d,_=tell(p.preview,x);d=d or {};f=d.get('frames') or []
        good=ok and d.get('state')==x and d.get('hardware_active') is False and len(f)==1 and drawn(f[0]);got.append(good)
        if not good:r.line('preview '+x,False,t)
    r.line('preview states',bool(got) and all(got),'%d/%d'%(sum(got),len(states)))
    r.line('words',not found,','.join(sorted(found)) or '-')
    m=st.get('meta') or {}
    r.line('oauth',bool(m.get('configured')) and m.get('ttl',0)>0,'ttl=%s refresh=%s'%(m.get('ttl'),m.get('refresh')))
    print('     piperHTTP=%s ca=%s testProfile=%s mic=%s'%tuple(st.get(k) for k in ('piperHTTP','ca','testProfile','mic')))
    docs={}
    for k in ('voice','options','language','policy','rules','external','persona-core','persona-primary','persona-advanced'):
        ok,t,d,_=ask('read',item=k);docs[k]=d;r.line('read '+k,ok,t)
    for k in ('events','budget'):
        ok,t,d,_=ask(k);r.line(k,ok,t+' keys='+(','.join(d) if isinstance(d,dict) else str(len(d or []))))
    ok,t,cat,_=ask('catalog');r.line('catalog',t.startswith('200'),t+' snapshots=%d'%len(cat or []))
    got=[]
    for text,want in RULES:
        ok,t,d,_=ask('dry',data={'text':text});d=d or {}
        good=ok and d.get('index')==want and d.get('api_calls')==0;got.append(good)
        if not good:r.line('dry %d'%want,False,t+' index=%s'%d.get('index'))
    r.line('dry 12 rules',all(got),'%d/12'%sum(got))
    ok,t,_,b=ask('wav',confirm='wav',data={'text':'Проверка связи.'})
    r.line('wav',ok and b[:4]==b'RIFF',t)
    def room(k):return sum(x.get('item')==k for x in cat or [])<=KEEP-2
    if docs['options'] and room('options'):
        old=docs['options'];new=copy.deepcopy(old['value'])
        for f in FLAGS:new[f]['enabled']=not new[f]['enabled']
        ok,t,d,_=ask('save',item='options',rev=old['rev'],data=new,confirm='save')
        try:r.line('flags flip',ok and all(d['value'][f]['enabled']==new[f]['enabled'] for f in FLAGS),t)
        finally:
            _,_,cur,_=ask('read',item='options')
            if cur and cur['value']!=old['value']:
                ok,t,_,_=ask('save',item='options',rev=cur['rev'],data=old['value'],confirm='save')
            _,_,cur,_=ask('read',item='options')
            r.line('flags restored',bool(cur) and cur['value']==old['value'],t)
        s2=ask('catalog')[2] or []
        mine=[x for x in s2 if x.get('item')=='options']
        if mine:
            ok,t,_,_=ask('diff',item='options',data=mine[0]['id']);r.line('diff',ok,t)
    else:print('skip flags: снимков options почти семь, старые были бы удалены')
    state=(st.get('audio') or {}).get('state')
    if state==2:
        ok,t,_,_=ask('transport',item='pause',confirm='transport');r.line('spotify pause',ok,t)
    else:print('skip spotify: state=%s, проверка идёт только на паузе'%state)
    if '--restart-piper' in argv:
        if room('voice'):
            s,_,b=p.run('piper-restart',confirm='piper-restart')
            r.line('piper-restart',s==200,'%d %s'%(s,json.loads(b).get('error','')))
        else:print('skip piper-restart: снимков voice почти семь')
        time.sleep(1);ok,t,_,b=ask('wav',confirm='wav',data={'text':'Проверка связи.'});r.line('wav after restart',ok and b[:4]==b'RIFF',t)
    p.http('POST','/api/logout',{})
    print('fails=%d'%r.bad)
    return int(r.bad>0)

if __name__=='__main__':sys.exit(main(sys.argv[1:]))
