use anyhow::{Result, ensure};
use serde::Deserialize;
use sha2::{Digest, Sha256};
use std::{
    collections::HashMap,
    env, fs, io,
    path::{Component, Path, PathBuf},
};
use unicode_general_category::{GeneralCategory::*, get_general_category};

#[derive(Deserialize)]
pub struct Config {
    pub voice: String,
    models: HashMap<String, Model>,
    pub threads: usize,
    pub max_chars: usize,
    pub sentence_silence_ms: usize,
    pub keep_leading_ms: usize,
    pub max_audio_s: usize,
    pub min_start_mib: usize,
    pub soft_stop_mib: usize,
    pub min_available_mib: usize,
    pub worker_max_rss_mib: usize,
    pub length_scale: f32,
    pub noise_scale: f32,
    pub noise_w: f32,
    pub volume: f32,
    pub timeout_s: f64,
    pub trim_leading_silence: bool,
    port: u16,
}
#[derive(Deserialize)]
struct Model {
    path: PathBuf,
    sha256: String,
    config_sha256: String,
}
pub struct Map {
    pub codes: HashMap<String, Vec<i64>>,
    pub clusters: Vec<String>,
}

pub fn metric(file: &str, key: &str) -> Result<usize> {
    fs::read_to_string(file)?
        .lines()
        .find_map(|l| l.strip_prefix(key)?.split_whitespace().next()?.parse().ok())
        .ok_or_else(|| anyhow::anyhow!("proc"))
}
pub fn available() -> Result<usize> {
    metric("/proc/meminfo", "MemAvailable:")
}
pub fn digest(buf: &str) -> bool {
    buf.len() == 64
        && buf
            .bytes()
            .all(|b| b.is_ascii_hexdigit() && !b.is_ascii_uppercase())
}
pub fn text(s: &str, limit: usize) -> std::result::Result<String, u16> {
    if s.chars().count() > limit {
        return Err(413);
    }
    if s.contains("[[")
        || s.contains("]]")
        || !s.chars().any(char::is_alphanumeric)
        || s.chars().any(|x| {
            !matches!(x, ' ' | '\t' | '\r' | '\n')
                && matches!(
                    get_general_category(x),
                    Control
                        | Format
                        | PrivateUse
                        | Surrogate
                        | Unassigned
                        | SpaceSeparator
                        | LineSeparator
                        | ParagraphSeparator
                )
        })
    {
        return Err(400);
    }
    Ok(s.split_whitespace().collect::<Vec<_>>().join(" "))
}
impl Config {
    pub fn read() -> Result<Self> {
        let c: Self = serde_json::from_slice(&fs::read("voice.json")?)?;
        ensure!(
            matches!(c.voice.as_str(), "puriso" | "dmitri") && c.port == 18095,
            "голос или порт"
        );
        let m = c
            .models
            .get(&c.voice)
            .ok_or_else(|| anyhow::anyhow!("голос"))?;
        ensure!(
            !m.path.is_absolute()
                && m.path.components().all(|x| x != Component::ParentDir)
                && matches!(
                    m.path.extension().and_then(|x| x.to_str()),
                    Some("onnx" | "ort")
                )
                && digest(&m.sha256)
                && digest(&m.config_sha256),
            "модель"
        );
        for (x, lo, hi) in [
            (c.threads, 1, 4),
            (c.max_chars, 1, 360),
            (c.sentence_silence_ms, 0, 400),
            (c.keep_leading_ms, 20, 100),
            (c.max_audio_s, 1, 40),
            (c.min_start_mib, 950, 3000),
            (c.soft_stop_mib, 460, 900),
            (c.min_available_mib, 420, 600),
            (c.worker_max_rss_mib, 220, 320),
        ] {
            ensure!((lo..=hi).contains(&x), "лимит")
        }
        ensure!(
            c.min_available_mib < c.soft_stop_mib
                && c.soft_stop_mib < c.min_start_mib
                && (0.8..=1.4).contains(&c.length_scale)
                && (0.0..=1.2).contains(&c.noise_scale)
                && (0.0..=1.2).contains(&c.noise_w)
                && (0.1..=0.9).contains(&c.volume)
                && (4.0..=6.0).contains(&c.timeout_s),
            "параметры"
        );
        Ok(c)
    }
    pub fn model(&self) -> Result<(PathBuf, Map)> {
        let m = &self.models[&self.voice];
        let root = fs::canonicalize(env::var_os("PIPER_BASE").unwrap_or_else(|| "/pbench".into()))?;
        let p = fs::canonicalize(root.join(&m.path))?;
        let mut cfg = Path::new(&p).as_os_str().to_os_string();
        cfg.push(".json");
        let cfg = PathBuf::from(cfg);
        ensure!(p.starts_with(root) && !cfg.is_symlink(), "путь");
        let mut h = Sha256::new();
        io::copy(&mut fs::File::open(&p)?, &mut h)?;
        let raw = fs::read(cfg)?;
        ensure!(
            hex::encode(h.finalize()) == m.sha256
                && hex::encode(Sha256::digest(&raw)) == m.config_sha256,
            "контрольная сумма"
        );
        let mut j: serde_json::Value = serde_json::from_slice(&raw)?;
        ensure!(
            j["audio"]["sample_rate"] == 22050
                && j["espeak"]["voice"] == "ru"
                && j["num_symbols"] == 256
                && j["num_speakers"] == 1
                && j["phoneme_type"] == "espeak"
                && j["audio"].get("hop_length").is_none_or(|v| v == 256)
                && j.get("hop_length").is_none_or(|v| v == 256),
            "формат модели"
        );
        let map: HashMap<String, Vec<i64>> = serde_json::from_value(j["phoneme_id_map"].take())?;
        ensure!(
            ["^", "_", "$"].iter().all(|s| map.contains_key(*s))
                && map.iter().all(|(k, v)| !k.is_empty()
                    && !v.is_empty()
                    && v.iter().all(|n| (0..256).contains(n))),
            "карта"
        );
        let vc: Vec<Vec<String>> = serde_json::from_value(
            j.get("vowel_clusters")
                .cloned()
                .unwrap_or_else(|| serde_json::json!([])),
        )?;
        let mut clusters: Vec<_> = vc
            .into_iter()
            .map(|v| v.concat())
            .filter(|v| !v.is_empty())
            .collect();
        clusters.sort_by_key(|s| std::cmp::Reverse(s.len()));
        Ok((
            p,
            Map {
                codes: map,
                clusters,
            },
        ))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn normalize() {
        assert_eq!(text("  ё\t 2\r\n", 8).unwrap(), "ё 2");
    }
    #[test]
    fn reject() {
        for s in ["", "!", "т\u{0}", "т\u{a0}", "[[о]]", "а\u{200d}б"] {
            assert_eq!(text(s, 8), Err(400))
        }
        assert_eq!(text("ёё", 1), Err(413));
    }
}
