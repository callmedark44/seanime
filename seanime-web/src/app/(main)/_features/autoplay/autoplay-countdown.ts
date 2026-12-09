export const AUTOPLAY_COUNTDOWN_SECONDS = 5

export function getAutoplayCountdownSeconds(skipCountdown: boolean | undefined): number {
    return skipCountdown ? 0 : AUTOPLAY_COUNTDOWN_SECONDS
}
