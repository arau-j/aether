<script lang="ts">
    // Mounted once at the app root. A wallpaper card files an image into a pack
    // by calling openAddToPack(path) — the card itself stays a plain button.
    import {showToast} from '$lib/stores/ui.svelte';
    import {
        getPendingImage,
        closeAddToPack,
        getPacks,
        getPacksAvailable,
        getOutputs,
        refreshPacks,
    } from '$lib/stores/packs.svelte';

    let pack = $state('');
    let scene = $state('');
    let output = $state('');
    let busy = $state(false);

    let image = $derived(getPendingImage());
    let packs = $derived(getPacks());
    let current = $derived(packs.find(p => p.name === pack) ?? null);
    let scenes = $derived(current?.scenes ?? []);
    let outputs = $derived(
        current?.outputs?.length ? current.outputs : getOutputs()
    );

    // Seed the selects when the dialog opens, and keep them valid if the packs
    // change underneath (the CLI and its cycle timer also write these files).
    $effect(() => {
        if (!image) return;
        const list = getPacks();
        if (list.length === 0) return;
        if (!list.some(p => p.name === pack)) pack = list[0].name;

        const p = list.find(x => x.name === pack);
        const sceneNames = (p?.scenes ?? []).map(s => s.name);
        if (!sceneNames.includes(scene)) scene = sceneNames[0] ?? '';

        const outs = p?.outputs?.length ? p.outputs : getOutputs();
        if (!outs.includes(output)) output = outs[0] ?? '';
    });

    async function handleAdd() {
        if (!image || !pack || !scene || !output || busy) return;
        busy = true;
        try {
            const {AssignPackImage} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await AssignPackImage(pack, scene, output, image);
            await refreshPacks();
            showToast(`Added to ${pack} / ${scene} — ${output}`);
            closeAddToPack();
        } catch (e) {
            showToast(
                `Add to pack failed: ${e instanceof Error ? e.message : String(e)}`
            );
        } finally {
            busy = false;
        }
    }
</script>

{#if image && getPacksAvailable()}
    <!-- Chrome, not imagery: theme tokens so it inverts with light mode. -->
    <div
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/60"
        role="presentation"
        onclick={closeAddToPack}
    >
        <div
            class="bg-bg-secondary border-border w-[380px] border p-4"
            role="dialog"
            aria-label="Add wallpaper to pack"
            tabindex="-1"
            onclick={e => e.stopPropagation()}
            onkeydown={e => {
                if (e.key === 'Escape') closeAddToPack();
            }}
        >
            <div class="text-fg-primary mb-3 text-[13px]">Add to pack</div>

            {#if packs.length === 0}
                <p class="text-fg-secondary mb-3 text-[12px]">
                    No packs yet — create one in the Packs tab first.
                </p>
            {:else}
                <label class="text-fg-secondary mb-2 block text-[11px]">
                    Pack
                    <select
                        class="bg-bg-surface border-border text-fg-primary mt-1 w-full border px-2 py-1 text-[12px]"
                        bind:value={pack}
                    >
                        {#each packs as p (p.name)}
                            <option value={p.name}>{p.name}</option>
                        {/each}
                    </select>
                </label>

                <label class="text-fg-secondary mb-2 block text-[11px]">
                    Scene
                    <select
                        class="bg-bg-surface border-border text-fg-primary mt-1 w-full border px-2 py-1 text-[12px]"
                        bind:value={scene}
                    >
                        {#each scenes as s (s.name)}
                            <option value={s.name}>{s.name}</option>
                        {/each}
                    </select>
                </label>

                <label class="text-fg-secondary mb-3 block text-[11px]">
                    Display
                    <select
                        class="bg-bg-surface border-border text-fg-primary mt-1 w-full border px-2 py-1 text-[12px]"
                        bind:value={output}
                    >
                        {#each outputs as o (o)}
                            <option value={o}>{o}</option>
                        {/each}
                    </select>
                </label>
            {/if}

            <div class="flex justify-end gap-2">
                <button
                    class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[12px]"
                    onclick={closeAddToPack}
                >
                    Cancel
                </button>
                <button
                    class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[12px]"
                    onclick={handleAdd}
                    disabled={busy || !scene || !output}
                    title={scenes.length === 0
                        ? 'This pack has no scenes yet'
                        : 'Assign this wallpaper to the chosen display'}
                >
                    {busy ? 'Adding…' : 'Add'}
                </button>
            </div>
        </div>
    </div>
{/if}
