//! The thin gdext (godot-rust) binding over the plain core (core/). Nothing here parses: it
//! converts arguments and hands results back in bulk -- packed arrays and one Dictionary per
//! call -- never a Variant per element. GDScript reaches these classes by name through ClassDB
//! (client/scripts/pk2/native_assets.gd), so the client compiles and runs without the library.
//!
//! Threading: the client calls these from the main thread and from WorkerThreadPool tasks at
//! once (World3D prepares terrain and objects on tasks). Every method takes &self; the archive
//! keeps its own directory cache behind a mutex and reads files positionally, so no call blocks
//! another except on that cache's insert. `experimental-threads` makes the instance binding
//! itself safe to share (Cargo.toml).

use std::sync::atomic::Ordering;
use std::sync::Arc;

use godot::prelude::*;

use crate::core::{ddj, pk2, pk3};

struct SrNativeExtension;

#[gdextension]
unsafe impl ExtensionLibrary for SrNativeExtension {
    /// Core (round 693's review) for the game: the library is initialised in Main::setup before
    /// Godot reads the renderer, which is where the Vulkan -> OpenGL fall back has to run
    /// (vk_fallback.rs). Scene, as before, for the editor and its `--import`: a first import of a
    /// project whose .godot/ does not list the extension yet loads it after start-up, and at Core
    /// that run never finished (MEASURED: a fresh `--headless --import --quit` was still running
    /// after 180 s, and finished with the library at Scene). The classes register at Scene either
    /// way.
    fn min_level() -> InitLevel {
        if crate::vk_fallback::editor_or_import(&std::env::args().collect::<Vec<_>>()) {
            InitLevel::Scene
        } else {
            InitLevel::Core
        }
    }

    fn on_stage_init(stage: InitStage) {
        if stage == InitStage::Core {
            // Round 891: the graphics chip's default driver (gpu_choice.rs), put in force before
            // Main reads it; then the Vulkan probe for the driver this start will use.
            let chip = crate::gpu_choice::decide_at_core_init();
            let in_force = chip.as_deref().filter(|d| put_driver_in_force(d));
            if let (Some(d), None) = (chip.as_deref(), in_force) {
                restart_with_driver(d);
            }
            crate::vk_fallback::run_at_core_init(in_force);
        }
    }

    /// Round 763: the effect batch's pool threads end (and are joined) before the library can be
    /// unloaded, so none is left parked in code that goes away.
    fn on_stage_deinit(stage: InitStage) {
        if stage == InitStage::Scene {
            crate::gd_efp::shutdown_pool();
        }
    }
}

/// Round 891: puts `driver` in the running ProjectSettings as this platform's feature-tagged
/// `rendering/rendering_device/driver.<tag>`, which Main::setup reads after the Core extensions
/// (gpu_choice.rs's header has the source lines). ProjectSettings is reached through Engine (it is
/// registered there before the Core extensions, main.cpp 2271), by name: the minimal codegen has
/// no ProjectSettings class. True when the setting reads back as `driver`.
fn put_driver_in_force(driver: &str) -> bool {
    use godot::classes::Engine;
    let key = format!("rendering/rendering_device/driver.{}", crate::vk_fallback::PLATFORM.0);
    let Some(mut ps) = Engine::singleton().get_singleton("ProjectSettings") else {
        return false;
    };
    ps.call("set_setting", &[key.to_variant(), driver.to_variant()]);
    let now = ps.call("get_setting", &[key.to_variant()]);
    let ok = now.try_to::<GString>().map(|s| s.to_string() == driver).unwrap_or(false);
    let why = std::env::var(crate::gpu_choice::ENV_DECISION).unwrap_or_default();
    std::env::set_var(
        crate::gpu_choice::ENV_DECISION,
        if ok { format!("{why}; put in force for this start") } else { format!("{why}; could NOT be put in force") },
    );
    ok
}

/// Round 891: when the running settings could not take the chip's driver, this start begins again
/// once with `--rendering-driver <driver>` (Windows; the restarted start sees the flag and
/// OPENSRO_GPU_RESTARTED, and decides nothing). Returns only when no restart was made.
fn restart_with_driver(driver: &str) {
    if std::env::var_os(crate::gpu_choice::ENV_RESTARTED).is_some() {
        return;
    }
    let Ok(exe) = std::env::current_exe() else { return };
    let raw: Vec<std::ffi::OsString> = std::env::args_os().collect();
    let mut cmd = std::process::Command::new(exe);
    cmd.args(crate::gpu_choice::restart_args(&raw, driver)).env(crate::gpu_choice::ENV_RESTARTED, "1");
    #[cfg(target_os = "windows")]
    if cmd.spawn().is_ok() {
        crate::vk_fallback::end_this_process();
    }
    #[cfg(not(target_os = "windows"))]
    let _ = cmd;
}

/// One open pk2 archive (Pk2Reader's native half).
#[derive(GodotClass)]
#[class(base = RefCounted, init)]
pub struct SrNativePk2 {
    archive: Option<Arc<pk2::Archive>>,
    error: String,
}

#[godot_api]
impl SrNativePk2 {
    /// Opens `path` (an absolute file-system path). False, with last_error() set, on failure.
    #[func]
    fn open(&mut self, path: GString) -> bool {
        match pk2::Archive::open(&path.to_string()) {
            Ok(a) => {
                self.archive = Some(Arc::new(a));
                true
            }
            Err(e) => {
                self.error = e;
                false
            }
        }
    }

    #[func]
    fn last_error(&self) -> GString {
        GString::from(self.error.as_str())
    }

    #[func]
    fn is_encrypted(&self) -> bool {
        self.archive.as_ref().is_some_and(|a| a.encrypted())
    }

    /// ObjectLoader.find_file: {name, kind (1 folder, 2 file), offset, size} of the first
    /// case-insensitive match, or an empty Dictionary when any segment is missing.
    #[func]
    fn find(&self, path: GString) -> VarDictionary {
        let mut d = VarDictionary::new();
        let Some(a) = &self.archive else { return d };
        if let Some(e) = a.find(&path.to_string()) {
            d.set("name", &GString::from(e.name.as_str()));
            d.set("kind", if e.is_dir { pk2::ENTRY_TYPE_FOLDER as i64 } else { pk2::ENTRY_TYPE_FILE as i64 });
            d.set("offset", e.offset as i64);
            d.set("size", e.size as i64);
        }
        d
    }

    /// A directory's entries by its chain-start offset (the root's is root_offset()), as
    /// {names: PackedStringArray, kinds/offsets/sizes: PackedInt64Array} in on-disk order.
    #[func]
    fn list_dir(&self, offset: i64) -> VarDictionary {
        let mut out = VarDictionary::new();
        let Some(a) = &self.archive else { return out };
        let Ok(dir) = a.dir_at(offset as u64) else { return out };
        let n = dir.entries.len();
        let mut names = PackedStringArray::new();
        names.resize(n);
        let mut kinds = Vec::with_capacity(n);
        let mut offsets = Vec::with_capacity(n);
        let mut sizes = Vec::with_capacity(n);
        {
            let slots = names.as_mut_slice();
            for (i, e) in dir.entries.iter().enumerate() {
                slots[i] = GString::from(e.name.as_str());
                kinds.push(if e.is_dir { pk2::ENTRY_TYPE_FOLDER as i64 } else { pk2::ENTRY_TYPE_FILE as i64 });
                offsets.push(e.offset as i64);
                sizes.push(e.size as i64);
            }
        }
        out.set("names", &names);
        out.set("kinds", &PackedInt64Array::from(kinds));
        out.set("offsets", &PackedInt64Array::from(offsets));
        out.set("sizes", &PackedInt64Array::from(sizes));
        out
    }

    #[func]
    fn root_offset(&self) -> i64 {
        self.archive.as_ref().map_or(0, |a| a.root_offset() as i64)
    }

    /// `size` bytes at `offset` (fewer at the end of the file), as Pk2Reader.read_file.
    #[func]
    fn read(&self, offset: i64, size: i64) -> PackedByteArray {
        let Some(a) = &self.archive else { return PackedByteArray::new() };
        if offset < 0 || size < 0 {
            return PackedByteArray::new();
        }
        match a.read(offset as u64, size as u64) {
            Ok(v) => PackedByteArray::from(v),
            Err(_) => PackedByteArray::new(),
        }
    }

    /// {dir_blocks, dir_cache_hits, file_reads, file_bytes} since open.
    #[func]
    fn stats(&self) -> VarDictionary {
        let mut d = VarDictionary::new();
        if let Some(a) = &self.archive {
            d.set("dir_blocks", a.stats.dir_blocks.load(Ordering::Relaxed) as i64);
            d.set("dir_cache_hits", a.stats.dir_cache_hits.load(Ordering::Relaxed) as i64);
            d.set("file_reads", a.stats.file_reads.load(Ordering::Relaxed) as i64);
            d.set("file_bytes", a.stats.file_bytes.load(Ordering::Relaxed) as i64);
        }
        d
    }
}

/// One open `.pk3` (zip) asset pack (round 789; Pk3Reader's native half, core::pk3). Entries are
/// named by id where SrNativePk2 names them by offset: a file's index, or a folder's (the root's
/// is 0). Every method takes &self and is safe from any thread.
#[derive(GodotClass)]
#[class(base = RefCounted, init)]
pub struct SrNativePk3 {
    archive: Option<Arc<pk3::Pk3>>,
    error: String,
}

fn found_dict(f: &pk3::Found) -> VarDictionary {
    let mut d = VarDictionary::new();
    d.set("name", &GString::from(f.name.as_str()));
    d.set("kind", pk3::Pk3::kind_of(f.is_dir) as i64);
    d.set("offset", f.id as i64);
    d.set("size", f.size as i64);
    d
}

#[godot_api]
impl SrNativePk3 {
    /// Opens `path` (an absolute file-system path) and reads its central directory. False, with
    /// last_error() set, when it is not a usable zip.
    #[func]
    fn open(&mut self, path: GString) -> bool {
        match pk3::Pk3::open(&path.to_string()) {
            Ok(a) => {
                self.archive = Some(Arc::new(a));
                true
            }
            Err(e) => {
                self.error = e;
                false
            }
        }
    }

    #[func]
    fn last_error(&self) -> GString {
        GString::from(self.error.as_str())
    }

    #[func]
    fn is_zip64(&self) -> bool {
        self.archive.as_ref().is_some_and(|a| a.zip64)
    }

    /// {name, kind (1 folder, 2 file), offset (the id), size}, or {} when the path is not there.
    #[func]
    fn find(&self, path: GString) -> VarDictionary {
        let Some(a) = &self.archive else { return VarDictionary::new() };
        a.find(&path.to_string()).map_or_else(VarDictionary::new, |f| found_dict(&f))
    }

    /// A folder's entries by its id, as SrNativePk2.list_dir: {names, kinds, offsets, sizes}.
    #[func]
    fn list_dir(&self, id: i64) -> VarDictionary {
        let mut out = VarDictionary::new();
        let Some(a) = &self.archive else { return out };
        if id < 0 {
            return out;
        }
        let list = a.list_dir(id as u64);
        let mut names = PackedStringArray::new();
        names.resize(list.len());
        {
            let slots = names.as_mut_slice();
            for (i, f) in list.iter().enumerate() {
                slots[i] = GString::from(f.name.as_str());
            }
        }
        out.set("names", &names);
        out.set("kinds", &PackedInt64Array::from(list.iter().map(|f| pk3::Pk3::kind_of(f.is_dir) as i64).collect::<Vec<_>>()));
        out.set("offsets", &PackedInt64Array::from(list.iter().map(|f| f.id as i64).collect::<Vec<_>>()));
        out.set("sizes", &PackedInt64Array::from(list.iter().map(|f| f.size as i64).collect::<Vec<_>>()));
        out
    }

    #[func]
    fn root_offset(&self) -> i64 {
        0
    }

    /// A file's bytes as {bytes: PackedByteArray}, or {error: String} (a refused inflate, a CRC
    /// mismatch, a truncated file).
    #[func]
    fn read(&self, id: i64) -> VarDictionary {
        let mut d = VarDictionary::new();
        let Some(a) = &self.archive else {
            d.set("error", &GString::from("pk3: not open"));
            return d;
        };
        if id < 0 {
            d.set("error", &GString::from("pk3: negative id"));
            return d;
        }
        match a.read(id as u64) {
            Ok(v) => d.set("bytes", &PackedByteArray::from(v)),
            Err(e) => d.set("error", &GString::from(e.as_str())),
        }
        d
    }

    /// Every file's path with `/`, as written, in central-directory order.
    #[func]
    fn paths(&self) -> PackedStringArray {
        let Some(a) = &self.archive else { return PackedStringArray::new() };
        let keys = a.paths();
        let mut out = PackedStringArray::new();
        out.resize(keys.len());
        {
            let slots = out.as_mut_slice();
            for (i, k) in keys.iter().enumerate() {
                slots[i] = GString::from(k.as_str());
            }
        }
        out
    }

    /// The first refusals ("name: why") and how many there were in all.
    #[func]
    fn refused(&self) -> PackedStringArray {
        let Some(a) = &self.archive else { return PackedStringArray::new() };
        let mut out = PackedStringArray::new();
        for r in &a.refused {
            out.push(r.as_str());
        }
        out
    }

    #[func]
    fn refused_count(&self) -> i64 {
        self.archive.as_ref().map_or(0, |a| a.refused_count as i64)
    }

    #[func]
    fn file_count(&self) -> i64 {
        self.archive.as_ref().map_or(0, |a| a.files.len() as i64)
    }

    /// {file_reads, file_bytes, inflated} since open.
    #[func]
    fn stats(&self) -> VarDictionary {
        let mut d = VarDictionary::new();
        if let Some(a) = &self.archive {
            d.set("file_reads", a.stats.file_reads.load(Ordering::Relaxed) as i64);
            d.set("file_bytes", a.stats.file_bytes.load(Ordering::Relaxed) as i64);
            d.set("inflated", a.stats.inflated.load(Ordering::Relaxed) as i64);
        }
        d
    }
}

/// The native parsers. Stateless: one shared instance serves every thread.
#[derive(GodotClass)]
#[class(base = RefCounted, init)]
pub struct SrNativeParsers {}

#[godot_api]
impl SrNativeParsers {
    /// The interface number (core::API); the client refuses a library whose number is not its own.
    #[func]
    fn api(&self) -> i64 {
        crate::core::API
    }

    #[func]
    fn version(&self) -> GString {
        GString::from(concat!("opensro_native ", env!("CARGO_PKG_VERSION")))
    }

    /// DdjReader's uncompressed decode: {rgba: PackedByteArray} or {error: String}.
    #[func]
    #[allow(clippy::too_many_arguments)]
    fn ddj_decode_masked(&self, pixels: PackedByteArray, width: i64, height: i64, bpp: i64, r: i64, g: i64, b: i64, a: i64) -> VarDictionary {
        let masks = ddj::Masks { r: r as u64, g: g as u64, b: b as u64, a: a as u64 };
        result(ddj::decode_masked(pixels.as_slice(), width.max(0) as u64, height.max(0) as u64, bpp.max(0) as u64, &masks))
    }

    /// DdjReader's DXT1 branch under Forward+ (round 695, core::dxt): whether any whole 8-byte
    /// block of the payload (every mip level) marks a texel transparent.
    #[func]
    fn ddj_dxt1_has_transparent(&self, pixels: PackedByteArray) -> bool {
        crate::core::dxt::has_transparent(pixels.as_slice())
    }

    /// DdjReader's A16B16G16R16F decode: {rgba} or {error}.
    #[func]
    fn ddj_decode_half(&self, pixels: PackedByteArray, width: i64, height: i64) -> VarDictionary {
        result(ddj::decode_half_rgba(pixels.as_slice(), width.max(0) as u64, height.max(0) as u64))
    }
}

fn result(r: Result<Vec<u8>, String>) -> VarDictionary {
    let mut d = VarDictionary::new();
    match r {
        Ok(v) => d.set("rgba", &PackedByteArray::from(v)),
        Err(e) => d.set("error", &GString::from(e.as_str())),
    }
    d
}
