# Maintainer-only publishing tool. Run from the SOURCE archive, not release ZIP.
param([string]$Repository='lchuang-image-api',[switch]$PublishTag)
$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
foreach($cmd in @('git','gh')){if(-not(Get-Command $cmd -ErrorAction SilentlyContinue)){throw "Install $cmd first; then run gh auth login."}}
& gh auth status;if($LASTEXITCODE -ne 0){throw 'Sign in using gh auth login first.'}
$owner=(& gh api user --jq '.login').Trim();if($LASTEXITCODE -ne 0 -or -not $owner){throw 'Cannot determine authenticated owner.'}
if($Repository -notmatch '^[a-zA-Z0-9._-]+$'){throw 'Invalid repository name.'}
Write-Host "Will create PUBLIC repository $owner/$Repository with source files only."
if((Read-Host 'Review the source tree and type PUBLISH to confirm public release') -cne 'PUBLISH'){throw 'Cancelled.'}
if(Test-Path -LiteralPath '.git'){throw 'Use a fresh extracted source archive without existing .git.'}
& git init -b main;if($LASTEXITCODE -ne 0){throw 'git init failed'}
& git add -- .gitignore .gitattributes .github cmd skill scripts examples go.mod version.go README.md LICENSE GO-LICENSE.txt CHANGELOG.md SECURITY.md TEST_REPORT.md PUBLISH_GITHUB.md;if($LASTEXITCODE -ne 0){throw 'git add failed'}
$files=& git diff --cached --name-only
if($files | Where-Object {$_ -match '(^|/)(auth\.json|config\.local\.(json|toml)|config-paths\.json|user-models\.json|\.env(\..*)?|outputs|bin)(/|$)'}){throw 'Private local file or binary staged. Do not publish.'}
& git diff --cached --check;if($LASTEXITCODE -ne 0){throw 'git diff check failed'}
$version=(Get-Content -LiteralPath 'skill/lchuang-image-api/VERSION' -Raw).Trim()
& git commit -m "Initial lchuang-image-api v$version source release";if($LASTEXITCODE -ne 0){throw 'git commit failed; set git user.name/user.email first.'}
& gh repo create "$owner/$Repository" --public --description 'Codex image generation skill: dynamic GPT Image and Gemini gateway adapters' --source . --remote origin --push;if($LASTEXITCODE -ne 0){throw 'GitHub repo creation/push failed; inspect before retrying.'}
if($PublishTag){& git tag "v$version";if($LASTEXITCODE -ne 0){throw 'tag failed'};& git push origin "v$version";if($LASTEXITCODE -ne 0){throw 'tag push failed'}}
Write-Host "Repository: https://github.com/$owner/$Repository"
