<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { Service, type OperationTask } from "./mygo";
import { errorText, type Connection } from "./feature-api";
const props = defineProps<{
  connection: Connection;
  connected: boolean;
  kinds: string[];
  revision: number;
}>();
const emit = defineEmits<{ completed: []; download: [task: OperationTask] }>();
const rows = ref<OperationTask[]>([]);
const failure = ref("");
const busy = ref("");
const visible = computed(() =>
  rows.value.filter((task) => props.kinds.includes(task.kind)),
);
const kindNames: Record<string, string> = {
  backup: "创建备份",
  download: "下载备份",
  restore: "恢复数据库",
  compact: "手动压缩",
  truncate: "数据清理",
};
const stateNames: Record<string, string> = {
  running: "运行中",
  succeeded: "已完成",
  failed: "失败",
  canceled: "已取消",
  attention: "需检查目标数据库",
  unknown: "服务端状态待确认",
};
let timer: ReturnType<typeof setTimeout> | undefined;
let generation = 0;
let stopped = false;
const reported = new Set<string>();
function size(bytes: number) {
  return bytes >= 1048576
    ? `${(bytes / 1048576).toFixed(1)} MiB`
    : `${Math.round(bytes / 1024)} KiB`;
}
function downloadable(task: OperationTask) {
  return (
    task.kind === "backup" &&
    task.state === "succeeded"
  );
}
async function load() {
  clearTimeout(timer);
  const current = ++generation;
  if (!props.connected) {
    rows.value = [];
    return;
  }
  try {
    const result = await Service.tasks(...props.connection);
    if (current !== generation || stopped) return;
    rows.value = result ?? [];
    failure.value = "";
    let completed = false;
    for (const task of visible.value) {
      if (task.state === "succeeded" && !reported.has(task.id)) {
        reported.add(task.id);
        completed = true;
      }
    }
    if (completed) emit("completed");
  } catch (error) {
    if (current === generation) failure.value = errorText(error);
  } finally {
    if (!stopped && current === generation) timer = setTimeout(load, 1500);
  }
}
async function cancel(task: OperationTask) {
  busy.value = task.id;
  try {
    await Service.cancelTask(...props.connection, task.id);
    await load();
  } catch (error) {
    if (!stopped) failure.value = errorText(error);
  } finally {
    busy.value = "";
  }
}
watch(() => [props.connection, props.connected, props.revision], load, {
  immediate: true,
});
onBeforeUnmount(() => {
  stopped = true;
  generation++;
  clearTimeout(timer);
});
</script>

<template>
  <section class="panel management-list operation-history">
    <div class="result-heading">
      <div>
        <h2>本次会话任务</h2>
        <p>任务在后台执行，切换页面后可继续查看。</p>
      </div>
      <el-button :disabled="!connected" @click="load">刷新</el-button>
    </div>
    <el-alert v-if="failure" :title="failure" type="error" :closable="false" />
    <el-table :data="visible" height="100%" empty-text="本次会话暂无任务">
      <el-table-column label="任务" width="110"
        ><template #default="{ row }">{{
          kindNames[row.kind]
        }}</template></el-table-column
      >
      <el-table-column prop="database" label="数据库" min-width="115" />
      <el-table-column label="状态 / 进度" min-width="165"
        ><template #default="{ row }"
          ><span>{{
            row.phase === "reconnecting" && row.state === "running"
              ? "等待恢复状态查询"
              : row.phase === "restoring" && row.state === "running"
              ? "正在恢复"
              : stateNames[row.state]
          }}</span
          ><el-progress
            v-if="row.state === 'running' && row.total > 0"
            :percentage="
              Math.min(100, Math.floor((row.bytes / row.total) * 100))
            "
            :stroke-width="4"
          /><small v-if="row.total > 0">{{
            row.kind === "backup"
              ? size(row.total)
              : `${size(row.bytes)} / ${size(row.total)}`
          }}</small></template
        ></el-table-column
      >
      <el-table-column label="详情" min-width="200" show-overflow-tooltip
        ><template #default="{ row }">{{
          row.message ||
          row.path ||
          (row.expires
            ? `备份有效至 ${new Date(row.expires).toLocaleString()}`
            : new Date(row.started).toLocaleString())
        }}</template></el-table-column
      >
      <el-table-column label="操作" width="95"
        ><template #default="{ row }"
          ><el-button
            v-if="downloadable(row)"
            link
            type="primary"
            @click="emit('download', row)"
            >下载</el-button
          ><el-button
            v-if="row.state === 'running' && row.can_cancel"
            link
            type="danger"
            :loading="busy === row.id"
            @click="cancel(row)"
            >取消</el-button
          ></template
        ></el-table-column
      >
    </el-table>
  </section>
</template>
