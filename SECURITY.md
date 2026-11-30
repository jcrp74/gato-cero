# Política de seguridad

## Cómo reportar una vulnerabilidad
**No abras un issue público.** Usa el reporte privado de GitHub: pestaña **Security** del repositorio →
**Report a vulnerability** (GitHub Private Vulnerability Reporting).

Incluye, si puedes:
- qué componente afecta (`gato-core`, `gato-cara`, `gato-nm-host`, instalador, Worker en `cloud/worker`);
- versión o commit;
- pasos para reproducirlo y qué impacto tiene;
- si expone datos personales o claves (ver [PRIVACIDAD.md](PRIVACIDAD.md)).

Respondemos el reporte en un plazo de 5 días hábiles y te avisamos cuando haya corrección. Pedimos no
publicar detalles hasta que exista una versión corregida, o hasta 90 días después del reporte.

## Versiones con soporte
Solo la última versión publicada (incluida la prerelease `beta-latest`) recibe correcciones de seguridad.

## Qué cuenta como vulnerabilidad
- Un dato personal que sale de la PC (falla de la regla C4: el limpiador debe dejar pasar solo campos técnicos).
- Que Gato Cero navegue, abra o toque un portal por su cuenta (regla C3).
- Que una extensión o perfil de Chrome no autorizado pueda hablar con `gato-nm-host` (regla C9).
- Ejecutar comandos fuera de la lista cerrada del plano de control (regla C6: `collect_diag`,
  `verify_deploy`, `sync_policy`, `push_notice`, `stage_update`).
- Instalar una actualización sin firma Ed25519 válida.
- En la central: aceptar una clave de estación de otro realm, webhooks sin firma válida o acceso al
  plano de control sin `GATO_CTL_TOKEN`.

## Qué no va aquí
Fallas de funcionamiento sin impacto de seguridad: issue normal.

## Buenas prácticas para quien opera una central
- Ninguna clave va en el repositorio ni en `wrangler.toml`: todas con `wrangler secret put`.
- Una GitHub App por realm, instalada solo en el repo de ese realm, con permiso Issues read/write.
- Claves de estación nuevas con `cloud/worker/new-node-token.mjs`; en `GATO_NODES` solo va su huella.
