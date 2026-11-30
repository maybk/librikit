import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vite-plus/test'
import SideRail from '@/components/common/SideRail.vue'
import SplitWorkspace from '@/components/common/SplitWorkspace.vue'
import BookCard from '@/components/workbench/BookCard.vue'
import type { BookSummary } from '@/types/workbench'

const sampleBooks: BookSummary[] = [
  {
    id: 'book-a',
    revision: 3,
    name: 'Novel A',
    author: 'Author A',
    genre: 'xuanhuan',
    format: 'txt',
    encoding: 'UTF-8',
    chapters: 18,
    trashedChapters: 2,
    runes: 42000,
    bytes: 120000,
    editedChapters: 3,
    diagnosticsCount: 0,
    hasErrors: false,
    originPath: '/books/novel-a.txt',
    createdAt: '2026-11-27T10:00:00Z',
    updatedAt: '2026-11-27T12:00:00Z',
    lastOpenedAt: '2026-11-27T12:00:00Z',
  },
  {
    id: 'book-b',
    revision: 1,
    name: 'Legacy B',
    format: 'md',
    encoding: 'UTF-8',
    chapters: 0,
    trashedChapters: 0,
    runes: 0,
    bytes: 24000,
    editedChapters: 0,
    diagnosticsCount: 2,
    hasErrors: true,
    createdAt: '2026-11-27T10:00:00Z',
    updatedAt: '2026-11-27T11:00:00Z',
    lastOpenedAt: '2026-11-27T11:00:00Z',
  },
]

describe('SplitWorkspace, SideRail & BookCard primitives', () => {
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

  it('renders BookCard summary metrics, edited/trash badges, active state badge, and non-bubbling actions', async () => {
    const richCard = mount(BookCard, {
      props: { book: sampleBooks[0]!, active: true },
    })
    expect(richCard.text()).toContain('Author A')
    expect(richCard.text()).toContain('玄幻')
    expect(richCard.text()).toContain('18')
    expect(richCard.text()).toContain('4.2')
    expect(richCard.text()).toContain('3')
    expect(richCard.text()).toContain('2')
    expect(richCard.text()).not.toContain('UTF-8')
    expect(richCard.text()).not.toContain('/books/')
    expect(richCard.find('[data-testid="book-card-Novel A"]').attributes('title')).toBe(
      '/books/novel-a.txt',
    )
    expect(richCard.find('[data-testid="book-active-badge"]').exists()).toBe(true)

    await richCard.find('[data-testid="book-edit-Novel A"]').trigger('click')
    expect(richCard.emitted('edit')).toEqual([[sampleBooks[0]]])
    expect(richCard.emitted('open')).toBeUndefined()

    await richCard.find('[data-testid="book-delete-Novel A"]').trigger('click')
    expect(richCard.emitted('delete')).toEqual([[sampleBooks[0]]])
    expect(richCard.emitted('open')).toBeUndefined()

    await richCard.find('[data-testid="book-card-Novel A"]').trigger('click')
    expect(richCard.emitted('open')).toEqual([['book-a']])

    const minimalCard = mount(BookCard, {
      props: { book: sampleBooks[1]! },
    })
    expect(minimalCard.text()).toContain('Legacy B')
    expect(minimalCard.text()).toContain('KB')
    expect(minimalCard.find('[data-testid="book-active-badge"]').exists()).toBe(false)
  })
})
