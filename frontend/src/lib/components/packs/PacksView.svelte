<script lang="ts">
    import {onMount} from 'svelte';
    import {showToast} from '$lib/stores/ui.svelte';
    import {
        getCachedThumbnail,
        loadThumbnail,
        isThumbnailCached,
    } from '$lib/stores/imagecache.svelte';
    import EmptyState from '$lib/components/shared/EmptyState.svelte';
    import LoadingState from '$lib/components/shared/LoadingState.svelte';
    import ViewHeader from '$lib/components/shared/ViewHeader.svelte';
    import {
        refreshPacks,
        getPacks,
        getPacksAvailable,
        getPacksLoading,
        getPacksError,
        getOutputs,
        getActivePack,
        getActiveScene,
        getCurrentPack,
        getSelectedPack,
        setSelectedPack,
    } from '$lib/stores/packs.svelte';

    let busy = $state(false);

    let packs = $derived(getPacks());
    let pack = $derived(getCurrentPack());
    // A pack records the outputs it was built for; fall back to the live
    // display list so a brand-new pack still shows a column per monitor.
    let outputs = $derived(pack?.outputs?.length ? pack.outputs : getOutputs());

    onMount(() => {
        void reload();
    });

    async function reload() {
        await refreshPacks();
        queueThumbnails();
    }

    function queueThumbnails() {
        const p = getCurrentPack();
        if (!p) return;
        for (const scene of p.scenes ?? []) {
            for (const path of Object.values(scene.images ?? {})) {
                if (path && !isThumbnailCached(path)) void loadThumbnail(path);
            }
        }
    }

    // Switching packs pulls in a different set of images.
    $effect(() => {
        const _ = getSelectedPack();
        queueThumbnails();
    });

    async function withBusy(label: string, fn: () => Promise<void>) {
        if (busy) return;
        busy = true;
        try {
            await fn();
            await reload();
        } catch (e) {
            showToast(
                `${label}: ${e instanceof Error ? e.message : String(e)}`
            );
        } finally {
            busy = false;
        }
    }

    async function handleCreatePack() {
        const name = window.prompt('New pack name');
        if (!name?.trim()) return;
        await withBusy('Create pack', async () => {
            const {CreatePack} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await CreatePack(name.trim(), [], '');
            setSelectedPack(name.trim());
        });
    }

    async function handleAddScene() {
        if (!pack) return;
        const suggested = `scene-${String((pack.scenes?.length ?? 0) + 1).padStart(2, '0')}`;
        const name = window.prompt('New scene name', suggested);
        if (!name?.trim()) return;
        await withBusy('Add scene', async () => {
            const {AddPackScene} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await AddPackScene(pack!.name, name.trim());
        });
    }

    async function handleRemoveScene(scene: string) {
        if (!pack) return;
        await withBusy('Remove scene', async () => {
            const {RemovePackScene} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await RemovePackScene(pack!.name, scene);
        });
    }

    async function handleAssign(scene: string, output: string) {
        if (!pack) return;
        const {OpenFileDialog} = await import(
            '../../../../wailsjs/go/main/App'
        );
        const path = await OpenFileDialog();
        if (!path) return;
        await withBusy('Assign wallpaper', async () => {
            const {AssignPackImage} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await AssignPackImage(pack!.name, scene, output, path);
        });
    }

    async function handleClear(scene: string, output: string) {
        if (!pack) return;
        await withBusy('Clear wallpaper', async () => {
            const {AssignPackImage} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await AssignPackImage(pack!.name, scene, output, '');
        });
    }

    // Applying is delegated to the omarchy-wallpaper-pack CLI, which owns the
    // blueprint-before-scene ordering and the live per-output symlinks.
    async function handleApply(scene: string, withTheme: boolean) {
        if (!pack) return;
        await withBusy('Apply pack', async () => {
            const {ApplyPack} = await import('../../../../wailsjs/go/main/App');
            await ApplyPack(pack!.name, scene, withTheme);
            showToast(
                withTheme
                    ? `Applied ${pack!.name} / ${scene} with theme`
                    : `Applied ${pack!.name} / ${scene}`
            );
        });
    }
</script>

{#if getPacksLoading() && packs.length === 0}
    <LoadingState message="Loading wallpaper packs…" />
{:else if !getPacksAvailable()}
    <EmptyState
        title="Wallpaper packs unavailable"
        body="Packs assign a different wallpaper to each display and need the omarchy-wallpaper-pack helper on your PATH."
    />
{:else if packs.length === 0}
    <EmptyState
        title="No wallpaper packs yet"
        body="A pack holds scenes, and each scene sets one wallpaper per display."
        actionLabel="New pack"
        onaction={handleCreatePack}
    />
{:else}
    <div class="flex h-full flex-col">
        <ViewHeader>
            <select
                class="bg-bg-surface border-border text-fg-primary border px-2 py-1 text-[12px]"
                value={pack?.name ?? ''}
                onchange={e =>
                    setSelectedPack(
                        (e.currentTarget as HTMLSelectElement).value
                    )}
                title="Select a wallpaper pack"
            >
                {#each packs as p (p.name)}
                    <option value={p.name}>{p.name}</option>
                {/each}
            </select>

            <span class="text-fg-dimmed text-[12px]">
                {pack?.scenes?.length ?? 0} scenes · {outputs.length} outputs
            </span>

            {#if getActivePack()}
                <span class="text-accent text-[12px]">
                    active: {getActivePack()}{getActiveScene()
                        ? ` / ${getActiveScene()}`
                        : ''}
                </span>
            {/if}

            <span class="flex-1"></span>

            {#if pack?.blueprint}
                <span
                    class="text-fg-dimmed text-[12px]"
                    title="Applied before the scene when you use “Apply + theme”"
                >
                    theme: {pack.blueprint}
                </span>
            {/if}

            <button
                class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[12px]"
                onclick={handleAddScene}
                disabled={busy}
                title="Add an empty scene to this pack"
            >
                Add scene
            </button>
            <button
                class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[12px]"
                onclick={handleCreatePack}
                disabled={busy}
                title="Create a new pack for the connected displays"
            >
                New pack
            </button>
        </ViewHeader>

        {#if getPacksError()}
            <div
                class="text-destructive border-border border-b px-3 py-2 text-[12px]"
            >
                {getPacksError()}
            </div>
        {/if}

        <div class="flex-1 overflow-y-auto">
            {#if (pack?.scenes?.length ?? 0) === 0}
                <EmptyState
                    title="This pack has no scenes"
                    body="A scene sets one wallpaper per display. Add one to get started."
                    actionLabel="Add scene"
                    onaction={handleAddScene}
                />
            {:else}
                {#each pack?.scenes ?? [] as scene (scene.name)}
                    {@const isActive =
                        getActivePack() === pack?.name &&
                        getActiveScene() === scene.name}
                    <div
                        class="border-border border-b px-3 py-2 {isActive
                            ? 'bg-accent-muted'
                            : ''}"
                    >
                        <div class="mb-2 flex items-center gap-2">
                            <span class="text-fg-primary text-[12px]">
                                {scene.name}
                            </span>
                            {#if isActive}
                                <span class="text-accent text-[11px]"
                                    >on screen</span
                                >
                            {/if}

                            <span class="flex-1"></span>

                            <button
                                class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[11px]"
                                onclick={() => handleApply(scene.name, false)}
                                disabled={busy}
                                title="Set these wallpapers on your displays"
                            >
                                Apply
                            </button>
                            <button
                                class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover border px-2 py-1 text-[11px]"
                                onclick={() => handleApply(scene.name, true)}
                                disabled={busy || !pack?.blueprint}
                                title={pack?.blueprint
                                    ? `Apply the wallpapers and the “${pack.blueprint}” theme`
                                    : 'This pack has no theme blueprint'}
                            >
                                Apply + theme
                            </button>
                            <button
                                class="bg-bg-surface border-border text-destructive hover:bg-bg-hover border px-2 py-1 text-[11px]"
                                onclick={() => handleRemoveScene(scene.name)}
                                disabled={busy}
                                title="Remove this scene (wallpaper files are kept)"
                            >
                                Remove
                            </button>
                        </div>

                        <div class="flex flex-wrap gap-2">
                            {#each outputs as output (output)}
                                {@const path = scene.images?.[output] ?? ''}
                                <div class="w-40">
                                    <button
                                        class="border-border hover:border-border-focus relative block h-24 w-full overflow-hidden border"
                                        onclick={() =>
                                            handleAssign(scene.name, output)}
                                        disabled={busy}
                                        title={path
                                            ? `${output} — ${path}\nClick to replace`
                                            : `${output} — click to choose a wallpaper`}
                                    >
                                        {#if path && getCachedThumbnail(path)}
                                            <img
                                                src={getCachedThumbnail(path)}
                                                alt=""
                                                class="h-full w-full object-cover"
                                            />
                                        {:else if path}
                                            <span
                                                class="text-fg-dimmed flex h-full items-center justify-center text-[11px]"
                                            >
                                                loading…
                                            </span>
                                        {:else}
                                            <span
                                                class="text-fg-dimmed flex h-full items-center justify-center text-[11px]"
                                            >
                                                empty
                                            </span>
                                        {/if}

                                        <!-- Sits on the image, so a fixed scrim
                                             rather than theme tokens. -->
                                        <span
                                            class="absolute inset-x-0 bottom-0 bg-black/70 px-1 py-0.5 text-left text-[10px] text-white"
                                        >
                                            {output}
                                        </span>
                                    </button>

                                    {#if path}
                                        <button
                                            class="text-fg-dimmed hover:text-fg-primary mt-1 w-full text-left text-[10px]"
                                            onclick={() =>
                                                handleClear(scene.name, output)}
                                            disabled={busy}
                                            title="Clear this display for this scene"
                                        >
                                            clear
                                        </button>
                                    {/if}
                                </div>
                            {/each}
                        </div>
                    </div>
                {/each}
            {/if}
        </div>
    </div>
{/if}
