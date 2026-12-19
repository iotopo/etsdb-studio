<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import { ElMessage, type FormInstance, type FormRules } from "element-plus";
import { Service } from "./mygo";
import type { Connection } from "./feature-api";
import { databaseDuration, durationUnits, newDatabaseForm, timezoneOptions } from "./database-form";

const visible = defineModel<boolean>({ required: true });
const props = defineProps<{ connection: Connection }>();
const emit = defineEmits<{ created: [] }>();
const form = ref(newDatabaseForm());
const formRef = ref<FormInstance>();
const submitting = ref(false);
const submitError = ref("");

function retentionDuration() {
  return databaseDuration(form.value.retention, form.value.retentionValue, form.value.retentionUnit);
}

function compressionDuration() {
  return databaseDuration(form.value.compressionWindow, form.value.compressionValue, form.value.compressionUnit, form.value.precision);
}

const rules: FormRules = {
  name: [{ required: true, whitespace: true, message: "请输入数据库名称", trigger: "blur" }],
  precision: [{ required: true, message: "请选择时间精度", trigger: "change" }],
  timezone: [{
    trigger: "change",
    async validator(_rule, value: string) {
      if (!value?.trim()) throw new Error("请选择或输入 IANA 时区名称");
      await Service.validateTimezone(value.trim());
    },
  }],
  retention: [{
    trigger: ["blur", "change"],
    validator(_rule, _value, callback) {
      try { retentionDuration(); callback(); } catch (error) { callback(error as Error); }
    },
  }],
  compressionWindow: [{
    trigger: ["blur", "change"],
    validator(_rule, _value, callback) {
      try { compressionDuration(); callback(); } catch (error) { callback(error as Error); }
    },
  }],
};

watch(visible, async (open) => {
  if (!open) return;
  form.value = newDatabaseForm();
  submitError.value = "";
  await nextTick();
  formRef.value?.clearValidate();
});

function validateDuration(field: "retention" | "compressionWindow") {
  void formRef.value?.validateField(field).catch(() => {});
}

async function submit() {
  if (submitting.value || !formRef.value) return;
  submitting.value = true;
  submitError.value = "";
  try {
    const valid = await formRef.value.validate().catch(() => false);
    if (!valid) return;
    const data = form.value;
    await Service.createDatabase(...props.connection, data.name.trim(), data.precision, data.timezone.trim(), retentionDuration(), compressionDuration());
    visible.value = false;
    ElMessage.success(`数据库「${data.name.trim()}」已创建`);
    emit("created");
  } catch (error) {
    submitError.value = error instanceof Error ? error.message : String(error);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <el-dialog v-model="visible" title="新建数据库" width="520px" align-center class="connection-dialog database-dialog"
    :close-on-click-modal="!submitting" :close-on-press-escape="!submitting" :show-close="!submitting">
    <el-form ref="formRef" :model="form" :rules="rules" :disabled="submitting" label-position="top" @submit.prevent="submit">
      <el-form-item label="数据库名称" prop="name">
        <el-input v-model="form.name" placeholder="例如 production_metrics" maxlength="128" aria-label="数据库名称" />
      </el-form-item>
      <div class="form-grid">
        <el-form-item label="时间精度" prop="precision">
          <el-select v-model="form.precision" aria-label="时间精度" @change="validateDuration('compressionWindow')">
            <el-option label="毫秒 (ms)" value="ms" /><el-option label="微秒 (us)" value="us" />
            <el-option label="纳秒 (ns)" value="ns" /><el-option label="秒 (s)" value="s" />
          </el-select>
        </el-form-item>
        <el-form-item label="时区" prop="timezone">
          <el-select v-model="form.timezone" filterable allow-create default-first-option placeholder="搜索或输入时区" aria-label="时区">
            <el-option v-for="zone in timezoneOptions" :key="zone.value" :label="zone.label" :value="zone.value" />
          </el-select>
        </el-form-item>
      </div>
      <el-form-item label="数据保留期" prop="retention">
        <el-select v-model="form.retention" aria-label="数据保留期">
          <el-option label="永久保留" value="0" /><el-option label="7 天" value="7d" />
          <el-option label="30 天" value="30d" /><el-option label="90 天" value="90d" />
          <el-option label="365 天" value="365d" /><el-option label="自定义" value="custom" />
        </el-select>
        <div v-if="form.retention === 'custom'" class="duration-inputs">
          <el-input-number v-model="form.retentionValue" :min="1" :max="Number.MAX_SAFE_INTEGER" :step="1" step-strictly controls-position="right" aria-label="保留期数值" @change="validateDuration('retention')" />
          <el-select v-model="form.retentionUnit" aria-label="保留期单位" @change="validateDuration('retention')">
            <el-option v-for="unit in durationUnits" :key="unit.value" :label="unit.label" :value="unit.value" />
          </el-select>
        </div>
        <p class="database-field-hint">超过保留期的数据将由后台定期清理。</p>
      </el-form-item>
      <el-form-item label="压缩窗口" prop="compressionWindow">
        <el-select v-model="form.compressionWindow" aria-label="压缩窗口">
          <el-option label="15 分钟" value="15m" /><el-option label="30 分钟" value="30m" />
          <el-option label="1 小时（默认）" value="1h" /><el-option label="6 小时" value="6h" />
          <el-option label="1 天" value="1d" /><el-option label="自定义" value="custom" />
        </el-select>
        <div v-if="form.compressionWindow === 'custom'" class="duration-inputs">
          <el-input-number v-model="form.compressionValue" :min="1" :max="Number.MAX_SAFE_INTEGER" :step="1" step-strictly controls-position="right" aria-label="压缩窗口数值" @change="validateDuration('compressionWindow')" />
          <el-select v-model="form.compressionUnit" aria-label="压缩窗口单位" @change="validateDuration('compressionWindow')">
            <el-option v-for="unit in durationUnits" :key="unit.value" :label="unit.label" :value="unit.value" />
          </el-select>
        </div>
        <p class="database-field-hint">数据按此时间窗口组织压缩，创建后不可修改。</p>
      </el-form-item>
      <el-alert v-if="submitError" :title="submitError" type="error" :closable="false" show-icon />
    </el-form>
    <template #footer>
      <el-button :disabled="submitting" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="submit">创建数据库</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.database-field-hint { width: 100%; margin: 6px 0 0; color: #8793a3; font-size: 12px; line-height: 18px; }
.duration-inputs { display: grid; grid-template-columns: minmax(0, 1fr) 100px; gap: 8px; width: 100%; margin-top: 8px; }
.duration-inputs .el-input-number { width: 100%; }
.duration-inputs :deep(.el-input__wrapper),
.duration-inputs :deep(.el-select__wrapper) { min-height: 32px; height: 32px; }
:deep(.el-form-item__label) { font-size: 14px; }
:deep(.el-input__inner) { font-size: 14px; }
</style>
