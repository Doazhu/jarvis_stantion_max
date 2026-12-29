import argparse, glob, ipaddress, json, os, re, socket, socketserver, threading, time
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler

def text(path):
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            return f.read(1 << 20)
    except OSError:
        return ""

def cpu_sample():
    row = text("/proc/stat").split("\n", 1)[0].split()
    if len(row) < 6 or row[0] != "cpu":
        return None
    ticks = [int(v) for v in row[1:9]]
    return sum(ticks), ticks[3] + ticks[4]

def temperature():
    backup = (None, "")
    for zone in sorted(glob.glob("/sys/class/thermal/thermal_zone*")):
        kind, raw = text(zone + "/type").strip().lower(), text(zone + "/temp").strip()
        if not re.fullmatch(r"-?\d+", raw) or not 1000 < int(raw) < 130000:
            continue
        value = int(raw) / 1000
        if re.search("cpu|soc|pkg|core", kind):
            return value, "soc"
        if backup[0] is None:
            backup = (value, "battery" if "batt" in kind else "")
    return backup

def metrics(cpu, uptime):
    mem = {k: int(v) // 1024 for k, v in re.findall(r"^(\w+):\s+(\d+) kB", text("/proc/meminfo"), re.M)}
    total, free = mem.get("MemTotal"), mem.get("MemAvailable")
    load = text("/proc/loadavg").split()
    temp, source = temperature()
    out = {"cpu_pct": cpu, "ram_total_mib": total, "ram_avail_mib": free,
           "ram_used_mib": None if total is None or free is None else max(0, total - free),
           "swap_free_mib": mem.get("SwapFree"), "swap_total_mib": mem.get("SwapTotal"),
           "temp_c": temp, "temp_source": source, "uptime_s": None if uptime is None else int(uptime),
           "load": float(load[0]) if load else None, "disk_free_mib": None, "disk_total_mib": None}
    try:
        disk = os.statvfs(os.path.dirname(os.path.abspath(__file__)))
        out["disk_free_mib"] = disk.f_bavail * disk.f_frsize >> 20
        out["disk_total_mib"] = disk.f_blocks * disk.f_frsize >> 20
    except OSError:
        pass
    return out

def owners(ports):
    inodes, found = {}, {}
    for row in (text("/proc/net/tcp") + text("/proc/net/tcp6")).splitlines():
        cell = row.split()
        port = int(cell[1].rsplit(":", 1)[1], 16) if len(cell) > 9 and cell[3] == "0A" else 0
        if port in ports:
            inodes["socket:[" + cell[9] + "]"] = port
    pids = sorted(int(p[6:]) for p in glob.glob("/proc/[0-9]*")) if inodes else []
    for pid in pids:
        try:
            for fd in os.scandir("/proc/%d/fd" % pid):
                port = inodes.get(os.readlink(fd.path))
                if port:
                    found.setdefault(port, pid)
        except OSError:
            continue
    return found

def service(item, pid, uptime):
    name, port = item
    out = {"name": name, "pid": pid, "port": port, "health": "down", "latency_ms": None, "rss_mib": None, "uptime_s": None}
    start = time.monotonic()
    try:
        socket.create_connection(("127.0.0.1", port), 0.4).close()
        out.update(health="ok", latency_ms=max(1, round((time.monotonic() - start) * 1000)))
    except OSError:
        pass
    stat = text("/proc/%d/stat" % pid).rpartition(") ")[2].split() if pid else []
    if len(stat) > 21:
        out["rss_mib"] = max(1, int(stat[21]) * os.sysconf("SC_PAGE_SIZE") >> 20)
        if uptime is not None:
            out["uptime_s"] = max(0, int(uptime - int(stat[19]) / os.sysconf("SC_CLK_TCK")))
    return out

class Probe:
    def __init__(self, services):
        self.services, self.lock, self.until, self.body = services, threading.Lock(), 0, b""
        self.cpu, self.pool = cpu_sample(), ThreadPoolExecutor(16)

    def read(self):
        with self.lock:
            if time.monotonic() >= self.until:
                self.body = json.dumps(self.build()).encode()
                self.until = time.monotonic() + 2
            return self.body

    def build(self):
        now, old, cpu = cpu_sample(), self.cpu, None
        if now and old and now[0] > old[0]:
            cpu = round(min(100, max(0, 100 * (1 - (now[1] - old[1]) / (now[0] - old[0])))), 1)
        self.cpu = now
        up = text("/proc/uptime").split()
        up = float(up[0]) if up else None
        pids = owners({port for _, port in self.services})
        rows = list(self.pool.map(lambda s: service(s, pids.get(s[1]), up), self.services))
        status = "online" if all(r["health"] == "ok" for r in rows) else "degraded"
        return {"status": status, "metrics": metrics(cpu, up), "services": rows}

class Handler(BaseHTTPRequestHandler):
    server_version, sys_version, timeout = "edge-probe", "", 5

    def __getattr__(self, name):
        if name.startswith("do_"):
            return lambda: self.reply(405)
        raise AttributeError(name)

    def do_GET(self):
        self.reply(200, self.server.probe.read()) if self.path == "/healthz" else self.reply(404)

    def reply(self, code, body=b""):
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        if code == 405:
            self.send_header("Allow", "GET")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass

class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = daemon_threads = True

    def handle_error(self, request, client_address):
        pass

def address(value):
    host, _, port = value.rpartition(":")
    try:
        family, _, _, _, where = socket.getaddrinfo(host.strip("[]") or "0.0.0.0", int(port), type=socket.SOCK_STREAM)[0]
        ip = ipaddress.ip_address(where[0].split("%")[0])
    except (OSError, ValueError, OverflowError):
        raise argparse.ArgumentTypeError("нужен HOST:PORT")
    if (getattr(ip, "ipv4_mapped", None) or ip).is_unspecified or not 0 < where[1] < 65536:
        raise argparse.ArgumentTypeError("нужен конкретный адрес и порт")
    return family, where

def target(value):
    name, _, port = value.rpartition(":")
    if not re.fullmatch(r"[a-z0-9][a-z0-9._-]{0,31}", name) or not re.fullmatch(r"[0-9]{1,5}", port) or not 0 < int(port) < 65536:
        raise argparse.ArgumentTypeError("нужен имя:порт")
    return name, int(port)

def main():
    args = argparse.ArgumentParser()
    args.add_argument("--bind", type=address, default="127.0.0.1:9180")
    args.add_argument("--service", type=target, action="append", default=[])
    opts = args.parse_args()
    if len(opts.service) > 16:
        args.error("не больше 16 сервисов")
    Server.address_family, where = opts.bind
    with Server(where, Handler) as server:
        server.probe = Probe(opts.service)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass

if __name__ == "__main__":
    main()
