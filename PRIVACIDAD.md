# Aviso de privacidad de Gato Cero

**Resumen: de la PC no sale ningún dato personal.** Gato Cero vigila que los conectores del local
(extensiones de Chrome, CRM, Alexa) estén vivos y avisa cuando algo falla. Para eso solo necesita
datos técnicos. Esta regla se llama **C4** en el código y se cumple en la propia PC, antes de enviar
nada: el limpiador (`internal/proto/sanitizer.go`) trabaja por **lista blanca**, es decir, deja pasar
solo los campos técnicos que conoce y descarta todo lo demás.

## Qué sale de la PC
Gato Cero envía a la central (un Worker de Cloudflare que opera quien instala Gato Cero) solo esto:

| Dato | Ejemplo | Para qué |
|---|---|---|
| Identificador de la estación | `caja-1` | Saber qué PC avisa. Lo elige quien instala; no debe ser un nombre de persona. |
| Versión del programa y de la extensión | `0.7.0`, `1.4.5` | Saber si una falla es de una versión. |
| Fecha y hora del evento, número de secuencia | `2026-11-30T15:00:00Z` | Ordenar los eventos. |
| Estado de la estación y de cada conector | `ALL_CLEAR`, `HUNTING`, segundos desde la última lectura | Detectar fallas reales y descartar falsas alarmas. |
| Capas técnicas | hay internet, Chrome está abierto, milisegundos de respuesta de la extensión | Distinguir un corte de red de una falla del conector. |
| Código de la falla y conector | `CAPTURE_ROT` en `rappi` | Agrupar fallas iguales en un solo reporte. |
| Ruta de la página, sin dominio ni datos | `/orders/:id` | Saber en qué pantalla cambió el formato. Se quita el dominio, la consulta y el fragmento, y los números e identificadores se reemplazan por `:id`. |
| Forma de los datos, sin valores | `{"pedido": "string", "total": "number"}` | Saber qué cambió en un portal. Solo viajan los nombres de los campos y sus tipos, nunca su contenido. |
| Nota que escribe el operador al reportar | «no entran pedidos» | Entender el problema. Antes de salir se borran correos, enlaces, claves, teléfonos (7 dígitos o más) y números de documento (DNI, RUC), y se corta a 160 caracteres. |
| Respuesta a un aviso | «me sirvió» / «sigue fallando» | Saber si una solución funcionó. Pasa por el mismo limpiador. |

## Qué NO sale de la PC
- Nombres, teléfonos, correos o direcciones de clientes finales u operadores.
- Contenido de pedidos, montos, mensajes, capturas de pantalla ni grabaciones.
- Contraseñas, cookies, sesiones ni claves de los portales.
- El historial de navegación. Gato Cero no navega ni abre portales por su cuenta (regla C3): solo enfoca
  una pestaña que ya está abierta cuando el operador lo pide.

## Dónde terminan los datos
- La central guarda un índice técnico de fallas y estaciones (Durable Objects de Cloudflare).
- Cada falla nueva abre un *issue* en el repositorio de GitHub que elige quien opera la central. El texto
  del issue se arma solo con los datos de la tabla de arriba, y la central vuelve a limpiar notas y rutas
  antes de escribir.
- Los avisos de vuelta a la PC solo llevan texto que una persona autorizada escribió para el cliente.

## La clave de la estación
Cada estación tiene una clave propia. En Windows se guarda cifrada con DPAPI (solo esa cuenta de
usuario puede leerla). La central guarda solo su huella SHA-256, nunca la clave.

## Cómo comprobarlo
- La pestaña **Enviado** de la ventana de Gato Cero muestra el JSON exacto de cada evento enviado.
- Las pruebas del limpiador están en `internal/proto/sanitizer_test.go` y `cloud/worker/test/`.

Preguntas o un dato que creas que no debería salir: ver [SECURITY.md](SECURITY.md).
