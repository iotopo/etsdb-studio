<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { Service, type MonitoringConfig, type QuerySeries } from "./mygo";
import { monitoringError, type Connection } from "./feature-api";

const props = defineProps<{ connection: Connection; connected: boolean }>();
defineEmits<{ connect: [] }>();

type Operation = { requests_total?: number; errors_total?: number; active?: number };
const stats = ref<Record<string, unknown>>();
const config = ref<MonitoringConfig>();
const statsError = ref("");
const configError = ref("");
const historyError = ref("");
const loading = ref(false);
const loadingHistory = ref(false);
const historyLoaded = ref(false);
const historyLimit = 5000;
const historyTruncated = ref(false);
const samples = ref<{ time: number; bytes: number }[]>([]);
const hours = ref(1);
const rangeEnd = ref(Date.now());
let snapshotRequest = 0;
let historyRequest = 0;

const operations = computed(() => Object.entries((stats.value?.operations ?? {}) as Record<string, Operation>)
  .map(([name, item]) => ({ name, requests: item.requests_total ?? 0, errors: item.errors_total ?? 0, active: item.active ?? 0 }))
  .sort((a, b) => b.requests - a.requests));
const requests = computed(() => operations.value.reduce((total, item) => total + item.requests, 0));
const errors = computed(() => operations.value.reduce((total, item) => total + item.errors, 0));
const storage = computed(() => {
  const lsm = stats.value?.lsm_bytes;
  const vlog = stats.value?.value_log_bytes;
  return typeof lsm === "number" && typeof vlog === "number" ? lsm + vlog : undefined;
});
const snapshotTime = computed(() => typeof stats.value?.snapshot_at === "string"
  ? new Date(stats.value.snapshot_at).toLocaleString() : "—");
const firstTime = computed(() => rangeEnd.value - hours.value * 3_600_000);
const chartMax = computed(() => Math.max(1, ...samples.value.map((sample) => sample.bytes)));
const points = computed(() => samples.value.map(({ time, bytes }) => ({
  x: 28 + Math.max(0, Math.min(1, (time - firstTime.value) / (rangeEnd.value - firstTime.value))) * 744,
  y: 170 - bytes / chartMax.value * 148,
})));
const chartPath = computed(() => points.value.map(({ x, y }, index) => `${index ? "L" : "M"}${x.toFixed(1)},${y.toFixed(1)}`).join(" "));
const lastPoint = computed(() => points.value.at(-1));

function bytesText(bytes: number | undefined) {
  if (bytes === undefined) return "—";
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GiB`;
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${bytes} B`;
}

function parseSamples(series: QuerySeries[]) {
  return series.flatMap((item) => {
    const time = item.columns.indexOf("time");
    const lsm = item.columns.indexOf("lsm_bytes");
    const vlog = item.columns.indexOf("value_log_bytes");
    const valid = item.columns.indexOf("valid");
    return item.values.flatMap((row) => {
      const timestamp = typeof row[time] === "string" ? Date.parse(row[time]) : NaN;
      const bytes = row[lsm] == null || row[vlog] == null ? NaN : Number(row[lsm]) + Number(row[vlog]);
      return row[valid] === true && Number.isFinite(timestamp) && Number.isFinite(bytes) && bytes >= 0 ? [{ time: timestamp, bytes }] : [];
    });
  }).sort((a, b) => a.time - b.time);
}

async function loadSnapshot() {
  const request = ++snapshotRequest;
  const connection = props.connection;
  statsError.value = "";
  configError.value = "";
  loading.value = true;
  const [snapshot, monitoring] = await Promise.allSettled([Service.stats(...connection), Service.monitoring(...connection)]);
  if (request !== snapshotRequest) return;
  stats.value = snapshot.status === "fulfilled" ? snapshot.value : undefined;
  config.value = monitoring.status === "fulfilled" ? monitoring.value : undefined;
  if (snapshot.status === "rejected") statsError.value = monitoringError(snapshot.reason, "实例统计接口");
  if (monitoring.status === "rejected") configError.value = monitoringError(monitoring.reason, "采集配置接口");
  loading.value = false;
}

async function loadHistory() {
  const request = ++historyRequest;
  const end = Date.now();
  const start = end - hours.value * 3_600_000;
  rangeEnd.value = end;
  samples.value = [];
  historyError.value = "";
  historyLoaded.value = false;
  historyTruncated.value = false;
  loadingHistory.value = true;
  try {
    const result = await Service.query(...props.connection, "_internal", {
      table: "store",
      fields: ["lsm_bytes", "value_log_bytes", "valid"].map((name) => ({ name })),
      since: new Date(start).toISOString(),
      until: new Date(end).toISOString(),
      limit: historyLimit,
      reverse: true,
    });
    if (request !== historyRequest) return;
    const series = result.series ?? [];
    samples.value = parseSamples(series);
    historyTruncated.value = series.reduce((count, item) => count + item.values.length, 0) >= historyLimit;
    historyLoaded.value = true;
  } catch (error) {
    if (request === historyRequest) historyError.value = monitoringError(error, "监控历史");
  } finally {
    if (request === historyRequest) loadingHistory.value = false;
  }
}

function refresh() {
  if (!props.connected) return;
  void loadSnapshot();
  void loadHistory();
}

watch(() => [props.connected, props.connection] as const, () => {
  snapshotRequest++;
  historyRequest++;
  stats.value = undefined;
  config.value = undefined;
  samples.value = [];
  loading.value = false;
  loadingHistory.value = false;
  refresh();
}, { immediate: true });
watch(hours, () => { if (props.connected) void loadHistory(); });
onBeforeUnmount(() => { snapshotRequest++; historyRequest++; });
</script>

<template>
  <section class="page-content feature-page monitoring-page">
    <div class="page-heading">
      <div><h1>监控分析</h1><p>查看实例统计与存储占用趋势。</p></div>
      <el-button v-if="connected" :loading="loading || loadingHistory" @click="refresh">刷新</el-button>
      <el-button v-else @click="$emit('connect')">配置连接</el-button>
    </div>
    <el-alert v-if="!connected" title="连接 ETSDB 实例后可查看监控数据。" type="info" :closable="false" show-icon />
    <template v-else>
      <el-alert v-if="statsError" :title="statsError" type="warning" :closable="false" show-icon />
      <div class="monitor-metrics" v-loading="loading">
        <article class="panel monitor-metric"><span>累计请求</span><strong>{{ stats ? requests.toLocaleString() : "—" }}</strong><small>当前服务进程</small></article>
        <article class="panel monitor-metric"><span>累计错误</span><strong>{{ stats ? errors.toLocaleString() : "—" }}</strong><small>当前服务进程</small></article>
        <article class="panel monitor-metric"><span>存储占用</span><strong>{{ bytesText(storage) }}</strong><small>LSM + Value Log</small></article>
        <article class="panel monitor-metric"><span>历史采样</span><strong>{{ config ? config.enabled ? "已开启" : "已关闭" : "未知" }}</strong><small>{{ config ? `间隔 ${config.interval} · 保留 ${config.retention}` : configError || "读取采集配置" }}</small></article>
      </div>
      <section class="panel feature-panel history-panel" v-loading="loadingHistory">
        <div class="result-heading">
          <div><h2>存储占用趋势</h2><p>LSM + Value Log · {{ samples.length.toLocaleString() }} 个有效样本<span v-if="historyTruncated"> · 已达查询条数上限</span></p></div>
          <el-select v-model="hours" aria-label="趋势时间范围" class="range-select">
            <el-option :value="1" label="最近 1 小时" />
            <el-option :value="6" label="最近 6 小时" />
          </el-select>
        </div>
        <el-alert v-if="historyError" :title="historyError" type="warning" :closable="false" show-icon />
        <div v-else-if="samples.length" class="history-chart">
          <div class="chart-axis"><span>{{ bytesText(chartMax) }}</span><span>0 B</span></div>
          <div class="chart-body">
            <svg viewBox="0 0 800 190" preserveAspectRatio="none" role="img" aria-label="存储占用随时间变化的折线">
              <path d="M28 22H772M28 96H772M28 170H772" class="chart-grid" />
              <path :d="chartPath" class="chart-line" />
              <circle v-if="lastPoint" :cx="lastPoint.x" :cy="lastPoint.y" r="4" class="chart-dot" />
            </svg>
            <div class="chart-times"><span>{{ new Date(firstTime).toLocaleTimeString() }}</span><span>{{ new Date(rangeEnd).toLocaleTimeString() }}</span></div>
          </div>
        </div>
        <p v-else class="feature-empty">{{ historyLoaded ? (config?.enabled === false ? "历史采样已关闭，此时间段没有可用样本。" : "此时间段没有可用的存储采样。") : "正在读取监控历史…" }}</p>
      </section>
      <section class="panel feature-panel operations-panel">
        <div class="result-heading"><div><h2>操作统计</h2><p>快照时间 {{ snapshotTime }}</p></div></div>
        <el-table :data="operations" height="100%" class="database-table" empty-text="暂无操作统计">
          <el-table-column prop="name" label="操作" min-width="160" />
          <el-table-column prop="requests" label="累计请求" width="120" align="right" />
          <el-table-column prop="errors" label="累计错误" width="120" align="right" />
          <el-table-column prop="active" label="进行中" width="100" align="right" />
        </el-table>
      </section>
    </template>
  </section>
</template>
