<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { logout } from '$lib/auth.svelte';

	const links = [
		{ href: '/', label: 'Dashboard' },
		{ href: '/apps', label: 'OAuth Apps' },
		{ href: '/tasks', label: 'Tasks' },
		{ href: '/config', label: 'Config' },
		{ href: '/logs', label: 'Logs' }
	];

	async function handleLogout() {
		await logout();
		goto('/login');
	}
</script>

<div class="navbar bg-base-100 shadow-sm">
	<div class="flex-1">
		<a href="/" class="btn btn-ghost text-xl">M365 Keepalive</a>
	</div>
	<div class="hidden md:flex flex-none">
		<ul class="menu menu-horizontal px-1">
			{#each links as link}
				<li>
					<a
						href={link.href}
						class={page.url.pathname === link.href ? 'menu-active' : ''}
					>
						{link.label}
					</a>
				</li>
			{/each}
			<li>
				<button onclick={handleLogout} class="text-error">Logout</button>
			</li>
		</ul>
	</div>
	<div class="dropdown dropdown-end md:hidden">
		<div tabindex="0" role="button" class="btn btn-ghost">
			<svg xmlns="http://www.w3.org/2000/svg" class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
				<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16" />
			</svg>
		</div>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<ul tabindex="0" class="menu menu-sm dropdown-content mt-3 z-[1] p-2 shadow bg-base-100 rounded-box w-52">
			{#each links as link}
				<li>
					<a
						href={link.href}
						class={page.url.pathname === link.href ? 'menu-active' : ''}
					>
						{link.label}
					</a>
				</li>
			{/each}
			<li><button onclick={handleLogout} class="text-error">Logout</button></li>
		</ul>
	</div>
</div>
