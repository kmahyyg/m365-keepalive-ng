<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { Task, OAuthApp } from '$lib/types';

	let tasks = $state<Task[]>([]);
	let apps = $state<OAuthApp[]>([]);
	let loading = $state(true);
	let error = $state('');
	let alert = $state({ type: '' as 'success' | 'error' | '', message: '' });
	let modalError = $state('');
	let modal: HTMLDialogElement;

	let appMap = $derived(Object.fromEntries(apps.map((a) => [a.id, a.name])));
	let taskAppIDs = $derived(new Set(tasks.map((t) => t.app_id)));
	let availableApps = $derived(apps.filter((a) => !taskAppIDs.has(a.id)));

	onMount(async () => {
		await loadAll();
	});

	async function loadAll() {
		loading = true;
		error = '';
		try {
			[apps, tasks] = await Promise.all([
				api.get<OAuthApp[]>('/api/oauth-apps'),
				api.get<Task[]>('/api/tasks')
			]);
		} catch (err: any) {
			error = err.message;
		}
		loading = false;
	}

	async function loadTasks() {
		try {
			tasks = await api.get<Task[]>('/api/tasks');
		} catch (err: any) {
			error = err.message;
		}
	}

	async function handleAdd(e: Event) {
		e.preventDefault();
		modalError = '';
		const form = e.target as HTMLFormElement;
		const fd = new FormData(form);
		const appID = String(fd.get('app_id') ?? '');
		try {
			await api.post('/api/tasks', { app_id: appID });
			modal.close();
			form.reset();
			await loadTasks();
		} catch (err: any) {
			modalError = err.message;
		}
	}

	async function toggleTask(id: string, enabled: boolean) {
		alert = { type: '', message: '' };
		try {
			await api.put(`/api/tasks/${id}`, { enabled: !enabled });
			await loadTasks();
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}

	async function deleteTask(id: string) {
		if (!confirm('Delete this task?')) return;
		alert = { type: '', message: '' };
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
		<button class="btn btn-primary" onclick={() => modal.showModal()} disabled={availableApps.length === 0}>Add Task</button>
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
					<tr>
						<th>App</th>
						<th>Status</th>
						<th>Calls Sent</th>
						<th>Succeeded</th>
						<th>Failed</th>
						<th>Last Run</th>
						<th>Actions</th>
					</tr>
				</thead>
				<tbody>
					{#each tasks as task}
						<tr>
							<td class="text-sm">{appMap[task.app_id] ?? task.app_id}</td>
							<td>
								<span class="badge {task.enabled ? 'badge-success' : 'badge-neutral'}">
									{task.enabled ? 'running' : 'stopped'}
								</span>
							</td>
							<td class="font-mono text-xs">{task.api_calls_sent}</td>
							<td class="font-mono text-xs text-success">{task.api_calls_succeeded}</td>
							<td class="font-mono text-xs text-error">{task.api_calls_failed}</td>
							<td class="text-xs">{task.last_run_at ? new Date(task.last_run_at * 1000).toLocaleString() : 'never'}</td>
							<td class="space-x-1">
								<button class="btn btn-xs btn-outline {task.enabled ? 'btn-warning' : 'btn-success'}" onclick={() => toggleTask(task.id, task.enabled)}>
									{task.enabled ? 'Stop' : 'Start'}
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
		<h3 class="font-bold text-lg mb-4">Add App Task</h3>
		{#if modalError}
			<div class="alert alert-error mb-3"><span>{modalError}</span></div>
		{/if}
		<form onsubmit={handleAdd} class="space-y-3">
			<label class="label">
				<span class="label-text">Azure AD App</span>
				<select name="app_id" class="select" required>
					{#if availableApps.length === 0}
						<option value="">No apps available</option>
					{:else}
						{#each availableApps as app}
							<option value={app.id}>{app.name}</option>
						{/each}
					{/if}
				</select>
			</label>
			<div class="modal-action">
				<button type="button" class="btn" onclick={() => modal.close()}>Cancel</button>
				<button type="submit" class="btn btn-primary" disabled={availableApps.length === 0}>Add</button>
			</div>
		</form>
	</div>
</dialog>
