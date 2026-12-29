use super::*;
use serde_json::{Value, json};
use std::net::SocketAddr;
use std::path::{Path, PathBuf};
use std::thread::sleep;

pub(super) fn publish_port(server: &TcpListener) -> io::Result<()> {
    fs::write("run/port.tmp", server.local_addr()?.port().to_string())?;
    fs::rename("run/port.tmp", "run/port")
}

#[test]
fn daemon_fixture() {
    if std::env::var_os("TTS_RS_TEST_DAEMON").is_none() {
        return;
    }
    let c = serde_json::from_value(json!({
        "voice":"puriso","models":{},"port":18095,"threads":1,"max_chars":320,
        "sentence_silence_ms":140,"keep_leading_ms":25,"max_audio_s":12,
        "min_start_mib":950,"soft_stop_mib":500,"min_available_mib":420,
        "worker_max_rss_mib":320,"length_scale":1,"noise_scale":0.6,"noise_w":0.8,
        "volume":0.8,"timeout_s":4.0,"trim_leading_silence":true
    }))
    .unwrap();
    let mut worker = Command::new("python3");
    worker
        .arg("-I")
        .arg("-B")
        .arg(Path::new(env!("CARGO_MANIFEST_DIR")).join("src/api/fixture.py"));
    listen(c, 0, worker, |_| "proc/status".into()).unwrap();
}

fn until(mut done: impl FnMut() -> bool, timeout: Duration) {
    let start = Instant::now();
    while !done() {
        assert!(start.elapsed() < timeout, "превышено время ожидания");
        sleep(Duration::from_millis(10));
    }
}
struct Daemon {
    child: Child,
    dir: PathBuf,
    addr: SocketAddr,
}
impl Drop for Daemon {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
        let _ = fs::remove_dir_all(&self.dir);
    }
}
impl Daemon {
    fn new(label: &str) -> Self {
        let dir = std::env::temp_dir().join(format!("tts-test-{}-{label}", std::process::id()));
        fs::create_dir(&dir).unwrap();
        fs::create_dir(dir.join("run")).unwrap();
        fs::create_dir(dir.join("proc")).unwrap();
        fs::write(dir.join("proc/meminfo"), b"MemAvailable: 4000000 kB\n").unwrap();
        fs::write(dir.join("proc/status"), b"VmHWM: 2048 kB\n").unwrap();
        fs::write(
            dir.join("run/auth"),
            hex::encode(Sha256::digest([b'a'; 64])),
        )
        .unwrap();
        fs::write(dir.join("run/ids.json.tmp"), "partial").unwrap();
        let child = Command::new(std::env::current_exe().unwrap())
            .current_dir(&dir)
            .env("TTS_RS_TEST_DAEMON", "1")
            .args([
                "--exact",
                "api::lifecycle::daemon_fixture",
                "--nocapture",
                "--quiet",
            ])
            .stdout(File::create(dir.join("events")).unwrap())
            .spawn()
            .unwrap();
        let mut d = Self {
            child,
            dir,
            addr: (Ipv4Addr::LOCALHOST, 0).into(),
        };
        let port_file = d.dir.join("run/port");
        until(
            || {
                assert!(d.child.try_wait().unwrap().is_none());
                port_file.is_file() && d.dir.join("run/ids.json").is_file()
            },
            Duration::from_secs(5),
        );
        let port = fs::read_to_string(port_file).unwrap().parse().unwrap();
        assert_ne!(port, 0);
        assert!(!d.dir.join("run/port.tmp").exists());
        d.addr.set_port(port);
        let ids: Value =
            serde_json::from_slice(&fs::read(d.dir.join("run/ids.json")).unwrap()).unwrap();
        assert_eq!(ids["http"], d.child.id());
        assert!(!d.dir.join("run/ids.json.tmp").exists());
        d
    }
    fn connect(&self) -> TcpStream {
        let socket = TcpStream::connect(self.addr).unwrap();
        socket
            .set_read_timeout(Some(Duration::from_secs(6)))
            .unwrap();
        socket
            .set_write_timeout(Some(Duration::from_secs(2)))
            .unwrap();
        socket
    }
    fn post(&self, code: &str, stream: bool) -> TcpStream {
        let mut s = if stream {
            let socket =
                socket2::Socket::new(socket2::Domain::IPV4, socket2::Type::STREAM, None).unwrap();
            socket.set_recv_buffer_size(16384).unwrap();
            socket
                .set_read_timeout(Some(Duration::from_secs(6)))
                .unwrap();
            socket
                .set_write_timeout(Some(Duration::from_secs(2)))
                .unwrap();
            socket.connect(&self.addr.into()).unwrap();
            socket.into()
        } else {
            self.connect()
        };
        let path = if stream { "/v1/tts/stream" } else { "/v1/tts" };
        let body = json!({"text":code}).to_string();
        let request = format!(
            "POST {path} HTTP/1.1\r\nHost: localhost\r\nAuthorization: Bearer {}\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{body}",
            "a".repeat(64),
            body.len()
        );
        s.write_all(request.as_bytes()).unwrap();
        s
    }
    fn done(&mut self) {
        until(
            || self.child.try_wait().unwrap().is_some(),
            Duration::from_secs(4),
        );
        assert!(self.child.wait().unwrap().success());
        assert!(!self.dir.join("run/ids.json").exists());
    }
    fn stop(&mut self) {
        assert_eq!(
            unsafe { nix::libc::kill(self.child.id() as i32, signal_hook::consts::SIGTERM) },
            0
        );
        self.done();
    }
    fn hold(&self) -> TcpStream {
        let s = self.post("1", false);
        until(|| self.dir.join("busy").exists(), Duration::from_secs(1));
        s
    }
    fn release(&self) {
        File::create(self.dir.join("release")).unwrap();
    }
    fn events(&self) -> Vec<Value> {
        fs::read_to_string(self.dir.join("events"))
            .unwrap()
            .lines()
            .filter_map(|l| serde_json::from_str(l.get(l.find('{')?..)?).ok())
            .collect()
    }
}

fn response(mut socket: TcpStream, code: u16) -> Vec<u8> {
    let mut bytes = vec![];
    socket.read_to_end(&mut bytes).unwrap();
    assert!(bytes.starts_with(format!("HTTP/1.1 {code} ").as_bytes()));
    if code != 200 {
        assert!(bytes.ends_with(b"\r\n\r\n"));
        assert!(bytes.windows(17).any(|s| s == b"Content-Length: 0"));
    }
    bytes
}

#[test]
fn large_body_complete_refusal_and_ready() {
    let mut d = Daemon::new("oversized");
    for _ in 0..8 {
        response(d.post(&"0".repeat(60000), false), 413);
    }
    let audio = response(d.post("0", false), 200);
    assert!(audio.ends_with(&[1; 4410]));
    d.stop();
    let events = d.events();
    assert_eq!(events.len(), 2);
    assert_eq!(events[0]["reason"], "ready");
    assert_eq!(events[1]["reason"], "ok");
    assert_eq!(events[1]["rtf"], 0.25);
    assert_eq!(events[1]["bytes"], 4454);
    assert_eq!(events[1].as_object().unwrap().len(), 6);
    assert!(events[1].get("text").is_none());
    let raw = fs::read_to_string(d.dir.join("events")).unwrap();
    let event = raw
        .lines()
        .find(|l| l.contains("\"reason\":\"ok\""))
        .unwrap();
    eprintln!("{}", &event[event.find('{').unwrap()..]);
}

#[test]
fn slow_request_is_bounded_and_shutdown_exits() {
    let mut d = Daemon::new("slow");
    let drip = |mut s: TcpStream| {
        thread::spawn(move || {
            for _ in 0..25 {
                if s.write_all(b"a").is_err() {
                    break;
                }
                sleep(Duration::from_millis(200));
            }
        })
    };
    let first = d.connect();
    let send = drip(first.try_clone().unwrap());
    let start = Instant::now();
    response(first, 400);
    assert!(start.elapsed() < Duration::from_secs(4));
    send.join().unwrap();
    let slow = drip(d.connect());
    sleep(Duration::from_millis(100));
    d.stop();
    slow.join().unwrap();
}

#[test]
fn abandoned_queue_does_not_synthesize() {
    let mut d = Daemon::new("cancel");
    let first = d.hold();
    let second = d.post("2", true);
    sleep(Duration::from_millis(100));
    response(d.post("0", false), 429);
    drop(second);
    until(
        || d.events().iter().any(|e| e["reason"] == "unavailable"),
        Duration::from_secs(1),
    );
    let third = d.post("0", false);
    d.release();
    response(first, 200);
    response(third, 200);
    assert!(!d.dir.join("unexpected").exists());
    d.stop();
}

#[test]
fn queue_timeout_preserves_worker() {
    let mut d = Daemon::new("late");
    let first = d.hold();
    response(d.post("2", false), 504);
    d.release();
    response(first, 200);
    response(d.post("0", false), 200);
    assert!(!d.dir.join("unexpected").exists());
    assert!(d.events().iter().any(|e| e["reason"] == "queue_timeout"));
    d.stop();
}

#[test]
fn zombie_and_exit_return_bad_gateway() {
    for code in ["3", "4"] {
        let mut d = Daemon::new(code);
        let mut slow = d.connect();
        slow.write_all(b"GET /").unwrap();
        response(d.post(code, false), 502);
        d.done();
        assert!(d.events().iter().any(|e| e["reason"] == "worker"));
    }
}

#[test]
fn stalled_reader_does_not_receive_a_trailer() {
    let mut d = Daemon::new("stalled");
    let mut socket = d.post("5", true);
    let mut first = [0; 128];
    socket.read_exact(&mut first).unwrap();
    assert!(first.starts_with(b"HTTP/1.1 200 "));
    sleep(STALL + Duration::from_millis(600));
    let mut tail = Vec::new();
    socket.read_to_end(&mut tail).unwrap();
    assert!(!tail.ends_with(b"0\r\n\r\n"));
    response(d.post("0", false), 200);
    d.stop();
}

#[test]
fn steady_slow_progress_finishes_stream() {
    let mut d = Daemon::new("stream");
    let mut socket = d.post("5", true);
    let mut part = [0u8; 16384];
    let mut body = Vec::new();
    loop {
        let n = socket.read(&mut part).unwrap();
        if n == 0 {
            break;
        }
        body.extend_from_slice(&part[..n]);
        sleep(Duration::from_millis(125));
    }
    assert!(body.ends_with(b"0\r\n\r\n"));
    assert_eq!(body.iter().filter(|&&b| b == 1).count(), 441000);
    d.stop();
}
