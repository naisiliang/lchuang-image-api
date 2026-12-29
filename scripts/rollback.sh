#!/bin/sh
# Restore a prior installation created by install.sh.
set -eu
umask 077
fail() { printf '%s\n' "ROLLBACK ERROR: $*" >&2; exit 1; }

skills=''
backup=''
approve=0
while [ "$#" -gt 0 ]; do
 case "$1" in
  --skills-dir|--backup-path)
   [ "$#" -ge 2 ] && [ -n "$2" ] || fail "missing value for $1"
   if [ "$1" = --skills-dir ]; then skills=$2; else backup=$2; fi
   shift 2;;
  --yes) approve=1; shift;;
  --help) printf '%s\n' 'rollback.sh --skills-dir DIR --backup-path DIR/previous [--yes]' 'Without --yes, type YES after closing Codex. Current installation is archived before restore.'; exit 0;;
  *) fail 'unknown argument';;
 esac
done
[ -n "$skills" ] && [ -n "$backup" ] || fail '--skills-dir and --backup-path are required'
skills=$(CDPATH='' cd -P -- "$skills" 2>/dev/null && pwd) || fail 'skills directory is unavailable'
[ "$skills" != / ] || fail 'skills directory cannot be filesystem root'
target=$skills/lchuang-image-api
[ ! -L "$target" ] || fail 'refusing symlink installation target'
[ -d "$target" ] || fail 'current installation is missing'
[ ! -L "$backup" ] && [ -d "$backup" ] || fail 'backup must be a regular directory'
[ -f "$backup/SKILL.md" ] && [ -x "$backup/bin/lchuang-image" ] || fail 'backup is not a complete installation'

parent=$(dirname -- "$skills")
backup_dir=$(dirname -- "$backup")
backup_name=$(basename -- "$backup_dir")
backup_dir_real=$(CDPATH='' cd -P -- "$backup_dir" 2>/dev/null && pwd) || fail 'backup parent is unavailable'
[ "$backup_dir_real" = "$parent/$backup_name" ] || fail 'backup path is not a direct child of the skills parent'
case "$backup_name" in .lchuang-backup.*) ;; *) fail 'backup was not created by the POSIX installer';; esac

lock=$parent/.lchuang-image-install-lock
mkdir -- "$lock" 2>/dev/null || fail 'installation locked; check for an active installer before removing a stale lock'
current_archive=''
restore_started=0
success=0
cleanup() {
 rc=$?
 trap - EXIT HUP INT TERM
 if [ "$success" -ne 1 ] && [ "$restore_started" -eq 1 ]; then
  if [ -d "$target" ] && [ -n "$current_archive" ] && [ ! -e "$current_archive/previous" ]; then
   mv -- "$target" "$current_archive/previous" || rc=1
  fi
 fi
 rmdir -- "$lock" 2>/dev/null || :
 if [ "$rc" -ne 0 ]; then printf '%s\n' "Rollback needs manual inspection. Current archive: $current_archive; selected backup: $backup" >&2; fi
 exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

if [ "$approve" -ne 1 ]; then
 printf '%s' 'Close Codex first. Type YES to confirm rollback: '
 IFS= read -r answer || fail 'confirmation unavailable'
 [ "$answer" = YES ] || fail 'cancelled'
fi
current_archive=$(mktemp -d "$parent/.lchuang-backup.XXXXXXXX")
restore_started=1
mv -- "$target" "$current_archive/previous"
if ! mv -- "$backup" "$target"; then
 mv -- "$current_archive/previous" "$target" || fail 'selected backup could not be restored and current installation could not be put back'
 restore_started=0
 fail 'selected backup could not be restored; current installation restored'
fi

expected=$(tr -d '\r\n' < "$target/VERSION")
[ "$("$target/bin/lchuang-image" version)" = "$expected" ] || fail 'restored executable version does not match VERSION'
"$target/bin/lchuang-image" doctor --skill-dir "$target" || fail 'restored installation doctor failed'
success=1
printf '%s\n' 'LCHUANG-IMAGE-API ROLLBACK: PASS' "Restored: $target" "Current installation archived: $current_archive/previous"
