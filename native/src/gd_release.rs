//! What an update proves before it is installed, for the client (round 1322): the thin binding of
//! core/release_sig.rs. Used by client/scripts/update/update_trust.gd.

use godot::prelude::*;

use crate::core::release_sig;

#[derive(GodotClass)]
#[class(base = RefCounted, init)]
pub struct SrNativeRelease {}

#[godot_api]
impl SrNativeRelease {
    /// The SHA3-384 of the file at `path` (a real path, not res:// or user://), lower-case hex,
    /// or "" when it cannot be read.
    #[func]
    fn sha3_384_file(&self, path: GString) -> GString {
        release_sig::sha3_384_file(std::path::Path::new(&path.to_string())).map_or_else(|_| GString::new(), |h| GString::from(h.as_str()))
    }

    /// Checks an OpenPGP signature over `data` against ASCII-armoured public keys:
    /// {"key": fingerprint} or {"error": why}.
    #[func]
    fn verify(&self, data: PackedByteArray, signature: PackedByteArray, keys: PackedStringArray) -> VarDictionary {
        let keys: Vec<String> = keys.as_slice().iter().map(|k| k.to_string()).collect();
        let mut out = VarDictionary::new();
        match release_sig::verify(data.as_slice(), signature.as_slice(), &keys) {
            Ok(key) => out.set("key", key.as_str()),
            Err(why) => out.set("error", why.as_str()),
        }
        out
    }
}
