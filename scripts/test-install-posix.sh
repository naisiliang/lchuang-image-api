#!/bin/sh
# Test extracted archive with synthetic credentials and no API calls.
set -eu
stage=$(CDPATH='' cd -P -- "$1" && pwd)
temp=$(mktemp -d "${TMPDIR:-/tmp}/lchuang-posix.XXXXXXXX")
trap 'rm -rf -- "$temp"' EXIT
export HOME="$temp/home"
export CODEX_HOME="$HOME/.codex"
mkdir -p "$CODEX_HOME"
config="$temp/config path 配置"
mkdir -p "$config"
printf '%s\n' 'model_provider = "openai"' 'openai_base_url = "https://fixture.invalid/v1"' > "$config/config.toml"
printf '%s\n' '{"auth_mode":"apikey","OPENAI_API_KEY":"mock-only"}' > "$config/auth.json"
cp "$config/config.toml" "$temp/config-baseline"; cp "$config/auth.json" "$temp/auth-baseline"
skills="$temp/skills parent"
sh "$stage/install.sh" --skills-dir "$skills" --config "$config" --approve-gateway
installed="$skills/lchuang-image-api"
expected=$(tr -d '\r\n' < "$stage/lchuang-image-api/VERSION")
assert_surface() {
  exe=$1
  root=$2
  [ "$("$exe" version)" = "$expected" ]
  doctor=$("$exe" doctor --skill-dir "$root")
  printf '%s' "$doctor" | grep -Eq '"status"[[:space:]]*:[[:space:]]*"PASS"'
  printf '%s' "$doctor" | grep -Eq '"network_request"[[:space:]]*:[[:space:]]*false'
  caps=$("$exe" capabilities --skill-dir "$root" --model gpt-image-2)
  printf '%s' "$caps" | grep -Eq '"model"[[:space:]]*:[[:space:]]*"gpt-image-2"'
  printf '%s' "$caps" | grep -Eq '"family"[[:space:]]*:[[:space:]]*"openai"'
  printf '%s' "$caps" | grep -Eq '"network_request"[[:space:]]*:[[:space:]]*false'
}
assert_surface "$installed/bin/lchuang-image" "$installed"
cp "$installed/config-paths.json" "$temp/binding-baseline"
printf '%s\n' 'prior installation marker' > "$installed/rollback-fixture.txt"
printf '%s\n' '{"defaults":{"format":"jpeg"}}' > "$installed/config.local.json"
printf '%s\n' '{"my-image-test":{"family":"openai","source":"fixture"}}' > "$installed/registry/user-models.json"
cp "$installed/config.local.json" "$temp/local-baseline"
cp "$installed/registry/user-models.json" "$temp/registry-baseline"
sh "$stage/install.sh" --skills-dir "$skills" --approve-gateway
assert_surface "$installed/bin/lchuang-image" "$installed"
cmp "$temp/binding-baseline" "$installed/config-paths.json"
cmp "$temp/local-baseline" "$installed/config.local.json"
cmp "$temp/registry-baseline" "$installed/registry/user-models.json"
cmp "$temp/config-baseline" "$config/config.toml"; cmp "$temp/auth-baseline" "$config/auth.json"
parent=$(dirname -- "$skills")
backup=$(find "$parent" -mindepth 2 -maxdepth 2 -type d -path "$parent/.lchuang-backup.*/previous" -print | sort | tail -n 1)
[ -n "$backup" ] && [ -f "$backup/rollback-fixture.txt" ]
sh "$stage/rollback.sh" --skills-dir "$skills" --backup-path "$backup" --yes
[ -f "$installed/rollback-fixture.txt" ]
assert_surface "$installed/bin/lchuang-image" "$installed"
printf '%s\n' 'prior installation marker' | cmp - "$installed/rollback-fixture.txt"
# Invalid new configuration must leave prior installed directory byte-for-byte intact.
printf '%s' '{"gateway":{"base_url":"https://a.invalid/v1","base_url":"https://b.invalid/v1"}}' > "$temp/bad.json"
if sh "$stage/install.sh" --skills-dir "$skills" --local-config "$temp/bad.json" --approve-gateway; then exit 1; fi
cmp "$temp/binding-baseline" "$installed/config-paths.json"
cmp "$temp/local-baseline" "$installed/config.local.json"
if sh "$stage/install.sh" --skills-dir "$skills" --local-config "" --approve-gateway; then exit 1; fi
cmp "$temp/local-baseline" "$installed/config.local.json"
# Independent config, no Codex files, Unicode path, install then upgrade.
independent="$temp/independent 配置"
printf '%s\n' '{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"mock-only"}}' > "$temp/local.json"
sh "$stage/install.sh" --skills-dir "$independent" --config "$temp/absent/config.toml" --local-config "$temp/local.json" --approve-gateway
cmp "$temp/local.json" "$independent/lchuang-image-api/config.local.json"
sh "$stage/install.sh" --skills-dir "$independent" --approve-gateway
cmp "$temp/local.json" "$independent/lchuang-image-api/config.local.json"
# Duplicate/symlink protection, no changes to earlier successful installations.
mkdir -p "$HOME/.agents/skills"; ln -s "$installed" "$HOME/.agents/skills/lchuang-image-api"
if sh "$stage/install.sh" --skills-dir "$skills" --approve-gateway; then exit 1; fi
cmp "$temp/local-baseline" "$installed/config.local.json"
printf '%s\n' 'POSIX INSTALL SMOKE: PASS'
