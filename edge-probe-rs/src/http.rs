use crate::{Cache, Token};
use std::io::{self, Read, Write};
use std::net::TcpStream;
use std::sync::{Mutex, mpsc};
use std::time::{Duration, Instant};

const CLIENTS: usize = 8;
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
        let n = socket
            .read(&mut buf[pos..])
            .map_err(|err| match err.kind() {
                io::ErrorKind::TimedOut | io::ErrorKind::WouldBlock => SLOW,
                _ => BAD,
            })?;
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

fn authorize(request: &str, token: Option<&Token>) -> Result<(), &'static str> {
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
    Ok(())
}

fn handle(
    mut socket: TcpStream,
    deadline: Instant,
    cache: &Cache,
    token: Option<&Token>,
) -> io::Result<()> {
    let mut buf = [0; 8192];
    let result =
        headers(&mut socket, &mut buf, deadline).and_then(|request| authorize(request, token));
    let status = result.err().unwrap_or("200 OK");
    let extra = match status {
        METHOD => "Allow: GET\r\n",
        UNAUTHORIZED => "WWW-Authenticate: Bearer\r\n",
        _ => "",
    };
    let snapshot = result.is_ok().then(|| cache.read().unwrap().clone());
    let body = snapshot.as_deref().unwrap_or("");
    let reply = format!(
        "HTTP/1.1 {status}\r\n{extra}Content-Type: application/json\r\nContent-Length: {}\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n{body}",
        body.len()
    );
    socket.set_write_timeout(Some(Duration::from_millis(250)))?;
    socket.write_all(reply.as_bytes())
}

pub fn serve(
    incoming: impl Iterator<Item = io::Result<TcpStream>>,
    cache: &Cache,
    token: Option<Token>,
) {
    let (tx, rx) = mpsc::sync_channel(CLIENTS);
    let queue = Mutex::new(rx);
    std::thread::scope(|scope| {
        for _ in 0..CLIENTS {
            scope.spawn(|| {
                loop {
                    let request = queue.lock().unwrap().recv();
                    let Ok((socket, deadline)) = request else {
                        break;
                    };
                    let _ = handle(socket, deadline, cache, token.as_ref());
                }
            });
        }
        for client in incoming {
            match client {
                Ok(socket) => {
                    let _ = tx.try_send((socket, Instant::now() + TIMEOUT));
                }
                Err(_) => std::thread::sleep(Duration::from_millis(50)),
            }
        }
        drop(tx);
    });
}
