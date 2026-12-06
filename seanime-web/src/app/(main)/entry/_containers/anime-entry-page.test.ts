import { describe, expect, it } from "vitest"
import type { Anime_Entry } from "@/api/generated/types"
import { getAutomaticAnimeEntryView } from "../_lib/automatic-entry-view"

function entry(overrides: Partial<Anime_Entry> = {}): Anime_Entry {
    return {
        mediaId: 1,
        anidbId: 1,
        currentEpisodeCount: 12,
        _isNakamaEntry: false,
        ...overrides,
    } as Anime_Entry
}

function server(overrides: Record<string, unknown> = {}) {
    return {
        settings: { library: { enableOnlinestream: false } },
        torrentstreamSettings: { enabled: false },
        debridSettings: { enabled: false },
        ...overrides,
    } as any
}

describe("getAutomaticAnimeEntryView", () => {
    it("keeps library view when there is no next episode", () => {
        expect(getAutomaticAnimeEntryView(entry({ libraryData: {} as any }), server())).toBe("library")
    })

    it("keeps library view when the next episode is downloaded", () => {
        const e = entry({
            libraryData: {} as any,
            nextEpisode: { isDownloaded: true } as any,
        })
        expect(getAutomaticAnimeEntryView(e, server())).toBe("library")
    })

    it("falls back to torrent streaming when the next episode is not downloaded", () => {
        const e = entry({
            libraryData: {} as any,
            nextEpisode: { isDownloaded: false } as any,
        })
        expect(getAutomaticAnimeEntryView(e, server({
            torrentstreamSettings: { enabled: true },
        }))).toBe("torrentstream")
    })

    it("falls back to debrid streaming before torrent streaming", () => {
        const e = entry({
            libraryData: {} as any,
            nextEpisode: { isDownloaded: false } as any,
        })
        expect(getAutomaticAnimeEntryView(e, server({
            torrentstreamSettings: { enabled: true },
            debridSettings: { enabled: true },
        }))).toBe("debridstream")
    })

    it("falls back to online streaming when no torrent source is enabled", () => {
        const e = entry({
            libraryData: {} as any,
            nextEpisode: { isDownloaded: false } as any,
        })
        expect(getAutomaticAnimeEntryView(e, server({
            settings: { library: { enableOnlinestream: true } },
        }))).toBe("onlinestream")
    })
})
