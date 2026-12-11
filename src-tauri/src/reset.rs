use std::fs;
use std::io;
use std::path::{Path, PathBuf};

use tauri::{AppHandle, Manager};

pub const CONFIRMATION: &str = "RESET";
const MARKER: &str = ".reset-pending";

// Keep the list scoped to app-owned entries. FISTBUMP_USER_DATA can point to a shared directory.
const DATA_ENTRIES: &[&str] = &[
    "fistbump.db",
    "fistbump.db-wal",
    "fistbump.db-shm",
    "fistbump.db-journal",
    "cache",
    "models",
    "cost-sources.json",
    "public-ats-boards.json",
];

fn marker(app: &AppHandle) -> Result<PathBuf, String> {
    app.path()
        .app_config_dir()
        .map(|dir| dir.join(MARKER))
        .map_err(|err| err.to_string())
}

pub fn schedule(app: &AppHandle) -> Result<(), String> {
    let path = marker(app)?;
    let dir = path.parent().expect("reset marker has a parent directory");
    fs::create_dir_all(dir).map_err(|err| err.to_string())?;
    tempfile::NamedTempFile::new_in(dir)
        .and_then(|file| file.persist(&path).map_err(|err| err.error))
        .map(|_| ())
        .map_err(|err| err.to_string())
}

pub fn apply(
    app: &AppHandle,
    data_dir: &Path,
    secrets: &crate::secrets::SecretsStore,
) -> Result<bool, String> {
    let path = marker(app)?;
    if !path.try_exists().map_err(|err| err.to_string())? {
        return Ok(false);
    }

    secrets.clear_for_reset()?;
    remove_app_data(data_dir)?;
    #[cfg(desktop)]
    remove_entry(&path.with_file_name(tauri_plugin_window_state::DEFAULT_FILENAME))?;
    Ok(true)
}

pub fn finish(app: &AppHandle) -> Result<(), String> {
    remove_entry(&marker(app)?)
}

fn remove_app_data(dir: &Path) -> Result<(), String> {
    for name in DATA_ENTRIES {
        remove_entry(&dir.join(name))?;
    }
    Ok(())
}

fn remove_entry(path: &Path) -> Result<(), String> {
    let result = match fs::symlink_metadata(path) {
        Ok(info) if info.is_dir() => fs::remove_dir_all(path),
        // On Windows, directory symlinks and junctions are removed as directories.
        #[cfg(windows)]
        Ok(info) if std::os::windows::fs::FileTypeExt::is_symlink_dir(&info.file_type()) => {
            fs::remove_dir(path)
        }
        Ok(_) => fs::remove_file(path),
        Err(err) => Err(err),
    };
    match result {
        Ok(()) => Ok(()),
        Err(err) if err.kind() == io::ErrorKind::NotFound => Ok(()),
        Err(err) => Err(format!("Could not remove {}: {err}", path.display())),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn removes_app_data_and_can_resume_an_interrupted_reset() {
        let dir = tempfile::tempdir().unwrap();
        for name in DATA_ENTRIES {
            let path = dir.path().join(name);
            if matches!(*name, "cache" | "models") {
                fs::create_dir(&path).unwrap();
                fs::write(path.join("contents"), "data").unwrap();
            } else {
                fs::write(path, "data").unwrap();
            }
        }
        let backup = dir.path().join("my-backup.json");
        fs::write(&backup, "backup").unwrap();

        remove_app_data(dir.path()).unwrap();
        remove_app_data(dir.path()).unwrap();

        assert!(DATA_ENTRIES
            .iter()
            .all(|name| !dir.path().join(name).exists()));
        assert_eq!(fs::read_to_string(backup).unwrap(), "backup");
    }

    #[cfg(unix)]
    #[test]
    fn removes_model_directory_symlink_without_following_it() {
        let dir = tempfile::tempdir().unwrap();
        let external = tempfile::tempdir().unwrap();
        let model = external.path().join("external.gguf");
        fs::write(&model, "external model").unwrap();
        let link = dir.path().join("models");
        std::os::unix::fs::symlink(external.path(), &link).unwrap();

        remove_app_data(dir.path()).unwrap();

        assert_eq!(fs::read_to_string(model).unwrap(), "external model");
        assert!(!link.is_symlink());
    }
}
