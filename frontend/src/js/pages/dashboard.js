// dashboard.js — overview page
import { api } from "../api.js";
import { navbar } from "./navbar.js";

export async function renderDashboard(container, nav) {
  container.innerHTML = navbar("dashboard") + `
    <div class="container mx-auto p-6">
      <h1 class="text-3xl font-bold mb-6">Dashboard</h1>
      <div id="stats" class="grid grid-cols-1 md:grid-cols-3 gap-4 mb-8">
        <div class="skeleton h-24 rounded-box"></div>
        <div class="skeleton h-24 rounded-box"></div>
        <div class="skeleton h-24 rounded-box"></div>
      </div>
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <div class="card bg-base-100 shadow">
          <div class="card-body">
            <h2 class="card-title">Recent Activity</h2>
            <div id="recent-logs"><span class="loading loading-spinner"></span></div>
          </div>
        </div>
        <div class="card bg-base-100 shadow">
          <div class="card-body">
            <h2 class="card-title">Next Scheduled Runs</h2>
            <div id="next-runs"><span class="loading loading-spinner"></span></div>
          </div>
        </div>
      </div>
    </div>`;

  setupNavListeners(nav);

  try {
    const [apps, tasks, logsData, status] = await Promise.all([
      api.get("/api/oauth-apps"),
      api.get("/api/tasks"),
      api.get("/api/logs?limit=10"),
      api.get("/api/status"),
    ]);

    document.getElementById("stats").innerHTML = `
      <div class="stat bg-base-100 rounded-box shadow">
        <div class="stat-title">OAuth Apps</div>
        <div class="stat-value text-primary">${apps.length}</div>
      </div>
      <div class="stat bg-base-100 rounded-box shadow">
        <div class="stat-title">Tasks</div>
        <div class="stat-value text-secondary">${tasks.length}</div>
        <div class="stat-desc">${tasks.filter(t => t.enabled).length} enabled</div>
      </div>
      <div class="stat bg-base-100 rounded-box shadow">
        <div class="stat-title">Total Logs</div>
        <div class="stat-value">${logsData.total}</div>
      </div>`;

    const entries = logsData.entries || [];
    document.getElementById("recent-logs").innerHTML = entries.length === 0
      ? `<p class="text-base-content/50">No activity yet.</p>`
      : `<div class="overflow-x-auto"><table class="table table-xs">
          <thead><tr><th>Time</th><th>Type</th><th>Level</th></tr></thead>
          <tbody>${entries.map(e => `
            <tr>
              <td class="text-xs">${new Date(e.ts).toLocaleString()}</td>
              <td><span class="badge badge-ghost badge-sm">${e.event_type}</span></td>
              <td><span class="badge ${e.level === "error" ? "badge-error" : "badge-success"} badge-sm">${e.level}</span></td>
            </tr>`).join("")}
          </tbody>
        </table></div>`;

    const nextRuns = status.next_runs || {};
    const taskMap = Object.fromEntries(tasks.map(t => [t.id, t]));
    const runEntries = Object.entries(nextRuns);
    document.getElementById("next-runs").innerHTML = runEntries.length === 0
      ? `<p class="text-base-content/50">No scheduled tasks.</p>`
      : `<ul class="space-y-2">${runEntries.map(([id, ts]) => {
          const t = taskMap[id];
          return `<li class="flex justify-between text-sm">
            <span class="font-medium">${t ? t.api_key : id}</span>
            <span class="text-base-content/60">${new Date(ts).toLocaleString()}</span>
          </li>`;
        }).join("")}</ul>`;
  } catch (err) {
    document.getElementById("stats").innerHTML = `<div class="alert alert-error col-span-3">${err.message}</div>`;
  }
}

export function setupNavListeners(nav) {
  document.querySelectorAll("[data-nav]").forEach(el => {
    el.addEventListener("click", (e) => {
      e.preventDefault();
      nav(el.dataset.nav);
    });
  });
  const logoutBtn = document.getElementById("logout-btn");
  if (logoutBtn) {
    logoutBtn.addEventListener("click", async () => {
      await api.post("/api/auth/logout");
      nav("/login");
    });
  }
}
