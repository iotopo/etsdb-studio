import { defineComponent, h } from "vue";
import { createRouter, createWebHashHistory } from "vue-router";

export const navRoutes = [
  { path: "/", name: "overview", label: "实例概览" },
  { path: "/databases", name: "databases", label: "数据库" },
  { path: "/query", name: "query", label: "查询工作台" },
  { path: "/monitoring", name: "monitoring", label: "监控分析" },
  { path: "/backups", name: "backups", label: "备份与恢复" },
  { path: "/maintenance", name: "maintenance", label: "维护任务" },
  { path: "/settings", name: "settings", label: "服务设置" },
  { path: "/users", name: "users", label: "用户与凭据" },
] as const;

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    ...navRoutes.map((item) => ({
      path: item.path,
      name: item.name,
      component: defineComponent({ render: () => h("div") }),
    })),
    {
      path: "/databases/:database",
      name: "database-detail",
      component: defineComponent({ render: () => h("div") }),
    },
    {
      path: "/databases/:database/tables/:table",
      name: "table-detail",
      component: defineComponent({ render: () => h("div") }),
    },
  ],
});
