import {useState} from "react"
import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import {ProbeType} from "@/app/api/velez/velez_common.pb"

import ProbeFields, {defaultProbe, toProbe} from "./ProbeFields.tsx"

function Editor() {
    const [value, setValue] = useState(defaultProbe)
    return <><ProbeFields title="Liveness" value={value} onChange={setValue}/><output>{JSON.stringify(toProbe(value))}</output></>
}

describe("ProbeFields", () => {
    it("enables HTTP defaults and disables the probe", () => {
        render(<Editor/>)
        const toggle = screen.getByRole("switch", {name: "Liveness probe"})
        expect(toggle).not.toBeChecked()
        fireEvent.click(toggle)
        expect(toggle).toBeChecked()
        expect(screen.getByText(/intervalSecond/)).toHaveTextContent(JSON.stringify({
            intervalSecond: 5, timeoutSecond: 3, retries: 12, type: ProbeType.HTTP,
            httpTarget: {path: "/", expectedStatus: 200},
        }))
        fireEvent.click(toggle)
        expect(toggle).not.toBeChecked()
        expect(screen.queryByText(/intervalSecond/)).not.toBeInTheDocument()
    })
    it("keeps exec and TCP values in requests", () => {
        expect(toProbe({...defaultProbe, type: ProbeType.EXEC, command: "healthcheck"})).toMatchObject({
            type: ProbeType.EXEC, execTarget: {command: "healthcheck"},
        })
        expect(toProbe({...defaultProbe, type: ProbeType.TCP, port: "8080"})).toMatchObject({
            type: ProbeType.TCP, tcpTarget: {port: 8080},
        })
    })

})
