import {describe, expect, it} from "vitest"

import {createVcnSidecarPorts} from "@/processes/api/haproxy.ts"
import {PortProtocol} from "@/app/api/velez/velez_common.pb"

describe("VCN sidecar publication requests", () => {
    it("omits all port mappings when exposure is off", () => {
        expect(createVcnSidecarPorts(false)).toEqual([])
    })

    it("requests automatic allocation without a host or listener port", () => {
        expect(createVcnSidecarPorts(true)).toEqual([{
            servicePortNumber: 0,
            exposedTo: undefined,
            protocol: PortProtocol.tcp,
        }])
    })

    it("uses the explicit port for both listener and host publication", () => {
        expect(createVcnSidecarPorts(true, 15432)).toEqual([{
            servicePortNumber: 15432,
            exposedTo: 15432,
            protocol: PortProtocol.tcp,
        }])
    })
})
