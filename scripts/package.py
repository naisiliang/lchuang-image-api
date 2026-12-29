#!/usr/bin/env python3
"""Developer-only deterministic Windows release packaging; no user runtime required."""
import argparse, pathlib, shutil, subprocess, os, hashlib, zipfile
from release_support import stage_public, write_build_info, check_member_names
ROOT=pathlib.Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--arch',choices=['amd64','arm64'],default='amd64');a=p.parse_args()
version=(ROOT/'skill/lchuang-image-api/VERSION').read_text().strip()
out=ROOT/'dist';out.mkdir(exist_ok=True)
stage=ROOT/'build'/f'windows-{a.arch}';shutil.rmtree(stage,ignore_errors=True);stage.mkdir(parents=True)
stage_public(ROOT, stage, 'windows')
exe=stage/'lchuang-image-api/bin/lchuang-image.exe';exe.parent.mkdir()
subprocess.run(['go','build','-trimpath','-ldflags=-s -w -buildid=','-o',str(exe),'./cmd/lchuang-image'],cwd=ROOT,env={**os.environ,'GOOS':'windows','GOARCH':a.arch,'CGO_ENABLED':'0'},check=True)
write_build_info(ROOT, stage, exe, version, 'windows', a.arch)
zip_path=out/f'lchuang-image-api-v{version}-windows-{a.arch}.zip'
with zipfile.ZipFile(zip_path,'w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    for f in sorted(stage.rglob('*')):
        if f.is_file():
            info=zipfile.ZipInfo(f.relative_to(stage).as_posix(),(2026,12,27,0,0,0));info.compress_type=zipfile.ZIP_DEFLATED;info.external_attr=0o644<<16
            z.writestr(info,f.read_bytes(),compresslevel=9)
with zipfile.ZipFile(zip_path) as z:
    if z.testzip() is not None: raise RuntimeError('ZIP integrity check failed')
    check_member_names(stage, z.namelist())
h=hashlib.sha256(zip_path.read_bytes()).hexdigest();(out/(zip_path.name+'.sha256')).write_text(f'{h}  {zip_path.name}\n');print(zip_path)
