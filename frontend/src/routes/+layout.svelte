<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { authState, checkAuth } from '$lib/auth.svelte';
	import Navbar from '$lib/components/Navbar.svelte';
	import '../app.css';

	let { children } = $props();
	let ready = $state(false);

	onMount(async () => {
		await checkAuth();
		ready = true;
	});

	$effect(() => {
		if (!ready) return;
		const path = page.url.pathname;

		if (!authState.setupDone && path !== '/setup') {
			goto('/setup');
		} else if (authState.setupDone && !authState.loggedIn && path !== '/login') {
			goto('/login');
		} else if (authState.loggedIn && (path === '/login' || path === '/setup')) {
			goto('/');
		}
	});

	let showNavbar = $derived(
		authState.loggedIn && page.url.pathname !== '/setup' && page.url.pathname !== '/login'
	);
</script>

{#if !ready}
	<div class="flex items-center justify-center min-h-screen">
		<span class="loading loading-spinner loading-lg"></span>
	</div>
{:else}
	{#if showNavbar}
		<Navbar />
	{/if}
	{@render children()}
{/if}
