<script lang="ts">
	import { goto } from '$app/navigation';
	import { login } from '$lib/auth.svelte';

	let password = $state('');
	let error = $state('');

	async function handleSubmit(e: Event) {
		e.preventDefault();
		error = '';
		try {
			await login(password);
			goto('/');
		} catch (err: any) {
			error = err.message;
		}
	}
</script>

<div class="flex items-center justify-center min-h-screen">
	<div class="card w-96 bg-base-100 shadow-xl">
		<div class="card-body">
			<h2 class="card-title text-2xl mb-4">M365 Keepalive</h2>
			{#if error}
				<div class="alert alert-error mb-3"><span>{error}</span></div>
			{/if}
			<form onsubmit={handleSubmit}>
				<label class="label mb-4">
					<span class="label-text">Password</span>
					<input type="password" bind:value={password} class="input" placeholder="Enter password" required />
				</label>
				<button type="submit" class="btn btn-primary w-full">Login</button>
			</form>
		</div>
	</div>
</div>
