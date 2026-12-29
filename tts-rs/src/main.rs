mod api;
mod cfg;
mod ffi;
mod voice;

use anyhow::Result;
use std::env;

fn main() -> Result<()> {
    nix::sys::stat::umask(nix::sys::stat::Mode::from_bits_truncate(0o077));
    let c = cfg::Config::read()?;
    match env::args().nth(1).as_deref() {
        Some("--worker") => voice::worker(&c),
        Some("--phones") => voice::phones(&c),
        None => api::serve(c),
        _ => anyhow::bail!("аргументы"),
    }
}
