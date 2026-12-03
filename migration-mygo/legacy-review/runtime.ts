export const Events = { On: () => () => {}, Emit: () => {} }
export const Browser = { OpenURL: async () => {} }
export const Clipboard = {
  Text: async () => '',
  GetText: async () => '',
  SetText: async () => {},
}
export const System = { Environment: async () => ({ OS: 'windows' }) }
