<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { LogsResponse, LogEntry } from '$lib/types';

	const PAGE_SIZE = 50;

	let entries = $state<LogEntry[]>([]);
	let total = $state(0);
	let currentPage = $state(1);
	let filterType = $state('');
	let loading = $state(true);
	let error = $state('');

	let totalPages = $derived(Math.ceil(total / PAGE_SIZE) || 1);

	onMount(() => {
		load();
	});

	async function load() {
		loading = true;
		error = '';
		try {
			const data = await api.get<LogsResponse>(
				`/api/logs?page=${currentPage}&limit=${PAGE_SIZE}&event_type=${encodeURIComponent(filterType)}`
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

	function formatPayload(payload: string): string {
		try {
			return JSON.stringify(JSON.parse(payload), null, 0);
		} catch {
			return payload;
		}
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
		<button class="btn btn-sm btn-outline" onclick={load}>Refresh</button>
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
					<tr><th>Time</th><th>Level</th><th>Type</th><th>Payload</th></tr>
				</thead>
				<tbody>
					{#each entries as e}
						<tr>
							<td class="text-xs whitespace-nowrap">{new Date(e.ts * 1000).toLocaleString()}</td>
							<td>
								<span class="badge badge-sm {e.level === 'error' ? 'badge-error' : 'badge-success'}">
									{e.level}
								</span>
							</td>
							<td><span class="badge badge-ghost badge-sm">{e.event_type}</span></td>
							<td class="font-mono text-xs max-w-xs truncate" title={formatPayload(e.payload)}>
								{formatPayload(e.payload)}
							</td>
						</tr>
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
