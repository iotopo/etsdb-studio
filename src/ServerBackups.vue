<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { Service, type ServerBackup } from "./mygo";
import { bytesText, errorText, type Connection } from "./feature-api";

const props = defineProps<{
  connection: Connection;
  connected: boolean;
  database: string;
  permitted: boolean;
  active: boolean;
  revision: number;
  downloading: boolean;
}>();
const emit = defineEmits<{ download: [backup: ServerBackup] }>();
const rows = ref<ServerBackup[]>([]);
const failure = ref("");
const loading = ref(false);
const ready = computed(() =>
  props.active && props.connected && !!props.database && props.permitted,
);
const emptyText = computed(() => {
  if (!props.connected) return "请先连接 ETSDB 实例";
  if (!props.database) return "请选择用户数据库";
  if (!props.permitted) return "当前凭据无备份访问权限";
  return "当前数据库暂无未过期的备份";
});
const errorNames: Record<string, string> = {
  backup_interrupted: "服务重启中断了备份，请重新创建",
  backup_file_unavailable: "备份文件已丢失或损坏，请重新创建",
  backup_metadata_failed: "备份状态保存失败，请重新创建",
  backup_scratch_limit: "备份临时空间达到限制",
};
const stateNames: Record<string, string> = {
  running: "备份中", succeeded: "已完成", failed: "失败",
};
let generation = 0;
let stopped = false;
let timer: ReturnType<typeof setTimeout> | undefined;

function timeText(value: string) {
  return value ? new Date(value).toLocaleString() : "—";
}

async function load() {
  clearTimeout(timer);
  const current = ++generation;
  if (!ready.value) {
    rows.value = [];
    failure.value = "";
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const result = await Service.backups(...props.connection, props.database);
    if (current !== generation || stopped) return;
    rows.value = result ?? [];
    failure.value = "";
  } catch (error) {
    if (current !== generation || stopped) return;
    const message = errorText(error);
    failure.value = /HTTP 404\b.*endpoint not found/i.test(message)
      ? "实例暂未提供备份列表接口，请更新 ETSDB 服务端。"
      : message;
  } finally {
    if (current === generation && !stopped) {
      loading.value = false;
      if (ready.value) timer = setTimeout(load, 5000);
    }
  }
}

watch(
  () => [...props.connection, props.connected, props.database, props.permitted, props.active],
  () => {
    rows.value = [];
    void load();
  },
  { immediate: true },
);
watch(() => props.revision, () => { void load(); });
onBeforeUnmount(() => {
  stopped = true;
  generation++;
  clearTimeout(timer);
});
</script>

<template>
  <section class="panel management-list server-backups">
    <div class="result-heading">
      <p>备份保存在实例服务器上，到期后自动清理。</p>
      <el-button :disabled="!ready" :loading="loading" @click="load">刷新</el-button>
    </div>
    <el-alert v-if="failure" :title="failure" type="error" :closable="false" />
    <el-table :data="rows" height="100%" :empty-text="loading ? '正在读取备份…' : emptyText" row-key="id">
      <el-table-column label="创建时间" min-width="175">
        <template #default="{ row }">
          <span :title="`备份 ID：${row.id}`">{{ timeText(row.created_at) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="类型" min-width="150">
        <template #default="{ row }">
          {{ row.kind === 'incremental' ? '增量备份' : '全量备份' }}
          <small v-if="row.base_backup_id" class="backup-base" :title="`前序备份 ID：${row.base_backup_id}`">前序 {{ row.base_backup_id }}</small>
          <small v-else-if="row.chainable">可作为增量基线</small>
        </template>
      </el-table-column>
      <el-table-column label="状态" min-width="170">
        <template #default="{ row }">
          <el-tag :type="row.state === 'failed' ? 'danger' : row.state === 'running' ? 'primary' : 'success'" effect="plain">
            {{ stateNames[row.state] || row.state }}
          </el-tag>
          <small v-if="row.error_code">{{ errorNames[row.error_code] || row.error_code }}</small>
        </template>
      </el-table-column>
      <el-table-column label="文件大小" width="110" align="right">
        <template #default="{ row }">{{ row.state === 'succeeded' ? bytesText(row.size_bytes) : '—' }}</template>
      </el-table-column>
      <el-table-column label="到期时间" min-width="175">
        <template #default="{ row }">{{ timeText(row.expires_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="80" fixed="right">
        <template #default="{ row }">
          <el-tooltip v-if="row.state === 'succeeded'" :disabled="row.kind !== 'incremental'" content="恢复时须同时选择全量基线及全部前序增量文件，并按顺序排列。">
            <el-button link type="primary" :disabled="downloading || !ready" @click="emit('download', row)">下载</el-button>
          </el-tooltip>
          <span v-else class="management-muted">—</span>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>
