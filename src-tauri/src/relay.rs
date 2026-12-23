//! The one place Fistbump talks to a server of its own: the community relay (relay/ in this repository), a small
//! Cloudflare Worker that files issue reports on GitHub and collects job boards people chose to share. It runs only
//! when the person asks for it (sending a report, sharing boards, or using shared boards in Settings).
//!
//! The page cannot reach the network itself (its content security policy allows only the app), so it asks through
//! the `relay:*` channels, and only these paths can be reached. `relay:plugin-install` is sent only when the person
//! turned on Count my plugin installs, and carries just a plugin ID and version.

use std::time::Duration;

use serde_json::{json, Value};

/// The relay's address. A build can point elsewhere with FISTBUMP_RELAY_URL (at build time or when it runs).
const MAX_RESPONSE_BYTES: usize = 4 * 1024 * 1024;
const DEFAULT_RELAY: &str = "https://fistbump-relay.tymcg.workers.dev";

fn base() -> String {
    std::env::var("FISTBUMP_RELAY_URL")
        .ok()
        .or_else(|| option_env!("FISTBUMP_RELAY_URL").map(str::to_string))
        .unwrap_or_else(|| DEFAULT_RELAY.to_string())
        .trim_end_matches('/')
        .to_string()
}

fn fail(code: &str, message: impl Into<String>) -> Value {
    json!({ "error": { "code": code, "message": message.into(), "details": Value::Null } })
}

/// `relay:similar` (words) · `relay:report` (report) · `relay:share-boards` (boards) · `relay:boards` () · `relay:share-listing` (listing) · `relay:listings` ().
pub async fn call(channel: &str, a0: Option<&Value>) -> Value {
    let client = match reqwest::Client::builder()
        .timeout(Duration::from_secs(20))
        .redirect(reqwest::redirect::Policy::none())
        .user_agent(concat!("Fistbump/", env!("CARGO_PKG_VERSION")))
        .build()
    {
        Ok(c) => c,
        Err(err) => return fail("internal", format!("Could not start a connection: {err}")),
    };
    let root = base();
    let request = match channel {
        "relay:similar" => {
            let words = a0
                .and_then(Value::as_str)
                .unwrap_or("")
                .chars()
                .take(200)
                .collect::<String>();
            client
                .get(format!("{root}/v1/reports/similar"))
                .query(&[("q", words)])
        }
        "relay:report" => match a0 {
            Some(body) if body.is_object() => client.post(format!("{root}/v1/reports")).json(body),
            _ => {
                return fail(
                    "validation_failed",
                    "A report needs a title and what happened.",
                )
            }
        },
        "relay:share-boards" => match a0 {
            Some(body) if body.is_object() => client.post(format!("{root}/v1/boards")).json(body),
            _ => return fail("validation_failed", "Nothing to share."),
        },
        "relay:boards" => client.get(format!("{root}/v1/boards")),
        "relay:share-listing" => match a0 {
            Some(body) if body.is_object() => client.post(format!("{root}/v1/listings")).json(body),
            _ => return fail("validation_failed", "Nothing to share."),
        },
        "relay:listings" => client.get(format!("{root}/v1/listings")),
        "relay:plugin-install" => match a0 {
            Some(body) if body.is_object() => {
                // Only the two fields the relay counts leave this computer.
                let id = body.get("plugin_id").and_then(Value::as_str).unwrap_or("");
                let version = body.get("version").and_then(Value::as_str).unwrap_or("");
                client.post(format!("{root}/v1/plugin-installs")).json(&json!({ "plugin_id": id, "version": version }))
            }
            _ => return fail("validation_failed", "Nothing to send."),
        },
        _ => return fail("validation_failed", format!("Unknown channel: {channel}")),
    };
    let request = match request.build() {
        Ok(r) => r,
        Err(err) => return fail("internal", format!("Could not build the request: {err}")),
    };
    // Item 69: what leaves this computer is noted for the "What left my machine" log.
    let noted_url = request.url().to_string();
    let noted_method = request.method().as_str().to_string();
    let noted_sent = request.body().and_then(|b| b.as_bytes()).map(|b| b.len() as u64).unwrap_or(0);
    let noted = |status: u16, received: u64, failed: bool| {
        crate::outbound::note(&noted_url, "Community relay", &noted_method, status, Some(noted_sent), Some(received), failed);
    };
    let mut response = match client.execute(request).await {
        Ok(r) => r,
        Err(err) if err.is_timeout() => {
            noted(0, 0, true);
            return fail(
                "unavailable",
                "The Fistbump community service did not answer in time. Try again later.",
            )
        }
        Err(_) => {
            noted(0, 0, true);
            return fail(
                "unavailable",
                "Could not reach the Fistbump community service. Check your connection and try again.",
            );
        }
    };
    let status = response.status();
    let mut bytes = Vec::new();
    loop {
        match response.chunk().await {
            Ok(Some(chunk)) if chunk.len() <= MAX_RESPONSE_BYTES - bytes.len() => {
                bytes.extend_from_slice(&chunk);
            }
            Ok(Some(_)) => {
                noted(status.as_u16(), bytes.len() as u64, true);
                return fail("unavailable", "The community response was too large.");
            }
            Ok(None) => break,
            Err(_) => {
                noted(status.as_u16(), bytes.len() as u64, true);
                return fail(
                    "unavailable",
                    "The community response ended before it was complete.",
                )
            }
        }
    }
    noted(status.as_u16(), bytes.len() as u64, false);
    let body: Value = serde_json::from_slice(&bytes).unwrap_or(Value::Null);
    if status.is_success() {
        return if body.is_object() {
            body
        } else {
            fail(
                "unavailable",
                "The community service returned invalid data.",
            )
        };
    }
    let message = body
        .pointer("/error/message")
        .and_then(Value::as_str)
        .map(str::to_string)
        .unwrap_or_else(|| format!("The community service answered {status}."));
    let code = if status.as_u16() == 429 {
        "rate_limited"
    } else {
        "unavailable"
    };
    fail(code, message)
}
