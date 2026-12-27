import {describe, expect, it} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"

import type {PgInstance} from "@/app/api/velez"
import PgInstanceRow from "@/pages/postgres/components/PgInstanceRow/PgInstanceRow.tsx"

function renderRow(instance: PgInstance) {
    render(
        <MemoryRouter>
            <PgInstanceRow instance={instance}/>
        </MemoryRouter>
    )
}

describe("PgInstanceRow", () => {
    it("shows the display name and keeps the instance name in the link", () => {
        renderRow({name: "pgaas_orders", displayName: "orders"})

        expect(screen.getByRole("link", {name: "orders"}))
            .toHaveAttribute("href", expect.stringContaining("pgaas_orders"))
    })

    it("falls back to the instance name when there is no display name", () => {
        renderRow({name: "pgaas_orders", displayName: ""})

        expect(screen.getByRole("link", {name: "pgaas_orders"})).toBeInTheDocument()
    })

    it("shows database name without environment, username, port, or credentials button", () => {
        renderRow({
            name: "pgaas_orders",
            displayName: "orders",
            environment: "prod",
            dbName: "orders_db",
            username: "pg_user",
            port: 5432,
            exposedPort: 18714,
        })

        expect(screen.getByText("orders_db")).toBeInTheDocument()
        expect(screen.queryByText("prod")).not.toBeInTheDocument()
        expect(screen.queryByText("pg_user")).not.toBeInTheDocument()
        expect(screen.queryByText(/5432/)).not.toBeInTheDocument()
        expect(screen.queryByRole("button", {name: /Credentials/i})).not.toBeInTheDocument()
    })
})
