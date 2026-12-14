//! Round 891 (OURS, the user's approval of 2026-12-13): the graphics chip picks the driver a
//! Windows install starts with, and the video settings a first start gets, when the player has
//! chosen none.
//!
//! Why: on Intel HD Graphics 630 Direct3D 12 hangs the GPU within a minute (MEASURED, round 890:
//! 20 of 25 runs on three PCs, System event 4101, DXGI_ERROR_DEVICE_HUNG), while Vulkan ran 34
//! runs without one and draws as fast; and Middle with Texture Filtering (MSAA 2x) and Bloom off
//! draws Jangan in 9.6-10.7 ms against Middle's 23.2 there. The user approved: "Intel HD/UHD
//! 500-600 graphics start on Vulkan instead of DirectX 12, picked at first start from the
//! graphics chip's name" and "Those chips also start with anti-aliasing and Bloom off".
//!
//! **When it decides: before Godot reads the driver.** The library's Core initialisation runs in
//! Main::setup after the project settings (and override.cfg) are loaded and before the renderer
//! is chosen (READ, Godot 4.8 main/main.cpp: `register_core_extensions()` at 2273, after
//! `globals->setup` at 2091 and `register_early_core_singletons()` -- which registers
//! ProjectSettings with Engine -- at 2271; the driver is `GLOBAL_GET("rendering/rendering_device/
//! driver")` at 2677). So the chip's driver is put into the running ProjectSettings
//! (`rendering/rendering_device/driver.windows`, a feature-tagged key: ProjectSettings::_set
//! registers it as an override of `rendering/rendering_device/driver`, READ project_settings.cpp
//! 328-341) and this very start draws on it: no restart, never a frame on Direct3D 12. Only if
//! that call cannot be made (no ProjectSettings singleton) does the start restart itself once with
//! `--rendering-driver vulkan` (gd.rs), as vk_fallback.rs restarts Linux on OpenGL.
//!
//! **Which adapter.** Godot's Direct3D 12 driver lists the adapters by DXGI's high-performance
//! preference (IDXGIFactory6::EnumAdapterByGpuPreference, else EnumAdapters1), calls one with
//! dedicated memory "discrete", one without "integrated" and a software one "CPU", and the
//! RenderingDevice takes the first of the highest score (READ, 4.8
//! drivers/d3d12/rendering_context_driver_d3d12.cpp 160-190 and 360-370,
//! servers/rendering/rendering_device.cpp 103-118 and 8601-8626). `godot_pick` does the same, so
//! a laptop whose NVIDIA or AMD chip Godot would draw on keeps Direct3D 12 even with an Intel
//! Gen9 chip beside it. (`--gpu-index` and Windows' per-app "power saving" preference, which
//! Godot also reads, are not followed: INFERRED rare, OPEN.)
//!
//! **What counts as an explicit choice.** override.cfg's `[rendering]
//! rendering_device/driver.windows` key, whatever its value (RendererChoice writes it for every
//! choice made in the Option window from round 891, DirectX 12 included), or a renderer or driver
//! named on the command line. With either, the chip changes nothing. Without, the chip's driver
//! is used on every start -- so a v0.1.662 install on such a chip, which has no key, moves to
//! Vulkan at its first start of v0.1.663.
//!
//! What it found is left in the environment for the client's Boot line, the Option window and the
//! debug panel (RendererChoice) and the first-start video defaults (VideoOptions):
//! OPENSRO_GPU_ADAPTER, OPENSRO_GPU_PROFILE, OPENSRO_GPU_DRIVER (this machine's default driver),
//! OPENSRO_GPU_VIDEO (the profile's video defaults, VideoOptions.apply_spec's "key=value,..."),
//! OPENSRO_GPU_DECISION (one line: what was done and why). Linux sets none of them: nothing
//! changes there.

pub const ENV_ADAPTER: &str = "OPENSRO_GPU_ADAPTER";
pub const ENV_PROFILE: &str = "OPENSRO_GPU_PROFILE";
pub const ENV_DRIVER: &str = "OPENSRO_GPU_DRIVER";
pub const ENV_VIDEO: &str = "OPENSRO_GPU_VIDEO";
pub const ENV_DECISION: &str = "OPENSRO_GPU_DECISION";
/// Set on the one restart gd.rs makes when the running settings cannot be changed: no second.
pub const ENV_RESTARTED: &str = "OPENSRO_GPU_RESTARTED";

/// One graphics adapter as DXGI describes it.
#[derive(Clone, Debug, PartialEq)]
pub struct Adapter {
    pub name: String,
    pub vendor: u32,
    pub device: u32,
    pub software: bool,
    pub dedicated_bytes: u64,
}

impl Adapter {
    /// "Intel(R) HD Graphics 630 [8086:5912]".
    pub fn label(&self) -> String {
        format!("{} [{:04x}:{:04x}]", self.name, self.vendor, self.device)
    }
}

/// One family of graphics chips that starts with its own defaults. **The table to extend**: a new
/// chip family is a row here (and its device ids / name rule in `matches`).
#[derive(Debug, PartialEq)]
pub struct ChipProfile {
    /// The key the client sees (OPENSRO_GPU_PROFILE).
    pub key: &'static str,
    /// For the logs and the Option window.
    pub label: &'static str,
    /// The RenderingDevice driver this family starts with on Windows when none is chosen.
    pub driver: &'static str,
    /// The video defaults of a first start (no saved [video_graphic*] record), in
    /// VideoOptions.apply_spec's form: rows set in order, a row after the quality switching the
    /// record to User control with the quality's other rows (the Option window's own rule).
    pub video: &'static str,
    /// What was measured, for the log.
    pub evidence: &'static str,
}

pub const INTEL: u32 = 0x8086;

pub const PROFILES: &[ChipProfile] = &[ChipProfile {
    key: "intel_gen9",
    label: "Intel HD/UHD/Iris Graphics 5xx-6xx (Gen9)",
    driver: "vulkan",
    video: "quality=1,texture_filtering=0,bloom=0",
    evidence: "MEASURED on HD Graphics 630 (round 890); the rest of the family INFERRED",
}];

/// Intel's Gen9 and Gen9.5 graphics (Skylake, Apollo Lake, Kaby Lake, Gemini Lake, Coffee Lake,
/// Whiskey Lake, Amber Lake, Comet Lake) by PCI device id: every Intel id that the PCI ID
/// Repository's list (pci.ids 2024.03.31) names as one of those chips' graphics or as an HD / UHD
/// / Iris (Plus / Pro) Graphics 5xx-6xx (INFERRED from that list; only 0x5912, HD Graphics 630,
/// was MEASURED). The ids matter for the chips whose driver names them without a number --
/// Comet Lake's plain "Intel(R) UHD Graphics" (0x9b41, 0x9bc4, 0x9baa, ...), a name later Intel
/// chips (Gen11, Gen12) carry too.
pub const GEN9_DEVICE_IDS: &[u16] = &[
    // Skylake
    0x1902, 0x1906, 0x190b, 0x1912, 0x1916, 0x191b, 0x191e, 0x1921, 0x1923, 0x1926, 0x1927, 0x192b,
    0x1932, 0x193b,
    // Gemini Lake
    0x3184, 0x3185,
    // Coffee Lake, Whiskey Lake
    0x3e90, 0x3e91, 0x3e92, 0x3e93, 0x3e94, 0x3e96, 0x3e98, 0x3e9a, 0x3e9b, 0x3e9c, 0x3ea0, 0x3ea1,
    0x3ea5, 0x3ea6, 0x3ea8, 0x3ea9,
    // Kaby Lake
    0x5902, 0x5906, 0x590b, 0x5912, 0x5916, 0x5917, 0x591b, 0x591c, 0x591e, 0x5921, 0x5923, 0x5926,
    0x5927,
    // Apollo Lake
    0x5a84, 0x5a85,
    // Amber Lake
    0x87c0, 0x87ca,
    // Comet Lake
    0x9b21, 0x9b41, 0x9ba4, 0x9ba8, 0x9baa, 0x9bac, 0x9bc4, 0x9bc5, 0x9bc6, 0x9bc8, 0x9bca, 0x9bcc,
    0x9be6, 0x9bf6,
];

/// The name rule: Intel's numbered HD, UHD and Iris (Plus, Pro) Graphics 500-699 (and the
/// workstation "P530" / "P630"). Those three-digit numbers were given only to Gen9 and Gen9.5
/// chips (INFERRED, Intel's naming: Haswell and Broadwell are four digits -- HD 4600, 5500, Iris
/// 6100 -- and Gen11/Gen12 are unnumbered, Iris Xe, or UHD 7xx). Catches a Gen9 device id the
/// list above lacks.
pub fn gen9_name(name: &str) -> bool {
    let n = name.to_ascii_lowercase().replace("(r)", "").replace("(tm)", "");
    let words: Vec<&str> = n.split_whitespace().collect();
    for (i, w) in words.iter().enumerate() {
        if *w != "graphics" || i + 1 >= words.len() || i == 0 {
            continue;
        }
        let brand = &words[..i];
        if !brand.iter().any(|b| *b == "hd" || *b == "uhd" || *b == "iris") {
            continue;
        }
        let num = words[i + 1].trim_start_matches('p');
        if num.len() == 3 && num.chars().all(|c| c.is_ascii_digit()) {
            let v: u32 = num.parse().unwrap_or(0);
            if (500..700).contains(&v) {
                return true;
            }
        }
    }
    false
}

/// The chip profile of an adapter, or None (most chips: the project's defaults).
pub fn classify(a: &Adapter) -> Option<&'static ChipProfile> {
    if a.software || a.vendor != INTEL {
        return None;
    }
    let gen9 = (a.device <= 0xffff && GEN9_DEVICE_IDS.contains(&(a.device as u16))) || gen9_name(&a.name);
    if gen9 {
        PROFILES.iter().find(|p| p.key == "intel_gen9")
    } else {
        None
    }
}

/// The adapter Godot's Direct3D 12 RenderingDevice draws on, from DXGI's list in its order (see
/// the header): the first of the best type score -- discrete (dedicated memory) 5, integrated 4,
/// software 2.
pub fn godot_pick(adapters: &[Adapter]) -> Option<&Adapter> {
    let score = |a: &Adapter| -> u32 {
        if a.software {
            2
        } else if a.dedicated_bytes > 0 {
            5
        } else {
            4
        }
    };
    let mut best: Option<&Adapter> = None;
    for a in adapters {
        if best.map_or(true, |b| score(a) > score(b)) {
            best = Some(a);
        }
    }
    best
}

/// override.cfg's `[rendering] rendering_device/driver.<tag>` value when the file names one (the
/// player's or config.yaml's choice, RendererChoice), else None.
pub fn recorded_driver(override_cfg: &str, tag: &str) -> Option<String> {
    let v = crate::vk_fallback::chosen_driver(override_cfg, tag, "");
    if v.is_empty() {
        None
    } else {
        Some(v)
    }
}

/// Whether the command line names a renderer or driver itself (or is not a game start).
pub fn command_line_decides(args: &[String]) -> bool {
    args.iter().skip(1).any(|a| {
        let a = a.as_str();
        a == "--headless"
            || a == "--editor"
            || a == "-e"
            || a == "--doctool"
            || a.starts_with("--export")
            || a.starts_with("--rendering-driver")
            || a.starts_with("--rendering-method")
            || a.starts_with("--display-driver")
    })
}

/// What the Core-init step does on one start.
#[derive(Debug, PartialEq)]
pub struct Decision {
    /// This machine's default driver (the chip's, else the project's).
    pub machine_driver: String,
    /// The driver to put in force for this start, when it differs from what Godot would take.
    pub set_driver: Option<String>,
    pub profile: Option<&'static ChipProfile>,
    /// One line for the log.
    pub why: String,
}

/// Pure: the decision from the adapter Godot will draw on, override.cfg's text, the arguments and
/// the project's default driver for this platform.
pub fn decide(adapter: Option<&Adapter>, override_cfg: &str, tag: &str, project_default: &str, args: &[String]) -> Decision {
    let profile = adapter.and_then(classify);
    let machine_driver = profile.map(|p| p.driver).unwrap_or(project_default).to_string();
    let chip = adapter.map(|a| a.label()).unwrap_or_else(|| "no adapter listed".into());
    let mut d = Decision { machine_driver: machine_driver.clone(), set_driver: None, profile, why: String::new() };
    let Some(p) = profile else {
        d.why = format!("{chip}: no chip rule, the project's default ({project_default})");
        return d;
    };
    if command_line_decides(args) {
        d.why = format!("{chip} ({}) would start on {}; the command line names the renderer or driver itself", p.key, p.driver);
        return d;
    }
    if let Some(rec) = recorded_driver(override_cfg, tag) {
        d.why = format!("{chip} ({}) would start on {}; override.cfg records the player's choice, {rec}", p.key, p.driver);
        return d;
    }
    if p.driver == project_default {
        d.why = format!("{chip} ({}): this graphics chip's default is the project's, {}", p.key, p.driver);
        return d;
    }
    d.set_driver = Some(p.driver.to_string());
    d.why = format!("this graphics chip's default: {chip} ({}) starts on {}", p.key, p.driver);
    d
}

/// The environment the client reads (see the header).
pub fn export_env(adapter: Option<&Adapter>, d: &Decision) {
    std::env::set_var(ENV_ADAPTER, adapter.map(|a| a.label()).unwrap_or_default());
    std::env::set_var(ENV_PROFILE, d.profile.map(|p| p.key).unwrap_or(""));
    std::env::set_var(ENV_DRIVER, &d.machine_driver);
    std::env::set_var(ENV_VIDEO, d.profile.map(|p| p.video).unwrap_or(""));
    std::env::set_var(ENV_DECISION, &d.why);
}

/// The restart's arguments when the running settings cannot take the driver: this start's, with
/// `--rendering-driver <driver>` before any `--` / `++`.
pub fn restart_args(args: &[std::ffi::OsString], driver: &str) -> Vec<std::ffi::OsString> {
    let mut out: Vec<std::ffi::OsString> = args.iter().skip(1).cloned().collect();
    let at = out.iter().position(|a| a == "--" || a == "++").unwrap_or(out.len());
    out.insert(at, std::ffi::OsString::from(driver));
    out.insert(at, std::ffi::OsString::from("--rendering-driver"));
    out
}

// --- DXGI (Windows) ---------------------------------------------------------------------------

/// The adapters in the order Godot's Direct3D 12 driver lists them. Windows only; elsewhere an
/// empty list (no chip rule).
pub fn list_adapters() -> Result<Vec<Adapter>, String> {
    #[cfg(target_os = "windows")]
    {
        dxgi::adapters()
    }
    #[cfg(not(target_os = "windows"))]
    {
        Ok(Vec::new())
    }
}

#[cfg(target_os = "windows")]
mod dxgi {
    //! IDXGIFactory1 / IDXGIFactory6 / IDXGIAdapter1 through their vtables (dxgi.h; the slot
    //! numbers count IUnknown's 3 and IDXGIObject's 4 first), dxgi.dll opened at run time.
    use super::Adapter;
    use std::ffi::c_void;

    #[repr(C)]
    struct Guid(u32, u16, u16, [u8; 8]);
    const IID_IDXGI_FACTORY1: Guid = Guid(0x770aae78, 0xf26f, 0x4dba, [0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87]);
    const IID_IDXGI_FACTORY6: Guid = Guid(0xc1b6694f, 0xff09, 0x44a9, [0xb0, 0x3c, 0x77, 0x90, 0x0a, 0x0a, 0x1d, 0x17]);
    const IID_IDXGI_ADAPTER1: Guid = Guid(0x29038f61, 0x3839, 0x4626, [0x91, 0xfd, 0x08, 0x68, 0x79, 0x01, 0x1a, 0x05]);
    const DXGI_ERROR_NOT_FOUND: i32 = 0x887A0002u32 as i32;
    const DXGI_GPU_PREFERENCE_HIGH_PERFORMANCE: u32 = 2;
    const DXGI_ADAPTER_FLAG_SOFTWARE: u32 = 2;
    // Slots.
    const QUERY_INTERFACE: usize = 0;
    const RELEASE: usize = 2;
    const FACTORY1_ENUM_ADAPTERS1: usize = 12;
    const FACTORY6_ENUM_BY_GPU_PREFERENCE: usize = 29;
    const ADAPTER1_GET_DESC1: usize = 10;

    #[repr(C)]
    struct Desc1 {
        description: [u16; 128],
        vendor_id: u32,
        device_id: u32,
        sub_sys_id: u32,
        revision: u32,
        dedicated_video_memory: usize,
        dedicated_system_memory: usize,
        shared_system_memory: usize,
        luid_low: u32,
        luid_high: i32,
        flags: u32,
    }

    type FnCreateFactory1 = unsafe extern "system" fn(*const Guid, *mut *mut c_void) -> i32;
    type FnQueryInterface = unsafe extern "system" fn(*mut c_void, *const Guid, *mut *mut c_void) -> i32;
    type FnRelease = unsafe extern "system" fn(*mut c_void) -> u32;
    type FnEnumAdapters1 = unsafe extern "system" fn(*mut c_void, u32, *mut *mut c_void) -> i32;
    type FnEnumByPreference = unsafe extern "system" fn(*mut c_void, u32, u32, *const Guid, *mut *mut c_void) -> i32;
    type FnGetDesc1 = unsafe extern "system" fn(*mut c_void, *mut Desc1) -> i32;

    #[link(name = "kernel32")]
    extern "system" {
        fn LoadLibraryW(name: *const u16) -> *mut c_void;
        fn GetProcAddress(module: *mut c_void, name: *const u8) -> *mut c_void;
    }

    unsafe fn slot(obj: *mut c_void, i: usize) -> *const c_void {
        let vtbl = *(obj as *const *const *const c_void);
        *vtbl.add(i)
    }

    unsafe fn release(obj: *mut c_void) {
        if !obj.is_null() {
            let f: FnRelease = std::mem::transmute(slot(obj, RELEASE));
            f(obj);
        }
    }

    pub fn adapters() -> Result<Vec<Adapter>, String> {
        unsafe {
            let name: Vec<u16> = "dxgi.dll".encode_utf16().chain(std::iter::once(0)).collect();
            // Left loaded: Godot's Direct3D 12 driver loads it a moment later anyway.
            let lib = LoadLibraryW(name.as_ptr());
            if lib.is_null() {
                return Err("no dxgi.dll".into());
            }
            let create = GetProcAddress(lib, b"CreateDXGIFactory1\0".as_ptr());
            if create.is_null() {
                return Err("no CreateDXGIFactory1".into());
            }
            let create: FnCreateFactory1 = std::mem::transmute(create);
            let mut factory: *mut c_void = std::ptr::null_mut();
            let hr = create(&IID_IDXGI_FACTORY1, &mut factory);
            if hr < 0 || factory.is_null() {
                return Err(format!("CreateDXGIFactory1 failed (0x{:08x})", hr as u32));
            }
            let qi: FnQueryInterface = std::mem::transmute(slot(factory, QUERY_INTERFACE));
            let mut f6: *mut c_void = std::ptr::null_mut();
            if qi(factory, &IID_IDXGI_FACTORY6, &mut f6) < 0 {
                f6 = std::ptr::null_mut();
            }
            let mut out = Vec::new();
            let mut i: u32 = 0;
            loop {
                let mut a: *mut c_void = std::ptr::null_mut();
                let hr = if !f6.is_null() {
                    let f: FnEnumByPreference = std::mem::transmute(slot(f6, FACTORY6_ENUM_BY_GPU_PREFERENCE));
                    f(f6, i, DXGI_GPU_PREFERENCE_HIGH_PERFORMANCE, &IID_IDXGI_ADAPTER1, &mut a)
                } else {
                    let f: FnEnumAdapters1 = std::mem::transmute(slot(factory, FACTORY1_ENUM_ADAPTERS1));
                    f(factory, i, &mut a)
                };
                if hr == DXGI_ERROR_NOT_FOUND || hr < 0 || a.is_null() || i > 64 {
                    break;
                }
                let get: FnGetDesc1 = std::mem::transmute(slot(a, ADAPTER1_GET_DESC1));
                let mut d: Desc1 = std::mem::zeroed();
                if get(a, &mut d) >= 0 {
                    let len = d.description.iter().position(|c| *c == 0).unwrap_or(d.description.len());
                    out.push(Adapter {
                        name: String::from_utf16_lossy(&d.description[..len]).trim().to_string(),
                        vendor: d.vendor_id,
                        device: d.device_id,
                        software: d.flags & DXGI_ADAPTER_FLAG_SOFTWARE != 0,
                        dedicated_bytes: d.dedicated_video_memory as u64,
                    });
                }
                release(a);
                i += 1;
            }
            release(f6);
            release(factory);
            Ok(out)
        }
    }
}

// --- The Core-init step -----------------------------------------------------------------------

/// Runs at the library's Core initialisation, before vk_fallback's probe: lists the adapters,
/// decides, and leaves the environment set. Returns the driver to put in force (gd.rs does that),
/// or None. Linux and macOS: None, and nothing set.
pub fn decide_at_core_init() -> Option<String> {
    if !cfg!(target_os = "windows") {
        return None;
    }
    let args: Vec<String> = std::env::args().collect();
    let override_text = std::env::current_exe()
        .ok()
        .and_then(|e| e.parent().map(|d| d.join("override.cfg")))
        .and_then(|p| std::fs::read_to_string(p).ok())
        .unwrap_or_default();
    let (tag, project_default, _) = crate::vk_fallback::PLATFORM;
    let t0 = std::time::Instant::now();
    let listed = list_adapters();
    let ms = t0.elapsed().as_secs_f64() * 1000.0;
    let adapters = listed.as_ref().map(|v| v.as_slice()).unwrap_or(&[]);
    let picked = godot_pick(adapters);
    let mut d = decide(picked, &override_text, tag, project_default, &args);
    match &listed {
        Ok(v) => d.why = format!("{} ({} adapter(s) listed in {ms:.1} ms)", d.why, v.len()),
        Err(e) => d.why = format!("{} (DXGI: {e})", d.why),
    }
    if std::env::var_os(ENV_RESTARTED).is_some() {
        d.why = format!("{}; restarted once with --rendering-driver {}", d.why, d.machine_driver);
    }
    export_env(picked, &d);
    d.set_driver
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ad(name: &str, vendor: u32, device: u32) -> Adapter {
        Adapter { name: name.into(), vendor, device, software: false, dedicated_bytes: 128 << 20 }
    }

    fn key(a: &Adapter) -> Option<&'static str> {
        classify(a).map(|p| p.key)
    }

    /// Real adapter names, as DXGI's DXGI_ADAPTER_DESC1.Description gives them.
    #[test]
    fn classifies_real_adapter_names() {
        // MEASURED (round 890's three PCs): the HD 630's name and id.
        assert_eq!(key(&ad("Intel(R) HD Graphics 630", INTEL, 0x5912)), Some("intel_gen9"));
        // The family by name alone (an id the list lacks).
        assert_eq!(key(&ad("Intel(R) HD Graphics 630", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) UHD Graphics 620", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) UHD Graphics 630", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) HD Graphics 520", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) HD Graphics 505", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) UHD Graphics 600", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) Iris(R) Plus Graphics 655", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) Iris(R) Pro Graphics 580", INTEL, 0xffff)), Some("intel_gen9"));
        assert_eq!(key(&ad("Intel(R) HD Graphics P630", INTEL, 0xffff)), Some("intel_gen9"));
        // Comet Lake's unnumbered name: by its id only.
        assert_eq!(key(&ad("Intel(R) UHD Graphics", INTEL, 0x9b41)), Some("intel_gen9"));
        // Not Gen9: Gen12 UHD 770 and Iris Xe, Ice Lake's unnumbered UHD / Iris Plus, Broadwell
        // and Haswell's four-digit names.
        assert_eq!(key(&ad("Intel(R) UHD Graphics 770", INTEL, 0x4680)), None);
        assert_eq!(key(&ad("Intel(R) Iris(R) Xe Graphics", INTEL, 0x9a49)), None);
        assert_eq!(key(&ad("Intel(R) UHD Graphics", INTEL, 0x8a56)), None);
        assert_eq!(key(&ad("Intel(R) Iris(R) Plus Graphics", INTEL, 0x8a52)), None);
        assert_eq!(key(&ad("Intel(R) HD Graphics 5500", INTEL, 0x1616)), None);
        assert_eq!(key(&ad("Intel(R) HD Graphics 4600", INTEL, 0x0412)), None);
        assert_eq!(key(&ad("Intel(R) Arc(TM) A770 Graphics", INTEL, 0x56a0)), None);
        // Other vendors, and Windows' software adapter.
        assert_eq!(key(&ad("AMD Radeon Graphics", 0x1002, 0x15bf)), None);
        assert_eq!(key(&ad("AMD Radeon(TM) Graphics 610", 0x1002, 0x164e)), None);
        assert_eq!(key(&ad("NVIDIA GeForce RTX 5080", 0x10de, 0x2c02)), None);
        let mut basic = ad("Microsoft Basic Render Driver", 0x1414, 0x008c);
        basic.software = true;
        basic.dedicated_bytes = 0;
        assert_eq!(key(&basic), None);
    }

    #[test]
    fn every_listed_id_is_intel_gen9() {
        for id in GEN9_DEVICE_IDS {
            assert_eq!(key(&ad("Intel(R) UHD Graphics", INTEL, *id as u32)), Some("intel_gen9"), "{id:04x}");
            assert_eq!(key(&ad("Intel(R) UHD Graphics", 0x10de, *id as u32)), None, "{id:04x} not Intel");
        }
    }

    #[test]
    fn picks_the_adapter_godot_draws_on() {
        let intel = ad("Intel(R) HD Graphics 630", INTEL, 0x5912);
        let nvidia = ad("NVIDIA GeForce GTX 1050", 0x10de, 0x1c8d);
        let mut basic = ad("Microsoft Basic Render Driver", 0x1414, 0x008c);
        basic.software = true;
        basic.dedicated_bytes = 0;
        // The HD 630 reports dedicated memory (MEASURED: 128 MB), so Godot calls it discrete.
        assert_eq!(godot_pick(&[intel.clone(), basic.clone()]), Some(&intel));
        // A laptop: DXGI's high-performance order lists the NVIDIA chip first; both "discrete".
        assert_eq!(godot_pick(&[nvidia.clone(), intel.clone(), basic.clone()]), Some(&nvidia));
        let mut no_vram = intel.clone();
        no_vram.dedicated_bytes = 0;
        assert_eq!(godot_pick(&[no_vram.clone(), nvidia.clone()]), Some(&nvidia));
        assert_eq!(godot_pick(&[basic.clone()]), Some(&basic));
        assert_eq!(godot_pick(&[]), None);
    }

    fn args(v: &[&str]) -> Vec<String> {
        v.iter().map(|s| s.to_string()).collect()
    }

    #[test]
    fn decides_vulkan_only_without_a_choice() {
        let intel = ad("Intel(R) HD Graphics 630", INTEL, 0x5912);
        let amd = ad("AMD Radeon Graphics", 0x1002, 0x15bf);
        let plain = args(&["OpenSRO.exe"]);
        // A fresh install (no override.cfg) and a v0.1.662 one (override.cfg without the key).
        for cfg in ["", "; Written by OpenSRO\n[application]\n\nrun/flush_stdout_on_print=true\n"] {
            let d = decide(Some(&intel), cfg, "windows", "d3d12", &plain);
            assert_eq!(d.set_driver.as_deref(), Some("vulkan"), "{cfg:?}");
            assert_eq!(d.machine_driver, "vulkan");
            assert!(d.why.contains("this graphics chip's default"), "{}", d.why);
        }
        // The player's choice wins, DirectX 12 included.
        for chosen in ["d3d12", "vulkan"] {
            let cfg = format!("[rendering]\n\nrendering_device/driver.windows=\"{chosen}\"\n");
            let d = decide(Some(&intel), &cfg, "windows", "d3d12", &plain);
            assert_eq!(d.set_driver, None, "{chosen}");
            assert_eq!(d.machine_driver, "vulkan");
        }
        // The command line wins.
        let d = decide(Some(&intel), "", "windows", "d3d12", &args(&["OpenSRO.exe", "--rendering-driver", "d3d12"]));
        assert_eq!(d.set_driver, None);
        // Other chips keep the project's default.
        let d = decide(Some(&amd), "", "windows", "d3d12", &plain);
        assert_eq!((d.set_driver, d.machine_driver.as_str(), d.profile), (None, "d3d12", None));
        let d = decide(None, "", "windows", "d3d12", &plain);
        assert_eq!((d.set_driver, d.machine_driver.as_str()), (None, "d3d12"));
        // Where the project's default already is the chip's (Linux), nothing is set.
        let d = decide(Some(&intel), "", "linuxbsd", "vulkan", &plain);
        assert_eq!(d.set_driver, None);
        // Another platform's key is not this one's choice.
        let d = decide(Some(&intel), "[rendering]\nrendering_device/driver.macos=\"metal\"\n", "windows", "d3d12", &plain);
        assert_eq!(d.set_driver.as_deref(), Some("vulkan"));
    }

    #[test]
    fn restart_adds_the_driver_before_user_arguments() {
        use std::ffi::OsString;
        let raw: Vec<OsString> = ["OpenSRO.exe", "--verbose", "--", "--x=1"].iter().map(OsString::from).collect();
        let out: Vec<String> = restart_args(&raw, "vulkan").into_iter().map(|o| o.into_string().unwrap()).collect();
        assert_eq!(out, vec!["--verbose", "--rendering-driver", "vulkan", "--", "--x=1"]);
    }

    /// The profile's video defaults name rows VideoOptions knows (its ROWS keys, plus `quality`,
    /// `brightness` and `profile`, which apply_spec handles itself).
    #[test]
    fn video_defaults_name_real_rows() {
        let video_options = include_str!("../../client/scripts/setting/video_options.gd");
        for p in PROFILES {
            for pair in p.video.split(',') {
                let (k, v) = pair.split_once('=').expect(pair);
                assert!(v.parse::<i32>().is_ok(), "{pair}");
                let known = ["quality", "brightness", "profile"].contains(&k) || video_options.contains(&format!("\"key\": \"{k}\""));
                assert!(known, "{} names an unknown row {k}", p.key);
            }
        }
    }

    /// The Windows default the chip rule is measured against is project.godot's.
    #[test]
    fn the_platform_default_is_the_projects() {
        let project = include_str!("../../client/project.godot");
        assert_eq!(crate::vk_fallback::chosen_driver(project, "windows", "?"), "d3d12");
        assert_eq!(recorded_driver("", "windows"), None);
    }
}
