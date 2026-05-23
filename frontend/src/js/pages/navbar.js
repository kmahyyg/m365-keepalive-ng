// navbar.js — shared navigation bar HTML
export function navbar(active) {
  const links = [
    { path: "/", label: "Dashboard", key: "dashboard" },
    { path: "/apps", label: "OAuth Apps", key: "apps" },
    { path: "/tasks", label: "Tasks", key: "tasks" },
    { path: "/logs", label: "Logs", key: "logs" },
  ];
  return `
    <div class="navbar bg-base-100 shadow-sm mb-2">
      <div class="navbar-start">
        <span class="text-lg font-bold px-4">M365 Keepalive</span>
      </div>
      <div class="navbar-center hidden md:flex">
        <ul class="menu menu-horizontal px-1">
          ${links.map(l => `
            <li><a href="#" data-nav="${l.path}" class="${active === l.key ? "active" : ""}">${l.label}</a></li>
          `).join("")}
        </ul>
      </div>
      <div class="navbar-end">
        <button id="logout-btn" class="btn btn-ghost btn-sm">Logout</button>
      </div>
    </div>`;
}
