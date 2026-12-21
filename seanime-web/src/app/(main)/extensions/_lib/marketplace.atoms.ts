import { atomWithStorage } from "jotai/utils"

// Default marketplace URL
export const DEFAULT_MARKETPLACE_URL = ""

// Atom to store the marketplace URL in localStorage
// Kept as the plugin-facing "primary" store URL (read/set by plugin events);
// marketplaceUrlsAtom holds the full list of user-added stores.
export const marketplaceUrlAtom = atomWithStorage<string>(
    "marketplace-url",
    DEFAULT_MARKETPLACE_URL,
    undefined,
    { getOnInit: true },
)

// Atom to store the list of custom marketplace (store) URLs in localStorage.
// The default marketplace (DEFAULT_MARKETPLACE_URL) is always queried in addition.
export const marketplaceUrlsAtom = atomWithStorage<string[]>(
    "marketplace-urls",
    [],
    undefined,
    { getOnInit: true },
)
