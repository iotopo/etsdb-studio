import { createApp } from "vue";
import "./style.css";
import "element-plus/theme-chalk/el-message.css";
import App from "./App.vue";
import { router } from "./router";

createApp(App).use(router).mount("#app");
