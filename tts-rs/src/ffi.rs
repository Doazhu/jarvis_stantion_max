use anyhow::{Result, ensure};
use libloading::Library;
use std::{
    env,
    ffi::{CStr, CString, c_char, c_void},
    fs::File,
    ptr,
};

type Init = unsafe extern "C" fn(i32, i32, *const c_char, i32) -> i32;
type Set = unsafe extern "C" fn(*const c_char) -> i32;
type Next = unsafe extern "C" fn(*mut *const c_void, i32, i32, *mut i32) -> *const c_char;
pub struct Espeak(Library);
impl Espeak {
    pub fn new() -> Result<Self> {
        let path = env::var("ESPEAK_DATA").ok().map(CString::new).transpose()?;
        unsafe {
            let lib = Library::new(
                env::var_os("ESPEAK_LIB").unwrap_or_else(|| "libespeak-ng.so.1".into()),
            )?;
            let init = lib.get::<Init>(b"espeak_Initialize")?;
            ensure!(
                init(2, 0, path.as_ref().map_or(ptr::null(), |p| p.as_ptr()), 0) > 0,
                "eSpeak"
            );
            let mut speech = Self(lib);
            speech.clauses("да")?;
            Ok(speech)
        }
    }
    pub fn clauses(&mut self, input: &str) -> Result<Vec<(String, i32)>> {
        let input = CString::new(input)?;
        let mut cursor = input.as_ptr().cast::<c_void>();
        let mut out = vec![];
        unsafe {
            let set = self.0.get::<Set>(b"espeak_SetVoiceByName")?;
            ensure!(set(c"ru".as_ptr()) == 0, "ru");
            let next = self.0.get::<Next>(b"espeak_TextToPhonemesWithTerminator")?;
            while !cursor.is_null() {
                let prev = cursor;
                let mut end = 0;
                let s = next(&mut cursor, 0, 2, &mut end);
                ensure!(!s.is_null() && prev != cursor, "eSpeak");
                out.push((CStr::from_ptr(s).to_str()?.to_owned(), end & 0xfffff));
            }
        }
        Ok(out)
    }
}
pub fn mmap(file: &File) -> Result<memmap2::Mmap> {
    Ok(unsafe { memmap2::Mmap::map(file)? })
}
pub fn lower_priority() {
    unsafe {
        nix::libc::nice(5);
    }
}

#[cfg(feature = "reclaim-test")]
pub fn evict(m: &memmap2::Mmap) -> Result<()> {
    unsafe {
        m.unchecked_advise(memmap2::UncheckedAdvice::DontNeed)?;
    }
    Ok(())
}
