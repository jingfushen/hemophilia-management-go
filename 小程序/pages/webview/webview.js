const app = getApp()

const PAGE_URLS = {
  message: '/患者留言/patient_dashboard.html',
  register: '/患者留言/patient_login.html',
  profile: '/患者个人信息/profile_mobile.html',
  activity: '/患者注射与活性动态/activity_mobile.html',
  calculator: '/半衰期计算器/half_life_mobile.html',
  ai: '/血友病专用AI/index.html'
}

Page({
  data: {
    url: ''
  },

  onLoad(options) {
    const type = options.type || 'message'
    const patientId = wx.getStorageSync('patientId')
    const token = wx.getStorageSync('token')
    
    let pagePath = PAGE_URLS[type] || PAGE_URLS.message
    
    let url = app.globalData.baseUrl + pagePath
    
    if (patientId) {
      url += `?patient_id=${patientId}`
      if (token) {
        url += `&token=${token}`
      }
    }
    
    this.setData({ url })
    
    const titles = {
      message: '患者留言',
      register: '患者注册',
      profile: '个人信息',
      activity: '注射记录',
      calculator: '半衰期计算',
      ai: 'AI助手'
    }
    
    wx.setNavigationBarTitle({
      title: titles[type] || '加载中...'
    })
  },

  onMessage(e) {
    console.log('收到H5消息:', e.detail)
    
    if (e.detail.data) {
      const data = e.detail.data[e.detail.data.length - 1]
      
      if (data.action === 'login') {
        wx.setStorageSync('patientId', data.patientId)
        wx.setStorageSync('token', data.token)
        app.globalData.patientId = data.patientId
        app.globalData.token = data.token
      }
      
      if (data.action === 'logout') {
        wx.removeStorageSync('patientId')
        wx.removeStorageSync('token')
        app.globalData.patientId = null
        app.globalData.token = null
      }
      
      if (data.action === 'navigateBack') {
        wx.navigateBack()
      }
    }
  },

  onError(e) {
    console.error('WebView加载错误:', e.detail)
    wx.showToast({
      title: '页面加载失败',
      icon: 'none'
    })
  }
})
