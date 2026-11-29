import { describe, expect, it } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import AppIcon from '@/components/common/AppIcon.vue'

describe('AppIcon', () => {
  it('renders a real icon and falls back when the image cannot load', async () => {
    const wrapper = mount(AppIcon, {
      props: { src: '/app-icons/example.png' },
    })
    expect(wrapper.find('img').exists()).toBe(true)
    await wrapper.get('img').trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.attributes('aria-hidden')).toBe('true')
    await wrapper.setProps({ src: '/app-icons/new.png' })
    expect(wrapper.find('img').exists()).toBe(true)
  })

  it('uses a neutral application fallback and a distinct collection symbol', () => {
    const app = mount(AppIcon)
    const collection = mount(AppIcon, { props: { kind: 'collection' } })
    expect(app.find('svg').exists()).toBe(true)
    expect(app.text()).toBe('')
    expect(app.find('svg').html()).not.toBe(collection.find('svg').html())
  })
})
