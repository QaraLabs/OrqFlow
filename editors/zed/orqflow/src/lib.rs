use zed_extension_api::{self as zed, Result};

struct OrqFlowExtension;

impl zed::Extension for OrqFlowExtension {
    fn new() -> Self {
        Self
    }

    fn language_server_command(
        &mut self,
        language_server_id: &zed::LanguageServerId,
        worktree: &zed::Worktree,
    ) -> Result<zed::Command> {
        if language_server_id.as_ref() != "orqlsp" {
            return Err(format!(
                "unsupported OrqFlow language server: {}",
                language_server_id
            ));
        }

        let command = format!("{}/bin/orqlsp", worktree.root_path());

        Ok(zed::Command {
            command,
            args: Vec::new(),
            env: worktree.shell_env(),
        })
    }
}

zed::register_extension!(OrqFlowExtension);
