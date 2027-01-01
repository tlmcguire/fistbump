//! Native macOS Liquid Glass for the window's chrome (the navigation bar and, when present, the
//! titlebar strip).
//!
//! Uses public AppKit API only: `NSGlassEffectView` (macOS 26+, resolved by class name at runtime
//! so the crate builds and runs against older SDKs and systems) with an `NSVisualEffectView`
//! fallback on earlier macOS. Each view is inserted below the WKWebView at a rectangle the renderer
//! reports, so only the chrome shows the system material; page content keeps its own opaque
//! background. On non-macOS targets, and whenever the system asks to reduce transparency, nothing
//! is installed and the web layer keeps its solid surfaces.

use serde::{Deserialize, Serialize};

fn one() -> f64 {
    1.0
}

#[derive(Debug, Clone, Serialize)]
pub struct GlassStatus {
    /// "macos" | "windows" | "linux"
    pub platform: &'static str,
    /// The OS provides `NSGlassEffectView` (macOS 26+).
    pub supported: bool,
    /// Older macOS: an `NSVisualEffectView` is used instead of Liquid Glass.
    pub fallback: bool,
    /// Native chrome views are currently installed on the window.
    pub active: bool,
    /// Why the effect is not active: "ok" | "unsupported" | "reduce-transparency" | "disabled".
    pub reason: &'static str,
}

impl GlassStatus {
    fn off(platform: &'static str, supported: bool, fallback: bool, reason: &'static str) -> Self {
        Self { platform, supported, fallback, active: false, reason }
    }
}

/// One native glass rectangle, in CSS pixels from the window's top-left corner.
#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct GlassRegion {
    /// Stable name, e.g. "bar" or "titlebar"; views are found again by it.
    pub id: String,
    pub x: f64,
    pub y: f64,
    pub width: f64,
    pub height: f64,
    /// Corner radius in points; 0 for an edge-to-edge strip.
    #[serde(default)]
    pub corner_radius: Option<f64>,
    /// "#rrggbb" or "#rrggbbaa": public `NSGlassEffectView.tintColor`, used to tint the material
    /// toward the app's own canvas colour.
    #[serde(default)]
    pub tint: Option<String>,
    /// "regular" (default) or "clear": public `NSGlassEffectView.style`.
    #[serde(default)]
    pub style: Option<String>,
    /// How the view should track a resize: "top" (default), "bottom", or "fill".
    #[serde(default)]
    pub anchor: Option<String>,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ChromeGlassConfig {
    pub enabled: bool,
    /// The app is in its night (dark) or day (light) mode; also updates the native window.
    #[serde(default)]
    pub dark: Option<bool>,
    /// Root CSS zoom: CSS pixels are divided by this to get AppKit points.
    #[serde(default = "one")]
    pub zoom: f64,
    #[serde(default)]
    pub regions: Vec<GlassRegion>,
}

#[cfg(not(target_os = "macos"))]
fn native_platform() -> &'static str {
    if cfg!(target_os = "windows") {
        "windows"
    } else {
        "linux"
    }
}

#[tauri::command]
pub fn glass_status(window: tauri::WebviewWindow) -> GlassStatus {
    #[cfg(target_os = "macos")]
    {
        macos::status(&window)
    }
    #[cfg(not(target_os = "macos"))]
    {
        let _ = window;
        GlassStatus::off(native_platform(), false, false, "unsupported")
    }
}

#[tauri::command]
pub fn set_chrome_glass(
    window: tauri::WebviewWindow,
    config: ChromeGlassConfig,
) -> Result<GlassStatus, String> {
    #[cfg(target_os = "macos")]
    {
        macos::apply(&window, config)
    }
    #[cfg(not(target_os = "macos"))]
    {
        let _ = (window, config);
        Ok(GlassStatus::off(native_platform(), false, false, "unsupported"))
    }
}

#[cfg(target_os = "macos")]
mod macos {
    use super::*;
    use objc2::rc::Retained;
    use objc2::runtime::{AnyClass, NSObjectProtocol};
    use objc2::{msg_send, sel};
    use objc2_app_kit::{
        NSAutoresizingMaskOptions, NSColor, NSView, NSVisualEffectBlendingMode,
        NSVisualEffectMaterial, NSVisualEffectState, NSVisualEffectView, NSWindow, NSWorkspace,
        NSWindowOrderingMode,
    };
    use objc2_foundation::{MainThreadMarker, NSPoint, NSRect, NSSize, NSString};
    use tauri::{Theme, WebviewWindow};

    const VIEW_ID_PREFIX: &str = "fistbump.chrome.glass.";

    /// Last applied window theme (`Some(true)` = Dark, `Some(false)` = Light), so 60Hz window
    /// resizes do not repeatedly ask AppKit to re-apply the same appearance.
    static LAST_DARK: std::sync::Mutex<Option<bool>> = std::sync::Mutex::new(None);

    /// `NSGlassEffectView` exists from macOS 26. Resolving the class by name keeps the binary
    /// runnable on older systems and older SDKs.
    fn glass_class() -> Option<&'static AnyClass> {
        AnyClass::get(c"NSGlassEffectView")
    }

    /// The user asked the system to reduce transparency: fall back to the solid web surfaces.
    /// Must be called on the main thread (inside `on_main`).
    fn reduce_transparency() -> bool {
        NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceTransparency()
    }

    fn rects_close(a: NSRect, b: NSRect) -> bool {
        (a.origin.x - b.origin.x).abs() < 0.25
            && (a.origin.y - b.origin.y).abs() < 0.25
            && (a.size.width - b.size.width).abs() < 0.25
            && (a.size.height - b.size.height).abs() < 0.25
    }

    fn content_view(window: &WebviewWindow) -> Result<Retained<NSView>, String> {
        let ptr = window.ns_window().map_err(|e| e.to_string())?;
        let ns_window: &NSWindow = unsafe { &*ptr.cast::<NSWindow>() };
        ns_window
            .contentView()
            .ok_or_else(|| "window has no content view".to_string())
    }

    fn identifier_for(id: &str) -> String {
        format!("{VIEW_ID_PREFIX}{id}")
    }

    fn view_identifier(view: &NSView) -> Option<String> {
        let identifier: Option<Retained<NSString>> = unsafe { msg_send![view, identifier] };
        identifier.map(|id| id.to_string())
    }

    fn find_view(root: &NSView, identifier: &str) -> Option<Retained<NSView>> {
        for sub in root.subviews().iter() {
            if view_identifier(&sub).is_some_and(|id| id == identifier) {
                return Some(sub);
            }
        }
        None
    }

    /// Removes every chrome glass view whose id is not in `keep`.
    fn remove_stale(root: &NSView, keep: &[String]) {
        for sub in root.subviews().iter() {
            if let Some(id) = view_identifier(&sub) {
                if id.starts_with(VIEW_ID_PREFIX) && !keep.iter().any(|keep_id| keep_id == &id) {
                    sub.removeFromSuperview();
                }
            }
        }
    }

    /// Runs `f` on the main thread and waits for its result. Tauri commands run on the async
    /// runtime thread; AppKit views must be created and resized on the main thread.
    fn on_main<T: Send + 'static>(
        window: &WebviewWindow,
        f: impl FnOnce(&WebviewWindow) -> Result<T, String> + Send + 'static,
    ) -> Result<T, String> {
        let (tx, rx) = std::sync::mpsc::channel();
        let win = window.clone();
        window
            .run_on_main_thread(move || {
                let _ = tx.send(f(&win));
            })
            .map_err(|e| e.to_string())?;
        rx.recv_timeout(std::time::Duration::from_secs(2))
            .map_err(|_| "main thread did not answer".to_string())?
    }

    /// DOM rectangle (CSS px, top-left origin) → AppKit frame (points, bottom-left origin).
    /// Pure geometry so it can be unit-tested without a window.
    fn appkit_frame(
        x: f64,
        y: f64,
        width: f64,
        height: f64,
        zoom: f64,
        content_width: f64,
        content_height: f64,
    ) -> Option<NSRect> {
        let zoom = if zoom.is_finite() && zoom > 0.0 { zoom } else { 1.0 };
        let x = (x / zoom).clamp(0.0, content_width);
        let y = (y / zoom).clamp(0.0, content_height);
        let w = (width / zoom).clamp(0.0, content_width - x);
        let h = (height / zoom).clamp(0.0, content_height - y);
        if w < 1.0 || h < 1.0 {
            return None;
        }
        Some(NSRect::new(NSPoint::new(x, content_height - y - h), NSSize::new(w, h)))
    }

    /// "#rrggbb" or "#rrggbbaa" → sRGB components in 0…1.
    fn parse_hex(value: &str) -> Option<(f64, f64, f64, f64)> {
        let s = value.trim().trim_start_matches('#');
        if s.len() != 6 && s.len() != 8 {
            return None;
        }
        let byte = |at: usize| {
            u8::from_str_radix(s.get(at..at + 2)?, 16).ok().map(|v| f64::from(v) / 255.0)
        };
        Some((
            byte(0)?,
            byte(2)?,
            byte(4)?,
            if s.len() == 8 { byte(6)? } else { 1.0 },
        ))
    }

    fn style_value(style: Option<&str>) -> isize {
        match style {
            Some("clear") => 1, // NSGlassEffectViewStyleClear
            _ => 0,             // NSGlassEffectViewStyleRegular
        }
    }

    /// How the view should follow the window when it resizes, before the renderer sends a fresh
    /// rect: pinned to the top edge, pinned to the bottom edge, or filling the whole window.
    fn autoresizing(anchor: Option<&str>) -> NSAutoresizingMaskOptions {
        match anchor {
            Some("fill") => {
                NSAutoresizingMaskOptions::ViewWidthSizable | NSAutoresizingMaskOptions::ViewHeightSizable
            }
            Some("bottom") => {
                NSAutoresizingMaskOptions::ViewWidthSizable | NSAutoresizingMaskOptions::ViewMaxYMargin
            }
            _ => NSAutoresizingMaskOptions::ViewWidthSizable | NSAutoresizingMaskOptions::ViewMinYMargin,
        }
    }

    fn create_view(frame: NSRect, anchor: Option<&str>) -> Retained<NSView> {
        if let Some(cls) = glass_class() {
            // Public NSGlassEffectView (macOS 26+).
            let glass: Retained<NSView> = unsafe { msg_send![cls, new] };
            glass.setFrame(frame);
            glass.setAutoresizingMask(autoresizing(anchor));
            glass
        } else {
            // macOS 11–25 fallback: the classic behind-window vibrancy material. HeaderView adapts
            // to the window's light/dark appearance, unlike a dark HUD material.
            let mtm = MainThreadMarker::new().expect("main thread marker");
            let effect = NSVisualEffectView::new(mtm);
            effect.setFrame(frame);
            effect.setAutoresizingMask(autoresizing(anchor));
            effect.setMaterial(NSVisualEffectMaterial::HeaderView);
            effect.setBlendingMode(NSVisualEffectBlendingMode::BehindWindow);
            effect.setState(NSVisualEffectState::FollowsWindowActiveState);
            Retained::into_super(effect)
        }
    }

    fn configure_view(view: &NSView, frame: NSRect, region: &GlassRegion) {
        if !rects_close(view.frame(), frame) {
            view.setFrame(frame);
        }
        let mask = autoresizing(region.anchor.as_deref());
        if view.autoresizingMask() != mask {
            view.setAutoresizingMask(mask);
        }
        unsafe {
            // Each public NSGlassEffectView property is guarded so a system that lacks one simply
            // keeps the default material instead of failing.
            if view.respondsToSelector(sel!(setStyle:)) {
                let _: () = msg_send![view, setStyle: style_value(region.style.as_deref())];
            }
            if view.respondsToSelector(sel!(setCornerRadius:)) {
                let raw = region.corner_radius.unwrap_or(0.0);
                let radius = if glass_class().is_some() && raw.is_finite() && raw >= 0.0 {
                    raw
                } else {
                    0.0
                };
                let _: () = msg_send![view, setCornerRadius: radius];
            }
            if view.respondsToSelector(sel!(setTintColor:)) {
                if let Some((r, g, b, a)) = region.tint.as_deref().and_then(parse_hex) {
                    let color = NSColor::colorWithSRGBRed_green_blue_alpha(r, g, b, a);
                    let _: () = msg_send![view, setTintColor: &*color];
                } else if glass_class().is_some() {
                    let _: () = msg_send![view, setTintColor: Option::<&NSColor>::None];
                }
            }
        }
    }

    fn install(window: &WebviewWindow, config: &ChromeGlassConfig) -> Result<bool, String> {
        let content = content_view(window)?;
        let bounds = content.bounds();
        let mut keep: Vec<String> = Vec::new();
        let mut installed = false;

        for region in &config.regions {
            let Some(frame) = appkit_frame(
                region.x,
                region.y,
                region.width,
                region.height,
                config.zoom,
                bounds.size.width,
                bounds.size.height,
            ) else {
                continue;
            };
            let identifier = identifier_for(&region.id);
            keep.push(identifier.clone());

            if let Some(existing) = find_view(&content, &identifier) {
                configure_view(&existing, frame, region);
            } else {
                let view = create_view(frame, region.anchor.as_deref());
                configure_view(&view, frame, region);
                let ident = NSString::from_str(&identifier);
                let _: () = unsafe { msg_send![&*view, setIdentifier: &*ident] };
                // Below every other subview: the WKWebView draws the chrome's text and icons on
                // top, and the page clears the region's own paint so the material shows through.
                content.addSubview_positioned_relativeTo(&view, NSWindowOrderingMode::Below, None);
            }
            installed = true;
        }
        remove_stale(&content, &keep);
        Ok(installed)
    }

    fn status_with(window: &WebviewWindow) -> Result<(bool, &'static str), String> {
        on_main(window, |w| {
            if reduce_transparency() {
                return Ok((false, "reduce-transparency"));
            }
            let content = content_view(w)?;
            let active = content.subviews().iter().any(|sub| {
                view_identifier(&sub).is_some_and(|id| id.starts_with(VIEW_ID_PREFIX))
            });
            Ok((active, if active { "ok" } else { "disabled" }))
        })
    }

    pub fn status(window: &WebviewWindow) -> GlassStatus {
        let supported = glass_class().is_some();
        let fallback = !supported;
        match status_with(window) {
            Ok((active, reason)) => {
                GlassStatus { platform: "macos", supported, fallback, active, reason }
            }
            Err(_) => GlassStatus::off("macos", supported, fallback, "disabled"),
        }
    }

    pub fn apply(window: &WebviewWindow, config: ChromeGlassConfig) -> Result<GlassStatus, String> {
        // The native window appearance follows the app's day/night mode so the material and the
        // system's own controls match the page. Skip redundant updates during resizes.
        if let Some(dark) = config.dark {
            let changed = LAST_DARK.lock().map(|mut last| {
                if *last == Some(dark) {
                    false
                } else {
                    *last = Some(dark);
                    true
                }
            }).unwrap_or(true);
            if changed {
                let _ = window.set_theme(Some(if dark { Theme::Dark } else { Theme::Light }));
            }
        }
        let supported = glass_class().is_some();
        let fallback = !supported;

        let (active, reason) = on_main(window, move |w| {
            if !config.enabled {
                let content = content_view(w)?;
                remove_stale(&content, &[]);
                return Ok((false, "disabled"));
            }
            if reduce_transparency() {
                let content = content_view(w)?;
                remove_stale(&content, &[]);
                return Ok((false, "reduce-transparency"));
            }
            let active = install(w, &config)?;
            Ok((active, if active { "ok" } else { "disabled" }))
        })?;
        Ok(GlassStatus { platform: "macos", supported, fallback, active, reason })
    }

    #[cfg(test)]
    mod tests {
        use super::*;

        #[test]
        fn frame_flips_the_y_origin_and_scales_by_zoom() {
            // A 56px bar at the top of an 800pt content view.
            let frame = appkit_frame(0.0, 0.0, 1280.0, 56.0, 1.0, 1280.0, 800.0).unwrap();
            assert_eq!(frame.origin.x, 0.0);
            assert_eq!(frame.origin.y, 744.0);
            assert_eq!(frame.size.width, 1280.0);
            assert_eq!(frame.size.height, 56.0);

            // CSS zoom 1.25: CSS pixels map to points at 1/1.25.
            let zoomed = appkit_frame(0.0, 0.0, 1600.0, 70.0, 1.25, 1280.0, 800.0).unwrap();
            assert_eq!(zoomed.size.width, 1280.0);
            assert_eq!(zoomed.size.height, 56.0);
            assert_eq!(zoomed.origin.y, 744.0);
        }

        #[test]
        fn frame_clamps_to_the_window_and_rejects_empty() {
            let clamped = appkit_frame(1000.0, 760.0, 500.0, 100.0, 1.0, 1280.0, 800.0).unwrap();
            assert_eq!(clamped.origin.x, 1000.0);
            assert_eq!(clamped.size.width, 280.0);
            assert_eq!(clamped.origin.y, 0.0);
            assert_eq!(clamped.size.height, 40.0);

            assert!(appkit_frame(0.0, 0.0, 0.0, 56.0, 1.0, 1280.0, 800.0).is_none());
            assert!(appkit_frame(0.0, 0.0, 100.0, 0.0, 1.0, 1280.0, 800.0).is_none());
            assert!(appkit_frame(0.0, 0.0, 100.0, 56.0, 0.0, 1280.0, 800.0).is_some());
        }

        #[test]
        fn hex_parses_rgb_and_rgba() {
            assert_eq!(parse_hex("#111851"), Some((17.0 / 255.0, 24.0 / 255.0, 81.0 / 255.0, 1.0)));
            let with_alpha = parse_hex("#11185180").unwrap();
            assert!((with_alpha.0 - 17.0 / 255.0).abs() < 1e-6);
            assert!((with_alpha.3 - 128.0 / 255.0).abs() < 1e-6);
            assert_eq!(parse_hex("nope"), None);
            assert_eq!(parse_hex("#12345"), None);
        }

        #[test]
        fn style_maps_clear_and_regular() {
            assert_eq!(style_value(Some("clear")), 1);
            assert_eq!(style_value(Some("regular")), 0);
            assert_eq!(style_value(None), 0);
        }
    }
}
