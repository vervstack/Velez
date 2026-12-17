import {expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import CouchdbPage from "./CouchdbPage.tsx"

vi.mock("@/widgets/AvailableOnboardings/AvailableOnboardings.tsx", () => ({default: () => null}))

vi.mock("@/processes/queries/couchdb.ts", () => ({
    COUCHDB_INSTANCES_QUERY_KEY: ["couchdb-instances"],
    useListCouchdbInstancesQuery: () => ({data: {instances: [{name: "couchdb_app", displayName: "app", environment: "prod", port: 5984, exposedPort: 15984, adminUsername: "admin"}]}}),
}))

it("shows the bare name, port mapping, and service link", () => {
    render(<MemoryRouter><CouchdbPage/></MemoryRouter>)
    expect(screen.getByRole("link", {name: "app"})).toHaveAttribute("href", "/service/couchdb_app")
    expect(screen.getByText("5984 → 15984")).toBeInTheDocument()
    expect(screen.getByText("prod")).toBeInTheDocument()
})
