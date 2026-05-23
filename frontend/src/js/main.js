// main.js — client-side router

import { renderSetup } from "./pages/setup.js";
import { renderLogin } from "./pages/login.js";
import { renderDashboard } from "./pages/dashboard.js";
import { renderApps } from "./pages/apps.js";
import { renderTasks } from "./pages/tasks.js";
import { renderLogs } from "./pages/logs.js";
import { api } from "./api.js";

const app = document.getElementById("app");

const routes = {
  "/setup": renderSetup,
  "/login": renderLogin,
  "/": renderDashboard,
  "/apps": renderApps,
  "/tasks": renderTasks,
  "/logs": renderLogs,
};

function nav(path) {
  window.location.hash = "#" + path;
}

async function route() {
  const hash = window.location.hash.replace(/^#/, "") || "/";
  const path = hash.split("?")[0];

  // Check auth status before routing
  let status;
  try {
    status = await api.get("/api/auth/status");
  } catch {
    status = { setup_done: false, logged_in: false };
  }

  if (!status.setup_done && path !== "/setup") {
    nav("/setup");
    return;
  }
  if (status.setup_done && !status.logged_in && path !== "/login") {
    nav("/login");
    return;
  }
  if (status.logged_in && (path === "/login" || path === "/setup")) {
    nav("/");
    return;
  }

  const render = routes[path] || routes["/"];
  app.innerHTML = "";
  await render(app, nav);
}

window.addEventListener("hashchange", route);
route();
