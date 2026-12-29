#!/bin/sh
# Install only a trusted, checksum-verified, extracted release archive.
set -eu
umask 077
fail() { printf '%s\n' "INSTALL ERROR: $*" >&2; exit 1; }
base=$(CDPATH='' cd -P -- "$(dirname -- "$0")" && pwd)
source=$base/lchuang-image-api
[ -f "$source/SKILL.md" ] && [ -f "$source/bin/lchuang-image" ] || fail 'missing release executable; source archives are not install packages'
codex_home=${CODEX_HOME:-$HOME/.codex}
legacy=$codex_home/skills
modern=$HOME/.agents/skills
skills=$modern
if [ -d "$legacy/lchuang-image-api" ]; then skills=$legacy; fi
config='' auth='' provider='' provider_set=0 local_config='' approve=0
while [ "$#" -gt 0 ]; do
 case "$1" in
  --skills-dir|--config|--auth|--image-provider|--local-config)
   [ "$#" -ge 2 ] || fail "missing value for $1"
   if [ "$1" != --image-provider ] && [ -z "$2" ]; then fail "empty value for $1"; fi
   case "$1" in
    --skills-dir) skills=$2;; --config) config=$2;; --auth) auth=$2;;
    --image-provider) provider=$2; provider_set=1;; --local-config) local_config=$2;;
   esac; shift 2;;
  --approve-gateway) approve=1; shift;;
  --help) printf '%s\n' 'install.sh [--skills-dir DIR] [--config FILE_OR_DIR] [--auth FILE] [--image-provider ID] [--local-config FILE] [--approve-gateway]' 'Without --approve-gateway, the executable requires human confirmation. On upgrades omitted binding options preserve the existing binding.'; exit 0;;
  *) fail 'unknown argument';;
 esac
done
[ -n "$skills" ] || fail 'empty skills directory'
mkdir -p -- "$skills"
skills=$(CDPATH='' cd -P -- "$skills" && pwd)
[ "$skills" != / ] || fail 'skills directory cannot be filesystem root'
target=$skills/lchuang-image-api
[ ! -L "$target" ] || fail 'refusing symlink installation target'
if [ -e "$target" ] && [ ! -d "$target" ]; then fail 'installation target is not a directory'; fi
# Duplicate installs cause inconsistent discovery. Resolve known existing roots.
for candidate in "$modern" "$legacy"; do
 if [ -d "$candidate/lchuang-image-api" ]; then
  actual=$(CDPATH='' cd -P -- "$candidate" && pwd)
  [ "$actual" = "$skills" ] || fail 'duplicate skill detected; select its actual parent or archive it manually'
 fi
done
if [ -n "$config" ] && [ -d "$config" ]; then config=$(CDPATH='' cd -P -- "$config" && pwd)/config.toml; fi
parent=$(dirname -- "$skills")
lock=$parent/.lchuang-image-install-lock
mkdir -- "$lock" 2>/dev/null || fail 'installation locked; check that no installer is active before removing stale lock'
stage='' backup='' success=0 rollback_failed=0 swap_started=0
cleanup() {
 rc=$?
 trap - EXIT HUP INT TERM
 if [ "$success" -ne 1 ]; then
  # If the new directory was moved into place, archive it before restoring.
  if [ "$swap_started" -eq 1 ] && [ -n "$stage" ] && [ ! -d "$stage/lchuang-image-api" ] && [ -d "$target" ]; then
   if ! mv -- "$target" "$stage/failed-install"; then rollback_failed=1; fi
  fi
  if [ -n "$backup" ] && [ -d "$backup/previous" ]; then
   if [ -e "$target" ] || ! mv -- "$backup/previous" "$target"; then rollback_failed=1; fi
  fi
 fi
 if [ "$rollback_failed" -eq 0 ]; then
  if [ -n "$stage" ] && [ -d "$stage" ]; then rm -rf -- "$stage"; fi
  rmdir -- "$lock" 2>/dev/null || :
 else
  printf '%s\n' "Rollback requires manual attention. Backup: $backup; stage: $stage; lock: $lock" >&2
  rc=1
 fi
 exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
stage=$(mktemp -d "$parent/.lchuang-stage.XXXXXXXX")
# Stage on the same filesystem; do not put backup folders inside Skills.
cp -R -- "$source" "$stage/lchuang-image-api"
next=$stage/lchuang-image-api
for rel in config-paths.json config.local.json registry/user-models.json; do
 if [ -L "$target/$rel" ]; then fail 'symlink configuration is not imported automatically'; fi
 if [ -f "$target/$rel" ]; then cp -- "$target/$rel" "$next/$rel"; chmod 600 "$next/$rel"; fi
done
exe=$next/bin/lchuang-image
chmod 700 "$exe"
expected=$(tr -d '\r\n' < "$next/VERSION")
[ "$("$exe" version)" = "$expected" ] || fail 'package version or CPU architecture mismatch'
set -- bind --skill-dir "$next"
if [ -n "$config" ]; then set -- "$@" --config "$config"; fi
if [ -n "$auth" ]; then set -- "$@" --auth "$auth"; fi
if [ "$provider_set" -eq 1 ]; then set -- "$@" --image-provider "$provider"; fi
if [ -n "$local_config" ]; then set -- "$@" --local-config "$local_config"; fi
if [ "$approve" -eq 1 ]; then set -- "$@" --yes; fi
printf '%s\n' 'Offline gateway approval: approve only your actual trusted gateway. No paid requests.'
"$exe" "$@" || fail 'staged bind failed; previous installation unchanged'
"$exe" doctor --skill-dir "$next" || fail 'staged doctor failed'
swap_started=1
if [ -d "$target" ]; then
 backup=$(mktemp -d "$parent/.lchuang-backup.XXXXXXXX")
 mv -- "$target" "$backup/previous"
fi
mv -- "$next" "$target"
"$target/bin/lchuang-image" doctor --skill-dir "$target" || fail 'installed doctor failed; restoring previous installation'
success=1
printf '%s\n' "LCHUANG-IMAGE-API v$expected INSTALL: PASS" "Installed: $target"
if [ -n "$backup" ]; then printf '%s\n' "Backup: $backup/previous"; fi
printf '%s\n' 'No Codex config/auth files changed. Open a new Codex session.'
