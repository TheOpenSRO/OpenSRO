//! What an update must prove before it is installed (round 1322, OURS): the SHA3-384 of the
//! downloaded file, and an OpenPGP signature (GnuPG's `gpg --detach-sign --armor`) over the
//! release's checksum file. Godot has neither SHA-3 nor OpenPGP. Nothing here knows a key, a
//! file name or an address: the client passes the keys it trusts
//! (client/scripts/update/update_trust.gd, docs/SIGNED_UPDATES.md).
//!
//! rPGP does the cryptography and accepts whatever key types it implements (RSA, Ed25519, Ed448,
//! the NIST curves and more). It does not judge whether a key may still sign; `usable` does:
//! a revoked key or subkey, one not meant for signing, and one that had expired when the
//! signature was made are refused. The signature's own time is used and never the computer's
//! clock, which on a player's machine can be wrong by years.

use std::io::Read;

use pgp::composed::{Deserializable, DetachedSignature, SignedPublicKey};
use pgp::crypto::hash::HashAlgorithm;
use pgp::packet::{Signature, SignatureType};
use pgp::types::{KeyDetails, Timestamp};
use sha3::{Digest, Sha3_384};

/// The SHA3-384 of a file as lower-case hex, read in pieces.
pub fn sha3_384_file(path: &std::path::Path) -> std::io::Result<String> {
    let mut file = std::fs::File::open(path)?;
    let mut hash = Sha3_384::new();
    let mut buf = vec![0u8; 1 << 20];
    loop {
        let n = file.read(&mut buf)?;
        if n == 0 {
            break;
        }
        hash.update(&buf[..n]);
    }
    Ok(hash.finalize().iter().map(|b| format!("{b:02x}")).collect())
}

/// Checks that one of `keys` (ASCII-armoured public keys) made one of the signatures in
/// `armored_signature` over `data`. The fingerprint of the key's primary key, upper-case hex,
/// or why not.
pub fn verify(data: &[u8], armored_signature: &[u8], keys: &[String]) -> Result<String, String> {
    let mut trusted = Vec::new();
    for text in keys {
        let (found, _) = SignedPublicKey::from_armor_many(text.as_bytes()).map_err(|e| format!("a trusted key cannot be read: {e}"))?;
        for key in found {
            let key = key.map_err(|e| format!("a trusted key cannot be read: {e}"))?;
            key.verify_bindings().map_err(|e| format!("a trusted key is damaged: {e}"))?;
            trusted.push(key);
        }
    }
    if trusted.is_empty() {
        return Err("no trusted key".into());
    }
    let (signatures, _) = DetachedSignature::from_armor_many(armored_signature).map_err(|e| format!("the signature cannot be read: {e}"))?;
    let mut why = String::from("the signature file holds no signature");
    for signature in signatures {
        let signature = signature.map_err(|e| format!("the signature cannot be read: {e}"))?;
        match check(data, &signature, &trusted) {
            Ok(fingerprint) => return Ok(fingerprint),
            Err(reason) => why = reason,
        }
    }
    Err(why)
}

fn check(data: &[u8], detached: &DetachedSignature, trusted: &[SignedPublicKey]) -> Result<String, String> {
    let signature = &detached.signature;
    if signature.typ() != Some(SignatureType::Binary) {
        return Err("the signature is not one over a file".into());
    }
    match signature.hash_alg() {
        Some(HashAlgorithm::Sha256 | HashAlgorithm::Sha384 | HashAlgorithm::Sha512 | HashAlgorithm::Sha3_256 | HashAlgorithm::Sha3_512) => {}
        other => return Err(format!("the signature uses a weak or unknown hash ({other:?})")),
    }
    let made = signature.created().ok_or("the signature has no date")?;
    let mut why = String::from("signed with a key that is not trusted");
    for key in trusted {
        let own: Vec<&Signature> = key.details.direct_signatures.iter().chain(key.details.users.iter().flat_map(|u| u.signatures.iter())).collect();
        if detached.verify(&key.primary_key, data).is_ok() {
            match usable(&own, &key.details.revocation_signatures, key.primary_key.created_at(), made, true) {
                Ok(()) => return Ok(hex(key)),
                Err(reason) => why = format!("signed with {}, which {reason}", hex(key)),
            }
        }
        for subkey in &key.public_subkeys {
            if detached.verify(&subkey.key, data).is_err() {
                continue;
            }
            // A subkey goes with its primary key: revoked or expired there is so here too.
            let (bindings, revoked): (Vec<&Signature>, Vec<&Signature>) = subkey.signatures.iter().partition(|s| s.typ() == Some(SignatureType::SubkeyBinding));
            let verdict = usable(&own, &key.details.revocation_signatures, key.primary_key.created_at(), made, false)
                .and_then(|()| usable(&bindings, revoked, subkey.key.created_at(), made, true));
            match verdict {
                Ok(()) => return Ok(hex(key)),
                Err(reason) => why = format!("signed with {}, which {reason}", hex(key)),
            }
        }
    }
    Err(why)
}

/// Whether a key was good at `made`, by its newest self-signature. All its self-signatures were
/// verified before (`verify_bindings`).
fn usable<'a, R>(own: &[&Signature], revocations: R, key_created: Timestamp, made: Timestamp, must_sign: bool) -> Result<(), String>
where
    R: IntoIterator<Item = &'a Signature>,
{
    if revocations.into_iter().next().is_some() {
        return Err("is revoked".into());
    }
    let newest = own.iter().filter(|s| s.created().is_some()).max_by_key(|s| s.created().map(|t| t.as_secs())).ok_or("has no dated self-signature")?;
    if must_sign && !newest.key_flags().sign() {
        return Err("is not meant for signing".into());
    }
    if made.as_secs() < key_created.as_secs() {
        return Err("is younger than the signature".into());
    }
    // No time, or none within it, is a key without an end.
    if let Some(valid_for) = newest.key_expiration_time().and_then(|d| d.as_secs()).map(u64::from) {
        if u64::from(made.as_secs()) >= u64::from(key_created.as_secs()) + valid_for {
            return Err("had expired".into());
        }
    }
    Ok(())
}

fn hex(key: &SignedPublicKey) -> String {
    key.primary_key.fingerprint().to_string().to_uppercase()
}

#[cfg(test)]
mod tests {
    use super::*;

    // Made by `native/testdata/release_sig/make.sh` with GnuPG; the private keys were not kept.
    macro_rules! data {
        ($name:literal) => {
            include_str!(concat!("../../testdata/release_sig/", $name))
        };
    }
    const SUMS: &str = data!("SHA3-384SUMS");

    fn run(sig: &str, keys: &[&str]) -> Result<String, String> {
        verify(SUMS.as_bytes(), sig.as_bytes(), &keys.iter().map(|k| k.to_string()).collect::<Vec<_>>())
    }

    #[test]
    fn every_usual_kind_of_key_signs() {
        for (key, sig) in [
            (data!("p384.asc"), data!("p384.sig")),
            (data!("ed25519.asc"), data!("ed25519.sig")),
            (data!("rsa3072.asc"), data!("rsa3072.sig")),
            (data!("subkey.asc"), data!("subkey.sig")),
        ] {
            let by = run(sig, &[key]).unwrap();
            assert_eq!(by.len(), 40);
            // The right key among others, wherever it stands.
            assert_eq!(run(sig, &[data!("other.asc"), key]).unwrap(), by);
        }
    }

    #[test]
    fn a_changed_file_or_another_key_is_refused() {
        let key = data!("p384.asc").to_string();
        let sig = data!("p384.sig").as_bytes();
        let mut changed = SUMS.as_bytes().to_vec();
        changed[0] ^= 1;
        assert!(verify(&changed, sig, std::slice::from_ref(&key)).is_err());
        assert!(verify(&SUMS.as_bytes()[1..], sig, std::slice::from_ref(&key)).is_err());
        assert_eq!(run(data!("p384.sig"), &[data!("other.asc")]).unwrap_err(), "signed with a key that is not trusted");
        assert_eq!(run(data!("p384.sig"), &[]).unwrap_err(), "no trusted key");
    }

    #[test]
    fn a_key_that_may_not_sign_any_more_is_refused() {
        assert!(run(data!("expired.sig"), &[data!("expired.asc")]).unwrap_err().ends_with("had expired"));
        assert!(run(data!("revoked.sig"), &[data!("revoked.asc")]).unwrap_err().ends_with("is revoked"));
        assert!(run(data!("subkey.sig"), &[data!("subkey_revoked.asc")]).unwrap_err().ends_with("is revoked"));
    }

    #[test]
    fn a_weak_hash_or_another_kind_of_signature_is_refused() {
        assert!(run(data!("sha1.sig"), &[data!("rsa3072.asc")]).unwrap_err().contains("weak"));
        assert!(run(data!("text.sig"), &[data!("p384.asc")]).unwrap_err().contains("not one over a file"));
    }

    #[test]
    fn rubbish_is_refused_and_does_not_panic() {
        let key = data!("p384.asc");
        for sig in ["", "hello", "-----BEGIN PGP SIGNATURE-----\n\n-----END PGP SIGNATURE-----\n", key] {
            assert!(run(sig, &[key]).is_err(), "{sig:.30}");
        }
        assert!(run(data!("p384.sig"), &["hello"]).is_err());
        let good = data!("p384.sig");
        for cut in 0..good.len() {
            if let Some(part) = good.get(..cut) {
                let _ = run(part, &[key]);
            }
        }
    }

    #[test]
    fn the_hash_is_sha3_384() {
        let path = std::env::temp_dir().join(format!("release_sig_{}", std::process::id()));
        std::fs::write(&path, b"abc").unwrap();
        // FIPS 202's example for "abc".
        let want = "ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25";
        assert_eq!(sha3_384_file(&path).unwrap(), want);
        std::fs::remove_file(&path).unwrap();
        assert!(sha3_384_file(&path).is_err());
    }
}
