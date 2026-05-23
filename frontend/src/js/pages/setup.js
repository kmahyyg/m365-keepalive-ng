// setup.js — first-run password setup page
import { api } from "../api.js";

export async function renderSetup(container, nav) {
  container.innerHTML = `
    <div class="flex items-center justify-center min-h-screen">
      <div class="card w-96 bg-base-100 shadow-xl">
        <div class="card-body">
          <h2 class="card-title text-2xl mb-2">M365 Keepalive</h2>
          <p class="text-base-content/70 mb-4">Set a password to protect this app.</p>
          <div id="alert"></div>
          <form id="setup-form">
            <div class="form-control mb-3">
              <label class="label"><span class="label-text">Password</span></label>
              <input type="password" id="password" class="input input-bordered" placeholder="Min 8 characters" required />
            </div>
            <div class="form-control mb-4">
              <label class="label"><span class="label-text">Confirm password</span></label>
              <input type="password" id="confirm" class="input input-bordered" placeholder="Repeat password" required />
            </div>
            <button type="submit" class="btn btn-primary w-full">Set password</button>
          </form>
        </div>
      </div>
    </div>`;

  document.getElementById("setup-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const pw = document.getElementById("password").value;
    const confirm = document.getElementById("confirm").value;
    const alert = document.getElementById("alert");
    if (pw !== confirm) {
      alert.innerHTML = `<div class="alert alert-error mb-3"><span>Passwords do not match.</span></div>`;
      return;
    }
    try {
      await api.post("/api/auth/setup", { password: pw });
      nav("/login");
    } catch (err) {
      alert.innerHTML = `<div class="alert alert-error mb-3"><span>${err.message}</span></div>`;
    }
  });
}
