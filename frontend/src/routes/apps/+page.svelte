<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { OAuthApp } from '$lib/types';

	let apps = $state<OAuthApp[]>([]);
	let loading = $state(true);
	let error = $state('');
	let alert = $state({ type: '' as 'success' | 'error' | '', message: '' });
	let modalError = $state('');
	let modal: HTMLDialogElement;

	onMount(async () => {
		await loadApps();
	});

	async function loadApps() {
		loading = true;
		error = '';
		try {
			apps = await api.get<OAuthApp[]>('/api/oauth-apps');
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
			await api.post('/api/oauth-apps', body);
			modal.close();
			form.reset();
			await loadApps();
		} catch (err: any) {
			modalError = err.message;
		}
	}

	async function testApp(id: string) {
		alert = { type: '', message: '' };
		try {
			await api.post(`/api/oauth-apps/${id}/test`);
			alert = { type: 'success', message: 'Connection successful.' };
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}

	async function deleteApp(id: string) {
		if (!confirm('Delete this app? All associated tasks will also be removed.')) return;
		try {
			await api.del(`/api/oauth-apps/${id}`);
			await loadApps();
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
	}
</script>

<div class="container mx-auto p-6">
	<div class="flex justify-between items-center mb-6">
		<h1 class="text-3xl font-bold">OAuth Apps</h1>
		<button class="btn btn-primary" onclick={() => modal.showModal()}>Add App</button>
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
	{:else if apps.length === 0}
		<div class="alert alert-info"><span>No apps configured. Add one to get started.</span></div>
	{:else}
		<div class="overflow-x-auto">
			<table class="table table-zebra">
				<thead>
					<tr><th>Name</th><th>Tenant ID</th><th>Client ID</th><th>User</th><th>Created</th><th>Actions</th></tr>
				</thead>
				<tbody>
					{#each apps as app}
						<tr>
							<td class="font-medium">{app.name}</td>
							<td class="font-mono text-xs">{app.tenant_id}</td>
							<td class="font-mono text-xs">{app.client_id}</td>
							<td class="text-xs">{app.user_id}</td>
							<td class="text-xs">{new Date(app.created_at * 1000).toLocaleDateString()}</td>
							<td class="space-x-1">
								<button class="btn btn-xs btn-outline" onclick={() => testApp(app.id)}>Test</button>
								<button class="btn btn-xs btn-error btn-outline" onclick={() => deleteApp(app.id)}>Delete</button>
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
		<h3 class="font-bold text-lg mb-4">Add Azure AD App</h3>
		{#if modalError}
			<div class="alert alert-error mb-3"><span>{modalError}</span></div>
		{/if}
		<form onsubmit={handleAdd} class="space-y-3">
			<!-- PLACEHOLDER_FORM_FIELDS -->
			<label class="label">
				<span class="label-text">Display Name</span>
				<input name="name" type="text" class="input" placeholder="My M365 App" required />
			</label>
			<label class="label">
				<span class="label-text">Tenant ID</span>
				<input name="tenant_id" type="text" class="input" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" required />
			</label>
			<label class="label">
				<span class="label-text">Client ID</span>
				<input name="client_id" type="text" class="input" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" required />
			</label>
			<label class="label">
				<span class="label-text">Client Secret</span>
				<input name="client_secret" type="password" class="input" placeholder="Client secret value" required />
			</label>
			<label class="label">
				<span class="label-text">User ID / UPN</span>
				<input name="user_id" type="text" class="input" placeholder="user@tenant.onmicrosoft.com" required />
			</label>
			<p class="text-xs text-base-content/60">Your M365 user email or object ID</p>
			<div class="modal-action">
				<button type="button" class="btn" onclick={() => modal.close()}>Cancel</button>
				<button type="submit" class="btn btn-primary">Add</button>
			</div>
		</form>
	</div>
</dialog>
