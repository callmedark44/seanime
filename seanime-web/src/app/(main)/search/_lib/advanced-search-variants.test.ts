import { describe, expect, it } from "vitest"
import { getTitleSearchVariants } from "./advanced-search-variants"

describe("getTitleSearchVariants", () => {
    it("tries the full title, the part before a comma, and the first three words", () => {
        expect(getTitleSearchVariants("Multiverse no Watashi, Koishite Ii desu ka?")).toEqual([
            "Multiverse no Watashi, Koishite Ii desu ka?",
            "Multiverse no Watashi",
        ])
    })

    it("does not duplicate the full title when it is already three words or fewer", () => {
        expect(getTitleSearchVariants("One Piece")).toEqual(["One Piece"])
    })

    it("returns an undefined search for an empty title", () => {
        expect(getTitleSearchVariants(null)).toEqual([undefined])
        expect(getTitleSearchVariants("")).toEqual([undefined])
    })
})
