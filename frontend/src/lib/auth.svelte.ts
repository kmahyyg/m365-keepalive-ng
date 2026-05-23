import { api } from './api';
import type { AuthStatus } from './types';

export const authState = $state({
	setupDone: false,
	loggedIn: false,
	checked: false
});

export async function checkAuth() {
	try {
		const status = await api.get<AuthStatus>('/api/auth/status');
		authState.setupDone = status.setup_done;
		authState.loggedIn = status.logged_in;
	} catch {
		authState.setupDone = false;
		authState.loggedIn = false;
	}
	authState.checked = true;
}

export async function login(password: string) {
	await api.post('/api/auth/login', { password });
	authState.loggedIn = true;
}

export async function logout() {
	await api.post('/api/auth/logout');
	authState.loggedIn = false;
}

export async function setup(password: string) {
	await api.post('/api/auth/setup', { password });
	authState.setupDone = true;
}
