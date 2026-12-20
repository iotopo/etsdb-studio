<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import {
  Aim, ArrowLeft, Coin, Connection, DataAnalysis, Expand,
  FolderOpened, HelpFilled, Histogram, Monitor, Operation, Plus, Refresh,
  Search, Setting, Timer, Tools, TrendCharts,
} from "@element-plus/icons-vue";
import { ElMessage } from "element-plus";
import { Service, type Database, type InitializedIdentity } from "./mygo";
import appIcon from "../resources/icon.png";
import { appInfo } from "./app-info";
import { useRoute, useRouter } from "vue-router";
import { navRoutes } from "./router";
import QueryWorkbench from "./QueryWorkbench.vue";
import MonitoringPage from "./MonitoringPage.vue";
import CreateDatabaseDialog from "./CreateDatabaseDialog.vue";
import DatabasesPage from "./DatabasesPage.vue";
import SettingsPage from "./SettingsPage.vue";
import MaintenancePage from "./MaintenancePage.vue";
import BackupsPage from "./BackupsPage.vue";
import UsersPage from "./UsersPage.vue";
import AuthSetup from "./AuthSetup.vue";
import type { Connection as InstanceConnection } from "./feature-api";

type DatabaseRow = Database;
type ConnectionProfile = { name: string; baseURL: string; username: string; authMode: "anonymous" | "basic" | "token"; rememberAuth: boolean };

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
      return [{ name: item.name, baseURL: item.baseURL, username, authMode, rememberAuth: item.rememberAuth === true }];
    });
  } catch {
    return [];
  }
}

const savedProfiles = loadProfiles();
const profiles = ref<ConnectionProfile[]>(savedProfiles);
const profileName = ref(localStorage.getItem("etsdb-active-profile") || "本地实例");
const instanceName = ref(profileName.value);
const apiBase = ref(localStorage.getItem("etsdb-api-base") || "http://127.0.0.1:8381");
const authUsername = ref(localStorage.getItem("etsdb-auth-username") || "");
const authPassword = ref("");
const authToken = ref("");
const rememberAuth = ref(savedProfiles.find(profile => profile.name === profileName.value)?.rememberAuth ?? false);
const credentialBusy = ref(false);
const credentialError = ref("");
let credentialRequest = 0;
const authMode = ref<"anonymous" | "basic" | "token">(savedProfiles.find(profile => profile.name === profileName.value)?.authMode ?? (authUsername.value ? "basic" : "anonymous"));
const instanceConnection = ref<InstanceConnection>([apiBase.value, authUsername.value, "", ""]);
const connected = ref(false);
const busy = ref(false);
const connectionDialog = ref(false);
const createDatabaseDialog = ref(false);
const isSidebarCollapsed = ref(false);
const aboutDialog = ref(false);
const databases = ref<DatabaseRow[]>([]);
const stats = ref<Record<string, unknown>>({});
const lastUpdated = ref("");
const errorMessage = ref("");
const statsError = ref("");
const canManageUsers = ref(false);
const canInitializeAuth = ref(false);
const externalAuth = ref(false);
const initializingAuth = ref(false);
const initializeError = ref("");
const initialSecret = ref("");
const initialAdminName = ref("");
const initialSecretDialog = ref(false);
const generatedTokenSecret = ref("");
const generatedTokenDialog = ref(false);
const accessLoaded = ref(false);
const accessError = ref("");
const searchText = ref("");
let refreshSequence = 0;
let connectionEpoch = 0;
const route = useRoute();
const router = useRouter();
const activeRouteName = computed(() => {
  if (route.name === "database-detail" || route.name === "table-detail") return "databases";
  return String(route.name || "overview");
});
const detailDatabase = computed(() => String(route.params.database ?? ""));
const detailTable = computed(() => String(route.params.table ?? ""));
const activeNav = computed(() => navRoutes.find((item) => item.name === activeRouteName.value)?.label || "实例概览");
const isOverview = computed(() => activeRouteName.value === "overview");

function navigateTo(name: string) {
  const target = navRoutes.find((item) => item.label === name || item.name === name);
  if (target?.name === "users" && !canManageUsers.value) return;
  if (target) router.push({ name: target.name });
}

async function applyProfile(name: string) {
  const profile = profiles.value.find((item) => item.name === name);
  if (!profile) return;
  apiBase.value = profile.baseURL;
  authUsername.value = profile.username;
  authPassword.value = "";
  authToken.value = "";
  authMode.value = profile.authMode;
  rememberAuth.value = profile.rememberAuth;
  await restoreCredential(profile);
}

async function restoreCredential(profile: ConnectionProfile) {
  const request = ++credentialRequest;
  credentialError.value = "";
  credentialBusy.value = false;
  if (!profile.rememberAuth || profile.authMode === "anonymous") return;
  credentialBusy.value = true;
  try {
    const secret = await Service.savedCredential(profile.name, profile.baseURL, profile.authMode, profile.username);
    if (request !== credentialRequest || profileName.value !== profile.name || apiBase.value !== profile.baseURL ||
        authMode.value !== profile.authMode || authUsername.value !== profile.username || authPassword.value || authToken.value) return;
    if (profile.authMode === "basic") authPassword.value = secret;
    else authToken.value = secret;
    if (!secret) credentialError.value = "已保存的认证信息不存在，请重新输入后连接。";
  } catch (error) {
    if (request === credentialRequest) credentialError.value = String(error);
  } finally {
    if (request === credentialRequest) credentialBusy.value = false;
  }
}

function updateRememberedProfile(profile: ConnectionProfile, remembered: boolean) {
  profiles.value = profiles.value.map(item => item.name === profile.name && item.baseURL === profile.baseURL &&
    item.authMode === profile.authMode && item.username === profile.username ? { ...item, rememberAuth: remembered } : item);
  localStorage.setItem("etsdb-connection-profiles", JSON.stringify(profiles.value));
}

async function clearSavedCredential() {
  const profile = profiles.value.find(item => item.name === profileName.value);
  if (!profile || profile.authMode === "anonymous") return;
  credentialRequest++;
  credentialBusy.value = true;
  credentialError.value = "";
  try {
    await Service.deleteCredential(profile.name, profile.baseURL, profile.authMode, profile.username);
    updateRememberedProfile(profile, false);
    if (profileName.value === profile.name) {
      rememberAuth.value = false;
      authPassword.value = "";
      authToken.value = "";
    }
    ElMessage.success("已清除保存的认证信息");
  } catch (error) { credentialError.value = String(error); }
  finally { credentialBusy.value = false; }
}

async function saveInitialCredential() {
  if (credentialBusy.value) return;
  const profile = profiles.value.find(item => item.name === instanceName.value);
  if (!profile || profile.authMode !== "token" || instanceConnection.value[3] !== initialSecret.value) return;
  credentialBusy.value = true;
  try {
    await Service.saveCredential(profile.name, profile.baseURL, profile.authMode, profile.username, initialSecret.value);
    updateRememberedProfile(profile, true);
    rememberAuth.value = true;
    ElMessage.success("已保存认证信息，下次启动将自动连接");
  } catch (error) { ElMessage.error(String(error)); }
  finally { credentialBusy.value = false; }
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
  if (initializingAuth.value) return;
  const sequence = ++refreshSequence;
  busy.value = true;
  errorMessage.value = "";
  statsError.value = "";
  accessError.value = "";
  try {
    const connection = instanceConnection.value;
    const health = await Service.health(...connection);
    const [databaseList, instanceStats, userAccess] = await Promise.all([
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
      Service.capabilities(...connection).then(async (capabilities) => {
        if (!capabilities.user_management.builtin) return { manage: false, initialize: false, external: capabilities.authentication.provider === "custom" };
        if (capabilities.authentication.required === false) return { manage: false, initialize: true, external: false };
        const permissions = await Service.permissions(...connection, "", "");
        return { manage: (permissions ?? []).includes("auth.users.read"), initialize: false, external: false };
      }).catch((error) => {
        if (sequence === refreshSequence) accessError.value = error instanceof Error ? error.message : "用户管理能力查询失败";
        if (/HTTP (401|403)\b/.test(String(error))) return { manage: false, initialize: false, external: false };
        return null;
      }),
    ]);
    if (sequence !== refreshSequence) return;
    connected.value = health.status === "ok";
    if (userAccess) {
      canManageUsers.value = userAccess.manage;
      canInitializeAuth.value = userAccess.initialize;
      externalAuth.value = userAccess.external;
      accessLoaded.value = true;
    }
    databases.value = (databaseList || []) as DatabaseRow[];
    stats.value = (instanceStats || {}) as Record<string, unknown>;
    lastUpdated.value = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
    return connected.value;
  } catch (error) {
    if (sequence !== refreshSequence) return;
    connected.value = false;
    canManageUsers.value = false;
    canInitializeAuth.value = false;
    externalAuth.value = false;
    accessLoaded.value = true;
    databases.value = [];
    stats.value = {};
    errorMessage.value = error instanceof Error ? error.message : "连接失败，请检查服务地址";
    if (/HTTP 401\b/.test(errorMessage.value)) {
      errorMessage.value = "认证失败，凭据可能已过期或被撤销，请重新输入密码或 Token。";
      connectionDialog.value = true;
    }
    return false;
  } finally {
    if (sequence === refreshSequence) busy.value = false;
  }
}

async function saveConnection() {
  if (credentialBusy.value || busy.value) return;
  credentialError.value = "";
  credentialRequest++;
  const epoch = connectionEpoch + 1;
  connectionEpoch++;
  initializingAuth.value = false;
  initializeError.value = "";
  initialSecret.value = "";
  initialSecretDialog.value = false;
  generatedTokenSecret.value = "";
  generatedTokenDialog.value = false;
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
  const previousProfile = profiles.value.find(item => item.name === profileName.value.trim());
  const shouldRemember = rememberAuth.value && authMode.value !== "anonymous";
  const profile = { name: profileName.value.trim() || "未命名实例", baseURL: apiBase.value, username: authUsername.value, authMode: authMode.value,
    rememberAuth: previousProfile?.rememberAuth === true && previousProfile.baseURL === apiBase.value &&
      previousProfile.authMode === authMode.value && previousProfile.username === authUsername.value };
  const secret = authMode.value === "basic" ? authPassword.value : authToken.value;
  profiles.value = [...profiles.value.filter((item) => item.name !== profile.name), profile];
  localStorage.setItem("etsdb-connection-profiles", JSON.stringify(profiles.value));
  localStorage.setItem("etsdb-active-profile", profile.name);
  localStorage.setItem("etsdb-api-base", apiBase.value);
  localStorage.setItem("etsdb-auth-username", authUsername.value);
  connected.value = false;
  canManageUsers.value = false;
  canInitializeAuth.value = false;
  externalAuth.value = false;
  accessLoaded.value = false;
  accessError.value = "";
  databases.value = [];
  stats.value = {};
  instanceName.value = profile.name;
  profileName.value = profile.name;
  instanceConnection.value = [apiBase.value, authUsername.value, authPassword.value, authToken.value];
  connectionDialog.value = false;
  const success = await refreshData();
  if (!success || epoch !== connectionEpoch) return;
  credentialBusy.value = true;
  try {
    if (shouldRemember) {
      await Service.saveCredential(profile.name, profile.baseURL, profile.authMode, profile.username, secret);
      updateRememberedProfile(profile, true);
    }
    if (previousProfile?.rememberAuth && (!shouldRemember || previousProfile.baseURL !== profile.baseURL ||
        previousProfile.authMode !== profile.authMode || previousProfile.username !== profile.username)) {
      await Service.deleteCredential(previousProfile.name, previousProfile.baseURL, previousProfile.authMode, previousProfile.username);
    }
    if (!shouldRemember) updateRememberedProfile(profile, false);
  } catch (error) { ElMessage.error(`连接成功，但认证信息保存失败。${String(error)}`); }
  finally { credentialBusy.value = false; }
}

async function initializeAuth(name: string) {
  if (!connected.value || !canInitializeAuth.value || initializingAuth.value) return;
  const epoch = connectionEpoch;
  const connection: InstanceConnection = [...instanceConnection.value];
  initializingAuth.value = true;
  initializeError.value = "";
  refreshSequence++;
  busy.value = false;
  try {
    const created = await Service.initializeAuth(...connection, name);
    if (epoch !== connectionEpoch) return;
    completeAuthSetup(created, connection);
  } catch (error) {
    if (epoch === connectionEpoch) initializeError.value = error instanceof Error ? error.message : String(error);
  } finally {
    if (epoch === connectionEpoch) {
      initializingAuth.value = false;
      refreshData();
    }
  }
}

function completeAuthSetup(created: InitializedIdentity, connection: InstanceConnection) {
  if (!connection.every((value, index) => value === instanceConnection.value[index])) return;
  apiBase.value = connection[0];
  profileName.value = instanceName.value;
  authMode.value = "token";
  authUsername.value = "";
  authPassword.value = "";
  authToken.value = created.secret;
  saveConnection();
  initialAdminName.value = created.user.name;
  initialSecret.value = created.secret;
  initialSecretDialog.value = true;
}

async function copyInitialSecret() {
  try { await navigator.clipboard.writeText(initialSecret.value); ElMessage.success("Token 已复制"); }
  catch { ElMessage.info("请从文本框手动复制 Token"); }
}

function showGeneratedToken(secret: string) {
  generatedTokenSecret.value = secret;
  generatedTokenDialog.value = true;
}

async function copyGeneratedToken() {
  try { await navigator.clipboard.writeText(generatedTokenSecret.value); ElMessage.success("Token 已复制"); }
  catch { ElMessage.info("请从文本框手动复制 Token"); }
}

function createDatabase() {
  createDatabaseDialog.value = true;
}

watch([() => route.name, canManageUsers, accessLoaded], () => {
  if (route.name === "users" && accessLoaded.value && !canManageUsers.value) {
    router.replace({ name: "settings" });
  }
});
onMounted(async () => {
  const epoch = connectionEpoch;
  const profile = profiles.value.find(item => item.name === profileName.value);
  if (profile) {
    apiBase.value = profile.baseURL;
    authUsername.value = profile.username;
    await restoreCredential(profile);
    if (profileName.value !== profile.name || apiBase.value !== profile.baseURL || authMode.value !== profile.authMode ||
        authUsername.value !== profile.username) return;
  }
  if (epoch !== connectionEpoch) return;
  instanceConnection.value = [apiBase.value, authUsername.value, authPassword.value, authToken.value];
  if (authMode.value !== "anonymous" && !authPassword.value && !authToken.value) {
    connectionDialog.value = true;
    return;
  }
  await refreshData();
});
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
        <el-menu-item v-if="canManageUsers" index="users"><el-icon><Setting /></el-icon><span>用户与凭据</span></el-menu-item>
      </el-menu>

      <div class="sidebar-bottom">
        <el-tooltip content="帮助与关于" placement="right" :disabled="!isSidebarCollapsed">
          <button type="button" class="about-button" aria-label="帮助与关于" @click="aboutDialog = true">
            <el-icon><HelpFilled /></el-icon><span>帮助与关于</span>
          </button>
        </el-tooltip>
      </div>
    </aside>

    <main class="main-area" :class="{ 'has-auth-notice': connected && (canInitializeAuth || externalAuth) }">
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
          <el-button v-if="detailDatabase" class="database-back-button" text :icon="ArrowLeft" :aria-label="detailTable ? '返回数据表列表' : '返回数据库列表'" :title="detailTable ? '返回数据表列表' : '返回数据库列表'" @click="router.push(detailTable ? { name: 'database-detail', params: { database: detailDatabase } } : { name: 'databases' })" />
          <nav class="breadcrumbs" aria-label="面包屑">
            <span>工作区</span><span class="crumb-chevron">/</span>
            <template v-if="detailDatabase">
              <router-link :to="{ name: 'databases' }">数据库</router-link><span class="crumb-chevron">/</span>
              <template v-if="detailTable"><router-link :to="{ name: 'database-detail', params: { database: detailDatabase } }">{{ detailDatabase }}</router-link><span class="crumb-chevron">/</span><strong :title="detailTable">{{ detailTable }}</strong></template>
              <strong v-else :title="detailDatabase">{{ detailDatabase }}</strong>
            </template>
            <strong v-else>{{ activeNav }}</strong>
          </nav>
        </div>
      </header>
      <el-alert v-if="accessError" :title="accessError" type="warning" :closable="false" show-icon />
      <AuthSetup v-if="connected && canInitializeAuth" :pending="initializingAuth" :error="initializeError" @initialize="initializeAuth" />
      <el-alert v-if="connected && externalAuth" class="auth-provider-notice" title="此实例使用外部认证，管理员和访问凭据由服务端应用配置。如需在 Studio 中创建管理员，请在服务端启用 ETSDB 内置认证。" type="info" :closable="false" show-icon />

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
      <DatabasesPage v-else-if="activeRouteName === 'databases'" :connection="instanceConnection" :connected="connected" :databases="databases" :busy="busy" @create="createDatabase" @refresh="refreshData" />
      <SettingsPage v-else-if="activeRouteName === 'settings'" :connection="instanceConnection" :connected="connected" />
      <MaintenancePage v-else-if="activeRouteName === 'maintenance'" :connection="instanceConnection" :connected="connected" :databases="databases" />
      <BackupsPage v-else-if="activeRouteName === 'backups'" :connection="instanceConnection" :connected="connected" :databases="databases" @refresh="refreshData" />
      <UsersPage v-else-if="activeRouteName === 'users' && canManageUsers" :connection="instanceConnection" :connected="connected" :databases="databases" @refresh-access="refreshData" @token-created="showGeneratedToken" />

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
      <p class="dialog-description">保存多个实例地址，可选择将密码或 Token 保存到系统凭据管理器。</p>
      <el-alert v-if="credentialError" :title="credentialError" type="warning" :closable="false" />
      <el-form label-position="top" :disabled="credentialBusy || busy">
        <el-form-item label="已保存的实例" v-if="profiles.length"><el-select v-model="profileName" filterable allow-create default-first-option placeholder="选择或输入配置名称" @change="applyProfile"><el-option v-for="profile in profiles" :key="profile.name" :label="profile.name" :value="profile.name" /></el-select></el-form-item>
        <el-form-item v-else label="配置名称"><el-input v-model="profileName" placeholder="例如 本地开发实例" /></el-form-item>
        <el-form-item v-if="profiles.length" label="配置名称"><el-input v-model="profileName" placeholder="为当前连接命名" /></el-form-item>
        <el-form-item label="服务地址"><el-input v-model="apiBase" placeholder="http://127.0.0.1:8381" @keyup.enter="saveConnection"><template #prefix><el-icon><Connection /></el-icon></template></el-input></el-form-item>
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
        <div v-if="authMode !== 'anonymous'" class="credential-actions">
          <el-checkbox v-model="rememberAuth" :disabled="credentialBusy">记住认证信息</el-checkbox>
          <el-button v-if="profiles.find(item => item.name === profileName)?.rememberAuth" text type="primary" :loading="credentialBusy" @click="clearSavedCredential">清除已保存凭据</el-button>
          <p class="credential-note">连接成功后保存到当前系统用户的凭据管理器，下次启动自动连接。</p>
        </div>
      </el-form>
      <template #footer><el-button @click="connectionDialog = false">取消</el-button><el-button type="primary" class="primary-button" :loading="busy || credentialBusy" @click="saveConnection">连接实例</el-button></template>
    </el-dialog>

    <el-dialog v-model="initialSecretDialog" title="保存管理员 Token" width="650px" :close-on-click-modal="false" @closed="initialSecret = ''">
      <p>管理员“{{ initialAdminName }}”已创建，当前会话已自动使用此 Token 连接。</p>
      <p>请复制保存 Token，也可保存到本机供下次自动连接使用。</p>
      <el-input :model-value="initialSecret" readonly type="textarea" :rows="3" />
      <template #footer><el-button @click="initialSecretDialog = false">关闭</el-button><el-button :loading="credentialBusy" @click="saveInitialCredential">保存到本机并自动连接</el-button><el-button type="primary" @click="copyInitialSecret">复制 Token</el-button></template>
    </el-dialog>

    <CreateDatabaseDialog v-model="createDatabaseDialog" :connection="instanceConnection" @created="refreshData" />
    <el-dialog v-model="generatedTokenDialog" title="保存新 Token" width="650px" :close-on-click-modal="false" @closed="generatedTokenSecret = ''">
      <p>完整 Token 只显示这一次。请复制并保存到客户端，关闭后无法再次查看。</p>
      <el-input :model-value="generatedTokenSecret" readonly type="textarea" :rows="3" />
      <template #footer><el-button @click="generatedTokenDialog = false">关闭</el-button><el-button type="primary" @click="copyGeneratedToken">复制 Token</el-button></template>
    </el-dialog>
  </div>
</template>

<style scoped>
.crumb-chevron { color: #b5becb; font-size: 14px; }
.main-area.has-auth-notice { display: flex; flex-direction: column; height: 100vh; }
.has-auth-notice > .topbar { flex-shrink: 0; }
.has-auth-notice > .page-content { flex: 1; min-height: 0; height: auto; width: 100%; }
.auth-provider-notice { flex-shrink: 0; width: auto; margin: 12px 28px 0; }
</style>
