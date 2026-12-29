"""Allowlisted release staging and source/module inventory (developer only)."""
import hashlib
import json
import os
from pathlib import Path
import subprocess

SKILL_FILES = (
    'SKILL.md', 'VERSION', 'agents/openai.yaml', 'config.example.json',
    'references/configuration.md', 'references/reliability.md',
    'references/usage.md', 'registry/models.json', 'workflows/guide.md',
    'workflows/product-series.md',
)
DOC_FILES = ('README.md', 'INSTALL.md', 'RELEASE_NOTES.md', 'LICENSE', 'GO-LICENSE.txt', 'X-IMAGE-LICENSE.txt', 'NATIVEWEBP-LICENSE.txt',
             'CHANGELOG.md', 'SECURITY.md', 'TEST_REPORT.md')


def copy_public(root, rel, dest):
    """Do not follow symlinks in any component of an allowlisted source."""
    p = Path(root)
    for part in Path(rel).parts:
        p = p / part
        if p.is_symlink():
            raise RuntimeError(f'public release file is a symlink: {rel}')
    if not p.is_file():
        raise RuntimeError(f'missing public release file: {rel}')
    dest = Path(dest)
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_bytes(p.read_bytes())


def stage_public(root, stage, target_os):
    stage = Path(stage)
    for rel in SKILL_FILES:
        src = 'skill/lchuang-image-api/' + rel
        copy_public(root, src, stage / 'lchuang-image-api' / rel)
    for rel in DOC_FILES:
        copy_public(root, rel, stage / rel)
    scripts = ('install.cmd', 'install.ps1', 'rollback.ps1') if target_os == 'windows' else ('install.sh', 'rollback.sh')
    for name in scripts:
        copy_public(root, 'scripts/' + name, stage / name)


def file_hash(path):
    h = hashlib.sha256()
    with Path(path).open('rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def write_build_info(root, stage, exe, version, target_os, target_arch):
    """Record public module versions and archive member hashes, not env/paths."""
    root, stage = Path(root), Path(stage)
    info = subprocess.check_output(['go', 'version', '-m', str(exe)], cwd=root, text=True)
    lines = info.splitlines()
    toolchain = lines[0].rsplit(': ', 1)[-1]
    if not toolchain.startswith('go'):
        raise RuntimeError('unexpected Go build information')
    modules = []
    for line in lines[1:]:
        parts = line.strip().split('\t')
        if len(parts) >= 3 and parts[0] in ('mod', 'dep'):
            modules.append({'kind': parts[0], 'path': parts[1], 'version': parts[2],
                            'sum': parts[3] if len(parts) > 3 else ''})
        elif parts and parts[0] == '=>':
            raise RuntimeError('replaced modules are not allowed in release binaries')
    try:
        commit = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=root, stderr=subprocess.DEVNULL, text=True).strip()
        clean = subprocess.run(['git','diff','--quiet','HEAD','--'], cwd=root).returncode == 0
    except (OSError, subprocess.CalledProcessError):
        commit, clean = 'unknown', False
    ci_commit = os.environ.get('GITHUB_SHA')
    if ci_commit and ci_commit != commit:
        raise RuntimeError('CI source commit differs from GITHUB_SHA')
    if ci_commit and not clean:
        # Names and Git status only; never print file contents or environment.
        changed = subprocess.check_output(['git','diff','--name-status','HEAD','--'], cwd=root, text=True)
        raise RuntimeError('CI tracked source differs from checkout: '+changed[:4000].strip())
    files = []
    for p in sorted(stage.rglob('*')):
        if p.is_symlink():
            raise RuntimeError('symlink in release staging')
        if p.is_file():
            files.append({'path': p.relative_to(stage).as_posix(), 'sha256': file_hash(p), 'bytes': p.stat().st_size})
    result = {'version': version, 'source_commit': commit, 'tracked_source_clean': clean,
              'os': target_os, 'arch': target_arch, 'go_toolchain': toolchain,
              'modules': modules, 'files': files, 'authenticode_signed': False,
              'note': 'Build inventory, not a code signature or visual quality certification. Verify the external archive checksum and available GitHub attestation.'}
    (stage/'BUILD-INFO.json').write_text(json.dumps(result, indent=2, sort_keys=True)+'\n', encoding='utf-8')


def check_member_names(stage, members):
    expected = sorted(p.relative_to(stage).as_posix() for p in Path(stage).rglob('*') if p.is_file())
    if sorted(members) != expected:
        raise RuntimeError('archive members differ from the allowlisted staging files')
