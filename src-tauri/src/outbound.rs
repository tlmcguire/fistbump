//! Item 69, "What left my machine": the shell's own requests off this computer (the community relay,
//! calendar feeds, update checks) are noted here and handed to the backend's log after each IPC call.
//! The backend reduces each URL to its host and a coarse path class, the same way it reduces its own
//! requests, so no query string, body, header or token is kept.

use std::sync::{Arc, Mutex};

use reqwest::Method;
use serde_json::{json, Value};

use crate::backend::BackendManager;

/// At most this many notes wait for the backend; the oldest go first.
const MAX_PENDING: usize = 64;

static PENDING: Mutex<Vec<Value>> = Mutex::new(Vec::new());

/// Notes one request. `sent` and `received` are body bytes; None means not known.
pub fn note(url: &str, purpose: &str, method: &str, status: u16, sent: Option<u64>, received: Option<u64>, failed: bool) {
    let mut pending = PENDING.lock().unwrap_or_else(|e| e.into_inner());
    if pending.len() >= MAX_PENDING {
        pending.remove(0);
    }
    pending.push(json!({
        "url": url,
        "purpose": purpose,
        "method": method,
        "status": status,
        "sent": sent,
        "received": received,
        "failed": failed,
    }));
}

/// The scheme and host of `url` only, for addresses whose path is itself a secret (calendar feeds).
pub fn origin_only(url: &reqwest::Url) -> String {
    format!("{}://{}/", url.scheme(), url.host_str().unwrap_or(""))
}

fn take() -> Vec<Value> {
    std::mem::take(&mut *PENDING.lock().unwrap_or_else(|e| e.into_inner()))
}

/// Sends the waiting notes to the backend in the background.
pub fn flush(backend: &Arc<BackendManager>) {
    let notes = take();
    if notes.is_empty() {
        return;
    }
    let backend = Arc::clone(backend);
    tauri::async_runtime::spawn(async move {
        for body in notes {
            let _ = backend.call(Method::POST, "/v1/outbound-log", Some(body)).await;
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn notes_are_bounded_and_calendar_paths_dropped() {
        take();
        for _ in 0..(MAX_PENDING + 5) {
            note("https://example.com/x", "Community relay", "GET", 200, None, Some(3), false);
        }
        assert_eq!(take().len(), MAX_PENDING);
        let url = reqwest::Url::parse("https://p01-caldav.icloud.com/published/2/secret?x=1").unwrap();
        assert_eq!(origin_only(&url), "https://p01-caldav.icloud.com/");
    }
}
