import {useQuery} from '@tanstack/react-query';
import {AnimatePresence, motion} from 'framer-motion';
import {Dropdown, type DropdownOption} from '@vervstack/chures';

import cls from './ImageTagPicker.module.css';

import Input from '@/components/base/Input';
import {imageVersionsForRepoQueryOptions} from '@/processes/queries/containers';

export function imageRepositoryOf(image: string): string {
    const trimmed = image.trim();
    const withoutDigest = trimmed.split('@')[0];
    const lastSlash = withoutDigest.lastIndexOf('/');
    const lastColon = withoutDigest.lastIndexOf(':');
    if (lastColon > lastSlash) {
        return withoutDigest.slice(0, lastColon);
    }
    return withoutDigest;
}

export function orderImageTags(tags: string[]): string[] {
    const rest = tags.filter(t => t !== 'latest');
    return tags.includes('latest') ? ['latest', ...rest] : rest;
}

interface ImageTagPickerProps {
    image: string;
    tag: string;
    onImageChange: (image: string) => void;
    onTagChange: (tag: string) => void;
    disabled?: boolean;
    label?: string;
}

export default function ImageTagPicker({
    image, tag, onImageChange, onTagChange, disabled, label,
}: ImageTagPickerProps) {
    const repo = imageRepositoryOf(image);
    const tagsQuery = useQuery(imageVersionsForRepoQueryOptions(repo));

    const tagOptions: DropdownOption[] = orderImageTags(tagsQuery.data?.tags || []).map(t => ({id: t, name: t}));

    async function handleCreateTag(name: string): Promise<DropdownOption> {
        return {id: name, name};
    }

    async function handleSearchTags(query: string): Promise<DropdownOption[]> {
        const q = query.toLowerCase();
        return tagOptions.filter(opt =>
            typeof opt !== 'string' && opt.id.toLowerCase().includes(q));
    }

    function handleTagChange(ids: string[]) {
        onTagChange(ids[0] || '');
    }

    return (
        <div className={cls.ImageTagPickerContainer}>
            <div className={cls.Row}>
                <Input
                    label={label || 'Image'}
                    inputValue={image}
                    onChange={onImageChange}
                    placeholder="vervstack/velez"
                    disabled={disabled}
                />
                <div className={cls.VersionDropdown}>
                    <Dropdown
                        label="Version"
                        placeholder={repo ? 'Tag' : 'Image first'}
                        options={tagOptions}
                        value={tag ? [tag] : []}
                        onChange={handleTagChange}
                        onSearch={handleSearchTags}
                        onCreate={handleCreateTag}
                        searchPlaceholder="Search tags"
                        isLoading={tagsQuery.isFetching}
                        emptyHint={repo ? 'No tags found' : 'Set image name first'}
                        portal
                    />
                </div>
            </div>
            <AnimatePresence initial={false}>
                {tagsQuery.isError && (
                    <motion.p
                        key="tags-error"
                        className={cls.TagsError}
                        role="alert"
                        initial={{opacity: 0, height: 0}}
                        animate={{opacity: 1, height: 'auto'}}
                        exit={{opacity: 0, height: 0}}
                        transition={{duration: 0.2, ease: 'easeOut'}}
                    >
                        Could not load tags for this repository — pick or type a version manually.
                    </motion.p>
                )}
            </AnimatePresence>
        </div>
    );
}
