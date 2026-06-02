use std::fs;
use zed_extension_api::{self as zed, LanguageServerId, Result};

const LANGUAGE_SERVER_NAME: &str = "analyzer-lsp";
const GITHUB_REPO: &str = "nadybot/analyzer-lsp";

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

        // 5. Download from GitHub releases
        zed::set_language_server_installation_status(
            language_server_id,
            &zed::LanguageServerInstallationStatus::CheckingForUpdate,
        );

        let release = zed::latest_github_release(
            GITHUB_REPO,
            zed::GithubReleaseOptions {
                require_assets: true,
                pre_release: false,
            },
        )?;

        let (platform, arch) = zed::current_platform();

        let (os_str, ext) = match platform {
            zed::Os::Mac => ("apple-darwin", "tar.gz"),
            zed::Os::Linux => ("unknown-linux-gnu", "tar.gz"),
            zed::Os::Windows => ("pc-windows-msvc", "zip"),
        };

        let arch_str = match arch {
            zed::Architecture::Aarch64 => "aarch64",
            zed::Architecture::X8664 => "x86_64",
            _ => return Err(format!("unsupported architecture: {arch:?}")),
        };

        let asset_name = format!("analyzer-lsp-{arch_str}-{os_str}.{ext}");

        let asset = release
            .assets
            .iter()
            .find(|asset| asset.name == asset_name)
            .ok_or_else(|| {
                format!(
                    "no release asset found matching {asset_name:?}. \
                     Please build analyzer-lsp from source or check \
                     {GITHUB_REPO}/releases for available builds."
                )
            })?;

        let version_dir = format!("analyzer-lsp-{}", release.version);
        fs::create_dir_all(&version_dir).map_err(|e| format!("failed to create directory: {e}"))?;

        let binary_name = match platform {
            zed::Os::Windows => "analyzer-lsp.exe",
            _ => "analyzer-lsp",
        };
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

            zed::download_file(&asset.download_url, &version_dir, file_type)
                .map_err(|e| format!("failed to download file: {e}"))?;

            zed::make_file_executable(&binary_path)?;

            // Clean up old versions
            let entries =
                fs::read_dir(".").map_err(|e| format!("failed to list working directory: {e}"))?;
            for entry in entries {
                let entry = entry.map_err(|e| format!("failed to load directory entry: {e}"))?;
                let file_name = entry.file_name();
                if file_name.to_str() != Some(&version_dir) {
                    fs::remove_dir_all(entry.path()).ok();
                }
            }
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

        // Allow users to pass extra arguments via Zed settings.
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
            // Allow users to specify a config path via Zed settings.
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
