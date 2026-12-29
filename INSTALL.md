# Install, Upgrade and Roll Back

This document describes candidate release packages. It does not declare v3.0.0 stable. Use only a package from the repository's actual Releases page and verify both its platform filename and checksum before extraction.

## Windows

1. Download the Windows `amd64` or `arm64` ZIP, its matching `.sha256` file, and the release `SHA256SUMS` file when available.
2. Verify the sidecar and aggregate list from the extracted `dist` directory:

```powershell
$package = '.\lchuang-image-api-v3.0.0-rc.4-windows-amd64.zip'
$expected = ((Get-Content -Raw ($package + '.sha256')) -split '\s+')[0]
if ((Get-FileHash $package -Algorithm SHA256).Hash -ine $expected) { throw 'Package hash mismatch' }
```

3. Extract the ZIP and run `install.cmd`, or review `install.ps1` before using it. For unattended testing, pass explicit `-ConfigPath`, `-SkillsDir`, `-ApproveGateway`, and `-NonInteractive` only in an isolated fixture.
4. Review the exact gateway URL printed by the installer before approving. The installer binds the Skill and runs `doctor` offline; it does not change Codex `config.toml` or `auth.json`.
5. After installation, verify `VERSION`, run `bin\lchuang-image.exe doctor`, and inspect `capabilities --model gpt-image-2`. `capabilities` is local metadata and does not verify gateway availability.

An upgrade stages the new package, validates its version, binding, and doctor result, then moves the prior Skill under the adjacent `lchuang-skill-backups` directory. To roll back, close Codex and active image jobs, then run:

```powershell
& '.\rollback.ps1' -SkillsDir 'D:\path\to\skills' -BackupPath 'D:\path\to\lchuang-skill-backups\lchuang-image-api-TIMESTAMP-ID'
```

The rollback script asks for `YES`, archives the current Skill, restores the selected backup, and validates its executable version and offline doctor. Do not remove backups or stale locks until the original process is confirmed stopped.

## Linux and macOS

Use only an actually published native package. Current candidate workflows build Linux amd64 and macOS amd64 packages; this is not native Apple Silicon or Linux ARM64 runtime certification. Verify the matching `.sha256` sidecar and `SHA256SUMS`, then extract and run `sh ./install.sh --skills-dir "$HOME/.agents/skills" --config "$HOME/.codex"`. The first bind requires approval of the exact gateway; upgrades may omit binding options to retain the existing binding.

After installation, run the installed executable's `doctor`, `version`, and `capabilities` commands. `doctor` performs local checks only. To restore a backup created by the POSIX installer, close Codex and active image jobs, then run:

```sh
sh ./rollback.sh --skills-dir "$HOME/.agents/skills" --backup-path "/path/printed/by/installer/.lchuang-backup.ID/previous"
```

Without `--yes`, the script requires typing `YES`. It preserves the current installation in a new backup before restoring the selected prior version.

## Package contents and privacy

Release packaging uses an explicit public-file allowlist. Each archive contains the standalone executable, Skill resources, public documentation, installer scripts, third-party notices, and `BUILD-INFO.json`. `BUILD-INFO.json` is an inventory, not a code signature. User bindings, `config.local.json`, model registry overrides, Codex config/auth, images, jobs, responses, prompts, test fixtures, and local logs are excluded. On upgrade, the installer preserves the installed binding and supported user configuration files. Verify the installed `doctor` output without displaying key material.

For rc.4 and later, check the exact published version and commit, not an older rc.3 package. Verify GitHub artifact provenance separately from checksums when available: `gh attestation verify ARCHIVE --repo naisiliang/lchuang-image-api`. Unsigned platform binaries remain explicitly disclosed.
