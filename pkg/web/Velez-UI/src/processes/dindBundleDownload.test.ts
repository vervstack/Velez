import {describe, expect, it} from "vitest"

import {buildDockerHostLine} from "@/processes/dindBundleDownload.ts"
import {socketPortError} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

describe("DinD connection helpers", () => {
    it("builds a connection line", () => {
        expect(buildDockerHostLine("node", 2376)).toBe(
            "DOCKER_HOST=tcp://node:2376 DOCKER_TLS_VERIFY=1 DOCKER_CERT_PATH=<cert-dir>"
        )
    })
    it("requires a valid socket port", () => {
        expect(socketPortError("", [])).toBeTruthy()
        expect(socketPortError("65536", [])).toBeTruthy()
        expect(socketPortError("2376", [])).toBe("")
    })
})
