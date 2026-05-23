// logs.js — activity log viewer
import { api } from "../api.js";
import { navbar } from "./navbar.js";
import { setupNavListeners } from "./dashboard.js";

const PAGE_SIZE = 50;

export async function renderLogs(container, nav) {
  container.innerHTML = navbar("logs") + `
    <div class="container mx-auto p-6">
      <h1 class="text-3xl font-bold mb-6">Activity Logs</h1>
      <div class="flex gap-3 mb-4">
        <select id="filter-type" class="select select-bordered select-sm">
          <option value="">All types</option>
          <option value="api_call">api_call</option>
          <option value="user_action">user_action</option>
          <option value="auth">auth</option>
          <option value="scheduler">scheduler</option>
        </select>
        <button id="refresh-btn" class="btn btn-sm btn-outline">Refresh</button>
      </div>
      <div id="logs-container"><span class="loading loading-spinner"></span></div>
      <div id="pagination" class="flex justify-center mt-4 gap-2"></div>
    </div>`;

  setupNavListeners(nav);

  let currentPage = 1;

  async function load() {
    const eventType = document.getElementById("filter-type").value;
    const logsContainer = document.getElementById("logs-container");
    const pagination = document.getElementById("pagination");
    logsContainer.innerHTML = `<span class="loading loading-spinner"></span>`;
    try {
      const data = await api.get(`/api/logs?page=${currentPage}&limit=${PAGE_SIZE}&event_type=${encodeURIComponent(eventType)}`);
      const entries = data.entries || [];
      const totalPages = Math.ceil(data.total / PAGE_SIZE) || 1;

      if (entries.length === 0) {
        logsContainer.innerHTML = `<div class="alert alert-info"><span>No log entries found.</span></div>`;
        pagination.innerHTML = "";
        return;
      }

      logsContainer.innerHTML = `<div class="overflow-x-auto">
        <table class="table table-xs table-zebra">
          <thead><tr><th>Time</th><th>Level</th><th>Type</th><th>Payload</th></tr></thead>
          <tbody>
            ${entries.map(e => {
              let payload = e.payload;
              try { payload = JSON.stringify(JSON.parse(e.payload), null, 0); } catch {}
              return `<tr>
                <td class="text-xs whitespace-nowrap">${new Date(e.ts).toLocaleString()}</td>
                <td><span class="badge badge-sm ${e.level === "error" ? "badge-error" : e.level === "warn" ? "badge-warning" : "badge-success"}">${e.level}</span></td>
                <td><span class="badge badge-ghost badge-sm">${esc(e.event_type)}</span></td>
                <td class="font-mono text-xs max-w-xs truncate" title="${esc(payload)}">${esc(payload)}</td>
              </tr>`;
            }).join("")}
          </tbody>
        </table>
      </div>`;

      pagination.innerHTML = `
        <button class="btn btn-sm" id="prev-btn" ${currentPage <= 1 ? "disabled" : ""}>Prev</button>
        <span class="btn btn-sm btn-ghost no-animation">${currentPage} / ${totalPages}</span>
        <button class="btn btn-sm" id="next-btn" ${currentPage >= totalPages ? "disabled" : ""}>Next</button>`;

      document.getElementById("prev-btn")?.addEventListener("click", () => { currentPage--; load(); });
      document.getElementById("next-btn")?.addEventListener("click", () => { currentPage++; load(); });
    } catch (err) {
      logsContainer.innerHTML = `<div class="alert alert-error"><span>${err.message}</span></div>`;
    }
  }

  document.getElementById("filter-type").addEventListener("change", () => { currentPage = 1; load(); });
  document.getElementById("refresh-btn").addEventListener("click", () => load());
  load();
}

function esc(s) {
  return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
