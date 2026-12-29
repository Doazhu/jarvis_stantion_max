mod api;
mod cfg;
mod ffi;
mod voice;

use anyhow::Result;
use std::env;

fn main() -> Result<()> {
    nix::sys::stat::umask(nix::sys::stat::Mode::from_bits_truncate(0o077));
    match env::args().nth(1).as_deref() {
        Some("--worker") => voice::worker(&cfg::Config::read()?),
        Some("--phones") => voice::phones(&cfg::Config::read()?),
        None => cfg::Config::read().and_then(api::serve).inspect_err(|_| {
            api::log_event("none", std::time::Instant::now(), "start_failed", 0, 0.);
        }),
        _ => anyhow::bail!("аргументы"),
    }
}
