# CI-only offline Windows install and upgrade test.
param([Parameter(Mandatory=$true)][string]$Stage)
$ErrorActionPreference='Stop'
$Stage=[IO.Path]::GetFullPath($Stage)
$temp=Join-Path ([IO.Path]::GetTempPath()) ('lchuang-installer-'+[Guid]::NewGuid().ToString('N'))
$cfg=Join-Path $temp ('config '+[char]0x914D+[char]0x7F6E);$skills=Join-Path $temp 'skills';[IO.Directory]::CreateDirectory($cfg)|Out-Null
try {
 $config=Join-Path $cfg 'config.toml';$auth=Join-Path $cfg 'auth.json'
 [IO.File]::WriteAllText($config,"model_provider = `"openai`"`n[model_providers.lchuang]`nbase_url = `"https://example.invalid/v1`"`n",[Text.UTF8Encoding]::new($false))
 [IO.File]::WriteAllText($auth,'{"auth_mode":"apikey","OPENAI_API_KEY":"offline-test-key"}',[Text.UTF8Encoding]::new($false))
 $cfgHash=(Get-FileHash -LiteralPath $config).Hash;$authHash=(Get-FileHash -LiteralPath $auth).Hash
 $installer=Join-Path $Stage 'install.ps1';$target=Join-Path $skills 'lchuang-image-api'
 & $installer -ConfigPath $cfg -SkillsDir $skills -ImageProvider lchuang -ApproveGateway -NonInteractive
 $exe=Join-Path $target 'bin\lchuang-image.exe'
 & $exe plan --prompt 'offline test' --model gpt-image-future-test;if($LASTEXITCODE -ne 0){throw 'GPT dry plan failed'}
 & $exe plan --prompt 'offline test' --model gemini-nano-banana-3 --ratio '9:16' --resolution '4K';if($LASTEXITCODE -ne 0){throw 'Gemini dry plan failed'}
 $local=Join-Path $target 'config.local.json';[IO.File]::WriteAllText($local,'{"defaults":{"format":"jpeg"}}',[Text.UTF8Encoding]::new($false))
 & $installer -ConfigPath $cfg -SkillsDir $skills -ImageProvider lchuang -ApproveGateway -NonInteractive
 if(-not (Test-Path -LiteralPath $local)){throw 'upgrade lost local config'}
 if((Get-FileHash -LiteralPath $config).Hash -ne $cfgHash -or (Get-FileHash -LiteralPath $auth).Hash -ne $authHash){throw 'installer changed Codex credentials/config'}
 $failed=$false;try{& $installer -ConfigPath (Join-Path $temp 'missing.toml') -SkillsDir $skills -ApproveGateway -NonInteractive}catch{$failed=$true}
 if(-not $failed){throw 'bad config did not abort'}
 & $exe doctor;if($LASTEXITCODE -ne 0){throw 'old install not preserved'}
 Write-Host 'WINDOWS INSTALL SMOKE: PASS'
}finally{Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue}
