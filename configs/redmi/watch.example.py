"""Keep HA and the local SSH link alive as the Termux app, with one instance."""
import fcntl
import os
from pathlib import Path
import select
import signal
import subprocess
import time

HOME = Path.home()
STATE = HOME / ".ha-jarvis"
HA = ["/usr/local/bin/python3", "-m", "homeassistant", "--config", "/config", "--skip-pip"]
SSH = [str(Path(os.environ["PREFIX"])/"bin"/"ssh"),
       "-F", "/dev/null", "-NT", "-p", "2222", "-i", str(HOME/".ssh/id_ha_station"),
       "-o", "UserKnownHostsFile="+str(HOME/".ssh/known_hosts_ha_station"),
       "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
       "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes",
       "-o", "ConnectTimeout=3", "-o", "ConnectionAttempts=1",
       "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=2",
       "-o", "ExitOnForwardFailure=yes", "-o", "LogLevel=ERROR",
       "-L", "127.0.0.1:18090:127.0.0.1:8090", "root@"+os.environ.get("JARVIS_STATION_IP","192.0.2.10")]

def record(msg):
    with (STATE/"events").open("a") as f:
        f.write(time.strftime("%FT%T%z ")+msg+"\n")
    if (STATE/"events").stat().st_size > 65536:
        (STATE/"events").replace(STATE/"events.previous")

def matches(pid, argv):
    try:
        p = Path("/proc") / str(pid)
        return (p.stat().st_uid == os.getuid() and
                (p/"cmdline").read_bytes().rstrip(b"\0").split(b"\0") == list(map(os.fsencode,argv)))
    except OSError:
        return False

def existing(argv):
    return next((int(e.name) for e in os.scandir("/proc")
                 if e.name.isdecimal() and matches(e.name,argv)),None)

class Service:
    def __init__(self,name,argv,start):
        self.name,self.argv,self.start=name,argv,start
        self.pid=self.child=None
        self.began=self.retry=0
        self.delay=2
    def tick(self,now):
        if self.child is not None:
            rc=self.child.poll()
            if rc is None:
                return
            self.child=None
            record(f"{self.name} exit={rc}")
        if self.pid:
            if matches(self.pid,self.argv):
                return
            record(f"{self.name} lost={self.pid}")
            self.pid=None
            if now-self.began>60:
                self.delay=2
                self.retry=0
        if now<self.retry:
            return
        pid=existing(self.argv)
        if pid:
            record(f"{self.name} adopted={pid}")
        else:
            self.retry=now+self.delay
            self.delay=min(self.delay*2,60)
            try:
                with (HOME/(self.name+".log")).open("ab") as out:
                    self.child=subprocess.Popen(self.start, stdin=subprocess.DEVNULL,
                         stdout=out,stderr=out,close_fds=True,start_new_session=True)
                pid=self.child.pid
                record(f"{self.name} started={pid}")
            except OSError as e:
                record(f"{self.name} start-error={e.errno}")
                return
        self.pid=pid
        self.began=now
        (STATE/(self.name+".pid")).write_text(str(pid)+"\n")

def run():
    os.umask(0o077)
    if os.getuid()!=HOME.stat().st_uid:
        raise SystemExit("Termux UID only")
    lock=(STATE/"watch.lock").open("a")
    try:
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
    except BlockingIOError:
        return
    (STATE/"watch.pid").write_text(str(os.getpid())+"\n")
    read_fd,write_fd=os.pipe2(os.O_NONBLOCK|os.O_CLOEXEC)
    signal.set_wakeup_fd(write_fd)
    signal.signal(signal.SIGCHLD,lambda *_:None)
    services=[Service("homeassistant",HA,[str(HOME/"start-homeassistant.sh")]),
              Service("jarvis-link",SSH,SSH)]
    while True:
        now=time.monotonic()
        for service in services:
            service.tick(now)
        # Child exits wake select immediately. The periodic check covers an adopted HA.
        deadline=min([now+12]+[s.retry for s in services if not s.pid and s.retry>now])
        if select.select([read_fd],[],[],max(0,deadline-time.monotonic()))[0]:
            os.read(read_fd,4096)

if __name__=="__main__":
    run()
