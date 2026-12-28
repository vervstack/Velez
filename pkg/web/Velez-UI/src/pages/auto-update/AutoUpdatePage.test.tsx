import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"

import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {settingsService} from "@/processes/api/settings.ts"
import {AUTO_UPDATE_QUERY_KEY, useListAutoUpdateServicesQuery} from "@/processes/queries/autoUpdate.ts"
import type {ListAutoUpdateServicesResponseService} from "@/processes/queries/autoUpdate.ts"
import {SelfUpgradeTrack} from "@/processes/queries/settings.ts"
import type {GetSettingsResponse, UpdateSettingsResponse} from "@/processes/queries/settings.ts"
import AutoUpdatePage from "@/pages/auto-update/AutoUpdatePage.tsx"

vi.mock("@/processes/queries/autoUpdate.ts", async (importOriginal) => ({
    ...await importOriginal<typeof import("@/processes/queries/autoUpdate.ts")>(),
    useListAutoUpdateServicesQuery: vi.fn(),
}))
vi.mock("@/processes/api/settings.ts", () => ({
    settingsService: {getSettings: vi.fn(), updateSettings: vi.fn()},
}))
vi.mock("@/pages/auto-update/components/AutoUpdateRow/AutoUpdateRow.tsx", () => ({
    default: ({service}: { service: ListAutoUpdateServicesResponseService }) => <span>row {service.name}</span>,
}))
vi.mock("@/pages/auto-update/components/AutoUpdateTableSkeleton/AutoUpdateTableSkeleton.tsx", () => ({
    default: () => <span>auto-update skeleton</span>,
}))
vi.mock("@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx", () => ({
    default: () => <div>create service dialog</div>,
}))

type ServicesQuery = ReturnType<typeof useListAutoUpdateServicesQuery>

const CURRENT_SETTINGS: GetSettingsResponse = {
    settings: {
        isSysboxEnabled: true,
        isAutoUpdateEnabled: true,
        autoUpdateCheckPeriodSeconds: "75",
        isSelfUpgradeEnabled: false,
        selfUpgradeTrack: SelfUpgradeTrack.SELF_UPGRADE_TRACK_MINOR,
    },
}

function renderPage(query: Partial<ServicesQuery>) {
    const refetch = vi.fn()
    vi.mocked(useListAutoUpdateServicesQuery).mockReturnValue(
        {refetch, ...query} as Partial<ServicesQuery> as ServicesQuery
    )

    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
    const invalidateQueries = vi.spyOn(queryClient, "invalidateQueries")
    render(
        <QueryClientProvider client={queryClient}>
            <AutoUpdatePage/>
            <Dialog/>
        </QueryClientProvider>
    )
    return {refetch, invalidateQueries}
}

function loaded(
    services: ListAutoUpdateServicesResponseService[],
    isWorkerEnabled = true,
): Partial<ServicesQuery> {
    return {isSuccess: true, data: {services, checkPeriodSeconds: "300", isWorkerEnabled}}
}

beforeEach(() => {
    useDialog.setState({children: null, IsClickOffClosesDialog: true})
    vi.mocked(settingsService.getSettings).mockResolvedValue(CURRENT_SETTINGS)
    vi.stubGlobal("ResizeObserver", class {
        observe() {}
        disconnect() {}
    })
})

afterEach(() => {
    vi.clearAllMocks()
    vi.unstubAllGlobals()
})

describe("AutoUpdatePage", () => {
    it("lists services sorted by name with the watched count and the check period", () => {
        renderPage(loaded([
            {name: "zeta", isEnabled: true},
            {name: "alpha", isEnabled: false},
        ]))

        const rows = screen.getAllByText(/^row /).map((el) => el.textContent)
        expect(rows).toEqual(["row alpha", "row zeta"])
        expect(screen.getByText("1 watched")).toBeInTheDocument()
        expect(screen.getByText("Checks every 5 minutes")).toBeInTheDocument()
    })

    it("shows the skeleton instead of the empty state while loading", () => {
        renderPage({isLoading: true})

        expect(screen.getByText("auto-update skeleton")).toBeInTheDocument()
        expect(screen.queryByText("No Velez app services on this node.")).not.toBeInTheDocument()
    })

    it("shows a retry-capable error state that refetches", () => {
        const {refetch} = renderPage({isError: true})

        expect(screen.getByText("Failed to load auto-update services.")).toBeInTheDocument()
        fireEvent.click(screen.getByText("Retry"))

        expect(refetch).toHaveBeenCalledTimes(1)
    })

    it("shows the empty state and opens settings when there are no services", async () => {
        renderPage(loaded([]))

        expect(screen.getByText("No Velez app services on this node.")).toBeInTheDocument()
        expect(screen.getByText("Watch a service to have it auto-upgraded.")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Open settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        expect(await dialog.findByText("75s")).toBeInTheDocument()
    })

    it("loads the current settings when the toolbar gear is clicked", async () => {
        renderPage(loaded([{name: "api"}]))

        expect(settingsService.getSettings).not.toHaveBeenCalled()
        fireEvent.click(screen.getByRole("button", {name: "Auto-update settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        expect(await dialog.findByText("75s")).toBeInTheDocument()
        expect(dialog.getByRole("switch", {name: "Enable auto-update worker"})).toBeChecked()
        expect(dialog.getByRole("switch", {name: "Enable self-upgrade"})).not.toBeChecked()
        expect(dialog.queryByRole("radio", {name: /every minor version/})).not.toBeInTheDocument()
        expect(dialog.queryByText("MON")).not.toBeInTheDocument()
        expect(dialog.getByRole("button", {name: "Save"})).toBeDisabled()
    })

    it("hides track radios until self-upgrade is enabled and reveals the moon RC option", async () => {
        renderPage(loaded([{name: "api"}]))
        fireEvent.click(screen.getByRole("button", {name: "Auto-update settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        await dialog.findByRole("switch", {name: "Enable self-upgrade"})
        expect(dialog.queryByRole("radiogroup", {name: "Self-upgrade track"})).not.toBeInTheDocument()

        fireEvent.click(dialog.getByRole("switch", {name: "Enable self-upgrade"}))

        expect(await dialog.findByRole("radio", {name: /every minor version/})).toBeChecked()
        const rc = dialog.getByRole("radio", {name: /every release candidate/})
        expect(rc.querySelector("svg")).not.toBeNull()
        expect(rc.textContent).not.toContain("MON")
    })

    it("opens CreateServiceDialog from Add service and invalidates auto-update list when dialog closes", async () => {
        const {invalidateQueries} = renderPage(loaded([]))

        const addButtons = screen.getAllByRole("button", {name: "Add service"})
        expect(addButtons.length).toBe(2)
        fireEvent.click(addButtons[0])

        expect(await screen.findByText("create service dialog")).toBeInTheDocument()
        useDialog.getState().CloseDialog()

        await waitFor(() => expect(invalidateQueries).toHaveBeenCalledWith({queryKey: AUTO_UPDATE_QUERY_KEY}))
    })

    it("saves only changed fields, keeps the dialog open while saving, and invalidates the page query", async () => {
        let finishSave!: (response: UpdateSettingsResponse) => void
        vi.mocked(settingsService.updateSettings).mockReturnValue(new Promise((resolve) => {
            finishSave = resolve
        }))
        const {invalidateQueries} = renderPage(loaded([{name: "api"}]))
        fireEvent.click(screen.getByRole("button", {name: "Auto-update settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        fireEvent.click(await dialog.findByRole("switch", {name: "Enable auto-update worker"}))
        fireEvent.click(dialog.getByText("75s"))
        fireEvent.mouseDown(screen.getByText("15m"))
        fireEvent.click(dialog.getByRole("button", {name: "Save"}))

        await waitFor(() => expect(settingsService.updateSettings).toHaveBeenCalledExactlyOnceWith({
            isAutoUpdateEnabled: false,
            autoUpdateCheckPeriodSeconds: "900",
        }))
        expect(await dialog.findByRole("button", {name: "Saving…"})).toBeDisabled()
        expect(dialog.getByRole("button", {name: "Cancel"})).toBeDisabled()

        finishSave({})

        await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
        expect(invalidateQueries).toHaveBeenCalledWith({queryKey: AUTO_UPDATE_QUERY_KEY})
    })

    it("updates the self-upgrade toggle and track independently of the worker settings", async () => {
        vi.mocked(settingsService.updateSettings).mockResolvedValue({})
        renderPage(loaded([{name: "api"}]))
        fireEvent.click(screen.getByRole("button", {name: "Auto-update settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        fireEvent.click(await dialog.findByRole("switch", {name: "Enable self-upgrade"}))
        fireEvent.click(await dialog.findByRole("radio", {name: /every patch/}))
        fireEvent.click(dialog.getByRole("button", {name: "Save"}))

        await waitFor(() => expect(settingsService.updateSettings).toHaveBeenCalledExactlyOnceWith({
            isSelfUpgradeEnabled: true,
            selfUpgradeTrack: SelfUpgradeTrack.SELF_UPGRADE_TRACK_PATCH,
        }))
        await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    })

    it("saves the major self-upgrade track", async () => {
        vi.mocked(settingsService.updateSettings).mockResolvedValue({})
        renderPage(loaded([{name: "api"}]))
        fireEvent.click(screen.getByRole("button", {name: "Auto-update settings"}))

        const dialog = within(screen.getByRole("dialog", {name: "Auto-update settings"}))
        fireEvent.click(await dialog.findByRole("switch", {name: "Enable self-upgrade"}))
        const major = await dialog.findByRole("radio", {name: /every major version/})
        expect(dialog.getByRole("radio", {name: /every minor version/})).toHaveAttribute("aria-checked", "true")
        expect(dialog.getByRole("radio", {name: /every patch/})).toBeInTheDocument()
        expect(dialog.getByRole("radio", {name: /every release candidate/})).toBeInTheDocument()
        fireEvent.click(major)
        expect(major).toHaveAttribute("aria-checked", "true")
        fireEvent.click(dialog.getByRole("button", {name: "Save"}))

        await waitFor(() => expect(settingsService.updateSettings).toHaveBeenCalledExactlyOnceWith({
            isSelfUpgradeEnabled: true,
            selfUpgradeTrack: SelfUpgradeTrack.SELF_UPGRADE_TRACK_MAJOR,
        }))
    })

    it("shows the warning banner when the worker is turned off by config", () => {
        renderPage(loaded([{name: "api"}], false))

        expect(screen.getByRole("alert")).toHaveTextContent("Auto-update worker is turned off by config")
    })

    it("hides the warning banner when the worker is running", () => {
        renderPage(loaded([{name: "api"}], true))

        expect(screen.queryByRole("alert")).not.toBeInTheDocument()
    })
})
