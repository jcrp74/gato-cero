# Cómo contribuir a Gato Cero

Gracias por tu interés. Antes de proponer cambios, lee esto.

## Cesión de derechos (CLA): obligatoria
Toda contribución externa (código, documentación, diseños, traducciones u otros aportes) **solo se acepta
después de que su autor ceda por escrito a Visor Perú E.I.R.L. los derechos patrimoniales** sobre ella
(acuerdo de licencia del colaborador, CLA). Sin esa cesión firmada, el pull request no se revisa ni se
fusiona.

Para pedir el acuerdo: contacto@visorperu.org, indicando tu usuario de GitHub y el pull request.

## Antes de abrir un pull request
- Gato Cero se ejecuta en **Windows 11 x64**. Compila para Windows aunque trabajes en otro sistema:
  `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`.
- Lee [AGENTS.md](AGENTS.md) y [WAILS_V3_RULES.md](WAILS_V3_RULES.md); `scripts/check_rules.sh` las hace cumplir.
- Ningún dato personal puede salir de la PC (regla C4, ver [PRIVACIDAD.md](PRIVACIDAD.md)). Nada de
  secretos, claves ni nombres de clientes en el código, las pruebas o los commits.
- Corre las pruebas: `powershell -NoProfile -File scripts\verify.ps1` en Windows, o
  `bash scripts/pilot1/verify.sh` en Linux/WSL, y `node --test test/*.test.mjs` en `cloud/worker`.

## Vulnerabilidades
No las reportes en un issue público: sigue [SECURITY.md](SECURITY.md).

## Licencia
Gato Cero se publica bajo la PolyForm Noncommercial License 1.0.0 ([LICENSE](LICENSE)); para usos con
fines de lucro ver [LICENCIA-COMERCIAL.md](LICENCIA-COMERCIAL.md).
