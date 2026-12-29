"""Explicit user-confirmed restart of the existing warm synthesizer only. No CLI arguments."""
import fcntl
import hashlib
import os
from pathlib import Path
import sys
import time

def require(ok):
    if not ok:
        raise ValueError("precondition")

def held_mib(c,pg,root=Path("/proc")):
    kb=0
    for d in c.groups(pg):
        for line in (root/str(d["pid"])/"status").read_text().splitlines():
            if line.startswith("RssAnon:"):kb+=int(line.split()[1])
    return kb/1024

def main():
    os.umask(0o077)
    require(len(sys.argv)==1 and os.geteuid()!=0)
    found=[p for p in Path.home().glob(".jarvis-piper*") if (p/"control.py").is_file()]
    require(len(found)==1)
    d=found[0]
    require(not d.is_symlink() and d.stat().st_uid==os.geteuid() and d.stat().st_mode&0o777==0o700)
    allow={
      "common.py":"6dec4fccd02aae6705b536116c7e27f96137299ae7fa6522767729c5a21e89fc",
      "worker.py":"694cb744f75f6e431278b084d8e80625e0a7bcde459b5f79ef98472351331944",
      "service.py":"7b137bc526d828bf051ffe889a6b41915757a23ff89d71bf2fe9130f9bd1241b",
      "control.py":"1cc5cc8e046860cf718e3e2001d80f6427c83564fdd2ec46239f6e5e2e455f72",
      "ubuntu.sh":"06de364a2a89c0079442dc811f48560a1e403a8f02529376467b2d77af4aeb1f"
    }
    for f,h in allow.items():
        p=d/f
        require(not p.is_symlink() and hashlib.sha256(p.read_bytes()).hexdigest()==h)
    sys.path.insert(0,str(d))
    import control as c
    with (c.RUNTIME/"op.lock").open("a") as lock:
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        c.check_ha()
        cfg=c.config()
        # The running synthesizer frees its private memory before the new one starts.
        old=c.current("piper")
        require(c.mem()+(held_mib(c,old["pg"]) if old else 0)>=cfg["min_start_mib"])
        spec=cfg["models"][cfg["voice"]]
        model=(c.PB/spec["path"]).resolve()
        require(model.is_relative_to(c.PB.resolve()))
        for path,key in ((model,"sha256"),(Path(str(model)+".json"),"config_sha256")):
            with path.open("rb") as m:
                require(hashlib.file_digest(m,"sha256").hexdigest()==spec[key])
        before=c.current("tunnel")
        require(before and (c.RUNTIME/"auth").is_file())
        # A normal shutdown lets the worker dispose the ONNX session. It never signals ssh.
        if c.current("piper"):
            import json,signal
            pg=c.current("piper")["pid"]
            pid=json.loads((c.RUNTIME/"ids.json").read_bytes())["http"]
            require(c.proc(pid)["pg"]==pg and b"/voice/service.py" in c.cmd(pid))
            require(pg!=before["pid"] and c.ok())
            os.kill(pid,signal.SIGTERM)
            until=time.monotonic()+7
            while time.monotonic()<until and (c.current("piper") or any(c.groups(pg))):
                time.sleep(.1)
            require(not c.current("piper") and not any(c.groups(pg)))
        c.safe_stop("piper")  # remove a stale pid only after the group disappeared
        require(not c.current("piper") and c.current("tunnel")==before)
        c.launch("piper",c.PROOT)
        require(c.current("tunnel")==before and c.ok())
        c.check_ha()
if __name__=="__main__":
    try:main()
    except Exception:sys.exit(1)
