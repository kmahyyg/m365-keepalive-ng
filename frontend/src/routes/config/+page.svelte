<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api } from '$lib/api';
	import type { CatalogEntry, GlobalConfig, OAuthApp } from '$lib/types';

	const weekdays = [
		{ value: 1, label: 'Mon' },
		{ value: 2, label: 'Tue' },
		{ value: 3, label: 'Wed' },
		{ value: 4, label: 'Thu' },
		{ value: 5, label: 'Fri' },
		{ value: 6, label: 'Sat' },
		{ value: 0, label: 'Sun' }
	];

	let catalog = $state<CatalogEntry[]>([]);
	let apps = $state<OAuthApp[]>([]);
	let selectedAPIKeys = $state<string[]>([]);
	let workingWeekdays = $state<number[]>([]);
	let startHour = $state(9);
	let endHour = $state(22);
	let intervals = $state<Record<string, number>>({});
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let loading = $state(true);
	let saving = $state(false);
	let passwordSaving = $state(false);
	let error = $state('');
	let alert = $state({ type: '' as 'success' | 'error' | '', message: '' });

	onMount(async () => {
		await load();
	});

	async function load() {
		loading = true;
		error = '';
		try {
			const [appData, catalogData, config] = await Promise.all([
				api.get<OAuthApp[]>('/api/oauth-apps'),
				api.get<CatalogEntry[]>('/api/graph/catalog'),
				api.get<GlobalConfig>('/api/config')
			]);
			apps = appData;
			catalog = catalogData;
			selectedAPIKeys = [...config.selected_api_keys];
			workingWeekdays = [...config.working_weekdays];
			startHour = config.start_hour;
			endHour = config.end_hour;
			intervals = Object.fromEntries(config.app_intervals.map((i) => [i.app_id, i.interval_seconds]));
		} catch (err: any) {
			error = err.message;
		}
		loading = false;
	}

	function toggleAPI(key: string) {
		selectedAPIKeys = selectedAPIKeys.includes(key)
			? selectedAPIKeys.filter((k) => k !== key)
			: [...selectedAPIKeys, key];
	}

	function toggleWeekday(day: number) {
		workingWeekdays = workingWeekdays.includes(day)
			? workingWeekdays.filter((d) => d !== day)
			: [...workingWeekdays, day];
	}

	async function saveConfig() {
		saving = true;
		alert = { type: '', message: '' };
		const app_intervals = apps.map((app) => ({
			app_id: app.id,
			interval_seconds: Math.max(3, Number(intervals[app.id] ?? app.interval_seconds ?? 180))
		}));
		try {
			const saved = await api.put<GlobalConfig>('/api/config', {
				selected_api_keys: selectedAPIKeys,
				working_weekdays: workingWeekdays,
				start_hour: Number(startHour),
				end_hour: Number(endHour),
				app_intervals
			});
			selectedAPIKeys = [...saved.selected_api_keys];
			workingWeekdays = [...saved.working_weekdays];
			startHour = saved.start_hour;
			endHour = saved.end_hour;
			intervals = Object.fromEntries(saved.app_intervals.map((i) => [i.app_id, i.interval_seconds]));
			alert = { type: 'success', message: 'Configuration saved.' };
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
		saving = false;
	}

	async function changePassword(e: Event) {
		e.preventDefault();
		alert = { type: '', message: '' };
		if (newPassword !== confirmPassword) {
			alert = { type: 'error', message: 'New passwords do not match.' };
			return;
		}
		passwordSaving = true;
		try {
			await api.post('/api/auth/change-password', {
				current_password: currentPassword,
				new_password: newPassword
			});
			alert = { type: 'success', message: 'Password changed. Sign in again.' };
			await goto('/login');
		} catch (err: any) {
			alert = { type: 'error', message: err.message };
		}
		passwordSaving = false;
	}
</script>

<div class="container mx-auto p-6">
	<h1 class="text-3xl font-bold mb-6">Configuration</h1>

	{#if alert.message}
		<div class="alert alert-{alert.type} mb-4">
			<span>{alert.message}</span>
		</div>
	{/if}

	{#if loading}
		<span class="loading loading-spinner"></span>
	{:else if error}
		<div class="alert alert-error"><span>{error}</span></div>
	{:else}
		<div class="grid grid-cols-1 xl:grid-cols-2 gap-6">
			<section class="space-y-4">
				<h2 class="text-xl font-semibold">Graph APIs</h2>
				<div class="overflow-x-auto">
					<table class="table table-sm table-zebra">
						<thead>
							<tr><th></th><th>API</th><th>Permission</th><th>Method</th></tr>
						</thead>
						<tbody>
							{#each catalog as entry}
								<tr>
									<td>
										<input
											type="checkbox"
											class="checkbox checkbox-sm"
											checked={selectedAPIKeys.includes(entry.key)}
											onchange={() => toggleAPI(entry.key)}
										/>
									</td>
									<td>
										<div class="font-medium">{entry.description}</div>
										<div class="font-mono text-xs opacity-60">{entry.key}</div>
									</td>
									<td><span class="badge badge-ghost badge-sm">{entry.permission}</span></td>
									<td>{entry.method}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>

			<section class="space-y-6">
				<div class="space-y-4">
					<h2 class="text-xl font-semibold">Working Time</h2>
					<div class="flex flex-wrap gap-2">
						{#each weekdays as day}
							<label class="btn btn-sm {workingWeekdays.includes(day.value) ? 'btn-primary' : 'btn-outline'}">
								<input
									type="checkbox"
									class="hidden"
									checked={workingWeekdays.includes(day.value)}
									onchange={() => toggleWeekday(day.value)}
								/>
								{day.label}
							</label>
						{/each}
					</div>
					<div class="grid grid-cols-2 gap-3 max-w-sm">
						<label class="label">
							<span class="label-text">Start hour</span>
							<input type="number" min="0" max="23" class="input" bind:value={startHour} />
						</label>
						<label class="label">
							<span class="label-text">End hour</span>
							<input type="number" min="1" max="24" class="input" bind:value={endHour} />
						</label>
					</div>
				</div>

				<div class="space-y-4">
					<h2 class="text-xl font-semibold">App Intervals</h2>
					{#if apps.length === 0}
						<div class="alert alert-info"><span>No Azure AD apps configured.</span></div>
					{:else}
						<div class="overflow-x-auto">
							<table class="table table-sm">
								<thead>
									<tr><th>App</th><th>Seconds</th></tr>
								</thead>
								<tbody>
									{#each apps as app}
										<tr>
											<td>{app.name}</td>
											<td>
												<input
													type="number"
													min="3"
													class="input input-sm w-28"
													bind:value={intervals[app.id]}
												/>
											</td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					{/if}
				</div>

				<div>
					<button class="btn btn-primary" disabled={saving} onclick={saveConfig}>
						{saving ? 'Saving...' : 'Save Configuration'}
					</button>
				</div>

				<form class="space-y-3 max-w-md" onsubmit={changePassword}>
					<h2 class="text-xl font-semibold">Password</h2>
					<label class="label">
						<span class="label-text">Current password</span>
						<input type="password" class="input" bind:value={currentPassword} required />
					</label>
					<label class="label">
						<span class="label-text">New password</span>
						<input type="password" class="input" bind:value={newPassword} minlength="8" required />
					</label>
					<label class="label">
						<span class="label-text">Confirm password</span>
						<input type="password" class="input" bind:value={confirmPassword} minlength="8" required />
					</label>
					<button class="btn btn-outline" type="submit" disabled={passwordSaving}>
						{passwordSaving ? 'Changing...' : 'Change Password'}
					</button>
				</form>
			</section>
		</div>
	{/if}
</div>
