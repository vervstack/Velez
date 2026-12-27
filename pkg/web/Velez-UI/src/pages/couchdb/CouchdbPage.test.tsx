import {expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import CouchdbPage from "./CouchdbPage.tsx"

vi.mock("@/widgets/AvailableOnboardings/AvailableOnboardings.tsx", () => ({default: () => null}))

vi.mock("@/processes/queries/couchdb.ts", () => ({
    COUCHDB_INSTANCES_QUERY_KEY: ["couchdb-instances"],
    useListCouchdbInstancesQuery: () => ({data: {instances: [{name: "couchdb_app", displayName: "app", status: "running", environment: "prod", port: 5984, exposedPort: 15984, adminUsername: "admin"}]}}),
}))

it("shows the bare name, status, and service link without environment, port, or admin user", () => {
    render(<MemoryRouter><CouchdbPage/></MemoryRouter>)
    expect(screen.getByRole("link", {name: "app"})).toHaveAttribute("href", "/service/couchdb_app")
    expect(screen.getByText("running")).toBeInTheDocument()
    expect(screen.queryByText("5984 → 15984")).not.toBeInTheDocument()
    expect(screen.queryByText("prod")).not.toBeInTheDocument()
    expect(screen.queryByText("admin")).not.toBeInTheDocument()
})
