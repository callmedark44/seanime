import { describe, expect, it } from "vitest"
import { sortEpisodesForDisplay } from "./episode-display-mode"

const episodes = [1, 2, 3, 4, 5].map(progressNumber => ({ progressNumber }))

describe("sortEpisodesForDisplay", () => {
    it("keeps the original order in normal mode", () => {
        expect(sortEpisodesForDisplay(episodes, 3, "normal").map(ep => ep.progressNumber)).toEqual([1, 2, 3, 4, 5])
    })

    it("moves unwatched episodes before watched ones", () => {
        expect(sortEpisodesForDisplay(episodes, 3, "unwatched-first").map(ep => ep.progressNumber)).toEqual([4, 5, 1, 2, 3])
    })

    it("removes watched episodes", () => {
        expect(sortEpisodesForDisplay(episodes, 3, "unwatched-only").map(ep => ep.progressNumber)).toEqual([4, 5])
    })
})
