import {existsSync, readFileSync} from "node:fs"
import {resolve} from "node:path"
import {describe, expect, it} from "vitest"

import CouchdbIcon from "@/components/base/icons/CouchdbIcon.tsx"
import DindIcon from "@/components/base/icons/DindIcon.tsx"
import ServiceIcon from "@/components/base/icons/ServiceIcon.tsx"
import WebServerIcon from "@/components/base/icons/WebServerIcon.tsx"
import {PRODUCT_CARDS} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import {
    AAS_HERO_ICON_KINDS,
    AAS_HERO_ICONS,
    PRODUCT_SCREEN_HERO_ICONS,
    SERVICE_LABEL_HERO_ICONS,
    resolveServiceHeroIcon,
} from "@/widgets/service/ServiceHero/serviceHeroIcons.tsx"

function backendServiceLabels(): string[] {
    const candidates = [
        resolve(process.cwd(), "internal/domain/service_labels.go"),
        resolve(process.cwd(), "../../../internal/domain/service_labels.go"),
    ]
    const sourcePath = candidates.find((candidate) => existsSync(candidate))
    if (!sourcePath) throw new Error(`service_labels.go not found in ${candidates.join(", ")}`)
    const source = readFileSync(sourcePath, "utf8")
    return [...source.matchAll(/^\s*LabelService\w+\s*=\s*"([^"]+)"/gm)].map((match) => match[1])
}

describe("service hero icon coverage", () => {
    it("assigns an icon to every backend LabelService* and nothing stale", () => {
        const labels = backendServiceLabels()
        expect(labels.length).toBeGreaterThanOrEqual(12)

        for (const label of labels) {
            expect(SERVICE_LABEL_HERO_ICONS[label], `missing hero icon for label ${label}`).toBeTruthy()
        }
        expect(Object.keys(SERVICE_LABEL_HERO_ICONS).sort()).toEqual([...labels].sort())
    })

    it("assigns an icon component to every supported AAS kind", () => {
        for (const kind of AAS_HERO_ICON_KINDS) {
            expect(AAS_HERO_ICONS[kind]).toBeTypeOf("function")
        }
    })

    it("keeps picker card icons and non-generic AAS hero icons aligned", () => {
        for (const card of PRODUCT_CARDS) {
            expect(card.icon, `picker icon mismatch for ${card.screen}`).toBe(PRODUCT_SCREEN_HERO_ICONS[card.screen])
            if (card.screen !== "generic") {
                expect(card.icon, `generic fallback icon used for AAS ${card.screen}`).not.toBe(ServiceIcon)
            }
        }
    })

    it("resolves custom-named DinD and CouchDB/WebServer icons without initials fallback", () => {
        expect(resolveServiceHeroIcon({labels: ["service-dind"], serviceName: "builder"})).toBe(DindIcon)
        expect(resolveServiceHeroIcon({serviceType: "WebServer"})).toBe(WebServerIcon)
        expect(resolveServiceHeroIcon({serviceType: "CouchDB"})).toBe(CouchdbIcon)
        expect(resolveServiceHeroIcon({labels: [], serviceName: "my-app"})).toBe(ServiceIcon)
    })
})
