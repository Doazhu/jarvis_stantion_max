"""Termux-only lifecycle of Piper and its reverse link. voice-watch.py calls keep()."""
import os, signal, sys, json, time, subprocess, fcntl, http.client, socket, re, ipaddress
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
from common import DIR, RUNTIME, config, mem, atomic, ensure

HOME=Path.home()
PREFIX=Path(os.environ.get('PREFIX','/nonexistent'))

def local():
    f=DIR/'local.json'
    d=json.loads(f.read_text()) if f.exists() else {}
    ensure(type(d) is dict and set(d)<={'station_ip','runtime'},'local')
    name=d.get('runtime','piper-runtime')
    ensure(type(name) is str and re.fullmatch('[A-Za-z0-9._-]{1,64}',name) and name not in ('.','..'),'local')
    return d.get('station_ip') or os.environ.get('JARVIS_STATION_IP',''),name

STATION,RUNTIME_DIR=local()
PB=HOME/RUNTIME_DIR
HA_ARG=b'homeassistant'
HA_FORWARD=b'127.0.0.1:18090:127.0.0.1:8090'
FORWARD='127.0.0.1:18095:127.0.0.1:18095'
PROOT=[str(PREFIX/'bin/proot-distro'),'login','--bind',str(PB)+':/pbench','--bind',str(DIR)+':/voice','ubuntu','--','/bin/sh','/voice/ubuntu.sh']
SSH=[str(PREFIX/'bin/ssh'),'-F','/dev/null','-NT','-p','2222',
     '-i',str(HOME/'.ssh/id_ha_station'),
     '-o','UserKnownHostsFile='+str(HOME/'.ssh/known_hosts_ha_station'),
     '-o','BatchMode=yes','-o','IdentitiesOnly=yes','-o','StrictHostKeyChecking=yes',
     '-o','UpdateHostKeys=no','-o','ServerAliveInterval=15','-o','ServerAliveCountMax=3',
     '-o','ExitOnForwardFailure=yes','-o','Compression=no','-o','ConnectTimeout=6',
     '-o','ConnectionAttempts=1','-o','LogLevel=ERROR','-R',FORWARD]

def ssh():
    try:ip=str(ipaddress.IPv4Address(STATION))
    except ValueError:raise ValueError('station_ip') from None
    return SSH+['root@'+ip]

def proc(pid):
    try:
        p=Path('/proc',str(pid))
        if p.stat().st_uid!=os.getuid():return None
        a=(p/'stat').read_text().rsplit(')',1)[1].split()
        if a[0]=='Z':return None
        return {'pid':int(pid),'pg':int(a[2]),'start':int(a[19])}
    except (OSError,ValueError,IndexError):return None

def cmd(pid):
    try:return (Path('/proc',str(pid),'cmdline')).read_bytes().strip(b'\x00').split(b'\x00')
    except OSError:return []

def idfile(name):return RUNTIME/(name+'.pid')
def current(name):
    f=idfile(name)
    if not f.exists():return None
    d=json.loads(f.read_text())
    pid=d['pid']
    ensure(type(pid) is int and pid>1 and pid==d['pg'],'record')
    if proc(pid)!=d:return None
    return d

def find(arg):
    return [int(p.name) for p in Path('/proc').glob('[0-9]*') if proc(p.name) and arg in cmd(p.name)]

def check_ha():
    ensure(find(HA_ARG) and find(HA_FORWARD),'ha_moved')
    for port,path,status in ((8123,'/',302),(18090,'/healthz',200)):
        conn=http.client.HTTPConnection('127.0.0.1',port,timeout=4)
        try:
            conn.request('GET',path)
            ensure(conn.getresponse().status==status,'health')
        finally:conn.close()

def ok():
    conn=http.client.HTTPConnection('127.0.0.1',18095,timeout=1.5)
    try:
        conn.request('GET','/healthz')
        r=conn.getresponse()
        return r.status==200 and r.read(32)==b'{"ok":true}'
    except (OSError,http.client.HTTPException):return False
    finally:conn.close()

def groups(pg):
    for p in Path('/proc').glob('[0-9]*'):
        if (d:=proc(int(p.name))) and d['pg']==pg:yield d

def safe_stop(name):
    f=idfile(name)
    if not f.exists():return
    old=json.loads(f.read_text())
    d=current(name)
    if d is None:
        ensure(proc(old['pid']) or not any(groups(old['pg'])),'unconfirmed_group')
        f.unlink(missing_ok=True)
        return
    pid=d['pid']
    if name=='tunnel':
        ensure(FORWARD.encode() in cmd(pid) and b'-R' in cmd(pid) and b'-NT' in cmd(pid),'not_our_tunnel')
    else:
        ensure(name=='piper' and any(b'/voice/ubuntu.sh' in a or b'/voice/service.py' in a or
            (str(DIR)+':/voice').encode() in a for q in groups(pid) for a in cmd(q['pid'])),'not_our_service')
    for n in (*find(HA_ARG),*find(HA_FORWARD),os.getpid()):
        other=proc(n)
        ensure(not other or other['pg']!=pid,'group_collision')
    # Prefer graceful HTTP termination. Do not send a signal to unrelated PRoot processes.
    if name=='piper' and (RUNTIME/'ids.json').exists():
        rec=json.loads((RUNTIME/'ids.json').read_text())
        d2=proc(rec['http'])
        if d2 and d2['pg']==pid and any(b'/voice/service.py' in item for item in cmd(d2['pid'])):
            os.kill(d2['pid'],signal.SIGTERM)
    elif name=='tunnel':
        os.kill(pid,signal.SIGTERM)
    else:
        os.killpg(pid,signal.SIGTERM)
    until=time.monotonic()+3.5
    while proc(pid)==d and time.monotonic()<until:time.sleep(.07)
    if proc(pid)==d:
        os.killpg(pid,signal.SIGTERM)
        end=time.monotonic()+1
        while proc(pid)==d and time.monotonic()<end:time.sleep(.1)
    if proc(pid)==d:
        os.killpg(pid,signal.SIGKILL)
        time.sleep(.25)
    ensure(not any(groups(pid)),'not_quiescent')
    f.unlink(missing_ok=True)
    print(name+'_stopped=1')

def launch(name,argv):
    ensure(not current(name) and not idfile(name).exists(),'already_started')
    with (RUNTIME/'events.jsonl').open('ab',buffering=0) as out:
        p=subprocess.Popen(argv,stdin=subprocess.DEVNULL,stdout=out if name=='piper' else subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,start_new_session=True,close_fds=True)
    try:
        pr=proc(p.pid)
        ensure(pr and pr['pg']==p.pid,'launch')
        atomic(idfile(name),json.dumps(pr))
        t=time.monotonic()
        if name=='tunnel':
            try:p.wait(timeout=2.2)
            except subprocess.TimeoutExpired:pass
            ensure(p.poll() is None,'ssh_refused')
        else:
            while time.monotonic()-t<22:
                if p.poll() is not None:break
                if (RUNTIME/'ids.json').exists() and ok():break
                time.sleep(.15)
            ensure(p.poll() is None and ok() and (RUNTIME/'ids.json').exists(),'startup')
        print(name+'_pid='+str(p.pid)+' elapsed_ms='+str(round((time.monotonic()-t)*1000)))
    except Exception:
        if p.poll() is None:
            try:os.killpg(p.pid,signal.SIGTERM);p.wait(timeout=2)
            except (OSError,subprocess.TimeoutExpired):pass
        if not any(groups(p.pid)):idfile(name).unlink(missing_ok=True)
        raise

def start_piper(c):
    check_ha()
    ensure(mem()>c['min_start_mib'],'headroom')
    with socket.socket() as test:
        test.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1)
        test.bind(('127.0.0.1',18095))
    for sub in ('home','tmp'):(RUNTIME/sub).mkdir(mode=0o700,exist_ok=True)
    launch('piper',PROOT)

def healthy():
    return bool(current('piper') and current('tunnel'))

def keep():
    if not (RUNTIME/'auth').exists():return False
    if not current('piper'):
        safe_stop('piper')
        (RUNTIME/'ids.json').unlink(missing_ok=True)
        start_piper(config())
    if not current('tunnel'):
        safe_stop('tunnel')
        launch('tunnel',ssh())
    return True

def grant():
    # The client only sends the SHA-256 digest of a new short-lived, per-run test capability.
    data=sys.stdin.readline(68).strip()
    ensure(re.fullmatch('[a-f0-9]{64}',data),'auth_digest')
    atomic(RUNTIME/'auth',data)

def run():
    os.umask(0o077)
    ensure(os.getuid()==HOME.stat().st_uid and DIR.parent==HOME and DIR.name.startswith('.jarvis-piper'),'uid')
    mode=sys.argv[1]
    RUNTIME.mkdir(exist_ok=True,mode=0o700)
    lock=(RUNTIME/'op.lock').open("a")
    fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
    if mode=='stop':
        safe_stop('tunnel');safe_stop('piper')
        (RUNTIME/'auth').unlink(missing_ok=True)
        (RUNTIME/'ids.json').unlink(missing_ok=True)
        print('piper_running='+str(int(ok())))
        return
    if mode=='grant':
        ensure(current('piper') and ok(),'offline')
        grant()
        print('digest_renewed=1')
        return
    if mode=='start':
        c=config()
        check_ha()
        ensure(mem()>c['min_start_mib'],'headroom')
        ensure(not current('piper') and not current('tunnel'),'already_started')
        safe_stop('piper')
        (RUNTIME/'ids.json').unlink(missing_ok=True)
        grant()
        start_piper(c)
    elif mode=='tunnel':
        ensure(current('piper') and ok(),'offline')
        if not current('tunnel'):safe_stop('tunnel')
        launch('tunnel',ssh())
    elif mode=='keep':
        print('enabled='+str(int(keep())))
    elif mode!='status':
        raise ValueError('action')
    for key in ('piper','tunnel'):
        rec=current(key)
        print('pid_'+key+'='+str(rec['pid'] if rec else 0))
    if (RUNTIME/'ids.json').exists():
        ids=json.loads((RUNTIME/'ids.json').read_text())
        print('http_pid='+str(ids['http'])+' worker_pid='+str(ids['worker']))
    print('health='+str(200 if ok() else 0)+' available_mib='+str(round(mem(),1)))

if __name__=='__main__':
    try:run()
    except Exception as x:
        reason=x.args[0] if type(x)==ValueError and x.args and re.fullmatch('[a-z_]{1,24}',str(x.args[0])) else type(x).__name__
        print('reason='+reason)
        sys.exit(1)
