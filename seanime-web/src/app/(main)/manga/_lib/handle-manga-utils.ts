import { getServerBaseUrl } from "@/api/client/server-url"
import { HibikeManga_ChapterDetails, Manga_MediaDownloadData } from "@/api/generated/types"
import { useServerHMACAuth, useServerStatus } from "@/app/(main)/_hooks/use-server-status"
import { createServerPasswordHMACAuth } from "@/lib/server/hmac-auth"
import { DataGridRowSelectedEvent } from "@/components/ui/datagrid/use-datagrid-row-selection"
import { RowSelectionState } from "@tanstack/react-table"
import React from "react"

export function getChapterNumberFromChapter(chapter: string): number {
    const chapterNumber = chapter.match(/(\d+(\.\d+)?)/)?.[0]
    return chapterNumber ? parseFloat(chapterNumber) : 0
}

export function getDecimalFromChapter(chapter: string): number {
    const chapterNumber = chapter.match(/(\d+(\.\d+)?)/)?.[0]
    return chapterNumber ? parseFloat(chapterNumber) : 0
}

export function isChapterBefore(a: string, b: string): boolean {
    // compare the decimal part of the chapter number
    return getDecimalFromChapter(a) < getDecimalFromChapter(b)
}

export function isChapterAfter(a: string, b: string): boolean {
    // compare the decimal part of the chapter number
    return getDecimalFromChapter(a) > getDecimalFromChapter(b)
}

export function useMangaReaderUtils() {
    const serverStatus = useServerStatus()
    const { getHMACTokenQueryParam, password } = useServerHMACAuth()
    const [tokenQueryParam, setTokenQueryParam] = React.useState<string>("")
    const [localPageToken, setLocalPageToken] = React.useState<string>("")

    React.useLayoutEffect(() => {
        (async () => {
            setTokenQueryParam(await getHMACTokenQueryParam("/api/v1/image-proxy", "&"))
            setLocalPageToken(await getHMACTokenQueryParam("/api/v1/manga/local-page", "?"))
        })()
    }, [password])

    const getChapterPageUrl = React.useCallback((url: string, isDownloaded: boolean | undefined, headers?: Record<string, string>) => {
        if (url.startsWith("{{manga-local-assets}}")) {
            return `${getServerBaseUrl()}/api/v1/manga/local-page/${encodeURIComponent(url)}${localPageToken}`
        }

        if (!isDownloaded) {
            if (headers && Object.keys(headers).length > 0) {
                const params = new URLSearchParams({
                    url,
                    headers: JSON.stringify(headers),
                })
                return `${getServerBaseUrl()}/api/v1/image-proxy?${params.toString()}${tokenQueryParam}`
            }

            return url
        }

        const downloadPath = `/manga-downloads/${url}`
        const downloadToken = password ? createServerPasswordHMACAuth(password).generateTokenSync(downloadPath) : ""
        return `${getServerBaseUrl()}${downloadPath}${downloadToken ? `?token=${encodeURIComponent(downloadToken)}` : ""}`
    }, [tokenQueryParam, localPageToken, password])

    return {
        isReady: (!serverStatus?.serverHasPassword) || (!!password && !!tokenQueryParam),
        getChapterPageUrl,
    }

}

export function useMangaDownloadDataUtils(data: Manga_MediaDownloadData | undefined, loading: boolean) {

    const isChapterLocal = React.useCallback((chapter: HibikeManga_ChapterDetails | undefined) => {
        if (!chapter) return false
        return chapter.provider === "local-manga"
    }, [])

    // Chapters stored in the local source directory (downloaded outside Seanime),
    // matched by chapter number against the currently displayed source.
    const getLocalDownloadedChapter = React.useCallback((chapter: HibikeManga_ChapterDetails | undefined) => {
        if (!data || !chapter || chapter.provider === "local-manga") return undefined
        const localChapters = data.downloaded["local-manga"]
        if (!localChapters?.length) return undefined
        const chapterNumber = getChapterNumberFromChapter(chapter.chapter)
        if (!chapterNumber) return undefined
        const match = localChapters.find(n => getChapterNumberFromChapter(n.chapterNumber) === chapterNumber)
        return match ? { ...match, provider: "local-manga" } : undefined
    }, [data])

    const isChapterDownloaded = React.useCallback((chapter: HibikeManga_ChapterDetails | undefined) => {
        if (!data || !chapter) return false
        if ((data?.downloaded[chapter.provider]?.findIndex(n => n.chapterId === chapter.id) ?? -1) !== -1) return true
        return !!getLocalDownloadedChapter(chapter)
    }, [data, getLocalDownloadedChapter])

    const isChapterQueued = React.useCallback((chapter: HibikeManga_ChapterDetails | undefined) => {
        if (!data || !chapter) return false
        return (data?.queued[chapter.provider]?.findIndex(n => n.chapterId === chapter.id) ?? -1) !== -1
    }, [data])

    const getProviderNumberOfDownloadedChapters = React.useCallback((provider: string) => {
        if (!data) return 0
        return Object.keys(data.downloaded[provider] || {}).length
    }, [data])
    return {
        isChapterDownloaded,
        isChapterQueued,
        getProviderNumberOfDownloadedChapters,
        showActionButtons: !loading,
        isChapterLocal,
        getLocalDownloadedChapter,
    }

}

export function useMangaChapterListRowSelection() {

    const [rowSelection, setRowSelection] = React.useState<RowSelectionState>({})

    const [selectedChapters, setSelectedChapters] = React.useState<HibikeManga_ChapterDetails[]>([])

    const onSelectChange = React.useCallback((event: DataGridRowSelectedEvent<HibikeManga_ChapterDetails>) => {
        setSelectedChapters(event.data)
    }, [])
    return {
        rowSelection, setRowSelection,
        rowSelectedChapters: selectedChapters,
        onRowSelectionChange: onSelectChange,
        resetRowSelection: () => {
            setRowSelection({})
            setSelectedChapters([])
        },
        setSelectedChapters,
    }
}
