export function getAdvancedSearchSort(title: string | null | undefined, sorting: string[] | null | undefined) {
    const selected = sorting?.length ? sorting : ["SCORE_DESC"]
    if (!title?.length) return selected
    return [...selected.filter(sort => sort !== "SEARCH_MATCH"), "SEARCH_MATCH"]
}
