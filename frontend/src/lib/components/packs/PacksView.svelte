<script lang="ts">
    import {onMount} from 'svelte';
    import {showToast, setActiveTab} from '$lib/stores/ui.svelte';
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
        setPendingSlot,
    } from '$lib/stores/packs.svelte';

    let busy = $state(false);
    // Which slot's replace menu is open, as `${scene}|${output}`; '' for none.
    let openSlotMenu = $state('');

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

    async function handleRenamePack() {
        if (!pack) return;
        const from = pack.name;
        const to = window.prompt('Rename pack', from);
        if (!to?.trim() || to.trim() === from) return;
        await withBusy('Rename pack', async () => {
            const {RenamePack} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await RenamePack(from, to.trim());
            setSelectedPack(to.trim());
            // Renaming moved the directory the live `pack` symlink points at,
            // so re-apply to re-point it rather than leaving it dangling.
            if (getActivePack() === from) {
                const {ApplyPack} = await import(
                    '../../../../wailsjs/go/main/App'
                );
                await ApplyPack(to.trim(), getActiveScene(), false);
            }
        });
    }

    async function handleRenameScene(scene: string) {
        if (!pack) return;
        const to = window.prompt('Rename set', scene);
        if (!to?.trim() || to.trim() === scene) return;
        await withBusy('Rename set', async () => {
            const {RenameScene} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await RenameScene(pack!.name, scene, to.trim());
            // `next` resolves the current position by scene name.
            if (getActivePack() === pack!.name && getActiveScene() === scene) {
                const {ApplyPack} = await import(
                    '../../../../wailsjs/go/main/App'
                );
                await ApplyPack(pack!.name, to.trim(), false);
            }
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

    async function handleReplaceFromFile(scene: string, output: string) {
        if (!pack) return;
        openSlotMenu = '';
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

    // Remember the destination, then hand the user to the wallhaven browser.
    // Picking a wallpaper there fills this slot and comes back.
    function handleReplaceFromWallhaven(scene: string, output: string) {
        if (!pack) return;
        openSlotMenu = '';
        setPendingSlot({pack: pack.name, scene, output});
        setActiveTab('wallhaven');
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

    // Scene setting wins, then the pack's, then on. Mirrors Pack.ShuffleFor in
    // Go and scene_shuffle in the CLI — all three must agree.
    function shuffleFor(scene: {shuffle?: boolean}): boolean {
        if (scene.shuffle != null) return scene.shuffle;
        if (pack?.shuffle != null) return pack.shuffle;
        return true;
    }

    async function toggleSceneShuffle(scene: {
        name: string;
        shuffle?: boolean;
    }) {
        if (!pack) return;
        const next = !shuffleFor(scene);
        await withBusy('Set shuffle', async () => {
            const {SetSceneShuffle} = await import(
                '../../../../wailsjs/go/main/App'
            );
            // Drop the override when it would just restate the pack default.
            const inherit = (pack!.shuffle ?? true) === next;
            await SetSceneShuffle(pack!.name, scene.name, next, inherit);
        });
    }

    async function togglePackShuffle() {
        if (!pack) return;
        const next = !(pack.shuffle ?? true);
        await withBusy('Set shuffle', async () => {
            const {SetPackShuffle} = await import(
                '../../../../wailsjs/go/main/App'
            );
            await SetPackShuffle(pack!.name, next);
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
                class="bg-bg-surface border-border hover:bg-bg-hover focus-visible:border-accent active:bg-bg-elevated border px-2 py-1 text-[12px] outline-none transition-colors duration-150 {(pack?.shuffle ??
                true)
                    ? 'text-accent'
                    : 'text-fg-dimmed'}"
                onclick={togglePackShuffle}
                disabled={busy}
                aria-pressed={pack?.shuffle ?? true}
                title={(pack?.shuffle ?? true)
                    ? 'Shuffle is on for this pack — each apply deals the images out across your displays. Click to pin images to specific displays.'
                    : 'Images are pinned to specific displays. Click to shuffle them on every apply.'}
            >
                Shuffle {(pack?.shuffle ?? true) ? 'on' : 'off'}
            </button>
            <button
                class="bg-bg-surface border-border text-fg-primary hover:bg-bg-hover focus-visible:border-accent active:bg-bg-elevated border px-2 py-1 text-[12px] outline-none transition-colors duration-150"
                onclick={handleRenamePack}
                disabled={busy}
                title="Rename this pack"
            >
                Rename
            </button>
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
                            <button
                                class="text-fg-primary hover:text-accent focus-visible:text-accent active:text-accent-hover text-left text-[12px] outline-none transition-colors duration-150"
                                onclick={() => handleRenameScene(scene.name)}
                                disabled={busy}
                                title="Rename this set"
                            >
                                {scene.name}
                            </button>
                            {#if isActive}
                                <span class="text-accent text-[11px]"
                                    >on screen</span
                                >
                            {/if}

                            <button
                                class="border-border hover:bg-bg-hover focus-visible:border-accent active:bg-bg-elevated border px-1.5 py-0.5 text-[10px] outline-none transition-colors duration-150 {shuffleFor(
                                    scene
                                )
                                    ? 'text-accent'
                                    : 'text-fg-dimmed'}"
                                onclick={() => toggleSceneShuffle(scene)}
                                disabled={busy}
                                aria-pressed={shuffleFor(scene)}
                                title={shuffleFor(scene)
                                    ? 'These images are dealt out across your displays on every apply. Click to pin them.'
                                    : 'These images are pinned to specific displays. Click to shuffle them.'}
                            >
                                {shuffleFor(scene)
                                    ? 'shuffled'
                                    : 'pinned'}{scene.shuffle != null
                                    ? '*'
                                    : ''}
                            </button>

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
                            {#each outputs as output, i (output)}
                                {@const path = scene.images?.[output] ?? ''}
                                {@const slotKey = `${scene.name}|${output}`}
                                <div class="relative w-40">
                                    <button
                                        class="border-border hover:border-border-focus focus-visible:border-accent relative block h-24 w-full overflow-hidden border opacity-100 outline-none transition-all duration-150 active:opacity-80 disabled:opacity-50"
                                        onclick={() =>
                                            (openSlotMenu =
                                                openSlotMenu === slotKey
                                                    ? ''
                                                    : slotKey)}
                                        disabled={busy}
                                        aria-haspopup="menu"
                                        aria-expanded={openSlotMenu === slotKey}
                                        title={path
                                            ? `${output} — ${path}\nClick for replace options`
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
                                             rather than theme tokens. A shuffled
                                             scene must not claim a display it
                                             will not necessarily get. -->
                                        <span
                                            class="absolute inset-x-0 bottom-0 bg-black/70 px-1 py-0.5 text-left text-[10px] text-white"
                                        >
                                            {shuffleFor(scene)
                                                ? `#${i + 1}`
                                                : output}
                                        </span>
                                    </button>

                                    {#if openSlotMenu === slotKey}
                                        <!-- Click-away scrim, then the menu —
                                             same anatomy as TagPicker. -->
                                        <div
                                            class="fixed inset-0 z-40"
                                            role="presentation"
                                            onclick={() => (openSlotMenu = '')}
                                        ></div>
                                        <div
                                            class="border-border-focus bg-bg-secondary absolute left-0 top-full z-50 mt-1 min-w-[180px] border shadow-xl"
                                            role="menu"
                                            tabindex="-1"
                                            onkeydown={e => {
                                                if (e.key === 'Escape')
                                                    openSlotMenu = '';
                                            }}
                                        >
                                            <button
                                                class="text-fg-primary hover:bg-bg-hover focus-visible:bg-bg-hover active:bg-bg-elevated block w-full px-2 py-1.5 text-left text-[11px] outline-none transition-colors duration-150"
                                                role="menuitem"
                                                onclick={() =>
                                                    handleReplaceFromWallhaven(
                                                        scene.name,
                                                        output
                                                    )}
                                            >
                                                Replace from Wallhaven…
                                            </button>
                                            <button
                                                class="text-fg-primary hover:bg-bg-hover focus-visible:bg-bg-hover active:bg-bg-elevated block w-full px-2 py-1.5 text-left text-[11px] outline-none transition-colors duration-150"
                                                role="menuitem"
                                                onclick={() =>
                                                    handleReplaceFromFile(
                                                        scene.name,
                                                        output
                                                    )}
                                            >
                                                Replace from file…
                                            </button>
                                            {#if path}
                                                <button
                                                    class="text-destructive hover:bg-bg-hover focus-visible:bg-bg-hover active:bg-bg-elevated border-border block w-full border-t px-2 py-1.5 text-left text-[11px] outline-none transition-colors duration-150"
                                                    role="menuitem"
                                                    onclick={() => {
                                                        openSlotMenu = '';
                                                        handleClear(
                                                            scene.name,
                                                            output
                                                        );
                                                    }}
                                                >
                                                    Clear this display
                                                </button>
                                            {/if}
                                        </div>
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
