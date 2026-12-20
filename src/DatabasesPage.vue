<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ElMessage, ElMessageBox, type TableInstance } from "element-plus";
import { Service, type Database, type TableField } from "./mygo";
import { errorText, type Connection } from "./feature-api";
import { databaseDuration, durationUnits } from "./database-form";
import { usePermissions } from "./use-permissions";
import {
  storageHint,
  storageText,
  useDatabaseStorage,
} from "./use-database-storage";

const props = defineProps<{
  connection: Connection;
  connected: boolean;
  databases: Database[];
  busy: boolean;
}>();
const emit = defineEmits<{ create: []; refresh: [] }>();
const search = ref("");
const route = useRoute();
const router = useRouter();
const databaseName = computed(() => String(route.params.database ?? ""));
const tableName = computed(() => String(route.params.table ?? ""));
const selected = computed(() =>
  props.databases.find((db) => db.name === databaseName.value),
);
const databaseTable = ref<TableInstance>();
const dataTable = ref<TableInstance>();
const configDialog = ref(false);
let listScrollTop = 0;
let tableScrollTop = 0;
let tablesLoaded = false;
let loadedTableSearch = "";
const tables = ref<string[]>([]);
const tableSearch = ref("");
const next = ref("");
const cursors = ref<string[]>([""]);
const page = ref(0);
const loading = ref(false);
const changing = ref(false);
const failure = ref("");
const fields = ref<TableField[]>([]);
const retention = ref("0");
const retentionValue = ref<number | undefined>(7);
const retentionUnit = ref("d");
let request = 0;
let scope = 0;
const storage = useDatabaseStorage(
  () => props.connection,
  () => props.connected,
  () => props.databases,
  () => databaseName.value,
);
const storageSort = ref<"ascending" | "descending" | null>(null);
const selectedStorage = computed(() =>
  selected.value ? storage.value[selected.value.id] : undefined,
);
const storageTime = computed(() => {
  const usage = selectedStorage.value;
  return usage?.state === "ready" && usage.observedAt
    ? new Date(usage.observedAt).toLocaleTimeString()
    : "";
});
const rows = computed(() => {
  const filtered = props.databases.filter((db) =>
    db.name.toLowerCase().includes(search.value.trim().toLowerCase()),
  );
  if (!storageSort.value) return filtered;
  return filtered.sort((a, b) => {
    const left = storage.value[a.id];
    const right = storage.value[b.id];
    if (left?.state !== "ready") return right?.state === "ready" ? 1 : 0;
    if (right?.state !== "ready") return -1;
    const difference = left.bytes - right.bytes;
    return storageSort.value === "ascending" ? difference : -difference;
  });
});
function changeStorageSort({ order }: { order: "ascending" | "descending" | null }) {
  storageSort.value = order;
}
const { can, error: permissionError } = usePermissions(
  () => props.connection,
  () => props.connected && !!selected.value,
  () => selected.value?.name ?? "",
);

watch(
  () => props.connection,
  () => {
    scope++;
    request++;
    loading.value = false;
    configDialog.value = false;
    failure.value = "";
    if (databaseName.value) void router.replace({ name: "databases" });
  },
);
watch(
  () => [databaseName.value, tableName.value, selected.value?.name] as const,
  async ([db, table], previous) => {
    const previousDb = previous?.[0] ?? "";
    const previousTable = previous?.[1] ?? "";
    scope++;
    request++;
    loading.value = false;
    configDialog.value = false;
    failure.value = "";
    if (!previousDb && db)
      listScrollTop =
        databaseTable.value?.$el.querySelector(".el-scrollbar__wrap")
          ?.scrollTop ?? 0;
    if (db !== previousDb || selected.value?.name !== previous?.[2]) {
      tables.value = [];
      tablesLoaded = false;
      loadedTableSearch = "";
      tableSearch.value = "";
      cursors.value = [""];
      page.value = 0;
      next.value = "";
      tableScrollTop = 0;
    }
    if (!db) {
      await nextTick();
      databaseTable.value?.setScrollTop(listScrollTop);
      return;
    }
    if (!selected.value) return;
    if (table) {
      if (!previousTable && db === previousDb)
        tableScrollTop =
          dataTable.value?.$el.querySelector(".el-scrollbar__wrap")
            ?.scrollTop ?? 0;
      fields.value = [];
      void loadSchema();
    } else if (tablesLoaded) {
      await nextTick();
      dataTable.value?.setScrollTop(tableScrollTop);
    } else {
      void loadTables();
    }
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  scope++;
  request++;
});
function open(db: Database) {
  void router.push({ name: "database-detail", params: { database: db.name } });
}
function schema(table: string) {
  void router.push({
    name: "table-detail",
    params: { database: databaseName.value, table },
  });
}
function editConfig() {
  retention.value = selected.value?.retention || "0";
  failure.value = "";
  configDialog.value = true;
}
function refreshDetails() {
  emit("refresh");
  if (tableName.value) void loadSchema();
  else void loadTables();
}

async function loadTables(reset = false, targetPage = page.value) {
  if (!selected.value) return;
  const requestedPage = reset ? 0 : targetPage;
  const search = reset ? tableSearch.value.trim() : loadedTableSearch;
  const cursor = reset ? "" : requestedPage > page.value ? next.value : cursors.value[requestedPage] ?? "";
  const current = ++request;
  loading.value = true;
  failure.value = "";
  try {
    const result = await Service.tables(
      ...props.connection,
      selected.value.name,
      search,
      cursor,
    );
    if (current !== request) return;
    tablesLoaded = true;
    loadedTableSearch = search;
    cursors.value = reset ? [""] : cursors.value.slice(0, requestedPage + 1);
    cursors.value[requestedPage] = cursor;
    page.value = requestedPage;
    tables.value = result.tables ?? [];
    next.value = result.next ?? "";
  } catch (error) {
    if (current === request) failure.value = errorText(error);
  } finally {
    if (current === request) loading.value = false;
  }
}

function turnPage(delta: number) {
  if (loading.value || page.value + delta < 0 || (delta > 0 && !next.value)) return;
  void loadTables(false, page.value + delta);
}

async function loadSchema() {
  if (!selected.value) return;
  const current = ++request;
  loading.value = true;
  failure.value = "";
  try {
    const result = await Service.schema(
      ...props.connection,
      selected.value.name,
      tableName.value,
    );
    if (current !== request) return;
    fields.value = result ?? [];
  } catch (error) {
    if (current === request) failure.value = errorText(error);
  } finally {
    if (current === request) loading.value = false;
  }
}

async function saveRetention() {
  const db = selected.value;
  if (!db || changing.value || !can("database.configure")) return;
  changing.value = true;
  const current = scope;
  failure.value = "";
  try {
    const value =
      retention.value === db.retention
        ? db.retention
        : databaseDuration(
            retention.value,
            retentionValue.value,
            retentionUnit.value,
          );
    await Service.setRetention(...props.connection, db.name, value);
    if (current !== scope) return;
    configDialog.value = false;
    ElMessage.success("数据保留期已更新");
    emit("refresh");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    changing.value = false;
  }
}

async function remove(table?: string) {
  const db = selected.value;
  if (!db || changing.value || db.system) return;
  const connection = [...props.connection] as Connection;
  const current = scope;
  try {
    await ElMessageBox.prompt(
      `请输入${table ? "数据表" : "数据库"}名称「${table ?? db.name}」确认删除，数据将无法恢复。`,
      "确认删除",
      {
        inputValidator: (value: string) =>
          value === (table ?? db.name) || "名称不匹配",
        confirmButtonText: "删除",
        cancelButtonText: "取消",
        type: "warning",
      },
    );
  } catch {
    return;
  }
  if (current !== scope) return;
  changing.value = true;
  failure.value = "";
  try {
    if (table) {
      // Table-specific permissions may differ from database-wide permissions.
      const allowed = await Service.permissions(...connection, db.name, table);
      if (current !== scope) return;
      if (!allowed.includes("data.delete"))
        throw new Error("当前凭据无权删除此数据表");
      await Service.dropTable(...connection, db.name, table);
      if (current !== scope) return;
      await loadTables(true);
    } else {
      await Service.dropDatabase(...connection, db.name);
      if (current !== scope) return;
      await router.replace({ name: "databases" });
    }
    ElMessage.success("删除请求已完成");
    emit("refresh");
  } catch (error) {
    if (current === scope) failure.value = errorText(error);
  } finally {
    changing.value = false;
  }
}
</script>
<template>
  <section v-show="!databaseName" class="page-content management-page">
    <div class="page-heading">
      <div>
        <h1>数据库</h1>
        <p>管理数据库配置、数据表与字段结构。</p>
      </div>
      <div class="management-actions">
        <el-button :loading="busy" @click="emit('refresh')">刷新</el-button>
        <el-button
          type="primary"
          :disabled="!connected"
          @click="emit('create')"
        >
          新建数据库
        </el-button>
      </div>
    </div>
    <el-alert
      v-if="!connected"
      title="连接 ETSDB 实例后可管理数据库。"
      type="info"
      :closable="false"
      show-icon
    />
    <section class="panel management-list">
      <div class="result-heading">
        <h2>数据库列表 · {{ databases.length }}</h2>
        <el-input
          v-model="search"
          placeholder="搜索数据库"
          clearable
          class="management-search"
        />
      </div>
      <el-table
        ref="databaseTable"
        :data="rows"
        height="100%"
        v-loading="busy"
        empty-text="暂无数据库"
        @sort-change="changeStorageSort"
      >
        <el-table-column
          prop="name"
          label="名称"
          min-width="134"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <el-button link type="primary" @click="open(row)">
              {{ row.name }}
            </el-button>
            <el-tag
              v-if="row.system"
              size="small"
              type="info"
              class="system-tag"
            >
              系统
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="precision" label="精度" width="60" />
        <el-table-column
          prop="timezone"
          label="时区"
          min-width="105"
          show-overflow-tooltip
        />
        <el-table-column
          prop="retention"
          label="保留期"
          min-width="96"
          show-overflow-tooltip
        />
        <el-table-column
          prop="storage"
          label="存储占用（估算）"
          min-width="160"
          align="right"
          sortable="custom"
        >
          <template #default="{ row }">
            <el-tooltip
              :content="storageHint(storage[row.id])"
              popper-class="storage-tooltip"
              placement="top"
              :show-after="300"
            >
              <span
                class="database-storage-value"
                :class="{ 'is-pending': storage[row.id]?.state !== 'ready' }"
              >
                {{ storageText(storage[row.id]) }}
              </span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column prop="state" label="状态" width="70" />
        <el-table-column label="操作" width="64">
          <template #default="{ row }">
            <el-button link type="primary" @click="open(row)">管理</el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>
  </section>
  <section
    v-if="databaseName"
    class="page-content management-page database-detail-page"
  >
    <div class="page-heading">
      <div class="database-detail-title">
        <h1>{{ tableName || databaseName }}</h1>
        <el-tag v-if="selected?.system" size="small" type="info">系统</el-tag>
      </div>
      <div class="management-actions">
        <template v-if="selected && !tableName">
          <el-button
            :disabled="
              changing || selected.system || !can('database.configure')
            "
            @click="editConfig"
          >
            编辑配置
          </el-button>
          <el-dropdown trigger="click" @command="remove()">
            <el-button :disabled="changing">更多操作</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  command="delete"
                  :disabled="selected.system || !can('database.drop')"
                >
                  删除数据库
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </template>
        <el-button
          v-if="selected"
          :loading="loading || busy"
          @click="refreshDetails"
        >
          刷新
        </el-button>
      </div>
    </div>
    <el-alert
      v-if="failure || permissionError"
      :title="failure || permissionError"
      type="error"
      :closable="false"
    />
    <el-alert
      v-if="!selected && !busy"
      :title="
        connected
          ? '数据库不存在或当前凭据无权访问，请返回列表刷新。'
          : '连接 ETSDB 实例后可管理数据库。'
      "
      type="info"
      :closable="false"
    />
    <template v-if="selected">
      <section v-if="!tableName" class="panel database-details">
        <div>
          <span>时间精度</span>
          <strong>{{ selected.precision }}</strong>
        </div>
        <div>
          <span>时区</span>
          <strong>{{ selected.timezone }}</strong>
        </div>
        <div>
          <span>压缩窗口</span>
          <strong>{{ selected.compression_window }}</strong>
        </div>
        <div>
          <span>数据保留期</span>
          <strong>
            {{ selected.retention === "0" ? "永久保留" : selected.retention }}
          </strong>
        </div>
        <div>
          <span>存储占用（估算）</span>
          <el-tooltip
            :content="storageHint(selectedStorage)"
            popper-class="storage-tooltip"
            placement="top"
            :show-after="300"
          >
            <strong
              class="database-storage-value"
              :class="{ 'is-pending': selectedStorage?.state !== 'ready' }"
            >
              {{ storageText(selectedStorage) }}
            </strong>
          </el-tooltip>
          <small v-if="storageTime" class="storage-observed">
            采集于 {{ storageTime }}
          </small>
        </div>
      </section>
      <section v-show="!tableName" class="panel management-list">
        <div class="result-heading">
          <h2>数据表</h2>
          <el-input
            v-model="tableSearch"
            class="management-search"
            placeholder="搜索数据表"
            clearable
            @keyup.enter="loadTables(true)"
            @clear="loadTables(true)"
          >
            <template #append>
              <el-button @click="loadTables(true)">搜索</el-button>
            </template>
          </el-input>
        </div>
        <el-table
          ref="dataTable"
          :data="tables.map((name) => ({ name }))"
          height="100%"
          v-loading="loading"
          empty-text="暂无数据表"
        >
          <el-table-column prop="name" label="表名" min-width="180">
            <template #default="{ row }">
              <el-button link type="primary" @click="schema(row.name)">
                {{ row.name }}
              </el-button>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="150">
            <template #default="{ row }">
              <el-button link type="primary" @click="schema(row.name)">
                结构
              </el-button>
              <el-button
                link
                type="danger"
                :disabled="selected.system || changing"
                @click="remove(row.name)"
              >
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="management-pagination">
          <span>第 {{ page + 1 }} 页</span>
          <el-button :disabled="page === 0 || loading" @click="turnPage(-1)">
            上一页
          </el-button>
          <el-button :disabled="!next || loading" @click="turnPage(1)">
            下一页
          </el-button>
        </div>
      </section>
      <section v-if="tableName" class="panel management-list">
        <div class="result-heading"><h2>字段结构</h2></div>
        <el-table
          :data="fields"
          height="100%"
          v-loading="loading"
          empty-text="暂无字段"
        >
          <el-table-column prop="name" label="字段" />
          <el-table-column prop="type" label="类型" />
        </el-table>
      </section>
    </template>
    <el-dialog
      v-model="configDialog"
      title="编辑数据库配置"
      width="560px"
      align-center
      :close-on-click-modal="!changing"
      :close-on-press-escape="!changing"
      :show-close="!changing"
    >
      <el-alert
        v-if="failure"
        :title="failure"
        type="error"
        :closable="false"
      />
      <template v-if="selected">
        <el-form
          label-position="top"
          :disabled="changing || selected.system || !can('database.configure')"
          @submit.prevent="saveRetention"
        >
          <el-form-item label="数据保留期">
            <div class="management-actions retention-controls">
              <el-select v-model="retention" aria-label="修改数据保留期">
                <el-option
                  v-if="
                    selected.retention &&
                    !['0', '7d', '30d', '90d', '365d'].includes(
                      selected.retention,
                    )
                  "
                  :value="selected.retention"
                  :label="`当前 ${selected.retention}`"
                />
                <el-option value="0" label="永久保留" />
                <el-option value="7d" label="7 天" />
                <el-option value="30d" label="30 天" />
                <el-option value="90d" label="90 天" />
                <el-option value="365d" label="365 天" />
                <el-option value="custom" label="自定义" />
              </el-select>
              <el-input-number
                v-if="retention === 'custom'"
                v-model="retentionValue"
                :min="1"
                :step="1"
                step-strictly
                controls-position="right"
                aria-label="保留期数值"
              />
              <el-select
                v-if="retention === 'custom'"
                v-model="retentionUnit"
                aria-label="保留期单位"
              >
                <el-option
                  v-for="unit in durationUnits"
                  :key="unit.value"
                  :value="unit.value"
                  :label="unit.label"
                />
              </el-select>
            </div>
          </el-form-item>
        </el-form>

        <p class="management-muted">
          缩短保留期后，超过期限的数据会被后台清理。
        </p>
      </template>
      <template #footer>
        <el-button :disabled="changing" @click="configDialog = false">
          取消
        </el-button>
        <el-button type="primary" :loading="changing" @click="saveRetention">
          保存
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>
