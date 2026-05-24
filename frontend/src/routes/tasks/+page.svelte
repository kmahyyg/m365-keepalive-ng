<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { Task, OAuthApp, CatalogEntry } from '$lib/types';

	let tasks = $state<Task[]>([]);
	let apps = $state<OAuthApp[]>([]);
	let catalog = $state<CatalogEntry[]>([]);
	let loading = $state(true);
	let error = $state('');
	let alert = $state({ type: '' as 'success' | 'error' | '', message: '' });
	let modalError = $state('');
	let modal: HTMLDialogElement;

	let appMap = $derived(Object.fromEntries(apps.map((a) => [a.id, a.name])));

	onMount(async () => {
		try {
			[apps, catalog] = await Promise.all([
				api.get<OAuthApp[]>('/api/oauth-apps'),
				api.get<CatalogEntry[]>('/api/graph/catalog')
			]);
		} catch (err: any) {
			error = err.message;
		}
		await loadTasks();
	});

	async function loadTasks() {
		loading = true;
		try {
			tasks = await api.get<Task[]>('/api/tasks');
		} catch (err: any) {
			error = err.message;
		}
		loading = false;
	}

	async function handleAdd(e: Event) {
		e.preventDefault();
		modalError = '';
		const form = e.target as HTMLFormElement;
		const fd = new FormData(form);
		const body = Object.fromEntries(fd.entries());
		try {
			await api.post('/api/tasks', body);
			modal.close();
			form.reset();
			await loadTasks();
		} catch (err: any) {
			modalError = err.message;
		}
	}

	async function runTask(id: string) {
		alert = { type: '', message: '' };
		try {
			await api.post(`/api/tasks/${id}/run`);
			alert = { type: 'success', message: 'Task executed successfully.' };
			await loadTasks();
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}

	async function toggleTask(id: string, enabled: boolean) {
		try {
			await api.put(`/api/tasks/${id}`, { enabled: !enabled });
			await loadTasks();
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}

	async function deleteTask(id: string) {
		if (!confirm('Delete this task?')) return;
		try {
			await api.del(`/api/tasks/${id}`);
			await loadTasks();
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}
</script>

<div class="container mx-auto p-6">
	<div class="flex justify-between items-center mb-6">
		<h1 class="text-3xl font-bold">Tasks</h1>
		<button class="btn btn-primary" onclick={() => modal.showModal()}>Add Task</button>
	</div>

	{#if alert.message}
		<div class="alert alert-{alert.type} mb-4">
			<span>{alert.message}</span>
		</div>
	{/if}

	{#if loading}
		<span class="loading loading-spinner"></span>
	{:else if error}
		<div class="alert alert-error"><span>{error}</span></div>
	{:else if tasks.length === 0}
		<div class="alert alert-info"><span>No tasks configured.</span></div>
	{:else}
		<div class="overflow-x-auto">
			<table class="table table-zebra">
				<thead>
					<tr><th>App</th><th>API</th><th>Schedule</th><th>Status</th><th>Last Run</th><th>Actions</th></tr>
				</thead>
				<tbody>
					{#each tasks as task}
						<tr>
							<td class="text-sm">{appMap[task.app_id] ?? task.app_id}</td>
							<td><span class="badge badge-ghost">{task.api_key}</span></td>
							<td class="font-mono text-xs">{task.cron_expr}</td>
							<td>
								<span class="badge {task.enabled ? 'badge-success' : 'badge-neutral'}">
									{task.enabled ? 'enabled' : 'disabled'}
								</span>
							</td>
							<td class="text-xs">{task.last_run_at ? new Date(task.last_run_at * 1000).toLocaleString() : 'never'}</td>
							<td class="space-x-1">
								<button class="btn btn-xs btn-outline" onclick={() => runTask(task.id)}>Run</button>
								<button class="btn btn-xs btn-outline {task.enabled ? 'btn-warning' : 'btn-success'}" onclick={() => toggleTask(task.id, task.enabled)}>
									{task.enabled ? 'Disable' : 'Enable'}
								</button>
								<button class="btn btn-xs btn-error btn-outline" onclick={() => deleteTask(task.id)}>Delete</button>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</div>

<dialog bind:this={modal} class="modal">
	<div class="modal-box w-11/12 max-w-lg">
		<h3 class="font-bold text-lg mb-4">Add Task</h3>
		{#if modalError}
			<div class="alert alert-error mb-3"><span>{modalError}</span></div>
		{/if}
		<form onsubmit={handleAdd} class="space-y-3">
			<label class="label">
				<span class="label-text">OAuth App</span>
				<select name="app_id" class="select" required>
					{#if apps.length === 0}
						<option value="">No apps - add one first</option>
					{:else}
						{#each apps as app}
							<option value={app.id}>{app.name}</option>
						{/each}
					{/if}
				</select>
			</label>
			<label class="label">
				<span class="label-text">API Endpoint</span>
				<select name="api_key" class="select" required>
					{#each catalog as c}
						<option value={c.key}>{c.description} ({c.permission})</option>
					{/each}
				</select>
			</label>
			<label class="label">
				<span class="label-text">Cron Expression</span>
				<input name="cron_expr" type="text" class="input" placeholder="0 9 * * *" required />
			</label>
			<p class="text-xs text-base-content/60">Standard 5-field cron (e.g. "0 9 * * *" = daily at 9am)</p>
			<div class="modal-action">
				<button type="button" class="btn" onclick={() => modal.close()}>Cancel</button>
				<button type="submit" class="btn btn-primary">Add</button>
			</div>
		</form>
	</div>
</dialog>
