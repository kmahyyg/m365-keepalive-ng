// login.js — password login page
import { api } from "../api.js";

export async function renderLogin(container, nav) {
  container.innerHTML = `
    <div class="flex items-center justify-center min-h-screen">
      <div class="card w-96 bg-base-100 shadow-xl">
        <div class="card-body">
          <h2 class="card-title text-2xl mb-4">M365 Keepalive</h2>
          <div id="alert"></div>
          <form id="login-form">
            <div class="form-control mb-4">
              <label class="label"><span class="label-text">Password</span></label>
              <input type="password" id="password" class="input input-bordered" placeholder="Enter password" required autofocus />
            </div>
            <button type="submit" class="btn btn-primary w-full">Login</button>
          </form>
        </div>
      </div>
    </div>`;

  document.getElementById("login-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const pw = document.getElementById("password").value;
    const alert = document.getElementById("alert");
    try {
      await api.post("/api/auth/login", { password: pw });
      nav("/");
    } catch (err) {
      alert.innerHTML = `<div class="alert alert-error mb-3"><span>${err.message}</span></div>`;
    }
  });
}
