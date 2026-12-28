import {render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import DindContainersTab from "@/pages/service/widgets/DindContainersTab.tsx"
import {useDindContainersQuery} from "@/processes/queries/dinds.ts"

vi.mock("@/processes/queries/dinds.ts", () => ({useDindContainersQuery: vi.fn()}))
vi.mock("@/pages/service/widgets/DindContainerTable.tsx", () => ({default: () => <div>Table</div>}))

type Query = ReturnType<typeof useDindContainersQuery>

describe("DindContainersTab", () => {
    it("shows skeletons while loading without a counter", () => {
        vi.mocked(useDindContainersQuery).mockReturnValue({isLoading: true, refetch: vi.fn()} as unknown as Query)
        const {container} = render(<DindContainersTab name="dind-1"/>)
        expect(screen.queryByText(/containers inside/)).toBeNull()
        expect(container.querySelector('[aria-busy="true"]')).not.toBeNull()
    })

    it("centers the empty state without rendering a zero counter", () => {
        vi.mocked(useDindContainersQuery).mockReturnValue(
            {isLoading: false, isError: false, data: {containers: []}, refetch: vi.fn()} as unknown as Query)
        render(<DindContainersTab name="dind-1"/>)
        expect(screen.queryByText(/0 containers inside/)).toBeNull()
        expect(screen.getByText("No containers inside this Docker daemon.").className).toContain("Empty")
    })
})
