<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { Service, type CurrentIdentity, type Database, type IdentityUser, type IdentityToken, type UserGrant } from "./mygo";
import { errorText, type Connection } from "./feature-api";
import { usePermissions } from "./use-permissions";

const props = defineProps<{ connection: Connection; connected: boolean; databases: Database[] }>();
const emit = defineEmits<{
  (event: "refresh-access"): void;
  (event: "token-created", secret: string): void;
}>();
const users = ref<IdentityUser[]>([]);
const currentIdentity = ref<CurrentIdentity | null>(null);
const loading = ref(false);
const saving = ref(false);
const failure = ref("");
const selected = ref<IdentityUser | null>(null);
const userDialog = ref(false);
const grantsDialog = ref(false);
const tokensDialog = ref(false);
const form = ref({ name: "", description: "", disabled: false });
const grants = ref<UserGrant[]>([{ role: "reader", database: "" }]);
const tokens = ref<IdentityToken[]>([]);
const tokenName = ref("");
const tokenExpiry = ref("");
const roles = [
  { value: "admin", label: "系统管理员", description: "管理整个实例和所有数据库" },
  { value: "db_admin", label: "数据库管理员", description: "管理指定数据库，包含配置、数据、备份和维护" },
  { value: "reader", label: "数据查看者", description: "查看库表信息并查询、计数数据" },
  { value: "writer", label: "数据写入者", description: "查看库信息并写入单条或批量数据" },
  { value: "operator", label: "运维人员", description: "查看统计，执行备份和压缩" },
];
const { can, error: permissionError } = usePermissions(() => props.connection, () => props.connected);
const databaseNames = computed(() => props.databases.filter(d => !d.system).map(d => d.name));
const roleLabels = new Map(roles.map(role => [role.value, role.label]));
function roleLabel(value: string) {
  return roleLabels.get(value) || value;
}
let epoch = 0;
let loadRequest = 0;
let tokenRequest = 0;

async function load() {
  const request = ++loadRequest;
  if (!props.connected) return;
  loading.value = true;
  failure.value = "";
  const connection: Connection = [...props.connection];
  try {
    const identity = await Service.currentIdentity(...connection);
    if (request !== loadRequest) return;
    currentIdentity.value = identity;
    const rows: IdentityUser[] = [];
    let after = "";
    do {
      const page = await Service.users(...connection, after);
      if (request !== loadRequest) return;
      rows.push(...(page.users ?? []));
      if (page.next && page.next === after) throw new Error("用户分页游标未前进");
      after = page.next || "";
    } while (after);
    users.value = rows;
  } catch (error) {
    if (request === loadRequest) {
      failure.value = errorText(error);
      emit("refresh-access");
    }
  } finally {
    if (request === loadRequest) loading.value = false;
  }
}

function openUser(user?: IdentityUser) {
  selected.value = user || null;
  form.value = { name: user?.name || "", description: user?.description || "", disabled: user?.disabled || false };
  grants.value = [{ role: "reader", database: "" }];
  userDialog.value = true;
}
function openGrants(user: IdentityUser) {
  selected.value = user;
  grants.value = user.grants.map(g => ({ ...g }));
  grantsDialog.value = true;
}
function normalizedGrants() {
  return grants.value.map(g => ({ role: g.role, ...(g.role === "admin" ? {} : { database: g.database?.trim() || "" }) }));
}
async function mutate(action: (connection: Connection) => Promise<void>) {
  if (saving.value) return;
  const current = epoch;
  const connection: Connection = [...props.connection];
  saving.value = true;
  failure.value = "";
  try {
    await action(connection);
    if (current !== epoch) return;
    await load();
    emit("refresh-access");
  } catch (error) {
    if (current !== epoch) return;
    failure.value = errorText(error);
    const user = selected.value;
    if (/HTTP 409\b|version.conflict/i.test(failure.value) && user && (userDialog.value || grantsDialog.value)) {
      try {
        const latest = await Service.user(...connection, user.id);
        if (current !== epoch) return;
        if (userDialog.value) openUser(latest);
        else openGrants(latest);
        failure.value = "用户已被其他操作修改，已载入最新信息，请核对并重新编辑后保存。";
      } catch (refreshError) {
        if (current !== epoch) return;
        failure.value += `。获取最新用户信息失败：${errorText(refreshError)}`;
      }
    }
    ElMessage.error(failure.value);
    emit("refresh-access");
  } finally {
    if (current === epoch) saving.value = false;
  }
}
async function saveUser() {
  const user = selected.value;
  const value = { ...form.value };
  const current = epoch;
  const requestedGrants = normalizedGrants();
  await mutate(async connection => {
    if (user) await Service.updateUser(...connection, user.id, value.name.trim(), value.description, value.disabled, user.version);
    else await Service.createUser(...connection, value.name.trim(), value.description, requestedGrants);
    if (current === epoch) userDialog.value = false;
  });
}
async function saveGrants() {
  const user = selected.value;
  if (!user) return;
  const current = epoch;
  const value = normalizedGrants();
  await mutate(async connection => {
    await Service.setUserGrants(...connection, user.id, user.version, value);
    if (current === epoch) grantsDialog.value = false;
  });
}
async function deleteUser(user: IdentityUser) {
  const current = epoch;
  try { await ElMessageBox.confirm(`删除用户“${user.name}”并撤销其全部 Token？`, "删除用户", { type: "warning" }); } catch { return; }
  if (current !== epoch) return;
  await mutate(async connection => { await Service.deleteUser(...connection, user.id, user.version); });
}
async function loadTokens(user: IdentityUser) {
  const request = ++tokenRequest;
  const connection: Connection = [...props.connection];
  try {
    const page = await Service.userTokens(...connection, user.id);
    if (request === tokenRequest && selected.value?.id === user.id) tokens.value = page.tokens ?? [];
  } catch (error) { if (request === tokenRequest) { failure.value = errorText(error); emit("refresh-access"); } }
}
function openTokens(user: IdentityUser) {
  selected.value = user;
  tokens.value = [];
  tokenName.value = "";
  tokenExpiry.value = "";
  tokensDialog.value = true;
  loadTokens(user);
}
async function createToken() {
  const user = selected.value;
  if (!user) return;
  const current = epoch;
  const name = tokenName.value.trim();
  const expiry = tokenExpiry.value;
  await mutate(async connection => {
    const created = await Service.createUserToken(...connection, user.id, name, expiry);
    if (current !== epoch) return;
    emit("token-created", created.secret);
    tokenName.value = "";
    await loadTokens(user);
  });
}
async function revokeToken(token: IdentityToken) {
  const user = selected.value;
  if (!user) return;
  const current = epoch;
  try { await ElMessageBox.confirm(`撤销 Token“${token.name}”？使用它的客户端将无法继续访问。`, "撤销 Token", { type: "warning" }); } catch { return; }
  if (current !== epoch) return;
  await mutate(async connection => { await Service.revokeUserToken(...connection, user.id, token.id); if (current === epoch) await loadTokens(user); });
}
function tokenStatus(token: IdentityToken) {
  if (token.revoked_at) return "已撤销";
  if (token.expires_at && Date.parse(token.expires_at) <= Date.now()) return "已过期";
  return "有效";
}
watch(() => [props.connection, props.connected] as const, () => {
  epoch++; loadRequest++; tokenRequest++;
  users.value = []; currentIdentity.value = null; tokens.value = []; failure.value = ""; saving.value = false;
  userDialog.value = false; grantsDialog.value = false; tokensDialog.value = false;
  if (props.connected) load();
}, { immediate: true });
onBeforeUnmount(() => { epoch++; loadRequest++; tokenRequest++; });
</script>

<template>
  <section class="page-content management-page">
    <div class="page-heading"><div><h1>用户与凭据</h1><p>管理实例用户、角色授权和访问 Token。<span v-if="currentIdentity">当前用户：{{ currentIdentity.user.name }} · Token：{{ currentIdentity.token.name }}</span></p></div><div class="heading-actions"><el-button :loading="loading" @click="load">刷新</el-button><el-button v-if="can('auth.users.manage')" type="primary" @click="openUser()">新增用户</el-button></div></div>
    <el-alert v-if="failure || permissionError" :title="failure || permissionError" type="warning" :closable="false" />
    <section class="panel management-list" v-loading="loading">
      <el-table :data="users" empty-text="暂无用户">
        <el-table-column label="用户" min-width="190"><template #default="{ row }"><strong>{{ row.name }}</strong><div class="identity-muted">{{ row.description || row.id }}</div></template></el-table-column>
        <el-table-column label="状态" width="95"><template #default="{ row }"><el-tag :type="row.disabled ? 'info' : 'success'">{{ row.disabled ? '已禁用' : '启用' }}</el-tag></template></el-table-column>
        <el-table-column label="角色授权" min-width="230"><template #default="{ row }"><el-tag v-for="(grant, index) in row.grants" :key="index" class="identity-grant">{{ roleLabel(grant.role) }}{{ grant.database ? ' · ' + grant.database : '' }}</el-tag></template></el-table-column>
        <el-table-column label="操作" width="250"><template #default="{ row }"><el-button v-if="can('auth.users.manage')" link type="primary" :disabled="saving" @click="openUser(row)">编辑</el-button><el-button v-if="can('auth.users.manage')" link type="primary" :disabled="saving" @click="openGrants(row)">授权</el-button><el-button v-if="can('auth.tokens.manage')" link type="primary" :disabled="saving" @click="openTokens(row)">Token</el-button><el-button v-if="can('auth.users.manage')" link type="danger" :disabled="saving" @click="deleteUser(row)">删除</el-button></template></el-table-column>
      </el-table>
    </section>
    <el-dialog v-model="userDialog" :title="selected ? '编辑用户' : '新增用户'" width="560px" :close-on-click-modal="false">
      <el-alert v-if="failure" :title="failure" type="warning" :closable="false" />
      <el-form label-position="top"><el-form-item label="用户名"><el-input v-model="form.name" maxlength="128" /></el-form-item><el-form-item label="说明"><el-input v-model="form.description" maxlength="2048" /></el-form-item><el-form-item v-if="selected" label="禁用用户"><el-switch v-model="form.disabled" /></el-form-item></el-form>
      <template v-if="!selected"><p>初始角色</p><div class="identity-grant-editor"><el-select v-model="grants[0]!.role"><el-option v-for="role in roles" :key="role.value" :label="role.label" :value="role.value"><div class="identity-role-option"><strong>{{ role.label }}</strong><span>{{ role.description }}</span></div></el-option></el-select><el-select v-if="grants[0]!.role !== 'admin'" v-model="grants[0]!.database" filterable allow-create default-first-option placeholder="数据库名称"><el-option v-for="name in databaseNames" :key="name" :label="name" :value="name" /></el-select></div><p class="identity-muted">创建后可添加多个角色，并在 Token 管理中生成访问凭据。</p></template>
      <template #footer><el-button @click="userDialog = false">取消</el-button><el-button type="primary" :loading="saving" @click="saveUser">保存</el-button></template>
    </el-dialog>
    <el-dialog v-model="grantsDialog" :title="'角色授权 · ' + (selected?.name || '')" width="650px" :close-on-click-modal="false">
      <el-alert v-if="failure" :title="failure" type="warning" :closable="false" />
      <div v-for="(grant, index) in grants" :key="index" class="identity-grant-editor"><el-select v-model="grant.role"><el-option v-for="role in roles" :key="role.value" :label="role.label" :value="role.value"><div class="identity-role-option"><strong>{{ role.label }}</strong><span>{{ role.description }}</span></div></el-option></el-select><el-select v-if="grant.role !== 'admin'" v-model="grant.database" filterable allow-create default-first-option placeholder="数据库名称"><el-option v-for="name in databaseNames" :key="name" :label="name" :value="name" /></el-select><el-button :disabled="grants.length === 1" @click="grants.splice(index, 1)">移除</el-button></div>
      <el-button @click="grants.push({ role: 'reader', database: '' })">添加授权</el-button><p class="identity-muted">多个授权取并集。系统管理员管理整个实例，其他角色需指定数据库。</p>
      <template #footer><el-button @click="grantsDialog = false">取消</el-button><el-button type="primary" :loading="saving" @click="saveGrants">保存授权</el-button></template>
    </el-dialog>
    <el-dialog v-model="tokensDialog" :title="'访问 Token · ' + (selected?.name || '')" width="780px" :close-on-click-modal="false">
      <el-table :data="tokens"><el-table-column prop="name" label="名称" min-width="140" /><el-table-column label="状态" width="90"><template #default="{ row }">{{ tokenStatus(row) }}</template></el-table-column><el-table-column label="到期时间" min-width="190"><template #default="{ row }">{{ row.expires_at ? new Date(row.expires_at).toLocaleString() : '不过期' }}</template></el-table-column><el-table-column width="80"><template #default="{ row }"><el-button link type="danger" :disabled="!!row.revoked_at || saving" @click="revokeToken(row)">撤销</el-button></template></el-table-column></el-table>
      <el-divider />
      <el-form label-position="top"><el-form-item label="新 Token 名称"><el-input v-model="tokenName" maxlength="128" placeholder="例如 studio-desktop" /></el-form-item><el-form-item label="到期时间（可选）"><el-date-picker v-model="tokenExpiry" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" placeholder="留空表示不过期" /></el-form-item></el-form>
      <template #footer><el-button @click="tokensDialog = false">关闭</el-button><el-button type="primary" :loading="saving" :disabled="!tokenName.trim()" @click="createToken">生成 Token</el-button></template>
    </el-dialog>
  </section>
</template>

<style scoped>
.identity-muted { color: #68778a; font-size: 12px; margin-top: 5px; overflow-wrap: anywhere; }
.identity-grant { margin: 3px 6px 3px 0; }
.identity-grant-editor { display: flex; gap: 10px; margin-bottom: 12px; }
.identity-grant-editor .el-select { flex: 1; min-width: 0; }
.identity-role-option { display: flex; flex-direction: column; gap: 3px; padding: 4px 0; white-space: normal; }
.identity-role-option span { color: #7b8796; font-size: 12px; line-height: 1.45; }
</style>
