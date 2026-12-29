use crate::{Cache, Token};
use std::io::{self, Read, Write};
use std::net::{IpAddr, TcpStream};
use std::sync::{Mutex, mpsc};
use std::time::{Duration, Instant};

const CLIENTS: usize = 8;
const PER_PEER: usize = 4;
const TIMEOUT: Duration = Duration::from_secs(1);
const BAD: &str = "400 Bad Request";
const UNAUTHORIZED: &str = "401 Unauthorized";
const METHOD: &str = "405 Method Not Allowed";
const SLOW: &str = "408 Request Timeout";

pub fn headers<'a>(
    socket: &mut TcpStream,
    buf: &'a mut [u8],
    deadline: Instant,
) -> Result<&'a str, &'static str> {
    let mut pos = 0;
    while pos < buf.len() {
        let left = deadline
            .checked_duration_since(Instant::now())
            .ok_or(SLOW)?;
        socket.set_read_timeout(Some(left)).map_err(|_| SLOW)?;
        let n = match socket.read(&mut buf[pos..]) {
            Ok(n) => n,
            Err(err) => match err.kind() {
                io::ErrorKind::Interrupted => continue,
                io::ErrorKind::TimedOut | io::ErrorKind::WouldBlock => return Err(SLOW),
                _ => return Err(BAD),
            },
        };
        if n == 0 {
            return Err(BAD);
        }
        if Instant::now() >= deadline {
            return Err(SLOW);
        }
        let start = pos.saturating_sub(3);
        pos += n;
        if let Some(end) = buf[start..pos].windows(4).position(|w| w == b"\r\n\r\n") {
            return std::str::from_utf8(&buf[..start + end]).map_err(|_| BAD);
        }
    }
    Err("431 Request Header Fields Too Large")
}

pub fn dns_name(name: &str) -> bool {
    name.len() <= 253
        && name.split('.').all(|label| {
            (1..=63).contains(&label.len())
                && !label.starts_with('-')
                && !label.ends_with('-')
                && label
                    .bytes()
                    .all(|b| b.is_ascii_alphanumeric() || b == b'-')
        })
}

fn valid_host(value: &str, local: IpAddr, hosts: &[String]) -> bool {
    let (host, suffix) = if let Some(v) = value.strip_prefix('[') {
        let Some((ip, tail)) = v.split_once(']') else {
            return false;
        };
        if ip.parse::<std::net::Ipv6Addr>().is_err() {
            return false;
        }
        (ip, tail)
    } else {
        value.split_at(value.find(':').unwrap_or(value.len()))
    };
    if !suffix.is_empty() {
        let Some(port) = suffix.strip_prefix(':') else {
            return false;
        };
        if !port.bytes().all(|b| b.is_ascii_digit()) || !matches!(port.parse::<u16>(), Ok(1..)) {
            return false;
        }
    }
    host.eq_ignore_ascii_case("localhost")
        || host.parse::<IpAddr>().is_ok_and(|ip| {
            ip.to_canonical().is_loopback() || ip.to_canonical() == local.to_canonical()
        })
        || hosts.iter().any(|name| host.eq_ignore_ascii_case(name))
}

fn authorize(
    request: &str,
    token: Option<&Token>,
    local: IpAddr,
    hosts: &[String],
) -> Result<(), &'static str> {
    let mut lines = request.split("\r\n");
    let mut first = lines.next().ok_or(BAD)?.split(' ');
    let method = first.next().ok_or(BAD)?;
    let path = first.next().ok_or(BAD)?;
    if !matches!(first.next(), Some("HTTP/1.0" | "HTTP/1.1")) || first.next().is_some() {
        return Err(BAD);
    }
    if method != "GET" {
        return Err(METHOD);
    }
    if path != "/healthz" {
        return Err("404 Not Found");
    }
    let mut auth = None;
    let mut host = None;
    for line in lines {
        let (key, value) = line.split_once(':').ok_or(BAD)?;
        if key.is_empty()
            || !key
                .bytes()
                .all(|b| b.is_ascii_alphanumeric() || b"!#$%&'*+-.^_`|~".contains(&b))
            || value.bytes().any(|b| b.is_ascii_control() && b != b'\t')
        {
            return Err(BAD);
        }
        let value = value.trim_matches([' ', '\t']);
        if key.eq_ignore_ascii_case("host") && host.replace(value).is_some() {
            return Err(BAD);
        }
        if key.eq_ignore_ascii_case("authorization") && auth.replace(value).is_some() {
            return Err(UNAUTHORIZED);
        }
        if key.eq_ignore_ascii_case("transfer-encoding")
            || (key.eq_ignore_ascii_case("content-length") && value != "0")
        {
            return Err(BAD);
        }
    }
    if let Some(expected) = token {
        let (scheme, secret) = auth.and_then(|s| s.split_once(' ')).ok_or(UNAUTHORIZED)?;
        let provided: &Token = secret.as_bytes().try_into().map_err(|_| UNAUTHORIZED)?;
        if !scheme.eq_ignore_ascii_case("bearer")
            || !constant_time_eq::constant_time_eq_64(expected, provided)
        {
            return Err(UNAUTHORIZED);
        }
    }
    if !valid_host(host.ok_or(BAD)?, local, hosts) {
        return Err(BAD);
    }
    Ok(())
}

fn handle(
    mut socket: TcpStream,
    deadline: Instant,
    cache: &Cache,
    token: Option<&Token>,
    hosts: &[String],
) -> io::Result<()> {
    let mut buf = [0; 8192];
    let local = socket.local_addr()?.ip();
    let result = headers(&mut socket, &mut buf, deadline)
        .and_then(|request| authorize(request, token, local, hosts));
    let status = result.err().unwrap_or("200 OK");
    let extra = match status {
        METHOD => "Allow: GET\r\n",
        UNAUTHORIZED => "WWW-Authenticate: Bearer\r\n",
        _ => "",
    };
    let snapshot = result.is_ok().then(|| cache.read().unwrap().response());
    let body = snapshot.as_deref().unwrap_or("");
    let reply = format!(
        "HTTP/1.1 {status}\r\n{extra}Content-Type: application/json\r\nContent-Length: {}\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n{body}",
        body.len()
    );
    socket.set_write_timeout(Some(Duration::from_millis(250)))?;
    socket.write_all(reply.as_bytes())
}

struct Slot<'a>(&'a Mutex<Vec<IpAddr>>, IpAddr);

impl<'a> Slot<'a> {
    fn take(peers: &'a Mutex<Vec<IpAddr>>, ip: IpAddr) -> Option<Self> {
        let ip = ip.to_canonical();
        let mut held = peers.lock().unwrap();
        if !ip.is_loopback() && held.iter().filter(|item| **item == ip).count() >= PER_PEER {
            return None;
        }
        held.push(ip);
        Some(Self(peers, ip))
    }
}

impl Drop for Slot<'_> {
    fn drop(&mut self) {
        let mut held = self.0.lock().unwrap();
        if let Some(index) = held.iter().position(|item| *item == self.1) {
            held.swap_remove(index);
        }
    }
}

pub fn serve(
    incoming: impl Iterator<Item = io::Result<TcpStream>>,
    cache: &Cache,
    token: Option<Token>,
    hosts: &[String],
) {
    let peers = Mutex::new(Vec::new());
    let (tx, rx) = mpsc::sync_channel::<(TcpStream, Instant, Slot)>(CLIENTS);
    let queue = Mutex::new(rx);
    std::thread::scope(|scope| {
        for _ in 0..CLIENTS {
            scope.spawn(|| {
                loop {
                    let request = queue.lock().unwrap().recv();
                    let Ok((socket, deadline, _slot)) = request else {
                        break;
                    };
                    let _ = handle(socket, deadline, cache, token.as_ref(), hosts);
                }
            });
        }
        for client in incoming {
            match client {
                Ok(socket) => {
                    let slot = socket
                        .peer_addr()
                        .ok()
                        .and_then(|addr| Slot::take(&peers, addr.ip()));
                    if let Some(slot) = slot {
                        let _ = tx.try_send((socket, Instant::now() + TIMEOUT, slot));
                    }
                }
                Err(_) => std::thread::sleep(Duration::from_millis(50)),
            }
        }
        drop(tx);
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn local_ip_and_dns_names() {
        let local = "192.0.2.5".parse().unwrap();
        assert!(valid_host("192.0.2.5:9180", local, &[]));
        assert!(!valid_host("192.0.2.6:9180", local, &[]));
        for name in [
            "*.local",
            "a..b",
            "-a",
            "a-",
            "http://host",
            "a:9180",
            "a\nb",
        ] {
            assert!(!dns_name(name));
        }
    }

    #[test]
    fn frozen_collection_becomes_degraded() {
        use crate::Snapshot;
        use std::net::TcpListener;
        use std::sync::{Arc, RwLock};
        let body: Arc<str> = r#"{"status":"online","metrics":{"load":1},"services":[]}"#.into();
        let cache = Arc::new(RwLock::new(Snapshot {
            measured: Instant::now(),
            body: body.clone(),
        }));
        assert_eq!(cache.read().unwrap().response(), body);
        cache.write().unwrap().measured -= Duration::from_secs(11);
        let listener = TcpListener::bind(("127.0.0.1", 0)).unwrap();
        let mut client = TcpStream::connect(listener.local_addr().unwrap()).unwrap();
        client
            .write_all(b"GET /healthz HTTP/1.1\r\nHost: localhost\r\n\r\n")
            .unwrap();
        let (socket, _) = listener.accept().unwrap();
        handle(socket, Instant::now() + TIMEOUT, &cache, None, &[]).unwrap();
        let mut response = String::new();
        client.read_to_string(&mut response).unwrap();
        assert!(response.starts_with("HTTP/1.1 200 OK"));
        assert!(response.contains(r#""status":"degraded""#));
        assert!(!response.contains("load"));
    }

    #[test]
    fn one_peer_cannot_take_all_slots() {
        let peers = Mutex::new(Vec::new());
        let [first, second, local] =
            ["192.0.2.1", "192.0.2.2", "127.0.0.1"].map(|ip| ip.parse::<IpAddr>().unwrap());
        let mut held: Vec<_> = (0..PER_PEER)
            .map(|_| Slot::take(&peers, first).unwrap())
            .collect();
        assert!(Slot::take(&peers, first).is_none());
        assert!(Slot::take(&peers, "::ffff:192.0.2.1".parse().unwrap()).is_none());
        assert!(Slot::take(&peers, second).is_some());
        let tunnel: Vec<_> = (0..CLIENTS * 2)
            .map(|_| Slot::take(&peers, local).unwrap())
            .collect();
        drop(tunnel);
        held.pop();
        assert!(Slot::take(&peers, first).is_some());
        drop(held);
        assert!(peers.lock().unwrap().is_empty());
    }
}
