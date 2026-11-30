/**
 * Gato Cero — almacenamiento particionado para `SupportHubDO`.
 *
 * En Cloudflare Durable Objects cada valor KV (`ctx.storage.put`) tiene un límite duro de
 * 131 072 bytes (128 KiB). Particionar en `hub:meta`, `hub:rec:<n>` y `hub:job:<id>` evita
 * que la acumulación de issues o trabajos con esqueletos JSON supere ese techo.
 */

const META_KEY = "hub:meta";
const REC_PREFIX = "hub:rec:";
const JOB_PREFIX = "hub:job:";
const LEGACY_KEY = "support_hub_state_v1";

export async function loadPartitionedHubState(storage) {
  const meta = await storage.get(META_KEY);
  if (!meta) {
    const legacy = await storage.get(LEGACY_KEY);
    return legacy ?? null;
  }

  const recordIds = Array.isArray(meta.recordIds) ? meta.recordIds : [];
  const jobIds = Array.isArray(meta.jobIds) ? meta.jobIds : [];

  const recEntries = await Promise.all(
    recordIds.map(async (id) => [id, await storage.get(`${REC_PREFIX}${id}`)])
  );
  const records = {};
  for (const [id, rec] of recEntries) {
    if (rec && typeof rec === "object") {
      records[id] = rec;
    }
  }

  const loadedJobs = await Promise.all(
    jobIds.map((id) => storage.get(`${JOB_PREFIX}${id}`))
  );
  const jobs = loadedJobs
    .filter((j) => j && typeof j === "object")
    .sort((a, b) => Number(a.id || 0) - Number(b.id || 0));

  return {
    records,
    jobs,
    created: Array.isArray(meta.created) ? meta.created : [],
    deliveries: Array.isArray(meta.deliveries) ? meta.deliveries : [],
    lastSyncAt: meta.lastSyncAt ?? null,
    lastError: meta.lastError ?? null,
    seq: Number(meta.seq || 0),
  };
}

export async function savePartitionedHubState(storage, state) {
  const prevMeta = (await storage.get(META_KEY)) || { recordIds: [], jobIds: [] };
  const recordIds = Object.keys(state.records || {});
  const jobIds = (state.jobs || []).map((j) => String(j.id));

  await Promise.all([
    ...recordIds.map((id) => storage.put(`${REC_PREFIX}${id}`, state.records[id])),
    ...(state.jobs || []).map((job) => storage.put(`${JOB_PREFIX}${job.id}`, job)),
  ]);

  const currentRecSet = new Set(recordIds.map(String));
  const currentJobSet = new Set(jobIds);
  const staleDeletes = [];
  for (const oldRecId of prevMeta.recordIds || []) {
    if (!currentRecSet.has(String(oldRecId))) {
      staleDeletes.push(storage.delete(`${REC_PREFIX}${oldRecId}`));
    }
  }
  for (const oldJobId of prevMeta.jobIds || []) {
    if (!currentJobSet.has(String(oldJobId))) {
      staleDeletes.push(storage.delete(`${JOB_PREFIX}${oldJobId}`));
    }
  }
  staleDeletes.push(storage.delete(LEGACY_KEY));
  await Promise.all(staleDeletes);

  await storage.put(META_KEY, {
    created: state.created || [],
    deliveries: state.deliveries || [],
    lastSyncAt: state.lastSyncAt ?? null,
    lastError: state.lastError ?? null,
    seq: Number(state.seq || 0),
    recordIds,
    jobIds,
  });
}
