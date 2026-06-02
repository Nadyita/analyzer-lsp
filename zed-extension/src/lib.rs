use zed_extension_api::settings::LspSettings;
use zed_extension_api::{Command, LanguageServerId, Worktree};
use zed_extension_api as zed;

const LANGUAGE_SERVER_NAME: &str = "analyzer-lsp";

struct AnalyzerLspExtension {
    cached_binary_path: Option<String>,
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
        worktree: &Worktree,
    ) -> zed::Result<Command> {
        let binary_path = self.resolve_binary(language_server_id, worktree)?;
        let config_path = self.resolve_config_path(worktree)?;

        let mut args = Vec::new();
        if let Some(path) = config_path {
            args.push("-c".to_string());
            args.push(path);
        }

        // Allow users to pass extra arguments via Zed settings.
        if let Ok(settings) = LspSettings::for_worktree(LANGUAGE_SERVER_NAME, worktree) {
            if let Some(ref binary) = settings.binary {
                if let Some(ref extra_args) = binary.arguments {
                    for arg in extra_args {
                        args.push(arg.clone());
                    }
                }
            }
        }

        Ok(Command {
            command: binary_path,
            args,
            env: vec![],
        })
    }
}

impl AnalyzerLspExtension {
    /// Resolve the path to the analyzer-lsp configuration file.
    fn resolve_config_path(
        &self,
        worktree: &Worktree,
    ) -> zed::Result<Option<String>> {
        let settings = LspSettings::for_worktree(LANGUAGE_SERVER_NAME, worktree)?;
        if let Some(ref settings_value) = settings.settings {
            if let Some(config_path) = settings_value.get("configPath") {
                if let Some(path) = config_path.as_str() {
                    return Ok(Some(path.to_string()));
                }
            }
        }
        Ok(None)
    }

    /// Resolve the path to the analyzer-lsp binary.
    fn resolve_binary(
        &mut self,
        _language_server_id: &LanguageServerId,
        worktree: &Worktree,
    ) -> zed::Result<String> {
        // 1. User-specified binary path in settings.
        if let Ok(settings) = LspSettings::for_worktree(LANGUAGE_SERVER_NAME, worktree) {
            if let Some(ref binary_settings) = settings.binary {
                if let Some(ref path) = binary_settings.path {
                    return Ok(path.clone());
                }
            }
        }

        // 2. Cached binary path from previous invocations.
        if let Some(ref path) = self.cached_binary_path {
            return Ok(path.clone());
        }

        // 3. Binary in the current working directory (workspace root).
        let local_binary = format!("{}/analyzer-lsp", worktree.root_path());
        if std::path::Path::new(&local_binary).exists() {
            self.cached_binary_path = Some(local_binary.clone());
            return Ok(local_binary);
        }

        // 4. System PATH.
        if let Some(binary) = worktree.which(LANGUAGE_SERVER_NAME) {
            let path = binary.to_string();
            self.cached_binary_path = Some(path.clone());
            return Ok(path);
        }

        // 5. Not found -- return a helpful error.
        Err(format!(
            "Could not find the '{}' binary.\n\n\
            Please build it from source:\n\
            1. Clone or navigate to the analyzer-lsp repository.\n\
            2. Run: go build -o analyzer-lsp\n\
            3. Either add it to your PATH or place it in the workspace root ({}).\n\n\
            Alternatively, configure a custom path in your Zed settings:\n\
            {{\n\
              \"lsp\": {{\n\
                \"analyzer-lsp\": {{\n\
                  \"binary\": {{\n\
                    \"path\": \"/absolute/path/to/analyzer-lsp\"\n\
                  }}\n\
                }}\n\
              }}\n\
            }}",
            LANGUAGE_SERVER_NAME,
            worktree.root_path()
        ))
    }
}

zed::register_extension!(AnalyzerLspExtension);
