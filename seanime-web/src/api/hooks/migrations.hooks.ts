import { useServerMutation, useServerQuery } from "@/api/client/requests"
import { API_ENDPOINTS } from "@/api/generated/endpoints"
import { UniqueIndexMigrationInfo } from "@/api/generated/types"
import { useQueryClient } from "@tanstack/react-query"

export function useGetUniqueIndexMigration(options?: { enabled?: boolean }) {
    return useServerQuery<UniqueIndexMigrationInfo>({
        endpoint: API_ENDPOINTS.MIGRATIONS.GetUniqueIndexMigration.endpoint,
        method: API_ENDPOINTS.MIGRATIONS.GetUniqueIndexMigration.methods[0],
        queryKey: [API_ENDPOINTS.MIGRATIONS.GetUniqueIndexMigration.key],
        enabled: options?.enabled ?? true,
    })
}

export function useRunUniqueIndexMigration() {
    const queryClient = useQueryClient()
    return useServerMutation<boolean>({
        endpoint: API_ENDPOINTS.MIGRATIONS.RunUniqueIndexMigration.endpoint,
        method: API_ENDPOINTS.MIGRATIONS.RunUniqueIndexMigration.methods[0],
        mutationKey: [API_ENDPOINTS.MIGRATIONS.RunUniqueIndexMigration.key],
        onSuccess: async () => {
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.MIGRATIONS.GetUniqueIndexMigration.key] })
        },
    })
}

export function useDeclineUniqueIndexMigration() {
    const queryClient = useQueryClient()
    return useServerMutation<boolean>({
        endpoint: API_ENDPOINTS.MIGRATIONS.DeclineUniqueIndexMigration.endpoint,
        method: API_ENDPOINTS.MIGRATIONS.DeclineUniqueIndexMigration.methods[0],
        mutationKey: [API_ENDPOINTS.MIGRATIONS.DeclineUniqueIndexMigration.key],
        onSuccess: async () => {
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.MIGRATIONS.GetUniqueIndexMigration.key] })
        },
    })
}
