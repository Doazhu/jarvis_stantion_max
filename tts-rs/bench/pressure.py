from run import config, out, base, env, snap, proc, st, texts, warm, sys, time, json, subprocess, os
from native import setup
from contextlib import ExitStack
from pathlib import Path
import random
import struct

def avail():
    return proc("meminfo","")["MemAvailable"]

def neighbor():
    chunks=[]
    assert avail()>2*1024*1024
    while avail()>1088*1024 and len(chunks)<192:
        chunks.append(bytearray(32*1024*1024))
    print(len(chunks)*32,flush=True)
    sys.stdin.readline()

def py():
    sys.path.insert(0,str(base))
    import worker
    worker.BASE=out
    worker.RUNTIME=out
    os.nice(5)
    gen=worker.load(config)
    print("ready",flush=True)
    for s in sys.stdin:
        m,_=gen(s.strip())
        print(m["gen_ms"],flush=True)

def faults(pid):
    s=Path(f"/proc/{pid}/stat").read_text().split()
    return int(s[9]),int(s[11])

def test():
    with ExitStack() as stack:
        def launch(cmd,e):
            p=stack.enter_context(subprocess.Popen(cmd,cwd=out,env=e,stdin=subprocess.PIPE,stdout=subprocess.PIPE))
            stack.callback(p.terminate)
            return p
        def header(w):
            return struct.unpack("!II",w.stdout.read(8))
        e=dict(env,WORK=str(out),PIPER_SRC=str(base))
        workers={"py":launch([sys.executable,__file__,"py"],e)}
        assert workers["py"].stdout.readline().strip()==b"ready"
        for mode in ["rust","mapped"]:
            cmd,child=setup(mode)
            workers[mode]=w=launch(cmd+["--worker"],child)
            assert header(w)==(0,w.pid)
        data=[]
        def once(mode,phase):
            w=workers[mode]
            if phase=="cold":
                w.stdin.write(b"\n")
                w.stdin.flush()
                assert header(w)==(0,0)
                with (out/"model.ort").open("rb") as f:
                    os.posix_fadvise(f.fileno(),0,0,os.POSIX_FADV_DONTNEED)
            before=snap(w.pid)["Rss"]
            a,b=faults(w.pid)
            start=time.monotonic()
            w.stdin.write((texts[1]+"\n").encode())
            w.stdin.flush()
            if mode=="py":
                ms=float(w.stdout.readline())
            else:
                while True:
                    n,v=header(w)
                    if not n:
                        ms=v/1000
                        break
                    assert n<2_000_000 and len(w.stdout.read(n))==n
            wall=(time.monotonic()-start)*1000
            x,y=faults(w.pid)
            data.append(dict(mode=mode,phase=phase,ms=ms,wall_ms=wall,minor=x-a,major=y-b,
                             before_kib=before,after_kib=snap(w.pid)["Rss"],available_kib=avail()))
        modes=list(workers)
        rng=random.Random(2357)
        for phase in ["warm","base","neighbor","cold"]:
            if phase=="neighbor":
                buddy=launch([sys.executable,__file__,"neighbor"],e)
                allocated=int(buddy.stdout.readline())
                print("neighbor MiB",allocated,flush=True)
            for i in range(1 if phase=="warm" else 10):
                rng.shuffle(modes)
                for mode in modes if phase!="cold" else ["mapped"]:
                    once(mode,phase)
            for mode in modes:
                rows=[r for r in data if r["phase"]==phase and r["mode"]==mode]
                if rows:
                    print(phase,mode,round(st.median(r["ms"] for r in rows),2),sum(r["major"] for r in rows),
                          min(r["available_kib"] for r in rows),flush=True)
        (out/"pressure.json").write_text(json.dumps(dict(allocated_mib=allocated,text_index=1,rows=data)))

if __name__=="__main__":
    if len(sys.argv)>1:
        {"neighbor":neighbor,"py":py}[sys.argv[1]]()
    else:
        assert os.getenv("RUN_NEIGHBOR")=="1"
        test()
