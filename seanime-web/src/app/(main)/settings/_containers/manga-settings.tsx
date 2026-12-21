import { useListMangaProviderExtensions } from "@/api/hooks/extensions.hooks"
import { useAddMangaAutoDownloadEntry, useDeleteMangaAutoDownloadEntry, useGetMangaAutoDownloadEntries, useGetMangaCollection } from "@/api/hooks/manga.hooks"
import { useServerStatus } from "@/app/(main)/_hooks/use-server-status"
import { useStoredMangaProviders } from "@/app/(main)/manga/_lib/handle-manga-selected-provider"
import { SettingsCard, SettingsPageHeader } from "@/app/(main)/settings/_components/settings-card"
import { SettingsSubmitButton } from "@/app/(main)/settings/_components/settings-submit-button"
import { ConfirmationDialog, useConfirmationDialog } from "@/components/shared/confirmation-dialog"
import { SeaImage } from "@/components/shared/sea-image"
import { Button, IconButton } from "@/components/ui/button"
import { Field } from "@/components/ui/form"
import { atom } from "jotai"
import { useAtom } from "jotai/react"
import React from "react"
import { useFormContext } from "react-hook-form"
import { LuBookOpen, LuX } from "react-icons/lu"
import { toast } from "sonner"

type MangaSettingsProps = {
    isPending: boolean
}

const __manga_storedProvidersHistoryAtom = atom<Record<string, string> | null>(null)

export function MangaSettings(props: MangaSettingsProps) {

    const {
        isPending,
        ...rest
    } = props

    const serverStatus = useServerStatus()
    const f = useFormContext()

    const { data: extensions } = useListMangaProviderExtensions()

    const { storedProviders, overwriteStoredProviders, overwriteStoredProvidersWith } = useStoredMangaProviders(extensions)
    const [storedProvidersHistory, setStoredProvidersHistory] = useAtom(__manga_storedProvidersHistoryAtom)

    const options = React.useMemo(() => {
        return [
            { label: "Auto", value: "-" },
            ...(extensions?.map(provider => ({
                label: provider.name,
                value: provider.id,
            })) ?? []).sort((a, b) => a.label.localeCompare(b.label)),
        ]
    }, [extensions])

    const defaultProviderExt = extensions?.find(e => e.id === serverStatus?.settings?.manga?.defaultMangaProvider)

    const { data: autoDownloadIds } = useGetMangaAutoDownloadEntries()
    const { data: mangaCollection } = useGetMangaCollection()
    const { mutate: addAutoDownload } = useAddMangaAutoDownloadEntry()
    const [addId, setAddId] = React.useState("")

    const mangaById = React.useMemo(() => {
        const map = new Map<number, { title: string, cover?: string }>()
        for (const entry of mangaCollection?.lists?.flatMap(l => l.entries ?? []) ?? []) {
            const t = entry.media?.title
            map.set(entry.mediaId, {
                title: t?.userPreferred || t?.english || t?.romaji || `#${entry.mediaId}`,
                cover: entry.media?.coverImage?.extraLarge || entry.media?.coverImage?.large,
            })
        }
        return map
    }, [mangaCollection])

    const addOptions = React.useMemo(() => [...mangaById.entries()]
        .filter(([id]) => !autoDownloadIds?.includes(id))
        .sort((a, b) => a[1].title.localeCompare(b[1].title)), [mangaById, autoDownloadIds])

    const confirmDialog = useConfirmationDialog({
        title: "Overwrite all sources",
        description: "This will overwrite the selected source of all manga series you've opened with the default provider. Are you sure you want to proceed?",
        actionText: "Overwrite",
        actionIntent: "warning",
        onConfirm: async () => {
            if (!defaultProviderExt) return
            const oldProviders = structuredClone(storedProviders)
            overwriteStoredProvidersWith(defaultProviderExt.id)
            toast.success("All source selections have been overwritten.")
            setTimeout(() => {
                setStoredProvidersHistory(oldProviders)
            }, 500)
        },
    })

    return (
        <>
            <SettingsPageHeader
                title="Manga"
                description="Manage your manga library"
                icon={LuBookOpen}
            />

            <SettingsCard>
                <Field.Switch
                    side="right"
                    name="enableManga"
                    label={<span className="flex gap-1 items-center">Enable</span>}
                    help="Read manga series, download chapters and track your progress."
                />
                <Field.Switch
                    side="right"
                    name="mangaAutoUpdateProgress"
                    label="Automatically update progress"
                    help="If enabled, your progress will be automatically updated when you reach the end of a chapter."
                />
                <Field.Switch
                    side="right"
                    name="mangaAutoDownloadEnabled"
                    label="Automatically download new chapters"
                    help="Download new chapters for monitored manga. This is independent from anime auto-download."
                />
                <Field.Number
                    name="mangaAutoDownloadInterval"
                    label="Auto-download check interval (minutes)"
                    help="How often Seanime checks monitored manga for new chapters."
                    min={5}
                    formatOptions={{ useGrouping: false }}
                />
            </SettingsCard>

            <SettingsCard title="Auto-download monitored manga" description="Manga that new chapters are automatically downloaded for, when the switch above is on.">
                {!!autoDownloadIds?.length ? (
                    <div className="flex flex-col gap-2">
                        {autoDownloadIds.map(id => (
                            <MonitoredMangaRow
                                key={id}
                                mediaId={id}
                                title={mangaById.get(id)?.title ?? `#${id}`}
                                cover={mangaById.get(id)?.cover}
                            />
                        ))}
                    </div>
                ) : (
                    <p className="text-sm text-[--sea-text-muted]">No manga are monitored yet.</p>
                )}
                <div className="flex gap-2 items-center flex-wrap pt-2">
                    <select
                        value={addId}
                        onChange={e => setAddId(e.target.value)}
                        className="flex-1 min-w-52 rounded-md border border-[--sea-border] bg-transparent px-2 py-1.5 text-sm"
                    >
                        <option value="">Select a manga from your collection…</option>
                        {addOptions.map(([id, m]) => (
                            <option key={id} value={id}>{m.title}</option>
                        ))}
                    </select>
                    <Button
                        type="button"
                        size="sm"
                        disabled={!addId}
                        onClick={() => {
                            addAutoDownload({ mediaId: Number(addId) }, {
                                onSuccess: () => {
                                    toast.success("Added to auto-download!")
                                    setAddId("")
                                },
                            })
                        }}
                    >
                        Monitor
                    </Button>
                </div>
            </SettingsCard>

            <SettingsCard title="Downloaded Chapters" description="How downloaded chapters are stored on disk.">
                <Field.Switch
                    side="right"
                    name="mangaDownloadAsJXL"
                    label="Convert panels to JPEG XL"
                    help="Downloaded pages are converted to JPEG XL before saving to save disk space. Page order is preserved."
                />
                <Field.Switch
                    side="right"
                    name="mangaDownloadAsCBZ"
                    label="Pack chapters as CBZ"
                    help="Downloaded chapters are packed into CBZ archives inside a folder named after the manga. The chapter reader reads them transparently."
                />
            </SettingsCard>

            <SettingsCard title="Provider">
                <Field.Select
                    name="defaultMangaProvider"
                    label="Default Provider"
                    help="Provider selected by default when opening a new manga series."
                    options={options}
                />
                {(!!defaultProviderExt && f.watch("defaultMangaProvider") === serverStatus?.settings?.manga?.defaultMangaProvider) && (
                    <div className="flex w-full space-x-4 flex-wrap">
                        <Button className="px-0 py-1" intent="warning-link" onClick={() => confirmDialog.open()}>
                            Overwrite all manga sources with {defaultProviderExt.name}
                        </Button>
                        {!!storedProvidersHistory && (
                            <Button
                                className="px-0 py-1" intent="gray-link" onClick={() => {
                                overwriteStoredProviders(storedProvidersHistory)
                                toast.success("Previous source selections have been restored.")
                                setStoredProvidersHistory(null)
                            }}
                            >
                                Undo
                            </Button>
                        )}
                    </div>
                )}
            </SettingsCard>

            <SettingsCard title="Local Provider" description="Read manga series from your local directory.">

                <Field.DirectorySelector
                    name="mangaLocalSourceDirectory"
                    label="Local Source Directory"
                    help="Directory where your manga is stored. This is only used by the local manga provider."
                />

                <Field.MultiDirectorySelector
                    name="mangaLocalSourceDirectories"
                    label="Additional local source directories"
                    help="Include additional directory paths if your manga is spread across multiple locations."
                    shouldExist
                />
            </SettingsCard>

            <ConfirmationDialog {...confirmDialog} />

            <SettingsSubmitButton isPending={isPending} />
        </>
    )
}

function MonitoredMangaRow(props: { mediaId: number, title: string, cover?: string }) {
    const { mutate: removeAutoDownload } = useDeleteMangaAutoDownloadEntry(props.mediaId)

    return (
        <div className="flex items-center gap-3">
            {!!props.cover && <SeaImage src={props.cover} alt="" className="size-9 rounded object-cover shrink-0" />}
            <span className="flex-1 truncate text-sm">{props.title}</span>
            <IconButton
                type="button"
                size="sm"
                intent="gray-subtle"
                icon={<LuX />}
                aria-label={`Stop auto-downloading ${props.title}`}
                onClick={() => removeAutoDownload(undefined, { onSuccess: () => toast.success("Removed from auto-download") })}
            />
        </div>
    )
}
