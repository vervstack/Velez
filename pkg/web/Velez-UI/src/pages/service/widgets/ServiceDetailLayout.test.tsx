import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import {MemoryRouter, useLocation, useNavigate} from "react-router-dom"

import ServiceDetailLayout from "@/pages/service/widgets/ServiceDetailLayout.tsx"
import {useBreadcrumbs} from "@/app/hooks/breadcrumbs/Breadcrumbs.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {GetServiceByNameQuery} from "@/processes/queries/services.ts"

vi.mock("@/app/hooks/breadcrumbs/Breadcrumbs.ts", () => ({useBreadcrumbs: vi.fn()}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({useToaster: vi.fn()}))
vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: vi.fn(),
}))
vi.mock("@/processes/queries/vcn.ts", () => ({useListVcnNetworksQuery: () => ({data: [{id: "network-1", serviceName: "pgaas_main"}]})}))
vi.mock("@/pages/service/widgets/VcnNetworkTab/VcnNetworkTab.tsx", () => ({default: () => <div>Network management</div>}))
vi.mock("@/pages/service/widgets/ServiceTagsStrip.tsx", () => ({default: () => null}))
vi.mock("@/pages/service/widgets/ServiceOverviewTab.tsx", () => ({default: () => null}))
vi.mock("@/pages/service/widgets/ServicePageSkeleton.tsx", () => ({default: () => null}))

type Toaster = ReturnType<typeof useToaster>
type ServiceQuery = ReturnType<typeof GetServiceByNameQuery>

function LocationControls() {
    const location = useLocation()
    const navigate = useNavigate()
    return <><span data-testid="location">{location.search}</span><button onClick={() => navigate(-1)}>Back</button></>
}

function renderLayout(serviceName: string, displayName?: string, initialEntry = "/") {
    const setCrumbs = vi.fn()
    vi.mocked(useBreadcrumbs).mockImplementation(
        ((selector: (s: {setCrumbs: typeof setCrumbs}) => unknown) => selector({setCrumbs})) as typeof useBreadcrumbs
    )
    vi.mocked(useToaster).mockReturnValue({catchGrpc: vi.fn()} as Partial<Toaster> as Toaster)
    vi.mocked(GetServiceByNameQuery).mockReturnValue(
        {
            data: {name: serviceName, displayName},
            isLoading: false,
            isError: false,
        } as Partial<ServiceQuery> as ServiceQuery
    )

    render(<MemoryRouter initialEntries={[initialEntry]}>
        <ServiceDetailLayout serviceName={serviceName} headerActions={<button>Stop service</button>}/>
        <LocationControls/>
    </MemoryRouter>)
    return {setCrumbs}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("ServiceDetailLayout", () => {
    it("shows actions only on overview and removes the metrics and access tabs", () => {
        renderLayout("pgaas_main")
        expect(screen.getByRole("button", {name: "Stop service"})).toBeTruthy()
        expect(screen.queryByRole("button", {name: "Metrics"})).toBeNull()
        expect(screen.queryByRole("button", {name: "Access"})).toBeNull()
        fireEvent.click(screen.getByRole("button", {name: "Users"}))
        expect(screen.queryByRole("button", {name: "Stop service"})).toBeNull()
        expect(screen.getByText("Network management")).toBeTruthy()
        fireEvent.click(screen.getByRole("button", {name: "Overview"}))
        expect(screen.getByRole("button", {name: "Stop service"})).toBeTruthy()
    })

    it("publishes the service display name as the breadcrumb when the service has one", () => {
        const {setCrumbs} = renderLayout("pgaas_main", "main")

        expect(setCrumbs).toHaveBeenCalledWith([
            {label: "services", onClick: expect.any(Function)},
            {label: "main"},
        ])
    })

    it("falls back to the derived runner name when the service has no display name", () => {
        const {setCrumbs} = renderLayout("gitlab_runner_ci")

        expect(setCrumbs).toHaveBeenCalledWith([
            {label: "services", onClick: expect.any(Function)},
            {label: "ci"},
        ])
    })

    it("restores tab from URL and tracks history while preserving other parameters", () => {
        renderLayout("pgaas_main", undefined, "/?tab=users&filter=active")
        expect(screen.getByText("Network management")).toBeTruthy()
        expect(screen.queryByRole("button", {name: "Stop service"})).toBeNull()

        fireEvent.click(screen.getByRole("button", {name: "Overview"}))
        expect(screen.getByTestId("location").textContent).toBe("?tab=overview&filter=active")
        expect(screen.getByRole("button", {name: "Stop service"})).toBeTruthy()

        fireEvent.click(screen.getByRole("button", {name: "Back"}))
        expect(screen.getByTestId("location").textContent).toBe("?tab=users&filter=active")
        expect(screen.getByText("Network management")).toBeTruthy()
    })

    it("defaults an invalid tab to overview", () => {
        renderLayout("pgaas_main", undefined, "/?tab=invalid")
        expect(screen.getByRole("button", {name: "Stop service"})).toBeTruthy()
    })
})
