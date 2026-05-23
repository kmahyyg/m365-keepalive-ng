<script lang="ts">
	import { goto } from '$app/navigation';
	import { setup } from '$lib/auth.svelte';

	let password = $state('');
	let confirm = $state('');
	let error = $state('');

	async function handleSubmit(e: Event) {
		e.preventDefault();
		error = '';
		if (password !== confirm) {
			error = 'Passwords do not match.';
			return;
		}
		try {
			await setup(password);
			goto('/login');
		} catch (err: any) {
			error = err.message;
		}
	}
</script>

<div class="flex items-center justify-center min-h-screen">
	<div class="card w-96 bg-base-100 shadow-xl">
		<div class="card-body">
			<h2 class="card-title text-2xl mb-2">M365 Keepalive</h2>
			<p class="text-base-content/70 mb-4">Set a password to protect this app.</p>
			{#if error}
				<div class="alert alert-error mb-3"><span>{error}</span></div>
			{/if}
			<form onsubmit={handleSubmit}>
				<label class="label mb-3">
					<span class="label-text">Password</span>
					<input type="password" bind:value={password} class="input" placeholder="Min 8 characters" required />
				</label>
				<label class="label mb-4">
					<span class="label-text">Confirm password</span>
					<input type="password" bind:value={confirm} class="input" placeholder="Repeat password" required />
				</label>
				<button type="submit" class="btn btn-primary w-full">Set password</button>
			</form>
		</div>
	</div>
</div>
