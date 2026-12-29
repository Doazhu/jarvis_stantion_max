use crate::cfg::{self, Config};
use anyhow::{Result, ensure};
use nix::poll::{PollFd, PollFlags, poll};
use parking_lot::Mutex;
use sha2::{Digest, Sha256};
use socket2::{Domain, Socket, Type};
use std::{
    fs::{self, File},
    io::{self, Read, Write},
    net::{Ipv4Addr, SocketAddrV4, TcpListener, TcpStream},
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
    write!(
        s,
        "HTTP/1.1 {code} {}\r\n{PREFIX}Content-Length: {}\r\nContent-Type: {content}\r\n{}\r\n",
        status(code),
        body.len(),
        meta.unwrap_or("")
    )?;
    s.write_all(body)
}
struct Client<'a> {
    socket: &'a mut TcpStream,
    remaining: Duration,
}
impl Write for Client<'_> {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        if self.remaining.is_zero() {
            return Err(io::ErrorKind::TimedOut.into());
        }
        self.socket.set_write_timeout(Some(self.remaining))?;
        let start = Instant::now();
        let written = self.socket.write(buf);
        self.remaining = self.remaining.saturating_sub(start.elapsed());
        written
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
                    write!(
                        s,
                        "HTTP/1.1 200 OK\r\n{PREFIX}Content-Type: {STREAM}\r\nTransfer-Encoding: chunked\r\n\r\n"
                    )?;
                    started = true;
                }
                for part in buf.chunks(16384) {
                    write!(s, "{:x}\r\n", part.len())?;
                    s.write_all(part)?;
                    s.write_all(b"\r\n")?;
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
fn parse(s: &mut impl Read, max: usize) -> Http<Request> {
    let mut bytes = Vec::new();
    let mut buf = [0; 4096];
    let end = loop {
        let n = s.read(&mut buf).map_err(|_| 400u16)?;
        if n == 0 {
            return Err(400);
        }
        let start = bytes.len().saturating_sub(3);
        bytes.extend(&buf[..n]);
        if let Some(i) = bytes[start..].windows(4).position(|x| x == b"\r\n\r\n") {
            break start + i + 4;
        }
        if bytes.len() > 65536 {
            return Err(400);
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
impl Drop for Worker {
    fn drop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
    }
}
struct State {
    c: Config,
    worker: Mutex<Worker>,
    pid: u32,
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
        if self.stop.load(SeqCst)
            || cfg::available().unwrap_or(0) <= self.c.min_available_mib * 1024
            || cfg::metric(&format!("/proc/{}/status", self.pid), "VmHWM:").unwrap_or(usize::MAX)
                > self.c.worker_max_rss_mib * 1024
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
            if poll(&mut fds, left.as_millis().clamp(1, 70) as u16).map_err(|_| 502u16)? == 0 {
                continue;
            }
            let n = pipe.read(buf).map_err(|_| 502u16)?;
            if n == 0 {
                return Err(502);
            }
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
    fn run(&self, w: &mut Worker, deadline: Instant, q: &str, tx: &Sender<Event>) -> Http<String> {
        if cfg::available().unwrap_or(0) <= self.c.soft_stop_mib * 1024 {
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
        Ok(format!(
            "X-Piper-RTF: {rtf:.5}\r\nX-Piper-Gen-Ms: {ms:.2}\r\nX-Piper-Duration-Ms: {duration:.2}\r\nX-Piper-Trim-Ms: {trim:.2}\r\n"
        ))
    }
    fn handle(&self, s: &mut TcpStream) -> Http<()> {
        let req = parse(s, self.c.max_chars)?;
        let Request::Post(q, stream, start) = req else {
            if self.healthy() {
                let _ = reply(s, 200, br#"{"ok":true}"#, None);
            } else {
                let _ = reply(s, 503, br#"{"ok":false}"#, None);
            }
            return Ok(());
        };
        let (tx, rx) = mpsc::channel();
        thread::scope(|scope| {
            scope.spawn(move || {
                let result = self.synth(&q, start, &tx);
                let _ = tx.send(Event::End(result));
            });
            let mut client = Client {
                socket: s,
                remaining: Duration::from_secs(2),
            };
            let _ = deliver(&mut client, stream, rx);
        });
        Ok(())
    }
    fn synth(&self, q: &str, start: Instant, tx: &Sender<Event>) -> Http<String> {
        if !self.healthy() {
            return Err(503);
        }
        let _ticket = Ticket::get(&self.synths, 2)?;
        let deadline = start + Duration::from_secs_f64(self.c.timeout_s);
        let mut w = self.worker.try_lock_until(deadline).ok_or(504u16)?;
        if self.stop.load(SeqCst) {
            return Err(503);
        }
        if deadline.saturating_duration_since(Instant::now()) < Duration::from_millis(100) {
            return Err(504);
        }
        let result = self.run(&mut w, deadline, q, tx);
        if result.is_err() {
            self.stop.store(true, SeqCst);
            let _ = w.0.kill();
        }
        result
    }
}
pub fn serve(c: Config) -> Result<()> {
    let lock = File::options()
        .create(true)
        .append(true)
        .open("run/session.lock")?;
    lock.try_lock()?;
    ensure!(
        cfg::digest(&auth()?) && cfg::available()? >= c.min_start_mib * 1024,
        "запуск"
    );
    let stop = Arc::new(AtomicBool::new(false));
    for sig in [signal_hook::consts::SIGINT, signal_hook::consts::SIGTERM] {
        signal_hook::flag::register(sig, stop.clone())?;
    }
    let socket = Socket::new(Domain::IPV4, Type::STREAM, None)?;
    socket.set_reuse_address(true)?;
    socket.bind(&SocketAddrV4::new(Ipv4Addr::LOCALHOST, 18095).into())?;
    socket.listen(8)?;
    let server: TcpListener = socket.into();
    let child = Command::new(std::env::current_exe()?)
        .arg("--worker")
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
        pid,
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
    let mut ids = File::create_new("run/ids.json.tmp")?;
    writeln!(
        ids,
        "{}",
        serde_json::json!({"http":std::process::id(),"worker":pid})
    )?;
    ids.sync_all()?;
    fs::rename("run/ids.json.tmp", "run/ids.json")?;
    let mut threads: Vec<thread::JoinHandle<()>> = vec![];
    while st.healthy() && cfg::available().unwrap_or(0) > st.c.min_available_mib * 1024 {
        threads.retain(|h| !h.is_finished());
        let mut fds = [PollFd::new(server.as_fd(), PollFlags::POLLIN)];
        if !matches!(poll(&mut fds, 350u16), Ok(1)) {
            continue;
        }
        let Ok((mut s, _)) = server.accept() else {
            break;
        };
        let _ = socket2::SockRef::from(&s).set_send_buffer_size(65536);
        let _ = s.set_write_timeout(Some(Duration::from_secs(2)));
        let _ = s.set_read_timeout(Some(Duration::from_secs(2)));
        if st.sockets.fetch_add(1, SeqCst) >= 8 {
            st.sockets.fetch_sub(1, SeqCst);
            let _ = reply(&mut s, 429, &[], None);
            continue;
        }
        let st = st.clone();
        threads.push(thread::spawn(move || {
            let _slot = Ticket(&st.sockets);
            if let Err(code) = st.handle(&mut s) {
                let _ = reply(&mut s, code, &[], None);
            }
        }));
    }
    st.stop.store(true, SeqCst);
    let _ = st.worker.lock().0.kill();
    let _ = fs::remove_file("run/ids.json");
    for t in threads {
        let _ = t.join();
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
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
