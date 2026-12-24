"""Loopback HTTP -> one serialized Piper process. No cloud clients or playback."""
import os, sys, json, struct, time, subprocess, select, socket, signal, threading, hmac, hashlib
import http.server, fcntl, logging
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
from common import DIR, RUNTIME, config, mem, metric, verify_pcm, safe_text, atomic

class BadWorker(Exception): pass
class Pressure(Exception): pass

def log_event(voice, start, reason, size=0,rtf=0):
    # This is an isolated source. Only the bridge may assert a successful Yandex fallback.
    info={"tts":"piper","model":voice,"latency_ms":round((time.monotonic()-start)*1000,1),
          "bytes":size,"rtf":rtf,"reason":reason}
    print(json.dumps(info,separators=(',',':')),flush=True)

class Engine:
    def __init__(self,options,command=None):
        self.c=options
        self.command=command or [sys.executable,'-I','-B','-u',str(DIR/'worker.py')]
        self.limit=threading.BoundedSemaphore(2) # 1 in progress and 1 waiting, no other pending synths
        self.one=threading.Lock()
        self.process=None
        self.ready=False
        self.closing=threading.Event()
        self.started=0
        self.recheck=0
        self.failures=0

    def pressure_check(self):
        p=self.process
        if p is None:raise BadWorker()
        self.recheck=time.monotonic()+.07
        if mem()<=self.c['min_available_mib'] or metric('/proc/%s/status'%p.pid,'VmHWM')>self.c['worker_max_rss_mib']*1024:
            raise Pressure()

    def _read(self,n,deadline):
        chunks=bytearray(); p=self.process
        fd=p.stdout.fileno()
        while len(chunks)<n:
            left=deadline-time.monotonic()
            if left<=0:raise TimeoutError()
            if self.closing.is_set():raise BadWorker()
            if time.monotonic()>=self.recheck:
                self.pressure_check()
            if not select.select([fd],[],[],min(left,.08))[0]:continue
            chunk=os.read(fd,min(n-len(chunks),65536))
            if not chunk:raise BadWorker()
            chunks.extend(chunk)
        return bytes(chunks)

    def recv(self,deadline):
        h,n=struct.unpack('!II',self._read(8,deadline))
        if not (0<h<=768 and n<=44+44100*self.c['max_audio_s']):raise BadWorker()
        meta=json.loads(self._read(h,deadline))
        if not isinstance(meta,dict):raise BadWorker()
        if meta.get('reason')=='memory':raise Pressure()
        return meta,self._read(n,deadline) if n else b''

    def start_worker(self):
        if self.closing.is_set() or mem()<self.c['min_start_mib']:raise Pressure()
        self.ready=False
        self.process=subprocess.Popen(self.command,stdin=subprocess.PIPE,stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,bufsize=0,close_fds=True)
        self.started+=1
        data,b=self.recv(time.monotonic()+16)
        if b or data.get('ready') is not True or data.get('pid')!=self.process.pid:raise BadWorker()
        self.ready=True

    def kill(self):
        self.ready=False
        p=self.process
        if p is None:return
        try:
            if p.poll() is None:p.kill()
            p.wait(timeout=.6)
        except (ProcessLookupError,subprocess.TimeoutExpired):
            if p.poll() is None:return
        for stream in (p.stdin,p.stdout):
            try:stream.close()
            except Exception:pass
        self.process=None

    def healthy(self):
        p=self.process
        return self.ready and p is not None and p.poll() is None and not self.closing.is_set()

    def synth(self,q,t0):
        deadline=t0+self.c['timeout_s']
        if not self.healthy():return 503,'unavailable',{},b''
        if not self.limit.acquire(blocking=False):return 429,'busy',{},b''
        try:
            if not self.one.acquire(timeout=max(0,deadline-time.monotonic())):return 504,'queue_timeout',{},b''
            try:
                if not self.healthy():return 503,'unavailable',{},b''
                if deadline-time.monotonic()<.10:return 504,'queue_timeout',{},b''
                if mem()<=self.c['soft_stop_mib']:raise Pressure()
                self.pressure_check()
                line=json.dumps(q,ensure_ascii=False,separators=(',',':')).encode()+b'\n'
                if len(line)>4096: return 413,'length',{},b''
                n=os.write(self.process.stdin.fileno(),line)
                if n!=len(line):raise BadWorker()
                m,b=self.recv(deadline)
                if not m.get('ok') or not b:raise BadWorker()
                self.pressure_check()
                dur=verify_pcm(b,self.c['max_audio_s'])
                if abs(round(dur*1e3,2)-m['audio_ms'])>.1 or not 0<m['rtf']<100:raise BadWorker()
                if time.monotonic()>deadline:raise TimeoutError()
                self.failures=0
                return 200,'ok',m,b
            except TimeoutError:
                self.kill();self.failures+=1
                return 504,'timeout',{},b''
            except Pressure:
                self.kill();self.failures+=1
                return 503,'memory',{},b''
            except Exception:
                self.kill();self.failures+=1
                return 502,'worker',{},b''
            finally:self.one.release()
        finally:self.limit.release()

    def close(self):
        self.closing.set()
        with self.one:self.kill()

class BoundedHTTP(http.server.ThreadingHTTPServer):
    daemon_threads=True
    request_queue_size=8
    allow_reuse_address=True
    def __init__(self,engine,address,digest):
        if address[0]!='127.0.0.1':raise ValueError("loopback")
        self.engine=engine
        self.auth=digest
        self.slots=threading.BoundedSemaphore(8)
        super().__init__(address,Handler)
    def handle_error(self,request,address):pass
    def process_request(self,request,address):
        if not self.slots.acquire(False):
            try:request.sendall(b'HTTP/1.1 429 Too Many Requests\r\nContent-Length: 0\r\nConnection: close\r\n\r\n')
            except OSError:pass
            self.shutdown_request(request);return
        try:super().process_request(request,address)
        except BaseException:self.slots.release();raise
    def process_request_thread(self,request,address):
        try:super().process_request_thread(request,address)
        finally:self.slots.release()

class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version='HTTP/1.1'
    def setup(self):
        self.request.settimeout(2)
        super().setup()
    def log_message(self,*a):pass
    def log_request(self,*a):pass
    def log_error(self,*a):pass
    def handle_expect_100(self):
        self.send_error(417);return False
    def send_error(self,code,*args,**kwargs):
        self.reply(code)
    def reply(self,code,data=b'',meta=None):
        self.close_connection=True
        try:
            self.send_response_only(code)
            self.send_header('Connection','close')
            self.send_header('Cache-Control','no-store')
            self.send_header('Content-Length',str(len(data)))
            if meta is not None:
                self.send_header('Content-Type','audio/wav')
                for k,v in [('X-Piper-RTF',meta['rtf']),('X-Piper-Gen-Ms',meta['gen_ms']),('X-Piper-Duration-Ms',meta['audio_ms']),('X-Piper-Trim-Ms',meta['trim_ms'])]:
                    self.send_header(k,str(v))
            else:self.send_header('Content-Type','application/json')
            self.end_headers()
            if data:self.wfile.write(data)
        except (OSError,ValueError):pass
    def do_GET(self):
        if self.path!='/healthz':self.reply(404);return
        ok=self.server.engine.healthy()
        self.reply(200 if ok else 503,b'{"ok":true}' if ok else b'{"ok":false}')
    def do_POST(self):
        t=time.monotonic()
        if self.path!='/v1/tts':self.reply(404);return
        if self.headers.get('Transfer-Encoding') or len(self.headers.get_all('Content-Length',[]))!=1:
            self.reply(400);return
        vals=self.headers.get_all('Authorization',[])
        if len(vals)!=1 or not vals[0].startswith('Bearer ') or len(vals[0])!=71:
            self.reply(401);return
        token=vals[0][7:].encode('latin1')
        try:
            expected=self.server.auth() if callable(self.server.auth) else self.server.auth
        except Exception:
            self.reply(503);return
        if not hmac.compare_digest(hashlib.sha256(token).hexdigest(),expected):
            self.reply(401);return
        if self.headers.get_content_type()!='application/json':self.reply(415);return
        try:
            x=self.headers['Content-Length']
            if not x.isdecimal() or len(x)>5:raise ValueError()
            n=int(x)
            if not 0<n<=2048:self.reply(413);return
            b=self.rfile.read(n)
            if len(b)!=n:raise ValueError()
            j=json.loads(b.decode('utf-8'))
            if not isinstance(j,dict) or set(j)!= {'text'}:raise ValueError()
            if isinstance(j['text'],str) and len(j['text'])>self.server.engine.c['max_chars']:
                self.reply(413);return
            q=safe_text(j['text'],self.server.engine.c['max_chars'])
        except (ValueError,TypeError,RecursionError,UnicodeError,OSError):
            self.reply(400);return
        code,reason,meta,audio=self.server.engine.synth(q,t)
        log_event(self.server.engine.c['voice'],t,reason,len(audio),meta.get('rtf',0))
        self.reply(code,audio,meta if code==200 else None)

def serve():
    os.umask(0o077);logging.disable(logging.CRITICAL)
    c=config()
    lock=(RUNTIME/'session.lock').open("a")
    fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
    auth=(RUNTIME/'auth').read_text().strip()
    if len(auth)!=64 or any(x not in "0123456789abcdef" for x in auth):raise ValueError()
    e=Engine(c)
    def shutdown(signum,frame):e.closing.set()
    signal.signal(signal.SIGTERM,shutdown);signal.signal(signal.SIGINT,shutdown)
    with BoundedHTTP(e,('127.0.0.1',c['port']),lambda:(RUNTIME/'auth').read_text().strip()) as srv:
        try:
            t=time.monotonic()
            e.start_worker()
            atomic(RUNTIME/'ids.json',json.dumps({'http':os.getpid(),'worker':e.process.pid}))
            log_event(c['voice'],t,'ready')
            srv.timeout=.35
            while not e.closing.is_set():
                srv.handle_request()
                if not e.healthy() or mem()<=c['min_available_mib']:break
        finally:
            e.close()
            (RUNTIME/'ids.json').unlink(missing_ok=True)
            lock.close()

if __name__=='__main__':
    try:serve()
    except Exception:
        log_event('none',time.monotonic(),'start_failed')
        sys.exit(1)
