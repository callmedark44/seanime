import { describe, expect, it } from "vitest"
import { getAdvancedSearchSort } from "./advanced-search-sort"

describe("getAdvancedSearchSort", () => {
    it("keeps the selected sort without a title query", () => {
        expect(getAdvancedSearchSort(null, ["START_DATE_DESC"])).toEqual(["START_DATE_DESC"])
    })

    it("falls back to score when no sort is selected", () => {
        expect(getAdvancedSearchSort(null, null)).toEqual(["SCORE_DESC"])
    })

    it("keeps the selected sort active while searching", () => {
        expect(getAdvancedSearchSort("frieren", ["START_DATE_DESC"])).toEqual(["START_DATE_DESC", "SEARCH_MATCH"])
    })

    it("does not duplicate SEARCH_MATCH", () => {
        expect(getAdvancedSearchSort("frieren", ["SEARCH_MATCH"])).toEqual(["SEARCH_MATCH"])
    })
})
