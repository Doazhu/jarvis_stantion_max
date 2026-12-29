use super::*;
use std::fs;
use std::os::unix::fs::{PermissionsExt, symlink};
use std::path::PathBuf;

pub struct Fixture(pub PathBuf);

impl Fixture {
    pub fn new(label: &str) -> Self {
        let dir = std::env::temp_dir().join(format!("probe-{}-{label}", std::process::id()));
        fs::create_dir(&dir).unwrap();
        Self(dir)
    }
}

impl Drop for Fixture {
    fn drop(&mut self) {
        fs::remove_dir_all(&self.0).unwrap();
    }
}

#[test]
fn token_file() {
    let dir = Fixture::new("permissions");
    let path = dir.0.join("test");
    let alias = dir.0.join("alias");
    assert!(load_token(&path).is_none());
    assert!(load_token(&dir.0).is_none());
    let valid = "af42".repeat(16);
    fs::write(&path, format!("{valid}\r\n")).unwrap();
    for mode in [0o644, 0o400, 0o700, 0o660, 0o1600] {
        fs::set_permissions(&path, fs::Permissions::from_mode(mode)).unwrap();
        assert!(load_token(&path).is_none());
    }
    fs::set_permissions(&path, fs::Permissions::from_mode(0o600)).unwrap();
    assert_eq!(load_token(&path).unwrap().as_slice(), valid.as_bytes());
    symlink(&path, &alias).unwrap();
    assert!(load_token(&alias).is_none());
    let cfg = parse(
        [
            "--bind",
            "192.0.2.1:9180",
            "--token-file",
            path.to_str().unwrap(),
        ]
        .into_iter()
        .map(str::to_owned),
    );
    assert!(cfg.is_ok());
    for bad in [
        "a".repeat(63),
        "z".repeat(64),
        "a".repeat(65),
        format!("{valid}\n\n"),
        "b".repeat(1 << 20),
    ] {
        fs::write(&path, bad).unwrap();
        assert!(load_token(&path).is_none());
    }
}

#[test]
fn config_and_limits() {
    let cfg = parse(std::iter::empty()).unwrap();
    assert_eq!(cfg.bind.to_string(), "127.0.0.1:9180");
    assert!(cfg.token.is_none());
    for value in [
        "192.0.2.1:9180",
        "[::1]:9180",
        "0.0.0.0:9180",
        "127.0.0.1:0",
        "invalid",
    ] {
        assert!(parse(["--bind", value].into_iter().map(str::to_owned)).is_err());
    }
    for value in [
        "Z:1", "a:-1", "-a:1", "a.:0", "a:65536", ":22", "a\":8000", "x:abc", "x:1:2", "a:+3",
    ] {
        assert!(services::Target::parse(value, false).is_none());
    }
    assert!(
        parse(
            ["--service", "one:1", "--http-service", "one:2"]
                .into_iter()
                .map(str::to_owned)
        )
        .is_err()
    );
    let services = |n| (0..n).flat_map(|i| ["--service".to_string(), format!("{i:032}:65535")]);
    assert!(parse(services(17)).is_err());
    let cfg = parse(services(16)).unwrap();
    let rows: Vec<_> = (0..16).map(|_| services::Row::default()).collect();
    let json = snapshot(&metrics::Metrics::default(), &cfg.services, &rows);
    assert!(json.len() < 16 * 1024);
    assert_eq!(json.matches("\"health\":\"down\"").count(), 16);
    assert!(json.contains("\"status\":\"degraded\""));
}
