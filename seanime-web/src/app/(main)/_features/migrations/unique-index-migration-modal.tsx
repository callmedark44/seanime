import { useDeclineUniqueIndexMigration, useGetUniqueIndexMigration, useRunUniqueIndexMigration } from "@/api/hooks/migrations.hooks"
import { Button } from "@/components/ui/button"
import { Modal } from "@/components/ui/modal"
import { toast } from "sonner"

/**
 * One-time prompt asking the user to run the optional unique-index migration.
 * Declining is remembered server-side: the prompt never shows again, and the
 * option stays available in the settings until the migration runs.
 */
export function UniqueIndexMigrationModal() {

    const { data: migration } = useGetUniqueIndexMigration()

    const { mutate: runMigration, isPending: isRunning } = useRunUniqueIndexMigration()
    const { mutate: declineMigration } = useDeclineUniqueIndexMigration()

    const open = migration?.status === "pending" && !!migration?.hasDuplicates

    function handleRun() {
        runMigration(undefined, {
            onSuccess: () => toast.success("Database migrated"),
            onError: () => toast.error("Migration failed, the database was not modified"),
        })
    }

    function handleDecline() {
        declineMigration(undefined)
    }

    return (
        <Modal
            open={open}
            onOpenChange={o => {
                // Closing the prompt counts as declining so it only appears once
                if (!o && open) handleDecline()
            }}
            title="Database maintenance"
            description="Duplicated database entries were found."
            footer={
                <>
                    <Button intent="gray-outline" onClick={handleDecline} disabled={isRunning}>
                        Not now
                    </Button>
                    <Button intent="primary" onClick={handleRun} loading={isRunning}>
                        Migrate now
                    </Button>
                </>
            }
        >
            <div className="space-y-2 text-sm">
                <p>
                    Seanime can clean up duplicated entries and add unique indexes to keep the database consistent.
                </p>
                <p>
                    A backup of the database is taken before anything is changed. No media files are deleted, and the
                    entry currently used by the app is kept.
                </p>
                <p className="text-[--muted]">
                    You can run this later from the settings if you choose not to now.
                </p>
            </div>
        </Modal>
    )
}
