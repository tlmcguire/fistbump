//! Secret storage: the OS keychain in release builds, a local file in development.
//!
//! Rebuilt debug binaries are re-signed on every build, so macOS treats each one as a new app and
//! asks for the keychain password at launch. In debug builds this module keeps the same secrets
//! (AI key, job-source keys, data key, calendar addresses) in a 0600 JSON file inside the app data
//! folder instead, unless the person opts back into the keychain.
//!
//! Controls:
//!   FISTBUMP_DEV_SECRETS unset  → debug builds use the file, release builds use the keychain
//!   FISTBUMP_DEV_SECRETS=0      → always use the OS keychain
//!   FISTBUMP_DEV_SECRETS=1      → use `<data dir>/dev-secrets.json`
//!   FISTBUMP_DEV_SECRETS=<path> → use that file
//!
//! Release builds never touch the file store.

use std::collections::BTreeMap;
use std::io::Write;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, OnceLock};

static DEV_PATH: OnceLock<Option<PathBuf>> = OnceLock::new();
static DEV_LOCK: Mutex<()> = Mutex::new(());

/// Chooses the store once at startup. Safe to call more than once; the first call wins.
pub fn configure(data_dir: &Path) {
    let path = match std::env::var_os("FISTBUMP_DEV_SECRETS") {
        Some(value) if value == "0" => None,
        Some(value) if value == "1" => Some(data_dir.join("dev-secrets.json")),
        Some(value) if !value.is_empty() => Some(PathBuf::from(value)),
        _ if cfg!(debug_assertions) => Some(data_dir.join("dev-secrets.json")),
        _ => None,
    };
    if DEV_PATH.set(path.clone()).is_ok() {
        if let Some(file) = path {
            eprintln!("fistbump: development secrets stored at {} (set FISTBUMP_DEV_SECRETS=0 to use the keychain)", file.display());
        }
    }
}

fn dev_path() -> Option<PathBuf> {
    DEV_PATH.get().cloned().flatten()
}

#[derive(Debug)]
pub enum SecretError {
    NoEntry,
    Other(String),
}

impl std::fmt::Display for SecretError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            SecretError::NoEntry => write!(f, "no entry"),
            SecretError::Other(message) => write!(f, "{message}"),
        }
    }
}

/// One named secret: `service` names the app, `account` names the secret.
pub struct SecretSlot {
    service: String,
    account: String,
}

impl SecretSlot {
    pub fn new(service: &str, account: &str) -> Self {
        Self { service: service.to_string(), account: account.to_string() }
    }

    fn map_key(&self) -> String {
        format!("{}/{}", self.service, self.account)
    }

    fn read_file(path: &Path) -> Result<BTreeMap<String, String>, SecretError> {
        match std::fs::read_to_string(path) {
            Ok(text) => Ok(serde_json::from_str(&text).unwrap_or_default()),
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => Ok(BTreeMap::new()),
            Err(err) => Err(SecretError::Other(err.to_string())),
        }
    }

    fn write_file(path: &Path, map: &BTreeMap<String, String>) -> Result<(), SecretError> {
        if let Some(parent) = path.parent() {
            let _ = std::fs::create_dir_all(parent);
        }
        let text = serde_json::to_string_pretty(map).map_err(|e| SecretError::Other(e.to_string()))?;
        // Create with 0600 from the start so another account on the machine cannot read it.
        let mut options = std::fs::OpenOptions::new();
        options.write(true).create(true).truncate(true);
        #[cfg(unix)]
        {
            use std::os::unix::fs::OpenOptionsExt;
            options.mode(0o600);
        }
        let mut file = options.open(path).map_err(|e| SecretError::Other(e.to_string()))?;
        file.write_all(text.as_bytes()).map_err(|e| SecretError::Other(e.to_string()))?;
        Ok(())
    }

    pub fn get_password(&self) -> Result<String, SecretError> {
        if let Some(path) = dev_path() {
            let _guard = DEV_LOCK.lock().map_err(|e| SecretError::Other(e.to_string()))?;
            let map = Self::read_file(&path)?;
            return map.get(&self.map_key()).cloned().ok_or(SecretError::NoEntry);
        }
        let entry = keyring::Entry::new(&self.service, &self.account)
            .map_err(|e| SecretError::Other(e.to_string()))?;
        entry.get_password().map_err(|err| match err {
            keyring::Error::NoEntry => SecretError::NoEntry,
            other => SecretError::Other(other.to_string()),
        })
    }

    pub fn set_password(&self, value: &str) -> Result<(), SecretError> {
        if let Some(path) = dev_path() {
            let _guard = DEV_LOCK.lock().map_err(|e| SecretError::Other(e.to_string()))?;
            let mut map = Self::read_file(&path)?;
            map.insert(self.map_key(), value.to_string());
            return Self::write_file(&path, &map);
        }
        let entry = keyring::Entry::new(&self.service, &self.account)
            .map_err(|e| SecretError::Other(e.to_string()))?;
        entry.set_password(value).map_err(|e| SecretError::Other(e.to_string()))
    }

    pub fn delete_credential(&self) -> Result<(), SecretError> {
        if let Some(path) = dev_path() {
            let _guard = DEV_LOCK.lock().map_err(|e| SecretError::Other(e.to_string()))?;
            let mut map = Self::read_file(&path)?;
            if map.remove(&self.map_key()).is_some() {
                Self::write_file(&path, &map)?;
            }
            return Ok(());
        }
        let entry = keyring::Entry::new(&self.service, &self.account)
            .map_err(|e| SecretError::Other(e.to_string()))?;
        entry.delete_credential().map_err(|err| match err {
            keyring::Error::NoEntry => SecretError::NoEntry,
            other => SecretError::Other(other.to_string()),
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn temp_file(name: &str) -> PathBuf {
        let dir = std::env::temp_dir().join(format!("fistbump-secret-test-{}", std::process::id()));
        let _ = std::fs::create_dir_all(&dir);
        dir.join(name)
    }

    #[test]
    fn file_slots_round_trip_and_delete() {
        // Exercise the file format directly (independent of the process-wide DEV_PATH).
        let path = temp_file("round-trip.json");
        let _ = std::fs::remove_file(&path);
        let mut map = BTreeMap::new();
        map.insert("svc/acct".to_string(), "value".to_string());
        SecretSlot::write_file(&path, &map).unwrap();
        let read = SecretSlot::read_file(&path).unwrap();
        assert_eq!(read.get("svc/acct").map(String::as_str), Some("value"));
        map.remove("svc/acct");
        SecretSlot::write_file(&path, &map).unwrap();
        assert!(SecretSlot::read_file(&path).unwrap().is_empty());
        let _ = std::fs::remove_file(&path);
    }

    #[test]
    fn missing_file_reads_as_empty() {
        let path = temp_file("missing.json");
        let _ = std::fs::remove_file(&path);
        assert!(SecretSlot::read_file(&path).unwrap().is_empty());
    }
}
