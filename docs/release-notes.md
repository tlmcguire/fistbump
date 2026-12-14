![Fistbump](https://raw.githubusercontent.com/tlmcguire/fistbump/main/docs/images/github-banner.png)
# Fistbump v0.9.2
## Starts faster
- **The window opens first.** Fistbump used to keep the window hidden until the backend had started and the stored key was restored. Now the window appears immediately, Home paints from local state, and your data fills in the moment the backend is ready. Launch check on a 17 MB database: window shown in **691 ms**, backend ready in **1042 ms** — and the backend announces its port in **15 ms** (was 160 ms warm, 500 ms cold).
- **Views load on demand.** Jobs, Resume, Tailor, Tracker, Library, and Settings code (~650 KB) no longer parses on every launch; it loads the first time you open each view, straight from disk.
- **Startup cleanup moved to the background.** Job cleanup and cache purges run after the port is announced, so they no longer delay anything you see.
## Also in this release
- Settings theme swatch grid rows stay aligned when labels have mixed lengths.

[User guide](https://github.com/tlmcguire/fistbump/blob/v0.9.2/docs/user-guide.md) · [Previous releases](https://github.com/tlmcguire/fistbump/releases)