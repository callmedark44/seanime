import { useServerMutation } from "@/api/client/requests"
import { ScanLocalFiles_Variables } from "@/api/generated/endpoint.types"
import { API_ENDPOINTS } from "@/api/generated/endpoints"
import { __unmatchedFileManagerIsOpen } from "@/app/(main)/_features/anime-library/_containers/unmatched-file-manager"
import { useRefreshLibraryExplorerFileTree } from "@/api/generated/library_explorer.hooks"
import { Anime_LocalFile } from "@/api/generated/types"
import { useQueryClient } from "@tanstack/react-query"
import { useSetAtom } from "jotai/react"
import { toast } from "sonner"

export function useScanLocalFiles(onSuccess?: () => void) {
    const queryClient = useQueryClient()
    const { mutate: refreshLibraryExplorerTree } = useRefreshLibraryExplorerFileTree()
    const setUnmatchedFileManagerOpen = useSetAtom(__unmatchedFileManagerIsOpen)

    return useServerMutation<Array<Anime_LocalFile>, ScanLocalFiles_Variables>({
        endpoint: API_ENDPOINTS.SCAN.ScanLocalFiles.endpoint,
        method: API_ENDPOINTS.SCAN.ScanLocalFiles.methods[0],
        mutationKey: [API_ENDPOINTS.SCAN.ScanLocalFiles.key],
        onSuccess: async (data) => {
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.ANIME_COLLECTION.GetLibraryCollection.key] })
            const unmatchedCount = data?.filter(lf => lf.mediaId === 0 && !lf.ignored).length ?? 0
            if (unmatchedCount > 0) {
                toast.warning(`Library scanned — ${unmatchedCount} file${unmatchedCount === 1 ? "" : "s"} could not be matched`, {
                    duration: 10000,
                    action: {
                        label: "Resolve",
                        onClick: () => setUnmatchedFileManagerOpen(true),
                    },
                })
            } else {
                toast.success("Library scanned")
            }
            refreshLibraryExplorerTree()
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.ANIME_ENTRIES.GetMissingEpisodes.key] })
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.AUTO_DOWNLOADER.GetAutoDownloaderItems.key] })
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.ANIME_ENTRIES.GetAnimeEntry.key] })
            onSuccess?.()
        },
    })
}


