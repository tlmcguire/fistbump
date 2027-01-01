// Pure channel-to-route mapping and input validation for IPC commands.
// Ports the `ROUTES` table and validators from `app/main/ipc-handlers.js`.

use reqwest::Method;
use serde_json::{json, Value};

pub const MAX_IMPORT_BYTES: usize = 5 * 1024 * 1024;
pub const IMPORT_EXTENSIONS: &[&str] = &["pdf", "docx", "odt", "txt", "md"];
pub const AI_MODES: &[&str] = &["auto", "local", "remote", "rules"];
pub const AI_ENGINES: &[&str] = &["local", "remote"];
pub const CLEANUP_TARGETS: &[&str] = &[
    "cache",
    "partial_downloads",
    "old_jobs",
    "trash",
    "unused_models",
];

pub fn bad(message: impl Into<String>) -> Value {
    json!({
        "error": {
            "code": "validation_failed",
            "message": message.into(),
            "details": Value::Null
        }
    })
}

pub fn seg(s: &str) -> String {
    urlencoding::encode(s).into_owned()
}

pub fn as_id(v: Option<&Value>) -> Option<i64> {
    v.and_then(|x| x.as_i64()).filter(|&id| id > 0)
}

pub fn as_object(v: Option<&Value>) -> Option<&Value> {
    v.filter(|x| x.is_object())
}

pub fn as_non_empty_str(v: Option<&Value>) -> Option<&str> {
    v.and_then(|x| x.as_str()).filter(|s| !s.trim().is_empty())
}

pub fn as_id_list(v: Option<&Value>) -> Option<Vec<i64>> {
    let arr = v?.as_array()?;
    if arr.is_empty() || arr.len() > 1000 {
        return None;
    }
    let mut ids = Vec::with_capacity(arr.len());
    for item in arr {
        ids.push(as_id(Some(item))?);
    }
    Some(ids)
}

pub fn build_query(values: Option<&Value>, allowed: &[&str]) -> String {
    let Some(obj) = values.and_then(|v| v.as_object()) else {
        return String::new();
    };
    let mut pairs = Vec::new();
    for &key in allowed {
        if let Some(s) = obj.get(key).and_then(|v| v.as_str()) {
            if !s.is_empty() {
                pairs.push(format!("{}={}", seg(key), seg(s)));
            }
        }
    }
    if pairs.is_empty() {
        String::new()
    } else {
        format!("?{}", pairs.join("&"))
    }
}

pub fn base_name(name: &str) -> &str {
    name.rsplit(['/', '\\']).next().unwrap_or(name)
}

fn extension_of(name: &str) -> String {
    let base = base_name(name);
    match base.rsplit_once('.') {
        Some((_, ext)) if !ext.is_empty() => ext.to_ascii_lowercase(),
        _ => String::new(),
    }
}

pub fn check_import(name: &str, size: usize) -> Option<Value> {
    let ext = extension_of(name);
    if !IMPORT_EXTENSIONS.contains(&ext.as_str()) {
        return Some(bad(format!(
            "{} is not a PDF, .docx, .odt, .txt or .md file.",
            base_name(name)
        )));
    }
    if size == 0 {
        return Some(bad("The file is empty or could not be read."));
    }
    if size > MAX_IMPORT_BYTES {
        return Some(bad(
            "The file is larger than 5 MB. Export it again without images, or paste the text instead.",
        ));
    }
    None
}

/// Parses `Content-Disposition` (`filename*` or `filename`) and strips path segments/control chars.
pub fn suggested_name(header: Option<&str>, fallback: &str) -> String {
    let h = header.unwrap_or("");
    let mut name = String::new();

    if let Some(idx) = h.to_ascii_lowercase().find("filename*") {
        let rest = &h[idx..];
        if let Some(eq) = rest.find('=') {
            let mut val = rest[eq + 1..].split(';').next().unwrap_or("").trim();
            if let Some(pos) = val.to_ascii_lowercase().find("utf-8''") {
                val = &val[pos + 7..];
            }
            if let Ok(decoded) = urlencoding::decode(val) {
                name = decoded.into_owned();
            }
        }
    }

    if name.is_empty() {
        for part in h.split(';') {
            let trimmed = part.trim();
            let lower = trimmed.to_ascii_lowercase();
            if lower.starts_with("filename=") {
                let raw = trimmed["filename=".len()..].trim();
                name = raw.trim_matches('"').to_string();
                break;
            }
        }
    }

    let cleaned: String = base_name(&name)
        .chars()
        .filter(|&c| (c as u32) >= 0x20)
        .collect();
    let cleaned = cleaned.trim();
    if cleaned.is_empty() || cleaned == "." || cleaned == ".." {
        fallback.to_string()
    } else {
        cleaned.to_string()
    }
}

/// Maps direct REST channels to `(Method, path, optional JSON body)` or returns a validation error.
pub fn route_for_channel(
    channel: &str,
    args: &[Value],
) -> Option<Result<(Method, String, Option<Value>), Value>> {
    let a0 = args.first();
    let a1 = args.get(1);
    let a2 = args.get(2);

    let res = match channel {
        "resume:get" => Ok((Method::GET, "/v1/resume".into(), None)),
        "resume:putProfile" => match as_object(a0) {
            Some(p) => Ok((Method::PUT, "/v1/resume/profile".into(), Some(p.clone()))),
            None => Err(bad("Invalid profile")),
        },
        "resume:preview" => Ok((Method::GET, "/v1/resume/preview".into(), None)),
        "resume:health" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/resume/health?job_id={id}"), None)),
            None => Ok((Method::GET, "/v1/resume/health".into(), None)),
        },
        "resume:audit" => {
            let qs = match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
                Some(style) => format!("?style={}", seg(style)),
                None => String::new(),
            };
            Ok((Method::GET, format!("/v1/resume/audit{qs}"), None))
        }
        "ai:status" => Ok((Method::GET, "/v1/ai/status".into(), None)),
        "ai:setMode" => match a0.and_then(|v| v.as_str()).filter(|m| AI_MODES.contains(m)) {
            Some(mode) => Ok((
                Method::PUT,
                "/v1/ai/mode".into(),
                Some(json!({ "mode": mode })),
            )),
            None => Err(bad("Choose automatic, local, remote or rules.")),
        },
        "resume:importText" => match as_non_empty_str(a0) {
            Some(text) => Ok((
                Method::POST,
                "/v1/resume/import".into(),
                Some(json!({ "text": text })),
            )),
            None => Err(bad("Paste the text of your resume.")),
        },
        "resume:importApply" => match as_object(a0)
            .filter(|b| b.get("draft").map(|d| d.is_object()).unwrap_or(false))
        {
            Some(body) => Ok((
                Method::POST,
                "/v1/resume/import/apply".into(),
                Some(body.clone()),
            )),
            None => Err(bad("Invalid import")),
        },

        "experiences:create" => match as_object(a0) {
            Some(e) => Ok((
                Method::POST,
                "/v1/resume/experiences".into(),
                Some(e.clone()),
            )),
            None => Err(bad("Invalid experience")),
        },
        "experiences:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(e)) => Ok((
                Method::PUT,
                format!("/v1/resume/experiences/{id}"),
                Some(e.clone()),
            )),
            _ => Err(bad("Invalid experience")),
        },
        "experiences:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/resume/experiences/{id}"), None)),
            None => Err(bad("Invalid experience id")),
        },

        "education:create" => match as_object(a0) {
            Some(e) => Ok((
                Method::POST,
                "/v1/resume/education".into(),
                Some(e.clone()),
            )),
            None => Err(bad("Invalid education entry")),
        },
        "education:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(e)) => Ok((
                Method::PUT,
                format!("/v1/resume/education/{id}"),
                Some(e.clone()),
            )),
            _ => Err(bad("Invalid education entry")),
        },
        "education:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/resume/education/{id}"), None)),
            None => Err(bad("Invalid education id")),
        },

        "lock:status" => Ok((Method::GET, "/v1/lock".into(), None)),
        "lock:lock" => Ok((Method::POST, "/v1/lock/lock".into(), Some(serde_json::json!({})))),
        "lock:enable" | "lock:unlock" | "lock:disable" => {
            let path = channel.trim_start_matches("lock:");
            match a0.and_then(|v| v.as_str()) {
                Some(p) => Ok((Method::POST, format!("/v1/lock/{path}"), Some(serde_json::json!({"password": p})))),
                None => Err(bad("Enter the password")),
            }
        }
        "lock:change" => match (a0.and_then(|v| v.as_str()), a1.and_then(|v| v.as_str())) {
            (Some(c), Some(p)) => Ok((Method::POST, "/v1/lock/change".into(), Some(serde_json::json!({"current": c, "password": p})))),
            _ => Err(bad("Enter the current and the new password")),
        },
        "lock:recover" => match (a0.and_then(|v| v.as_str()), a1.and_then(|v| v.as_str())) {
            (Some(secret), Some(p)) => Ok((Method::POST, "/v1/lock/recover".into(), Some(serde_json::json!({"secret": secret, "password": p})))),
            _ => Err(bad("Enter the recovery code and the new password")),
        },
        "resumes:list" => match a0.and_then(|v| v.as_u64()) {
            Some(track) if track > 0 => Ok((Method::GET, format!("/v1/resumes?track={track}"), None)),
            _ => Ok((Method::GET, "/v1/resumes".into(), None)),
        },
        "tracks:list" => Ok((Method::GET, "/v1/career-tracks".into(), None)),
        "tracks:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/career-tracks".into(), Some(b.clone()))),
            None => Err(bad("Name the track")),
        },
        "tracks:rename" => match (as_id(a0), a1.and_then(|v| v.as_str())) {
            (Some(id), Some(name)) => Ok((Method::PUT, format!("/v1/career-tracks/{id}"), Some(serde_json::json!({"name": name})))),
            _ => Err(bad("Invalid track")),
        },
        "tracks:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/career-tracks/{id}"), None)),
            None => Err(bad("Invalid track id")),
        },
        "resumes:diff" => match (as_id(a0), as_id(a1)) {
            (Some(id), Some(other)) => Ok((Method::GET, format!("/v1/resumes/{id}/diff?compare={other}"), None)),
            _ => Err(bad("Invalid resume id")),
        },
        "resumes:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/resumes/{id}"), None)),
            None => Err(bad("Invalid resume id")),
        },
        "resumes:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/resumes".into(), Some(b.clone()))),
            None => Err(bad("Invalid resume")),
        },
        "resumes:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::PUT, format!("/v1/resumes/{id}"), Some(b.clone()))),
            _ => Err(bad("Invalid resume")),
        },
        "resumes:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/resumes/{id}"), None)),
            None => Err(bad("Invalid resume id")),
        },

        "revisions:create" => match as_object(a0).filter(|b| as_id(b.get("job_id")).is_some()) {
            Some(b) => Ok((Method::POST, "/v1/revisions".into(), Some(b.clone()))),
            None => Err(bad("Choose a job first.")),
        },
        // Item 16: queue tailoring for many jobs at once.
        "revisions:queue" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/revisions/queue".into(), Some(b.clone()))),
            None => Err(bad("Invalid queue request.")),
        },
        "revisions:list" => {
            let path = match as_id(a0) {
                Some(id) => format!("/v1/revisions?job_id={id}"),
                None => "/v1/revisions".into(),
            };
            Ok((Method::GET, path, None))
        }
        "revisions:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/revisions/{id}"), None)),
            None => Err(bad("Invalid revision id")),
        },
        "revisions:cancel" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/revisions/{id}/cancel"), None)),
            None => Err(bad("Invalid revision id")),
        },
        "revisions:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/revisions/{id}"), None)),
            None => Err(bad("Invalid revision id")),
        },
        "suggestions:accept" => match (as_id(a0), as_id(a1)) {
            (Some(rid), Some(sid)) => Ok((
                Method::POST,
                format!("/v1/revisions/{rid}/suggestions/{sid}/accept"),
                None,
            )),
            _ => Err(bad("Invalid suggestion")),
        },
        "suggestions:reject" => match (as_id(a0), as_id(a1)) {
            (Some(rid), Some(sid)) => Ok((
                Method::POST,
                format!("/v1/revisions/{rid}/suggestions/{sid}/reject"),
                None,
            )),
            _ => Err(bad("Invalid suggestion")),
        },
        "suggestions:edit" => match (as_id(a0), as_id(a1), as_non_empty_str(a2)) {
            (Some(rid), Some(sid), Some(text)) => Ok((
                Method::POST,
                format!("/v1/revisions/{rid}/suggestions/{sid}/edit"),
                Some(json!({ "edited_text": text })),
            )),
            _ => Err(bad("Write the edited text.")),
        },

        "tailored:create" => match as_id(a0) {
            Some(rid) => Ok((
                Method::POST,
                "/v1/tailored-resumes".into(),
                Some(json!({ "revision_id": rid })),
            )),
            None => Err(bad("Invalid revision id")),
        },
        "tailored:createBlank" => match as_id(a0) {
            Some(job_id) => {
                let body = match as_id(a1) {
                    Some(base_id) => json!({ "job_id": job_id, "base_resume_id": base_id }),
                    None => json!({ "job_id": job_id }),
                };
                Ok((Method::POST, "/v1/tailored-resumes".into(), Some(body)))
            }
            None => Err(bad("Choose a job first.")),
        },
        //every tailored resume with its job and stage, for the library; the argument is an optional search
        "tailored:library" => {
            let q = a0.and_then(|v| v.as_str()).unwrap_or("").trim();
            let track = a1.and_then(|v| v.as_u64()).filter(|t| *t > 0).map(|t| format!("&track={t}")).unwrap_or_default();
            Ok((
                Method::GET,
                format!("/v1/tailored-library?q={}{}", seg(q), track),
                None,
            ))
        }
        "tailored:list" => {
            let path = match as_id(a0) {
                Some(id) => format!("/v1/tailored-resumes?job_id={id}"),
                None => "/v1/tailored-resumes".into(),
            };
            Ok((Method::GET, path, None))
        }
        "tailored:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/tailored-resumes/{id}"), None)),
            None => Err(bad("Invalid id")),
        },
        "tailored:update" => match (as_id(a0), as_non_empty_str(a1)) {
            (Some(id), Some(content)) => Ok((
                Method::PUT,
                format!("/v1/tailored-resumes/{id}"),
                Some(json!({ "content": content })),
            )),
            _ => Err(bad("The resume cannot be empty.")),
        },
        "tailored:diff" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/tailored-resumes/{id}/diff"), None)),
            None => Err(bad("Invalid id")),
        },
        "tailored:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/tailored-resumes/{id}"), None)),
            None => Err(bad("Invalid id")),
        },

        "models:list" => Ok((Method::GET, "/v1/models".into(), None)),
        "models:get" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(id) => Ok((Method::GET, format!("/v1/models/{}", seg(id)), None)),
            None => Err(bad("Invalid model id")),
        },
        "models:download" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(id) => Ok((
                Method::POST,
                format!("/v1/models/{}/download", seg(id)),
                None,
            )),
            None => Err(bad("Invalid model id")),
        },
        "models:downloadStatus" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(id) => Ok((
                Method::GET,
                format!("/v1/models/downloads/{}", seg(id)),
                None,
            )),
            None => Err(bad("Invalid download id")),
        },
        "models:cancelDownload" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(id) => Ok((
                Method::DELETE,
                format!("/v1/models/downloads/{}", seg(id)),
                None,
            )),
            None => Err(bad("Invalid download id")),
        },
        "models:delete" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(id) => Ok((Method::DELETE, format!("/v1/models/{}", seg(id)), None)),
            None => Err(bad("Invalid model id")),
        },

        "agents:list" => Ok((Method::GET, "/v1/agent-connections".into(), None)),
        "agents:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/agent-connections".into(), Some(body.clone()))),
            None => Err(bad("Enter an agent connection name and permission level.")),
        },
        "agents:updateScopes" => match (as_id(a0), a1.and_then(Value::as_array)) {
            (Some(id), Some(scopes)) => Ok((
                Method::PUT,
                format!("/v1/agent-connections/{id}"),
                Some(json!({ "scopes": scopes })),
            )),
            _ => Err(bad("Choose agent permissions.")),
        },
        "agents:revoke" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/agent-connections/{id}"), None)),
            None => Err(bad("Invalid agent connection.")),
        },
        "agents:activity" => Ok((Method::GET, "/v1/agent-activity".into(), None)),
        "agents:approvalCount" => Ok((Method::GET, "/v1/agent-approvals/count".into(), None)),
        "agents:approvals" => Ok((Method::GET, "/v1/agent-approvals".into(), None)),
        "agents:decide" => match (as_id(a0), a1.and_then(Value::as_str)) {
            (Some(id), Some(decision)) => Ok((
                Method::POST,
                format!("/v1/agent-approvals/{id}"),
                Some(json!({ "decision": decision })),
            )),
            _ => Err(bad("Invalid agent approval.")),
        },
        "catalog:collections" => Ok((Method::GET, "/v1/catalog/collections".into(), None)),
        "catalog:previewAlert" | "catalog:importAlert" => match as_object(a0) {
            Some(body) => {
                let action = if channel == "catalog:previewAlert" {
                    "preview"
                } else {
                    "import"
                };
                Ok((
                    Method::POST,
                    format!("/v1/catalog/alerts/{action}"),
                    Some(body.clone()),
                ))
            }
            None => Err(bad("Choose a job alert.")),
        },
        "catalog:save" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/catalog/{id}/save"), None)),
            None => Err(bad("Invalid catalog listing.")),
        },

        "plugins:list" => Ok((Method::GET, "/v1/plugins".into(), None)),
        "plugins:catalog" => Ok((
            Method::GET,
            if a0.and_then(Value::as_bool) == Some(true) {
                "/v1/plugins/catalog?refresh=1".into()
            } else {
                "/v1/plugins/catalog".into()
            },
            None,
        )),
        "plugins:install" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/plugins".into(), Some(body.clone()))),
            None => Err(bad("Choose a plugin.")),
        },
        "plugins:toggle" | "plugins:remove" => match a0.and_then(Value::as_str).filter(|id| {
            !id.is_empty() && id.len() <= 64 && id.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'-')
        }) {
            Some(id) if channel == "plugins:remove" => Ok((Method::DELETE, format!("/v1/plugins/{id}"), None)),
            Some(id) => match a1.and_then(Value::as_bool) {
                Some(enabled) => Ok((Method::PUT, format!("/v1/plugins/{id}"), Some(json!({ "enabled": enabled })))),
                None => Err(bad("Choose whether to enable this plugin.")),
            },
            None => Err(bad("Invalid plugin ID.")),
        },
        "settings:get" => Ok((Method::GET, "/v1/settings".into(), None)),
        "settings:put" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/settings".into(), Some(v.clone()))),
            None => Err(bad("Invalid settings")),
        },
        // Item 45: relevance feedback on search results. The vote stays on this computer and
        // only nudges the next run of a relevance search; it is never sent to a provider.
        "search:local" => match a0.and_then(|v| v.get("q")).and_then(|v| v.as_str()) {
            Some(q) if !q.trim().is_empty() => {
                let limit = a0
                    .and_then(|v| v.get("limit"))
                    .and_then(|v| v.as_i64())
                    .unwrap_or(20)
                    .clamp(1, 50);
                Ok((Method::GET, format!("/v1/search/local?q={}&limit={}", seg(q), limit), None))
            }
            _ => Err(bad("Type something to search.")),
        },
        "search:feedback" => match as_object(a0) {
            Some(v) => Ok((Method::POST, "/v1/search/feedback".into(), Some(v.clone()))),
            None => Err(bad("Invalid vote")),
        },

        "intelligence:get" => Ok((Method::GET, "/v1/intelligence".into(), None)),
        "intelligence:brief" => Ok((Method::GET, "/v1/intelligence/brief".into(), None)),
        "intelligence:forget" => Ok((Method::DELETE, "/v1/intelligence".into(), None)),
        "intelligence:setLearning" => match a0.and_then(Value::as_bool) {
            Some(enabled) => Ok((Method::PUT, "/v1/intelligence/learning".into(), Some(json!({ "enabled": enabled })))),
            None => Err(bad("Choose whether learning is on.")),
        },
        "intelligence:putSkill" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/intelligence/skills".into(), Some(v.clone()))),
            None => Err(bad("Invalid skill")),
        },
        "intelligence:deleteSkill" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/intelligence/skills/{id}"), None)),
            None => Err(bad("Invalid skill")),
        },
        "intelligence:putPreference" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/intelligence/preferences".into(), Some(v.clone()))),
            None => Err(bad("Invalid preference")),
        },
        "intelligence:deletePreference" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/intelligence/preferences/{id}"), None)),
            None => Err(bad("Invalid preference")),
        },
        "intelligence:feedback" => match as_object(a0) {
            Some(v) => Ok((Method::POST, "/v1/intelligence/feedback".into(), Some(v.clone()))),
            None => Err(bad("Invalid feedback")),
        },
        "intelligence:putMute" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/intelligence/mutes".into(), Some(v.clone()))),
            None => Err(bad("Invalid mute")),
        },
        "intelligence:deleteMute" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/intelligence/mutes/{id}"), None)),
            None => Err(bad("Invalid mute id")),
        },
        "intelligence:putWin" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/intelligence/wins".into(), Some(v.clone()))),
            None => Err(bad("Invalid win")),
        },
        "intelligence:deleteWin" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/intelligence/wins/{id}"), None)),
            None => Err(bad("Invalid win id")),
        },
        "intelligence:useWin" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/intelligence/wins/{id}/use"), None)),
            None => Err(bad("Invalid win id")),
        },
        "intelligence:dismissWin" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/intelligence/wins/{id}/dismiss"), None)),
            None => Err(bad("Invalid win id")),
        },
        "intelligence:putCareer" => match as_object(a0) {
            Some(v) => Ok((Method::PUT, "/v1/intelligence/career".into(), Some(v.clone()))),
            None => Err(bad("Invalid career")),
        },
        "intelligence:packet" => match a0.and_then(Value::as_str) {
            // only a plain date reaches the query string
            Some(day) if day.len() == 10 && day.chars().all(|c| c.is_ascii_digit() || c == '-') => {
                Ok((Method::GET, format!("/v1/intelligence/packet?since={day}"), None))
            }
            None => Ok((Method::GET, "/v1/intelligence/packet".into(), None)),
            _ => Err(bad("Invalid date")),
        },
        "intelligence:explain" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/intelligence/explain/{id}"), None)),
            None => Err(bad("Invalid job id")),
        },
        "intelligence:stories" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/intelligence/stories/{id}"), None)),
            None => Err(bad("Invalid job id")),
        },
        "intelligence:exportBackup" => match as_object(a0) {
            Some(v) => Ok((Method::POST, "/v1/intelligence/export".into(), Some(v.clone()))),
            None => Err(bad("Invalid backup request")),
        },
        "intelligence:importBackup" => match as_object(a0) {
            Some(v) => Ok((Method::POST, "/v1/intelligence/import".into(), Some(v.clone()))),
            None => Err(bad("Invalid backup")),
        },

        "savedSearches:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/saved-searches/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid saved search")),
        },

        "automation:testWebhook" => Ok((Method::POST, "/v1/automation/webhook/test".into(), None)),

        "jobs:parse" => match as_non_empty_str(a0) {
            Some(raw_text) => Ok((
                Method::POST,
                "/v1/jobs/parse".into(),
                Some(json!({ "raw_text": raw_text })),
            )),
            None => Err(bad("Paste the job posting.")),
        },
        "jobs:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/jobs".into(), Some(b.clone()))),
            None => Err(bad("Invalid job")),
        },
        "jobs:list" => {
            let mut merged = a1.and_then(|v| v.as_object()).cloned().unwrap_or_default();
            if let Some(q) = a0.and_then(|v| v.as_str()) {
                if !q.is_empty() {
                    merged.insert("q".into(), Value::String(q.to_string()));
                }
            }
            let qs = build_query(
                Some(&Value::Object(merged)),
                &["q", "archived", "trashed", "saved_by_rule", "limit", "offset"],
            );
            Ok((Method::GET, format!("/v1/jobs{qs}"), None))
        }
        "jobs:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/jobs/{id}"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:similar" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/jobs/{id}/similar"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:moreLike" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/jobs/more-like".into(), Some(body.clone()))),
            _ => Err(bad("Invalid posting")),
        },
        "modelRouting:get" => Ok((Method::GET, "/v1/model-routing".into(), None)),
        "jobs:similarApplications" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/jobs/{id}/similar-applications"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:semanticRelated" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/jobs/{id}/semantic-related"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::PUT, format!("/v1/jobs/{id}"), Some(b.clone()))),
            _ => Err(bad("Invalid job")),
        },
        "jobs:delete-preview" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/jobs/delete-preview".into(), Some(body.clone()))),
            None => Err(bad("Select jobs to delete.")),
        },
        "jobs:batch" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/jobs/batch".into(), Some(body.clone()))),
            None => Err(bad("Select a batch job action.")),
        },
        "jobs:compare" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/jobs/compare".into(), Some(body.clone()))),
            None => Err(bad("Choose 2 or 3 jobs to compare.")),
        },
        "jobs:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/jobs/{id}"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:analyzeText" => match as_non_empty_str(a0) {
            Some(raw_text) => Ok((
                Method::POST,
                "/v1/jobs/analyze".into(),
                Some(json!({ "raw_text": raw_text })),
            )),
            None => Err(bad("No posting text.")),
        },
        "jobs:analyze" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/jobs/{id}/analyze"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:analyzeBatch" => match a0.and_then(|v| v.as_array()) {
            Some(ids) if !ids.is_empty() => Ok((
                Method::POST,
                "/v1/jobs/analyze-batch".into(),
                Some(json!({ "ids": ids })),
            )),
            _ => Err(bad("No jobs to analyze.")),
        },
        "jobs:archive" => match as_id(a0) {
            Some(id) => {
                let archive_app = a1
                    .and_then(|v| v.get("archive_application"))
                    .and_then(|v| v.as_bool())
                    .unwrap_or(false);
                Ok((
                    Method::POST,
                    format!("/v1/jobs/{id}/archive"),
                    Some(json!({ "archive_application": archive_app })),
                ))
            }
            None => Err(bad("Invalid job id")),
        },
        "jobs:unarchive" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/jobs/{id}/unarchive"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:trash" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/jobs/{id}/trash"), None)),
            None => Err(bad("Invalid job id")),
        },
        "jobs:restore" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/jobs/{id}/restore"), None)),
            None => Err(bad("Invalid job id")),
        },

        "cost:analyze" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/cost".into(), Some(b.clone()))),
            None => Err(bad("Invalid posting")),
        },
        "cost:compare" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/cost/compare".into(), Some(b.clone()))),
            None => Err(bad("Invalid comparison")),
        },
        "adjacent:list" => Ok((Method::GET, "/v1/suggestions/adjacent".into(), None)),
        "adjacent:mute" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/suggestions/adjacent/mute".into(), Some(b.clone()))),
            None => Err(bad("Invalid mute")),
        },
        "market:pack" => Ok((Method::GET, "/v1/market/pack".into(), None)),
        "market:occupation" => match as_object(a0) {
            Some(b) => Ok((Method::GET, format!("/v1/market/occupation/{}", b.get("soc").and_then(|v| v.as_str()).unwrap_or("")), None)),
            None => Err(bad("Invalid occupation")),
        },
        "market:signals" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/market/signals".into(), Some(b.clone()))),
            None => Err(bad("Invalid posting")),
        },
        "market:refresh" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/market/refresh".into(), Some(b.clone()))),
            None => Err(bad("Invalid refresh")),
        },
        "applications:list" => {
            let qs = build_query(a0, &["status", "q", "archived"]);
            Ok((Method::GET, format!("/v1/applications{qs}"), None))
        }
        "applications:stats" => Ok((Method::GET, "/v1/applications/stats".into(), None)),
        "achievements:list" => Ok((Method::GET, "/v1/achievements".into(), None)),
        "applications:goal" => Ok((Method::GET, "/v1/applications/goal".into(), None)),
        "applications:emailSuggestion" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/applications/email-suggestion".into(), Some(b.clone()))),
            None => Err(bad("Expected an email.")),
        },
        "applications:emailStage" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::POST, format!("/v1/applications/{id}/email-stage"), Some(b.clone()))),
            _ => Err(bad("Invalid stage move")),
        },
        "applications:import" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/applications/import".into(), Some(b.clone()))),
            None => Err(bad("Expected the CSV import body.")),
        },
        "applications:create" => match as_object(a0).filter(|b| as_id(b.get("job_id")).is_some()) {
            Some(b) => Ok((Method::POST, "/v1/applications".into(), Some(b.clone()))),
            None => Err(bad("Choose a job first.")),
        },
        "applications:submittedPacket" | "applications:recordPacket" => match as_id(a0) {
            Some(id) => {
                let path = format!("/v1/applications/{id}/submitted-packet");
                if channel == "applications:submittedPacket" {
                    Ok((Method::GET, path, None))
                } else {
                    match as_object(a1) {
                        Some(body) => Ok((Method::PUT, path, Some(body.clone()))),
                        None => Err(bad("Expected the application packet.")),
                    }
                }
            }
            None => Err(bad("Expected an application ID.")),
        },
        "applications:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}"), None)),
            None => Err(bad("Invalid application id")),
        },
        "applications:events" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/events"), None)),
            None => Err(bad("Invalid application id")),
        },
        "applications:journey" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/journey"), None)),
            None => Err(bad("Invalid application id")),
        },
        "applications:prep" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/prep"), None)),
            None => Err(bad("Invalid application id")),
        },
        "applications:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(p)) => Ok((
                Method::PUT,
                format!("/v1/applications/{id}"),
                Some(p.clone()),
            )),
            _ => Err(bad("Invalid application")),
        },
        "applications:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/applications/{id}"), None)),
            None => Err(bad("Invalid application id")),
        },
        "applications:bulkStatus" => match (as_id_list(a0), a1.and_then(|v| v.as_str())) {
            (Some(ids), Some(status)) => Ok((
                Method::POST,
                "/v1/applications/bulk-status".into(),
                Some(json!({ "ids": ids, "status": status })),
            )),
            _ => Err(bad("Choose 1 to 1000 applications and a status.")),
        },
        "applications:archive" => match as_id(a0) {
            Some(id) => Ok((
                Method::POST,
                format!("/v1/applications/{id}/archive"),
                None,
            )),
            None => Err(bad("Invalid application id")),
        },
        "applications:unarchive" => match as_id(a0) {
            Some(id) => Ok((
                Method::POST,
                format!("/v1/applications/{id}/unarchive"),
                None,
            )),
            None => Err(bad("Invalid application id")),
        },
        "applications:bulkArchive" => match (as_id_list(a0), a1.and_then(|v| v.as_bool())) {
            (Some(ids), Some(archived)) => Ok((
                Method::POST,
                "/v1/applications/bulk-archive".into(),
                Some(json!({ "ids": ids, "archived": archived })),
            )),
            _ => Err(bad("Choose 1 to 1000 applications.")),
        },

        "connectors:import" => {
            let valid = a0.and_then(|v| v.as_array()).filter(|arr| {
                !arr.is_empty()
                    && arr.iter().all(|p| {
                        p.is_object()
                            && p.get("board").and_then(|x| x.as_str()).is_some()
                            && p.get("external_id").and_then(|x| x.as_str()).is_some()
                    })
            });
            match valid {
                Some(postings) => Ok((
                    Method::POST,
                    "/v1/connectors/greenhouse/import".into(),
                    Some(json!({ "postings": postings })),
                )),
                None => Err(bad("Invalid posting")),
            }
        }

        "connectors:watchBoard" => match as_object(a0) {
            Some(body) => Ok((
                Method::POST,
                "/v1/connectors/watchlist".into(),
                Some(body.clone()),
            )),
            None => Err(bad("Invalid employer board.")),
        },
        "connectors:discover" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/connectors/discover".into(), Some(body.clone()))),
            None => Err(bad("Enter a company name or a careers page address.")),
        },
        "connectors:location-radius" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/connectors/location-radius".into(), Some(body.clone()))),
            None => Err(bad("Invalid location radius request")),
        },
        "connectors:categories" => Ok((
            Method::GET,
            "/v1/connectors/greenhouse/categories".into(),
            None,
        )),
        "connectors:list" => Ok((Method::GET, "/v1/connectors".into(), None)),
        //The job sources (more boards and feeds), which of them need a key, and a check that one works.
        "sources:status" => Ok((Method::GET, "/v1/connectors/sources".into(), None)),
        "sources:test" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(source) => Ok((
                Method::POST,
                "/v1/connectors/sources/test".into(),
                Some(json!({ "source": source })),
            )),
            None => Err(bad("Choose a source to test.")),
        },
        // Item 97: the weekly review. The week is an ISO label such as 2026-W51; the backend validates it.
        "digest:list" => Ok((Method::GET, "/v1/digest".into(), None)),
        "digest:get" => match a0.and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
            Some(week) => {
                let mut qs = format!("?week={}", seg(week));
                if a1.and_then(|v| v.as_object()).and_then(|o| o.get("files")).and_then(|v| v.as_bool()) == Some(true) {
                    qs.push_str("&include=files");
                }
                if let Some(lang) = a1.and_then(|v| v.as_object()).and_then(|o| o.get("lang")).and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
                    qs.push_str(&format!("&lang={}", seg(lang)));
                }
                Ok((Method::GET, format!("/v1/digest{qs}"), None))
            }
            None => Err(bad("Choose a week.")),
        },
        "digest:generate" => Ok((
            Method::POST,
            "/v1/digest/generate".into(),
            Some(as_object(a0).cloned().unwrap_or_else(|| json!({}))),
        )),
        "storage:report" => Ok((Method::GET, "/v1/storage".into(), None)),
        // Item 69: "What left my machine", the log of requests that left this computer.
        "outbound:list" => Ok((Method::GET, "/v1/outbound-log".into(), None)),
        "outbound:clear" => Ok((Method::DELETE, "/v1/outbound-log".into(), None)),
        "export:full" => Ok((Method::GET, "/v1/export/full".into(), None)),
        // Item 70: the database integrity check. A repair names one problem and must say confirm.
        "integrity:status" => Ok((Method::GET, "/v1/integrity".into(), None)),
        "integrity:check" => {
            let full = a0.and_then(|v| v.get("full")).and_then(|v| v.as_bool()).unwrap_or(true);
            Ok((Method::POST, "/v1/integrity/check".into(), Some(json!({ "full": full }))))
        }
        "integrity:repair" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/integrity/repair".into(), Some(body.clone()))),
            None => Err(bad("Choose a problem to repair.")),
        },
        "import:full" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/import/full".into(), Some(b.clone()))),
            None => Err(bad("Invalid import document")),
        },

        "bullets:list" => {
            let qs = build_query(a0, &["skill", "q"]);
            Ok((Method::GET, format!("/v1/bullets{qs}"), None))
        }
        "bullets:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/bullets".into(), Some(b.clone()))),
            None => Err(bad("Write the bullet")),
        },
        "bullets:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::PUT, format!("/v1/bullets/{id}"), Some(b.clone()))),
            _ => Err(bad("Invalid bullet")),
        },
        "bullets:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/bullets/{id}"), None)),
            None => Err(bad("Invalid bullet id")),
        },
        "bullets:suggest" => match as_id(a0) {
            Some(id) => Ok((Method::POST, "/v1/bullets/suggest".into(), Some(json!({ "job_id": id })))),
            None => Err(bad("Invalid job id")),
        },
        "bullets:skills" => {
            let text = a0.and_then(|v| v.as_str()).unwrap_or("");
            Ok((Method::POST, "/v1/bullets/skills".into(), Some(json!({ "text": text }))))
        }
        "bullets:insert" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::POST, format!("/v1/bullets/{id}/insert"), Some(b.clone()))),
            _ => Err(bad("Invalid bullet")),
        },
        "linkedin:preview" | "linkedin:apply" => {
            let has_files = a0.and_then(|v| v.get("files")).and_then(|f| f.as_array()).is_some_and(|f| !f.is_empty());
            match as_object(a0).filter(|_| has_files) {
                Some(b) => {
                    let path = if channel == "linkedin:preview" { "/v1/import/linkedin/preview" } else { "/v1/import/linkedin/apply" };
                    Ok((Method::POST, path.into(), Some(b.clone())))
                }
                None => Err(bad("Choose your LinkedIn export (.zip) or its CSV files first.")),
            }
        }
        "backup:drill" => Ok((
            Method::POST,
            "/v1/backup/drill".into(),
            Some(as_object(a0).cloned().unwrap_or_else(|| serde_json::json!({}))),
        )),

        "searchProfiles:list" => Ok((Method::GET, "/v1/search-profiles".into(), None)),
        "searchProfiles:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/search-profiles".into(), Some(body.clone()))),
            None => Err(bad("Choose filters for this search profile.")),
        },
        "searchProfiles:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((
                Method::PUT,
                format!("/v1/search-profiles/{id}"),
                Some(body.clone()),
            )),
            _ => Err(bad("Invalid search profile.")),
        },
        "searchProfiles:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/search-profiles/{id}"), None)),
            None => Err(bad("Invalid search profile.")),
        },
        "savedSearches:shortlist" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/saved-searches/{id}/shortlist"), None)),
            None => Err(bad("Invalid saved search.")),
        },
        "savedSearches:shortlistRule"
        | "savedSearches:shortlistPreview"
        | "savedSearches:shortlistDismiss" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => {
                let (method, action) = match channel {
                    "savedSearches:shortlistRule" => (Method::PUT, "rule"),
                    "savedSearches:shortlistPreview" => (Method::POST, "preview"),
                    _ => (Method::PUT, "dismiss"),
                };
                Ok((
                    method,
                    format!("/v1/saved-searches/{id}/shortlist/{action}"),
                    Some(body.clone()),
                ))
            }
            _ => Err(bad("Invalid shortlist request.")),
        },
        "savedSearches:schedules" => Ok((Method::GET, "/v1/saved-search-schedules".into(), None)),
        "savedSearches:schedule" => match as_id(a0) {
            Some(id) => Ok((
                Method::GET,
                format!("/v1/saved-searches/{id}/schedule"),
                None,
            )),
            None => Err(bad("Invalid saved search.")),
        },
        "savedSearches:runSchedule" => match as_id(a0) {
            Some(id) => Ok((
                Method::POST,
                format!("/v1/saved-searches/{id}/schedule/run"),
                None,
            )),
            None => Err(bad("Invalid saved search.")),
        },
        "savedSearches:history" => match as_id(a0) {
            Some(id) => Ok((
                Method::GET,
                format!("/v1/saved-searches/{id}/schedule/history"),
                None,
            )),
            None => Err(bad("Invalid saved search.")),
        },
        "savedSearches:setSchedule" => match (as_id(a0), a1.and_then(Value::as_i64)) {
            (Some(id), Some(hours)) => Ok((
                Method::PUT,
                format!("/v1/saved-searches/{id}/schedule"),
                Some(json!({ "interval_hours": hours })),
            )),
            _ => Err(bad("Invalid saved search schedule.")),
        },
        "savedSearches:list" => Ok((Method::GET, "/v1/saved-searches".into(), None)),
        "savedSearches:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/saved-searches".into(), Some(b.clone()))),
            None => Err(bad("Invalid saved search")),
        },
        // Item 17: the auto-save rule for one saved search.
        "savedSearches:rules" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((
                Method::PUT,
                format!("/v1/saved-searches/{id}/rules"),
                Some(body.clone()),
            )),
            _ => Err(bad("Invalid auto-save rule")),
        },
        "savedSearches:markSeen" => match (as_id(a0), a1.and_then(|v| v.as_array())) {
            (Some(id), Some(keys)) => Ok((
                Method::POST,
                format!("/v1/saved-searches/{id}/mark-seen"),
                Some(json!({ "seen_keys": keys })),
            )),
            _ => Err(bad("Invalid saved search")),
        },
        "savedSearches:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/saved-searches/{id}"), None)),
            None => Err(bad("Invalid saved search id")),
        },

        "drafts:list" => match as_id(a0) {
            Some(job_id) => Ok((Method::GET, format!("/v1/jobs/{job_id}/drafts"), None)),
            None => Err(bad("Invalid job id")),
        },
        "drafts:create" => match (as_id(a0), as_object(a1)) {
            (Some(job_id), Some(body)) => Ok((
                Method::POST,
                format!("/v1/jobs/{job_id}/drafts"),
                Some(body.clone()),
            )),
            _ => Err(bad("Invalid draft")),
        },
        "drafts:update" => match (as_id(a0), as_id(a1), as_object(a2)) {
            (Some(job_id), Some(did), Some(body)) => Ok((
                Method::PUT,
                format!("/v1/jobs/{job_id}/drafts/{did}"),
                Some(body.clone()),
            )),
            _ => Err(bad("Invalid draft")),
        },
        "answers:list" => Ok((Method::GET, "/v1/answers".into(), None)),
        "answers:match" => {
            let q = a0.and_then(|v| v.as_str()).unwrap_or("").trim();
            Ok((Method::GET, format!("/v1/answers/match?q={}", seg(q)), None))
        }
        "answers:get" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/answers/{id}"), None)),
            None => Err(bad("Invalid answer id")),
        },
        "answers:create" => match as_object(a0) {
            Some(b) => Ok((Method::POST, "/v1/answers".into(), Some(b.clone()))),
            None => Err(bad("Write the question and the answer")),
        },
        "answers:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(b)) => Ok((Method::PUT, format!("/v1/answers/{id}"), Some(b.clone()))),
            _ => Err(bad("Invalid answer")),
        },
        "answers:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/answers/{id}"), None)),
            None => Err(bad("Invalid answer id")),
        },
        "drafts:delete" => match (as_id(a0), as_id(a1)) {
            (Some(job_id), Some(did)) => Ok((
                Method::DELETE,
                format!("/v1/jobs/{job_id}/drafts/{did}"),
                None,
            )),
            _ => Err(bad("Invalid draft id")),
        },

        "companies:overview" => match a0.and_then(|v| v.as_str()).map(str::trim) {
            Some(name) if !name.is_empty() && name.chars().count() <= 200 => {
                Ok((Method::GET, format!("/v1/companies/{}/overview", seg(name)), None))
            }
            _ => Err(bad("Name the company to look up.")),
        },

        "reflections:list" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/reflections"), None)),
            None => Err(bad("Invalid application id")),
        },
        "reflections:create" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/applications/{id}/reflections"), Some(body.clone()))),
            _ => Err(bad("Invalid reflection")),
        },
        "reflections:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/reflections/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid reflection")),
        },
        "reflections:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/reflections/{id}"), None)),
            None => Err(bad("Invalid reflection id")),
        },
        "journal:list" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/journal"), None)),
            None => Err(bad("Invalid application id")),
        },
        "journal:create" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/applications/{id}/journal"), Some(body.clone()))),
            _ => Err(bad("Invalid journal entry")),
        },
        "journal:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/journal/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid journal entry")),
        },
        "journal:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/journal/{id}"), None)),
            None => Err(bad("Invalid journal id")),
        },
        "pipelineTemplates:list" => Ok((Method::GET, "/v1/pipeline-templates".into(), None)),
        "pipelineTemplates:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/pipeline-templates".into(), Some(body.clone()))),
            None => Err(bad("Invalid template")),
        },
        "pipelineTemplates:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/pipeline-templates/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid template")),
        },
        "pipelineTemplates:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/pipeline-templates/{id}"), None)),
            None => Err(bad("Invalid template id")),
        },
        "pipelineTemplates:apply" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/pipeline-templates/{id}/apply"), Some(body.clone()))),
            _ => Err(bad("Invalid apply")),
        },
        "watchlist:quiet" => {
            let qs = build_query(a0, &["days", "now"]);
            Ok((Method::GET, format!("/v1/watchlist/quiet{qs}"), None))
        }
        "references:list" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/references"), None)),
            None => Err(bad("Invalid application id")),
        },
        "references:create" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/applications/{id}/references"), Some(body.clone()))),
            _ => Err(bad("Invalid reference")),
        },
        "references:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/references/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid reference")),
        },
        "references:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/references/{id}"), None)),
            None => Err(bad("Invalid reference id")),
        },
        "offers:list" => Ok((Method::GET, "/v1/offers".into(), None)),
        "offers:setDeadline" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/offers/{id}/deadline"), Some(body.clone()))),
            _ => Err(bad("Invalid deadline")),
        },
        "offers:negotiationSheet" => match as_id(a0) {
            Some(id) => Ok((Method::POST, format!("/v1/offers/{id}/negotiation-sheet"), Some(as_object(a1).cloned().unwrap_or_else(|| json!({}).into())))),
            None => Err(bad("Invalid offer id")),
        },
        "draftBlocks:list" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/drafts/{id}/blocks"), None)),
            None => Err(bad("Invalid draft id")),
        },
        "draftBlocks:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/drafts/blocks".into(), Some(body.clone()))),
            _ => Err(bad("Invalid block")),
        },
        "draftBlocks:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/draft-blocks/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid block")),
        },
        "draftBlocks:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/draft-blocks/{id}"), None)),
            None => Err(bad("Invalid block id")),
        },
        "draftBlocks:assemble" => match as_id(a0) {
            Some(id) => Ok((Method::POST, "/v1/drafts/blocks/assemble".into(), Some(json!({ "draft_id": id })))),
            None => Err(bad("Invalid draft id")),
        },
        "sheets:import" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/applications/import/sheets".into(), Some(body.clone()))),
            _ => Err(bad("Invalid import")),
        },
        "interviews:create" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/applications/{id}/interviews"), Some(body.clone()))),
            _ => Err(bad("Invalid interview")),
        },
        "interviews:list" => match as_id(a0) {
            Some(id) => Ok((Method::GET, format!("/v1/applications/{id}/interviews"), None)),
            None => Err(bad("Invalid application id")),
        },
        "interviews:next" => Ok((Method::GET, "/v1/interviews/next".into(), None)),
        "optimizer:suggest" => Ok((Method::GET, "/v1/search/optimizer".into(), None)),
        "demo:seed" => Ok((Method::POST, "/v1/demo/seed".into(), Some(json!({})))),
        "demo:clear" => Ok((Method::POST, "/v1/demo/clear".into(), Some(json!({})))),
        "batchQueue:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/batch-queue".into(), Some(body.clone()))),
            _ => Err(bad("Invalid batch")),
        },
        "batchQueue:list" => Ok((Method::GET, "/v1/batch-queue".into(), None)),
        "batchQueue:decide" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/batch-queue/{id}/decide"), Some(body.clone()))),
            _ => Err(bad("Invalid decision")),
        },
        "backup:sync" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/backup/sync".into(), Some(body.clone()))),
            _ => Err(bad("Invalid backup")),
        },
        "conceptTracks:list" => Ok((Method::GET, "/v1/tracks".into(), None)),
        "conceptTracks:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/tracks".into(), Some(body.clone()))),
            _ => Err(bad("Invalid track")),
        },
        "conceptTracks:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/tracks/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid track")),
        },
        "conceptTracks:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/tracks/{id}"), None)),
            None => Err(bad("Invalid track id")),
        },
        "resumeLayouts:list" => Ok((Method::GET, "/v1/resume/layouts".into(), None)),
        "resumeLayouts:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/resume/layouts".into(), Some(body.clone()))),
            _ => Err(bad("Invalid layout")),
        },
        "resumeLayouts:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/resume/layouts/{id}"), None)),
            None => Err(bad("Invalid layout")),
        },
        "drafts:decide" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::POST, format!("/v1/drafts/{id}/decision"), Some(body.clone()))),
            _ => Err(bad("Invalid decision")),
        }
        "events:list" => {
            let qs = build_query(a0, &["from", "to"]);
            Ok((Method::GET, format!("/v1/events{qs}"), None))
        }
        "events:create" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/events".into(), Some(body.clone()))),
            None => Err(bad("Invalid plan")),
        },
        "events:update" => match (as_id(a0), as_object(a1)) {
            (Some(id), Some(body)) => Ok((Method::PUT, format!("/v1/events/{id}"), Some(body.clone()))),
            _ => Err(bad("Invalid plan")),
        },
        "events:previewIcs" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/calendar/import/preview".into(), Some(body.clone()))),
            None => Err(bad("Expected the calendar file text.")),
        },
        "events:applyIcs" => match as_object(a0) {
            Some(body) => Ok((Method::POST, "/v1/calendar/import/apply".into(), Some(body.clone()))),
            None => Err(bad("Expected the calendar import decisions.")),
        },
        "events:delete" => match as_id(a0) {
            Some(id) => Ok((Method::DELETE, format!("/v1/events/{id}"), None)),
            None => Err(bad("Invalid plan id")),
        },

        _ => return None,
    };

    Some(res)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_content_disposition_names_safely() {
        assert_eq!(
            suggested_name(Some("attachment; filename=\"Jane_Doe.pdf\""), "Resume.pdf"),
            "Jane_Doe.pdf"
        );
        assert_eq!(
            suggested_name(
                Some("attachment; filename*=UTF-8''Ren%C3%A9e%20CV.pdf"),
                "Resume.pdf"
            ),
            "Renée CV.pdf"
        );
        assert_eq!(
            suggested_name(
                Some("attachment; filename=\"../../folder/notes.pdf\""),
                "Resume.pdf"
            ),
            "notes.pdf"
        );
        assert_eq!(
            suggested_name(Some("attachment; filename=\"..\""), "Resume.pdf"),
            "Resume.pdf"
        );
    }

    #[test]
    fn validates_resume_import_files() {
        assert!(check_import("resume.pdf", 1024).is_none());
        assert!(check_import("resume.MD", 100).is_none());
        assert!(check_import("resume.docx", 100).is_none());
        assert!(check_import("resume.odt", 100).is_none());
        assert!(check_import("resume.png", 100).is_some());
        assert!(check_import("resume.pdf", 0).is_some());
        assert!(check_import("resume.pdf", MAX_IMPORT_BYTES + 1).is_some());
    }

    // Career tracks (`tracks:`) and search tracks (`conceptTracks:`) are different APIs.
    #[test]
    fn keeps_the_two_kinds_of_track_apart() {
        let name = [json!({ "name": "A" })];
        for (channel, args, want) in [
            ("tracks:list", &[][..], "/v1/career-tracks"),
            ("tracks:create", &name[..], "/v1/career-tracks"),
            ("tracks:delete", &[json!(3)][..], "/v1/career-tracks/3"),
            ("conceptTracks:list", &[][..], "/v1/tracks"),
            ("conceptTracks:create", &name[..], "/v1/tracks"),
            ("conceptTracks:delete", &[json!(3)][..], "/v1/tracks/3"),
        ] {
            let Some(Ok((_, path, _))) = route_for_channel(channel, args) else {
                panic!("{channel} has no route");
            };
            assert_eq!(path, want, "{channel}");
        }
    }

    #[test]
    fn routes_integrity_channels() {
        assert!(matches!(
            route_for_channel("integrity:status", &[]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/integrity"
        ));
        assert!(matches!(
            route_for_channel("integrity:check", &[]),
            Some(Ok((Method::POST, path, Some(body)))) if path == "/v1/integrity/check" && body["full"] == true
        ));
        assert!(matches!(
            route_for_channel("integrity:repair", &[json!({ "problem_id": "orphan_drafts", "confirm": true })]),
            Some(Ok((Method::POST, path, Some(_)))) if path == "/v1/integrity/repair"
        ));
        assert!(matches!(route_for_channel("integrity:repair", &[]), Some(Err(_))));
    }

    #[test]
    fn validates_route_ids_and_builds_queries() {
        assert!(matches!(
            route_for_channel("jobs:get", &[json!(42)]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/jobs/42"
        ));
        assert!(matches!(
            route_for_channel("jobs:get", &[json!(-1)]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("jobs:get", &[json!("42/../other")]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("jobs:similar", &[json!(42)]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/jobs/42/similar"
        ));
        assert!(matches!(
            route_for_channel("jobs:similar", &[json!("42/../other")]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("jobs:similarApplications", &[json!(42)]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/jobs/42/similar-applications"
        ));
        assert!(matches!(
            route_for_channel("jobs:similarApplications", &[json!("42/../other")]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("jobs:semanticRelated", &[json!(42)]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/jobs/42/semantic-related"
        ));
        assert!(matches!(
            route_for_channel("jobs:semanticRelated", &[json!("42/../other")]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("jobs:list", &[json!(""), json!({"limit": "50", "offset": "50"})]),
            Some(Ok((Method::GET, path, None))) if path == "/v1/jobs?limit=50&offset=50"
        ));
        assert_eq!(
            build_query(
                Some(&json!({ "status": "Applied", "q": "data analyst", "extra": "ignored" })),
                &["status", "q", "archived"]
            ),
            "?status=Applied&q=data%20analyst"
        );
    }

    #[test]
    fn linkedin_import_routes_need_files() {
        assert!(matches!(route_for_channel("linkedin:preview", &[json!({})]), Some(Err(_))));
        assert!(matches!(route_for_channel("linkedin:apply", &[json!({ "files": [] })]), Some(Err(_))));
        assert!(matches!(
            route_for_channel("linkedin:preview", &[json!({ "files": [{ "name": "a.zip", "data_base64": "UEs=" }] })]),
            Some(Ok((Method::POST, path, Some(_)))) if path == "/v1/import/linkedin/preview"
        ));
        assert!(matches!(
            route_for_channel("linkedin:apply", &[json!({ "files": [{ "name": "a.zip", "data_base64": "UEs=" }], "sections": ["skills"] })]),
            Some(Ok((Method::POST, path, Some(_)))) if path == "/v1/import/linkedin/apply"
        ));
    }

    #[test]
    fn validates_resume_and_tailored_routes() {
        assert!(matches!(
            route_for_channel("resume:importText", &[json!("   ")]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("resume:importText", &[json!("Jane Doe\nEngineer")]),
            Some(Ok((Method::POST, path, Some(_)))) if path == "/v1/resume/import"
        ));
        assert!(matches!(
            route_for_channel("resume:importApply", &[json!({ "replace": true })]),
            Some(Err(_))
        ));
        assert!(matches!(
            route_for_channel("tailored:createBlank", &[json!(5), json!(2)]),
            Some(Ok((Method::POST, path, Some(body))))
                if path == "/v1/tailored-resumes"
                    && body.get("job_id").and_then(|v| v.as_i64()) == Some(5)
                    && body.get("base_resume_id").and_then(|v| v.as_i64()) == Some(2)
        ));
        assert!(matches!(
            route_for_channel("tailored:update", &[json!(3), json!("")]),
            Some(Err(_))
        ));
    }
}
