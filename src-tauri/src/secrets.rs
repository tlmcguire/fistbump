// Stores the optional remote AI key in the OS keychain (macOS Keychain, Windows Credential
// Manager, Linux Secret Service) via `keyring`. Ports `app/main/secrets.js`.

use reqwest::Method;
use serde::{Deserialize, Serialize};
use serde_json::json;
use tokio::sync::Mutex;

use crate::backend::BackendManager;

const SERVICE_NAME: &str = "com.fistbump.desktop";
const REMOTE_KEY_USER: &str = "ai-remote-key";
// The person's own USAJOBS and Adzuna keys, kept as one JSON object. They are sent to `fistbump-core` at launch and
// stay in its memory only, the same way the remote AI key does.
const SOURCE_KEYS_USER: &str = "job-source-keys";
// The key that seals the personal-intelligence tables in the database. It is made on first use, kept
// only in the keychain, and handed to `fistbump-core` in its environment at launch.
const DATA_KEY_USER: &str = "data-key";

#[derive(Deserialize, Serialize)]
struct RemoteCredential {
    origin: String,
    key: String,
}

fn provider_origin(base_url: &str) -> Option<String> {
    let url = reqwest::Url::parse(base_url).ok()?;
    let origin = url.origin();
    matches!(url.scheme(), "http" | "https").then(|| origin.ascii_serialization())
}

pub struct SecretsStore {
    pub(crate) remote_change: Mutex<()>,
    pub(crate) sources_change: Mutex<()>,
    service: String,
    account: String,
}

impl Default for SecretsStore {
    fn default() -> Self {
        Self::new()
    }
}

impl SecretsStore {
    pub fn new() -> Self {
        Self {
            remote_change: Mutex::new(()),
            sources_change: Mutex::new(()),
            service: SERVICE_NAME.to_string(),
            account: REMOTE_KEY_USER.to_string(),
        }
    }

    fn entry(&self) -> Result<keyring::Entry, keyring::Error> {
        keyring::Entry::new(&self.service, &self.account)
    }

    fn get(&self, base_url: &str) -> Option<String> {
        let credential = self.entry().ok()?.get_password().ok()?;
        key_for_provider(&credential, base_url)
    }

    pub fn set(&self, base_url: &str, key: &str) -> bool {
        let (Ok(entry), Some(origin)) = (self.entry(), provider_origin(base_url)) else {
            return false;
        };
        let credential = RemoteCredential {
            origin,
            key: key.to_owned(),
        };
        serde_json::to_string(&credential).is_ok_and(|value| entry.set_password(&value).is_ok())
    }

    pub fn clear(&self) {
        if let Ok(entry) = self.entry() {
            let _ = entry.delete_credential();
        }
    }

    fn data_key_entry(&self) -> Result<keyring::Entry, keyring::Error> {
        keyring::Entry::new(&self.service, DATA_KEY_USER)
    }

    /// The base64 data key from the OS keychain, made and saved the first time. `None` when the keychain
    /// is unavailable, in which case the backend falls back to a key file in the data folder.
    pub fn data_key(&self) -> Option<String> {
        let entry = self.data_key_entry().ok()?;
        match entry.get_password() {
            Ok(existing) if !existing.is_empty() => Some(existing),
            Err(keyring::Error::NoEntry) | Ok(_) => {
                use base64::Engine as _;
                use rand::RngCore as _;
                let mut bytes = [0u8; 32];
                rand::thread_rng().fill_bytes(&mut bytes);
                let key = base64::engine::general_purpose::STANDARD.encode(bytes);
                entry.set_password(&key).ok()?;
                Some(key)
            }
            Err(_) => None,
        }
    }

    fn entries(&self) -> [Result<keyring::Entry, keyring::Error>; 4] {
        [
            self.entry(),
            self.data_key_entry(),
            self.source_entry(),
            crate::calendar::credential_entry(),
        ]
    }

    pub fn check_reset_access(&self) -> Result<(), String> {
        for entry in self.entries() {
            check_reset_credential(entry.and_then(|entry| entry.get_password()))?;
        }
        Ok(())
    }

    pub fn clear_for_reset(&self) -> Result<(), String> {
        for entry in self.entries() {
            check_reset_credential(entry.and_then(|entry| entry.delete_credential()))?;
        }
        Ok(())
    }

    fn source_entry(&self) -> Result<keyring::Entry, keyring::Error> {
        keyring::Entry::new(&self.service, SOURCE_KEYS_USER)
    }

    /// Keeps the job-source keys (a JSON object of strings) in the OS keychain. False when the keychain is unavailable.
    pub fn set_source_keys(&self, json: &str) -> bool {
        self.source_entry()
            .is_ok_and(|entry| entry.set_password(json).is_ok())
    }

    pub fn get_source_keys(&self) -> Option<String> {
        self.source_entry().ok()?.get_password().ok().filter(|v| !v.is_empty())
    }

    pub fn clear_source_keys(&self) -> bool {
        matches!(
            self.source_entry().and_then(|entry| entry.delete_credential()),
            Ok(()) | Err(keyring::Error::NoEntry)
        )
    }
}

fn check_reset_credential<T>(result: Result<T, keyring::Error>) -> Result<(), String> {
    match result {
        Ok(_) | Err(keyring::Error::NoEntry) => Ok(()),
        Err(err) => Err(format!(
            "Could not access saved credentials. Check that your system keychain is available and unlocked. {err}"
        )),
    }
}

/// At launch (and after a backend restart): hand the saved job-source keys to `fistbump-core`.
pub async fn restore_source_keys(backend: &BackendManager, secrets: &SecretsStore) -> bool {
    let _guard = secrets.sources_change.lock().await;
    let Some(raw) = secrets.get_source_keys() else {
        return false;
    };
    let Ok(body) = serde_json::from_str::<serde_json::Value>(&raw) else {
        return false;
    };
    if !body.is_object() {
        return false;
    }
    let res = backend
        .call(Method::PUT, "/v1/connectors/sources/keys", Some(body))
        .await;
    res.get("error").is_none()
}

fn key_for_provider(value: &str, base_url: &str) -> Option<String> {
    let credential: RemoteCredential = serde_json::from_str(value).ok()?;
    (credential.origin == provider_origin(base_url)? && !credential.key.is_empty())
        .then_some(credential.key)
}

/// At launch (and after a backend restart): when a remote provider is configured and a key
/// was saved in the OS keychain, send the key to `fistbump-core` so it stays only in memory.
pub async fn restore_remote_key(backend: &BackendManager, secrets: &SecretsStore) -> bool {
    let _guard = secrets.remote_change.lock().await;
    let status = backend.call(Method::GET, "/v1/ai/status", None).await;
    let Some(remote) = status.get("remote").and_then(|v| v.as_object()) else {
        return false;
    };
    let base_url = remote
        .get("base_url")
        .and_then(|v| v.as_str())
        .unwrap_or("");
    let has_key = remote
        .get("has_key")
        .and_then(|v| v.as_bool())
        .unwrap_or(false);
    if base_url.is_empty() || has_key {
        return false;
    }
    let Some(key) = secrets.get(base_url) else {
        return false;
    };
    let model = remote.get("model").and_then(|v| v.as_str()).unwrap_or("");
    let res = backend
        .call(
            Method::PUT,
            "/v1/ai/remote",
            Some(json!({
                "base_url": base_url,
                "model": model,
                "api_key": key,
            })),
        )
        .await;
    res.get("error").is_none()
}

#[cfg(test)]
mod tests {
    use super::key_for_provider;

    #[test]
    fn only_credentials_bound_to_the_current_origin_are_restored() {
        let value = r#"{"origin":"https://provider.example","key":"saved"}"#;
        assert_eq!(
            key_for_provider(value, "https://provider.example:443/v1").as_deref(),
            Some("saved")
        );
        assert!(key_for_provider(value, "https://other.example/v1").is_none());
        assert!(key_for_provider(value, "https://provider.example:8443/v1").is_none());
        assert!(key_for_provider("legacy-unbound-key", "https://provider.example/v1").is_none());
    }
}
