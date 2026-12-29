import {useCallback, useMemo, useRef, useState} from "react"
import {useQuery} from "@tanstack/react-query"
import {Dropdown, type DropdownOption} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/components/ImageVersionPicker/ImageVersionPicker.module.css"
import useSettings from "@/app/settings/state.ts"
import {useDebouncedValue} from "@/app/hooks/useDebouncedValue.ts"
import {ListImages} from "@/processes/api/velez.ts"
import {imageVersionsForRepoQueryOptions} from "@/processes/queries/containers.ts"
import {imageRepositoryOf, orderImageTags} from "@/components/ImageTagPicker/ImageTagPicker.tsx"

interface Props {
    image: string
    tag: string
    onImageChange(image: string): void
    onTagChange(tag: string): void
}

export default function ImageVersionPicker({image, tag, onImageChange, onTagChange}: Props) {
    const settings = useSettings()
    const backendUrl = settings.backendUrl
    const authHeader = settings.authHeader

    const [isSearchingImages, setIsSearchingImages] = useState(false)
    const searchSeq = useRef(0)

    const debouncedRepo = useDebouncedValue(imageRepositoryOf(image), 300)
    const tagsQuery = useQuery(imageVersionsForRepoQueryOptions(debouncedRepo))
    const tags = tagsQuery.data?.tags
    const tagOptions: DropdownOption[] = useMemo(
        () => orderImageTags(tags || []).map(t => ({id: t, name: t})),
        [tags],
    )

    const handleImageSearch = useCallback(async (query: string): Promise<DropdownOption[]> => {
        const seq = ++searchSeq.current
        setIsSearchingImages(true)
        try {
            const res = await ListImages(query, {
                pathPrefix: backendUrl,
                headers: {"Grpc-Metadata-Authorization": authHeader},
            })
            return (res.images || [])
                .map(img => img.name || "")
                .filter(Boolean)
                .map(name => ({id: name, name}))
        } finally {
            if (seq === searchSeq.current) {
                setIsSearchingImages(false)
            }
        }
    }, [backendUrl, authHeader])

    const handleCreateImage = useCallback(async (name: string): Promise<DropdownOption> => {
        return {id: name, name}
    }, [])

    const handleImageSelect = useCallback((ids: string[]) => {
        onImageChange(ids[0] || "")
    }, [onImageChange])

    const handleTagSearch = useCallback(async (query: string): Promise<DropdownOption[]> => {
        const q = query.toLowerCase()
        return tagOptions.filter(opt => typeof opt !== "string" && opt.id.toLowerCase().includes(q))
    }, [tagOptions])

    const handleCreateTag = useCallback(async (name: string): Promise<DropdownOption> => {
        return {id: name, name}
    }, [])

    const handleTagSelect = useCallback((ids: string[]) => {
        onTagChange(ids[0] || "")
    }, [onTagChange])

    return (
        <div className={cls.ImageVersionPickerContainer}>
            <div className={cls.Row}>
                <Dropdown
                    label="Image"
                    placeholder={image || "Search Docker Hub"}
                    value={image ? [image] : []}
                    onChange={handleImageSelect}
                    onSearch={handleImageSearch}
                    onCreate={handleCreateImage}
                    searchPlaceholder="Search Docker Hub"
                    emptyHint="No images found"
                    isLoading={isSearchingImages}
                    onError={() => setIsSearchingImages(false)}
                    portal
                />
                <Dropdown
                    label="Version"
                    placeholder={tag || (debouncedRepo ? "Tag" : "Image first")}
                    value={tag ? [tag] : []}
                    options={tagOptions}
                    onChange={handleTagSelect}
                    onSearch={handleTagSearch}
                    onCreate={handleCreateTag}
                    searchPlaceholder="Search tags"
                    emptyHint={debouncedRepo ? "No tags found" : "Set image name first"}
                    isLoading={tagsQuery.isFetching}
                    portal
                />
            </div>
        </div>
    )
}
