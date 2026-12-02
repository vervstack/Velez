import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import RegistryScreen from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/RegistryScreen.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"
import {useListServicesQuery} from "@/processes/queries/services.ts"
import {CreateRegistryInstanceMutation} from "@/processes/queries/registry_instances.ts"
import {useListS3InstancesQuery} from "@/processes/queries/s3.ts"
import Button from "@/components/base/Button.tsx"

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({useDialog: vi.fn()}))
vi.mock("@/processes/queries/control_plane.ts", () => ({ListEnvironmentsQuery: vi.fn()}))
vi.mock("@/processes/queries/services.ts", () => ({useListServicesQuery: vi.fn()}))
vi.mock("@/processes/queries/registry_instances.ts", () => ({
    CreateRegistryInstanceMutation: vi.fn(),
    REGISTRY_INSTANCES_QUERY_KEY: ["registry-instances"],
}))
vi.mock("@/processes/queries/s3.ts", () => ({useListS3InstancesQuery: vi.fn()}))
vi.mock(
    "@/dialogs/CreateServiceDialog/screens/RegistryScreen/components/RegistryDeployProgressScreen/RegistryDeployProgressScreen.tsx",
    () => ({
        default: vi.fn(({start, onBack}: { start(): Promise<unknown>, onBack(): void }) => (
            <>
                <span>progress screen</span>
                <Button onClick={() => void start()}>start task</Button>
                <Button onClick={onBack}>back to form</Button>
            </>
        )),
    }),
)

type RegistryMutation = ReturnType<typeof CreateRegistryInstanceMutation>

function renderScreen() {
    const CloseDialog = vi.fn()
    vi.mocked(useDialog).mockReturnValue(
        {CloseDialog} as Partial<ReturnType<typeof useDialog>> as ReturnType<typeof useDialog>
    )
    vi.mocked(ListEnvironmentsQuery).mockReturnValue(
        {data: {environments: []}} as Partial<ReturnType<typeof ListEnvironmentsQuery>> as
            ReturnType<typeof ListEnvironmentsQuery>
    )
    vi.mocked(useListServicesQuery).mockReturnValue(
        {data: {services: []}} as Partial<ReturnType<typeof useListServicesQuery>> as
            ReturnType<typeof useListServicesQuery>
    )
    vi.mocked(useListS3InstancesQuery).mockReturnValue(
        {data: {instances: [{name: "s3-main"}]}} as Partial<ReturnType<typeof useListS3InstancesQuery>> as
            ReturnType<typeof useListS3InstancesQuery>
    )
    const mutateAsync = vi.fn<RegistryMutation["mutateAsync"]>().mockResolvedValue({
        entityId: "my-registry",
        action: "create_registry_instance",
    })
    vi.mocked(CreateRegistryInstanceMutation).mockReturnValue(
        {mutateAsync, isPending: false} as Partial<RegistryMutation> as RegistryMutation
    )

    const onBusyChange = vi.fn()
    render(<RegistryScreen onBusyChange={onBusyChange}/>)
    return {mutateAsync, CloseDialog, onBusyChange}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("RegistryScreen", () => {
    it("disables Create until a name is entered", () => {
        renderScreen()

        expect(screen.getByText("Create")).toBeDisabled()

        fireEvent.change(screen.getByRole("textbox"), {target: {value: "my-registry"}})

        expect(screen.getByText("Create")).not.toBeDisabled()
    })

    it("does not enable the UI sidecar by default", () => {
        renderScreen()

        const enableUiLabel = screen.getByText("Enable UI")
        const enableUiCheckbox = enableUiLabel.parentElement?.querySelector("input[type='checkbox']")

        expect(enableUiCheckbox).not.toBeChecked()
    })

    it("swaps to the progress screen and starts the create request when Create is clicked", () => {
        renderScreen()

        fireEvent.change(screen.getByRole("textbox"), {target: {value: "my-registry"}})
        fireEvent.click(screen.getByText("Create"))

        expect(screen.getByText("progress screen")).toBeInTheDocument()
        expect(screen.queryByRole("button", {name: "Create"})).not.toBeInTheDocument()
    })

    it("requests automatic assignment when the exposed port is whitespace", () => {
        const {mutateAsync} = renderScreen()
        fireEvent.change(screen.getByRole("textbox"), {target: {value: "my-registry"}})
        fireEvent.click(screen.getByRole("checkbox", {name: "Expose port"}))

        const port = screen.getByRole("textbox", {name: "Port"})
        const create = screen.getByRole("button", {name: "Create"})
        fireEvent.change(port, {target: {value: "65536"}})

        expect(port).toBeInvalid()
        expect(create).toBeDisabled()

        fireEvent.change(port, {target: {value: "  "}})
        expect(port).toHaveAccessibleDescription("Automatically assigned")
        expect(create).toBeEnabled()
        fireEvent.click(create)
        fireEvent.click(screen.getByRole("button", {name: "start task"}))

        expect(mutateAsync).toHaveBeenCalledOnce()
        expect(mutateAsync.mock.calls[0][0].exposeToPort).toBeUndefined()
    })

    it("shows the name error and keeps Create disabled when the name is invalid", () => {
        renderScreen()

        fireEvent.change(screen.getAllByRole("textbox")[0], {target: {value: "My Registry"}})

        expect(screen.getByRole("alert")).toHaveTextContent("Instance name must be 2-32 characters")
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })

    it("shows the form again with the name still filled when the progress screen goes back", () => {
        renderScreen()

        fireEvent.change(screen.getAllByRole("textbox")[0], {target: {value: "my-registry"}})
        fireEvent.click(screen.getByRole("button", {name: "Create"}))
        fireEvent.click(screen.getByRole("button", {name: "back to form"}))

        expect(screen.getAllByRole("textbox")[0]).toHaveValue("my-registry")
        expect(screen.getByRole("button", {name: "Create"})).toBeEnabled()
    })

    it("defaults to local volume storage and hides the S3 fields", () => {
        renderScreen()

        expect(screen.getByText("Local volume").parentElement).toHaveTextContent("✓")
        expect(screen.queryByText("Bucket (optional)")).not.toBeInTheDocument()
    })

    it("shows the S3 instance picker and bucket field when S3 instance is chosen", () => {
        renderScreen()

        fireEvent.click(screen.getByText("S3 instance"))

        expect(screen.getAllByText("S3 instance")).toHaveLength(2)
        expect(screen.getByText("Bucket (optional)")).toBeInTheDocument()
    })

    it("keeps Create disabled until an S3 instance is picked when S3 storage is chosen", () => {
        renderScreen()

        fireEvent.change(screen.getAllByRole("textbox")[0], {target: {value: "my-registry"}})
        expect(screen.getByRole("button", {name: "Create"})).toBeEnabled()

        fireEvent.click(screen.getByText("S3 instance"))

        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })
})
