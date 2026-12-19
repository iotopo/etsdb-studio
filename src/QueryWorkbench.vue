<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ArrowDown, ArrowUp, CaretRight, Delete, Plus } from "@element-plus/icons-vue";
import zhCn from "element-plus/es/locale/lang/zh-cn";
import { Service, type QueryField, type QueryRequest, type QuerySeries, type TableField } from "./mygo";
import { errorText, type Connection } from "./feature-api";

type QueryMode = "raw" | "aggregate" | "window";
type AggregateRow = { id: number; name: string; aggregate: string; alias: string };
type TagCondition = { id: number; key: string; value: string };
type AppliedQuery = { connection: Connection; database: string; input: QueryRequest };
const props = defineProps<{ connection: Connection; databases: { name: string }[]; connected: boolean }>();
defineEmits<{ connect: [] }>();

const database = ref("");
const table = ref("");
const tables = ref<string[]>([]);
const next = ref("");
const fields = ref<TableField[]>([]);
const selectedFields = ref<string[]>([]);
const mode = ref<QueryMode>("raw");
const since = ref<Date | null>(null);
const until = ref<Date | null>(null);
const interval = ref("5m");
const tagConditions = ref<TagCondition[]>([{ id: 1, key: "", value: "" }]);
const tagsExpanded = ref(false);
const aggregatesExpanded = ref(false);
const moreExpanded = ref(false);
const limit = ref(200);
const reverse = ref(true);
const fill = ref("none");
const fillValue = ref<number | undefined>(0);
const aggregates = ref<AggregateRow[]>([]);
const tableError = ref("");
const schemaError = ref("");
const queryError = ref("");
const loadingTables = ref(false);
const loadingSchema = ref(false);
const running = ref(false);
const series = ref<QuerySeries[]>([]);
const selectedSeries = ref(0);
const completed = ref(false);
const pageOffset = ref(0);
const hasNextPage = ref(false);
let tableRequest = 0;
let schemaRequest = 0;
let queryRequest = 0;
let aggregateID = 0;
let tagConditionID = 1;
let appliedSearch = "";
let appliedQuery: AppliedQuery | undefined;

const modes = [
  { label: "原始数据", value: "raw" },
  { label: "整体聚合", value: "aggregate" },
  { label: "按时间窗口", value: "window" },
];
const aggregateOptions = [
  { value: "avg", label: "平均值 (avg)" },
  { value: "min", label: "最小值 (min)" },
  { value: "max", label: "最大值 (max)" },
  { value: "first", label: "首值 (first)" },
  { value: "last", label: "末值 (last)" },
  { value: "sum", label: "求和 (sum)" },
  { value: "count", label: "计数 (count)" },
  { value: "spread", label: "极差 (spread)" },
  { value: "stddev", label: "标准差 (stddev)" },
  { value: "median", label: "中位数 (median)" },
];
const activeSeries = computed(() => series.value[selectedSeries.value]);
const tagConditionCount = computed(() => tagConditions.value.filter((row) => row.key.trim() || row.value !== "").length);
const aggregateSummary = computed(() => aggregates.value
  .filter((row) => row.name)
  .map((row) => `${row.alias.trim() || row.name} · ${row.aggregate}`).join("，") || "配置聚合");
const timeRanges = [
  { minutes: 15, label: "最近 15 分钟" },
  { minutes: 60, label: "最近 1 小时" },
  { minutes: 1440, label: "最近 24 小时" },
];
const timeRangeLabel = computed(() => {
  const minutes = since.value && until.value ? (+until.value - +since.value) / 60_000 : 0;
  return timeRanges.find((item) => item.minutes === minutes)?.label ?? "快捷时间";
});
const rowCount = computed(() => series.value.reduce((sum, item) => sum + item.values.length, 0));
const canGoBack = computed(() => completed.value && pageOffset.value > 0);
const pageRange = computed(() => rowCount.value
  ? `第 ${(pageOffset.value + 1).toLocaleString()}–${(pageOffset.value + rowCount.value).toLocaleString()} 行` : "0 行");
const numericTypes = new Set(["float", "float64", "int", "int64", "uint", "uint64", "integer", "number"]);

function availableAggregates(name: string) {
  const field = fields.value.find((item) => item.name === name);
  return field && !numericTypes.has(field.type)
    ? aggregateOptions.filter((item) => ["first", "last", "count"].includes(item.value))
    : aggregateOptions;
}

watch(() => [props.connected, props.connection, props.databases] as const, () => {
  const available = props.connected ? props.databases : [];
  if (!available.some((item) => item.name === database.value)) database.value = available[0]?.name ?? "";
}, { immediate: true });

watch(() => [props.connected, ...props.connection, database.value], () => {
  table.value = "";
  tables.value = [];
  next.value = "";
  appliedSearch = "";
  void loadTables();
}, { immediate: true, flush: "sync" });

watch(() => [table.value, database.value, props.connected, ...props.connection], async () => {
  const request = ++schemaRequest;
  fields.value = [];
  selectedFields.value = [];
  aggregates.value = [];
  schemaError.value = "";
  loadingSchema.value = !!table.value && props.connected;
  if (!loadingSchema.value) return;
  try {
    const metadata = await Service.schema(...props.connection, database.value, table.value);
    if (request !== schemaRequest) return;
    fields.value = metadata ?? [];
    addAggregate();
  } catch (error) {
    if (request === schemaRequest) schemaError.value = errorText(error);
  } finally {
    if (request === schemaRequest) loadingSchema.value = false;
  }
}, { immediate: true, flush: "sync" });

watch(() => [
  props.connected, ...props.connection, database.value, table.value, mode.value,
  since.value, until.value, interval.value, selectedFields.value, aggregates.value,
  tagConditions.value, limit.value, reverse.value, fill.value, fillValue.value,
], resetResults, { deep: true, flush: "sync" });

onBeforeUnmount(() => { tableRequest++; schemaRequest++; queryRequest++; });

function resetResults() {
  queryRequest++;
  running.value = false;
  completed.value = false;
  series.value = [];
  queryError.value = "";
  hasNextPage.value = false;
  appliedQuery = undefined;
}

function changeMode(value: string | number | boolean | undefined) {
  mode.value = value as QueryMode;
  if (mode.value === "window" && (!since.value || !until.value)) setRange(60);
}

function setRange(minutes: number) {
  until.value = new Date();
  since.value = new Date(until.value.getTime() - minutes * 60_000);
}

function addTagCondition() {
  tagConditions.value.push({ id: ++tagConditionID, key: "", value: "" });
  tagsExpanded.value = true;
}

function removeTagCondition(id: number) {
  tagConditions.value = tagConditions.value.filter((row) => row.id !== id);
  if (!tagConditions.value.length) addTagCondition();
}

function addAggregate() {
  const row = { id: ++aggregateID, name: fields.value[0]?.name ?? "", aggregate: "avg", alias: "" };
  normalizeAggregate(row);
  aggregates.value.push(row);
}

function normalizeAggregate(row: AggregateRow) {
  const allowed = availableAggregates(row.name);
  if (!allowed.some((item) => item.value === row.aggregate)) row.aggregate = allowed[0]!.value;
}

async function searchTables(text: string) {
  appliedSearch = text.trim();
  await loadTables();
}

async function loadTables(append = false) {
  const request = ++tableRequest;
  tableError.value = "";
  if (!append) { tables.value = []; next.value = ""; }
  loadingTables.value = !!database.value && props.connected;
  if (!loadingTables.value) return;
  try {
    const page = await Service.tables(...props.connection, database.value, appliedSearch, append ? next.value : "");
    if (request !== tableRequest) return;
    tables.value = [...new Set([...tables.value, ...(page.tables ?? [])])];
    next.value = page.next ?? "";
  } catch (error) {
    if (request === tableRequest) tableError.value = errorText(error);
  } finally {
    if (request === tableRequest) loadingTables.value = false;
  }
}

async function runQuery() {
  queryError.value = "";
  if (!props.connected || !database.value || !table.value) {
    queryError.value = "请连接实例并选择数据库和数据表。";
    return;
  }
  if (!Number.isInteger(limit.value) || limit.value < 1 || limit.value > 5000) {
    queryError.value = "每页行数须在 1 到 5000 之间。";
    return;
  }
  if ((since.value && !Number.isFinite(+since.value)) || (until.value && !Number.isFinite(+until.value)) ||
      (since.value && until.value && since.value >= until.value)) {
    queryError.value = "请输入有效的时间范围，结束时间须晚于开始时间。";
    return;
  }
  if (mode.value === "window" && (!since.value || !until.value)) {
    queryError.value = "按时间窗口查询需要同时填写开始和结束时间。";
    return;
  }
  const tags = new Map<string, string>();
  for (const [index, row] of tagConditions.value.entries()) {
    const key = row.key.trim();
    if (!key && row.value === "") continue;
    if (!key) {
      tagsExpanded.value = true;
      queryError.value = `第 ${index + 1} 个标签条件需要填写标签名。`;
      return;
    }
    if (tags.has(key)) {
      tagsExpanded.value = true;
      queryError.value = `标签名“${key}”重复，请为每个标签只设置一个条件。`;
      return;
    }
    tags.set(key, row.value);
  }
  let queryFields: QueryField[] = selectedFields.value.map((name) => ({ name }));
  if (mode.value !== "raw") {
    if (!aggregates.value.length || aggregates.value.some((row) => !row.name)) {
      aggregatesExpanded.value = true;
      queryError.value = "请至少配置一个聚合字段。";
      return;
    }
    queryFields = aggregates.value.map((row) => ({
      name: row.name, aggregate: row.aggregate, alias: row.alias.trim() || `${row.name}_${row.aggregate}`,
    }));
    const aliases = queryFields.map((field) => field.alias);
    if (new Set(aliases).size !== aliases.length || aliases.includes("time")) {
      aggregatesExpanded.value = true;
      queryError.value = "输出别名不能重复，也不能使用保留名称 time。";
      return;
    }
  }
  if (mode.value === "window" && fill.value === "number" && !Number.isFinite(fillValue.value)) {
    moreExpanded.value = true;
    queryError.value = "请填写有效的数值填充值。";
    return;
  }
  const input: QueryRequest = {
    table: table.value, fields: queryFields,
    tags: tags.size ? Object.fromEntries(tags) : undefined,
    since: since.value?.toISOString(),
    // Fix the upper bound for pagination when the user leaves it open.
    until: (until.value ?? new Date()).toISOString(),
    interval: mode.value === "window" ? interval.value : undefined,
    fill: mode.value === "window" ? fill.value : undefined,
    fill_value: mode.value === "window" && fill.value === "number" ? fillValue.value : undefined,
    limit: limit.value, reverse: mode.value === "raw" && reverse.value,
  };
  const snapshot: AppliedQuery = { connection: [...props.connection], database: database.value, input };
  completed.value = false;
  series.value = [];
  hasNextPage.value = false;
  appliedQuery = undefined;
  await fetchPage(snapshot, 0);
  if (completed.value) {
    tagsExpanded.value = false;
    aggregatesExpanded.value = false;
    moreExpanded.value = false;
  }
}

async function fetchPage(snapshot: AppliedQuery, targetOffset: number) {
  if (!Number.isSafeInteger(targetOffset) || targetOffset < 0 || targetOffset > Number.MAX_SAFE_INTEGER - 5001) {
    queryError.value = "页码超出支持范围。";
    return;
  }
  const request = ++queryRequest;
  running.value = true;
  queryError.value = "";
  try {
    const result = await Service.query(...snapshot.connection, snapshot.database, {
      ...snapshot.input, offset: targetOffset, limit: snapshot.input.limit + 1,
    });
    if (request !== queryRequest) return;
    let remaining = snapshot.input.limit;
    let received = 0;
    const page: QuerySeries[] = [];
    for (const item of result.series ?? []) {
      received += item.values.length;
      const values = item.values.slice(0, remaining);
      remaining -= values.length;
      if (values.length) page.push({ ...item, values });
    }
    series.value = page;
    selectedSeries.value = 0;
    pageOffset.value = targetOffset;
    hasNextPage.value = received > snapshot.input.limit;
    appliedQuery = snapshot;
    completed.value = true;
  } catch (error) {
    if (request === queryRequest) queryError.value = errorText(error);
  } finally {
    if (request === queryRequest) running.value = false;
  }
}

function turnPage(direction: -1 | 1) {
  if (!appliedQuery || running.value) return;
  const target = Math.max(0, pageOffset.value + direction * appliedQuery.input.limit);
  void fetchPage(appliedQuery, target);
}

function label(item: QuerySeries) {
  return Object.entries(item.tags ?? {}).map(([key, value]) => `${key}=${value}`).join(", ") || "无标签";
}

function formatCell(value: unknown) {
  if (value === null || value === undefined) return "—";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}
</script>

<template>
  <el-config-provider :locale="zhCn">
    <section class="page-content feature-page query-workbench">
      <div class="page-heading">
        <h1>查询工作台</h1>
        <el-button v-if="!connected" @click="$emit('connect')">配置连接</el-button>
      </div>
      <el-alert v-if="!connected" title="连接 ETSDB 实例后可查询数据。" type="info" :closable="false" show-icon />
      <template v-else>
        <section class="panel query-config">
          <el-form label-position="top" @submit.prevent="runQuery">
            <div class="query-toolbar">
              <div class="query-toolbar-main">
                <el-segmented class="query-mode-segments" :model-value="mode" :options="modes" aria-label="查询模式" @change="changeMode" />
                <el-select class="query-mode-select" :model-value="mode" aria-label="查询模式" @change="changeMode">
                  <el-option v-for="item in modes" :key="item.value" :value="item.value" :label="item.label" />
                </el-select>
                <div class="query-inline-control">
                  <span class="query-inline-label">数据库</span>
                  <el-select v-model="database" filterable placeholder="数据库" aria-label="数据库">
                    <el-option v-for="item in databases" :key="item.name" :label="item.name" :value="item.name" />
                  </el-select>
                </div>
                <div class="query-inline-control">
                  <span class="query-inline-label">数据表</span>
                  <el-select v-model="table" filterable remote :remote-method="searchTables" :loading="loadingTables" placeholder="数据表" aria-label="数据表">
                    <el-option v-if="table && !tables.includes(table)" :label="table" :value="table" />
                    <el-option v-for="name in tables" :key="name" :label="name" :value="name" />
                    <template #footer v-if="next">
                      <el-button link type="primary" :disabled="loadingTables" @click="loadTables(true)">加载更多</el-button>
                    </template>
                  </el-select>
                </div>
                <div v-if="mode === 'raw'" class="query-inline-control">
                  <span class="query-inline-label">字段</span>
                  <el-select v-model="selectedFields" multiple collapse-tags collapse-tags-tooltip filterable :disabled="!table" :loading="loadingSchema" placeholder="全部字段" aria-label="字段">
                    <el-option v-for="field in fields" :key="field.name" :value="field.name" :label="field.name + ' · ' + field.type" />
                  </el-select>
                </div>
                <el-button v-else class="query-aggregate-toggle" :type="aggregatesExpanded ? 'primary' : 'default'" :plain="aggregatesExpanded" :disabled="!table || loadingSchema" aria-label="编辑聚合" :title="aggregateSummary" :aria-expanded="aggregatesExpanded" aria-controls="query-aggregate-editor" @click="aggregatesExpanded = !aggregatesExpanded">
                  <span>{{ aggregateSummary }}</span><el-icon><ArrowDown /></el-icon>
                </el-button>
                <el-button class="query-run" type="primary" native-type="submit" :icon="CaretRight" :disabled="!table || loadingSchema" :loading="running">执行查询</el-button>
              </div>
              <div class="query-toolbar-time">
                <div class="query-inline-control query-time-control">
                  <span>开始</span>
                  <el-date-picker v-model="since" type="datetime" format="YYYY-MM-DD HH:mm:ss" placeholder="不限（本地时间）" aria-label="开始时间（本地）" clearable />
                </div>
                <div class="query-inline-control query-time-control">
                  <span>结束</span>
                  <el-date-picker v-model="until" type="datetime" format="YYYY-MM-DD HH:mm:ss" placeholder="查询时刻（本地时间）" aria-label="结束时间（本地）" clearable />
                </div>
                <el-dropdown trigger="click" @command="setRange(Number($event))">
                  <el-button aria-label="快捷时间范围">{{ timeRangeLabel }}<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item v-for="item in timeRanges" :key="item.minutes" :command="item.minutes">{{ item.label }}</el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
                <div v-if="mode === 'window'" class="query-inline-control query-window-control">
                  <span>窗口</span>
                  <el-select v-model="interval" aria-label="窗口大小">
                    <el-option v-for="item in ['1s', '10s', '30s', '1m', '5m', '15m', '30m', '1h', '6h', '1d']" :key="item" :value="item" :label="item" />
                  </el-select>
                </div>
                <el-button :type="tagsExpanded ? 'primary' : 'default'" :plain="tagsExpanded" :aria-expanded="tagsExpanded" aria-controls="query-tag-editor" @click="tagsExpanded = !tagsExpanded">标签条件{{ tagConditionCount ? ' · ' + tagConditionCount : '' }}<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
                <el-button v-if="mode !== 'aggregate'" :type="moreExpanded ? 'primary' : 'default'" :plain="moreExpanded" :aria-expanded="moreExpanded" aria-controls="query-more-editor" @click="moreExpanded = !moreExpanded">更多<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
              </div>
            </div>
            <div v-if="tagsExpanded || (aggregatesExpanded && mode !== 'raw') || (moreExpanded && mode !== 'aggregate') || tableError || schemaError" class="query-form-body">
              <section v-if="tagsExpanded" id="query-tag-editor" class="query-tag-filters" aria-label="标签筛选">
                <div class="query-tag-heading">
                  <span>标签筛选</span><span class="query-tag-summary">全部满足（AND）</span>
                  <div class="query-tag-actions">
                    <el-button link type="primary" :icon="Plus" @click="addTagCondition">添加条件</el-button>
                    <el-button link :icon="ArrowUp" @click="tagsExpanded = false">完成</el-button>
                  </div>
                </div>
                <div class="query-tag-list">
                  <div v-for="(row, index) in tagConditions" :key="row.id" class="query-tag-row">
                    <el-input v-model="row.key" :aria-label="'标签名 ' + (index + 1)" placeholder="标签名" clearable />
                    <span aria-hidden="true">=</span>
                    <el-input v-model="row.value" :aria-label="'标签值 ' + (index + 1)" placeholder="精确匹配，可为空字符串" clearable />
                    <el-button text :icon="Delete" :aria-label="'删除标签条件 ' + (index + 1)" @click="removeTagCondition(row.id)" />
                  </div>
                </div>
              </section>
              <section v-if="aggregatesExpanded && mode !== 'raw'" id="query-aggregate-editor" class="query-aggregates" aria-label="聚合配置">
                <div class="query-tag-heading">
                  <span>聚合字段</span>
                  <div class="query-tag-actions">
                    <el-button link type="primary" :icon="Plus" :disabled="!fields.length" @click="addAggregate">添加聚合字段</el-button>
                    <el-button link :icon="ArrowUp" @click="aggregatesExpanded = false">完成</el-button>
                  </div>
                </div>
                <div class="query-aggregate-row query-aggregate-head" aria-hidden="true"><span>字段</span><span>聚合函数</span><span>输出别名</span><span></span></div>
                <div v-for="row in aggregates" :key="row.id" class="query-aggregate-row">
                  <el-select v-model="row.name" filterable placeholder="选择字段" aria-label="聚合字段" @change="normalizeAggregate(row)">
                    <el-option v-for="field in fields" :key="field.name" :label="field.name + ' · ' + field.type" :value="field.name" />
                  </el-select>
                  <el-select v-model="row.aggregate" aria-label="聚合函数">
                    <el-option v-for="item in availableAggregates(row.name)" :key="item.value" :label="item.label" :value="item.value" />
                  </el-select>
                  <el-input v-model="row.alias" :placeholder="row.name ? row.name + '_' + row.aggregate : '可选'" aria-label="输出别名" />
                  <el-button text :icon="Delete" :disabled="aggregates.length <= 1" aria-label="删除聚合字段" @click="aggregates = aggregates.filter((item) => item.id !== row.id)" />
                </div>
              </section>
              <section v-if="moreExpanded && mode !== 'aggregate'" id="query-more-editor" class="query-grid" aria-label="更多选项">
                <el-form-item v-if="mode === 'raw'" label="时间顺序">
                  <el-select v-model="reverse" aria-label="时间顺序"><el-option label="从新到旧" :value="true" /><el-option label="从旧到新" :value="false" /></el-select>
                </el-form-item>
                <el-form-item v-if="mode === 'window'" label="空窗口填充">
                  <el-select v-model="fill" aria-label="空窗口填充">
                    <el-option label="不填充" value="none" /><el-option label="空值（null）" value="null" />
                    <el-option label="指定数值" value="number" /><el-option label="前值" value="previous" /><el-option label="线性插值" value="linear" />
                  </el-select>
                </el-form-item>
                <el-form-item v-if="mode === 'window' && fill === 'number'" label="填充值">
                  <el-input-number v-model="fillValue" controls-position="right" aria-label="填充值" />
                </el-form-item>
              </section>
              <el-alert v-if="tableError || schemaError" :title="tableError || schemaError" type="warning" :closable="false" show-icon />
            </div>
          </el-form>
        </section>
        <section class="panel feature-panel query-results" v-loading="running">
          <div class="result-heading">
            <div><h2>查询结果</h2><p v-if="completed">本页 {{ rowCount.toLocaleString() }} 行 · {{ series.length }} 个序列</p></div>
            <el-select v-if="series.length" v-model="selectedSeries" aria-label="结果序列" class="series-select">
              <el-option v-for="(item, index) in series" :key="item.series_id" :label="`${index + 1}. ${label(item)}`" :value="index" />
            </el-select>
          </div>
          <el-alert v-if="queryError" :title="queryError" type="warning" :closable="false" show-icon />
          <el-table v-if="activeSeries" :data="activeSeries.values" height="100%" class="database-table">
            <el-table-column v-for="(column, index) in activeSeries.columns" :key="index" :label="column" :min-width="index === 0 ? 230 : 130" show-overflow-tooltip>
              <template #default="{ row }">{{ formatCell(row[index]) }}</template>
            </el-table-column>
          </el-table>
          <p v-else class="feature-empty">{{ completed ? "没有符合条件的数据。" : "选择数据表后执行查询。" }}</p>
          <div class="query-pagination">
            <span>{{ completed ? pageRange : '尚未查询' }}</span>
            <div>
              <label for="query-page-size">每页</label>
              <el-select id="query-page-size" v-model="limit" class="query-page-size" aria-label="每页行数" :disabled="running" @change="runQuery">
                <el-option v-for="size in [50, 100, 200, 500, 1000, 5000]" :key="size" :value="size" :label="String(size)" />
              </el-select>
              <span>行</span>
              <el-button :disabled="!canGoBack || running" @click="turnPage(-1)">上一页</el-button>
              <el-button :disabled="!hasNextPage || running" @click="turnPage(1)">下一页</el-button>
            </div>
          </div>
        </section>
        <footer class="page-footer query-page-footer"><span>© 大连图扑物联科技有限公司</span><a href="https://www.iotopo.com" target="_blank" rel="noopener noreferrer">www.iotopo.com</a></footer>
      </template>
    </section>
  </el-config-provider>
</template>
