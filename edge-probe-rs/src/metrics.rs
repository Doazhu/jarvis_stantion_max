use crate::number;
use std::collections::HashMap;
use std::ffi::CString;
use std::fs::{self, File};
use std::io::{BufRead, BufReader, Read};
use std::path::Path;
use std::time::Instant;

type Pair = (u64, u64);
type Counter = Option<u64>;

pub fn text(path: impl AsRef<Path>, limit: u64) -> Option<String> {
    let mut body = Vec::new();
    File::open(path)
        .ok()?
        .take(limit + 1)
        .read_to_end(&mut body)
        .ok()?;
    (body.len() as u64 <= limit).then(|| String::from_utf8_lossy(&body).into_owned())
}

fn first_line(path: &Path) -> Option<String> {
    let mut line = String::new();
    BufReader::with_capacity(1024, File::open(path).ok()?)
        .take(1025)
        .read_line(&mut line)
        .ok()?;
    (line.len() <= 1024).then_some(line)
}

fn cpu_ticks(line: &str) -> Option<Pair> {
    let mut cols = line.split_ascii_whitespace();
    if cols.next()? != "cpu" {
        return None;
    }
    let mut ticks = [0u64; 8];
    let mut count = 0;
    for (slot, field) in ticks.iter_mut().zip(cols) {
        *slot = field.parse().ok()?;
        count += 1;
    }
    if count < 5 {
        return None;
    }
    Some((
        ticks.iter().copied().try_fold(0u64, u64::checked_add)?,
        ticks[3].checked_add(ticks[4])?,
    ))
}

fn cpu_percent(old: Pair, new: Pair) -> Option<f64> {
    let total = new.0.checked_sub(old.0)?;
    let busy = total.checked_sub(new.1.checked_sub(old.1)?)?;
    (total != 0).then(|| (1000.0 * busy as f64 / total as f64).round() / 10.)
}

fn traffic(dev: &str) -> Option<HashMap<String, Pair>> {
    let mut found = HashMap::new();
    for row in dev.lines() {
        let Some((name, data)) = row.rsplit_once(':') else {
            continue;
        };
        let name = name.trim();
        if !["eth", "en", "wl", "ww", "rmnet_data"]
            .iter()
            .any(|prefix| name.starts_with(prefix))
        {
            continue;
        }
        let mut cols = data.split_ascii_whitespace();
        let pair = (cols.next()?.parse().ok()?, cols.nth(7)?.parse().ok()?);
        found.insert(name.to_owned(), pair);
    }
    (!found.is_empty()).then_some(found)
}

fn growth(
    old: &HashMap<String, Pair>,
    new: &HashMap<String, Pair>,
    pick: fn(&Pair) -> u64,
) -> Counter {
    let mut sum = None;
    for (name, now) in new {
        if let Some(before) = old.get(name) {
            let step = pick(now).checked_sub(pick(before))?;
            sum = Some(sum.unwrap_or(0u64).checked_add(step)?);
        }
    }
    sum
}

fn memory(body: &str, key: &str) -> Counter {
    let mut fields = body
        .lines()
        .find_map(|line| line.strip_prefix(key))?
        .split_ascii_whitespace();
    let kib = fields.next()?.parse::<u64>().ok()?;
    (fields.next()? == "kB" && fields.next().is_none()).then_some(kib / 1024)
}

fn first_number(body: &str) -> Option<f64> {
    let n = body.split_ascii_whitespace().next()?.parse::<f64>().ok()?;
    (0.0..(1u64 << 40) as f64).contains(&n).then_some(n)
}

fn temperature(root: &Path) -> (Option<f64>, &'static str) {
    let mut fallback = (None, "");
    let Ok(zones) = fs::read_dir(root) else {
        return fallback;
    };
    for zone in zones.take(256).flatten() {
        if !zone
            .file_name()
            .as_encoded_bytes()
            .starts_with(b"thermal_zone")
        {
            continue;
        }
        let Some(raw) =
            text(zone.path().join("temp"), 64).and_then(|s| s.trim().parse::<i32>().ok())
        else {
            continue;
        };
        if !(1001..130000).contains(&raw) {
            continue;
        }
        let c = Some(f64::from(raw) / 1000.);
        let kind = text(zone.path().join("type"), 128)
            .unwrap_or_default()
            .to_ascii_lowercase();
        if ["cpu", "soc", "pkg", "core"]
            .iter()
            .any(|key| kind.contains(key))
        {
            return (c, "soc");
        }
        if kind.contains("batt") {
            fallback = (c, "battery");
        } else if fallback.0.is_none() {
            fallback = (c, "");
        }
    }
    fallback
}

fn disk() -> Option<Pair> {
    let exe = std::env::current_exe().ok()?;
    let path = CString::new(exe.parent()?.as_os_str().as_encoded_bytes()).ok()?;
    let mut out = std::mem::MaybeUninit::<libc::statvfs>::uninit();
    if unsafe { libc::statvfs(path.as_ptr(), out.as_mut_ptr()) } != 0 {
        return None;
    }
    let info = unsafe { out.assume_init() };
    fn mib(blocks: impl Into<u64>, unit: u64) -> Option<u64> {
        Some(blocks.into().checked_mul(unit)? >> 20)
    }
    Some((
        mib(info.f_bavail, info.f_frsize)?,
        mib(info.f_blocks, info.f_frsize)?,
    ))
}

pub struct Sample {
    time: Instant,
    cpu: Option<Pair>,
    net: Option<HashMap<String, Pair>>,
}

#[derive(Default)]
pub struct Metrics {
    cpu: Option<f64>,
    load: Option<f64>,
    total: Counter,
    avail: Counter,
    swap_free: Counter,
    swap_total: Counter,
    temp: (Option<f64>, &'static str),
    pub uptime: Option<f64>,
    disk: Option<Pair>,
    rx: Option<f64>,
    tx: Option<f64>,
}

impl Metrics {
    pub fn json(&self) -> String {
        let used = self
            .total
            .zip(self.avail)
            .and_then(|(a, b)| a.checked_sub(b));
        format!(
            concat!(
                r#"{{"cpu_pct":{},"load":{},"ram_used_mib":{},"ram_avail_mib":{},"ram_total_mib":{},"#,
                r#""swap_free_mib":{},"swap_total_mib":{},"temp_c":{},"temp_source":"{}","uptime_s":{},"#,
                r#""disk_free_mib":{},"disk_total_mib":{},"net_rx_kib_s":{},"net_tx_kib_s":{}}}"#
            ),
            number(self.cpu),
            number(self.load),
            number(used),
            number(self.avail),
            number(self.total),
            number(self.swap_free),
            number(self.swap_total),
            number(self.temp.0),
            self.temp.1,
            number(self.uptime.map(|n| n as u64)),
            number(self.disk.map(|d| d.0)),
            number(self.disk.map(|d| d.1)),
            number(self.rx),
            number(self.tx)
        )
    }
}

fn read_metrics(proc: &Path, thermal: &Path, previous: &mut Option<Sample>) -> Metrics {
    let sample = Sample {
        time: Instant::now(),
        cpu: first_line(&proc.join("stat")).and_then(|s| cpu_ticks(&s)),
        net: text(proc.join("net/dev"), 65536).and_then(|s| traffic(&s)),
    };
    let mem = text(proc.join("meminfo"), 65536).unwrap_or_default();
    let mut metrics = Metrics {
        total: memory(&mem, "MemTotal:"),
        avail: memory(&mem, "MemAvailable:"),
        swap_free: memory(&mem, "SwapFree:"),
        swap_total: memory(&mem, "SwapTotal:"),
        load: text(proc.join("loadavg"), 256).and_then(|s| first_number(&s)),
        uptime: text(proc.join("uptime"), 256).and_then(|s| first_number(&s)),
        temp: temperature(thermal),
        disk: disk(),
        ..Default::default()
    };
    if let Some(old) = previous {
        let seconds = sample.time.duration_since(old.time).as_secs_f64();
        if seconds < 1. {
            return metrics;
        }
        metrics.cpu = old.cpu.zip(sample.cpu).and_then(|(a, b)| cpu_percent(a, b));
        if let Some((a, b)) = old.net.as_ref().zip(sample.net.as_ref()) {
            let rate = |bytes: u64| (10. * bytes as f64 / 1024. / seconds).round() / 10.;
            metrics.rx = growth(a, b, |pair| pair.0).map(rate);
            metrics.tx = growth(a, b, |pair| pair.1).map(rate);
        }
    }
    *previous = Some(sample);
    metrics
}

pub fn collect(previous: &mut Option<Sample>) -> Metrics {
    read_metrics(
        Path::new("/proc"),
        Path::new("/sys/class/thermal"),
        previous,
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::tests::Fixture;
    use std::time::Duration;

    fn totals(dev: &str) -> Option<Pair> {
        let found = traffic(dev)?;
        let sum = |pick: fn(&Pair) -> u64| found.values().map(pick).sum();
        Some((sum(|pair| pair.0), sum(|pair| pair.1)))
    }

    #[test]
    fn interface_changes_do_not_spike() {
        let table = |dev| traffic(dev).unwrap();
        let old = table("wlan0: 1000 0 0 0 0 0 0 0 10\nrmnet_data0: 900 0 0 0 0 0 0 0 5");
        let new = table("wlan0: 3000 0 0 0 0 0 0 0 30\nrmnet_data1: 9999999 0 0 0 0 0 0 0 7");
        assert_eq!(growth(&old, &new, |pair| pair.0), Some(2000));
        assert_eq!(growth(&old, &new, |pair| pair.1), Some(20));
        let reset = table("wlan0: 1 0 0 0 0 0 0 0 1");
        assert_eq!(growth(&old, &reset, |pair| pair.0), None);
        let other = table("rmnet_data3: 5 0 0 0 0 0 0 0 5");
        assert_eq!(growth(&old, &other, |pair| pair.0), None);
    }

    #[test]
    fn counters() {
        assert_eq!(cpu_ticks("cpu 1 2 3 4 5 6 7 8 9 10"), Some((36, 9)));
        assert_eq!(cpu_percent((20, 10), (100, 80)), Some(12.5));
        assert_eq!(cpu_percent((20, 10), (20, 10)), None);
        assert_eq!(cpu_percent((20, 10), (30, 9)), None);
        assert_eq!(cpu_percent((20, 10), (10, 8)), None);
        for row in [
            "cpu0 1 2 3 4 5",
            "cpu 0",
            "cpu 1 1 1 x y",
            "cpu 18446744073709551615 1 1 1 1",
        ] {
            assert_eq!(cpu_ticks(row), None);
        }
        assert_eq!(
            totals("lo: 99 0 0 0 0 0 0 0 99\nenp3s0: 3 0 0 0 0 0 0 0 9\nwwan0: 6 0 0 0 0 0 0 0 2"),
            Some((9, 11))
        );
        assert_eq!(totals("eth0: 1 bad"), None);
        assert_eq!(memory("MemTotal: 1024 MB", "MemTotal:"), None);
        for s in ["NaN", "Inf", "1e9999", "-12", "?", ""] {
            assert_eq!(first_number(s), None);
        }
    }

    #[test]
    fn mobile_traffic_counted_once() {
        let dev = concat!(
            "  rmnet_ipa0: 1000 0 0 0 0 0 0 0 2000\n",
            " rmnet_data1: 1200 0 0 0 0 0 0 0 2300\n",
            "       wlan0: 300 0 0 0 0 0 0 0 40\n",
            "      dummy0: 555 0 0 0 0 0 0 0 111\n"
        );
        assert_eq!(totals(dev), Some((1500, 2340)));
        for ignored in [
            "lo",
            "dummy0",
            "tun0",
            "rmnet_ipa0",
            "r_rmnet_data1",
            "veth0",
            "br0",
        ] {
            assert_eq!(totals(&format!("{ignored}: 100 0 0 0 0 0 0 0 200")), None);
        }
        assert_eq!(totals("eth0: 0 0 0 0 0 0 0 0 0"), Some((0, 0)));
    }

    #[test]
    fn sample_files_and_missing_data() {
        let fixture = Fixture::new("metrics");
        let root = &fixture.0;
        let empty = read_metrics(root, root, &mut None);
        assert!(empty.uptime.is_none() && empty.total.is_none() && empty.load.is_none());
        assert_eq!(empty.temp, (None, ""));
        fs::create_dir(root.join("net")).unwrap();
        fs::write(root.join("stat"), "cpu 10 0 10 80 0 0 0 0 0\ncpu0 1 2\n").unwrap();
        fs::write(root.join("loadavg"), "0.49 2.36 1.42 1/11 321").unwrap();
        fs::write(root.join("uptime"), "90210.78 222.00").unwrap();
        fs::write(
            root.join("meminfo"),
            "MemTotal: 4096 kB\nMemAvailable: 1024 kB\nSwapFree: 0 kB\nSwapTotal: 2048 kB\n",
        )
        .unwrap();
        fs::write(root.join("net/dev"), "eth0: 1024 0 0 0 0 0 0 0 3072\n").unwrap();
        let add_zone = |id, kind: &str, temp: &str| {
            let zone = root.join(format!("thermal_zone{id}"));
            fs::create_dir(&zone).unwrap();
            fs::write(zone.join("type"), kind).unwrap();
            fs::write(zone.join("temp"), temp).unwrap();
        };
        add_zone(0, "battery", "31200");
        assert_eq!(temperature(root), (Some(31.2), "battery"));
        add_zone(1, "cpu", "broken");
        add_zone(2, "SOC", "34800");
        let mut previous = None;
        let first = read_metrics(root, root, &mut previous);
        assert!(first.cpu.is_none() && first.tx.is_none());
        assert_eq!(first.temp, (Some(34.8), "soc"));
        assert_eq!(first.uptime, Some(90210.78));
        assert_eq!(first.load, Some(0.49));
        assert_eq!((first.swap_free, first.swap_total), (Some(0), Some(2)));
        assert!(first.json().contains("\"ram_used_mib\":3"));
        fs::write(root.join("stat"), "cpu 15 0 15 150 0 0 0 0 0\n").unwrap();
        fs::write(root.join("net/dev"), "eth0: 5120 0 0 0 0 0 0 0 1024\n").unwrap();
        previous.as_mut().unwrap().time = Instant::now() - Duration::from_secs(2);
        let second = read_metrics(root, root, &mut previous);
        assert_eq!(second.cpu, Some(12.5));
        assert_eq!(second.rx, Some(2.0));
        assert_eq!(second.tx, None);
        for path in ["stat", "net/dev", "meminfo", "loadavg", "uptime"] {
            fs::write(root.join(path), vec![b'9'; 1 << 20]).unwrap();
        }
        let bad = read_metrics(root, root, &mut None);
        assert!(
            bad.cpu.is_none() && bad.load.is_none() && bad.avail.is_none() && bad.uptime.is_none()
        );
        assert!(first_line(&root.join("stat")).is_none());
        fs::write(root.join("stat"), [255]).unwrap();
        assert!(first_line(&root.join("stat")).is_none());
    }
}
