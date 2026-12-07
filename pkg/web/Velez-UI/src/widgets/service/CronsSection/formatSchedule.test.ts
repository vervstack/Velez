import {describe, expect, it} from 'vitest'
import {formatSchedule} from './formatSchedule'

describe('formatSchedule', () => {
    it('formats common schedules in UTC', () => {
        expect(formatSchedule('0 3 * * *')).toBe('Daily at 03:00 UTC')
        expect(formatSchedule('* * * * *')).toBe('Every minute (UTC)')
    })

    it('retains expressions without a common description', () => {
        expect(formatSchedule('*/5 * * * 1-5')).toBe('*/5 * * * 1-5 (UTC)')
    })
})
