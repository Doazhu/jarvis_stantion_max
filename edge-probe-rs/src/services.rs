use crate::{http, metrics, number};
use std::collections::HashMap;
use std::fs::{self, File};
use std::io::{BufRead, BufReader, Write};
use std::net::{Ipv4Addr, TcpStream};
use std::path::Path;
use std::time::{Duration, Instant};

pub struct Target {
    pub name: String,
    port: u16,
    http: bool,
}

impl Target {
    pub fn parse(value: &str, http: bool) -> Option<Self> {
        let (name, port) = value.split_once(':')?;
        let alnum = |b: u8| b.is_ascii_lowercase() || b.is_ascii_digit();
        if name.len() > 32
            || !alnum(*name.as_bytes().first()?)
            || !name.bytes().all(|b| alnum(b) || b"._-".contains(&b))
            || port.len() > 5
            || !port.bytes().all(|b| b.is_ascii_digit())
        {
            return None;
        }
        let port = port.parse().ok()?;
        (port != 0).then(|| Self {
            name: name.into(),
            port,
            http,
        })
    }

    fn ping(&self) -> Option<u64> {
        let timeout = Duration::from_millis(400);
        let start = Instant::now();
        let mut socket =
            TcpStream::connect_timeout(&(Ipv4Addr::LOCALHOST, self.port).into(), timeout).ok()?;
        if self.http {
            socket
                .set_write_timeout(Some(timeout.checked_sub(start.elapsed())?))
                .ok()?;
            write!(
                socket,
                "GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:{}\r\nConnection: close\r\n\r\n",
                self.port
            )
            .ok()?;
            let mut buf = [0; 8192];
            let response = http::headers(&mut socket, &mut buf, start + timeout).ok()?;
            let mut fields = response.lines().next()?.split_ascii_whitespace();
            if !matches!(fields.next()?, "HTTP/1.1" | "HTTP/1.0") || fields.next()? != "200" {
                return None;
            }
        }
        Some((start.elapsed().as_millis() as u64).max(1))
    }
}

#[derive(Default)]
pub struct Row {
    pub latency: Option<u64>,
    pid: Option<u32>,
    rss: Option<u64>,
    uptime: Option<u64>,
}

impl Row {
    pub fn json(&self, target: &Target) -> String {
        format!(
            r#"{{"name":"{}","pid":{},"port":{},"health":"{}","latency_ms":{},"rss_mib":{},"uptime_s":{}}}"#,
            target.name,
            number(self.pid),
            target.port,
            if self.latency.is_some() { "ok" } else { "down" },
            number(self.latency),
            number(self.rss),
            number(self.uptime)
        )
    }
}

fn listener(line: &str) -> Option<(u64, u16)> {
    let mut cols = line.split_ascii_whitespace();
    let (addr, port) = cols.nth(1)?.rsplit_once(':')?;
    if cols.nth(1)? != "0A"
        || !matches!(addr.len(), 8 | 32)
        || !matches!(
            u128::from_str_radix(addr, 16).ok()?,
            0 | 0x0100_007f | 0xffff_0000_0100_007f
        )
    {
        return None;
    }
    let inode = cols.nth(5)?.parse().ok()?;
    (inode != 0).then_some((inode, u16::from_str_radix(port, 16).ok()?))
}

fn owners(root: &Path, targets: &[Target]) -> HashMap<u16, u32> {
    let mut found = HashMap::new();
    if targets.is_empty() {
        return found;
    }
    let deadline = Instant::now() + Duration::from_millis(300);
    let mut sockets = HashMap::new();
    for table in ["net/tcp", "net/tcp6"] {
        let Ok(file) = File::open(root.join(table)) else {
            continue;
        };
        let mut reader = BufReader::new(file);
        let mut line = String::new();
        for _ in 0..8192 {
            line.clear();
            if !matches!(
                std::io::Read::take(&mut reader, 1024).read_line(&mut line),
                Ok(1..1024)
            ) {
                break;
            }
            if let Some((inode, port)) = listener(&line)
                && targets.iter().any(|t| t.port == port)
            {
                sockets.insert(inode, port);
                if sockets.len() >= 256 {
                    break;
                }
            }
        }
    }
    if sockets.is_empty() {
        return found;
    }
    let Ok(entries) = fs::read_dir(root) else {
        return found;
    };
    for entry in entries.flatten() {
        if Instant::now() >= deadline {
            break;
        }
        let Ok(pid) = entry.file_name().to_string_lossy().parse::<u32>() else {
            continue;
        };
        let Ok(fds) = fs::read_dir(entry.path().join("fd")) else {
            continue;
        };
        for fd in fds.flatten() {
            if Instant::now() >= deadline {
                return found;
            }
            let Ok(link) = fs::read_link(fd.path()) else {
                continue;
            };
            if let Some(inode) = link
                .to_str()
                .and_then(|s| s.strip_prefix("socket:["))
                .and_then(|s| s.strip_suffix(']'))
                .and_then(|s| s.parse::<u64>().ok())
                && let Some(port) = sockets.remove(&inode)
            {
                found.entry(port).or_insert(pid);
                if sockets.is_empty() {
                    return found;
                }
            }
        }
    }
    found
}

fn process(stat: &str, up: Option<f64>, page: u64, hz: u64) -> (Option<u64>, Option<u64>) {
    let Some((_, tail)) = stat.rsplit_once(") ") else {
        return (None, None);
    };
    let mut cols = tail.split_ascii_whitespace();
    let started = cols.nth(19).and_then(|n| n.parse::<u64>().ok());
    let rss = cols
        .nth(1)
        .and_then(|n| n.parse::<u64>().ok())
        .and_then(|pages| pages.checked_mul(page))
        .map(|bytes| (bytes >> 20).max(1));
    let seconds = started.zip(up).and_then(|(ticks, uptime)| {
        let age = uptime - ticks as f64 / hz as f64;
        (age >= 0.).then_some(age as u64)
    });
    (rss, seconds)
}

pub fn check(targets: &[Target], uptime: Option<f64>) -> Vec<Row> {
    let root = Path::new("/proc");
    let hz = unsafe { libc::sysconf(libc::_SC_CLK_TCK) };
    let page = unsafe { libc::sysconf(libc::_SC_PAGESIZE) };
    let mut rows: Vec<_> = targets.iter().map(|_| Row::default()).collect();
    std::thread::scope(|scope| {
        let mut jobs = Vec::new();
        for target in targets {
            jobs.push(
                std::thread::Builder::new()
                    .stack_size(128 * 1024)
                    .spawn_scoped(scope, || target.ping())
                    .ok(),
            );
        }
        let pids = owners(root, targets);
        for ((target, row), job) in targets.iter().zip(&mut rows).zip(jobs) {
            row.latency = job.and_then(|handle| handle.join().ok().flatten());
            row.pid = pids.get(&target.port).copied();
            if let Some(pid) = row.pid
                && page > 0
                && hz > 0
                && let Some(stat) = metrics::text(root.join(format!("{pid}/stat")), 4096)
            {
                (row.rss, row.uptime) = process(&stat, uptime, page as u64, hz as u64);
            }
        }
    });
    rows
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::tests::Fixture;
    use std::net::TcpListener;
    use std::os::unix::fs::symlink;

    #[test]
    fn ports_and_processes() {
        let fixture = Fixture::new("owners");
        let proc = &fixture.0;
        let target = Target::parse("piper:18095", false).unwrap();
        let line = format!(
            " 1: 0100007F:{:04X} 00000000:0000 0A 0:0 0:0 0 1000 0 12345 1",
            target.port
        );
        assert_eq!(listener(&line), Some((12345, target.port)));
        assert_eq!(listener(&line.replace(" 0A ", " 01 ")), None);
        assert_eq!(listener(&line.replace("0100007F", "bad")), None);
        assert_eq!(
            listener(&line.replace("0100007F", &"0".repeat(32))),
            Some((12345, target.port))
        );
        assert_eq!(listener(""), None);
        fs::create_dir_all(proc.join("net")).unwrap();
        fs::create_dir_all(proc.join("88/fd")).unwrap();
        fs::write(proc.join("net/tcp"), format!("bad\n{line}\n")).unwrap();
        symlink("socket:[12345]", proc.join("88/fd/3")).unwrap();
        assert_eq!(owners(proc, &[target]).get(&18095), Some(&88));
        let stat = format!("88 (a ) b) S {}5000 1 2048", "0 ".repeat(18));
        assert_eq!(process(&stat, Some(80.9), 4096, 100), (Some(8), Some(30)));
        assert_eq!(process(&stat, None, 16384, 100), (Some(32), None));
        assert_eq!(process("damaged", None, 0, 0), (None, None));
        let overflow = stat.replace("2048", &u64::MAX.to_string());
        assert_eq!(process(&overflow, None, 4096, 100), (None, None));
    }

    #[test]
    fn http_status_and_tcp() {
        for status in ["200 OK", "503 Unavailable"] {
            let listener = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
            let port = listener.local_addr().unwrap().port();
            let target = Target::parse(&format!("piper:{port}"), true).unwrap();
            let server = std::thread::spawn(move || {
                let (mut client, _) = listener.accept().unwrap();
                let mut buf = [0; 1024];
                let head = http::headers(
                    &mut client,
                    &mut buf,
                    Instant::now() + Duration::from_secs(1),
                )
                .unwrap();
                assert!(head.starts_with("GET /healthz HTTP/1.1\r\n"));
                write!(client, "HTTP/1.1 {status}\r\nContent-Length: 0\r\n\r\n").unwrap();
            });
            assert_eq!(target.ping().is_some(), status == "200 OK");
            server.join().unwrap();
        }
        let socket = TcpListener::bind((Ipv4Addr::LOCALHOST, 0)).unwrap();
        let target = Target::parse(
            &format!("one:{}", socket.local_addr().unwrap().port()),
            false,
        )
        .unwrap();
        let rows = check(&[target], None);
        assert!(rows[0].latency.is_some());
        #[cfg(target_os = "linux")]
        if fs::read_to_string("/proc/net/tcp").is_ok() {
            assert_eq!(rows[0].pid, Some(std::process::id()));
            assert!(rows[0].rss.is_some());
        }
    }
}
