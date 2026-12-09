import { useGetUniqueIndexMigration, useRunUniqueIndexMigration } from "@/api/hooks/migrations.hooks"
import { ConfirmationDialog, useConfirmationDialog } from "@/components/shared/confirmation-dialog"
import { Button } from "@/components/ui/button"
import { TbDatabaseCog } from "react-icons/tb"
import { toast } from "sonner"

/**
 * Settings entry for the optional unique-index migration.
 * Hidden once the migration has run.
 */
export function DatabaseMaintenanceSettings() {

    const { data: migration } = useGetUniqueIndexMigration()
    const { mutate: runMigration, isPending } = useRunUniqueIndexMigration()

    const confirmDialog = useConfirmationDialog({
        title: "Run database migration",
        description: "Duplicated entries will be removed (the entry currently in use is kept) and unique indexes added. A database backup is taken first and no media files are deleted. Continue?",
        actionText: "Migrate",
        actionIntent: "primary",
        onConfirm: () => {
            runMigration(undefined, {
                onSuccess: () => toast.success("Database migrated"),
                onError: () => toast.error("Migration failed, the database was not modified"),
            })
        },
    })

    if (!migration || migration.status === "completed" || !migration.hasDuplicates) {
        return null
    }

    return (
        <div className="space-y-4">

            <div>
                <h5>Database maintenance</h5>

                <p className="text-[--muted]">
                    Duplicated database entries were found. Migrating keeps the entry currently in use, removes the
                    duplicates and adds unique indexes. A backup is taken first and no media files are deleted.
                </p>
            </div>

            <Button
                intent="gray-outline"
                size="md"
                leftIcon={<TbDatabaseCog className="text-xl" />}
                loading={isPending}
                onClick={() => confirmDialog.open()}
            >
                Migrate database
            </Button>

            <ConfirmationDialog {...confirmDialog} />
        </div>
    )
}
