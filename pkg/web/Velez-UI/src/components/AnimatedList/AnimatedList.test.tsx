import {describe, expect, it} from 'vitest'
import {render, screen, waitFor} from '@testing-library/react'
import cls from '@/components/AnimatedList/AnimatedList.module.css'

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
    it('applies a per-item className function to the motion wrapper', () => {
        const {container} = render(
            <AnimatedList
                items={['wide', 'normal']}
                getKey={item => item}
                itemClassName={item => item === 'wide' ? 'wide-row' : undefined}
                renderItem={item => <span>{item}</span>}
            />,
        )

        const wideWrapper = screen.getByText('wide').parentElement
        const normalWrapper = screen.getByText('normal').parentElement
        expect(wideWrapper).toHaveClass('wide-row', cls.item)
        expect(normalWrapper).not.toHaveClass('wide-row')
        expect(container.firstElementChild).toHaveClass(cls.root)
    })
})
