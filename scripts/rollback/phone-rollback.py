import os,shutil,signal,sys,hashlib,time,re
from pathlib import Path
def require(ok):
    if not ok:sys.exit('Precondition failed')
d=Path("/data/data/com.termux/files/home/.jarvis-control.CHANGE_ME")
b=Path(__file__).resolve().parent
require(os.geteuid()==d.parent.stat().st_uid and d.parent==b.parent and not d.is_symlink())
require(d.name.startswith(".jarvis-control.") and b.name.startswith(".jc-backup.") and b.stat().st_mode&0o777==0o700)
for name in ("before.json","rollback.py"):
    expected=(b/'SHA256SUMS').read_text().splitlines()
    require(hashlib.sha256((b/name).read_bytes()).hexdigest()+'  '+name in expected)
if sys.argv[1:]==["--check"]:
    print("hub_rollback=ok")
    sys.exit(0)
require(len(sys.argv)==1)
if not d.exists():
    print("hub=absent");sys.exit(0)
require(d.stat().st_uid==os.geteuid() and d.stat().st_mode&0o777==0o700)
def same(pid,tick):
    try: return Path(f'/proc/{pid}/stat').read_text().split()[21]==tick
    except FileNotFoundError: return False
def stop(pid,tick):
    require(pid>1)
    if same(pid,tick):
        os.kill(pid,signal.SIGTERM)
        until=time.monotonic()+10
        while time.monotonic()<until and same(pid,tick):time.sleep(.1)
        require(not same(pid,tick))
linkPID=(d/"tunnel.pid").read_text().strip() if (d/"tunnel.pid").is_file() else ""
if (d/'instance.pid').exists():
    pid,tick=(d/'instance.pid').read_text().strip().split()
    pid=int(pid)
    if same(pid,tick):
        require(os.readlink(f'/proc/{pid}/exe')==str(d/'jarvis-control'))
        stop(pid,tick)
for f in Path('/proc').glob('[0-9]*/cmdline'):
    try:args=f.read_bytes().split(b'\0')
    except OSError:continue
    if not args:continue
    if args[0]==os.fsencode(d/'jarvis-control'):sys.exit('hub running')
    if f.parent.name==linkPID and args[0]==b'/data/data/com.termux/files/usr/bin/ssh' and b'127.0.0.1:18097:127.0.0.1:18097' in args and b'-R' in args:
        try:
            current=(f.parent/'stat').read_text().split()[21]
            if f.read_bytes().split(b'\0')==args:stop(int(f.parent.name),current)
        except FileNotFoundError:pass
if (d/'backups').is_dir():
    require(not (b/'snapshots').exists() and not (d/'backups').is_symlink())
    (d/'backups').rename(b/'snapshots')
for name in ('identity','public.pem','peer.pem','credential','jarvis-control','piper-reload.py','instance.pid','instance.lock','tunnel.pid','service.log','nodes.json'):
    p=d/name
    require(not p.is_symlink())
    p.unlink(missing_ok=True)
nt=d/'node-tokens'
if nt.exists():
    require(not nt.is_symlink())
    for f in sorted(nt.rglob('*'),reverse=True):
        require(not f.is_symlink())
        f.rmdir() if f.is_dir() else f.unlink()
    nt.rmdir()
d.rmdir()
print('hub=removed')

