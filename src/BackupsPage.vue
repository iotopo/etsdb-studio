<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { Service, type Database, type OperationTask, type ServerBackup } from "./mygo";
import { errorText, type Connection } from "./feature-api";
import { usePermissions } from "./use-permissions";
import OperationHistory from "./OperationHistory.vue";
import ServerBackups from "./ServerBackups.vue";

const props = defineProps<{
  connection: Connection;
  connected: boolean;
  databases: Database[];
}>();
const emit = defineEmits<{ refresh: [] }>();
const database = ref("");
const available = computed(() =>
  props.databases.filter((db) => !db.system && db.state === "active"),
);
const target = ref("");
const files = ref<string[]>([]);
const confirmation = ref("");
const restoreDialog = ref(false);
const submitting = ref(false);
const failure = ref("");
const revision = ref(0);
const activeTab = ref("server");
let scope = 0;
onBeforeUnmount(() => {
  scope++;
});
const { can, error: permissionError } = usePermissions(
  () => props.connection,
  () => props.connected && !!database.value,
  () => database.value,
);
const restorePermissions = usePermissions(
  () => props.connection,
  () => props.connected && !!target.value.trim(),
  () => target.value.trim(),
);
const targetExists = computed(() =>
  props.databases.some((db) => db.name === target.value.trim()),
);
watch(
  available,
  () => {
    if (!available.value.some((db) => db.name === database.value))
      database.value = available.value[0]?.name ?? "";
  },
  { immediate: true },
);
watch(
  () => [props.connection, props.connected],
  () => {
    scope++;
    restoreDialog.value = false;
    failure.value = "";
  },
);
async function backup() {
  if (submitting.value || !can("database.backup")) return;
  const current = scope;
  submitting.value = true;
  failure.value = "";
  try {
    await Service.startBackup(...props.connection, database.value);
    if (current !== scope) return;
    revision.value++;
    activeTab.value = "transfers";
    ElMessage.success("备份任务已提交");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    submitting.value = false;
  }
}
async function selectFile() {
  const current = scope;
  try {
    const selected = await Service.selectRestoreFiles();
    if (current === scope && restoreDialog.value) files.value = [...new Set([...files.value, ...(selected ?? [])])];
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  }
}
function moveFile(index: number, delta: number) {
  const other = index + delta;
  if (other < 0 || other >= files.value.length) return;
  [files.value[index], files.value[other]] = [files.value[other]!, files.value[index]!];
}
async function restore() {
  const name = target.value.trim();
  if (
    submitting.value ||
    !restorePermissions.can("database.restore") ||
    targetExists.value ||
    name !== confirmation.value ||
    !files.value.length
  )
    return;
  const current = scope;
  submitting.value = true;
  failure.value = "";
  try {
    await Service.startRestoreFiles(...props.connection, name, files.value);
    if (current !== scope) return;
    revision.value++;
    restoreDialog.value = false;
    activeTab.value = "transfers";
    ElMessage.success("恢复任务已提交");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    submitting.value = false;
  }
}
async function download(task: Pick<ServerBackup, "database" | "id">) {
  if (submitting.value || !props.connected) return;
  const current = scope;
  submitting.value = true;
  failure.value = "";
  try {
    const id = await Service.downloadBackup(
      ...props.connection,
      task.database,
      task.id,
    );
    if (current !== scope) return;
    if (id) {
      revision.value++;
      activeTab.value = "transfers";
    }
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    submitting.value = false;
  }
}
async function downloadServer(task: ServerBackup) {
  if (task.kind === "incremental") {
    const current = scope;
    try {
      await ElMessageBox.confirm(
        `此文件为增量备份，前序备份 ID 为 ${task.base_backup_id || '未知'}。恢复时需要全量基线及全部前序增量文件。请将这些文件一并下载，并在恢复窗口中按备份顺序排列。`,
        "下载增量备份",
        { confirmButtonText: "下载此文件", cancelButtonText: "取消" },
      );
    } catch { return; }
    if (current !== scope) return;
  }
  await download(task);
}
function downloadSession(task: OperationTask) {
  return download({ database: task.database, id: task.remote_id });
}
</script>

<template>
  <section class="page-content management-page">
    <div class="page-heading">
      <div>
        <h1>备份与恢复</h1>
        <p>创建全量备份、下载备份文件，或恢复到新的数据库。</p>
      </div>
    </div>
    <el-alert
      v-if="!connected"
      title="连接 ETSDB 实例后可管理备份。"
      type="info"
      :closable="false"
    />
    <el-alert
      v-if="failure || permissionError"
      :title="failure || permissionError"
      type="error"
      :closable="false"
    />
    <section class="panel management-toolbar">
      <label>数据库</label
      ><el-select
        v-model="database"
        filterable
        placeholder="选择用户数据库"
        :disabled="submitting"
        ><el-option
          v-for="db in available"
          :key="db.name"
          :value="db.name"
          :label="db.name" /></el-select
      ><el-button
        type="primary"
        :loading="submitting"
        :disabled="!database || !can('database.backup')"
        @click="backup"
        >创建全量备份</el-button
      ><el-button
        :disabled="!connected || submitting"
        @click="
          restoreDialog = true;
          target = '';
          files = [];
          confirmation = '';
          failure = '';
        "
        >从文件恢复</el-button
      >
    </section>
    <el-tabs v-model="activeTab" class="backup-tabs">
      <el-tab-pane label="服务器备份" name="server">
        <ServerBackups
          :connection="connection"
          :connected="connected"
          :database="database"
          :permitted="can('database.backup')"
          :active="activeTab === 'server'"
          :revision="revision"
          :downloading="submitting"
          @download="downloadServer"
        />
      </el-tab-pane>
      <el-tab-pane label="本次会话任务" name="transfers">
        <OperationHistory
          :connection="connection"
          :connected="connected"
          :kinds="['backup', 'download', 'restore']"
          :revision="revision"
          @completed="emit('refresh')"
          @download="downloadSession"
        />
      </el-tab-pane>
    </el-tabs>
    <el-dialog
      v-model="restoreDialog"
      title="从备份文件恢复"
      width="580px"
      align-center
      :close-on-click-modal="!submitting"
      :close-on-press-escape="!submitting"
      :show-close="!submitting"
    >
      <el-form
        label-position="top"
        :disabled="submitting"
        @submit.prevent="restore"
      >
        <el-form-item label="备份文件（按恢复顺序排列）">
          <el-button @click="selectFile">添加备份文件</el-button>
          <small class="management-muted restore-file-help">首个文件须为全量备份，其后按顺序添加全部增量文件。恢复到全量备份时只需选择一个文件。</small>
          <ol v-if="files.length" class="restore-files">
            <li v-for="(path, index) in files" :key="path">
              <span :title="path">{{ path.split(/[\\/]/).at(-1) }}</span>
              <el-button text :disabled="index === 0" :aria-label="`上移 ${path.split(/[\\/]/).at(-1)}`" @click="moveFile(index, -1)">上移</el-button>
              <el-button text :disabled="index === files.length - 1" :aria-label="`下移 ${path.split(/[\\/]/).at(-1)}`" @click="moveFile(index, 1)">下移</el-button>
              <el-button text type="danger" :aria-label="`移除 ${path.split(/[\\/]/).at(-1)}`" @click="files.splice(index, 1)">移除</el-button>
            </li>
          </ol>
        </el-form-item>
        <el-form-item label="目标数据库名称"
          ><el-input
            v-model="target"
            placeholder="输入新的数据库名称"
            maxlength="128"
          /><small class="management-muted"
            >恢复将创建新数据库。</small
          ></el-form-item
        >
        <el-alert
          v-if="targetExists"
          title="目标数据库已存在，请使用新名称。"
          type="warning"
          :closable="false"
        />
        <el-form-item label="再次输入目标名称确认"
          ><el-input v-model="confirmation" autocomplete="off"
        /></el-form-item>
        <el-alert
          v-if="failure || restorePermissions.error.value"
          :title="failure || restorePermissions.error.value"
          type="error"
          :closable="false"
        />
      </el-form>
      <template #footer
        ><el-button :disabled="submitting" @click="restoreDialog = false"
          >取消</el-button
        ><el-button
          type="primary"
          :loading="submitting"
          :disabled="
            !target.trim() ||
            targetExists ||
            target.trim() !== confirmation ||
            !files.length ||
            !restorePermissions.can('database.restore')
          "
          @click="restore"
          >开始恢复</el-button
        ></template
      >
    </el-dialog>
  </section>
</template>
