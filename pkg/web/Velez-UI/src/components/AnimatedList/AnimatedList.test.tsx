import {describe, expect, it} from 'vitest'
import {render, screen, waitFor} from '@testing-library/react'

import AnimatedList from '@/components/AnimatedList/AnimatedList.tsx'

describe('AnimatedList', () => {
    it('keeps removed items mounted for their exit animation instead of removing them instantly', async () => {
        const {rerender} = render(
            <AnimatedList
                items={['alpha', 'beta']}
                getKey={item => item}
                renderItem={item => <span>{item}</span>}
            />,
        )

        expect(screen.getByText('beta')).toBeInTheDocument()

        rerender(
            <AnimatedList
                items={['alpha']}
                getKey={item => item}
                renderItem={item => <span>{item}</span>}
            />,
        )

        expect(screen.getByText('alpha')).toBeInTheDocument()
        expect(screen.getByText('beta')).toBeInTheDocument()

        await waitFor(() => expect(screen.queryByText('beta')).not.toBeInTheDocument(), {timeout: 2000})
    })
})
