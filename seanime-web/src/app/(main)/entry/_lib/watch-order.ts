import { Anime_Entry, Anime_Episode, Anime_WatchOrderEpisode } from "@/api/generated/types"
import { atom } from "jotai"
import { atomWithStorage } from "jotai/utils"

// Ids (watch order directories) with custom order mode enabled.
export const customOrderEnabledIdsAtom = atomWithStorage<string[]>("sea-watch-order-enabled", [])

// Media currently shown in the entry header while custom order mode is on.
export const customOrderDisplayAtom = atom<{ mediaId: number, coverImage: string, bannerImage: string } | null>(null)

export function isCustomOrderEnabled(enabledIds: string[], watchOrderId: string | undefined): boolean {
    return !!watchOrderId && enabledIds.includes(watchOrderId)
}

// Convert a watch order episode to an Anime_Episode for playback.
// Uses the real episode object when it belongs to the given entry.
export function watchOrderEpisodeToEpisode(ep: Anime_WatchOrderEpisode, entry?: Anime_Entry | null): Anime_Episode {
    const real = entry?.episodes?.find(e => e.localFile?.path === ep.path)
    if (real) return real

    return {
        type: "main",
        displayTitle: ep.title,
        episodeTitle: ep.title,
        episodeNumber: ep.episodeNumber,
        progressNumber: ep.progressNumber,
        localFile: {
            path: ep.path,
            mediaId: ep.mediaId,
            metadata: {
                episode: ep.episodeNumber,
                type: "main",
                aniDBEpisode: "",
            },
        },
        episodeMetadata: {
            image: ep.episodeImage,
            summary: ep.episodeSummary,
        },
        baseAnime: {
            id: ep.mediaId,
            title: { userPreferred: ep.mediaTitle },
            coverImage: { extraLarge: ep.coverImage, large: ep.coverImage },
            bannerImage: ep.bannerImage,
            startDate: ep.mediaYear ? { year: ep.mediaYear } : undefined,
        },
    } as unknown as Anime_Episode
}
