import { goto } from '$app/navigation';

async function request<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
	const opts: RequestInit = {
		method,
		credentials: 'include',
		headers: { 'Content-Type': 'application/json' }
	};
	if (body !== undefined) {
		opts.body = JSON.stringify(body);
	}
	const res = await fetch(path, opts);
	if (res.status === 401) {
		goto('/login');
		throw new Error('unauthorized');
	}
	const data = await res.json().catch(() => ({}));
	if (!res.ok) {
		throw new Error((data as Record<string, string>).error || `HTTP ${res.status}`);
	}
	return data as T;
}

export const api = {
	get: <T = unknown>(path: string) => request<T>('GET', path),
	post: <T = unknown>(path: string, body?: unknown) => request<T>('POST', path, body),
	put: <T = unknown>(path: string, body?: unknown) => request<T>('PUT', path, body),
	del: <T = unknown>(path: string) => request<T>('DELETE', path)
};
