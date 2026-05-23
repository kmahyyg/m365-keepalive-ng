<script lang="ts">
	let { type = 'info', message = '', onclose }: { type?: 'success' | 'error' | 'info'; message: string; onclose?: () => void } = $props();
</script>

{#if message}
	<div class="alert alert-{type} mb-4">
		<span>{message}</span>
		{#if onclose}
			<button class="btn btn-sm btn-ghost" onclick={onclose}>x</button>
		{/if}
	</div>
{/if}
