import { onBeforeUnmount, ref, watch } from "vue";
import { Service, type Database } from "./mygo";
import { bytesText, monitoringError, type Connection } from "./feature-api";

type StorageUsage =
  | { state: "loading" | "waiting" }
  | { state: "ready"; bytes: number; observedAt?: string }
  | { state: "error"; error: string };

const estimateHint =
  "按磁盘数据归属估算，受未刷盘数据和共享存储影响。服务端约每 60 秒更新一次。";

export function storageText(usage: StorageUsage | undefined) {
  if (usage?.state === "loading") return "加载中…";
  if (usage?.state === "waiting") return "待采集";
  return usage?.state === "ready" ? bytesText(usage.bytes) : "—";
}

export function storageHint(usage: StorageUsage | undefined) {
  if (usage?.state === "error") return usage.error;
  if (usage?.state === "loading") return "正在读取存储统计。";
  if (usage?.state === "waiting") return "服务端尚未完成容量采集，请稍后刷新。";
  if (usage?.state !== "ready") return "连接实例后可读取存储统计。";
  const observed = usage.observedAt
    ? new Date(usage.observedAt).toLocaleString()
    : "未知";
  return `采集时间 ${observed}。${estimateHint}`;
}

export function useDatabaseStorage(
  connection: () => Connection,
  connected: () => boolean,
  databases: () => Database[],
  selectedName: () => string,
) {
  const storage = ref<Record<number, StorageUsage>>({});
  type Request = {
    database: Database;
    connection: Connection;
    generation: number;
  };
  let queue: Request[] = [];
  let generation = 0;
  let active = 0;

  function pump() {
    while (active < 4 && queue.length > 0) {
      const request = queue.shift()!;
      active++;
      void load(request);
    }
  }

  async function load(request: Request) {
    try {
      const result = await Service.databaseStats(
        ...request.connection,
        request.database.name,
      );
      if (request.generation !== generation) return;
      const value = result.storage as Record<string, unknown> | undefined;
      if (!value || typeof value.valid !== "boolean")
        throw new Error("存储统计格式无效，请稍后刷新。");
      if (!value.valid) {
        storage.value[request.database.id] = { state: "waiting" };
        return;
      }
      const bytes = value.estimated_storage_bytes;
      if (typeof bytes !== "number" || !Number.isFinite(bytes) || bytes < 0) {
        throw new Error("存储统计数值无效，请稍后刷新。");
      }
      const observedAt =
        typeof value.observed_at === "string" &&
        Number.isFinite(Date.parse(value.observed_at))
          ? value.observed_at
          : undefined;
      storage.value[request.database.id] = {
        state: "ready",
        bytes,
        observedAt,
      };
    } catch (error) {
      if (request.generation === generation) {
        storage.value[request.database.id] = {
          state: "error",
          error: monitoringError(error, "数据库存储统计"),
        };
      }
    } finally {
      active--;
      pump();
    }
  }

  watch(
    () => [connection(), connected(), databases()] as const,
    () => {
      generation++;
      queue = [];
      storage.value = {};
      if (!connected()) return;
      const snapshot = [...connection()] as Connection;
      const ordered = [...databases()].sort(
        (a, b) =>
          Number(b.name === selectedName()) - Number(a.name === selectedName()),
      );
      for (const database of ordered) {
        storage.value[database.id] = { state: "loading" };
        queue.push({ database, connection: snapshot, generation });
      }
      pump();
    },
    { immediate: true },
  );

  watch(selectedName, (name) => {
    const index = queue.findIndex((item) => item.database.name === name);
    if (index > 0) queue.unshift(...queue.splice(index, 1));
  });

  onBeforeUnmount(() => {
    generation++;
    queue = [];
  });
  return storage;
}
