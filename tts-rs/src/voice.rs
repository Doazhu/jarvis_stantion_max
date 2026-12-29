use crate::{
    cfg::{self, Config, Map},
    ffi::{self, Espeak},
};
use anyhow::{Result, ensure};
use ort::{
    session::{InMemorySession, Session},
    value::{Tensor, TensorElementType},
};
use std::{
    env, fs,
    io::{self, BufRead, Write},
    time::Instant,
};
use unicode_normalization::UnicodeNormalization;

fn split(parts: Vec<(String, i32)>) -> Vec<String> {
    let mut out = vec![];
    let mut sentence = String::new();
    for (s, term) in parts {
        let mut rem = s.as_str();
        while let Some((before, after)) = rem.split_once('(') {
            let Some((_, rest)) = after.split_once(')') else {
                break;
            };
            sentence.extend(before.nfd());
            rem = rest;
        }
        sentence.extend(rem.nfd());
        sentence.push_str(match term {
            0x80028 => ".",
            0x82028 => "?",
            0x8302d => "!",
            0x41014 => ",",
            0x4001e => ":",
            0x4101e => ";",
            _ => "",
        });
        if term & 0x80000 != 0 {
            out.push(std::mem::take(&mut sentence))
        } else {
            sentence.push(' ')
        }
    }
    if !sentence.is_empty() {
        out.push(sentence)
    }
    if out.last().is_some_and(String::is_empty) {
        out.pop();
    }
    out
}
fn tokens<'a>(mut sentence: &'a str, map: &Map) -> Vec<&'a str> {
    let mut parts = Vec::new();
    while let Some(ch) = sentence.chars().next() {
        let n = map
            .clusters
            .iter()
            .find(|s| sentence.starts_with(s.as_str()))
            .map_or(ch.len_utf8(), String::len);
        let (token, rest) = sentence.split_at(n);
        parts.push(token);
        sentence = rest;
    }
    parts
}
fn ids(sentence: &str, map: &Map) -> Vec<i64> {
    let m = &map.codes;
    let mut ids = m["^"].clone();
    ids.extend(&m["_"]);
    for p in tokens(sentence, map) {
        if let Some(n) = m.get(p) {
            ids.extend(n);
            ids.extend(&m["_"]);
        }
    }
    ids.extend(&m["$"]);
    ids
}
pub fn phones(c: &Config) -> Result<()> {
    let (_, m) = c.model()?;
    let mut e = Espeak::new()?;
    for s in io::stdin().lock().lines() {
        let q = cfg::text(&s?, c.max_chars).map_err(|_| anyhow::anyhow!("текст"))?;
        let parts = split(e.clauses(&q)?);
        let numbers: Vec<_> = parts.iter().map(|s| ids(s, &m)).collect();
        let symbols: Vec<_> = parts.iter().map(|s| tokens(s, &m)).collect();
        println!("{}", serde_json::to_string(&(symbols, numbers))?);
    }
    Ok(())
}
enum Graph<'a> {
    Onnx(Session),
    Mapped(InMemorySession<'a>),
}
impl Graph<'_> {
    fn check(&self) -> Result<()> {
        let session: &Session = match self {
            Self::Onnx(s) => s,
            Self::Mapped(s) => s,
        };
        use TensorElementType::{Float32, Int64};
        ensure!(
            session.inputs().len() == 3 && session.outputs().len() == 1,
            "входы"
        );
        for (name, ty, rank) in [
            ("input", Int64, 2),
            ("input_lengths", Int64, 1),
            ("scales", Float32, 1),
        ] {
            let x = session
                .inputs()
                .iter()
                .find(|v| v.name() == name)
                .ok_or_else(|| anyhow::anyhow!("вход"))?;
            ensure!(
                x.dtype().tensor_type() == Some(ty)
                    && x.dtype()
                        .tensor_shape()
                        .is_some_and(|s| s.len() == rank && (name != "scales" || s[0] == 3)),
                "тип"
            );
        }
        let y = &session.outputs()[0];
        ensure!(
            y.name() == "output" && y.dtype().tensor_type() == Some(Float32),
            "выход"
        );
        Ok(())
    }
    fn infer(&mut self, n: Vec<i64>, c: &Config) -> Result<Vec<i16>> {
        let len = n.len();
        let args = ort::inputs![
          "input"=>Tensor::from_array(([1,len],n))?,
          "input_lengths"=>Tensor::from_array(([1],vec![len as i64]))?,
          "scales"=>Tensor::from_array(([3],vec![c.noise_scale,c.length_scale,c.noise_w]))?
        ];
        let output = match self {
            Self::Onnx(s) => s.run(args)?,
            Self::Mapped(s) => s.run(args)?,
        };
        let (_, values) = output["output"].try_extract_tensor::<f32>()?;
        ensure!(
            !values.is_empty()
                && values.len() <= c.max_audio_s * 22050
                && values.iter().all(|v| v.is_finite()),
            "звук"
        );
        let peak = values.iter().fold(0f32, |m, x| m.max(x.abs()));
        if peak < 1e-8 {
            return Ok(vec![0; values.len()]);
        }
        Ok(values
            .iter()
            .map(|x| (x / peak * c.volume * 32767.) as i16)
            .collect())
    }
}
fn trim(first: usize, keep: usize) -> usize {
    first
        .saturating_sub((22.05 * keep as f64).round_ties_even() as usize)
        .min(6615)
}
fn frame(w: &mut impl Write, len: u32, info: u32, pcm: &[u8]) -> Result<()> {
    w.write_all(&len.to_be_bytes())?;
    w.write_all(&info.to_be_bytes())?;
    w.write_all(pcm)?;
    w.flush()?;
    Ok(())
}
fn synth(
    c: &Config,
    e: &mut Espeak,
    model: &mut Graph<'_>,
    map: &Map,
    q: &str,
    w: &mut impl Write,
) -> Result<()> {
    let start = Instant::now();
    let mut total = 0;
    let mut nonzero = 0;
    let mut positive = false;
    let mut negative = false;
    let mut removed = 0;
    let mut pending = Vec::new();
    for sentence in split(e.clauses(q)?).iter().filter(|s| !s.is_empty()) {
        let samples = model.infer(ids(sentence, map), c)?;
        if total != 0 {
            let silence = (22050. * (c.sentence_silence_ms as f64 / 1000.)) as usize;
            pending.resize(pending.len() + 2 * silence, 0);
            total += silence;
        }
        ensure!(total + samples.len() <= c.max_audio_s * 22050, "длина");
        for x in samples {
            positive |= x > 50;
            negative |= x < -50;
            if x.unsigned_abs() > 40 {
                if nonzero == 0 && c.trim_leading_silence {
                    removed = trim(total, c.keep_leading_ms)
                }
                nonzero += 1;
            }
            pending.extend(x.to_le_bytes());
            total += 1;
        }
        if nonzero > 100 && positive && negative {
            let skip = if pending.len() == 2 * total {
                removed * 2
            } else {
                0
            };
            frame(
                w,
                (pending.len() - skip) as u32,
                removed as u32,
                &pending[skip..],
            )?;
            pending.clear();
        }
    }
    ensure!(
        nonzero > 100 && positive && negative && pending.is_empty(),
        "тишина"
    );
    frame(w, 0, start.elapsed().as_micros().max(1) as u32, &[])
}
pub fn worker(c: &Config) -> Result<()> {
    ffi::lower_priority();
    ensure!(cfg::available()? >= (c.min_start_mib - 75) * 1024, "память");
    let (path, map) = c.model()?;
    let ort = ort::init_from(
        env::var_os("ORT_DYLIB_PATH").unwrap_or_else(|| "libonnxruntime.so.1".into()),
    )?
    .build()?;
    let mut builder = (|| -> ort::Result<_> {
        Ok(Session::builder(&ort)?
            .with_execution_providers([ort::ep::CPU::default()
                .with_arena_allocator(false)
                .build()])?
            .with_intra_threads(c.threads)?
            .with_inter_threads(1)?
            .with_memory_pattern(false)?
            .with_parallel_execution(false)?
            .with_intra_op_spinning(false)?
            .with_inter_op_spinning(false)?
            .with_log_level(ort::logging::LogLevel::Fatal)?)
    })()?;
    ensure!(cfg::available()? > (c.soft_stop_mib + 120) * 1024, "память");
    let mapped = if path.extension().is_some_and(|v| v == "ort") {
        Some(ffi::mmap(&fs::File::open(&path)?)?)
    } else {
        None
    };
    let mut model = if let Some(m) = mapped.as_ref() {
        Graph::Mapped(builder.commit_from_memory_directly(m)?)
    } else {
        Graph::Onnx(builder.commit_from_file(path)?)
    };
    model.check()?;
    let mut e = Espeak::new()?;
    let mut w = io::stdout().lock();
    frame(&mut w, 0, std::process::id(), &[])?;
    let mut input = io::stdin().lock();
    loop {
        let mut line = String::new();
        if io::Read::take(&mut input, 4097).read_line(&mut line)? == 0 {
            break;
        }
        ensure!(line.len() <= 4096 && line.ends_with('\n'), "запрос");
        #[cfg(feature = "reclaim-test")]
        if line == "\n"
            && let Some(m) = mapped.as_ref()
        {
            ffi::evict(m)?;
            frame(&mut w, 0, 0, &[])?;
            continue;
        }
        if cfg::available()? < c.soft_stop_mib * 1024
            || cfg::metric("/proc/self/status", "VmRSS:")? > c.worker_max_rss_mib * 1024
        {
            frame(&mut w, u32::MAX, 0, &[])?;
            break;
        }
        let q = cfg::text(&line[..line.len() - 1], c.max_chars)
            .map_err(|_| anyhow::anyhow!("запрос"))?;
        synth(c, &mut e, &mut model, &map, &q, &mut w)?;
    }
    Ok(())
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn pauses() {
        assert_eq!(
            split(vec![("(en)a".into(), 0x41014), ("б".into(), 0x82028)]),
            ["a, б?"]
        )
    }
    #[test]
    fn cap() {
        assert_eq!(trim(10000, 25), 6615);
        assert_eq!(trim(500, 25), 0);
        assert_eq!(trim(600, 25), 49);
    }
}
