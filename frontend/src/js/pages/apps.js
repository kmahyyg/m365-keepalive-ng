// apps.js — OAuth app management page
import { api } from "../api.js";
import { navbar } from "./navbar.js";
import { setupNavListeners } from "./dashboard.js";

export async function renderApps(container, nav) {
  container.innerHTML = navbar("apps") + `
    <div class="container mx-auto p-6">
      <div class="flex justify-between items-center mb-6">
        <h1 class="text-3xl font-bold">OAuth Apps</h1>
        <button id="add-app-btn" class="btn btn-primary">Add App</button>
      </div>
      <div id="alert"></div>
      <div id="apps-list"><span class="loading loading-spinner"></span></div>
    </div>

    <!-- Add App Modal -->
    <dialog id="add-modal" class="modal">
      <div class="modal-box w-11/12 max-w-lg">
        <h3 class="font-bold text-lg mb-4">Add Azure AD App</h3>
        <div id="modal-alert"></div>
        <form id="add-form" class="space-y-3">
          <div class="form-control">
            <label class="label"><span class="label-text">Display Name</span></label>
            <input name="name" type="text" class="input input-bordered" placeholder="My M365 App" required />
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">Tenant ID</span></label>
            <input name="tenant_id" type="text" class="input input-bordered" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" required />
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">Client ID</span></label>
            <input name="client_id" type="text" class="input input-bordered" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" required />
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">Client Secret</span></label>
            <input name="client_secret" type="password" class="input input-bordered" placeholder="Client secret value" required />
          </div>
          <div class="form-control">
            <label class="label"><span class="label-text">User ID / UPN</span></label>
            <input name="user_id" type="text" class="input input-bordered" placeholder="user@tenant.onmicrosoft.com" required />
            <label class="label"><span class="label-text-alt">Your M365 user email or object ID</span></label>
          </div>
          <div class="modal-action">
            <button type="button" id="modal-cancel" class="btn">Cancel</button>
            <button type="submit" class="btn btn-primary">Add</button>
          </div>
        </form>
      </div>
    </dialog>`;

  setupNavListeners(nav);
  await loadApps(nav);

  document.getElementById("add-app-btn").addEventListener("click", () => {
    document.getElementById("add-modal").showModal();
  });
  document.getElementById("modal-cancel").addEventListener("click", () => {
    document.getElementById("add-modal").close();
  });
  document.getElementById("add-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = Object.fromEntries(fd.entries());
    const modalAlert = document.getElementById("modal-alert");
    try {
      await api.post("/api/oauth-apps", body);
      document.getElementById("add-modal").close();
      e.target.reset();
      await loadApps(nav);
    } catch (err) {
      modalAlert.innerHTML = `<div class="alert alert-error mb-3"><span>${err.message}</span></div>`;
    }
  });
}

async function loadApps(nav) {
  const list = document.getElementById("apps-list");
  const alert = document.getElementById("alert");
  try {
    const apps = await api.get("/api/oauth-apps");
    if (apps.length === 0) {
      list.innerHTML = `<div class="alert alert-info"><span>No apps configured. Add one to get started.</span></div>`;
      return;
    }
    list.innerHTML = `<div class="overflow-x-auto">
      <table class="table table-zebra">
        <thead><tr><th>Name</th><th>Tenant ID</th><th>Client ID</th><th>User</th><th>Created</th><th>Actions</th></tr></thead>
        <tbody>
          ${apps.map(a => `
            <tr>
              <td class="font-medium">${esc(a.name)}</td>
              <td class="font-mono text-xs">${esc(a.tenant_id)}</td>
              <td class="font-mono text-xs">${esc(a.client_id)}</td>
              <td class="text-xs">${esc(a.user_id)}</td>
              <td class="text-xs">${new Date(a.created_at).toLocaleDateString()}</td>
              <td class="space-x-1">
                <button class="btn btn-xs btn-outline" data-test="${a.id}">Test</button>
                <button class="btn btn-xs btn-error btn-outline" data-delete="${a.id}">Delete</button>
              </td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>`;

    list.querySelectorAll("[data-test]").forEach(btn => {
      btn.addEventListener("click", async () => {
        btn.disabled = true;
        btn.textContent = "Testing...";
        try {
          await api.post(`/api/oauth-apps/${btn.dataset.test}/test`);
          alert.innerHTML = `<div class="alert alert-success mb-4"><span>Connection successful.</span></div>`;
        } catch (err) {
          alert.innerHTML = `<div class="alert alert-error mb-4"><span>${err.message}</span></div>`;
        } finally {
          btn.disabled = false;
          btn.textContent = "Test";
        }
      });
    });

    list.querySelectorAll("[data-delete]").forEach(btn => {
      btn.addEventListener("click", async () => {
        if (!confirm("Delete this app? All associated tasks will also be removed.")) return;
        try {
          await api.del(`/api/oauth-apps/${btn.dataset.delete}`);
          await loadApps(nav);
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
