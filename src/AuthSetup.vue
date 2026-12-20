<script setup lang="ts">
import { ref } from "vue";

defineProps<{ pending: boolean; error: string }>();
const emit = defineEmits<{ (event: "initialize", name: string): void }>();
const dialog = ref(true);
const name = ref("admin");
</script>

<template>
  <section class="auth-setup">
    <div><strong>此实例尚未初始化管理员</strong><p>创建首个管理员后，使用 Token 访问实例并管理用户。</p></div>
    <el-button type="primary" @click="dialog = true">创建管理员</el-button>
    <el-dialog v-model="dialog" title="创建首个管理员" width="500px" :close-on-click-modal="false" :close-on-press-escape="!pending" :show-close="!pending">
      <p>创建成功后，Studio 会自动使用管理员 Token 连接，并显示完整 Token 供保存。</p>
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
      <el-form label-position="top" @submit.prevent="!pending && name.trim() && emit('initialize', name.trim())">
        <el-form-item label="管理员用户名"><el-input v-model="name" maxlength="128" :disabled="pending" placeholder="输入管理员用户名" /></el-form-item>
      </el-form>
      <template #footer><el-button :disabled="pending" @click="dialog = false">取消</el-button><el-button type="primary" :loading="pending" :disabled="!name.trim()" @click="emit('initialize', name.trim())">创建并连接</el-button></template>
    </el-dialog>
  </section>
</template>

<style scoped>
.auth-setup { display: flex; flex-shrink: 0; align-items: center; justify-content: space-between; gap: 16px; margin: 12px 28px 0; padding: 12px 16px; border: 1px solid #d5e4f5; border-radius: 10px; background: #f2f7fd; }
.auth-setup p { color: #68778a; margin: 6px 0 0; font-size: 13px; }
.auth-setup :deep(.el-form) { margin-top: 20px; }
</style>
