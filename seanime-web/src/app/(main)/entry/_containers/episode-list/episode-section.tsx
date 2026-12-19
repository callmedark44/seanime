import { AL_AnimeDetailsById_Media, Anime_Entry, Anime_Episode } from "@/api/generated/types"
import { getEpisodeMinutesRemaining, getEpisodePercentageComplete, useGetContinuityWatchHistory } from "@/api/hooks/continuity.hooks"
import { EpisodeCard } from "@/app/(main)/_features/anime/_components/episode-card"

import { useSeaCommandInject } from "@/app/(main)/_features/sea-command/use-inject"
import { useServerStatus } from "@/app/(main)/_hooks/use-server-status"
import { EpisodeListGrid, EpisodeListPaginatedGrid } from "@/app/(main)/entry/_components/episode-list-grid"
import { useAnimeEntryPageView } from "@/app/(main)/entry/_containers/anime-entry-page"
import { EpisodeItem } from "@/app/(main)/entry/_containers/episode-list/episode-item"
import { UndownloadedEpisodeList } from "@/app/(main)/entry/_containers/episode-list/undownloaded-episode-list"
import { EpisodeDisplayMode, EPISODE_DISPLAY_MODE_OPTIONS, sortEpisodesForDisplay } from "@/app/(main)/entry/_lib/episode-display-mode"
import { useHandleEpisodeSection } from "@/app/(main)/entry/_lib/handle-episode-section"
import { useForcePlaybackMethod, useHandlePlayMedia } from "@/app/(main)/entry/_lib/handle-play-media"
import { customOrderDisplayAtom, customOrderEnabledIdsAtom, isCustomOrderEnabled, watchOrderEpisodeToEpisode } from "@/app/(main)/entry/_lib/watch-order"
import { episodeCardCarouselItemClass } from "@/components/shared/classnames"
import { Alert } from "@/components/ui/alert"
import { AppLayoutStack } from "@/components/ui/app-layout"
import { Carousel, CarouselContent, CarouselDotButtons, CarouselItem } from "@/components/ui/carousel"
import { ContextMenuItem } from "@/components/ui/context-menu"
import { Select } from "@/components/ui/select"
import { Button } from "@/components/ui/button"
import { useThemeSettings } from "@/lib/theme/theme-hooks"
import { useAtom, useAtomValue } from "jotai/react"
import React from "react"
import { IoLibrarySharp } from "react-icons/io5"
import { LuTvMinimalPlay } from "react-icons/lu"

type EpisodeSectionProps = {
    entry: Anime_Entry
    details: AL_AnimeDetailsById_Media | undefined
    bottomSection: React.ReactNode
    hideCarousel?: boolean
    maxCol?: number
}

const EPISODE_DISPLAY_MODE_KEY = "seanime-episode-display-mode"

function getStoredEpisodeDisplayMode(): EpisodeDisplayMode {
    if (typeof window === "undefined") return "normal"
    try {
        const value = window.localStorage.getItem(EPISODE_DISPLAY_MODE_KEY)
        if (value === "unwatched-first" || value === "unwatched-only") return value
    } catch {
    }
    return "normal"
}

export function EpisodeSection({ entry, details, bottomSection, hideCarousel, maxCol = 4 }: EpisodeSectionProps) {
    const ts = useThemeSettings()
    const serverStatus = useServerStatus()
    const { currentView } = useAnimeEntryPageView()

    const {
        media,
        hasInvalidEpisodes,
        episodesToWatch,
        mainEpisodes,
        specialEpisodes,
        ncEpisodes,
    } = useHandleEpisodeSection({ entry })

    const { playMediaFile, isUsingNativePlayer } = useHandlePlayMedia()

    const { forcePlaybackMethodFn } = useForcePlaybackMethod()

    const { data: watchHistory } = useGetContinuityWatchHistory()

    const [episodeDisplayMode, setEpisodeDisplayMode] = React.useState<EpisodeDisplayMode>(getStoredEpisodeDisplayMode)

    const watchOrder = entry.watchOrder
    const [customOrderEnabledIds, setCustomOrderEnabledIds] = useAtom(customOrderEnabledIdsAtom)
    const setCustomOrderDisplay = useAtom(customOrderDisplayAtom)[1]
    const customOrderEnabled = isCustomOrderEnabled(customOrderEnabledIds, watchOrder?.id)

    const setCustomOrderEnabled = (enabled: boolean) => {
        if (!watchOrder) return
        setCustomOrderEnabledIds(prev => enabled
            ? (prev.includes(watchOrder.id) ? prev : [...prev, watchOrder.id])
            : prev.filter(id => id !== watchOrder.id))
        setCustomOrderDisplay(enabled ? {
            mediaId: entry.mediaId,
            coverImage: entry.media?.coverImage?.extraLarge ?? "",
            bannerImage: entry.media?.bannerImage ?? "",
        } : null)
    }
    const watchedProgress = entry.listData?.progress ?? 0
    const mainEpisodesToDisplay = React.useMemo(
        () => sortEpisodesForDisplay(mainEpisodes, watchedProgress, episodeDisplayMode),
        [mainEpisodes, watchedProgress, episodeDisplayMode],
    )

    React.useEffect(() => {
        try {
            window.localStorage.setItem(EPISODE_DISPLAY_MODE_KEY, episodeDisplayMode)
        } catch {
        }
    }, [episodeDisplayMode])

    const { inject, remove } = useSeaCommandInject()

    React.useEffect(() => {
        if (!media) return

        // Combine all episode types
        const allEpisodes = [
            { ...episodesToWatch?.[0], type: "next" as const },
            ...mainEpisodes.map(ep => ({ ...ep, type: "main" as const })),
            ...specialEpisodes.map(ep => ({ ...ep, type: "special" as const })),
            ...ncEpisodes.map(ep => ({ ...ep, type: "other" as const })),
        ]

        inject("library-episodes", {
            items: allEpisodes.filter(n => !!n.episodeTitle).map(episode => ({
                data: episode,
                id: `${episode.type}-${episode.localFile?.path || ""}-${episode.episodeNumber}`,
                value: `${episode.episodeNumber}`,
                heading: episode.type === "next" ? "Next Episode" :
                    episode.type === "special" ? "Specials" :
                        episode.type === "other" ? "Others" : "Episodes",
                priority: episode.type === "next" ? 2 :
                    episode.type === "main" ? 1 : 0,
                render: () => (
                    <div className="flex gap-1 items-center w-full">
                        <p className="max-w-[70%] truncate">{episode.displayTitle}</p>
                        {!!episode.episodeTitle && (
                            <p className="text-[--muted] flex-1 truncate">- {episode.episodeTitle}</p>
                        )}
                    </div>
                ),
                onSelect: () => playMediaFile({
                    path: episode.localFile?.path ?? "",
                    mediaId: entry.mediaId,
                    episode: episode as Anime_Episode,
                }),
            })),
            filter: ({ item, input }) => {
                if (!input) return true
                return item.value.toLowerCase().includes(input.toLowerCase())
            },
            shouldShow: () => currentView === "library",
            priority: 1,
        })

        return () => remove("library-episodes")
    }, [media, episodesToWatch, mainEpisodes, specialEpisodes, ncEpisodes, currentView])

    if (!media) return null

    // if (!!media && entry._isNakamaEntry && !entry.listData && !!entry.libraryData) {
    //     return <div className="space-y-10">
    //         <h4 className="text-yellow-50 flex items-center gap-2"><IoLibrarySharp /> Add this anime to your library to see its episodes</h4>
    //     </div>
    // }

    if (!!media && ((!entry.listData && !entry._isNakamaEntry) || !entry.libraryData) && !serverStatus?.isOffline) {
        return <div className="space-y-10">
            {media?.status !== "NOT_YET_RELEASED"
                ? <h4 className="text-yellow-50 flex items-center gap-2"><IoLibrarySharp /> Not in {entry._isNakamaEntry
                    ? "the Nakama's"
                    : "your"} library</h4>
                : <h5 className="text-yellow-50">Not yet released</h5>}
            <div className="overflow-y-auto pt-4 lg:pt-0 space-y-10 overflow-x-hidden">
                {!entry._isNakamaEntry && <UndownloadedEpisodeList
                    downloadInfo={entry.downloadInfo}
                    media={media}
                    watchedProgress={entry.listData?.progress}
                    maxCol={maxCol}
                />}
                {bottomSection}
            </div>
        </div>
    }

    return (
        <>
            <AppLayoutStack spacing="lg" data-episode-section-stack>

                {hasInvalidEpisodes && <Alert
                    intent="alert"
                    description="Some episodes are invalid. Update the metadata to fix this."
                />}


                {(episodesToWatch.length > 0 && !hideCarousel && !customOrderEnabled) && (
                    <>
                        <Carousel
                            className="w-full max-w-full"
                            gap="md"
                            opts={{
                                align: "start",
                            }}
                            data-episode-carousel
                        >
                            <CarouselDotButtons />
                            <CarouselContent>
                                {episodesToWatch.map((episode, idx) => (
                                    <CarouselItem
                                        key={episode?.localFile?.path || idx}
                                        className={episodeCardCarouselItemClass(ts.smallerEpisodeCarouselSize)}
                                    >
                                        <EpisodeCard
                                            key={episode.localFile?.path || ""}
                                            contextType="library"
                                            episode={episode}
                                            image={episode.episodeMetadata?.image || episode.baseAnime?.bannerImage || episode.baseAnime?.coverImage?.extraLarge}
                                            topTitle={episode.episodeTitle || episode?.baseAnime?.title?.userPreferred}
                                            title={episode.displayTitle}
                                            isInvalid={episode.isInvalid}
                                            progressTotal={episode.baseAnime?.episodes}
                                            watchedProgress={entry.listData?.progress}
                                            progressNumber={episode.progressNumber}
                                            episodeNumber={episode.episodeNumber}
                                            length={episode.episodeMetadata?.length}
                                            percentageComplete={getEpisodePercentageComplete(watchHistory, entry.mediaId, episode.episodeNumber)}
                                            minutesRemaining={getEpisodeMinutesRemaining(watchHistory, entry.mediaId, episode.episodeNumber)}
                                            fallbackImage={[episode.baseAnime?.bannerImage, episode.baseAnime?.coverImage?.large,
                                                episode.baseAnime?.coverImage?.extraLarge]}
                                            onClick={() => playMediaFile({
                                                path: episode.localFile?.path ?? "",
                                                mediaId: entry.mediaId,
                                                episode: episode,
                                            })}
                                            anime={{
                                                id: entry.mediaId,
                                                image: episode.baseAnime?.coverImage?.medium,
                                                title: episode?.baseAnime?.title?.userPreferred,
                                            }}
                                            additionalContextMenuItems={<>
                                                {isUsingNativePlayer && <ContextMenuItem
                                                    onClick={() => {
                                                        forcePlaybackMethodFn("playbackmanager", () => {
                                                            playMediaFile({
                                                                path: episode.localFile?.path ?? "",
                                                                mediaId: entry.mediaId,
                                                                episode: episode,
                                                            })
                                                        })
                                                    }}
                                                >
                                                    <LuTvMinimalPlay /> Play externally
                                                </ContextMenuItem>}
                                            </>}
                                        />
                                    </CarouselItem>
                                ))}
                            </CarouselContent>
                        </Carousel>
                    </>
                )}


                <div className="space-y-10" data-episode-list-stack>
                    <div className="flex items-center justify-between gap-3" data-episode-display-mode>
                        <div className="flex items-center gap-4">
                            <p className="text-sm text-[--muted]">Episode display</p>
                            {!!watchOrder?.episodes?.length && (
                                <div className="flex rounded-lg border p-0.5" data-watch-order-toggle>
                                    <Button
                                        size="xs"
                                        intent={!customOrderEnabled ? "primary-subtle" : "gray-basic"}
                                        onClick={() => setCustomOrderEnabled(false)}
                                        data-watch-order-toggle-normal
                                    >Normal order</Button>
                                    <Button
                                        size="xs"
                                        intent={customOrderEnabled ? "primary-subtle" : "gray-basic"}
                                        onClick={() => setCustomOrderEnabled(true)}
                                        data-watch-order-toggle-custom
                                    >Custom order</Button>
                                </div>
                            )}
                        </div>
                        <Select
                            name="episodeDisplayMode"
                            value={episodeDisplayMode}
                            onValueChange={value => setEpisodeDisplayMode(value as EpisodeDisplayMode)}
                            options={EPISODE_DISPLAY_MODE_OPTIONS}
                            className="w-[180px]"
                        />
                    </div>

                    {customOrderEnabled && !!watchOrder?.episodes && (
                        <CustomOrderList
                            episodes={watchOrder.episodes}
                            entry={entry}
                            media={media}
                            maxCol={maxCol}
                            watchHistory={watchHistory}
                            onPlay={(ep) => {
                                setCustomOrderDisplay({ mediaId: ep.mediaId, coverImage: ep.coverImage, bannerImage: ep.bannerImage })
                                playMediaFile({ path: ep.path, mediaId: ep.mediaId, episode: watchOrderEpisodeToEpisode(ep, entry) })
                            }}
                            onPlayExternally={!isUsingNativePlayer ? undefined : (ep) => forcePlaybackMethodFn("playbackmanager", () => {
                                setCustomOrderDisplay({ mediaId: ep.mediaId, coverImage: ep.coverImage, bannerImage: ep.bannerImage })
                                playMediaFile({ path: ep.path, mediaId: ep.mediaId, episode: watchOrderEpisodeToEpisode(ep, entry) })
                            })}
                        />
                    )}

                    {!customOrderEnabled && <EpisodeListPaginatedGrid
                        maxCol={maxCol}
                        length={mainEpisodesToDisplay.length}
                        renderItem={(index) => (
                            <EpisodeItem
                                key={mainEpisodesToDisplay[index].localFile?.path || ""}
                                episode={mainEpisodesToDisplay[index]}
                                media={media}
                                isWatched={!!watchedProgress && watchedProgress >= mainEpisodesToDisplay[index].progressNumber}
                                watchedProgress={watchedProgress}
                                onPlay={({ path, mediaId }) => playMediaFile({ path, mediaId, episode: mainEpisodesToDisplay[index] })}
                                onPlayExternally={!isUsingNativePlayer ? undefined : ({ path, mediaId }) => forcePlaybackMethodFn("playbackmanager",
                                    () => playMediaFile({
                                        path,
                                        mediaId,
                                        episode: mainEpisodesToDisplay[index],
                                    }))}
                                percentageComplete={getEpisodePercentageComplete(watchHistory, entry.mediaId, mainEpisodesToDisplay[index].episodeNumber)}
                                minutesRemaining={getEpisodeMinutesRemaining(watchHistory, entry.mediaId, mainEpisodesToDisplay[index].episodeNumber)}
                            />
                        )}
                    />}

                    {!serverStatus?.isOffline && !entry._isNakamaEntry && !customOrderEnabled && <UndownloadedEpisodeList
                        downloadInfo={entry.downloadInfo}
                        media={media}
                        watchedProgress={entry.listData?.progress}
                        maxCol={maxCol}
                    />}

                    {specialEpisodes.length > 0 && <>
                        <h2>Specials</h2>
                        <EpisodeListGrid data-episode-list-specials maxCol={maxCol}>
                            {specialEpisodes.map(episode => (
                                <EpisodeItem
                                    key={episode.localFile?.path || ""}
                                    episode={episode}
                                    media={media}
                                    watchedProgress={entry.listData?.progress}
                                    onPlay={({ path, mediaId }) => playMediaFile({ path, mediaId, episode: episode })}
                                    onPlayExternally={!isUsingNativePlayer ? undefined : ({ path, mediaId }) => forcePlaybackMethodFn(
                                        "playbackmanager",
                                        () => playMediaFile({
                                            path,
                                            mediaId,
                                            episode: episode,
                                        }))}
                                />
                            ))}
                        </EpisodeListGrid>
                    </>}

                    {ncEpisodes.length > 0 && <>
                        <h2>Others</h2>
                        <EpisodeListGrid data-episode-list-others maxCol={maxCol}>
                            {ncEpisodes.map(episode => (
                                <EpisodeItem
                                    key={episode.localFile?.path || ""}
                                    episode={episode}
                                    media={media}
                                    watchedProgress={entry.listData?.progress}
                                    onPlay={({ path, mediaId }) => playMediaFile({ path, mediaId, episode: episode })}
                                    onPlayExternally={!isUsingNativePlayer ? undefined : ({ path, mediaId }) => forcePlaybackMethodFn(
                                        "playbackmanager",
                                        () => playMediaFile({
                                            path,
                                            mediaId,
                                            episode: episode,
                                        }))}
                                />
                            ))}
                        </EpisodeListGrid>
                    </>}

                    {bottomSection}

                </div>
            </AppLayoutStack>
        </>
    )

}

type WatchOrderEpisode = NonNullable<NonNullable<Anime_Entry["watchOrder"]>["episodes"]>[number]

function CustomOrderList({ episodes, entry, media, maxCol, watchHistory, onPlay, onPlayExternally }: {
    episodes: NonNullable<Anime_Entry["watchOrder"]>["episodes"]
    entry: Anime_Entry
    media: NonNullable<Anime_Entry["media"]>
    maxCol?: number
    watchHistory: ReturnType<typeof useGetContinuityWatchHistory>["data"]
    onPlay: (ep: WatchOrderEpisode) => void
    onPlayExternally?: (ep: WatchOrderEpisode) => void
}) {
    if (!episodes?.length) return null

    // Split into consecutive runs per media so each run keeps a normal
    // episode grid, with a header where the series/season changes.
    const runs: WatchOrderEpisode[][] = []
    for (const ep of episodes) {
        const last = runs[runs.length - 1]
        if (last?.[0]?.mediaId === ep.mediaId) {
            last.push(ep)
        } else {
            runs.push([ep])
        }
    }

    const watchedProgress = entry.listData?.progress ?? 0

    return (
        <div className="space-y-6" data-watch-order-list>
            {runs.map((run, runIdx) => {
                const first = run[0]
                const isCurrentMedia = first.mediaId === entry.mediaId
                return (
                    <div key={first.path} data-watch-order-group>
                        <h3 className="mb-3 text-sm font-semibold text-[--muted]">
                            {first.mediaTitle}{first.mediaYear ? ` (${first.mediaYear})` : ""}
                        </h3>
                        <EpisodeListGrid maxCol={maxCol} data-watch-order-grid={runIdx}>
                            {run.map(ep => (
                                <EpisodeItem
                                    key={ep.path}
                                    episode={watchOrderEpisodeToEpisode(ep, entry)}
                                    media={media}
                                    isWatched={isCurrentMedia && !!watchedProgress && watchedProgress >= ep.progressNumber}
                                    watchedProgress={isCurrentMedia ? watchedProgress : undefined}
                                    onPlay={() => onPlay(ep)}
                                    onPlayExternally={onPlayExternally ? () => onPlayExternally(ep) : undefined}
                                    percentageComplete={isCurrentMedia ? getEpisodePercentageComplete(watchHistory, entry.mediaId, ep.episodeNumber) : undefined}
                                    minutesRemaining={isCurrentMedia ? getEpisodeMinutesRemaining(watchHistory, entry.mediaId, ep.episodeNumber) : undefined}
                                />
                            ))}
                        </EpisodeListGrid>
                    </div>
                )
            })}
        </div>
    )
}
