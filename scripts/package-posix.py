#!/usr/bin/env python3
"""Developer packaging only; extracted installation needs neither Python nor Go."""
import argparse, gzip, hashlib, os, pathlib, shutil, subprocess, tarfile
from release_support import stage_public, write_build_info, check_member_names
ROOT = pathlib.Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser()
p.add_argument('--os', required=True, choices=['linux','darwin'])
p.add_argument('--arch', required=True, choices=['amd64','arm64'])
a = p.parse_args()
version = (ROOT/'skill/lchuang-image-api/VERSION').read_text().strip()
out = ROOT/'dist'; out.mkdir(exist_ok=True)
stage = ROOT/'build'/f'{a.os}-{a.arch}'
shutil.rmtree(stage, ignore_errors=True); stage.mkdir(parents=True)
stage_public(ROOT, stage, a.os)
exe = stage/'lchuang-image-api/bin/lchuang-image'; exe.parent.mkdir()
subprocess.run(['go','build','-trimpath','-ldflags=-s -w -buildid=','-o',str(exe),'./cmd/lchuang-image'],cwd=ROOT,env={**os.environ,'GOOS':a.os,'GOARCH':a.arch,'CGO_ENABLED':'0'},check=True)
write_build_info(ROOT, stage, exe, version, a.os, a.arch)
path=out/f'lchuang-image-api-v{version}-{a.os}-{a.arch}.tar.gz'
with path.open('wb') as f, gzip.GzipFile(filename='',fileobj=f,mode='wb',mtime=0) as gz, tarfile.open(fileobj=gz,mode='w') as tar:
    for file in sorted(stage.rglob('*')):
        if file.is_symlink(): raise RuntimeError('unexpected symlink in package')
        if not file.is_file(): continue
        rel=file.relative_to(stage).as_posix()
        info=tar.gettarinfo(str(file),arcname=rel)
        info.uid=info.gid=0;info.uname=info.gname='';info.mtime=0
        info.mode=0o755 if rel in ('install.sh','rollback.sh','lchuang-image-api/bin/lchuang-image') else 0o644
        with file.open('rb') as src: tar.addfile(info,src)
with tarfile.open(path,'r:gz') as tar:
    members = tar.getmembers()
    if not all(x.isfile() and '..' not in pathlib.PurePosixPath(x.name).parts for x in members): raise RuntimeError('unsafe archive member')
    check_member_names(stage, [x.name for x in members])
(out/(path.name+'.sha256')).write_text(f'{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n')
print(path)
