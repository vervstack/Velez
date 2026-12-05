import cls from "@/pages/container/components/ContainerLogsTab/ContainerLogsTab.module.css"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"

const SKELETON_WIDTHS = ["90%", "70%", "80%", "55%", "85%", "65%", "75%", "50%"]

export default function LogSkeleton() {
    return <>{SKELETON_WIDTHS.map((width, index) => (
        <div key={index} className={cls.SkeletonWrapper}>
            <SkeletonLoader shape="line" width={width} height="0.9rem"/>
        </div>
    ))}</>
}
