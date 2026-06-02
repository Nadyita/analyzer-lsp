use std::fs;
use zed_extension_api::{self as zed, LanguageServerId, Result};

const LANGUAGE_SERVER_NAME: &str = "analyzer-lsp";
const GITHUB_REPO: &str = "Nadyita/analyzer-lsp";

struct AnalyzerLspExtension {
    cached_binary_path: Option<String>,
}

impl AnalyzerLspExtension {
    fn language_server_binary_path(
        &mut self,
        language_server_id: &LanguageServerId,
        worktree: &zed::Worktree,
    ) -> Result<String> {
        // 1. Check if user has configured a custom binary path
        if let Ok(settings) =
            zed::settings::LspSettings::for_worktree(LANGUAGE_SERVER_NAME, worktree)
        {
            if let Some(ref binary_settings) = settings.binary {
                if let Some(ref path) = binary_settings.path {
                    return Ok(path.clone());
                }
            }
        }

        // 2. Check if analyzer-lsp is on PATH
        if let Some(path) = worktree.which(LANGUAGE_SERVER_NAME) {
            return Ok(path);
        }

        // 3. Check cached path
        if let Some(path) = &self.cached_binary_path {
            if fs::metadata(path).is_ok_and(|stat| stat.is_file()) {
                return Ok(path.clone());
            }
        }

        // 4. Check for local binary in workspace root
        let local_binary = format!("{}/analyzer-lsp", worktree.root_path());
        if fs::metadata(&local_binary).is_ok_and(|stat| stat.is_file()) {
            self.cached_binary_path = Some(local_binary.clone());
            return Ok(local_binary);
        }

        // 5. Download from GitHub latest release
        // GitHub redirects /releases/latest/download/ to the actual latest release
        let (platform, arch) = zed::current_platform();

        let (os_str, ext) = match platform {
            zed::Os::Mac => ("darwin", "tar.gz"),
            zed::Os::Linux => ("linux", "tar.gz"),
            zed::Os::Windows => ("windows", "zip"),
        };

        let arch_str = match arch {
            zed::Architecture::Aarch64 => "arm64",
            zed::Architecture::X8664 => "amd64",
            _ => return Err(format!("unsupported architecture: {arch:?}")),
        };

        let binary_name = match platform {
            zed::Os::Windows => "analyzer-lsp.exe",
            _ => "analyzer-lsp",
        };

        let asset_name = format!("analyzer-lsp-{arch_str}-{os_str}.{ext}");
        let download_url =
            format!("https://github.com/{GITHUB_REPO}/releases/latest/download/{asset_name}");

        let version_dir = "analyzer-lsp-latest";
        fs::create_dir_all(version_dir).map_err(|e| format!("failed to create directory: {e}"))?;

        let binary_path = format!("{version_dir}/{binary_name}");

        if !fs::metadata(&binary_path).is_ok_and(|stat| stat.is_file()) {
            zed::set_language_server_installation_status(
                language_server_id,
                &zed::LanguageServerInstallationStatus::Downloading,
            );

            let file_type = match ext {
                "tar.gz" => zed::DownloadedFileType::GzipTar,
                "zip" => zed::DownloadedFileType::Zip,
                _ => unreachable!(),
            };

            zed::download_file(&download_url, version_dir, file_type).map_err(|e| {
                format!(
                    "failed to download {asset_name} from latest GitHub release.\n\
                     URL: {download_url}\n\
                     Error: {e}\n\n\
                     Please check:\n\
                     1. A release exists at https://github.com/{GITHUB_REPO}/releases\n\
                     2. The asset {asset_name} is available\n\
                     3. You have internet access\n\n\
                     Alternatively, build from source and configure the path:\n\
                     cd /path/to/analyzer-lsp && go build -o analyzer-lsp main.go"
                )
            })?;

            // After extraction, the archive contains a file named like analyzer-lsp-amd64-linux.
            // We need to find it and rename it to analyzer-lsp (or analyzer-lsp.exe).
            let entries =
                fs::read_dir(version_dir).map_err(|e| format!("failed to read directory: {e}"))?;

            let mut found = false;
            for entry in entries {
                let entry = entry.map_err(|e| format!("failed to read directory entry: {e}"))?;
                let file_name = entry.file_name();
                let name_str = file_name.to_string_lossy();

                if name_str.starts_with("analyzer-lsp") {
                    let old_path = entry.path();
                    let new_path = std::path::Path::new(version_dir).join(&binary_name);
                    fs::rename(&old_path, &new_path).map_err(|e| {
                        format!("failed to rename {:?} to {:?}: {e}", old_path, new_path)
                    })?;
                    found = true;
                    break;
                }
            }

            if !found {
                return Err(format!(
                    "extracted archive did not contain an 'analyzer-lsp' binary. \
                     Expected something like analyzer-lsp-amd64-linux inside {version_dir}"
                ));
            }

            zed::make_file_executable(&binary_path)?;
        }

        self.cached_binary_path = Some(binary_path.clone());
        Ok(binary_path)
    }
}

impl zed::Extension for AnalyzerLspExtension {
    fn new() -> Self {
        Self {
            cached_binary_path: None,
        }
    }

    fn language_server_command(
        &mut self,
        language_server_id: &LanguageServerId,
        worktree: &zed::Worktree,
    ) -> Result<zed::Command> {
        let binary_path = self.language_server_binary_path(language_server_id, worktree)?;

        let mut args = Vec::new();

        if let Ok(settings) =
            zed::settings::LspSettings::for_worktree(LANGUAGE_SERVER_NAME, worktree)
        {
            if let Some(ref binary) = settings.binary {
                if let Some(ref extra_args) = binary.arguments {
                    for arg in extra_args {
                        args.push(arg.clone());
                    }
                }
            }
            if let Some(ref settings_value) = settings.settings {
                if let Some(config_path) = settings_value.get("configPath") {
                    if let Some(path) = config_path.as_str() {
                        args.push("-c".to_string());
                        args.push(path.to_string());
                    }
                }
            }
        }

        Ok(zed::Command {
            command: binary_path,
            args,
            env: Default::default(),
        })
    }
}

zed::register_extension!(AnalyzerLspExtension);
