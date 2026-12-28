import type {ComponentType, CSSProperties, ReactNode} from "react";
import {useEffect} from "react";
import {AnimatePresence, motion, useReducedMotion} from "framer-motion";

import cls from "@/components/service/InstanceListPage/InstanceListPage.module.css";
import type {ProvisioningTask} from "@/app/api/velez/velez_common.pb";
import {useToaster} from "@/app/hooks/toaster/Toaster.ts";
import Button from "@/components/base/Button.tsx";
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx";
import RocketIcon from "@/components/base/icons/RocketIcon.tsx";
import AnimatedList from "@/components/AnimatedList/AnimatedList.tsx";
import InstanceCount from "@/components/InstanceCount/InstanceCount.tsx";
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx";
import ProvisioningRow from "@/widgets/ProvisioningRow/ProvisioningRow.tsx";

export interface InstanceListData<T> {
    items: T[];
    totalCount?: number;
    tasks?: ProvisioningTask[];
    isLoading: boolean;
    isError?: boolean;
    error?: unknown;
    refetch?: () => void;
}

export interface InstanceListProvisioning {
    noun: string;
    queryKey: readonly unknown[];
    prefix?: string;
}

interface Props<T, P extends object = Record<string, never>> {
    title: string;
    noun: string;
    createLabel: string;
    onCreate: () => void;
    useItems: () => InstanceListData<T>;
    getKey: (item: T) => string;
    ItemComponent: ComponentType<{item: T} & P>;
    itemProps?: P;
    countLabel?: string;
    errorMessage: string;
    columns?: string[];
    columnsTemplate?: string;
    provisioning?: InstanceListProvisioning;
    beforeList?: ReactNode;
    afterList?: ReactNode;
}

const SKELETON_KEYS = ["s1", "s2", "s3", "s4"];

export default function InstanceListPage<T, P extends object = Record<string, never>>(
    props: Props<T, P>,
) {
    const {
        title, noun, createLabel, onCreate, useItems, getKey, ItemComponent, itemProps,
        countLabel = "instances", errorMessage, columns, columnsTemplate, provisioning,
        beforeList, afterList,
    } = props;
    const {items, totalCount, tasks = [], isLoading, isError, error, refetch} = useItems();
    const catchGrpc = useToaster((s) => s.catchGrpc);
    const reduceMotion = useReducedMotion();

    useEffect(() => {
        if (error && typeof catchGrpc === "function") catchGrpc(error as Error);
    }, [error, catchGrpc]);

    const isEmpty = items.length === 0 && tasks.length === 0;
    const showToolbarCreate = !isLoading && !isError && !isEmpty;
    const showCenterCreate = !isLoading && !isError && isEmpty;
    const headerStyle: CSSProperties | undefined = columnsTemplate
        ? {gridTemplateColumns: columnsTemplate}
        : undefined;
    const motionDuration = reduceMotion ? 0 : 0.2;

    function renderSkeleton() {
        return (
            <div className={cls.ListPanel} aria-busy="true" data-testid="instance-list-skeleton">
                {SKELETON_KEYS.map((key) => (
                    <div key={key} className={cls.SkeletonRow}>
                        <SkeletonLoader shape="line" height="1rem"/>
                    </div>
                ))}
            </div>
        );
    }

    function renderContent() {
        if (isLoading) return renderSkeleton();
        if (isError) {
            return <QueryErrorState message={errorMessage} onRetry={() => refetch?.()}/>;
        }
        if (isEmpty) {
            return (
                <div className={cls.EmptyContainer} data-testid="instance-empty-state">
                    {showCenterCreate && (
                        <motion.div
                            initial={{opacity: 0, scale: 0.95, y: 8}}
                            animate={{opacity: 1, scale: 1, y: 0}}
                            transition={{duration: motionDuration}}
                        >
                            <Button variant="primary" leftIcon={<RocketIcon/>} onClick={onCreate}>
                                {`Let's create your first ${noun}`}
                            </Button>
                        </motion.div>
                    )}
                </div>
            );
        }
        return (
            <div className={cls.ListPanel} data-testid="instance-list">
                {columns && columns.length > 0 && (
                    <div className={cls.ListHeader} style={headerStyle}>
                        {columns.map((column, index) => (
                            <span key={`${column}-${index}`} className={cls.HeaderCell}>{column}</span>
                        ))}
                    </div>
                )}
                {provisioning && tasks.length > 0 && (
                    <AnimatedList
                        items={tasks}
                        getKey={(task) => task.taskId ?? task.entityId ?? ""}
                        className={cls.TasksList}
                        renderItem={(task) => (
                            <ProvisioningRow
                                task={task}
                                noun={provisioning.noun}
                                prefix={provisioning.prefix}
                                queryKey={provisioning.queryKey}
                            />
                        )}
                    />
                )}
                {items.length > 0 && (
                    <AnimatedList
                        items={items}
                        getKey={getKey}
                        className={cls.ItemsList}
                        renderItem={(item) => <ItemComponent item={item} {...(itemProps as P)}/>}
                    />
                )}
            </div>
        );
    }

    return (
        <div className={cls.PageContainer}>
            <div className={cls.Toolbar}>
                <h1 className={cls.PageTitle}>{title}</h1>
                <InstanceCount count={totalCount ?? items.length} label={countLabel} isLoading={isLoading}/>
                <div className={cls.ToolbarRight}>
                    <AnimatePresence mode="wait">
                        {showToolbarCreate && (
                            <motion.div
                                key="toolbar-create"
                                initial={{opacity: 0, scale: 0.95}}
                                animate={{opacity: 1, scale: 1}}
                                exit={{opacity: 0, scale: 0.95}}
                                transition={{duration: motionDuration}}
                            >
                                <Button variant="primary" onClick={onCreate}>{createLabel}</Button>
                            </motion.div>
                        )}
                    </AnimatePresence>
                </div>
            </div>
            {beforeList}
            {renderContent()}
            {afterList}
        </div>
    );
}
