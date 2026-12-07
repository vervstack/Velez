export function formatSchedule(schedule: string): string {
    const fields = schedule.trim().split(/\s+/)
    if (fields.length !== 5) return schedule
    const [minute, hour, day, month, weekday] = fields
    if (day === '*' && month === '*' && weekday === '*' && /^\d+$/.test(hour) && /^\d+$/.test(minute)) {
        const hourNumber = Number(hour)
        const minuteNumber = Number(minute)
        if (hourNumber < 24 && minuteNumber < 60) {
            return `Daily at ${hour.padStart(2, '0')}:${minute.padStart(2, '0')} UTC`
        }
    }
    if (schedule.trim() === '* * * * *') return 'Every minute (UTC)'
    return `${schedule} (UTC)`
}
