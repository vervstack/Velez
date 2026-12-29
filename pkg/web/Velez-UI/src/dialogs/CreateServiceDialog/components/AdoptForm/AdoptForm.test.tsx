import {afterEach, describe, expect, it, vi, type Mock} from "vitest"
import {fireEvent, screen, waitFor} from "@testing-library/react"

import {renderWithPortQueries as render} from "@/testing/renderWithPortQueries.tsx"
import type {DockerContainer} from "@/app/api/velez"
import {IsStatefullModeEnabled} from "@/processes/queries/control_plane.ts"
import AdoptForm from "@/dialogs/CreateServiceDialog/components/AdoptForm/AdoptForm.tsx"
import {AdoptGroup, AdoptGroupContext} from "@/dialogs/CreateServiceDialog/hooks/AdoptGroup.ts"
import type {OnboardFormState} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {initialRoles, pickService} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"

vi.mock("@/processes/queries/control_plane.ts", () => ({IsStatefullModeEnabled: vi.fn()}))
vi.mock("@/processes/api/velez.ts", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/processes/api/velez.ts")>()),
    ListImages: vi.fn().mockResolvedValue({images: []}),
    FetchImageVersionsForImage: vi.fn().mockResolvedValue({tags: ["16"]}),
}))

const CONTAINER: DockerContainer = {
    id: "c1",
    name: "db",
    imageName: "postgres:16",
    ports: [{servicePortNumber: 5432, exposedTo: 15432}],
    mounts: [{type: "bind", source: "/srv/pg", destination: "/var/lib/postgresql/data"}],
}

interface RenderOptions {
    isClusterMode: boolean
    container?: DockerContainer
    group?: AdoptGroup
    pattern?: "generic" | "couchdb"
    initialCouchdbUsername?: string
    initialCouchdbPassword?: string
}

function renderForm({
    isClusterMode, container = CONTAINER, group, pattern = "generic",
    initialCouchdbUsername, initialCouchdbPassword,
}: RenderOptions) {
    vi.mocked(IsStatefullModeEnabled).mockReturnValue(isClusterMode)

    const onFormChange = vi.fn<(form: OnboardFormState) => void>()
    render(
        <AdoptGroupContext.Provider value={group ?? null}>
            <AdoptForm container={container} pattern={pattern}
                initialCouchdbUsername={initialCouchdbUsername} initialCouchdbPassword={initialCouchdbPassword}
                onFormChange={onFormChange}/>
        </AdoptGroupContext.Provider>
    )
    return {onFormChange}
}

function lastForm(onFormChange: Mock<(form: OnboardFormState) => void>): OnboardFormState {
    return onFormChange.mock.calls[onFormChange.mock.calls.length - 1][0]
}

function portExportCheckbox(): HTMLElement {
    const boxes = screen.getAllByRole("checkbox")
    return boxes[boxes.length - 1]
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("AdoptForm", () => {
    it("warns about a recreation and shows the port mapping table on a single-node setup", () => {
        renderForm({isClusterMode: false})

        expect(screen.getByRole("note")).toHaveTextContent("The container will be recreated")
        expect(screen.getByText("Host new")).toBeInTheDocument()
        expect(screen.getByDisplayValue("15432")).toBeInTheDocument()
        expect(screen.getByText("Export")).toBeInTheDocument()
        expect(portExportCheckbox()).toBeChecked()
    })

    it("updates the exported host port and omits unexported ports from the request", async () => {
        const {onFormChange} = renderForm({isClusterMode: false})

        fireEvent.change(screen.getByDisplayValue("15432"), {target: {value: "15433"}})
        await waitFor(() => {
            expect(lastForm(onFormChange).request?.ports?.[0])
                .toMatchObject({servicePortNumber: 5432, exposedTo: 15433})
        }, {timeout: 1500})

        fireEvent.click(portExportCheckbox())
        expect(lastForm(onFormChange).request?.ports).toEqual([])
        expect(screen.getByText("Not exported")).toBeInTheDocument()
    })

    it("notes that a container with volumes is stopped before the new one starts", () => {
        renderForm({isClusterMode: false})

        expect(screen.getByText(/Container has volumes: it is stopped/)).toBeInTheDocument()
    })

    it("reports no request when the new host port is invalid", () => {
        const {onFormChange} = renderForm({isClusterMode: false})

        fireEvent.change(screen.getByDisplayValue("15432"), {target: {value: "70000"}})

        expect(lastForm(onFormChange).request).toBeNull()
        expect(screen.getByText(/Each exported host port must be 1–65535/)).toBeInTheDocument()
    })

    it("says the container stays running and hides the port table in cluster mode", () => {
        renderForm({isClusterMode: true})

        expect(screen.getByRole("note")).toHaveTextContent("The container stays running")
        expect(screen.queryByText("Host new")).not.toBeInTheDocument()
    })

    it("hides the port options when the container publishes no host ports", () => {
        renderForm({isClusterMode: false, container: {...CONTAINER, ports: []}})

        expect(screen.queryByText("Host new")).not.toBeInTheDocument()
        expect(screen.getByText("This container publishes no ports, so no port mapping is created."))
            .toBeInTheDocument()
    })

    it("does not say the container publishes no ports when it has some", () => {
        renderForm({isClusterMode: false})

        expect(screen.queryByText(/publishes no ports/)).not.toBeInTheDocument()
    })

    it("prefills the service name and derives the link volume name from it", () => {
        renderForm({isClusterMode: true})

        expect(screen.getByText("/srv/pg")).toBeInTheDocument()
        expect(screen.getByText("/var/lib/postgresql/data")).toBeInTheDocument()
        const values = screen.getAllByRole("textbox").map((input) => (input as HTMLInputElement).value)
        expect(values).toContain("db")
        expect(values).not.toContain("db_var_lib_postgresql_data")

        fireEvent.click(screen.getByRole("checkbox"))
        expect(screen.getByDisplayValue("db_var_lib_postgresql_data")).toBeInTheDocument()
    })

    it("reports a recreation with published ports on a single-node setup", () => {
        const {onFormChange} = renderForm({isClusterMode: false})

        expect(lastForm(onFormChange)).toMatchObject({isRecreating: true, hasPublishedPorts: true})
        expect(lastForm(onFormChange).request).toMatchObject({containerId: "c1", serviceName: "db"})
    })

    it("reports no recreation in cluster mode", () => {
        const {onFormChange} = renderForm({isClusterMode: true})

        expect(lastForm(onFormChange)).toMatchObject({isRecreating: false, hasPublishedPorts: true})
    })

    it("reports no request while the service name is empty", () => {
        const {onFormChange} = renderForm({isClusterMode: true})

        fireEvent.change(screen.getByDisplayValue("db"), {target: {value: ""}})

        expect(lastForm(onFormChange).request).toBeNull()
    })

    it("shows per-container volume tables and merged ports on a single-node role change", () => {
        const group: AdoptGroup = {
            containers: [
                CONTAINER,
                {id: "c2", name: "app", imageName: "nginx:1", mounts: [{type: "bind", source: "/srv/app", destination: "/app"}]},
            ],
            originalRootId: "c1",
            roles: pickService(initialRoles("c1"), "c2"),
            serviceName: "app",
            onServiceNameChange: vi.fn(),
        }

        const {onFormChange} = renderForm({isClusterMode: false, group})

        expect(screen.getByText("Volumes — db")).toBeInTheDocument()
        expect(screen.getByText("Volumes — app")).toBeInTheDocument()
        expect(screen.getByText("Host new")).toBeInTheDocument()
        expect(lastForm(onFormChange).request).not.toBeNull()
    })

    it("sends member-tagged links and root port replacement on a single-node role change", () => {
        const group: AdoptGroup = {
            containers: [CONTAINER, {...CONTAINER, id: "c2", name: "app"}],
            originalRootId: "c1",
            roles: pickService(initialRoles("c1"), "c2"),
            serviceName: "_foo",
            onServiceNameChange: vi.fn(),
        }
        const {onFormChange} = renderForm({isClusterMode: false, group})

        expect(screen.getAllByText("/srv/pg").length).toBe(2)
        const request = lastForm(onFormChange).request
        expect(request).toMatchObject({serviceName: "_foo", replaceRootPorts: true, keepPortMapping: false})
        expect(request?.bindMountLinks).toEqual(expect.arrayContaining([
            expect.objectContaining({source: "/srv/pg", isKeptAsBind: true, containerId: "c1"}),
            expect.objectContaining({source: "/srv/pg", isKeptAsBind: true, containerId: "c2"}),
        ]))
    })

    it("lists the links of the service container and sends them in cluster mode", () => {
        const group: AdoptGroup = {
            containers: [
                CONTAINER,
                {
                    id: "c2",
                    name: "app",
                    imageName: "nginx:1",
                    mounts: [{type: "bind", source: "/srv/web", destination: "/etc/nginx"}],
                },
            ],
            originalRootId: "c1",
            roles: pickService(initialRoles("c1"), "c2"),
            serviceName: "app",
            onServiceNameChange: vi.fn(),
        }
        const {onFormChange} = renderForm({isClusterMode: true, group})

        expect(screen.getByText("/srv/web")).toBeInTheDocument()
        expect(screen.queryByText("/srv/pg")).not.toBeInTheDocument()
        expect(lastForm(onFormChange).request).toHaveProperty(
            "bindMountLinks",
            [{source: "/srv/web", isKeptAsBind: true}],
        )
    })

    it("reads and edits the service name through the group", () => {
        const onServiceNameChange = vi.fn()
        const group: AdoptGroup = {
            containers: [CONTAINER],
            originalRootId: "c1",
            roles: initialRoles("c1"),
            serviceName: "from-group",
            onServiceNameChange,
        }
        renderForm({isClusterMode: true, group})

        fireEvent.change(screen.getByDisplayValue("from-group"), {target: {value: "renamed"}})

        expect(onServiceNameChange).toHaveBeenCalledWith("renamed")
    })

    it("still reports a recreation in cluster mode when the network root is switched", () => {
        const group: AdoptGroup = {
            containers: [CONTAINER, {id: "c2", name: "app", imageName: "nginx:1"}],
            originalRootId: "c1",
            roles: {rootId: "c2"},
            serviceName: "app",
            onServiceNameChange: vi.fn(),
        }
        const {onFormChange} = renderForm({isClusterMode: true, group})

        expect(lastForm(onFormChange).isRecreating).toBe(true)
    })

    it("keeps a system path as a bind mount and sends it without a volume name", () => {
        const container: DockerContainer = {
            ...CONTAINER,
            mounts: [{type: "bind", source: "/var/run/docker.sock", destination: "/docker.sock"}],
        }
        const {onFormChange} = renderForm({isClusterMode: true, container})

        const checkbox = screen.getByRole("checkbox")
        expect(checkbox).not.toBeChecked()
        expect(checkbox).toBeDisabled()
        expect(lastForm(onFormChange).request).toHaveProperty(
            "bindMountLinks",
            [{source: "/var/run/docker.sock", isKeptAsBind: true}],
        )
    })

    it("keeps bind mounts as binds by default and links a volume once the flag is turned on", () => {
        const {onFormChange} = renderForm({isClusterMode: true})

        expect(lastForm(onFormChange).request).toHaveProperty(
            "bindMountLinks",
            [{source: "/srv/pg", isKeptAsBind: true}],
        )
        expect(screen.queryByDisplayValue("db_var_lib_postgresql_data")).not.toBeInTheDocument()

        fireEvent.click(screen.getByRole("checkbox"))
        expect(lastForm(onFormChange).request).toHaveProperty(
            "bindMountLinks",
            [{source: "/srv/pg", volumeName: "db_var_lib_postgresql_data"}],
        )

        fireEvent.click(screen.getByRole("checkbox"))
        expect(lastForm(onFormChange).request).toHaveProperty(
            "bindMountLinks",
            [{source: "/srv/pg", isKeptAsBind: true}],
        )
    })

    it("prefills couchdb admin credentials and includes them in the couchdb request", () => {
        const {onFormChange} = renderForm({
            isClusterMode: true,
            pattern: "couchdb",
            initialCouchdbUsername: "admin",
            initialCouchdbPassword: "secret-pw",
        })

        expect(screen.getByDisplayValue("admin")).toBeInTheDocument()
        expect(screen.getByDisplayValue("secret-pw")).toBeInTheDocument()
        expect(lastForm(onFormChange).request?.couchdb).toMatchObject({
            adminUsername: "admin",
            adminPassword: "secret-pw",
        })
    })

    it("sends imageName and imageTag only after the user edits image or version", async () => {
        const {onFormChange} = renderForm({isClusterMode: true})

        expect(lastForm(onFormChange).request).not.toHaveProperty("imageName")
        expect(lastForm(onFormChange).request).not.toHaveProperty("imageTag")

        fireEvent.click(screen.getAllByRole("button", {expanded: false})[0])
        fireEvent.change(await screen.findByPlaceholderText("Search Docker Hub"),
            {target: {value: "ghcr.io/org/postgres"}})
        await waitFor(() => expect(document.querySelector("[class*='CreateRow']")).not.toBeNull())
        fireEvent.mouseDown(document.querySelector("[class*='CreateRow']")!)
        await waitFor(() => expect(screen.getByText("ghcr.io/org/postgres")).toBeInTheDocument())

        fireEvent.click(screen.getAllByRole("button", {expanded: false})[1])
        fireEvent.change(await screen.findByPlaceholderText("Search tags"), {target: {value: "17.3"}})
        await waitFor(() => expect(document.querySelector("[class*='CreateRow']")).not.toBeNull())
        fireEvent.mouseDown(document.querySelector("[class*='CreateRow']")!)

        await waitFor(() => expect(lastForm(onFormChange).request).toMatchObject({
            imageName: "ghcr.io/org/postgres",
            imageTag: "17.3",
        }))
    })
    it("sends the original root as container_id with role ids and service settings when roles are split", () => {
        const group: AdoptGroup = {
            containers: [CONTAINER, {id: "ts", name: "ts", imageName: "tailscale:1"}],
            originalRootId: "c1",
            roles: {rootId: "ts", explicitServiceId: "c1"},
            serviceName: "app",
            onServiceNameChange: vi.fn(),
        }
        const service = {...CONTAINER, name: "couchdb", imageName: "couchdb:3"}

        const {onFormChange} = renderForm({isClusterMode: false, container: service, group})

        expect(lastForm(onFormChange).request).toMatchObject({
            containerId: "c1",
            rootContainerId: "ts",
            serviceContainerId: "c1",
            keepPortMapping: false,
            replaceRootPorts: true,
            ports: [{servicePortNumber: 5432, exposedTo: 15432, protocol: "tcp"}],
            bindMountLinks: [{source: "/srv/pg", isKeptAsBind: true, containerId: "c1"}],
        })
    })
})

describe("AdoptForm elevated access", () => {
    const ELEVATED: DockerContainer = {
        ...CONTAINER,
        imageName: "tailscale/tailscale:v1",
        elevatedAccess: {isPrivileged: true, capAdd: ["NET_ADMIN"]},
    }

    it("shows the carried-over chips on a single-node recreation", () => {
        renderForm({isClusterMode: false, container: ELEVATED})

        expect(screen.getByText("Privileged")).toBeInTheDocument()
        expect(screen.getByText("Cap NET_ADMIN")).toBeInTheDocument()
        expect(screen.getByText("Carried over to the new container.")).toBeInTheDocument()
    })

    it("shows neither chips nor the allow toggle when the container is not recreated", () => {
        renderForm({isClusterMode: true, container: ELEVATED})

        expect(screen.queryByText("Privileged")).not.toBeInTheDocument()
        expect(screen.queryByText("No elevated access")).not.toBeInTheDocument()
        expect(screen.queryByRole("checkbox", {name: /Allow elevated access/})).not.toBeInTheDocument()
    })

    it("says there is no elevated access for a plain container that is recreated", () => {
        renderForm({isClusterMode: false})

        expect(screen.getByText("No elevated access")).toBeInTheDocument()
        expect(screen.queryByRole("checkbox", {name: /Allow elevated access/})).not.toBeInTheDocument()
    })

    it("blocks the request until elevated access of a non-whitelisted image is allowed", () => {
        const {onFormChange} = renderForm({isClusterMode: false, container: ELEVATED})

        expect(lastForm(onFormChange).request).toBeNull()
        expect(lastForm(onFormChange).blockReason).toBe("Allow elevated access to onboard this container.")

        fireEvent.click(screen.getByRole("checkbox", {name: "Allow elevated access for tailscale/tailscale"}))

        expect(lastForm(onFormChange).blockReason).toBeUndefined()
        expect(lastForm(onFormChange).request).toMatchObject({containerId: "c1", isElevatedAccessAllowed: true})
    })

    it("neither blocks nor asks to allow when the image is whitelisted", () => {
        const {onFormChange} = renderForm({isClusterMode: false, container: {...ELEVATED, isImageWhitelisted: true}})

        expect(screen.queryByRole("checkbox", {name: /Allow elevated access/})).not.toBeInTheDocument()
        expect(lastForm(onFormChange).request).not.toBeNull()
        expect(lastForm(onFormChange).request).not.toHaveProperty("isElevatedAccessAllowed")
    })
})
