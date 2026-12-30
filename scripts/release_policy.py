"""Fail-closed policy for candidate and explicitly approved stable publication."""
import json
import re
import subprocess
import sys
from pathlib import Path

STABLE = r'v[0-9]+\.[0-9]+\.[0-9]+'
ALLOWED_PROMOTION_CHANGES = frozenset({
    '.github/workflows/release.yml', 'scripts/release_policy.py',
    'scripts/test-release-support.py', 'skill/lchuang-image-api/VERSION',
    'README.md', 'INSTALL.md', 'RELEASE_NOTES.md', 'CHANGELOG.md',
    'FINAL_ACCEPTANCE.md', 'STABLE_READINESS_REPORT.md', 'TEST_REPORT.md',
    'STABLE_RELEASE_APPROVAL.json', 'STABLE_RELEASE_PREPARATION.md',
})


def publication_mode(tag, ref):
    if not re.fullmatch(STABLE + r'(?:-rc\.[0-9]+)?', tag):
        raise ValueError('invalid release version')
    if ref.startswith('refs/tags/') and ref != 'refs/tags/' + tag:
        raise ValueError('tag does not match VERSION')
    if not (ref == 'refs/heads/main' or ref == 'refs/tags/' + tag):
        return 'skip'
    if re.fullmatch(STABLE, tag):
        return 'stable' if ref == 'refs/tags/' + tag else 'skip'
    return 'candidate'


def validate_approval(tag, record, resolved_candidate, changed_paths):
    if not isinstance(record, dict) or record.get('release_tag') != tag:
        raise ValueError('missing or mismatched stable approval')
    if not re.fullmatch(STABLE, tag):
        raise ValueError('not a stable tag')
    candidate = record.get('candidate_tag')
    commit = record.get('candidate_commit')
    if not isinstance(candidate, str) or not re.fullmatch(re.escape(tag) + r'-rc\.[0-9]+', candidate):
        raise ValueError('invalid candidate tag')
    if not isinstance(commit, str) or not re.fullmatch(r'[0-9a-f]{40}', commit) or commit != resolved_candidate:
        raise ValueError('candidate commit mismatch')
    for key in ('maintainer_approved', 'live_matrix_pass', 'unsigned_platforms_accepted', 'configuration_reviewed'):
        if record.get(key) is not True:
            raise ValueError('required approval absent: ' + key)
    if record.get('stable_platforms') != ['windows-amd64', 'linux-amd64', 'darwin-amd64']:
        raise ValueError('unverified stable platform scope')
    if record.get('experimental_platforms') != ['windows-arm64']:
        raise ValueError('unverified experimental platform scope')
    if not isinstance(record.get('evidence'), str) or not record['evidence'].strip():
        raise ValueError('acceptance evidence required')
    if set(changed_paths) - ALLOWED_PROMOTION_CHANGES:
        raise ValueError('candidate business source changed; new candidate acceptance required')


def git(root, *args):
    return subprocess.check_output(['git', *args], cwd=root, text=True).strip()


def check_stable(root, tag):
    root = Path(root)
    path = root / 'STABLE_RELEASE_APPROVAL.json'
    if not path.is_file() or path.is_symlink():
        raise ValueError('stable approval record is absent')
    record = json.loads(path.read_text(encoding='utf-8'))
    candidate = record.get('candidate_tag') if isinstance(record, dict) else None
    if not isinstance(candidate, str) or not re.fullmatch(re.escape(tag) + r'-rc\.[0-9]+', candidate):
        raise ValueError('invalid candidate tag')
    resolved = git(root, 'rev-parse', '--verify', 'refs/tags/' + candidate + '^{commit}')
    changed = git(root, 'diff', '--name-only', '--no-renames', resolved, 'HEAD', '--').splitlines()
    validate_approval(tag, record, resolved, changed)


if __name__ == '__main__':
    if len(sys.argv) != 3:
        raise SystemExit('usage: release_policy.py TAG GITHUB_REF')
    tag, ref = sys.argv[1:]
    mode = publication_mode(tag, ref)
    if mode == 'stable':
        check_stable(Path(__file__).resolve().parent.parent, tag)
    print(mode)
