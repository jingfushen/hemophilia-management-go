const app = getApp()
const SESSION_EXPIRE_KEY = 'sessionExpire'
const LOGIN_TIME_KEY = 'loginTime'
const FALLBACK_SESSION_MS = 24 * 60 * 60 * 1000

function parseExpiry(value) {
  if (typeof value === 'number' && Number.isFinite(value)) {
    if (value <= 0) return null
    return value < 100000000000 ? value * 1000 : value
  }

  if (typeof value !== 'string') return null
  const text = value.trim()
  if (!text) return null
  if (/^\d+(?:\.\d+)?$/.test(text)) return parseExpiry(Number(text))

  const parsed = Date.parse(text)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : null
}

// Token payload is only a client-side UX hint. Server-side signature and
// expiry validation remains authoritative.
function getTokenExpiry(token) {
  const parts = String(token || '').trim().split('.')
  if (parts.length < 2) return null

  try {
    const encoded = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = encoded + '='.repeat((4 - encoded.length % 4) % 4)
    let payloadText = ''
    if (typeof atob === 'function') {
      payloadText = atob(padded)
    } else if (wx.base64ToArrayBuffer) {
      const bytes = new Uint8Array(wx.base64ToArrayBuffer(padded))
      payloadText = String.fromCharCode.apply(null, bytes)
    }
    if (!payloadText) return null

    const payload = JSON.parse(payloadText)
    return parseExpiry(payload.exp_ms) || parseExpiry(payload.exp)
  } catch (e) {
    return null
  }
}

function resolveSessionExpiry(expiresAt, token, baseTime) {
  const explicitExpiry = parseExpiry(expiresAt)
  if (explicitExpiry) return explicitExpiry

  const start = Number.isFinite(baseTime) ? baseTime : Date.now()
  const conservativeExpiry = start + FALLBACK_SESSION_MS
  const tokenExpiry = getTokenExpiry(token)
  return tokenExpiry ? Math.min(tokenExpiry, conservativeExpiry) : conservativeExpiry
}

function clearStoredSession() {
  wx.removeStorageSync('patientId')
  wx.removeStorageSync('token')
  wx.removeStorageSync('userInfo')
  wx.removeStorageSync(SESSION_EXPIRE_KEY)
  wx.removeStorageSync(LOGIN_TIME_KEY)
  app.globalData.patientId = null
  app.globalData.token = null
}

Page({
  data: {
    isLoggedIn: false,
    loading: false,
    idCard: '',
    password: '',
    patientId: '',
    userInfo: {}
  },

  onLoad() {
    this.checkLoginStatus()
  },

  onShow() {
    this.checkLoginStatus()
  },

  checkLoginStatus() {
    const patientId = wx.getStorageSync('patientId')
    const token = wx.getStorageSync('token')
    const userInfo = wx.getStorageSync('userInfo')
    let sessionExpire = parseExpiry(wx.getStorageSync(SESSION_EXPIRE_KEY))

    // Existing sessions created before expiry storage was introduced may still
    // be recovered once from their login time, with a hard 24-hour ceiling.
    if (!sessionExpire && token) {
      const loginTime = parseExpiry(wx.getStorageSync(LOGIN_TIME_KEY))
      if (loginTime) sessionExpire = resolveSessionExpiry(undefined, token, loginTime)
    }
    const tokenExpire = getTokenExpiry(token)
    if (sessionExpire && tokenExpire) sessionExpire = Math.min(sessionExpire, tokenExpire)

    if (patientId && token && sessionExpire && Date.now() < sessionExpire) {
      wx.setStorageSync(SESSION_EXPIRE_KEY, sessionExpire)
      this.setData({
        isLoggedIn: true,
        patientId: patientId,
        userInfo: userInfo || {}
      })
      app.globalData.patientId = patientId
      app.globalData.token = token
    } else {
      clearStoredSession()
      this.setData({
        isLoggedIn: false,
        patientId: '',
        userInfo: {}
      })
    }
  },

  onIdCardInput(e) {
    this.setData({ idCard: e.detail.value })
  },

  onPasswordInput(e) {
    this.setData({ password: e.detail.value })
  },

  handleLogin() {
    const { idCard, password } = this.data
    
    if (!idCard) {
      wx.showToast({ title: '请输入身份证号', icon: 'none' })
      return
    }
    if (!password) {
      wx.showToast({ title: '请输入密码', icon: 'none' })
      return
    }

    this.setData({ loading: true })

    wx.request({
      url: app.globalData.baseUrl + '/api/patient_login.php',
      method: 'POST',
      data: {
        id_card: idCard,
        password: password
      },
      success: (res) => {
        if (res.statusCode === 401) {
          clearStoredSession()
          this.setData({
            isLoggedIn: false,
            patientId: '',
            userInfo: {}
          })
          wx.showToast({ title: '登录已过期，请重新登录', icon: 'none' })
          return
        }

        if (res.data.success) {
          // Go and legacy PHP endpoints both return { success, data }, while
          // older PHP deployments may put these fields at the top level.
          const payload = res.data.data || res.data
          const patientId = payload.patient_id || payload.id
          const token = payload.token || res.data.token || ''
          const userInfo = payload.patient || payload
          const expiresAt = payload.expires_at || res.data.expires_at
          const sessionExpire = resolveSessionExpiry(expiresAt, token, Date.now())

          if (!patientId || !token || !sessionExpire || Date.now() >= sessionExpire) {
            clearStoredSession()
            wx.showToast({ title: '登录响应无有效会话', icon: 'none' })
            return
          }

          wx.setStorageSync('patientId', patientId)
          wx.setStorageSync('token', token)
          wx.setStorageSync('userInfo', userInfo)
          wx.setStorageSync(SESSION_EXPIRE_KEY, sessionExpire)
          wx.setStorageSync(LOGIN_TIME_KEY, Date.now())
          
          app.globalData.patientId = patientId
          app.globalData.token = token

          this.setData({
            isLoggedIn: true,
            patientId: patientId,
            userInfo: userInfo
          })

          wx.showToast({ title: '登录成功', icon: 'success' })
        } else {
          wx.showToast({ title: res.data.message || '登录失败', icon: 'none' })
        }
      },
      fail: () => {
        wx.showToast({ title: '网络错误，请重试', icon: 'none' })
      },
      complete: () => {
        this.setData({ loading: false })
      }
    })
  },

  handleLogout() {
    wx.showModal({
      title: '提示',
      content: '确定要退出登录吗？',
      success: (res) => {
        if (res.confirm) {
          clearStoredSession()

          this.setData({
            isLoggedIn: false,
            patientId: '',
            userInfo: {}
          })

          wx.showToast({ title: '已退出登录', icon: 'success' })
        }
      }
    })
  },

  goToRegister() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=register'
    })
  },

  goToMessage() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=message'
    })
  },

  goToProfile() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=profile'
    })
  },

  goToActivity() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=activity'
    })
  },

  goToCalculator() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=calculator'
    })
  },

  goToAI() {
    wx.navigateTo({
      url: '/pages/webview/webview?type=ai'
    })
  }
})
