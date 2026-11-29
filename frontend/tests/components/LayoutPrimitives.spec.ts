import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vite-plus/test'
import SideRail from '@/components/common/SideRail.vue'
import SplitWorkspace from '@/components/common/SplitWorkspace.vue'
import RecentBookCard from '@/components/workbench/RecentBookCard.vue'
import type { RecentFile } from '@/types/workbench'

const sampleRecent: RecentFile[] = [
  {
    path: '/books/novel-a.txt',
    name: 'Novel A',
    author: 'Author A',
    genre: 'xuanhuan',
    format: 'txt',
    size: 12000,
    openedAt: '2026-11-27T12:00:00Z',
    summary: {
      encoding: 'UTF-8',
      chapters: 18,
      runes: 42000,
      diagnosticsCount: 0,
      hasErrors: false,
    },
  },
  {
    path: '/books/legacy-b.md',
    name: 'Legacy B',
    format: 'md',
    size: 24000,
    openedAt: '2026-11-27T11:00:00Z',
  },
]

describe('SplitWorkspace, SideRail & RecentBookCard primitives', () => {
  it('renders unified geometry tokens and three-part SideRail slots', () => {
    const wrapper = mount(SplitWorkspace, {
      slots: {
        default: '<div data-testid="main-pane">Main</div>',
        rail: () =>
          mount(SideRail, {
            props: { title: 'Inspector' },
            slots: {
              default: 'Body',
              footer: '<button data-testid="rail-action">Run</button>',
            },
          }).html(),
      },
    })

    expect(wrapper.classes()).toContain('px-(--layout-page-px)')
    expect(wrapper.classes()).toContain('gap-(--layout-page-gap)')
    expect(wrapper.find('[data-testid="main-pane"]').exists()).toBe(true)

    const rail = mount(SideRail, {
      props: { title: 'Config' },
      slots: {
        default: '<p>Options</p>',
        footer: '<button data-testid="rail-footer-btn">Submit</button>',
      },
    })
    expect(rail.classes()).toContain('w-(--layout-rail-width)')
    expect(rail.text()).toContain('Config')
    expect(rail.find('[data-testid="rail-footer-btn"]').exists()).toBe(true)
  })

  it('renders RecentBookCard summary metrics, active state badge, graceful absence without summary, and non-bubbling remove', async () => {
    const richCard = mount(RecentBookCard, {
      props: { file: sampleRecent[0]!, active: true },
    })
    expect(richCard.text()).toContain('Author A')
    expect(richCard.text()).toContain('玄幻')
    expect(richCard.text()).toContain('18')
    expect(richCard.text()).toContain('4.2')
    expect(richCard.text()).not.toContain('UTF-8')
    expect(richCard.text()).not.toContain('KB')
    expect(richCard.text()).not.toContain('/books/')
    expect(richCard.find('[data-testid="recent-file-Novel A"]').attributes('title')).toBe(
      '/books/novel-a.txt',
    )
    expect(richCard.find('[data-testid="recent-active-badge"]').exists()).toBe(true)

    await richCard.find('[data-testid="recent-edit-Novel A"]').trigger('click')
    expect(richCard.emitted('edit')).toEqual([[sampleRecent[0]]])
    expect(richCard.emitted('open')).toBeUndefined()

    await richCard.find('[data-testid="recent-remove-Novel A"]').trigger('click')
    expect(richCard.emitted('remove')).toEqual([['/books/novel-a.txt']])
    expect(richCard.emitted('open')).toBeUndefined()

    await richCard.find('[data-testid="recent-file-Novel A"]').trigger('click')
    expect(richCard.emitted('open')).toEqual([['/books/novel-a.txt']])

    const minimalCard = mount(RecentBookCard, {
      props: { file: sampleRecent[1]! },
    })
    expect(minimalCard.text()).toContain('Legacy B')
    expect(minimalCard.text()).toContain('KB')
    expect(minimalCard.text()).not.toContain('UTF-8')
    expect(minimalCard.find('[data-testid="recent-active-badge"]').exists()).toBe(false)
  })
})
