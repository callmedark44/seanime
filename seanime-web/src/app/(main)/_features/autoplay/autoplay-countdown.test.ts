import { describe, expect, it } from "vitest"
import { AUTOPLAY_COUNTDOWN_SECONDS, getAutoplayCountdownSeconds } from "./autoplay-countdown"

describe("getAutoplayCountdownSeconds", () => {
    it("keeps the default countdown", () => {
        expect(getAutoplayCountdownSeconds(false)).toBe(AUTOPLAY_COUNTDOWN_SECONDS)
        expect(getAutoplayCountdownSeconds(undefined)).toBe(AUTOPLAY_COUNTDOWN_SECONDS)
    })

    it("skips the countdown when requested", () => {
        expect(getAutoplayCountdownSeconds(true)).toBe(0)
    })
})
