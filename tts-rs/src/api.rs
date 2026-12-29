use crate::cfg::{self, Config};
use anyhow::{Result, ensure};
use nix::poll::{PollFd, PollFlags, poll};
use parking_lot::Mutex;
use sha2::{Digest, Sha256};
use socket2::{Domain, Socket, Type};
use std::{
    fs::{self, File},
    io::{self, Read, Write},
    net::{Ipv4Addr, Shutdown, SocketAddrV4, TcpListener, TcpStream},
    os::fd::AsFd,
    process::{Child, Command, Stdio},
    sync::{
        Arc,
        atomic::{AtomicBool, AtomicUsize, Ordering::SeqCst},
        mpsc::{self, Receiver, Sender},
    },
    thread,
    time::{Duration, Instant},
};
use subtle::ConstantTimeEq;

type Http<T> = std::result::Result<T, u16>;
const STREAM: &str = "audio/x-pcm;format=s16le;rate=22050;channels=1";
const STALL: Duration = Duration::from_secs(2);
const REQUEST: Duration = Duration::from_secs(3);
const HEAD_LIMIT: usize = 8192;
const MIN_SYNTH: Duration = Duration::from_secs(1);
#[cfg(test)]
const PROC: &str = "proc";
#[cfg(not(test))]
const PROC: &str = "/proc";
fn available() -> Result<usize> {
    cfg::metric(&format!("{PROC}/meminfo"), "MemAvailable:")
}

pub fn log_event(model: &str, start: Instant, reason: &str, size: usize, rtf: f64) {
    let ms = start.elapsed().as_secs_f64() * 1000.;
    let _ = writeln!(
        io::stdout().lock(),
        r#"{{"tts":"piper","model":"{model}","latency_ms":{ms:.1},"bytes":{size},"rtf":{rtf:.5},"reason":"{reason}"}}"#
    );
}
const PREFIX: &str = "Connection: close\r\nCache-Control: no-store\r\n";
fn status(code: u16) -> &'static str {
    match code {
        200 => "OK",
        400 => "Bad Request",
        401 => "Unauthorized",
        404 => "Not Found",
        413 => "Payload Too Large",
        415 => "Unsupported Media Type",
        417 => "Expectation Failed",
        429 => "Too Many Requests",
        502 => "Bad Gateway",
        503 => "Service Unavailable",
        504 => "Gateway Timeout",
        _ => "Not Implemented",
    }
}
fn reply(s: &mut impl Write, code: u16, body: &[u8], meta: Option<&str>) -> io::Result<()> {
    let content = if meta.is_some() {
        "audio/wav"
    } else {
        "application/json"
    };
    let mut out = format!(
        "HTTP/1.1 {code} {}\r\n{PREFIX}Content-Length: {}\r\nContent-Type: {content}\r\n{}\r\n",
        status(code),
        body.len(),
        meta.unwrap_or("")
    )
    .into_bytes();
    out.extend(body);
    s.write_all(&out)
}
fn refuse(mut s: &TcpStream, code: u16, linger: Duration) {
    if reply(&mut s, code, &[], None).is_err() || s.shutdown(Shutdown::Write).is_err() {
        return;
    }
    let mut rest = Incoming {
        socket: s,
        deadline: Instant::now() + linger,
    };
    let mut buf = [0; 4096];
    for _ in 0..32 {
        if !matches!(rest.read(&mut buf), Ok(1..)) {
            break;
        }
    }
}
fn gone(s: &TcpStream) -> bool {
    match s.peek(&mut [0]) {
        Ok(n) => n == 0,
        Err(e) => !matches!(
            e.kind(),
            io::ErrorKind::WouldBlock | io::ErrorKind::Interrupted
        ),
    }
}
struct Incoming<'a> {
    socket: &'a TcpStream,
    deadline: Instant,
}
impl Read for Incoming<'_> {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        loop {
            let left = self.deadline.saturating_duration_since(Instant::now());
            if left.is_zero() {
                return Err(io::ErrorKind::TimedOut.into());
            }
            self.socket.set_read_timeout(Some(left))?;
            match self.socket.read(buf) {
                Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
                _ if Instant::now() >= self.deadline => return Err(io::ErrorKind::TimedOut.into()),
                result => return result,
            }
        }
    }
}
struct Client<'a> {
    socket: &'a TcpStream,
    deadline: Instant,
}
impl Write for Client<'_> {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        let limit = self.deadline.min(Instant::now() + STALL);
        loop {
            let remaining = limit.saturating_duration_since(Instant::now());
            if remaining.is_zero() {
                return Err(io::ErrorKind::TimedOut.into());
            }
            match self.socket.write(buf) {
                Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
                Err(e) if e.kind() == io::ErrorKind::WouldBlock => {
                    let mut fds = [PollFd::new(self.socket.as_fd(), PollFlags::POLLOUT)];
                    let millis = remaining.as_nanos().div_ceil(1_000_000) as u16;
                    match poll(&mut fds, millis) {
                        Ok(0) => return Err(io::ErrorKind::TimedOut.into()),
                        Ok(_) | Err(nix::errno::Errno::EINTR) => continue,
                        Err(e) => return Err(e.into()),
                    }
                }
                result => return result,
            }
        }
    }
    fn flush(&mut self) -> io::Result<()> {
        self.socket.flush()
    }
}
enum Event {
    Frame(Vec<u8>),
    End(Http<String>),
}
fn deliver(s: &mut impl Write, stream: bool, rx: Receiver<Event>) -> io::Result<()> {
    let mut started = false;
    let mut pcm = Vec::new();
    for event in rx {
        match event {
            Event::Frame(buf) if stream => {
                if !started {
                    s.write_all(
                        format!("HTTP/1.1 200 OK\r\n{PREFIX}Content-Type: {STREAM}\r\nTransfer-Encoding: chunked\r\n\r\n")
                            .as_bytes(),
                    )?;
                    started = true;
                }
                for part in buf.chunks(16384) {
                    let mut chunk = format!("{:x}\r\n", part.len()).into_bytes();
                    chunk.extend(part);
                    chunk.extend(b"\r\n");
                    s.write_all(&chunk)?;
                }
            }
            Event::Frame(buf) => pcm.extend(buf),
            Event::End(Ok(_)) if started => return s.write_all(b"0\r\n\r\n"),
            Event::End(Ok(meta)) if !stream => return reply(s, 200, &wav(pcm), Some(&meta)),
            Event::End(Err(code)) if !started => return reply(s, code, &[], None),
            Event::End(_) => break,
        }
    }
    Ok(())
}
fn auth() -> io::Result<String> {
    Ok(fs::read_to_string("run/auth")?.trim().to_owned())
}
fn valid(b: &[u8], expected: &str) -> bool {
    b.len() == 71
        && b.starts_with(b"Bearer ")
        && bool::from(
            hex::encode(Sha256::digest(&b[7..]))
                .as_bytes()
                .ct_eq(expected.as_bytes()),
        )
}
enum Request {
    Health,
    Post(String, bool, Instant),
}
fn read_request(socket: &TcpStream, max: usize) -> Http<Request> {
    parse(
        &mut Incoming {
            socket,
            deadline: Instant::now() + REQUEST,
        },
        max,
    )
}
fn parse(s: &mut impl Read, max: usize) -> Http<Request> {
    let mut bytes = Vec::new();
    let mut buf = [0; 4096];
    let end = loop {
        let left = (HEAD_LIMIT - bytes.len()).min(buf.len());
        if left == 0 {
            return Err(400);
        }
        let n = s.read(&mut buf[..left]).map_err(|_| 400u16)?;
        if n == 0 {
            return Err(400);
        }
        let start = bytes.len().saturating_sub(3);
        bytes.extend(&buf[..n]);
        if let Some(i) = bytes[start..].windows(4).position(|x| x == b"\r\n\r\n") {
            break start + i + 4;
        }
    };
    let start = Instant::now();
    let mut headers = [httparse::EMPTY_HEADER; 100];
    let mut req = httparse::Request::new(&mut headers);
    if !req.parse(&bytes[..end]).map_err(|_| 400u16)?.is_complete() {
        return Err(400);
    }
    let all = |key: &str| {
        req.headers
            .iter()
            .filter(|h| h.name.eq_ignore_ascii_case(key))
            .map(|h| h.value)
            .collect::<Vec<_>>()
    };
    if all("Expect")
        .iter()
        .any(|v| v.eq_ignore_ascii_case(b"100-continue"))
    {
        return Err(417);
    }
    let stream = match (req.method, req.path) {
        (Some("GET"), Some("/healthz")) => return Ok(Request::Health),
        (Some("POST"), Some("/v1/tts")) => false,
        (Some("POST"), Some("/v1/tts/stream")) => true,
        (Some("POST" | "GET"), _) => return Err(404),
        _ => return Err(501),
    };
    let lengths = all("Content-Length");
    if !all("Transfer-Encoding").is_empty() || lengths.len() != 1 {
        return Err(400);
    }
    let tokens = all("Authorization");
    if tokens.len() != 1 || tokens[0].len() != 71 || !tokens[0].starts_with(b"Bearer ") {
        return Err(401);
    }
    if !valid(tokens[0], &auth().map_err(|_| 503u16)?) {
        return Err(401);
    }
    if !all("Content-Type").first().is_some_and(|v| {
        v.split(|b| *b == b';')
            .next()
            .is_some_and(|p| p.trim_ascii().eq_ignore_ascii_case(b"application/json"))
    }) {
        return Err(415);
    }
    let x = lengths[0];
    if x.len() > 5 || !x.iter().all(u8::is_ascii_digit) {
        return Err(400);
    }
    let n = std::str::from_utf8(x)
        .map_err(|_| 400u16)?
        .parse::<usize>()
        .map_err(|_| 400u16)?;
    if !(1..=2048).contains(&n) {
        return Err(413);
    }
    let mut body = vec![0; n];
    let got = (bytes.len() - end).min(n);
    body[..got].copy_from_slice(&bytes[end..end + got]);
    s.read_exact(&mut body[got..]).map_err(|_| 400u16)?;
    let v: serde_json::Value = serde_json::from_slice(&body).map_err(|_| 400u16)?;
    if v.as_object().is_none_or(|obj| obj.len() != 1) {
        return Err(400);
    }
    let q = cfg::text(v["text"].as_str().ok_or(400u16)?, max)?;
    Ok(Request::Post(q, stream, start))
}
fn wav(pcm: Vec<u8>) -> Vec<u8> {
    let n = pcm.len() as u32;
    let mut b = Vec::with_capacity(44 + pcm.len());
    b.extend(b"RIFF");
    b.extend((n + 36).to_le_bytes());
    b.extend(b"WAVEfmt ");
    b.extend(16u32.to_le_bytes());
    b.extend([1, 0, 1, 0]);
    b.extend(22050u32.to_le_bytes());
    b.extend(44100u32.to_le_bytes());
    b.extend([2, 0, 16, 0]);
    b.extend(b"data");
    b.extend(n.to_le_bytes());
    b.extend(pcm);
    b
}
struct Ticket<'a>(&'a AtomicUsize);
impl<'a> Ticket<'a> {
    #[allow(deprecated)]
    fn get(slots: &'a AtomicUsize, limit: usize) -> Http<Self> {
        slots
            .fetch_update(SeqCst, SeqCst, |v| (v < limit).then_some(v + 1))
            .map_err(|_| 429u16)?;
        Ok(Self(slots))
    }
}
impl Drop for Ticket<'_> {
    fn drop(&mut self) {
        self.0.fetch_sub(1, SeqCst);
    }
}
struct Worker(Child);
struct Audio {
    headers: String,
    pcm_bytes: usize,
    rtf: f64,
}
type Synthesis = std::result::Result<Audio, (u16, &'static str)>;
impl Drop for Worker {
    fn drop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
    }
}
struct State {
    c: Config,
    worker: Mutex<Worker>,
    status_path: String,
    synths: AtomicUsize,
    sockets: AtomicUsize,
    stop: Arc<AtomicBool>,
}
impl State {
    fn healthy(&self) -> bool {
        !self.stop.load(SeqCst)
            && self
                .worker
                .try_lock()
                .is_none_or(|mut w| matches!(w.0.try_wait(), Ok(None)))
    }
    fn pressure(&self) -> Http<()> {
        if self.stop.load(SeqCst) {
            return Err(503);
        }
        let peak = cfg::metric(&self.status_path, "VmHWM:").map_err(|_| 502u16)?;
        if available().unwrap_or(0) <= self.c.min_available_mib * 1024
            || peak > self.c.worker_max_rss_mib * 1024
        {
            return Err(503);
        }
        Ok(())
    }
    fn read(&self, w: &mut Worker, mut buf: &mut [u8], deadline: Instant) -> Http<()> {
        let pipe = w.0.stdout.as_mut().ok_or(502u16)?;
        while !buf.is_empty() {
            let left = deadline.saturating_duration_since(Instant::now());
            if left.is_zero() {
                return Err(504);
            }
            self.pressure()?;
            let mut fds = [PollFd::new(pipe.as_fd(), PollFlags::POLLIN)];
            match poll(&mut fds, left.as_millis().clamp(1, 70) as u16) {
                Ok(0) | Err(nix::errno::Errno::EINTR) => continue,
                Err(_) => return Err(502),
                Ok(_) => {}
            }
            let n = match pipe.read(buf) {
                Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
                Ok(0) | Err(_) => return Err(502),
                Ok(n) => n,
            };
            buf = &mut buf[n..];
        }
        Ok(())
    }
    fn header(&self, w: &mut Worker, deadline: Instant) -> Http<(u32, u32)> {
        let mut b = [0; 8];
        self.read(w, &mut b, deadline)?;
        Ok((
            u32::from_be_bytes(b[..4].try_into().unwrap()),
            u32::from_be_bytes(b[4..].try_into().unwrap()),
        ))
    }
    fn run(&self, w: &mut Worker, deadline: Instant, q: &str, tx: &Sender<Event>) -> Http<Audio> {
        if available().unwrap_or(0) <= self.c.soft_stop_mib * 1024 {
            return Err(503);
        }
        self.pressure()?;
        let pipe = w.0.stdin.as_mut().ok_or(502u16)?;
        writeln!(pipe, "{q}").map_err(|_| 502u16)?;
        let mut n = 0;
        let mut trim = 0;
        let us = loop {
            let (size, info) = self.header(w, deadline)?;
            if size == u32::MAX {
                return Err(503);
            }
            if size == 0 {
                break info;
            }
            n += size as usize;
            if size % 2 != 0 || n > 44100 * self.c.max_audio_s || info > 6615 {
                return Err(502);
            }
            trim = info;
            let mut buf = vec![0; size as usize];
            self.read(w, &mut buf, deadline)?;
            self.pressure()?;
            if Instant::now() >= deadline {
                return Err(504);
            }
            let _ = tx.send(Event::Frame(buf));
        };
        self.pressure()?;
        if Instant::now() >= deadline {
            return Err(504);
        }
        let duration = n as f64 / 44.1;
        let ms = us as f64 / 1000.;
        let rtf = ms / duration;
        if n == 0 || us == 0 || rtf >= 100. {
            return Err(502);
        }
        let trim = trim as f64 / 22.05;
        let headers = format!(
            "X-Piper-RTF: {rtf:.5}\r\nX-Piper-Gen-Ms: {ms:.2}\r\nX-Piper-Duration-Ms: {duration:.2}\r\nX-Piper-Trim-Ms: {trim:.2}\r\n"
        );
        Ok(Audio {
            headers,
            pcm_bytes: n,
            rtf,
        })
    }
    fn handle(&self, mut s: &TcpStream) -> Http<()> {
        let req = read_request(s, self.c.max_chars)?;
        let Request::Post(q, stream, start) = req else {
            if self.healthy() {
                let _ = reply(&mut s, 200, br#"{"ok":true}"#, None);
            } else {
                let _ = reply(&mut s, 503, br#"{"ok":false}"#, None);
            }
            return Ok(());
        };
        s.set_nonblocking(true).map_err(|_| 503u16)?;
        let (tx, rx) = mpsc::channel();
        thread::scope(|scope| {
            scope.spawn(move || {
                let result = self.synth(&q, start, &tx, || gone(s));
                let end = match result {
                    Ok(audio) => {
                        let bytes = audio.pcm_bytes + if stream { 0 } else { 44 };
                        log_event(&self.c.voice, start, "ok", bytes, audio.rtf);
                        Ok(audio.headers)
                    }
                    Err((code, reason)) => {
                        log_event(&self.c.voice, start, reason, 0, 0.);
                        Err(code)
                    }
                };
                let _ = tx.send(Event::End(end));
            });
            let playback = if stream { self.c.max_audio_s } else { 0 };
            let mut client = Client {
                socket: s,
                deadline: start
                    + Duration::from_secs_f64(self.c.timeout_s)
                    + Duration::from_secs(playback as u64)
                    + STALL,
            };
            let _ = deliver(&mut client, stream, rx);
        });
        Ok(())
    }
    fn synth(
        &self,
        q: &str,
        start: Instant,
        tx: &Sender<Event>,
        gone: impl Fn() -> bool,
    ) -> Synthesis {
        if !self.healthy() {
            return Err((503, "unavailable"));
        }
        let _ticket = Ticket::get(&self.synths, 2).map_err(|code| (code, "busy"))?;
        let deadline = start + Duration::from_secs_f64(self.c.timeout_s);
        let latest = deadline - MIN_SYNTH;
        let mut w = loop {
            if gone() || self.stop.load(SeqCst) {
                return Err((503, "unavailable"));
            }
            let step = Instant::now() + Duration::from_millis(20);
            if let Some(w) = self.worker.try_lock_until(step.min(latest)) {
                break w;
            }
            if Instant::now() >= latest {
                return Err((504, "queue_timeout"));
            }
        };
        if gone() || self.stop.load(SeqCst) {
            return Err((503, "unavailable"));
        }
        if Instant::now() >= latest {
            return Err((504, "queue_timeout"));
        }
        let result = self.run(&mut w, deadline, q, tx);
        if result.is_err() {
            self.stop.store(true, SeqCst);
            let _ = w.0.kill();
        }
        result.map_err(|code| {
            (
                code,
                match code {
                    504 => "timeout",
                    503 => "memory",
                    _ => "worker",
                },
            )
        })
    }
}
pub fn serve(c: Config) -> Result<()> {
    let mut worker = Command::new(std::env::current_exe()?);
    worker.arg("--worker");
    listen(c, 18095, worker, |pid| format!("{PROC}/{pid}/status"))
}
fn listen(c: Config, port: u16, mut worker: Command, status: fn(u32) -> String) -> Result<()> {
    let lock = File::options()
        .create(true)
        .append(true)
        .open("run/session.lock")?;
    lock.try_lock()?;
    ensure!(
        cfg::digest(&auth()?) && available()? >= c.min_start_mib * 1024,
        "запуск"
    );
    let stop = Arc::new(AtomicBool::new(false));
    for sig in [signal_hook::consts::SIGINT, signal_hook::consts::SIGTERM] {
        signal_hook::flag::register(sig, stop.clone())?;
    }
    let socket = Socket::new(Domain::IPV4, Type::STREAM, None)?;
    socket.set_reuse_address(true)?;
    socket.bind(&SocketAddrV4::new(Ipv4Addr::LOCALHOST, port).into())?;
    socket.listen(8)?;
    let server: TcpListener = socket.into();
    server.set_nonblocking(true)?;
    #[cfg(test)]
    lifecycle::publish_port(&server)?;
    let start = Instant::now();
    let child = worker
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .env("MALLOC_ARENA_MAX", "2")
        .env("MALLOC_TRIM_THRESHOLD_", "262144")
        .env_remove("MALLOC_MMAP_THRESHOLD_")
        .env("OMP_NUM_THREADS", "1")
        .env("LC_ALL", "C.UTF-8")
        .spawn()?;
    let pid = child.id();
    let st = Arc::new(State {
        c,
        status_path: status(pid),
        worker: Mutex::new(Worker(child)),
        stop,
        synths: 0.into(),
        sockets: 0.into(),
    });
    ensure!(
        st.header(
            &mut st.worker.lock(),
            Instant::now() + Duration::from_secs(16)
        ) == Ok((0, pid)),
        "запуск воркера"
    );
    let _ = fs::remove_file("run/ids.json.tmp");
    let mut ids = File::create_new("run/ids.json.tmp")?;
    writeln!(
        ids,
        "{}",
        serde_json::json!({"http":std::process::id(),"worker":pid})
    )?;
    ids.sync_all()?;
    fs::rename("run/ids.json.tmp", "run/ids.json")?;
    log_event(&st.c.voice, start, "ready", 0, 0.);
    let mut threads: Vec<thread::JoinHandle<()>> = vec![];
    while st.healthy() && available().unwrap_or(0) > st.c.min_available_mib * 1024 {
        threads.retain(|h| !h.is_finished());
        let mut fds = [PollFd::new(server.as_fd(), PollFlags::POLLIN)];
        match poll(&mut fds, 350u16) {
            Ok(0) | Err(nix::errno::Errno::EINTR) => continue,
            Ok(_) => {}
            Err(_) => {
                thread::sleep(Duration::from_millis(50));
                continue;
            }
        }
        let s = match server.accept() {
            Ok((s, _)) => s,
            Err(e)
                if matches!(
                    e.kind(),
                    io::ErrorKind::WouldBlock | io::ErrorKind::Interrupted
                ) =>
            {
                continue;
            }
            Err(_) => {
                thread::sleep(Duration::from_millis(50));
                continue;
            }
        };
        if s.set_nonblocking(false).is_err() {
            continue;
        }
        let _ = socket2::SockRef::from(&s).set_send_buffer_size(65536);
        let _ = s.set_write_timeout(Some(STALL));
        if st.sockets.fetch_add(1, SeqCst) >= 8 {
            st.sockets.fetch_sub(1, SeqCst);
            refuse(&s, 429, Duration::from_millis(20));
            continue;
        }
        let st = st.clone();
        threads.push(thread::spawn(move || {
            let _slot = Ticket(&st.sockets);
            if let Err(code) = st.handle(&s) {
                refuse(&s, code, Duration::from_millis(200));
            }
        }));
    }
    st.stop.store(true, SeqCst);
    drop(server);
    {
        let mut worker = st.worker.lock();
        let _ = worker.0.kill();
        let _ = worker.0.wait();
    }
    let _ = fs::remove_file("run/ids.json");
    let deadline = Instant::now() + STALL;
    while threads.iter().any(|t| !t.is_finished()) && Instant::now() < deadline {
        thread::sleep(Duration::from_millis(20));
    }
    Ok(())
}

#[cfg(test)]
mod lifecycle;

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn sec_slow_header_is_cut_off() {
        let server = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
        let mut client = TcpStream::connect(server.local_addr().unwrap()).unwrap();
        let (socket, _) = server.accept().unwrap();
        let (tx, rx) = mpsc::channel();
        let task = thread::spawn(move || tx.send(read_request(&socket, 360).err()).unwrap());
        let start = Instant::now();
        loop {
            let _ = client.write_all(b"a");
            if let Ok(error) = rx.recv_timeout(Duration::from_millis(500)) {
                assert_eq!(error, Some(400));
                break;
            }
            assert!(start.elapsed() < Duration::from_secs(4));
        }
        task.join().unwrap();
    }
    #[test]
    fn header_size_limit() {
        let prefix = "GET /healthz HTTP/1.1\r\nX-Pad: ";
        for size in [HEAD_LIMIT, HEAD_LIMIT + 1] {
            let head = format!("{prefix}{}\r\n\r\n", "x".repeat(size - prefix.len() - 4));
            assert_eq!(parse(&mut head.as_bytes(), 360).is_ok(), size <= HEAD_LIMIT);
        }
    }
    #[test]
    fn after_headers_never_finish_on_error() {
        for code in [502, 503, 504] {
            let (tx, rx) = mpsc::channel();
            tx.send(Event::Frame(vec![1, 2])).unwrap();
            tx.send(Event::End(Err(code))).unwrap();
            let mut wire = Vec::new();
            deliver(&mut wire, true, rx).unwrap();
            assert!(wire.starts_with(b"HTTP/1.1 200 "));
            assert!(wire.ends_with(b"2\r\n\x01\x02\r\n"));
            let (tx, rx) = mpsc::channel();
            tx.send(Event::End(Err(code))).unwrap();
            let mut wire = Vec::new();
            deliver(&mut wire, true, rx).unwrap();
            assert!(wire.starts_with(format!("HTTP/1.1 {code} ").as_bytes()));
        }
    }
    #[test]
    fn limits() {
        let n = AtomicUsize::new(0);
        let a = Ticket::get(&n, 2).unwrap();
        let _b = Ticket::get(&n, 2).unwrap();
        assert!(matches!(Ticket::get(&n, 2), Err(429)));
        drop(a);
        assert!(Ticket::get(&n, 2).is_ok());
    }
    #[test]
    fn wav_header() {
        let b = wav(vec![1, 2, 3, 4]);
        assert_eq!(b.len(), 48);
        assert_eq!(&b[24..28], &22050u32.to_le_bytes());
        assert_eq!(&b[40..44], &4u32.to_le_bytes());
    }
    #[test]
    fn routes() {
        assert!(matches!(
            parse(&mut &b"GET /healthz HTTP/1.1\r\n\r\n"[..], 3),
            Ok(Request::Health)
        ));
        assert!(matches!(
            parse(
                &mut &b"POST /v1/tts HTTP/1.1\r\nContent-Length: 2\r\n\r\n{}"[..],
                3
            ),
            Err(401)
        ));
        assert!(matches!(
            parse(
                &mut &b"POST /v1/tts HTTP/1.1\r\nContent-Length: 2\r\nContent-Length: 2\r\n\r\n{}"
                    [..],
                3
            ),
            Err(400)
        ));
    }
}
