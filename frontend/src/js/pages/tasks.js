// tasks.js — task management page
import { api } from "../api.js";
import { navbar } from "./navbar.js";
import { setupNavListeners } from "./dashboard.js";

export async function renderTasks(container, nav) {
  container.innerHTML = navbar("tasks") + `
    <div class="container mx-auto p-6">
      <div class="flex justify-between items-center mb-6">
        <h1 class="text-3xl font-bold">Tasks</h1>
        <button id="add-task-btn" class="btn btn-primary">Add Task</button>
      </div>
      <div id="alert"></div>
      <div id="tasks-list"><span class="loading loading-spinner"></span></div>
    </div>

    <!-- Add Task Modal -->
    <dialog id="task-modal" class="modal">
      <div class="modal-box w-11/12 max-w-lg">
        <h3 class="font-bold text-lg mb-4">Add Task</h3>
        <div id="modal-alert"></div>
        <form id="task-form" class="space-y-3">
          <div class="form-control">
            <label class="label"><span class="label-text">OAuth App</span></label>
            <select name="app_id" class="select select-bordered" required>
              <option value="">Loading...</option>
            </select>
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">API Endpoint</span></label>
            <select name="api_key" class="select select-bordered" required>
              <option value="">Loading...</option>
            </select>
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">Cron Expression</span></label>
            <input name="cron_expr" type="text" class="input input-bordered" placeholder="0 9 * * *" required />
            <label class="label"><span class="label-text-alt">Standard 5-field cron (e.g. "0 9 * * *" = daily at 9am)</span></label>
          </div>
          <div class="modal-action">
            <button type="button" id="modal-cancel" class="btn">Cancel</button>
            <button type="submit" class="btn btn-primary">Add</button>
          </div>
        </form>
      </div>
    </dialog>`;

  setupNavListeners(nav);

  // Pre-load apps and catalog for the modal
  let apps = [], catalog = [];
  try {
    [apps, catalog] = await Promise.all([
      api.get("/api/oauth-apps"),
      api.get("/api/graph/catalog"),
    ]);
    const appSel = document.querySelector("[name=app_id]");
    appSel.innerHTML = apps.length === 0
      ? `<option value="">No apps — add one first</option>`
      : apps.map(a => `<option value="${a.id}">${esc(a.name)}</option>`).join("");

    const apiSel = document.querySelector("[name=api_key]");
    apiSel.innerHTML = catalog.map(c =>
      `<option value="${c.key}">${esc(c.description)} (${c.permission})</option>`
    ).join("");
  } catch (err) {
    document.getElementById("alert").innerHTML = `<div class="alert alert-error mb-4"><span>${err.message}</span></div>`;
  }

  await loadTasks(nav);

  document.getElementById("add-task-btn").addEventListener("click", () => {
    document.getElementById("task-modal").showModal();
  });
  document.getElementById("modal-cancel").addEventListener("click", () => {
    document.getElementById("task-modal").close();
  });
  document.getElementById("task-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = Object.fromEntries(fd.entries());
    const modalAlert = document.getElementById("modal-alert");
    try {
      await api.post("/api/tasks", body);
      document.getElementById("task-modal").close();
      e.target.reset();
      await loadTasks(nav);
    } catch (err) {
      modalAlert.innerHTML = `<div class="alert alert-error mb-3"><span>${err.message}</span></div>`;
    }
  });
}

async function loadTasks(nav) {
  const list = document.getElementById("tasks-list");
  const alert = document.getElementById("alert");
  try {
    const [tasks, apps] = await Promise.all([
      api.get("/api/tasks"),
      api.get("/api/oauth-apps"),
    ]);
    const appMap = Object.fromEntries(apps.map(a => [a.id, a.name]));

    if (tasks.length === 0) {
      list.innerHTML = `<div class="alert alert-info"><span>No tasks configured.</span></div>`;
      return;
    }
    list.innerHTML = `<div class="overflow-x-auto">
      <table class="table table-zebra">
        <thead><tr><th>App</th><th>API</th><th>Schedule</th><th>Status</th><th>Last Run</th><th>Actions</th></tr></thead>
        <tbody>
          ${tasks.map(t => `
            <tr>
              <td class="text-sm">${esc(appMap[t.app_id] || t.app_id)}</td>
              <td><span class="badge badge-ghost">${esc(t.api_key)}</span></td>
              <td class="font-mono text-xs">${esc(t.cron_expr)}</td>
              <td>
                <span class="badge ${t.enabled ? "badge-success" : "badge-neutral"}">${t.enabled ? "enabled" : "disabled"}</span>
              </td>
              <td class="text-xs">${t.last_run_at ? new Date(t.last_run_at).toLocaleString() : "never"}</td>
              <td class="space-x-1">
                <button class="btn btn-xs btn-outline" data-run="${t.id}">Run</button>
                <button class="btn btn-xs btn-outline ${t.enabled ? "btn-warning" : "btn-success"}" data-toggle="${t.id}" data-enabled="${t.enabled}">
                  ${t.enabled ? "Disable" : "Enable"}
                </button>
                <button class="btn btn-xs btn-error btn-outline" data-delete="${t.id}">Delete</button>
              </td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>`;

    list.querySelectorAll("[data-run]").forEach(btn => {
      btn.addEventListener("click", async () => {
        btn.disabled = true;
        btn.textContent = "Running...";
        try {
          await api.post(`/api/tasks/${btn.dataset.run}/run`);
          alert.innerHTML = `<div class="alert alert-success mb-4"><span>Task executed successfully.</span></div>`;
          await loadTasks(nav);
        } catch (err) {
          alert.innerHTML = `<div class="alert alert-error mb-4"><span>${err.message}</span></div>`;
          btn.disabled = false;
          btn.textContent = "Run";
        }
      });
    });

    list.querySelectorAll("[data-toggle]").forEach(btn => {
      btn.addEventListener("click", async () => {
        const enabled = btn.dataset.enabled === "true";
        try {
          await api.put(`/api/tasks/${btn.dataset.toggle}`, { enabled: !enabled });
          await loadTasks(nav);
        } catch (err) {
          alert.innerHTML = `<div class="alert alert-error mb-4"><span>${err.message}</span></div>`;
        }
      });
    });

    list.querySelectorAll("[data-delete]").forEach(btn => {
      btn.addEventListener("click", async () => {
        if (!confirm("Delete this task?")) return;
        try {
          await api.del(`/api/tasks/${btn.dataset.delete}`);
          await loadTasks(nav);
        } catch (err) {
          alert.innerHTML = `<div class="alert alert-error mb-4"><span>${err.message}</span></div>`;
        }
      });
    });
  } catch (err) {
    list.innerHTML = `<div class="alert alert-error"><span>${err.message}</span></div>`;
  }
}

function esc(s) {
  return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
