"""Keep Piper and the 18095 link alive, independent of the Home Assistant watcher."""
import fcntl, os, re, sys, time
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
import control as c

LOG=c.RUNTIME/'watch.log'

def record(msg):
    with LOG.open('a') as f:f.write(time.strftime('%FT%T%z ')+msg+'\n')
    if LOG.stat().st_size>65536:LOG.replace(LOG.with_suffix('.previous'))

def reason(x):
    if type(x) is ValueError and x.args and re.fullmatch('[a-z_]{1,24}',str(x.args[0])):return x.args[0]
    return type(x).__name__

class Watch:
    def __init__(self):
        self.delay=5
        self.retry=0
        self.last=None
    def note(self,msg):
        if msg!=self.last:record(msg)
        self.last=msg
    def tick(self,now):
        if c.healthy():
            self.delay=5
            self.retry=0
            self.note('ok')
            return
        if now<self.retry:return
        try:
            with (c.RUNTIME/'op.lock').open('a') as lock:
                fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
                state='restored' if c.keep() else 'disabled'
            self.note(state)
        except Exception as x:
            self.note('failed='+reason(x))
        self.retry=now+self.delay
        self.delay=min(self.delay*2,60)

def run():
    os.umask(0o077)
    c.ensure(os.getuid()==c.HOME.stat().st_uid,'uid')
    c.RUNTIME.mkdir(exist_ok=True,mode=0o700)
    lock=(c.RUNTIME/'watch.lock').open('a')
    try:fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
    except BlockingIOError:return
    (c.RUNTIME/'watch.pid').write_text(str(os.getpid())+'\n')
    os.set_inheritable(lock.fileno(),False)
    w=Watch()
    while True:
        w.tick(time.monotonic())
        time.sleep(5)

if __name__=='__main__':run()
