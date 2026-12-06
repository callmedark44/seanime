import { Anime_Episode } from "@/api/generated/types"

export type EpisodeDisplayMode = "normal" | "unwatched-first" | "unwatched-only"

export const EPISODE_DISPLAY_MODE_OPTIONS = [
    { value: "normal", label: "Normal" },
    { value: "unwatched-first", label: "Unwatched first" },
    { value: "unwatched-only", label: "Unwatched only" },
]

export function sortEpisodesForDisplay<T extends Pick<Anime_Episode, "progressNumber">>(
    episodes: T[],
    watchedProgress: number,
    mode: EpisodeDisplayMode,
): T[] {
    if (mode === "normal") return episodes

    const unwatched = episodes.filter(ep => ep.progressNumber > watchedProgress)
    const watched = episodes.filter(ep => ep.progressNumber <= watchedProgress)

    return mode === "unwatched-only" ? unwatched : [...unwatched, ...watched]
}
