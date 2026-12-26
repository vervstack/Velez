import {render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"
import CouchdbReplicationSection from "@/widgets/service/CouchdbConnectionSection/components/CouchdbReplicationSection.tsx"

let mockStatus: Record<string, unknown> = {configured: false}

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({OpenDialog: vi.fn(), CloseDialog: vi.fn()}),
}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({
    useToaster: () => ({bake: vi.fn(), catchGrpc: vi.fn()}),
}))
vi.mock("@/processes/queries/couchdb.ts", () => ({
    useCouchdbReplicationStatusQuery: () => ({data: mockStatus, isLoading: false, isError: false, refetch: vi.fn()}),
    DeleteCouchdbReplicationMutation: () => ({mutateAsync: vi.fn(), isPending: false}),
}))

describe("CouchdbReplicationSection", () => {
    it("offers setup when not configured", () => {
        mockStatus = {configured: false}
        render(<CouchdbReplicationSection serviceName="couchdb_rf"/>)
        expect(screen.getByRole("button", {name: "Set up replication"})).toBeInTheDocument()
    })

    it("shows per-database counts and security column when configured", () => {
        mockStatus = {
            configured: true,
            sourceUrl: "http://100.64.0.9:5984",
            replicateSecurity: true,
            inSync: true,
            databases: [
                {name: "notes", sourceDocCount: "10", targetDocCount: "10", replicationConfigured: true, replicationState: "triggered", securityInSync: true},
                {name: "_users", sourceDocCount: "3", targetDocCount: "3", replicationConfigured: true, replicationState: "triggered", securityInSync: true},
            ],
        }
        render(<CouchdbReplicationSection serviceName="obsidian-couchdb"/>)
        expect(screen.getByText("http://100.64.0.9:5984")).toBeInTheDocument()
        expect(screen.getByText("notes")).toBeInTheDocument()
        expect(screen.getByText("In sync")).toBeInTheDocument()
        expect(screen.getByRole("button", {name: "Stop replication"})).toBeInTheDocument()
    })
})
