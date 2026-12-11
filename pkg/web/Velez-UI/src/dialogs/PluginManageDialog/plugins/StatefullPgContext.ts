export interface StatefullPgContext {
    isPortValid?: boolean;
    exposePort: boolean;
    portNumber: string;
    isRunningInContainer: boolean;
}
