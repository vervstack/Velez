interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function VictoriaMetricsScreen({onBusyChange}: Props) {
    void onBusyChange
    return <div>VictoriaMetricsScreen</div>
}
