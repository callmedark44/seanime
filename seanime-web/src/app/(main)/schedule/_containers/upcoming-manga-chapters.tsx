import { useGetMangaCollection, useGetUpcomingMangaChapters } from "@/api/hooks/manga.hooks"
import { MediaEntryCard } from "@/app/(main)/_features/media/_components/media-entry-card"
import { AppLayoutStack } from "@/components/ui/app-layout"
import { Badge } from "@/components/ui/badge"
import { Carousel, CarouselContent, CarouselDotButtons } from "@/components/ui/carousel"
import { format } from "date-fns"
import React from "react"

/**
 * @description
 * Displays the next chapter for each ongoing manga in the user's list, with
 * release dates from AniCue when available.
 */
export function UpcomingMangaChapters() {
    const { data } = useGetMangaCollection()
    const { data: upcomingChapters } = useGetUpcomingMangaChapters()

    const entries = React.useMemo(() => {
        const list = data?.lists?.find(list => list.type === "CURRENT")
        if (!list?.entries) return []

        const upcomingByMediaId = new Map((upcomingChapters ?? []).map(chapter => [chapter.mediaId, chapter]))

        return list.entries
            .filter(entry => {
                const media = entry.media
                if (!media || media.status !== "RELEASING") return false
                if (media.format === "NOVEL" || media.format === "ONE_SHOT") return false
                if (media.id >= 2147483648) return false
                const progress = entry.listData?.progress ?? 0
                if (media.chapters && progress >= media.chapters) return false
                return true
            })
            .map(entry => ({
                entry,
                upcoming: upcomingByMediaId.get(entry.mediaId),
                nextChapter: (entry.listData?.progress ?? 0) + 1,
            }))
            .sort((a, b) => {
                if (a.upcoming && b.upcoming) return a.upcoming.airAt - b.upcoming.airAt
                if (a.upcoming) return -1
                if (b.upcoming) return 1
                return a.entry.media?.title?.userPreferred?.localeCompare(b.entry.media?.title?.userPreferred ?? "") ?? 0
            })
    }, [data, upcomingChapters])

    if (!entries.length) return null

    return (
        <AppLayoutStack>
            <div>
                <h2>Upcoming manga chapters</h2>
                <p className="text-[--muted]">Next chapters for ongoing manga in your list</p>
            </div>

            <Carousel
                className="w-full max-w-full"
                gap="md"
                opts={{
                    align: "start",
                }}
            >
                <CarouselDotButtons />
                <CarouselContent>
                    {entries.map(({ entry, upcoming, nextChapter }) => (
                        <MediaEntryCard
                            key={entry.mediaId}
                            type="manga"
                            media={entry.media!}
                            listData={entry.listData}
                            showListDataButton
                            hideReleasingBadge
                            withAudienceScore={false}
                            containerClassName="basis-[200px] md:basis-[250px] mx-2 mt-8 mb-0"
                            overlay={
                                <div className="flex flex-col items-end gap-1 p-1.5">
                                    <Badge size="sm">Ch. {upcoming?.chapterNumber ?? nextChapter}</Badge>
                                    {upcoming && (
                                        <span className="text-[10px] font-medium text-white bg-black/60 rounded px-1.5 py-0.5">
                                            {format(new Date(upcoming.airAt * 1000), "MMM d")}
                                            {upcoming.isEstimate ? " est." : ""}
                                        </span>
                                    )}
                                </div>
                            }
                        />
                    ))}
                </CarouselContent>
            </Carousel>
        </AppLayoutStack>
    )
}
