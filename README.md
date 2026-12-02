<div align="center">

<img src="docs/assets/gato-idle.gif" width="96" height="96" alt="Gato Cero" />

# Gato Cero

**Tu compañero silencioso de soporte y monitoreo en Windows 11**

*"¿Problemas? Cero complicaciones. ¿Todo bien? Cero distracciones."*

[![Windows CI & Release](https://github.com/jcrp74/gato-cero/actions/workflows/windows.yml/badge.svg)](https://github.com/jcrp74/gato-cero/actions/workflows/windows.yml)
![Windows 11 x64](https://img.shields.io/badge/Windows%2011-x64-0078D4?logo=windows11&logoColor=white)

<br/>

### ⬇️ [Descargar Gato Cero para Windows 11 (`GatoCero-Setup.exe`)](https://github.com/jcrp74/gato-cero/releases/download/beta-latest/GatoCero-Setup.exe)

[Ver versiones y descargas](https://github.com/jcrp74/gato-cero/releases) · [Preguntas frecuentes](#preguntas-frecuentes-faq) · [Documentación técnica](docs/DEVELOPERS.md)

</div>

---

## ¿Qué hace Gato Cero por tu negocio?

Cuando operas con varias plataformas en una misma PC (como **PedidosYa, Rappi, inDrive, Alexa** o tu **CRM/ERP**), un cambio inesperado o una caída silenciosa puede frenar tus pedidos sin que nadie lo note a tiempo.

**Gato Cero** vigila que todo siga latiendo bien desde una esquina discreta de tu pantalla:

- **Silencio cuando todo va bien:** mientras tus canales funcionen normal, no te interrumpe ni llena tu pantalla de alertas.
- **Cero falsas alarmas:** distingue entre un tropiezo momentáneo de red, el cierre de jornada y un fallo real antes de pedir ayuda.
- **Soporte técnico en tiempo real:** cuando confirma un problema real, envía un aviso técnico limpio al equipo de soporte y te avisa apenas la solución está lista (*"Te traje algo"*).
- **Respeto total por tu operación:** nunca entra a tus portales, no hace clics por ti y protege los datos de tus clientes antes de salir de tu equipo.

---

## Cómo se comunica contigo

| Estado | Lo que ves en el gato | Qué significa |
| :---: |---|---|
| <img src="docs/assets/gato-all-clear.gif" width="48" height="48" alt="Tranquilo / Saludable" /> | **Tranquilo / Saludable** | Todos tus canales activos están respondiendo con normalidad. |
| <img src="docs/assets/gato-prowling.gif" width="48" height="48" alt="Atento (agazapado)" /> | **Atento (agazapado)** | Está observando una pausa breve para confirmar si fue solo un tropiezo antes de molestarte. |
| <img src="docs/assets/gato-hunting.gif" width="48" height="48" alt="Cazando un fallo" /> | **Cazando un fallo** | Confirmó un problema técnico y ya está recopilando o enviando el diagnóstico al equipo de soporte. |
| <img src="docs/assets/gato-needs-you.gif" width="48" height="48" alt="Te necesita" /> | **Te necesita (`¡Vamos a <App>!`)** | Solo hace falta una acción rápida tuya (por ejemplo, volver a iniciar sesión en una pestaña abierta). |
| <img src="docs/assets/gato-store-closed.gif" width="48" height="48" alt="Durmiendo tranquilo" /> | **Durmiendo tranquilo** | Tu local cerró por hoy o está en horario de descanso, sin ruidos ni alertas. |
| <img src="docs/assets/gato-offline.gif" width="48" height="48" alt="Sin internet" /> | **Sin internet** | Tu equipo perdió conexión; guarda los avisos localmente para enviarlos en cuanto vuelva la red. |
| <img src="docs/assets/gato-fish.gif" width="48" height="48" alt="¡Te traje algo!" /> | **¡Te traje algo!** | El equipo desplegó una mejora o arreglo; puedes probarla y calificar si quedó todo resuelto. |

---

## Instalación rápida (Windows 11)

1. Descarga **[GatoCero-Setup.exe](https://github.com/jcrp74/gato-cero/releases/download/beta-latest/GatoCero-Setup.exe)**.
2. *(Solo si ya tenías una versión abierta)* Haz clic derecho en el ícono de Gato Cero junto al reloj y ciérralo antes de actualizar.
3. Ejecuta el instalador con doble clic. **No pide permisos de Administrador**: queda instalado en tu usuario y activo junto al reloj de Windows.

*(Opcional para estaciones configuradas: si colocas tu archivo `estacion.json` en la misma carpeta que `GatoCero-Setup.exe`, la credencial se cifra automáticamente con la protección nativa de Windows).*

---

## Preguntas Frecuentes (FAQ)

<details>
<summary><strong>¿Gato Cero entra a mis cuentas, navega solo o toca mis pedidos?</strong></summary>

No. Por regla estricta de diseño, Gato Cero jamás navega, recarga páginas ni interactúa con tus portales. Si una plataforma cerró tu sesión, solo enfoca la pestaña que ya tienes abierta para que tú ingreses.
</details>

<details>
<summary><strong>¿Qué información envía a internet cuando hay un problema?</strong></summary>

Únicamente metadatos técnicos y el estado de la conexión. Antes de salir de tu PC, un sanitizador local elimina teléfonos, correos, nombres de clientes y claves. Además, la aplicación de tu PC no guarda secretos de acceso al repositorio de desarrollo.
</details>

<details>
<summary><strong>¿Vuelve lenta la computadora o consume mucha memoria?</strong></summary>

Está diseñado para ser liviano: el servicio de monitoreo funciona en segundo plano sin interfaz pesada, y la ventana visual solo usa recursos mínimos cuando la abres. Si no hay incidencias ni ventanas abiertas, su consumo de procesador en reposo es prácticamente nulo.
</details>

<details>
<summary><strong>¿Necesito contraseña de Administrador para instalarlo?</strong></summary>

No. Se instala íntegramente dentro de tu carpeta de usuario (`%LOCALAPPDATA%\Programs\GatoCero\`), sin modificar el sistema para otros usuarios ni pedir elevación UAC.
</details>

<details>
<summary><strong>Windows muestra una pantalla azul de SmartScreen ("Windows protegió su PC")</strong></summary>

En versiones beta tempranas el instalador aún no cuenta con firma comercial de Microsoft Authenticode. Puedes verificar su procedencia descargándolo únicamente desde la sección oficial de **Releases** de este repositorio y eligiendo *Más información → Ejecutar de todas formas*.
</details>

<details>
<summary><strong>¿Puedo silenciar un conector o avisar que ya cerramos el local?</strong></summary>

Sí. Desde la tarjeta principal (o desde el menú junto al gato) puedes pausar conectores individuales por el resto del día o activar el modo de tienda cerrada para que Gato Cero entre en reposo sin generar alertas innecesarias.
</details>

<details>
<summary><strong>¿Qué pasa si se corta el internet durante la atención?</strong></summary>

Gato Cero cambia al estado sin conexión, resguarda los eventos técnicos en una cola local acotada en tu disco y los sincroniza automáticamente en orden en cuanto vuelve el servicio.
</details>

---

## Documentación modular (equipo técnico y crecimiento)

Si eres desarrollador o mantenedor del proyecto, la documentación técnica vive separada en módulos dentro de [`docs/`](docs/):

- **[Guía técnica y compilación](docs/DEVELOPERS.md)** — arquitectura en detalle, invariantes C1–C9, mapa de paquetes y comandos de build.
- **[Contrato de estados (`States v2`)](docs/STATES_V2.md)** — máquina de estados determinista, copy oficial e histórico de mejoras.
- **[Arquitectura v2 y Hoja de Ruta (`Realms`)](docs/ARQUITECTURA_V2_REALMS.md)** — diseño de crecimiento multi-cliente, latidos por WebSocket Hibernation, catálogo firmado Ed25519, modo Sandbox y Anexo Google Colab.
- **[Manifiesto Gato Cero](docs/MANIFIESTO.md)** — principios rectores del ecosistema.

---

## Licencia

Gato Cero se publica bajo la **[PolyForm Noncommercial License 1.0.0](LICENSE)**. Titular: Visor Perú E.I.R.L.

- Uso sin fines de lucro: permitido según [LICENSE](LICENSE).
- Uso con fines de lucro que la licencia no permita: requiere licencia comercial; ver [LICENCIA-COMERCIAL.md](LICENCIA-COMERCIAL.md) (contacto@visorperu.org).
- Aviso obligatorio: [NOTICE](NOTICE). Contribuciones: [CONTRIBUTING.md](CONTRIBUTING.md) (requiere cesión de derechos). Seguridad: [SECURITY.md](SECURITY.md). Privacidad: [PRIVACIDAD.md](PRIVACIDAD.md).

---

## Acerca de

**Gato Cero** nace bajo una premisa simple: resolver fricciones operativas reales con software ligero, silencioso y sostenible (*"0% fricción, 100% experiencia"*).

### Personas y agentes detrás del proyecto
- **Equipo humano:** **JC**, **Renato** (`@renato97mac`) y **María**.
- **Agentes colaboradores de ingeniería:** **Claude** y **Antigravity (Gemini)**, trabajando bajo reglas de higiene de contexto, contratos explícitos y verificación continua.
- **Soporte felino (`Nivel -1`):** supervisado por el Consejo de Desarrollo Activo (**Panza**, **Morena**, **Henrietta** y **Nikita**) en memoria de la Guardia Histórica (**Beba, Minina, Benito, Huesitos, Moncho, Ariana, Francesco y Nbome**).

### Manifiesto Gato Cero (resumen de principios)
1. **Ecuación Cero (`Ga$to → Gato`):** diseñar con rigor técnico para mantener el ecosistema ligero, limpio y libre de costos innecesarios.
2. **Brújula de la satisfacción:** *"La curiosidad mató al gato, pero la satisfacción lo trajo de vuelta"* — detener la complejidad en cuanto el problema real queda resuelto.
3. **Cómputo invertido y Principio del Mouser:** sanitizar y validar primero en el equipo local; vigilar sin molestar ni tocar portales ajenos.
4. **Higiene y replicabilidad:** mantener cada componente compacto, con limpieza automática y listo para crecer de forma ordenada.

📖 **[Leer la edición puntual del Manifiesto Gato Cero →](docs/MANIFIESTO.md)**
