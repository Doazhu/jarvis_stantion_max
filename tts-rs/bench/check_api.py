import concurrent.futures
import hashlib
import http.client
import io
import json
import os
import secrets
import signal
import socket
import struct
import subprocess
import tempfile
import time
import wave
from contextlib import contextmanager
from pathlib import Path
from native import setup
from run import out, snap, texts

address=("127.0.0.1",18095)
token=secrets.token_hex(32)
digest=hashlib.sha256(token.encode()).hexdigest()
result={}
cmd,env=setup("rust")

@contextmanager
def daemon(**overrides):
    cfg=json.loads((out/"voice.json").read_bytes())|overrides
    with tempfile.TemporaryDirectory() as tmp:
        d=Path(tmp)
        (d/"voice.json").write_text(json.dumps(cfg))
        run=d/"run"
        run.mkdir()
        (run/"auth").write_text(digest)
        with subprocess.Popen(cmd,cwd=d,env=env) as process:
            try:
                deadline=time.monotonic()+18
                while not (run/"ids.json").exists():
                    assert process.poll() is None and time.monotonic()<deadline
                    time.sleep(.02)
                ids=json.loads((run/"ids.json").read_bytes())
                assert ids["http"]==process.pid
                yield ids,run
            finally:
                process.terminate()
                process.wait(timeout=6)

def request(text="Проверка.",path="/v1/tts",method="POST",headers=None,raw=None):
    conn=http.client.HTTPConnection(*address,timeout=10)
    try:
        conn.request(method,path,raw if raw is not None else json.dumps({"text":text},ensure_ascii=False).encode(),
                     {"Content-Type":"application/json","Authorization":"Bearer "+token}|(headers or {}))
        resp=conn.getresponse()
        return resp.status,dict(resp.getheaders()),resp.read()
    finally:
        conn.close()

def wire(text,streaming=True,slow=False):
    path="/v1/tts/stream" if streaming else "/v1/tts"
    data=json.dumps({"text":text},ensure_ascii=False).encode()
    sock=socket.socket()
    if slow:
        sock.setsockopt(socket.SOL_SOCKET,socket.SO_RCVBUF,1024)
    sock.settimeout(8)
    sock.connect(address)
    headers=f"POST {path} HTTP/1.1\r\nHost: localhost\r\nAuthorization: Bearer {token}\r\nContent-Type: application/json\r\nContent-Length: {len(data)}\r\n\r\n"
    sock.sendall(headers.encode()+data)
    return sock

def cancel(n,text,streaming=True):
    with wire(text,streaming) as s:
        if n:
            with s.makefile("rb") as f:
                assert f.readline().startswith(b"HTTP/1.1 200 ")
                assert http.client.parse_headers(f)["Transfer-Encoding"]=="chunked"
                for _ in range(n):
                    size=int(f.readline(),16)
                    assert size and size%2==0 and len(f.read(size))==size and f.read(2)==b"\r\n"
        s.setsockopt(socket.SOL_SOCKET,socket.SO_LINGER,struct.pack("ii",1,0))

def verify(ids,run):
    start=time.monotonic()
    code,h,data=request("Готово.")
    elapsed=(time.monotonic()-start)*1000
    assert code==200 and h["Content-Type"]=="audio/wav"
    with wave.open(io.BytesIO(data)) as w:
        assert w.getframerate()==22050 and w.getnchannels()==1 and w.getsampwidth()==2
        pcm=memoryview(w.readframes(w.getnframes())).cast("h")
        assert min(pcm)<-50 and max(pcm)>50 and 0<len(pcm)<3*22050
        assert abs(len(pcm)/22.05-float(h["X-Piper-Duration-Ms"]))<.1
    code,_,body=request(method="GET",path="/healthz")
    assert code==200 and body==b'{"ok":true}'
    assert ids==json.loads((run/"ids.json").read_bytes())
    os.kill(ids["worker"],0)
    return elapsed

def counts(ids):
    def current():
        return {k:{field:len(list(Path(f"/proc/{pid}/{field}").iterdir())) for field in ["task","fd"]} for k,pid in ids.items()}
    deadline=time.monotonic()+2
    while True:
        c=current()
        if c["http"]["task"]==1:
            return c
        assert time.monotonic()<deadline
        time.sleep(.01)

def stream(text,complete):
    data=json.dumps({"text":text},ensure_ascii=False).encode()
    with socket.create_connection(address,timeout=10) as s:
        req=f"POST /v1/tts/stream HTTP/1.1\r\nHost: localhost\r\nAuthorization: Bearer {token}\r\nContent-Type: application/json\r\nContent-Length: {len(data)}\r\n\r\n"
        start=time.monotonic()
        s.sendall(req.encode()+data)
        with s.makefile("rb") as f:
            assert f.readline().startswith(b"HTTP/1.1 200 ")
            headers=http.client.parse_headers(f)
            assert headers["Content-Type"]=="audio/x-pcm;format=s16le;rate=22050;channels=1"
            assert headers["Transfer-Encoding"]=="chunked" and "Content-Length" not in headers
            lengths=[]
            while line:=f.readline():
                size=int(line.strip(),16)
                if not size:
                    assert complete and f.readline()==b"\r\n"
                    break
                assert size%2==0 and len(f.read(size))==size and f.read(2)==b"\r\n"
                if not lengths:
                    first=time.monotonic()
                lengths.append(size)
            else:
                assert not complete
            assert lengths
            return dict(first_ms=(first-start)*1000,total_ms=(time.monotonic()-start)*1000,chunks=len(lengths))

with daemon() as (ids,run):
    code,_,body=request(method="GET",path="/healthz")
    assert code==200 and body==b'{"ok":true}'
    for expected,kw in [(404,dict(path="/bad")),(401,dict(headers={"Authorization":"Bearer "+secrets.token_hex(32)})),
                        (415,dict(headers={"Content-Type":"text/plain"})),(413,dict(text="а"*321)),(413,dict(raw=b" "*2049)),
                        (400,dict(raw=b'{"text":"x","b":1}')),(400,dict(text="[[о]]")),(400,dict(text="\x01"))]:
        assert request(**kw)[0]==expected
    (run/"auth").unlink()
    assert request()[0]==503
    (run/"auth").write_text(digest)
    code,h,b=request()
    assert code==200 and h["Content-Type"]=="audio/wav" and len(b)==int(h["Content-Length"])
    with wave.open(io.BytesIO(b)) as wav:
        assert (wav.getnchannels(),wav.getframerate(),wav.getsampwidth())==(1,22050,2)
        assert abs(float(h["X-Piper-Duration-Ms"])-wav.getnframes()/22.05)<.1
    for k in ["RTF","Gen-Ms","Trim-Ms"]:
        assert float(h["X-Piper-"+k])>=0
    result["stream"]=stream(texts[-1],True)
    result["http_kib"]=snap(ids["http"])
    result["worker_kib"]=snap(ids["worker"])
    for k,n,streaming in [("before",0,True),("first",1,True),("middle",12,True),("wav",0,False)]:
        cancel(n,texts[-1],streaming)
        result[k+"_next_ms"]=verify(ids,run)
    with wire(texts[-1],slow=True) as s:
        with s.makefile("rb") as f:
            assert f.readline().startswith(b"HTTP/1.1 200 ")
            assert http.client.parse_headers(f)["Transfer-Encoding"]=="chunked"
            start=time.monotonic()
            result["slow_next_ms"]=verify(ids,run)
            assert result["slow_next_ms"]<2000
            time.sleep(max(0,2.6-(time.monotonic()-start)))
            raw=f.read()
            assert raw and not raw.endswith(b"\r\n0\r\n\r\n")
    result["counts_before"]=counts(ids)
    for _ in range(50):
        cancel(1,"Да. Нет.")
    result["after_50_next_ms"]=verify(ids,run)
    result["counts_after"]=counts(ids)
    assert result["counts_before"]==result["counts_after"]
    print("Отмены",result["counts_before"],result["counts_after"],result["slow_next_ms"],flush=True)
with daemon(max_audio_s=1):
    assert request(texts[-2],path="/v1/tts/stream")[0]==502
with daemon(max_audio_s=3):
    result["aborted"]=stream("Да. "+texts[-1],False)
heavy="Нужно забрать посылку и купить продукты после обеда "*4
with daemon(worker_max_rss_mib=220):
    assert request(heavy,path="/v1/tts/stream")[0]==503
with daemon(worker_max_rss_mib=220):
    result["memory_aborted"]=stream("Да. "+heavy,False)
with daemon(timeout_s=4) as (ids,run):
    os.kill(ids["worker"],signal.SIGSTOP)
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
        tasks=[pool.submit(request) for _ in range(3)]
        codes=sorted(job.result()[0] for job in tasks)
        assert codes[:1]==[429] and 504 in codes and codes[1] in (503,504),codes
        result["queue"]=codes
result["codes"]=[200,400,401,404,413,415,429,502,503,504]
print(result["stream"],result["aborted"],result["queue"])
(out/"http.json").write_text(json.dumps(result))
