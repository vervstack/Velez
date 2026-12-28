import {ReactNode} from 'react'
import {AnimatePresence, motion, useReducedMotion} from 'framer-motion'
import cn from 'classnames'

import cls from '@/components/AnimatedList/AnimatedList.module.css'

interface Props<T> {
    items: readonly T[]
    getKey: (item: T) => string
    renderItem: (item: T) => ReactNode
    className?: string
    itemClassName?: string | ((item: T) => string | undefined)
}

function itemClassNameFor<T>(itemClassName: Props<T>['itemClassName'], item: T): string | undefined {
    return typeof itemClassName === 'function' ? itemClassName(item) : itemClassName
}

export default function AnimatedList<T>({items, getKey, renderItem, className, itemClassName}: Props<T>) {
    const reduceMotion = useReducedMotion()
    const duration = reduceMotion ? 0 : 0.24

    return (
        <div className={cn(cls.root, className)}>
            <AnimatePresence initial={false} mode="popLayout">
                {items.map(item => (
                    <motion.div
                        key={getKey(item)}
                        layout={!reduceMotion}
                        className={cn(cls.item, itemClassNameFor(itemClassName, item))}
                        initial={{opacity: 0, y: -20}}
                        animate={{opacity: 1, y: 0}}
                        exit={{opacity: 0, y: -40, transition: {duration: duration * 1.15, ease: 'easeOut'}}}
                        transition={{duration, layout: {duration}}}
                    >
                        {renderItem(item)}
                    </motion.div>
                ))}
            </AnimatePresence>
        </div>
    )
}
