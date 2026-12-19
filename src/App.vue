<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Aim, Coin, Connection, DataAnalysis, Expand,
  FolderOpened, HelpFilled, Histogram, Monitor, Operation, Plus, Refresh,
  Search, Setting, Timer, Tools, TrendCharts,
} from "@element-plus/icons-vue";
import { ElMessage } from "element-plus";
import { Service } from "./mygo";
import appIcon from "../resources/icon.png";
import { appInfo } from "./app-info";
import { useRoute, useRouter } from "vue-router";
import { navRoutes } from "./router";
import QueryWorkbench from "./QueryWorkbench.vue";
import MonitoringPage from "./MonitoringPage.vue";
import type { Connection as InstanceConnection } from "./feature-api";

type DatabaseRow = {
  id: number;
  name: string;
  precision: string;
  timezone: string;
  retention: string;
  compression_window: string;
  state: string;
  system: boolean;
};
type ConnectionProfile = { name: string; baseURL: string; username: string; authMode: "anonymous" | "basic" | "token" };

function loadProfiles(): ConnectionProfile[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem("etsdb-connection-profiles") || "[]");
    if (!Array.isArray(value)) return [];
    return value.flatMap((item): ConnectionProfile[] => {
      if (!item || typeof item.name !== "string" || typeof item.baseURL !== "string") return [];
      const username = typeof item.username === "string" ? item.username : "";
      const authMode = ["anonymous", "basic", "token"].includes(item.authMode)
        ? item.authMode as ConnectionProfile["authMode"]
        : username ? "basic" : "anonymous";
      return [{ name: item.name, baseURL: item.baseURL, username, authMode }];
    });
  } catch {
    return [];
  }
}

const savedProfiles = loadProfiles();
const profiles = ref<ConnectionProfile[]>(savedProfiles);
const profileName = ref(localStorage.getItem("etsdb-active-profile") || "本地实例");
const instanceName = ref(profileName.value);
const apiBase = ref(localStorage.getItem("etsdb-api-base") || "http://127.0.0.1:8080");
const authUsername = ref(localStorage.getItem("etsdb-auth-username") || "");
const authPassword = ref("");
const authToken = ref("");
const authMode = ref<"anonymous" | "basic" | "token">(authUsername.value ? "basic" : "anonymous");
const instanceConnection = ref<InstanceConnection>([apiBase.value, authUsername.value, "", ""]);
const connected = ref(false);
const busy = ref(false);
const connectionDialog = ref(false);
const createDatabaseDialog = ref(false);
const creatingDatabase = ref(false);
const isSidebarCollapsed = ref(false);
const aboutDialog = ref(false);
const databases = ref<DatabaseRow[]>([]);
const stats = ref<Record<string, unknown>>({});
const lastUpdated = ref("");
const errorMessage = ref("");
const statsError = ref("");
const searchText = ref("");
const databaseForm = ref({ name: "", precision: "ms", timezone: "UTC", retention: "0", compressionWindow: "1h" });
let refreshSequence = 0;
const route = useRoute();
const router = useRouter();
const activeRouteName = computed(() => String(route.name || "overview"));
const activeNav = computed(() => navRoutes.find((item) => item.name === activeRouteName.value)?.label || "实例概览");
const isOverview = computed(() => activeRouteName.value === "overview");

function navigateTo(name: string) {
  const target = navRoutes.find((item) => item.label === name || item.name === name);
  if (target) router.push({ name: target.name });
}

function applyProfile(name: string) {
  const profile = profiles.value.find((item) => item.name === name);
  if (!profile) return;
  apiBase.value = profile.baseURL;
  authUsername.value = profile.username;
  authPassword.value = "";
  authToken.value = "";
  authMode.value = profile.authMode;
}

const visibleDatabases = computed(() => databases.value.filter((database) =>
  database.name.toLowerCase().includes(searchText.value.trim().toLowerCase()),
));
const databaseCount = computed(() => databases.value.filter((database) => !database.system).length);
const uptimeValue = computed(() => {
  const value = stats.value.uptime;
  if (typeof value !== "string") return "—";
  const match = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+(?:\.\d+)?)(s|ms|µs|μs|us|ns))?$/.exec(value);
  if (!match || !value) return "—";
  const secondsPerUnit: Record<string, number> = { s: 1, ms: 0.001, µs: 0.000001, μs: 0.000001, us: 0.000001, ns: 0.000000001 };
  const totalSeconds = Math.floor(Number(match[1] || 0) * 3600 + Number(match[2] || 0) * 60
    + Number(match[3] || 0) * (secondsPerUnit[match[4] || "s"] ?? 1));
  if (!Number.isSafeInteger(totalSeconds)) return "—";
  const days = Math.floor(totalSeconds / 86400);
  const hours = Math.floor(totalSeconds % 86400 / 3600);
  const minutes = Math.floor(totalSeconds % 3600 / 60);
  const seconds = totalSeconds % 60;
  if (days > 0) return `${days} 天 ${hours} 小时 ${minutes} 分`;
  if (hours > 0) return `${hours} 小时 ${minutes} 分 ${seconds} 秒`;
  if (minutes > 0) return `${minutes} 分 ${seconds} 秒`;
  return `${seconds} 秒`;
});
const storageValue = computed(() => {
  const bytes = Number(stats.value.lsm_bytes || 0) + Number(stats.value.value_log_bytes || 0);
  if (!Number.isFinite(bytes) || bytes <= 0) return "—";
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
});
const operationRows = computed(() => {
  const operations = stats.value.operations as Record<string, { requests_total?: number }> | undefined;
  return Object.entries(operations || {})
    .map(([name, item]) => ({ name, count: Number(item.requests_total || 0) }))
    .sort((left, right) => right.count - left.count)
    .slice(0, 5);
});
const totalRequests = computed(() => operationRows.value.reduce((total, row) => total + row.count, 0));

async function refreshData() {
  const sequence = ++refreshSequence;
  busy.value = true;
  errorMessage.value = "";
  statsError.value = "";
  try {
    const connection = instanceConnection.value;
    const health = await Service.health(...connection);
    const [databaseList, instanceStats] = await Promise.all([
      Service.databases(...connection),
      Service.stats(...connection).catch((error) => {
        if (sequence === refreshSequence) {
          const message = error instanceof Error ? error.message : "统计接口不可用";
          statsError.value = /endpoint not found/i.test(message)
            ? "此实例未提供统计接口，运行时间和存储空间暂不可查看。"
            : `统计接口请求失败：${message}`;
        }
        return {};
      }),
    ]);
    if (sequence !== refreshSequence) return;
    connected.value = health.status === "ok";
    databases.value = (databaseList || []) as DatabaseRow[];
    stats.value = (instanceStats || {}) as Record<string, unknown>;
    lastUpdated.value = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  } catch (error) {
    if (sequence !== refreshSequence) return;
    connected.value = false;
    databases.value = [];
    stats.value = {};
    errorMessage.value = error instanceof Error ? error.message : "连接失败，请检查服务地址";
  } finally {
    if (sequence === refreshSequence) busy.value = false;
  }
}

function saveConnection() {
  apiBase.value = apiBase.value.trim().replace(/\/$/, "");
  if (authMode.value === "anonymous") {
    authUsername.value = "";
    authPassword.value = "";
    authToken.value = "";
  } else if (authMode.value === "basic") {
    authToken.value = "";
  } else {
    authUsername.value = "";
    authPassword.value = "";
  }
  const profile = { name: profileName.value.trim() || "未命名实例", baseURL: apiBase.value, username: authUsername.value, authMode: authMode.value };
  profiles.value = [...profiles.value.filter((item) => item.name !== profile.name), profile];
  localStorage.setItem("etsdb-connection-profiles", JSON.stringify(profiles.value));
  localStorage.setItem("etsdb-active-profile", profile.name);
  localStorage.setItem("etsdb-api-base", apiBase.value);
  localStorage.setItem("etsdb-auth-username", authUsername.value);
  connected.value = false;
  databases.value = [];
  stats.value = {};
  instanceName.value = profile.name;
  instanceConnection.value = [apiBase.value, authUsername.value, authPassword.value, authToken.value];
  connectionDialog.value = false;
  refreshData();
}

function createDatabase() {
  databaseForm.value = { name: "", precision: "ms", timezone: "UTC", retention: "0", compressionWindow: "1h" };
  createDatabaseDialog.value = true;
}

async function submitDatabase() {
  const name = databaseForm.value.name.trim();
  if (!name) return;
  creatingDatabase.value = true;
  try {
    await Service.createDatabase(...instanceConnection.value, name, databaseForm.value.precision, databaseForm.value.timezone,
      databaseForm.value.retention, databaseForm.value.compressionWindow);
    createDatabaseDialog.value = false;
    ElMessage.success(`数据库「${name}」已创建`);
    await refreshData();
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : "创建数据库失败");
  } finally {
    creatingDatabase.value = false;
  }
}

onMounted(refreshData);
</script>

<template>
  <div class="studio-shell" :class="{ 'sidebar-collapsed': isSidebarCollapsed }">
    <aside class="sidebar">
      <div class="brand-lockup">
        <img class="brand-mark" :src="appIcon" alt="" draggable="false" />
        <div><div class="brand-name">ETSDB<span>STUDIO</span></div></div>
      </div>

      <button class="connection-card" @click="connectionDialog = true">
        <span class="connection-indicator" :class="{ online: connected }"></span>
        <span class="connection-copy"><strong>{{ connected ? instanceName : "未连接实例" }}</strong><small>{{ instanceConnection[0].replace(/^https?:\/\//, "") }}</small></span>
        <el-icon><Setting /></el-icon>
      </button>

      <div class="nav-caption">工作区</div>
      <el-menu :default-active="activeRouteName" class="side-menu" @select="navigateTo">
        <el-menu-item index="overview"><el-icon><Monitor /></el-icon><span>实例概览</span></el-menu-item>
        <el-menu-item index="databases"><el-icon><Coin /></el-icon><span>数据库</span><span class="nav-count">{{ databaseCount }}</span></el-menu-item>
        <el-menu-item index="query"><el-icon><Aim /></el-icon><span>查询工作台</span></el-menu-item>
        <el-menu-item index="monitoring"><el-icon><TrendCharts /></el-icon><span>监控分析</span></el-menu-item>
      </el-menu>
      <div class="nav-caption second-caption">管理</div>
      <el-menu :default-active="activeRouteName" class="side-menu" @select="navigateTo">
        <el-menu-item index="backups"><el-icon><FolderOpened /></el-icon><span>备份与恢复</span></el-menu-item>
        <el-menu-item index="maintenance"><el-icon><Tools /></el-icon><span>维护任务</span></el-menu-item>
        <el-menu-item index="settings"><el-icon><Operation /></el-icon><span>服务设置</span></el-menu-item>
      </el-menu>

      <div class="sidebar-bottom">
        <el-tooltip content="帮助与关于" placement="right" :disabled="!isSidebarCollapsed">
          <button type="button" class="about-button" aria-label="帮助与关于" @click="aboutDialog = true">
            <el-icon><HelpFilled /></el-icon><span>帮助与关于</span>
          </button>
        </el-tooltip>
      </div>
    </aside>

    <main class="main-area">
      <header class="topbar">
        <div class="topbar-leading">
          <el-button class="collapse-button topbar-collapse-button" text :aria-expanded="!isSidebarCollapsed" :aria-label="isSidebarCollapsed ? '展开菜单' : '折叠菜单'" :title="isSidebarCollapsed ? '展开侧边栏' : '收起侧边栏'" @click="isSidebarCollapsed = !isSidebarCollapsed">
            <el-icon>
            <svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
              <!-- Icon from Reicon by REICON - https://github.com/dqev/reicon/blob/main/LICENSE -->
              <path fill="currentColor" fill-rule="evenodd" d="M6.268 3.25c-.813 0-1.469 0-2 .043c-.546.045-1.026.14-1.47.366a3.75 3.75 0 0 0-1.64 1.639c-.226.444-.32.924-.365 1.47C.75 7.3.75 7.956.75 8.769v6.464c0 .813 0 1.469.043 2c.045.546.14 1.026.366 1.47a3.75 3.75 0 0 0 1.639 1.64c.444.226.924.32 1.47.365c.531.043 1.187.043 2 .043h11.464c.813 0 1.469 0 2-.043c.546-.045 1.026-.14 1.47-.366a3.75 3.75 0 0 0 1.64-1.639c.226-.444.32-.924.365-1.47c.043-.531.043-1.187.043-2V8.768c0-.813 0-1.469-.043-2c-.045-.546-.14-1.026-.366-1.47a3.75 3.75 0 0 0-1.639-1.64c-.444-.226-.924-.32-1.47-.365c-.531-.043-1.187-.043-2-.043zm.982 1.5H6.3c-.852 0-1.447 0-1.91.038c-.453.037-.714.107-.911.207a2.25 2.25 0 0 0-.984.984c-.1.197-.17.458-.207.912c-.037.462-.038 1.057-.038 1.909v6.4c0 .852 0 1.447.038 1.91c.037.453.107.714.207.912c.216.423.56.767.984.983c.197.1.458.17.912.207c.462.037 1.057.038 1.909.038h.95zm1.5 14.5V4.75h8.95c.852 0 1.447 0 1.91.038c.453.037.714.107.912.207c.423.216.767.56.983.984c.1.197.17.458.207.912c.037.462.038 1.057.038 1.909v6.4c0 .852 0 1.447-.038 1.91c-.038.453-.107.714-.207.912c-.216.423-.56.767-.983.983c-.198.1-.459.17-.913.207c-.462.037-1.057.038-1.909.038z" clip-rule="evenodd" />
            </svg>
            </el-icon>
          </el-button>
          <div class="breadcrumbs"><span>工作区</span><el-icon><span class="crumb-chevron">/</span></el-icon><strong>{{ activeNav }}</strong></div>
        </div>
      </header>

      <section v-if="isOverview" class="page-content overview-page">
        <div class="page-heading">
          <div><div class="eyebrow"><span class="eyebrow-dot"></span> ETSDB INSTANCE</div><h1>实例概览</h1><p>查看实例运行状态、存储使用情况与数据库资源。</p></div>
          <div class="heading-actions">
            <span class="updated-label"><el-icon><Timer /></el-icon>更新于 {{ lastUpdated || "--:--:--" }}</span>
            <el-button class="refresh-button" :icon="Refresh" :loading="busy" @click="refreshData">刷新</el-button>
            <el-button type="primary" :icon="Plus" class="primary-button" @click="createDatabase">新建数据库</el-button>
          </div>
        </div>

        <el-alert v-if="errorMessage" :title="errorMessage" type="warning" show-icon :closable="false" class="connection-alert">
          <template #default><span>请检查服务地址、认证信息和当前账号的 API 权限。</span><el-button link type="primary" @click="connectionDialog = true">配置连接</el-button></template>
        </el-alert>

        <div class="metric-grid">
          <article class="metric-card">
            <div class="metric-top"><span class="metric-label">实例状态</span><span class="metric-icon status-icon"><el-icon><Connection /></el-icon></span></div>
            <div class="metric-value status-value"><span class="status-dot" :class="{ online: connected }"></span>{{ connected ? "运行中" : "未连接" }}</div>
            <div class="metric-foot"><span class="status-pill" :class="{ 'pill-online': connected }">{{ connected ? "HEALTHY" : "DISCONNECTED" }}</span><span>{{ connected ? "服务状态正常" : "等待连接服务" }}</span></div>
          </article>
          <article class="metric-card">
            <div class="metric-top"><span class="metric-label">数据库</span><span class="metric-icon blue-icon"><el-icon><Coin /></el-icon></span></div>
            <div class="metric-value">{{ databaseCount }}<small> 个</small></div>
            <div class="metric-foot"><span class="metric-foot-icon"><el-icon><DataAnalysis /></el-icon></span><span>已创建的逻辑数据库</span></div>
          </article>
          <article class="metric-card">
            <div class="metric-top"><span class="metric-label">存储占用</span><span class="metric-icon violet-icon"><el-icon><Histogram /></el-icon></span></div>
            <div class="metric-value">{{ storageValue }}</div>
            <div class="metric-foot"><span>LSM + Value Log 估算</span></div>
          </article>
          <article class="metric-card">
            <div class="metric-top"><span class="metric-label">运行周期</span><span class="metric-icon amber-icon"><el-icon><Timer /></el-icon></span></div>
            <div class="metric-value uptime-value">{{ uptimeValue }}</div>
            <div class="metric-foot"><span>当前服务进程运行时间</span></div>
          </article>
        </div>

        <div class="content-grid">
        <section class="panel storage-panel">
            <div class="panel-heading"><div><h2>接口请求</h2><p>当前进程内累计请求次数</p></div><span class="request-total">{{ totalRequests.toLocaleString() }} <small>次</small></span></div>
          <el-alert v-if="statsError" :title="statsError" :type="statsError.startsWith('此实例未提供') ? 'info' : 'warning'" :closable="false" class="stats-warning" />
            <div v-if="operationRows.length" class="operation-list">
              <div v-for="operation in operationRows" :key="operation.name" class="operation-row">
                <div class="operation-label"><span>{{ operation.name }}</span><strong>{{ operation.count.toLocaleString() }}</strong></div>
                <div class="operation-track"><i :style="{ width: `${totalRequests ? Math.max(operation.count / totalRequests * 100, 2) : 0}%` }"></i></div>
              </div>
            </div>
            <div v-else class="activity-empty"><div class="empty-chart-icon"><el-icon><Histogram /></el-icon></div><strong>{{ connected ? "暂无接口请求" : "等待连接实例" }}</strong><span>{{ connected ? "开始使用 API 后将在此显示计数" : "连接后查看当前进程的接口统计" }}</span></div>
          </section>

          <section class="panel health-panel">
            <div class="panel-heading"><div><h2>服务状态</h2><p>HTTP API 健康检查</p></div><span class="check-badge">最近检查</span></div>
            <div class="health-score"><div class="score-ring" :class="{ 'ring-offline': !connected }"><span>{{ connected ? "OK" : "—" }}</span></div><div><strong>{{ connected ? "服务可用" : "尚未连接" }}</strong><p>{{ connected ? "健康检查返回正常" : "连接 ETSDB 实例以查看状态" }}</p></div></div>
            <div class="health-list"><div><span><i class="health-check" :class="{ muted: !connected }"></i>HTTP API</span><strong :class="{ muted: !connected }">{{ connected ? "正常" : "—" }}</strong></div><div><span><i class="health-check muted"></i>存储引擎</span><strong class="muted">未单独检查</strong></div><div><span><i class="health-check muted"></i>数据库状态</span><strong class="muted">未单独检查</strong></div></div>
            <div class="health-foot"><span>上次检查</span><strong>{{ lastUpdated || "等待连接" }}</strong></div>
          </section>
        </div>

        <section class="panel databases-panel">
          <div class="panel-heading db-heading"><div><h2>数据库</h2><p>实例中的逻辑数据库与基本信息</p></div><div class="db-tools"><el-input v-model="searchText" class="db-search" placeholder="搜索数据库" :prefix-icon="Search" clearable /><el-button class="view-all-button" @click="navigateTo('databases')">查看全部 <el-icon><Expand /></el-icon></el-button></div></div>
          <el-table :data="visibleDatabases.slice(0, 5)" height="100%" class="database-table" v-loading="busy" empty-text="连接实例后显示数据库列表">
            <el-table-column label="数据库名称" min-width="220"><template #default="scope"><div class="db-name-cell"><span class="db-table-icon"><el-icon><Coin /></el-icon></span><div><strong>{{ scope.row.name }}</strong><small>{{ scope.row.system ? "系统数据库" : `ID ${scope.row.id || "—"}` }}</small></div></div></template></el-table-column>
            <el-table-column prop="precision" label="精度" width="110"><template #default="scope"><span class="precision-tag">{{ scope.row.precision || "ms" }}</span></template></el-table-column>
            <el-table-column prop="retention" label="保留策略" min-width="135"><template #default="scope">{{ scope.row.retention || "无限" }}</template></el-table-column>
            <el-table-column prop="compression_window" label="压缩窗口" min-width="140"><template #default="scope">{{ scope.row.compression_window || "—" }}</template></el-table-column>
            <el-table-column label="状态" width="130"><template #default="scope"><span class="table-status"><i></i>{{ scope.row.state || "正常" }}</span></template></el-table-column>
          </el-table>
          <div class="table-footer"><span>显示 {{ Math.min(visibleDatabases.length, 5) }} / {{ visibleDatabases.length }} 个数据库</span><el-button v-if="visibleDatabases.length > 5" text type="primary" @click="navigateTo('databases')">查看全部数据库 <el-icon><Expand /></el-icon></el-button></div>
        </section>
        <footer class="page-footer"><span>© {{ new Date().getFullYear() }} 大连图扑物联科技有限公司</span><a href="https://www.iotopo.com" target="_blank" rel="noopener noreferrer">https://www.iotopo.com</a></footer>
      </section>

      <QueryWorkbench v-else-if="activeRouteName === 'query'" :connection="instanceConnection" :databases="databases" :connected="connected" @connect="connectionDialog = true" />
      <MonitoringPage v-else-if="activeRouteName === 'monitoring'" :connection="instanceConnection" :connected="connected" @connect="connectionDialog = true" />
      <section v-else class="page-content routed-page" :class="{ 'databases-page': activeRouteName === 'databases' }">
        <div class="page-heading"><div><div class="eyebrow"><span class="eyebrow-dot"></span> ETSDB WORKSPACE</div><h1>{{ activeNav }}</h1><p>{{ activeRouteName === "databases" ? "管理实例中的逻辑数据库。" : "此功能页面已接入导航，功能正在构建中。" }}</p></div><el-button v-if="activeRouteName === 'databases'" type="primary" :icon="Plus" class="primary-button" @click="createDatabase">新建数据库</el-button></div>
        <section v-if="activeRouteName === 'databases'" class="panel databases-panel full-databases-panel">
          <div class="panel-heading db-heading"><div><h2>数据库列表</h2><p>实例包含 {{ databases.length }} 个数据库，其中 {{ databaseCount }} 个用户数据库</p></div><el-input v-model="searchText" class="db-search" placeholder="搜索数据库" :prefix-icon="Search" clearable /></div>
          <el-table :data="visibleDatabases" height="100%" class="database-table" v-loading="busy" empty-text="连接实例后显示数据库列表">
            <el-table-column label="数据库名称" min-width="220"><template #default="scope"><div class="db-name-cell"><span class="db-table-icon"><el-icon><Coin /></el-icon></span><div><strong>{{ scope.row.name }}</strong><small>{{ scope.row.system ? "系统数据库" : `ID ${scope.row.id}` }}</small></div></div></template></el-table-column>
            <el-table-column prop="precision" label="精度" width="110" /><el-table-column prop="timezone" label="时区" min-width="140" /><el-table-column prop="retention" label="保留策略" min-width="145" /><el-table-column prop="compression_window" label="压缩窗口" min-width="145" /><el-table-column prop="state" label="状态" width="130" />
          </el-table>
        </section>
        <section v-else class="panel feature-placeholder"><div class="empty-chart-icon"><el-icon><Operation /></el-icon></div><strong>{{ activeNav }}功能正在接入</strong><span>当前可使用实例概览和数据库管理。</span><el-button text type="primary" @click="navigateTo('overview')">返回实例概览</el-button></section>
      </section>
    </main>

    <el-dialog v-model="aboutDialog" title="关于 ETSDB Studio" width="400px" class="about-dialog">
      <div class="about-content">
        <img :src="appIcon" alt="ETSDB Studio Logo" class="about-logo" draggable="false" />
        <h2>ETSDB Studio</h2>
        <dl class="about-details">
          <div><dt>版本号</dt><dd>{{ appInfo.version }}</dd></div>
          <div><dt>发布日期</dt><dd>{{ appInfo.releaseDate }}</dd></div>
        </dl>
        <p class="about-copyright">© {{ appInfo.releaseDate.slice(0, 4) }} {{ appInfo.copyright }}<br />保留所有权利</p>
      </div>
      <template #footer><el-button @click="aboutDialog = false">关闭</el-button></template>
    </el-dialog>

    <el-dialog v-model="connectionDialog" title="连接 ETSDB 实例" width="460px" class="connection-dialog">
      <p class="dialog-description">保存多个实例地址。密码和 Token 仅用于本次会话，不会写入配置文件。</p>
      <el-form label-position="top">
        <el-form-item label="已保存的实例" v-if="profiles.length"><el-select v-model="profileName" filterable allow-create default-first-option placeholder="选择或输入配置名称" @change="applyProfile"><el-option v-for="profile in profiles" :key="profile.name" :label="profile.name" :value="profile.name" /></el-select></el-form-item>
        <el-form-item v-else label="配置名称"><el-input v-model="profileName" placeholder="例如 本地开发实例" /></el-form-item>
        <el-form-item v-if="profiles.length" label="配置名称"><el-input v-model="profileName" placeholder="为当前连接命名" /></el-form-item>
        <el-form-item label="服务地址"><el-input v-model="apiBase" placeholder="http://127.0.0.1:8080" @keyup.enter="saveConnection"><template #prefix><el-icon><Connection /></el-icon></template></el-input></el-form-item>
        <el-form-item label="认证方式">
          <el-segmented
            v-model="authMode"
            class="auth-mode-segments"
            :options="[{ label: '匿名', value: 'anonymous' }, { label: '用户名密码', value: 'basic' }, { label: 'Token', value: 'token' }]"
            aria-label="选择认证方式"
            block
          />
        </el-form-item>
        <template v-if="authMode === 'basic'"><div class="form-grid"><el-form-item label="用户名"><el-input v-model="authUsername" placeholder="用户名" /></el-form-item><el-form-item label="密码"><el-input v-model="authPassword" type="password" show-password placeholder="密码" /></el-form-item></div></template>
        <el-form-item v-else-if="authMode === 'token'" label="Bearer Token"><el-input v-model="authToken" type="password" show-password placeholder="输入访问 Token" /></el-form-item>
        <p v-if="authMode !== 'anonymous'" class="credential-note">密码和 Token 不会保存。切换已保存的实例后，请重新填写凭据。</p>
      </el-form>
      <template #footer><el-button @click="connectionDialog = false">取消</el-button><el-button type="primary" class="primary-button" :loading="busy" @click="saveConnection">连接实例</el-button></template>
    </el-dialog>

    <el-dialog v-model="createDatabaseDialog" title="新建数据库" width="480px" class="connection-dialog">
      <p class="dialog-description">创建一个 ETSDB 逻辑数据库。</p>
      <el-form label-position="top" :model="databaseForm">
        <el-form-item label="数据库名称" required><el-input v-model="databaseForm.name" placeholder="例如 production_metrics" maxlength="128" /></el-form-item>
        <div class="form-grid"><el-form-item label="时间精度"><el-select v-model="databaseForm.precision"><el-option label="毫秒 (ms)" value="ms" /><el-option label="微秒 (us)" value="us" /><el-option label="纳秒 (ns)" value="ns" /><el-option label="秒 (s)" value="s" /></el-select></el-form-item><el-form-item label="时区"><el-input v-model="databaseForm.timezone" placeholder="UTC" /></el-form-item></div>
        <div class="form-grid"><el-form-item label="数据保留期"><el-input v-model="databaseForm.retention" placeholder="0 表示无限" /></el-form-item><el-form-item label="压缩窗口"><el-input v-model="databaseForm.compressionWindow" placeholder="1h" /></el-form-item></div>
      </el-form>
      <template #footer><el-button @click="createDatabaseDialog = false">取消</el-button><el-button type="primary" class="primary-button" :loading="creatingDatabase" :disabled="!databaseForm.name.trim()" @click="submitDatabase">创建数据库</el-button></template>
    </el-dialog>
  </div>
</template>

<style scoped>
.crumb-chevron { color: #b5becb; font-size: 14px; }
</style>
