import type { Anime_Entry } from "@/api/generated/types"

type AutomaticEntryViewServerStatus = {
    debridSettings?: { enabled?: boolean }
    torrentstreamSettings?: { enabled?: boolean }
    settings?: { library?: { enableOnlinestream?: boolean } }
}

export function getAutomaticAnimeEntryView(entry: Anime_Entry | undefined, serverStatus: AutomaticEntryViewServerStatus) {
    // If the next episode is not downloaded, fall back to a streaming source instead of an empty library play action.
    if (entry?.libraryData && (!entry.nextEpisode || entry.nextEpisode.isDownloaded)) return "library"
    if (serverStatus?.debridSettings?.enabled) return "debridstream"
    if (serverStatus?.torrentstreamSettings?.enabled) return "torrentstream"
    if (serverStatus?.settings?.library?.enableOnlinestream) return "onlinestream"
    return "library"
}
