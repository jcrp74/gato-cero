#!/usr/bin/env node
/**
 * Compatibility entrypoint forwarding to `local-server.mjs`.
 */
import { createLocalWorkerServer } from "./local-server.mjs";

const app = createLocalWorkerServer();
app.listen().catch((err) => {
  console.error("[gato-worker] Failed to start:", err);
  process.exit(1);
});

const shutdown = async () => {
  await app.close();
  process.exit(0);
};
process.on("SIGINT", shutdown);
process.on("SIGTERM", shutdown);
