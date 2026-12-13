import { API_ENDPOINTS } from "@/api/generated/endpoints"
import { useWebsocketMessageListener } from "@/app/(main)/_hooks/handle-websockets"
import { __manga_chapterDownloadProgressAtom } from "@/app/(main)/manga/_lib/handle-manga-downloads"
import { WSEvents } from "@/lib/server/ws-events"
import { useQueryClient } from "@tanstack/react-query"
import { useSetAtom } from "jotai/react"

/**
 * @description
 * - Listens to DOWNLOADED_CHAPTER events and re-fetches queries associated with media ID
 */
export function useMangaListener() {

    const qc = useQueryClient()
    const setDownloadProgress = useSetAtom(__manga_chapterDownloadProgressAtom)

    useWebsocketMessageListener<{ chapterId: string, downloaded: number, total: number }>({
        type: WSEvents.CHAPTER_DOWNLOAD_PROGRESS,
        onMessage: data => {
            if (!data?.chapterId || !data.total) return
            setDownloadProgress(prev => {
                const current = prev[data.chapterId]
                // Events can arrive out of order; keep the highest count.
                if (current && current.downloaded >= data.downloaded && current.total === data.total) return prev
                return { ...prev, [data.chapterId]: { downloaded: data.downloaded, total: data.total } }
            })
        },
    })

    useWebsocketMessageListener<number>({
        type: WSEvents.REFRESHED_MANGA_DOWNLOAD_DATA,
        onMessage: mediaId => {
            (async () => {
                // The server only emits this event when the download map actually
                // changed, so refetching here cannot loop.
                await qc.invalidateQueries({ queryKey: [API_ENDPOINTS.MANGA_DOWNLOAD.GetMangaDownloadData.key] })
                await qc.invalidateQueries({ queryKey: [API_ENDPOINTS.MANGA_DOWNLOAD.GetMangaDownloadsList.key] })
            })()
        },
    })

    useWebsocketMessageListener({
        type: WSEvents.CHAPTER_DOWNLOAD_QUEUE_UPDATED,
        onMessage: data => {
            (async () => {
                await qc.invalidateQueries({ queryKey: [API_ENDPOINTS.MANGA_DOWNLOAD.GetMangaDownloadData.key] })
                await qc.invalidateQueries({ queryKey: [API_ENDPOINTS.MANGA_DOWNLOAD.GetMangaDownloadQueue.key] })
                await qc.invalidateQueries({ queryKey: [API_ENDPOINTS.MANGA_DOWNLOAD.GetMangaDownloadsList.key] })
            })()
        },
    })

}
