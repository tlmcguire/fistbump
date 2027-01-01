pub mod backend;
pub mod calendar;
pub mod commands;
pub mod desktop;
pub mod liquid_glass;
pub mod menus;
pub mod outbound;
pub mod relay;
mod reset;
pub mod routes;
pub mod secret_store;
pub mod secrets;
pub mod updates;

use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;

use tauri::webview::NewWindowResponse;
use tauri::window::Color;
#[cfg(target_os = "windows")]
use tauri::window::{Effect, EffectsBuilder};
#[cfg(target_os = "macos")]
use tauri::{LogicalPosition, TitleBarStyle};
use tauri::{AppHandle, Emitter, Manager, RunEvent, Theme, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_opener::OpenerExt;
use tokio::sync::Mutex;
use tokio_util::sync::CancellationToken;

use crate::backend::{
    resolve_bin_dir, resolve_data_dir, BackendEvent, BackendManager, STDERR_TAIL_LINES,
};
use crate::menus::{build_app_menu, handle_menu_event};
use crate::secrets::{restore_remote_key, restore_source_keys, SecretsStore};
use crate::updates::{SharedUpdateState, UpdateState};

#[derive(Default, Clone)]
pub struct StartupError {
    pub message: String,
    pub stderr: Vec<String>,
}

pub struct AppState {
    pub agent_share_submit: Mutex<()>,
    pub backend: Arc<BackendManager>,
    pub secrets: Arc<SecretsStore>,
    pub active_search: Mutex<Option<CancellationToken>>,
    pub active_suggest: Mutex<Option<CancellationToken>>,
    pub last_saved: Mutex<Option<PathBuf>>,
    pub startup_error: Arc<Mutex<StartupError>>,
    pub updates: SharedUpdateState,
    pub explicit_quit: AtomicBool,
    pub error_screen_shown: AtomicBool,
    pub reset_restarting: AtomicBool,
    pub reset_pending: AtomicBool,
}

fn configured_dev_url(app: &AppHandle) -> Option<tauri::Url> {
    if tauri::is_dev() {
        app.config().build.dev_url.clone()
    } else {
        None
    }
}

fn is_internal_url(url: &tauri::Url, dev_url: Option<&tauri::Url>) -> bool {
    if !url.username().is_empty() || url.password().is_some() {
        return false;
    }
    if matches!(
        (url.scheme(), url.host_str(), url.port()),
        ("tauri", Some("localhost"), None) | ("http" | "https", Some("tauri.localhost"), None)
    ) {
        return true;
    }
    // Tauri's built-in development server sets devUrl at launch, including its chosen port.
    // Only allow its configured loopback origin in dev mode.
    dev_url.is_some_and(|dev| {
        matches!(dev.scheme(), "http" | "https")
            && dev.host_str().is_some_and(|host| {
                host == "localhost"
                    || host
                        .trim_matches(['[', ']'])
                        .parse::<std::net::IpAddr>()
                        .is_ok_and(|ip| ip.is_loopback())
            })
            && url.origin() == dev.origin()
    })
}

fn open_https_externally(app: &AppHandle, url: &tauri::Url) {
    if url.scheme() == "https" {
        let _ = app.opener().open_url(url.as_str(), None::<&str>);
    }
}

pub fn create_main_window(app: &AppHandle) -> tauri::Result<()> {
    if let Some(existing) = app.get_webview_window("main") {
        let _ = existing.unminimize();
        let _ = existing.show();
        let _ = existing.set_focus();
        return Ok(());
    }

    if let Some(error) = app.get_webview_window("error") {
        let _ = error.unminimize();
        let _ = error.show();
        let _ = error.set_focus();
        return Ok(());
    }
    let Some(state) = app.try_state::<AppState>() else {
        return Ok(());
    };

    let nav_app = app.clone();
    let popup_app = app.clone();
    let dev_url = configured_dev_url(app);
    let reset_pending = state.reset_pending.load(Ordering::SeqCst);
    let page = if reset_pending { "reset.html" } else { "index.html" };
    let mut builder = WebviewWindowBuilder::new(app, "main", WebviewUrl::App(page.into()))
        .title("Fistbump")
        .inner_size(1240.0, 820.0)
        .min_inner_size(760.0, 520.0)
        .visible(false)
        .theme(Some(Theme::Dark))
        .disable_drag_drop_handler()
        .zoom_hotkeys_enabled(false)
        .on_navigation(move |url| {
            if is_internal_url(url, dev_url.as_ref()) {
                true
            } else {
                open_https_externally(&nav_app, url);
                false
            }
        })
        .on_new_window(move |url, _features| {
            open_https_externally(&popup_app, &url);
            NewWindowResponse::Deny
        });

    #[cfg(target_os = "macos")]
    {
        // The window is transparent so the native chrome glass view (liquid_glass.rs) can sit
        // behind the webview at the navigation bar; the page itself paints every other surface.
        // There is no whole-window vibrancy material, so nothing else shows through the page.
        builder = builder
            .transparent(true)
            .title_bar_style(TitleBarStyle::Overlay)
            .hidden_title(true)
            .traffic_light_position(LogicalPosition::new(16.0, 30.0));
    }

    #[cfg(target_os = "windows")]
    {
        builder = builder
            .decorations(false)
            .background_color(Color(11, 36, 87, 255))
            .effects(EffectsBuilder::new().effect(Effect::Mica).build());
    }

    #[cfg(target_os = "linux")]
    {
        // Frameless like Windows, so the custom titlebar and menu strip are the only chrome. A window manager
        // that mishandles frameless windows can be given its own frame back with FISTBUMP_LINUX_DECORATIONS=1.
        builder = builder.background_color(Color(11, 36, 87, 255));
        if std::env::var_os("FISTBUMP_LINUX_DECORATIONS").is_none() {
            builder = builder.decorations(false);
        }
    }

    let window = builder.build()?;
    #[cfg(desktop)]
    {
        let close_window = window.clone();
        let close_app = app.clone();
        window.on_window_event(move |event| {
            let WindowEvent::CloseRequested { api, .. } = event else { return };
            let quitting = close_app.try_state::<AppState>().is_some_and(|state| {
                state.explicit_quit.load(Ordering::SeqCst) || state.reset_restarting.load(Ordering::SeqCst)
            });
            let keep_running = close_app
                .try_state::<desktop::DesktopState>()
                .is_some_and(|state| state.keeps_searches_running());
            if !quitting && keep_running && close_window.hide().is_ok() {
                api.prevent_close();
            }
        });
    }
    let _ = window.show();
    Ok(())
}

pub fn show_error_screen(app: &AppHandle, quit_on_close: bool) {
    if let Some(state) = app.try_state::<AppState>() {
        if state.error_screen_shown.swap(true, Ordering::SeqCst) {
            if let Some(existing) = app.get_webview_window("error") {
                let _ = existing.show();
                let _ = existing.set_focus();
            }
            return;
        }
    }

    let dev_url = configured_dev_url(app);
    let builder = WebviewWindowBuilder::new(app, "error", WebviewUrl::App("error.html".into()))
        .title("Fistbump could not start")
        .inner_size(720.0, 600.0)
        .theme(Some(Theme::Dark))
        .background_color(Color(11, 36, 87, 255))
        .on_navigation(move |url| is_internal_url(url, dev_url.as_ref()))
        .on_new_window(|_, _| NewWindowResponse::Deny)
        .visible(true);

    if let Ok(win) = builder.build() {
        if quit_on_close {
            let app_handle = app.clone();
            win.on_window_event(move |event| {
                if let WindowEvent::Destroyed = event {
                    if let Some(state) = app_handle.try_state::<AppState>() {
                        if state.reset_restarting.load(Ordering::SeqCst) {
                            return;
                        }
                        state.explicit_quit.store(true, Ordering::SeqCst);
                    }
                    app_handle.exit(0);
                }
            });
        }
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let mut builder = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_clipboard_manager::init())
        .plugin(tauri_plugin_process::init())
        .manage(menus::MenuState::default())
        .invoke_handler(tauri::generate_handler![
            commands::ipc_call,
            liquid_glass::glass_status,
            liquid_glass::set_chrome_glass
        ])
        .on_menu_event(|app, event| {
            handle_menu_event(app, event.id().as_ref());
        });

    #[cfg(desktop)]
    {
        builder = builder
            .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
                if let Some(win) = app.get_webview_window("main") {
                    let _ = win.unminimize();
                    let _ = win.show();
                    let _ = win.set_focus();
                } else {
                    let _ = create_main_window(app);
                }
            }))
            .plugin(tauri_plugin_updater::Builder::new().build())
            .plugin(desktop::shortcut_plugin())
            .plugin(tauri_plugin_notification::init())
            .plugin(tauri_plugin_deep_link::init())
            // Item 18: opt-in start at login. macOS uses a Launch Agent plist; the
            // single-instance plugin above keeps a login launch from opening a second
            // window when Fistbump is already running.
            .plugin(tauri_plugin_autostart::init(tauri_plugin_autostart::MacosLauncher::LaunchAgent, None))
            .manage(desktop::DesktopState::default());
    }

    let app = builder
        .setup(|app| {
            let started = std::time::Instant::now();
            let base_data = app
                .path()
                .data_dir()
                .map_err(|e| format!("Could not resolve OS data directory: {e}"))?;
            let data_dir = resolve_data_dir(base_data);
            secret_store::configure(&data_dir);
            let resource_dir = app.path().resource_dir().ok();
            let bin_dir = resolve_bin_dir(resource_dir);

            let secrets = Arc::new(SecretsStore::new());
            let reset_result = reset::apply(app.handle(), &data_dir, &secrets);
            let reset_pending = matches!(&reset_result, Ok(true));
            // Load window geometry only after a pending reset has removed the saved state.
            #[cfg(desktop)]
            app.handle()
                .plugin(tauri_plugin_window_state::Builder::default().build())?;
            let backend = BackendManager::new(bin_dir, data_dir, secrets.data_key());
            let startup_error = Arc::new(Mutex::new(StartupError::default()));

            if let Ok(menu) = build_app_menu(app.handle()) {
                let _ = app.set_menu(menu);
            }
            #[cfg(desktop)]
            desktop::setup_deep_links(app);

            let handle_for_cb = app.handle().clone();
            let backend_for_cb = Arc::clone(&backend);
            let secrets_for_cb = Arc::clone(&secrets);
            let error_for_cb = Arc::clone(&startup_error);

            let backend_for_setup = Arc::clone(&backend);
            let secrets_for_setup = Arc::clone(&secrets);
            let error_for_setup = Arc::clone(&startup_error);

            app.manage(AppState {
                agent_share_submit: Mutex::new(()),
                backend: Arc::clone(&backend),
                secrets: Arc::clone(&secrets),
                active_search: Mutex::new(None),
                active_suggest: Mutex::new(None),
                last_saved: Mutex::new(None),
                startup_error: Arc::clone(&startup_error),
                updates: Mutex::new(UpdateState::default()),
                explicit_quit: AtomicBool::new(false),
                error_screen_shown: AtomicBool::new(false),
                reset_restarting: AtomicBool::new(false),
                reset_pending: AtomicBool::new(reset_pending),
            });

            // A reset that could not finish replaces the window with the error screen; the main
            // window is never opened in that case.
            if let Err(err) = &reset_result {
                tauri::async_runtime::block_on(async {
                    error_for_setup.lock().await.message =
                        format!("Fistbump could not finish resetting. {err}");
                });
                show_error_screen(app.handle(), true);
                return Ok(());
            }

            // The window appears before the backend starts: the UI paints while the backend
            // warms up in the background, and Home fills in when backend:ready arrives.
            create_main_window(app.handle())?;
            eprintln!("fistbump: window shown in {} ms", started.elapsed().as_millis());

            let handle_for_start = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                backend_for_setup
                    .set_event_callback(Arc::new(move |event| match event {
                        BackendEvent::Restarted => {
                            let h = handle_for_cb.clone();
                            let b = Arc::clone(&backend_for_cb);
                            let s = Arc::clone(&secrets_for_cb);
                            tauri::async_runtime::spawn(async move {
                                let _ = restore_remote_key(&b, &s).await;
                                let _ = restore_source_keys(&b, &s).await;
                                let _ = h.emit("backend:restarted", ());
                            });
                        }
                        BackendEvent::Failed { reason } => {
                            eprintln!("Fistbump backend failed: {reason}");
                            let h = handle_for_cb.clone();
                            let b = Arc::clone(&backend_for_cb);
                            let err_state = Arc::clone(&error_for_cb);
                            tauri::async_runtime::spawn(async move {
                                let msg = if reason == "too many crashes" {
                                    "The backend crashed too many times in a minute and was not restarted."
                                        .to_string()
                                } else {
                                    "The backend stopped and could not be restarted.".to_string()
                                };
                                let stderr = b.stderr_lines(STDERR_TAIL_LINES).await;
                                *err_state.lock().await = StartupError {
                                    message: msg,
                                    stderr,
                                };
                                show_error_screen(&h, false);
                            });
                        }
                        BackendEvent::Ready => {}
                        BackendEvent::Pushed { name, data } => {
                            // The event bus (item 14): one frame becomes one
                            // `backend:event` IPC event; the renderer's shared
                            // listener re-dispatches it as `fistbump:events`.
                            let h = handle_for_cb.clone();
                            tauri::async_runtime::spawn(async move {
                                let _ = h.emit("backend:event", serde_json::json!({
                                    "name": name,
                                    "data": data,
                                }));
                            });
                        }
                    }))
                    .await;

                match backend_for_setup.start().await {
                    Ok(()) => {
                        let _ = restore_remote_key(&backend_for_setup, &secrets_for_setup).await;
                        let _ = restore_source_keys(&backend_for_setup, &secrets_for_setup).await;
                        eprintln!("fistbump: backend ready in {} ms", started.elapsed().as_millis());
                        // Views refresh when this arrives, so the first paint never waits on
                        // the backend's health check.
                        let _ = handle_for_start.emit("backend:ready", ());
                    }
                    Err(err) => {
                        let stderr = backend_for_setup.stderr_lines(STDERR_TAIL_LINES).await;
                        *error_for_setup.lock().await = StartupError {
                            message: format!("The backend could not start. {err}"),
                            stderr,
                        };
                        eprintln!("Fistbump backend failed to start: {err}");
                        // Keep the original failure behavior: only the error screen remains.
                        if let Some(main) = handle_for_start.get_webview_window("main") {
                            let _ = main.close();
                        }
                        show_error_screen(&handle_for_start, true);
                    }
                }
            });

            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building Fistbump Tauri application");

    app.run(|app_handle, event| match event {
        #[cfg(target_os = "macos")]
        RunEvent::ExitRequested { api, .. } => {
            let should_quit = app_handle
                .try_state::<AppState>()
                .map(|s| s.explicit_quit.load(Ordering::SeqCst))
                .unwrap_or(true);
            if !should_quit {
                api.prevent_exit();
            }
        }
        #[cfg(target_os = "macos")]
        RunEvent::Reopen {
            has_visible_windows,
            ..
        } => {
            if !has_visible_windows {
                let _ = create_main_window(app_handle);
            }
        }
        RunEvent::Exit => {
            if let Some(state) = app_handle.try_state::<AppState>() {
                tauri::async_runtime::block_on(state.backend.stop());
            }
        }
        _ => {}
    });
}

#[cfg(test)]
mod tests {
    use super::is_internal_url;

    #[test]
    fn internal_url_guard_allows_app_origins_and_blocks_external_https() {
        for allowed in [
            "tauri://localhost/index.html",
            "http://tauri.localhost/index.html",
            "https://tauri.localhost/index.html",
        ] {
            let url = tauri::Url::parse(allowed).expect("valid test url");
            assert!(is_internal_url(&url, None), "expected internal URL to be allowed: {allowed}");
        }

        for blocked in [
            "https://github.com/tlmcguire/fistbump",
            "https://boards.greenhouse.io/acme",
            "http://example.com/",
            "https://tauri.localhost:8443/",
            "http://localhost:1420/",
            "http://127.0.0.1:8080/index.html",
            "about:blank",
            "blob:tauri://localhost/preview-id",
            "data:image/png;base64,AAAA",
        ] {
            let url = tauri::Url::parse(blocked).expect("valid test url");
            assert!(!is_internal_url(&url, None), "expected external URL to be blocked: {blocked}");
        }
    }

    #[test]
    fn development_renderer_and_error_page_use_only_the_configured_loopback_origin() {
        for address in ["http://127.0.0.1:1437", "http://localhost:1437", "http://[::1]:1437"] {
            let dev = tauri::Url::parse(address).unwrap();
            for page in ["index.html", "error.html"] {
                let url = dev.join(page).unwrap();
                assert!(is_internal_url(&url, Some(&dev)));
                assert!(!is_internal_url(&url, None));
                let mut wrong_port = url;
                wrong_port.set_port(Some(1438)).unwrap();
                assert!(!is_internal_url(&wrong_port, Some(&dev)));
            }
        }
        let external = tauri::Url::parse("https://example.com/index.html").unwrap();
        assert!(!is_internal_url(&external, Some(&external)));
    }

}
