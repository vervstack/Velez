interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function LokiScreen({onBusyChange}: Props) {
    void onBusyChange
    return <div>LokiScreen</div>
}
