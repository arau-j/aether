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

/** A pack slot waiting to be filled from a wallpaper browser. */
export type SlotTarget = {pack: string; scene: string; output: string};

// The inverse flow of pendingImage: the Packs tab picks the destination first,
// then sends the user to a browser to choose the image. While this is set, a
// wallpaper card's primary action fills this slot instead of opening the dialog.
let pendingSlot = $state<SlotTarget | null>(null);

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

export const getPendingSlot = (): SlotTarget | null => pendingSlot;

/** Start "fill this slot from a browser" mode. */
export function setPendingSlot(target: SlotTarget): void {
    pendingSlot = target;
}

export function clearPendingSlot(): void {
    pendingSlot = null;
}

/**
 * Fills the slot being targeted with an already-downloaded local image, then
 * leaves targeting mode. Returns the slot it filled so callers can report it.
 */
export async function fillPendingSlot(
    imagePath: string
): Promise<SlotTarget | null> {
    const target = pendingSlot;
    if (!target) return null;

    const {AssignPackImage} = await import('../../../wailsjs/go/main/App');
    await AssignPackImage(target.pack, target.scene, target.output, imagePath);
    pendingSlot = null;
    await refreshPacks();
    return target;
}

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
