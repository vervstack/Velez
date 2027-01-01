interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function GrafanaScreen({onBusyChange}: Props) {
    void onBusyChange
    return <div>GrafanaScreen</div>
}
