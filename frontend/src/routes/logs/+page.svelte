<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { LogsResponse, LogEntry, OAuthApp } from '$lib/types';

	const PAGE_SIZE = 50;

	let entries = $state<LogEntry[]>([]);
	let total = $state(0);
	let currentPage = $state(1);
	let filterType = $state('');
	let filterLevel = $state('');
	let filterAppID = $state('');
	let apps = $state<OAuthApp[]>([]);
	let loading = $state(true);
	let error = $state('');
	let expandedId = $state<number | null>(null);
	let cleaning = $state(false);

	let totalPages = $derived(Math.ceil(total / PAGE_SIZE) || 1);

	onMount(async () => {
		try {
			apps = await api.get<OAuthApp[]>('/api/oauth-apps');
		} catch (err: any) {
			error = err.message;
		}
		await load();
	});

	async function load() {
		loading = true;
		error = '';
		try {
			const data = await api.get<LogsResponse>(
				`/api/logs?page=${currentPage}&limit=${PAGE_SIZE}&event_type=${encodeURIComponent(filterType)}&level=${encodeURIComponent(filterLevel)}&app_id=${encodeURIComponent(filterAppID)}`
			);
			entries = data.entries ?? [];
			total = data.total;
		} catch (err: any) {
			error = err.message;
		}
		loading = false;
	}

	function onFilterChange() {
		currentPage = 1;
		load();
	}

	function prevPage() {
		currentPage--;
		load();
	}

	function nextPage() {
		currentPage++;
		load();
	}

	function parsePayload(payload: string): Record<string, any> {
		try {
			return JSON.parse(payload);
		} catch {
			return {};
		}
	}

	function formatPayload(payload: string): string {
		try {
			return JSON.stringify(JSON.parse(payload), null, 2);
		} catch {
			return payload;
		}
	}

	function toggleExpand(id: number) {
		expandedId = expandedId === id ? null : id;
	}

	async function cleanupOldLogs() {
		if (!confirm('Delete all log entries older than 7 days?')) return;
		cleaning = true;
		try {
			const res = await api.del<{ deleted: number }>('/api/logs');
			alert(`Deleted ${res.deleted} log entries.`);
			currentPage = 1;
			await load();
		} catch (err: any) {
			error = err.message;
		}
		cleaning = false;
	}
</script>

<div class="container mx-auto p-6">
	<h1 class="text-3xl font-bold mb-6">Activity Logs</h1>
	<div class="flex gap-3 mb-4">
		<select class="select select-sm" bind:value={filterType} onchange={onFilterChange}>
			<option value="">All types</option>
			<option value="api_call">api_call</option>
			<option value="user_action">user_action</option>
			<option value="auth">auth</option>
			<option value="scheduler">scheduler</option>
		</select>
		<select class="select select-sm" bind:value={filterLevel} onchange={onFilterChange}>
			<option value="">All levels</option>
			<option value="info">info</option>
			<option value="error">error</option>
		</select>
		<select class="select select-sm" bind:value={filterAppID} onchange={onFilterChange}>
			<option value="">All apps</option>
			{#each apps as app}
				<option value={app.id}>{app.name}</option>
			{/each}
		</select>
		<button class="btn btn-sm btn-outline" onclick={load}>Refresh</button>
		<button class="btn btn-sm btn-error btn-outline" disabled={cleaning} onclick={cleanupOldLogs}>
			{cleaning ? 'Cleaning...' : 'Clean up (>7 days)'}
		</button>
	</div>

	{#if loading}
		<span class="loading loading-spinner"></span>
	{:else if error}
		<div class="alert alert-error"><span>{error}</span></div>
	{:else if entries.length === 0}
		<div class="alert alert-info"><span>No log entries found.</span></div>
	{:else}
		<div class="overflow-x-auto">
			<table class="table table-xs table-zebra">
				<thead>
					<tr>
						<th>Time</th>
						<th>Level</th>
						<th>Type</th>
						<th>Summary</th>
						<th></th>
					</tr>
				</thead>
				<tbody>
					{#each entries as e}
						{@const p = parsePayload(e.payload)}
						<tr>
							<td class="text-xs whitespace-nowrap">{new Date(e.ts * 1000).toLocaleString()}</td>
							<td>
								<span class="badge badge-sm {e.level === 'error' ? 'badge-error' : 'badge-success'}">
									{e.level}
								</span>
							</td>
							<td><span class="badge badge-ghost badge-sm">{e.event_type}</span></td>
							<td class="text-xs">
								{#if e.event_type === 'api_call'}
									<span class="font-medium">{p.app_name || p.app_id || '-'}</span>
									<span class="mx-1 opacity-50">/</span>
									<span>{p.api_key || '-'}</span>
									<span class="mx-1 opacity-50">/</span>
									<span class="badge badge-xs {p.status_code >= 400 ? 'badge-error' : p.status_code > 0 ? 'badge-success' : 'badge-warning'}">
										{p.status_code || 'N/A'}
									</span>
									{#if p.elapsed_ms != null}
										<span class="ml-1 opacity-60">{p.elapsed_ms}ms</span>
									{/if}
								{:else if e.event_type === 'user_action'}
									<span class="font-medium">{p.action || '-'}</span>
								{:else if e.event_type === 'scheduler'}
									<span class="font-medium">{p.event || '-'}</span>
								{:else}
									<span class="font-mono truncate max-w-xs inline-block">{p.message || JSON.stringify(p).slice(0, 80)}</span>
								{/if}
							</td>
							<td>
								<button class="btn btn-xs btn-ghost" onclick={() => toggleExpand(e.id)}>
									{expandedId === e.id ? 'Hide' : 'Detail'}
								</button>
							</td>
						</tr>
						{#if expandedId === e.id}
							<tr>
								<td colspan="5" class="bg-base-200 p-3">
									{#if e.event_type === 'api_call'}
										<div class="grid grid-cols-2 md:grid-cols-3 gap-2 text-xs mb-2">
											<div><span class="opacity-60">App:</span> {p.app_name || '-'} <span class="opacity-40">({p.app_id || '-'})</span></div>
											<div><span class="opacity-60">Task ID:</span> {p.task_id || '-'}</div>
											<div><span class="opacity-60">API Key:</span> {p.api_key || '-'}</div>
											<div><span class="opacity-60">Status:</span> {p.status_code || 'N/A'}</div>
											<div><span class="opacity-60">Elapsed:</span> {p.elapsed_ms != null ? `${p.elapsed_ms}ms` : '-'}</div>
											<div><span class="opacity-60">Request ID:</span> <span class="font-mono">{p.request_id || '-'}</span></div>
											<div class="col-span-2 md:col-span-3"><span class="opacity-60">URL:</span> <span class="font-mono break-all">{p.url || '-'}</span></div>
											{#if p.error}
												<div class="col-span-2 md:col-span-3 text-error"><span class="opacity-60">Error:</span> {p.error}</div>
											{/if}
										</div>
									{:else}
										<pre class="text-xs font-mono whitespace-pre-wrap break-all">{formatPayload(e.payload)}</pre>
									{/if}
								</td>
							</tr>
						{/if}
					{/each}
				</tbody>
			</table>
		</div>

		<div class="flex justify-center mt-4 gap-2">
			<button class="btn btn-sm" disabled={currentPage <= 1} onclick={prevPage}>Prev</button>
			<span class="btn btn-sm btn-ghost no-animation">{currentPage} / {totalPages}</span>
			<button class="btn btn-sm" disabled={currentPage >= totalPages} onclick={nextPage}>Next</button>
		</div>
	{/if}
</div>
