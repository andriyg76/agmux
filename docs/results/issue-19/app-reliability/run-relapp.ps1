# run-relapp.ps1: relapp.ps1 for both sides per round in relapp-rounds.txt; arguments from relapp-args.txt
$root = 'C:\Users\andrij_hu\agmux19'
$a = (Get-Content "$root\relapp-args.txt" -Raw).Trim() -split '\s+'
foreach ($round in (Get-Content "$root\relapp-rounds.txt" -Raw).Trim() -split '\s+') {
    $sides = if (Test-Path "$root\relapp-sides.txt") { (Get-Content "$root\relapp-sides.txt" -Raw).Trim() -split '\s+' } else { 'zmx', 'agmux' }
    foreach ($side in $sides) {
        pwsh -NoProfile -File "$root\relapp.ps1" -Side $side @a *> "$root\relapp-$side.out"
        $d = New-Item -ItemType Directory -Force "$root\approunds\$round"
        Copy-Item "$root\relapp-$side.json", "$root\relapp-$side.log" $d -ErrorAction SilentlyContinue
        "$round $side exit $LASTEXITCODE" | Add-Content "$root\relapp-progress.txt"
    }
}
"done" | Add-Content "$root\relapp-progress.txt"
