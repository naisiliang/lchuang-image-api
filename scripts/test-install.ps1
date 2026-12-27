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
 # Upgrade without repeating custom path/provider; stored binding must be preserved.
 & $installer -SkillsDir $skills -ApproveGateway -NonInteractive
 $binding=Get-Content -LiteralPath (Join-Path $target 'config-paths.json') -Raw | ConvertFrom-Json
 if($binding.ConfigTomlPath -ine $config -or $binding.AuthJsonPath -ine $auth -or $binding.ImageProvider -cne 'lchuang'){throw 'upgrade did not retain binding'}
 $independent=Join-Path $temp 'independent.json';$independentSkills=Join-Path $temp 'independent-skills'
 [IO.File]::WriteAllText($independent,'{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"offline-independent-test"}}',[Text.UTF8Encoding]::new($false))
 & $installer -ConfigPath (Join-Path $temp 'independent-home\missing.toml') -SkillsDir $independentSkills -LocalConfigPath $independent -ApproveGateway -NonInteractive
 $independentTarget=Join-Path $independentSkills 'lchuang-image-api'
 $independentLocal=Join-Path $independentTarget 'config.local.json'
 if(-not (Test-Path -LiteralPath $independentLocal -PathType Leaf) -or (Get-FileHash -LiteralPath $independentLocal).Hash -ne (Get-FileHash -LiteralPath $independent).Hash){throw 'independent config not imported exactly'}
 $doctorOutput=& (Join-Path $independentTarget 'bin\lchuang-image.exe') doctor --skill-dir $independentTarget
 if($LASTEXITCODE -ne 0){throw 'independent install failed'}
 $doctor=$doctorOutput | Out-String | ConvertFrom-Json
 if($doctor.status -cne 'PASS' -or $doctor.network_request -ne $false -or @($doctor.gateways).Count -ne 2){throw 'independent doctor returned wrong status'}
 foreach($gateway in $doctor.gateways){if($gateway.base_url -cne 'https://independent.invalid/v1' -or $gateway.source -cne 'Skill config.local.json' -or $gateway.key_source -cne 'Skill config.local.json' -or -not $gateway.approved){throw 'independent gateway not used'}}
 Write-Host 'WINDOWS INSTALL SMOKE: PASS'
}finally{Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue}
