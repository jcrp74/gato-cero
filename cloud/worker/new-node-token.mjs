#!/usr/bin/env node
/**
 * Crea la clave de una estación en esta PC.
 *   node cloud/worker/new-node-token.mjs caja-1 ejemplo "lun-sab 10:00-22:00; dom 09:00-18:00"
 * La clave va a la estación (GATO_TOKEN o estacion.json); la línea con la huella se agrega al secreto GATO_NODES.
 * El segundo dato es el realm (el CRM al que pertenece la estación). El horario es opcional: si falta, vale el del realm.
 */
import { randomBytes } from "node:crypto";
import { sha256Hex } from "./src/auth.mjs";
import { parseSchedule } from "./src/logic.mjs";
import { REALM_ID_RE } from "./src/realms.mjs";

const [node, realm = "default", hours] = process.argv.slice(2);
if (!node || !REALM_ID_RE.test(realm) || (hours && !parseSchedule(hours))) {
  console.error('Uso: node new-node-token.mjs <estacion> [realm] ["lun-sab 10:00-22:00; dom 09:00-18:00"]');
  process.exit(1);
}
const token = randomBytes(32).toString("base64url");
console.log(`CLAVE (solo para la estación, no la guardes en el repo): ${token}`);
console.log(`ENTRADA para GATO_NODES: ${JSON.stringify({ [await sha256Hex(token)]: { node, realm, ...(hours ? { hours } : {}) } })}`);
