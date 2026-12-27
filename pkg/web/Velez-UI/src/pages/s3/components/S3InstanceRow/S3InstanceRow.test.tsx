import {describe, expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"

import type {S3Instance} from "@/app/api/velez/s3_api.pb"
import S3InstanceRow from "@/pages/s3/components/S3InstanceRow/S3InstanceRow.tsx"

function renderRow(instance: S3Instance) {
    render(
        <MemoryRouter>
            <S3InstanceRow instance={instance} isSelected={false} onSelect={vi.fn()}/>
        </MemoryRouter>
    )
}

describe("S3InstanceRow", () => {
    it("shows the display name and keeps the instance name in the link", () => {
        renderRow({name: "s3_main", displayName: "main"})

        expect(screen.getByRole("link", {name: "main"})).toHaveAttribute("href", expect.stringContaining("s3_main"))
    })

    it("falls back to the instance name when there is no display name", () => {
        renderRow({name: "main", displayName: ""})

        expect(screen.getByRole("link", {name: "main"})).toBeInTheDocument()
    })

    it("does not render environment", () => {
        renderRow({name: "s3_main", displayName: "main", environment: "prod", region: "us-east-1"})

        expect(screen.getByText("us-east-1")).toBeInTheDocument()
        expect(screen.queryByText("prod")).not.toBeInTheDocument()
    })
})
