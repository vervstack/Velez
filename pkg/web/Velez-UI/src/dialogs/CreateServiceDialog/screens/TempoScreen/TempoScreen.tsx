interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function TempoScreen({onBusyChange}: Props) {
    void onBusyChange
    return <div>TempoScreen</div>
}
