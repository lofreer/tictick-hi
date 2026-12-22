import { createPinia } from "pinia";
import { createApp } from "vue";

import App from "@/App.vue";
import { installSessionGuard } from "@/stores/sessionGuard";
import { i18n } from "@/i18n";
import { router } from "@/router";
import "@/styles/tokens.css";
import "@/styles/global.css";
import "@/styles/responsive.css";
import "@/styles/workspace.css";
import "@/styles/sticky-columns.css";

const app = createApp(App);

app.use(createPinia());
app.use(i18n);
app.use(router);
installSessionGuard(router);

app.mount("#app");

