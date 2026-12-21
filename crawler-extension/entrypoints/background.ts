import { defineBackground } from 'wxt/utils/define-background'

export default defineBackground(() => {
  void chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true })
  void chrome.storage.local.setAccessLevel({ accessLevel: 'TRUSTED_CONTEXTS' })

  // A destroyed panel cannot await cleanup. Detach its debugger even on abrupt close.
  chrome.runtime.onConnect.addListener(port => {
    if (port.name !== 'scout-panel' || port.sender?.url !== chrome.runtime.getURL('sidepanel.html')) return
    let tabId: number | undefined
    port.onMessage.addListener(id => { tabId = Number.isInteger(id) ? id : undefined })
    port.onDisconnect.addListener(() => {
      if (tabId !== undefined) void chrome.debugger.detach({ tabId }).catch(() => {})
    })
  })
})
