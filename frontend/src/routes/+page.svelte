<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { OAuthApp, Task, LogsResponse, StatusResponse, StatsResponse } from '$lib/types';

	let apps = $state<OAuthApp[]>([]);
	let tasks = $state<Task[]>([]);
	let logs = $state<LogsResponse | null>(null);
	let status = $state<StatusResponse | null>(null);
	let stats = $state<StatsResponse | null>(null);
	let loading = $state(true);
	let error = $state('');

	onMount(async () => {
		try {
			const [a, t, l, s, st] = await Promise.all([
				api.get<OAuthApp[]>('/api/oauth-apps'),
				api.get<Task[]>('/api/tasks'),
				api.get<LogsResponse>('/api/logs?limit=10'),
				api.get<StatusResponse>('/api/status'),
				api.get<StatsResponse>('/api/stats')
			]);
			apps = a;
			tasks = t;
			logs = l;
			status = s;
			stats = st;
		} catch (err: any) {
			error = err.message;
		}
		loading = false;
	});

	let entries = $derived(logs?.entries ?? []);
	let runningTaskIDs = $derived(new Set(status?.running_tasks ?? []));
	let appMap = $derived(Object.fromEntries(apps.map((a) => [a.id, a.name])));
</script>

<div class="container mx-auto p-6">
	<h1 class="text-3xl font-bold mb-6">Dashboard</h1>

	{#if error}
		<div class="alert alert-error mb-4"><span>{error}</span></div>
	{:else if loading}
		<div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4 mb-8">
			<div class="skeleton h-24 rounded-box"></div>
			<div class="skeleton h-24 rounded-box"></div>
			<div class="skeleton h-24 rounded-box"></div>
			<div class="skeleton h-24 rounded-box"></div>
		</div>
	{:else}
		<div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4 mb-8">
			<div class="stat bg-base-100 rounded-box shadow">
				<div class="stat-title">OAuth Apps</div>
				<div class="stat-value text-primary">{apps.length}</div>
			</div>
			<div class="stat bg-base-100 rounded-box shadow">
				<div class="stat-title">Tasks</div>
				<div class="stat-value text-secondary">{tasks.length}</div>
				<div class="stat-desc">{tasks.filter((t) => t.enabled).length} enabled</div>
			</div>
			<div class="stat bg-base-100 rounded-box shadow">
				<div class="stat-title">Total Logs</div>
				<div class="stat-value">{logs?.total ?? 0}</div>
			</div>
			<div class="stat bg-base-100 rounded-box shadow">
				<div class="stat-title">Failed API Calls</div>
				<div class="stat-value text-error">{stats?.failed_api_calls ?? 0}</div>
			</div>
		</div>

		<div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
			<div class="card bg-base-100 shadow">
				<div class="card-body">
					<h2 class="card-title">Recent Activity</h2>
					{#if entries.length === 0}
						<p class="text-base-content/50">No activity yet.</p>
					{:else}
						<div class="overflow-x-auto">
							<table class="table table-xs">
								<thead>
									<tr><th>Time</th><th>Type</th><th>Level</th></tr>
								</thead>
								<tbody>
									{#each entries as e}
										<tr>
											<td class="text-xs">{new Date(e.ts * 1000).toLocaleString()}</td>
											<td><span class="badge badge-ghost badge-sm">{e.event_type}</span></td>
											<td><span class="badge badge-sm {e.level === 'error' ? 'badge-error' : 'badge-success'}">{e.level}</span></td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					{/if}
				</div>
			</div>

			<div class="card bg-base-100 shadow">
				<div class="card-body">
					<h2 class="card-title">App Task Runtime</h2>
					{#if tasks.length === 0}
						<p class="text-base-content/50">No app tasks.</p>
					{:else}
						<ul class="space-y-2">
							{#each tasks as task}
								<li class="flex justify-between text-sm">
									<span class="font-medium">{appMap[task.app_id] ?? task.app_id}</span>
									<span class="badge badge-sm {runningTaskIDs.has(task.id) ? 'badge-success' : 'badge-neutral'}">
										{runningTaskIDs.has(task.id) ? 'running' : 'stopped'}
									</span>
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			</div>
		</div>
	{/if}
</div>
