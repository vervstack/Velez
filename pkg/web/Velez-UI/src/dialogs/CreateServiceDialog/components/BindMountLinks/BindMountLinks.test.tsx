import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import BindMountLinks from "@/dialogs/CreateServiceDialog/components/BindMountLinks/BindMountLinks.tsx"

const LINKS = [
    {
        source: "/srv/pg",
        destination: "/var/lib/postgresql/data",
        volumeName: "db_var_lib_postgresql_data",
        isKeptAsBind: false,
    },
    {source: "/srv/conf", destination: "/etc/app", volumeName: "db_etc_app", isKeptAsBind: true},
]

const SYSTEM_LINK = {
    source: "/var/run/docker.sock",
    destination: "/docker.sock",
    volumeName: "db_docker.sock",
    isKeptAsBind: true,
}

function renderLinks(links = LINKS) {
    const onVolumeNameChange = vi.fn()
    const onKeptChange = vi.fn()
    render(<BindMountLinks links={links} onVolumeNameChange={onVolumeNameChange} onKeptChange={onKeptChange}/>)
    return {onVolumeNameChange, onKeptChange}
}

describe("BindMountLinks", () => {
    it("renders container path, host path and volume name only for links converted to a volume", () => {
        renderLinks()

        expect(screen.getByText("Container path")).toBeInTheDocument()
        expect(screen.getByText("Host path")).toBeInTheDocument()
        expect(screen.getByText("Create named volume")).toBeInTheDocument()
        expect(screen.getByText("/srv/pg")).toBeInTheDocument()
        expect(screen.getByText("/var/lib/postgresql/data")).toBeInTheDocument()
        expect(screen.getAllByRole("textbox").map((input) => (input as HTMLInputElement).value))
            .toEqual(["db_var_lib_postgresql_data"])
    })

    it("reports the edited volume name against the mount target", () => {
        const {onVolumeNameChange} = renderLinks()

        fireEvent.change(screen.getAllByRole("textbox")[0], {target: {value: "custom_pg"}})

        expect(onVolumeNameChange).toHaveBeenCalledWith("/var/lib/postgresql/data", "custom_pg")
    })

    it("toggles create-volume and asks to keep the bind mount off when unchecked", () => {
        const {onKeptChange} = renderLinks()

        const checkboxes = screen.getAllByRole("checkbox")
        expect(checkboxes[0]).toBeChecked()
        expect(checkboxes[1]).not.toBeChecked()

        fireEvent.click(checkboxes[1])
        expect(onKeptChange).toHaveBeenCalledWith("/etc/app", false)
    })

    it("disables create-volume for system paths", () => {
        renderLinks([SYSTEM_LINK])

        expect(screen.getByRole("checkbox")).toBeDisabled()
        expect(screen.getByRole("checkbox")).not.toBeChecked()
        expect(screen.queryByRole("textbox")).not.toBeInTheDocument()
    })
})
