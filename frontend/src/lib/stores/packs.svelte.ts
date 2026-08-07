import type {packs as packsModel, main} from '../../../wailsjs/go/models';

type Pack = packsModel.Pack;
type PacksStatus = main.PacksStatus;

// --- Reactive state ---
let available = $state<boolean>(false);
let outputs = $state<string[]>([]);
let activePack = $state<string>('');
let activeScene = $state<string>('');
let packs = $state<Pack[]>([]);
let selectedPack = $state<string>('');
let loading = $state<boolean>(false);
let error = $state<string>('');
// Image waiting to be filed into a pack. Set by the "Add to pack" action on a
// wallpaper card; consumed by the shared AddToPackDialog mounted once in App.
let pendingImage = $state<string>('');

// --- Getters ---
export const getPacksAvailable = (): boolean => available;
export const getOutputs = (): string[] => outputs;
export const getActivePack = (): string => activePack;
export const getActiveScene = (): string => activeScene;
export const getPacks = (): Pack[] => packs;
export const getSelectedPack = (): string => selectedPack;
export const getPacksLoading = (): boolean => loading;
export const getPacksError = (): string => error;

/** The currently selected pack, or the first one, or null when there are none. */
export function getCurrentPack(): Pack | null {
    if (packs.length === 0) return null;
    return packs.find(p => p.name === selectedPack) ?? packs[0];
}

// --- Setters ---
export function setSelectedPack(name: string): void {
    selectedPack = name;
}

export function setPacksError(message: string): void {
    error = message;
}

export const getPendingImage = (): string => pendingImage;

/** Opens the "add to pack" dialog for an already-downloaded local image. */
export function openAddToPack(imagePath: string): void {
    pendingImage = imagePath;
}

export function closeAddToPack(): void {
    pendingImage = '';
}

/**
 * Refreshes support status and the pack list from disk.
 *
 * The pack files are also written by the omarchy-wallpaper-pack CLI and mutated
 * by its cycle timer, so this re-reads rather than trusting cached state.
 */
export async function refreshPacks(): Promise<void> {
    loading = true;
    error = '';
    try {
        const {GetPacksStatus, GetPacks} = await import(
            '../../../wailsjs/go/main/App'
        );

        const status: PacksStatus = await GetPacksStatus();
        available = status.available;
        outputs = status.outputs ?? [];
        activePack = status.pack ?? '';
        activeScene = status.scene ?? '';

        if (!available) {
            packs = [];
            return;
        }

        packs = (await GetPacks()) ?? [];
        if (packs.length > 0 && !packs.some(p => p.name === selectedPack)) {
            selectedPack = activePack || packs[0].name;
        }
    } catch (e) {
        error = e instanceof Error ? e.message : String(e);
        packs = [];
    } finally {
        loading = false;
    }
}
