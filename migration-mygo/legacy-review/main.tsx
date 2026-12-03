import React from 'react'
import { createRoot } from 'react-dom/client'
import i18next from 'i18next'
import '../../frontend/src/Styles/global.css'
import '../../frontend/src/I18n'
import Layout from '../../frontend/src/Components/Layout/Layout'
import Toolbar from '../../frontend/src/Components/Toolbar/Toolbar'
import Sidebar from '../../frontend/src/Components/Sidebar/Sidebar'
import ArticleList from '../../frontend/src/Components/ArticleList/ArticleList'
import ReadingView from '../../frontend/src/Components/ReadingView/ReadingView'
import AddFeedModal from '../../frontend/src/Components/AddFeedModal/AddFeedModal'
import EditFeedModal from '../../frontend/src/Components/EditFeedModal/EditFeedModal'
import FeedInfoModal from '../../frontend/src/Components/FeedInfoModal/FeedInfoModal'
import ConfirmDialog from '../../frontend/src/Components/Sidebar/ConfirmDialog'
import readerComparison from '../reader-comparison.json'
import {
  useSidebarStore,
  useArticleStore,
  useSearchHistoryStore,
} from '../../frontend/src/Stores'

const parameters = new URLSearchParams(location.search)
const theme = parameters.get('theme') ?? 'light'
const language = parameters.get('language') ?? 'zh'
document.documentElement.className = theme === 'light' ? '' : `theme-${theme}`
await i18next.changeLanguage(language)
const noop = async () => {}
const screen = parameters.get('screen') ?? 'shell'
const categoryLoad = screen === 'category-warning' || screen === 'category-full'
const retainedUnread = screen === 'category-full' ? 100 : 80
const categorySelected = screen.startsWith('category-')
if (parameters.get('screen') === 'history') {
  useSearchHistoryStore.setState({ history: ['RSS', 'Design', '中文笔记'] })
}
useSidebarStore.setState({
  load: noop,
  categories: categorySelected
    ? [{ id: 1, name: '阅读分类', parentId: null, sortOrder: 0 } as any]
    : [],
  expanded: new Set(categorySelected ? [1] : []),
  selection: categorySelected ? { kind: 'category', id: 1 } : { kind: 'all' },
  loading: false,
  feeds: [
    {
      id: 1,
      title: '科技与设计',
      unreadCount: categoryLoad ? retainedUnread : 2,
      maxItems: categoryLoad ? 100 : 0,
      status: 'paused',
      url: 'https://review.invalid/rss',
      categoryId: categorySelected ? 1 : null,
    } as any,
    {
      id: 2,
      title: '每日阅读',
      unreadCount: categoryLoad ? 1000 : 0,
      maxItems: 0,
      status: 'paused',
      url: 'https://review.invalid/daily',
      categoryId: categoryLoad ? 1 : null,
    } as any,
  ],
})
useArticleStore.setState({
  load: noop,
  reload: noop,
  clearSearch: () => {},
  loading: screen === 'loading',
  searchActive: screen === 'search' || screen === 'empty-search',
  searchQuery: screen === 'search' || screen === 'empty-search' ? '阅读' : '',
  searchResults: [],
  filter: screen === 'empty-unread' ? 'unread' : 'all',
  sort: 'timeDesc',
  selectedItemId: null,
  items: [
    {
      id: 1,
      feedId: 1,
      title: '为阅读留一点空间',
      summary: '',
      content: '',
      fullContent: '',
      publishedAt: '',
      isRead: false,
      isStarred: false,
      note: '',
    },
    {
      id: 2,
      feedId: 1,
      title: '今天值得关注的故事',
      summary: '',
      content: '',
      fullContent: '',
      publishedAt: '',
      isRead: false,
      isStarred: false,
      note: '',
    },
  ] as any,
})
if (screen === 'search') {
  useArticleStore.setState({
    searchResults: useArticleStore.getState().items.slice(0, 1),
  })
}
if (screen === 'loading' || screen.startsWith('empty')) {
  useArticleStore.setState({ items: [] })
}
if (screen === 'summary') {
  useArticleStore.setState({
    items: useArticleStore.getState().items.map((item, index) => ({
      ...item,
      summary:
        index === 0
          ? '<p>用<strong>原生界面</strong>阅读 &amp; 保存。  RSS\n摘要中的标签不应显示，实体与多余空白应正确处理。</p>'
          : '<p><img src="https://review.invalid/image" alt="图片摘要" /></p>',
    })),
  })
}
if (screen === 'reader') {
  useSidebarStore.setState({
    feeds: [{ id: 1, title: 'Clip · 设计与技术' } as any],
  })
  useArticleStore.setState({
    selectedItemId: readerComparison.id,
    items: [readerComparison as any],
    loadingContentId: null,
    showSummary: false,
  })
}
createRoot(document.getElementById('root')!).render(
  <>
    {parameters.get('screen') === 'delete' && (
      <ConfirmDialog
        open
        onOpenChange={() => {}}
        onConfirm={() => {}}
        title={i18next.t('sidebar.deleteFeed.title')}
        description={i18next.t('sidebar.deleteFeed.description', {
          title: '科技与设计',
        })}
        confirmText={i18next.t('sidebar.deleteFeed.confirm')}
        danger
      />
    )}
    {screen === 'reader' ? (
      <div style={{ width: '100vw', height: '100vh', display: 'flex' }}>
        <ReadingView />
      </div>
    ) : <Layout
      toolbar={<Toolbar />}
      sidebar={<Sidebar />}
      list={<ArticleList />}
      reader={<ReadingView />}
    />}
    {parameters.get('screen') === 'subscription' && (
      <AddFeedModal open onOpenChange={() => {}} />
    )}
    {parameters.get('screen') === 'edit' && (
      <EditFeedModal
        open
        onOpenChange={() => {}}
        feed={
          {
            id: 1,
            title: 'Example feed',
            url: 'https://example.com/feed',
            categoryId: null,
            updateInterval: 60,
            maxItems: 100,
            status: 'paused',
          } as any
        }
      />
    )}
    {parameters.get('screen') === 'info' && (
      <FeedInfoModal
        open
        onOpenChange={() => {}}
        feed={
          {
            id: 1,
            title: '科技与设计',
            url: 'https://example.com/feed',
            link: 'https://example.com',
            description: 'Review subscription',
            status: 'paused',
            updateInterval: 60,
            maxItems: 100,
            unreadCount: 2,
            errorCount: 0,
          } as any
        }
      />
    )}
  </>,
)
document.documentElement.dataset.review = 'synthetic-legacy-components'

// Exercise the retained triggers and menu items, including the destructive
// hover state. The capture still uses the actual React/Radix components.
if (['filter-menu', 'batch-menu', 'sort-menu', 'add-menu', 'feed-menu', 'feed-menu-danger'].includes(screen)) {
  let opened = false
  const timer = setInterval(() => {
    if (!opened) {
      let trigger: HTMLElement | undefined | null
      if (screen.startsWith('feed-menu')) {
        trigger = document.querySelector<HTMLElement>('[role="treeitem"][aria-label="科技与设计"]')
        if (!trigger) return
        const bounds = trigger.getBoundingClientRect()
        trigger.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, button: 2, clientX: bounds.x + bounds.width / 2, clientY: bounds.y + bounds.height / 2 }))
      } else {
        const label = screen === 'sort-menu' ? i18next.t('sidebar.sort.title') : screen === 'add-menu' ? i18next.t('sidebar.addMenu') : '批量操作'
        trigger = screen === 'filter-menu'
          ? document.querySelector<HTMLElement>('[class*="filterButton"]')
          : document.querySelector<HTMLElement>(`button[aria-label="${label}"]`)
        if (!trigger) return
        trigger.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0, pointerType: 'mouse', ctrlKey: false }))
      }
      opened = true
    }
    const items = Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
    const item = screen === 'feed-menu-danger' ? items.find((node) => node.textContent === i18next.t('sidebar.contextMenu.delete')) : items[0]
    if (!item) return
    item.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, pointerType: 'mouse' }))
    item.focus()
    clearInterval(timer)
  }, 50)
}

if (parameters.get('screen') === 'history') {
  const timer = setInterval(() => {
    const input = document.querySelector<HTMLInputElement>('#toolbar-search')
    if (!input) return
    input.focus()
    clearInterval(timer)
  }, 50)
}

// Open the real Sidebar menu rather than mounting a substitute RenameInput.
if (parameters.get('screen') === 'inline-new') {
  let opened = false
  const timer = setInterval(() => {
    const button = document.querySelector<HTMLButtonElement>(
      `button[aria-label="${i18next.t('sidebar.addMenu')}"]`,
    )
    if (!button) return
    if (!opened) {
      button.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          pointerType: 'mouse',
        }),
      )
      opened = true
    }
    const item = Array.from(
      document.querySelectorAll<HTMLElement>('[role="menuitem"]'),
    ).find((node) => node.textContent === i18next.t('sidebar.newFolder'))
    if (!item) return
    item.click()
    clearInterval(timer)
  }, 50)
}

// Drive the retained component through its real input/detection handlers.
// Only the preview service is mocked; no component internals are modified.
if (
  parameters.get('screen') === 'subscription' &&
  parameters.get('state') &&
  parameters.get('state') !== 'idle'
) {
  const timer = setInterval(() => {
    const input = document.querySelector<HTMLInputElement>('#add-feed-url')
    if (!input) return
    clearInterval(timer)
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      'value',
    )!.set!.call(input, 'https://example.com/feed')
    input.dispatchEvent(new Event('input', { bubbles: true }))
    setTimeout(
      () =>
        (input.parentElement!.nextElementSibling as HTMLButtonElement).click(),
      0,
    )
  }, 50)
}
