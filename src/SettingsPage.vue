<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";
import { ElMessage } from "element-plus";
import { Service } from "./mygo";
import { errorText, type Connection } from "./feature-api";
import { usePermissions } from "./use-permissions";

const props = defineProps<{ connection: Connection; connected: boolean }>();
const config = ref({ enabled: false, interval: "10s", retention: "168h" });
const loading = ref(false);
const saving = ref(false);
const loaded = ref(false);
const failure = ref("");
const { can, error: permissionError } = usePermissions(
  () => props.connection,
  () => props.connected,
);
let request = 0;

async function load() {
  const current = ++request;
  loaded.value = false;
  failure.value = "";
  if (!props.connected) {
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const result = await Service.monitoring(...props.connection);
    if (current !== request) return;
    config.value = result;
    loaded.value = true;
  } catch (error) {
    if (current === request) failure.value = errorText(error);
  } finally {
    if (current === request) loading.value = false;
  }
}

function seconds(value: string) {
  const tokens = value.match(/(?:\d+(?:\.\d+)?)(?:h|ms|m|ns|us|µs|s)/g);
  if (!tokens || tokens.join("") !== value) return NaN;
  const units: Record<string, number> = {
    h: 3600,
    m: 60,
    s: 1,
    ms: 0.001,
    us: 0.000001,
    µs: 0.000001,
    ns: 0.000000001,
  };
  return tokens.reduce(
    (total, token) =>
      total + parseFloat(token) * (units[token.replace(/[\d.]/g, "")] ?? NaN),
    0,
  );
}

async function save() {
  if (saving.value || !loaded.value) return;
  const interval = seconds(config.value.interval.trim());
  const retention = seconds(config.value.retention.trim());
  if (
    !Number.isFinite(interval) ||
    interval < 1 ||
    !Number.isFinite(retention) ||
    retention < interval
  ) {
    failure.value =
      "采集间隔至少为 1 秒，保留期须大于或等于采集间隔。支持 10s、1m、168h 等格式。";
    return;
  }
  saving.value = true;
  const current = request;
  failure.value = "";
  try {
    await Service.setMonitoring(...props.connection, {
      enabled: config.value.enabled,
      interval: config.value.interval.trim(),
      retention: config.value.retention.trim(),
    });
    if (current === request) ElMessage.success("监控配置已保存");
  } catch (error) {
    if (current === request) failure.value = errorText(error);
  } finally {
    saving.value = false;
  }
}
watch(() => [props.connection, props.connected], load, { immediate: true });
onBeforeUnmount(() => {
  request++;
});
</script>

<template>
  <section class="page-content management-page">
    <div class="page-heading">
      <div>
        <h1>服务设置</h1>
        <p>配置实例内部监控数据的采集与保留策略。</p>
      </div>
      <el-button
        :disabled="!connected || saving"
        :loading="loading"
        @click="load"
        >刷新</el-button
      >
    </div>
    <el-alert
      v-if="!connected"
      title="连接 ETSDB 实例后可查看服务设置。"
      type="info"
      :closable="false"
    />
    <el-alert
      v-if="failure || permissionError"
      :title="failure || permissionError"
      type="error"
      :closable="false"
    />
    <section v-if="connected" class="panel settings-panel" v-loading="loading">
      <h2>内部监控</h2>
      <el-form
        label-position="top"
        :disabled="saving || !loaded || !can('monitoring.configure')"
        @submit.prevent="save"
      >
        <el-form-item label="历史采样"
          ><el-switch
            v-model="config.enabled"
            active-text="开启"
            inactive-text="关闭"
        /></el-form-item>
        <div class="form-grid">
          <el-form-item label="采集间隔"
            ><el-input v-model="config.interval" placeholder="例如 10s" /><small
              class="management-muted"
              >至少 1 秒，例如 10s、1m。</small
            ></el-form-item
          >
          <el-form-item label="数据保留期"
            ><el-input
              v-model="config.retention"
              placeholder="例如 168h"
            /><small class="management-muted"
              >例如 24h（1 天）、168h（7 天）。</small
            ></el-form-item
          >
        </div>
        <el-button type="primary" :loading="saving" @click="save"
          >保存配置</el-button
        >
      </el-form>
      <p v-if="loaded && !can('monitoring.configure')" class="management-muted">
        当前凭据仅可查看监控配置。
      </p>
    </section>
  </section>
</template>
