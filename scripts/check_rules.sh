#!/usr/bin/env bash
# Hace cumplir las reglas [auto] de WAILS_V3_RULES.md. Sale con 1 si hay violaciones.
set -uo pipefail
cd "$(dirname "$0")/.."

fail=0
check() { # descripción, patrón (ERE), rutas...
  local desc="$1" pat="$2"; shift 2
  local hits
  hits=$(grep -RInE --include='*.go' --include='*.ts' --include='*.js' --include='*.json' --include='*.sh' --include='*.ps1' --include='*.yml' \
         --exclude-dir=node_modules --exclude-dir=oracle --exclude-dir=dist --exclude=check_rules.sh -e "$pat" "$@" 2>/dev/null || true)
  if [[ -n "$hits" ]]; then echo "VIOLACIÓN: $desc"; echo "$hits"; fail=1; fi
}

check "import de Wails v2"            'wailsapp/wails/v2'                 .
check "API de Wails v2 (wails.Run / runtime.Events*)" '\bwails\.Run\(|runtime\.Events(Emit|On)' .
check "carpeta wailsjs de v2"         'wailsjs/'                          .
check "CGO habilitado"                'CGO_ENABLED=1'                     .
check "tag mcp en build"              '-tags[= ]+"?[^"]*\bmcp\b'          scripts .github
check "IgnoreMouseEvents"             'IgnoreMouseEvents'                 cmd internal
check "ruta de usuario codificada"    '(C:\\\\Users\\\\|/home/)'          cmd internal
check "fetch externo en el frontend"  'fetch\(\s*["'"'"'`]https?://'    frontend/src

if [[ -d frontend/wailsjs ]]; then echo "VIOLACIÓN: existe frontend/wailsjs"; fail=1; fi
[[ $fail -eq 0 ]] && echo "check_rules: OK"
exit $fail
