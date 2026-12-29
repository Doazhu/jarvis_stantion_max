mod http;
mod metrics;
mod services;
#[cfg(test)]
mod tests;

use std::fs::OpenOptions;
use std::io::{self, Read};
use std::net::{Ipv4Addr, SocketAddr, TcpListener};
use std::os::unix::fs::{MetadataExt, OpenOptionsExt};
use std::path::Path;
use std::process::ExitCode;
use std::sync::{Arc, RwLock};
use std::time::{Duration, Instant};

type Token = [u8; 64];
type Cache = Arc<RwLock<Snapshot>>;
struct Snapshot {
    measured: Instant,
    body: Arc<str>,
}
impl Snapshot {
    fn response(&self) -> Arc<str> {
        if self.measured.elapsed() > Duration::from_secs(10) {
            return r#"{"status":"degraded","metrics":{},"services":[]}"#.into();
        }
        self.body.clone()
    }
}
const INTERVAL: Duration = Duration::from_secs(2);
const USAGE: &str = "edge-probe [--bind IP:порт] [--allow-host имя] [--token-file файл] [--service имя:порт] [--http-service имя:порт]";

fn load_token(path: &Path) -> Option<Token> {
    let file = OpenOptions::new()
        .read(true)
        .custom_flags(libc::O_NOFOLLOW | libc::O_NONBLOCK | libc::O_NOCTTY)
        .open(path)
        .ok()?;
    let meta = file.metadata().ok()?;
    if !meta.is_file() || meta.uid() != unsafe { libc::geteuid() } || meta.mode() & 0o7777 != 0o600
    {
        return None;
    }
    let mut raw = Vec::with_capacity(67);
    file.take(67).read_to_end(&mut raw).ok()?;
    let bytes = raw
        .strip_suffix(b"\r\n")
        .or_else(|| raw.strip_suffix(b"\n"))
        .unwrap_or(&raw);
    if !bytes.iter().all(u8::is_ascii_hexdigit) {
        return None;
    }
    bytes.try_into().ok()
}

struct Config {
    bind: SocketAddr,
    hosts: Vec<String>,
    token: Option<Token>,
    services: Vec<services::Target>,
}

fn parse(mut args: impl Iterator<Item = String>) -> Result<Config, &'static str> {
    let mut bind = None;
    let mut hosts = Vec::new();
    let mut token = None;
    let mut targets: Vec<services::Target> = Vec::new();
    while let Some(flag) = args.next() {
        let value = args.next().ok_or(USAGE)?;
        match flag.as_str() {
            "--allow-host" if hosts.len() < 16 && http::dns_name(&value) => {
                hosts.push(value.to_ascii_lowercase())
            }
            "--bind" if bind.is_none() => {
                bind = Some(value.parse::<SocketAddr>().map_err(|_| USAGE)?)
            }
            "--token-file" if token.is_none() => {
                token = Some(
                    load_token(Path::new(&value))
                        .ok_or("Нужен свой обычный файл 0600 с 64 hex-знаками")?,
                );
            }
            "--service" | "--http-service" if targets.len() < 16 => {
                let target =
                    services::Target::parse(&value, flag == "--http-service").ok_or(USAGE)?;
                if targets.iter().any(|item| item.name == target.name) {
                    return Err("Имя сервиса повторяется");
                }
                targets.push(target);
            }
            _ => return Err(USAGE),
        }
    }
    let bind = bind.unwrap_or_else(|| (Ipv4Addr::LOCALHOST, 9180).into());
    if bind.port() == 0 || bind.ip().to_canonical().is_unspecified() || bind.ip().is_multicast() {
        return Err("Нужен конкретный адрес и порт");
    }
    if bind.ip() != Ipv4Addr::LOCALHOST && token.is_none() {
        return Err("Для другого адреса нужен --token-file");
    }
    Ok(Config {
        bind,
        hosts,
        token,
        services: targets,
    })
}

fn snapshot(
    metrics: &metrics::Metrics,
    targets: &[services::Target],
    rows: &[services::Row],
) -> Arc<str> {
    let status = if rows.iter().all(|row| row.latency.is_some()) {
        "online"
    } else {
        "degraded"
    };
    let services = targets
        .iter()
        .zip(rows)
        .map(|(target, row)| row.json(target))
        .collect::<Vec<_>>()
        .join(",");
    format!(
        r#"{{"status":"{status}","metrics":{},"services":[{services}]}}"#,
        metrics.json()
    )
    .into()
}

fn number(value: Option<impl std::fmt::Display>) -> String {
    value.map_or_else(|| "null".into(), |n| n.to_string())
}

fn run(config: Config) -> io::Result<()> {
    let listener = TcpListener::bind(config.bind)?;
    let pending: Vec<_> = config
        .services
        .iter()
        .map(|_| services::Row::default())
        .collect();
    let first = Snapshot {
        measured: Instant::now(),
        body: snapshot(&metrics::Metrics::default(), &config.services, &pending),
    };
    let cache = Arc::new(RwLock::new(first));
    let writer = cache.clone();
    std::thread::scope(|scope| {
        scope.spawn(move || {
            let mut previous = None;
            let mut owners = services::Owners::default();
            loop {
                let measured = Instant::now();
                let deadline = measured + INTERVAL;
                let current = metrics::collect(&mut previous);
                let rows = services::check(&config.services, current.uptime, &mut owners);
                let body = snapshot(&current, &config.services, &rows);
                *writer.write().unwrap() = Snapshot { measured, body };
                std::thread::sleep(deadline.saturating_duration_since(Instant::now()));
            }
        });
        http::serve(listener.incoming(), &cache, config.token, &config.hosts)
    });
    Ok(())
}

fn main() -> ExitCode {
    let mut args = std::env::args().skip(1).peekable();
    if args.peek().is_some_and(|v| v == "--help") {
        println!("{USAGE}");
        return ExitCode::SUCCESS;
    }
    match parse(args) {
        Ok(cfg) => match run(cfg) {
            Ok(()) => return ExitCode::SUCCESS,
            Err(e) => eprintln!("Ошибка запуска: {e}"),
        },
        Err(reason) => eprintln!("{reason}"),
    }
    ExitCode::FAILURE
}
