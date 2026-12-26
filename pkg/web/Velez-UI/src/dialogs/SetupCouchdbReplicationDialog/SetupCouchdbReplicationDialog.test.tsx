import {fireEvent, render, screen} from "@testing-library/react"
import {beforeEach, describe, expect, it, vi} from "vitest"
import SetupCouchdbReplicationDialog, {
    REPLICATE_SECURITY_LABEL,
    REPLICATE_SECURITY_TOOLTIP,
} from "@/dialogs/SetupCouchdbReplicationDialog/SetupCouchdbReplicationDialog.tsx"

const mutateAsync = vi.fn()

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({CloseDialog: vi.fn()}),
}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({
    useToaster: () => ({bake: vi.fn(), catchGrpc: vi.fn()}),
}))
vi.mock("@/processes/queries/couchdb.ts", () => ({
    SetupCouchdbReplicationMutation: () => ({mutateAsync, isPending: false}),
}))

describe("SetupCouchdbReplicationDialog", () => {
    beforeEach(() => {
        mutateAsync.mockReset()
        mutateAsync.mockResolvedValue({entityId: "couchdb_obsidian-couchdb"})
    })

    it("defaults replicate security data too on with the exact tooltip and submits false when toggled off", async () => {
        const {container} = render(<SetupCouchdbReplicationDialog instanceName="obsidian-couchdb"/>)

        const checkbox = screen.getByRole("checkbox", {name: REPLICATE_SECURITY_LABEL}) as HTMLInputElement
        expect(checkbox.checked).toBe(true)
        expect(REPLICATE_SECURITY_TOOLTIP).toBe("when off - users and passwords won't be replicated. Without them you might not get access to replicated files")
        const tip = container.querySelector(`[data-tooltip-content="${REPLICATE_SECURITY_TOOLTIP}"]`)
        expect(tip).not.toBeNull()

        fireEvent.click(screen.getByRole("button", {name: "Set up replication"}))
        expect(mutateAsync).not.toHaveBeenCalled()

        const inputs = container.querySelectorAll("input")
        fireEvent.change(inputs[0], {target: {value: "http://100.64.0.9:5984"}})
        fireEvent.change(container.querySelector('input[type="password"]') as HTMLInputElement, {target: {value: "secret"}})

        fireEvent.click(checkbox)
        expect(checkbox.checked).toBe(false)

        fireEvent.click(screen.getByRole("button", {name: "Set up replication"}))
        await vi.waitFor(() => expect(mutateAsync).toHaveBeenCalledTimes(1))
        expect(mutateAsync).toHaveBeenCalledWith({
            targetInstance: "obsidian-couchdb",
            sourceUrl: "http://100.64.0.9:5984",
            sourceUsername: "admin",
            replicateSecurity: false,
            sourcePassword: "secret",
        })
    })

    it("omits password on edit when left blank and sends replicateSecurity true", async () => {
        const {container} = render(<SetupCouchdbReplicationDialog
            instanceName="obsidian-couchdb"
            initial={{configured: true, sourceUrl: "http://100.64.0.9:5984", replicateSecurity: false}}
        />)

        expect((screen.getByRole("checkbox", {name: REPLICATE_SECURITY_LABEL}) as HTMLInputElement).checked).toBe(false)
        fireEvent.click(screen.getByRole("checkbox", {name: REPLICATE_SECURITY_LABEL}))
        fireEvent.click(screen.getByRole("button", {name: "Save"}))

        await vi.waitFor(() => expect(mutateAsync).toHaveBeenCalledTimes(1))
        expect(mutateAsync.mock.calls[0][0]).not.toHaveProperty("sourcePassword")
        expect(mutateAsync).toHaveBeenCalledWith(expect.objectContaining({replicateSecurity: true}))
        expect(container.textContent).toContain("Update replication")
    })
})
