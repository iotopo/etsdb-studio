<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { Service, type Database } from "./mygo";
import { errorText, type Connection } from "./feature-api";
import { usePermissions } from "./use-permissions";
import OperationHistory from "./OperationHistory.vue";

const props = defineProps<{
  connection: Connection;
  connected: boolean;
  databases: Database[];
}>();
const database = ref("");
const available = computed(() =>
  props.databases.filter((db) => !db.system && db.state === "active"),
);
const { can, error: permissionError } = usePermissions(
  () => props.connection,
  () => props.connected && !!database.value,
  () => database.value,
);
const revision = ref(0);
let scope = 0;
onBeforeUnmount(() => {
  scope++;
});
const submitting = ref(false);
const failure = ref("");
const clearDialog = ref(false);
const allTables = ref(true);
const tableText = ref("");
const since = ref("");
const until = ref("");
const confirmation = ref("");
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
    clearDialog.value = false;
    failure.value = "";
  },
);
watch(database, () => {
  confirmation.value = "";
  tableText.value = "";
  since.value = "";
  until.value = "";
  allTables.value = true;
});

async function compact() {
  if (submitting.value || !can("maintenance.compact")) return;
  const selected = database.value;
  const connection = [...props.connection] as Connection;
  try {
    await ElMessageBox.confirm(
      `对「${selected}」执行手动压缩？操作期间可能增加磁盘 I/O。`,
      "手动压缩",
      { confirmButtonText: "开始压缩", cancelButtonText: "取消" },
    );
  } catch {
    return;
  }
  if (
    connection.some((value, index) => value !== props.connection[index]) ||
    selected !== database.value
  )
    return;
  const current = scope;
  submitting.value = true;
  failure.value = "";
  try {
    await Service.startCompaction(...connection, selected);
    if (current !== scope) return;
    revision.value++;
    ElMessage.success("压缩任务已提交");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    submitting.value = false;
  }
}

async function truncate() {
  if (
    submitting.value ||
    !props.connected ||
    confirmation.value !== database.value
  )
    return;
  if (allTables.value && !can("maintenance.truncate")) return;
  const tables = [
    ...new Set(
      tableText.value
        .split(/[,，\n]/)
        .map((name) => name.trim())
        .filter(Boolean),
    ),
  ];
  if (!allTables.value && !tables.length) {
    failure.value = "请输入至少一个数据表名称";
    return;
  }
  if (
    since.value &&
    until.value &&
    Date.parse(since.value) >= Date.parse(until.value)
  ) {
    failure.value = "开始时间须早于结束时间";
    return;
  }
  const current = scope;
  const connection = [...props.connection] as Connection;
  const selected = database.value;
  submitting.value = true;
  failure.value = "";
  try {
    if (!allTables.value) {
      const permissions = await Promise.all(
        tables.map((table) =>
          Service.permissions(...connection, selected, table),
        ),
      );
      if (current !== scope) return;
      const denied = tables.filter(
        (_, index) => !permissions[index]?.includes("maintenance.truncate"),
      );
      if (denied.length)
        throw new Error(`当前凭据无权清理数据表 ${denied.join("、")}`);
    }
    await Service.startTruncate(
      ...connection,
      selected,
      allTables.value ? [] : tables,
      allTables.value,
      since.value,
      until.value,
    );
    if (current !== scope) return;
    revision.value++;
    clearDialog.value = false;
    ElMessage.success("数据清理任务已提交");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <section class="page-content management-page">
    <div class="page-heading">
      <div>
        <h1>维护任务</h1>
        <p>执行数据库压缩、按表和时间范围清理数据。</p>
      </div>
    </div>
    <el-alert
      v-if="!connected"
      title="连接 ETSDB 实例后可执行维护任务。"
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
        :disabled="!can('maintenance.compact') || !database"
        @click="compact"
        >手动压缩</el-button
      ><el-button
        type="danger"
        plain
        :disabled="submitting || !database || !connected"
        @click="
          clearDialog = true;
          confirmation = '';
          failure = '';
        "
        >清理数据</el-button
      >
    </section>
    <OperationHistory
      :connection="connection"
      :connected="connected"
      :kinds="['compact', 'truncate']"
      :revision="revision"
    />
    <el-dialog
      v-model="clearDialog"
      title="清理数据库数据"
      width="540px"
      align-center
      :close-on-click-modal="!submitting"
      :close-on-press-escape="!submitting"
      :show-close="!submitting"
    >
      <el-alert
        title="清理将永久删除所选范围内的数据，请先确认备份。"
        type="warning"
        :closable="false"
        show-icon
      />
      <el-form
        label-position="top"
        class="management-dialog-form"
        :disabled="submitting"
        @submit.prevent="truncate"
      >
        <el-form-item label="数据表范围"
          ><el-segmented
            v-model="allTables"
            :options="[
              { label: '全部数据表', value: true },
              { label: '指定数据表', value: false },
            ]"
        /></el-form-item>
        <el-form-item v-if="!allTables" label="数据表名称"
          ><el-input
            v-model="tableText"
            type="textarea"
            :rows="2"
            placeholder="多个名称用逗号或换行分隔"
        /></el-form-item>
        <el-alert
          v-if="allTables && !can('maintenance.truncate')"
          title="当前凭据没有整库清理权限，可选择已授权的指定数据表。"
          type="info"
          :closable="false"
        />
        <div class="form-grid">
          <el-form-item label="开始时间（包含，可留空）"
            ><el-date-picker
              v-model="since"
              type="datetime"
              value-format="YYYY-MM-DDTHH:mm:ssZ"
              placeholder="不限制起始时间" /></el-form-item
          ><el-form-item label="结束时间（不包含，可留空）"
            ><el-date-picker
              v-model="until"
              type="datetime"
              value-format="YYYY-MM-DDTHH:mm:ssZ"
              placeholder="不限制结束时间"
          /></el-form-item>
        </div>
        <el-form-item :label="`输入数据库名称「${database}」确认`"
          ><el-input v-model="confirmation" autocomplete="off"
        /></el-form-item>
        <el-alert
          v-if="failure"
          :title="failure"
          type="error"
          :closable="false"
        />
      </el-form>
      <template #footer
        ><el-button :disabled="submitting" @click="clearDialog = false"
          >取消</el-button
        ><el-button
          type="danger"
          :disabled="
            confirmation !== database ||
            (allTables && !can('maintenance.truncate'))
          "
          :loading="submitting"
          @click="truncate"
          >确认清理</el-button
        ></template
      >
    </el-dialog>
  </section>
</template>
