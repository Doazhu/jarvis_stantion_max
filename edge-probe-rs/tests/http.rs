use std::fs;
use std::io::{Read, Write};
use std::net::{Ipv4Addr, SocketAddr, TcpListener, TcpStream};
use std::os::unix::fs::OpenOptionsExt;
use std::process::{Child, Command};
use std::thread::sleep;
use std::time::{Duration, Instant};

const GET: &str = "GET /healthz HTTP/1.1\r\nHost: localhost\r\n";

struct Probe(Child, SocketAddr);

impl Drop for Probe {
    fn drop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
    }
}

impl Probe {
    fn start(extra: &[&str]) -> Self {
        let addr = TcpListener::bind((Ipv4Addr::LOCALHOST, 0))
            .unwrap()
            .local_addr()
            .unwrap();
        let child = Command::new(env!("CARGO_BIN_EXE_edge-probe"))
            .arg("--bind")
            .arg(addr.to_string())
            .args(extra)
            .spawn()
            .unwrap();
        let mut probe = Self(child, addr);
        let start = Instant::now();
        loop {
            assert!(probe.0.try_wait().unwrap().is_none(), "ошибка запуска");
            if TcpStream::connect(addr).is_ok() {
                return probe;
            }
            assert!(start.elapsed() < Duration::from_secs(3));
            sleep(Duration::from_millis(5));
        }
    }

    fn connect(&self) -> TcpStream {
        let stream = TcpStream::connect(self.1).unwrap();
        stream
            .set_read_timeout(Some(Duration::from_secs(3)))
            .unwrap();
        stream
            .set_write_timeout(Some(Duration::from_secs(1)))
            .unwrap();
        stream
    }

    fn request(&self, request: &str, code: u16) -> String {
        let mut stream = self.connect();
        stream.write_all(request.as_bytes()).unwrap();
        let mut raw = String::new();
        stream.read_to_string(&mut raw).unwrap();
        let (headers, body) = raw.split_once("\r\n\r\n").unwrap();
        assert!(
            headers.starts_with(&format!("HTTP/1.1 {code} ")),
            "{headers}"
        );
        assert!(headers.contains(&format!("Content-Length: {}", body.len())));
        assert!(headers.contains("Connection: close"));
        if code == 405 {
            assert!(headers.contains("Allow: GET"))
        }
        if code != 200 {
            assert!(body.is_empty())
        }
        body.into()
    }

    #[cfg(target_os = "macos")]
    fn fds(&self) -> usize {
        let mut data = [0u8; 16384];
        let count = unsafe {
            libc::proc_pidinfo(
                self.0.id() as i32,
                libc::PROC_PIDLISTFDS,
                0,
                data.as_mut_ptr().cast(),
                data.len() as i32,
            )
        };
        assert!(count > 0);
        count as usize / size_of::<libc::proc_fdinfo>()
    }

    #[cfg(target_os = "linux")]
    fn fds(&self) -> usize {
        fs::read_dir(format!("/proc/{}/fd", self.0.id()))
            .unwrap()
            .count()
    }
}

#[test]
fn authorization_and_limits() {
    let path = std::env::temp_dir().join(format!("probe-http-{}", std::process::id()));
    let secret = "aB".repeat(32);
    fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .mode(0o600)
        .open(&path)
        .unwrap()
        .write_all(secret.as_bytes())
        .unwrap();
    let probe = Probe::start(&["--token-file", path.to_str().unwrap()]);
    fs::remove_file(path).unwrap();
    let valid = format!("autHorIzation: Bearer {secret}\r\n");
    let body = probe.request(&format!("{GET}{valid}\r\n"), 200);
    assert!(!body.contains(&secret));
    assert!(body.starts_with("{\"status\":\"online\",\"metrics\":{"));
    assert!(body.ends_with("},\"services\":[]}"));
    for field in [
        "cpu_pct",
        "net_rx_kib_s",
        "net_tx_kib_s",
        "ram_used_mib",
        "temp_source",
        "disk_total_mib",
    ] {
        assert!(body.contains(&format!("\"{field}\":")));
    }
    probe.request(&format!("{GET}\r\n"), 401);
    probe.request(&format!("{GET}{valid}{valid}\r\n"), 401);
    for wrong in [
        secret.to_ascii_lowercase(),
        secret[..63].into(),
        format!("{secret}0"),
        format!("b{}", &secret[1..]),
        format!("{}0", &secret[..63]),
    ] {
        probe.request(&format!("{GET}Authorization: Bearer {wrong}\r\n\r\n"), 401);
    }
    probe.request("GET / HTTP/1.1\r\n\r\n", 404);
    probe.request("POST /healthz HTTP/1.1\r\n\r\n", 405);
    probe.request(
        &format!("{GET}{valid}Transfer-Encoding: chunked\r\n\r\n"),
        400,
    );
    probe.request(&"x".repeat(8192), 431);
}

#[test]
fn slow_clients_and_service() {
    let slow = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
    slow.set_nonblocking(true).unwrap();
    let target = format!("slow:{}", slow.local_addr().unwrap().port());
    let probe = Probe::start(&["--http-service", &target]);
    let start = Instant::now();
    let _held = loop {
        if let Ok((socket, _)) = slow.accept() {
            break socket;
        }
        assert!(start.elapsed() < Duration::from_secs(2));
        sleep(Duration::from_millis(5));
    };
    let mut client = probe.connect();
    client.write_all(b"GET /he").unwrap();
    let start = Instant::now();
    let body = probe.request(&format!("{GET}\r\n"), 200);
    assert!(start.elapsed() < Duration::from_millis(300));
    assert!(body.contains("\"status\":\"degraded\""));
    assert!(body.contains("\"health\":\"down\""));
    for _ in 0..4 {
        sleep(Duration::from_millis(200));
        client.write_all(b"a").unwrap();
    }
    let mut reply = String::new();
    client.read_to_string(&mut reply).unwrap();
    assert!(reply.starts_with("HTTP/1.1 408 "));
    assert!(start.elapsed() < Duration::from_millis(1650));
    let body = probe.request(&format!("{GET}\r\n"), 200);
    assert!(body.contains("\"health\":\"down\""));
}

#[test]
fn host_must_match_the_listener_or_an_explicit_name() {
    let probe = Probe::start(&["--allow-host", "edge-02.local"]);
    for host in [
        "localhost",
        "127.0.0.1:9180",
        "[::1]",
        "[::1]:9180",
        "EDGE-02.LOCAL:9180",
    ] {
        probe.request(
            &format!("GET /healthz HTTP/1.1\r\nHost: {host}\r\n\r\n"),
            200,
        );
    }
    for host in [
        "edge-02.local.example",
        "edge-01.local",
        "192.0.2.1",
        "example.invalid",
        "localhost:0",
        "localhost:bad",
        "localhost@bad",
        "127.0.0.1.example",
        "[::1]x",
        "localhost\r\nHost: localhost",
    ] {
        probe.request(
            &format!("GET /healthz HTTP/1.1\r\nHost: {host}\r\n\r\n"),
            400,
        );
    }
    probe.request("GET /healthz HTTP/1.1\r\n\r\n", 400);
}

#[test]
fn bounded_connections() {
    let probe = Probe::start(&[]);
    probe.request(&format!("{GET}\r\n"), 200);
    let baseline = probe.fds();
    let clients: Vec<_> = (0..48).map(|_| probe.connect()).collect();
    sleep(Duration::from_millis(100));
    assert!(probe.fds() <= baseline + 16);
    drop(clients);
    let start = Instant::now();
    while probe.fds() > baseline {
        assert!(start.elapsed() < Duration::from_secs(2));
        sleep(Duration::from_millis(10));
    }
    probe.request(&format!("{GET}\r\n"), 200);
}

#[test]
fn thousand_requests() {
    let probe = Probe::start(&[]);
    let req = format!("{GET}\r\n");
    probe.request(&req, 200);
    let before = probe.fds();
    let start = Instant::now();
    for _ in 0..1000 {
        assert!(probe.request(&req, 200).contains("\"status\":\"online\""));
    }
    let after = probe.fds();
    eprintln!("1000 GET: {:?}, fd {before} -> {after}", start.elapsed());
    assert_eq!(before, after);
}
