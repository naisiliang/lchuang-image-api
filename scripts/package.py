#!/usr/bin/env python3
"""Developer-only deterministic Windows release packaging; no user runtime required."""
import argparse, pathlib, shutil, subprocess, os, hashlib, zipfile
ROOT=pathlib.Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--arch',choices=['amd64','arm64'],default='amd64');a=p.parse_args()
version=(ROOT/'skill/lchuang-image-api/VERSION').read_text().strip()
out=ROOT/'dist';out.mkdir(exist_ok=True)
stage=ROOT/'build'/f'windows-{a.arch}';shutil.rmtree(stage,ignore_errors=True);stage.mkdir(parents=True)
shutil.copytree(ROOT/'skill/lchuang-image-api',stage/'lchuang-image-api',ignore=shutil.ignore_patterns('bin','config.local.json','config.local.toml','config-paths.json','user-models.json','auth.json','__pycache__'))
for name in ('install.cmd','install.ps1','rollback.ps1'):shutil.copy2(ROOT/'scripts'/name,stage/name)
for name in ('README.md','LICENSE','GO-LICENSE.txt','CHANGELOG.md','SECURITY.md','TEST_REPORT.md'):shutil.copy2(ROOT/name,stage/name)
exe=stage/'lchuang-image-api/bin/lchuang-image.exe';exe.parent.mkdir()
subprocess.run(['go','build','-trimpath','-ldflags=-s -w -buildid=','-o',str(exe),'./cmd/lchuang-image'],cwd=ROOT,env={**os.environ,'GOOS':'windows','GOARCH':a.arch,'CGO_ENABLED':'0'},check=True)
zip_path=out/f'lchuang-image-api-v{version}-windows-{a.arch}.zip'
with zipfile.ZipFile(zip_path,'w',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
    for f in sorted(stage.rglob('*')):
        if f.is_file():
            info=zipfile.ZipInfo(f.relative_to(stage).as_posix(),(2026,12,27,0,0,0));info.compress_type=zipfile.ZIP_DEFLATED;info.external_attr=0o644<<16
            z.writestr(info,f.read_bytes(),compresslevel=9)
with zipfile.ZipFile(zip_path) as z: assert z.testzip() is None
h=hashlib.sha256(zip_path.read_bytes()).hexdigest();(out/(zip_path.name+'.sha256')).write_text(f'{h}  {zip_path.name}\n');print(zip_path)
