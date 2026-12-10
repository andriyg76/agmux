# app-zmx: agterm-win's own zmx.exe; app-agmux: zmxshim with that zmx and the agmux build (login + race fixes) beside it
$root = 'C:\Users\andrij_hu\agmux19'
$z = (Get-ChildItem 'C:\Users\andrij_hu\mac579\app\zmx' -Recurse -Filter zmx.exe | Select-Object -First 1).FullName
Remove-Item -Recurse -Force "$root\app-zmx", "$root\app-agmux" -ErrorAction SilentlyContinue
New-Item -ItemType Directory "$root\app-zmx", "$root\app-agmux\real", "$root\app-agmux\agmux" | Out-Null
Copy-Item $z "$root\app-zmx\zmx.exe"; Copy-Item $z "$root\app-agmux\real\zmx.exe"
Copy-Item "$root\shim-login.exe" "$root\app-agmux\zmx.exe"; Copy-Item "$root\agmux-login.exe" "$root\app-agmux\agmux\zmx.exe"
Get-ChildItem "$root\app-*" -Recurse -Filter zmx.exe | Select-Object FullName, Length
