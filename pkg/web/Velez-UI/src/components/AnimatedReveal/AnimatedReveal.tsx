import type {ReactNode} from "react"
import {AnimatePresence, motion, useReducedMotion} from "framer-motion"
import cn from "classnames"

import cls from "@/components/AnimatedReveal/AnimatedReveal.module.css"

interface Props {
    open: boolean
    children: ReactNode
    className?: string
}

export default function AnimatedReveal({open, children, className}: Props) {
    const reduceMotion = useReducedMotion()

    return (
        <AnimatePresence initial={false}>
            {open && (
                <motion.div
                    className={cn(cls.Reveal, className)}
                    initial={{opacity: 0, height: 0}}
                    animate={{opacity: 1, height: "auto"}}
                    exit={{opacity: 0, height: 0}}
                    transition={{duration: reduceMotion ? 0 : 0.2, ease: "easeOut"}}
                >
                    <div className={cls.Content}>
                        {children}
                    </div>
                </motion.div>
            )}
        </AnimatePresence>
    )
}
