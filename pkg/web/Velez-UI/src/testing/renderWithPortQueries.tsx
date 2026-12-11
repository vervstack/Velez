import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {render as renderWithTestingLibrary} from "@testing-library/react"
import type {ReactElement} from "react"

export function renderWithPortQueries(element: ReactElement) {
    const client = new QueryClient({defaultOptions: {queries: {staleTime: Infinity, retry: false}}})
    client.setQueryData(["version"], {availablePorts: ["1:65535"]})
    for (const port of [1, 5432, 15432, 15433]) {
        client.setQueryData(["portAvailability", port], {available: true})
    }
    function Wrapper({children}: {children: React.ReactNode}) {
        return <QueryClientProvider client={client}>{children}</QueryClientProvider>
    }
    return renderWithTestingLibrary(element, {wrapper: Wrapper})
}
