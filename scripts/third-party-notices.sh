#!/bin/sh
# Writes THIRD_PARTY_NOTICES.txt from the licenses of what the app ships:
# the Go modules linked into build/bin (run a build first), the Go standard
# library, the frontend runtime packages and fonts, the bundled model and the
# installer's parts. Run from the repository root:  sh scripts/third-party-notices.sh
set -e
cd "$(dirname "$0")/.."
out=THIRD_PARTY_NOTICES.txt
# The release binary, not the `wails dev` one, which links extra modules.
bin=$(ls build/bin/PolicyWatch.exe build/bin/*.app/Contents/MacOS/* 2>/dev/null | head -n 1)
[ -n "$bin" ] || { echo "build the app first (no binary in build/bin)"; exit 1; }
mod=$(go env GOMODCACHE)
rule='================================================================================'

# Module paths in the cache escape capital letters as !lowercase.
escape() { echo "$1" | sed 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z'; }

licdir() { echo "$mod/$(escape "$1")@$2"; }
licfiles() { find "$(licdir "$1" "$2")" -maxdepth 2 \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'UNLICENSE*' \) -type f | sort; }
kind() { # names the license of a module from its license file
  f=$(licfiles "$1" "$2" | head -n 1)
  if grep -q 'Apache License' "$f"; then echo 'Apache License 2.0'
  elif grep -q 'UNLICENSE' "$f"; then echo 'MIT or Unlicense'
  elif grep -q 'ISC License' "$f"; then echo 'ISC'
  elif grep -q 'MIT License\|Permission is hereby granted, free of charge' "$f"; then echo 'MIT'
  elif grep -q 'Neither the name' "$f"; then echo 'BSD 3-Clause'
  elif grep -q 'Redistribution and use' "$f"; then echo 'BSD 2-Clause'
  else echo 'see text'; fi
}

section() { # name, version/notes, license name, license file...
  name=$1 note=$2 lic=$3; shift 3
  printf '%s\n%s  %s\nLicense: %s\n%s\n\n' "$rule" "$name" "$note" "$lic" "$rule"
  for f in "$@"; do tr -d '\r' < "$f"; printf '\n\n'; done
}

{
cat <<'EOF'
POLICY WATCH - THIRD-PARTY NOTICES

Policy Watch is licensed under the Apache License, Version 2.0 (see LICENSE).
It includes the third-party software, fonts and model listed below. Each is
the property of its authors and is used under the license shown, whose full
text follows its entry.

Summary
  Qwen3.5-2B language model (Q4_K_M GGUF) ........ Apache License 2.0
  Go standard library ............................ BSD 3-Clause
EOF
go version -m "$bin" | awk '$1=="dep"{print $2" "$3}' | while read -r m v; do
  printf '  %-48s %s\n' "$m $v" "$(kind "$m" "$v")"
done
cat <<'EOF'
  React, React DOM, Scheduler .................... MIT
  Oswald, Public Sans, IBM Plex Mono typefaces ... SIL Open Font License 1.1
  UnifrakturMaguntia typeface .................... SIL Open Font License 1.1
  Microsoft Edge WebView2 bootstrapper (Windows installer only)
                                                   Microsoft software license terms
  NSIS installer (Windows installer only) ........ zlib/libpng License

EOF

# The model ships with the full installer; its license is the same Apache 2.0
# text as Policy Watch's own LICENSE file.
printf '%s\nQwen3.5-2B  (quantized as Qwen3.5-2B-Q4_K_M.gguf)\nLicense: Apache License, Version 2.0\n%s\n\n' "$rule" "$rule"
cat <<'EOF'
Model by the Qwen team, Alibaba Cloud: https://huggingface.co/Qwen/Qwen3.5-2B
License: https://huggingface.co/Qwen/Qwen3.5-2B/blob/main/LICENSE
GGUF quantization by Unsloth: https://huggingface.co/unsloth/Qwen3.5-2B-GGUF
The model file is redistributed unmodified. The full text of the Apache
License, Version 2.0 is in the LICENSE file that accompanies Policy Watch.

EOF

section "Go standard library" "$(go env GOVERSION)" "BSD 3-Clause" "$(go env GOROOT)/LICENSE"

go version -m "$bin" | awk '$1=="dep"{print $2" "$3}' | while read -r m v; do
  files=$(licfiles "$m" "$v")
  [ -n "$files" ] || { echo "no license file for $m" >&2; exit 1; }
  # shellcheck disable=SC2086
  section "$m" "$v" "$(kind "$m" "$v")" $files
done

for p in react react-dom scheduler; do
  section "$p (npm)" "$(node -p "require('./frontend/node_modules/$p/package.json').version")" "MIT" "frontend/node_modules/$p/LICENSE"
done
for p in oswald public-sans ibm-plex-mono; do
  section "@fontsource/$p (typeface)" "$(node -p "require('./frontend/node_modules/@fontsource/$p/package.json').version")" "SIL Open Font License 1.1" "frontend/node_modules/@fontsource/$p/LICENSE"
done
section "UnifrakturMaguntia (typeface)" "Book" "SIL Open Font License 1.1" "frontend/src/assets/fonts/OFL.txt"

printf '%s\nMicrosoft Edge WebView2 Runtime bootstrapper (Windows installer only)\nLicense: Microsoft software license terms\n%s\n\n' "$rule" "$rule"
cat <<'EOF'
The Windows installer includes MicrosoftEdgeWebview2Setup.exe, which
installs the Microsoft Edge WebView2 Runtime if it is missing. Microsoft
permits distributing it with applications under its license terms:
https://developer.microsoft.com/microsoft-edge/webview2/

EOF
printf '%s\nNSIS (Nullsoft Scriptable Install System) (Windows installer only)\nLicense: zlib/libpng License\n%s\n\n' "$rule" "$rule"
cat <<'EOF'
The Windows installer is built with NSIS: https://nsis.sourceforge.io/License

EOF
} > "$out"
# Windows line endings so Notepad and the installer show it properly.
sed -i 's/$/\r/' "$out"
echo "wrote $out ($(wc -l < "$out") lines)"
