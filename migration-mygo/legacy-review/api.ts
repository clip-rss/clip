const service = new Proxy(
  {},
  {
    get: (_, key) => async () => {
      if (key === 'Platform') return 'windows'
      if (key === 'PreviewFeed') {
        const state = new URLSearchParams(location.search).get('state')
        if (state === 'error') throw new Error('Review feed unavailable')
        return {
          title: 'Example feed',
          url: 'https://example.com/feed',
          itemCount: 12,
          alreadyAdded: state === 'duplicate',
        }
      }
      return []
    },
  },
)
export const FeedService = service
export const ItemService = service
export const CategoryService = service
export const SettingsService = service
export const OPMLService = service
export const WebDAVConfigService = service
export const OPMLBackupService = service
export const SystemService = service
export const FontService = service
export const DockService = service
export const toApiError = String
export const openURL = () => {}
export const onItemsUpdated = () => () => {}
export const onFeedError = () => () => {}
export const onFeedRefreshing = () => () => {}
export const onNotificationOpen = () => () => {}
export const onOPMLImportProgress = () => () => {}
export const onDatabaseRestoreProgress = () => () => {}
export const onFontDownloadProgress = () => () => {}
