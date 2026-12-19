import { AL_BaseAnime, Anime_EntryDownloadInfo } from "@/api/generated/types"
import { EpisodeGridItem } from "@/app/(main)/_features/anime/_components/episode-grid-item"
import { PluginEpisodeGridItemMenuItems } from "@/app/(main)/_features/plugin/actions/plugin-actions"
import { useHasTorrentProvider } from "@/app/(main)/_hooks/use-server-status"
import { Button } from "@/components/ui/button"
import { libraryExplorer_drawerOpenAtom, libraryExplorer_isSelectingPathsAtom, libraryExplorer_matchTargetAtom } from "@/app/(main)/_features/library-explorer/library-explorer.atoms"
import { EpisodeListGrid } from "@/app/(main)/entry/_components/episode-list-grid"
import {
    __torrentSearch_selectionAtom,
    __torrentSearch_selectionEpisodeAtom,
} from "@/app/(main)/entry/_containers/torrent-search/torrent-search-drawer"
import { useAtomValue, useSetAtom } from "jotai"
import React, { startTransition } from "react"
import { BiCalendarAlt, BiDownload } from "react-icons/bi"
import { LuFolderSync } from "react-icons/lu"
import { EpisodeItemInfoModalButton } from "./episode-item"

export function UndownloadedEpisodeList({ downloadInfo, media, watchedProgress, maxCol }: {
    downloadInfo: Anime_EntryDownloadInfo | undefined,
    media: AL_BaseAnime
    watchedProgress?: number
    maxCol?: number
}) {

    const episodes = downloadInfo?.episodesToDownload

    const setTorrentSearchIsOpen = useSetAtom(__torrentSearch_selectionAtom)
    const setTorrentSearchEpisode = useSetAtom(__torrentSearch_selectionEpisodeAtom)
    const setMatchTarget = useSetAtom(libraryExplorer_matchTargetAtom)
    const setExplorerSelecting = useSetAtom(libraryExplorer_isSelectingPathsAtom)
    const setExplorerOpen = useSetAtom(libraryExplorer_drawerOpenAtom)

    const { hasTorrentProvider } = useHasTorrentProvider()

    const text = hasTorrentProvider ? (downloadInfo?.rewatch
            ? "You have not downloaded the following:"
            : "You have not watched nor downloaded the following:") :
        "The following episodes are not in your library:"

    if (!episodes?.length) return null

    return (
        <div className="space-y-4" data-undownloaded-episode-list>
            <p className={""}>
                {text}
            </p>
            <div className="flex flex-wrap items-center gap-2">
                <p className="text-sm text-[--muted]">Already downloaded this?</p>
                <Button intent="primary-subtle" size="sm" leftIcon={<LuFolderSync />} onClick={() => {
                    setMatchTarget({ mediaId: media.id, title: media.title?.userPreferred || media.title?.english || media.title?.romaji || "anime" })
                    setExplorerSelecting(true)
                    setExplorerOpen(true)
                }}>
                    Match your file
                </Button>
            </div>
            <EpisodeListGrid maxCol={maxCol}>
                {episodes?.sort((a, b) => a.episodeNumber - b.episodeNumber).slice(0, 28).map((ep, idx) => {
                    if (!ep.episode) return null
                    const episode = ep.episode
                    return (
                        <EpisodeGridItem
                            key={ep.episode.localFile?.path || idx}
                            media={media}
                            image={episode.episodeMetadata?.image}
                            isInvalid={episode.isInvalid}
                            title={episode.displayTitle}
                            episodeTitle={episode.episodeTitle}
                            episodeNumber={episode.episodeNumber}
                            watchedProgress={watchedProgress}
                            progressNumber={episode.progressNumber}
                            description={episode.episodeMetadata?.summary || episode.episodeMetadata?.overview}
                            action={<>
                                {hasTorrentProvider && <div
                                    data-undownloaded-episode-list-action-download-button
                                    onClick={() => {
                                        setTorrentSearchEpisode(episode.episodeNumber)
                                        startTransition(() => {
                                            setTorrentSearchIsOpen("download")
                                        })
                                    }}
                                    className="inline-block text-orange-200 text-2xl animate-pulse cursor-pointer py-2"
                                >
                                    <BiDownload />
                                </div>}

                                <EpisodeItemInfoModalButton episode={episode} />

                                <PluginEpisodeGridItemMenuItems isDropdownMenu={true} type="undownloaded" episode={episode} />
                            </>}
                        >
                            <div data-undownloaded-episode-list-episode-metadata-container className="mt-1 transition-opacity lg:opacity-0 lg:group-hover/episode-list-item:opacity-100">
                                <p data-undownloaded-episode-list-episode-metadata-text className="flex gap-1 items-center text-sm text-[--muted]">
                                    <BiCalendarAlt /> {episode.episodeMetadata?.airDate
                                    ? `Aired on ${new Date(episode.episodeMetadata?.airDate).toLocaleDateString()}`
                                    : "Aired"}
                                </p>
                            </div>
                        </EpisodeGridItem>
                    )
                })}
            </EpisodeListGrid>
            {episodes.length > 28 && <h3>And more...</h3>}
        </div>
    )

}
