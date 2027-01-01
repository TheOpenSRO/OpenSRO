pub mod core;
/// The Vulkan -> OpenGL fall back at Core initialisation (round 693's review); since round 889
/// only when Vulkan is the driver chosen, and a restart on OpenGL only on Linux.
pub mod vk_fallback;
/// Round 891: the graphics chip's default driver and first-start video settings (Windows).
pub mod gpu_choice;
#[cfg(feature = "godot-binding")]
mod gd;
#[cfg(feature = "godot-binding")]
mod gd_cloth;
#[cfg(feature = "godot-binding")]
mod gd_efp;
#[cfg(feature = "godot-binding")]
mod gd_efp_hosts;
#[cfg(feature = "godot-binding")]
mod gd_models;
#[cfg(feature = "godot-binding")]
mod gd_release;
#[cfg(feature = "godot-binding")]
mod gd_tables;
#[cfg(feature = "godot-binding")]
mod gd_terrain;
