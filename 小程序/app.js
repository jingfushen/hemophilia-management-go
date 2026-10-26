App({
  globalData: {
    userInfo: null,
    patientId: null,
    token: null,
    baseUrl: 'https://your-domain.com'
  },

  onLaunch() {
    const logs = wx.getStorageSync('logs') || []
    logs.unshift(Date.now())
    wx.setStorageSync('logs', logs)

    this.checkLoginStatus()
  },

  checkLoginStatus() {
    const patientId = wx.getStorageSync('patientId')
    const token = wx.getStorageSync('token')
    
    if (patientId && token) {
      this.globalData.patientId = patientId
      this.globalData.token = token
    }
  },

  setUserInfo(userInfo) {
    this.globalData.userInfo = userInfo
    wx.setStorageSync('userInfo', userInfo)
  },

  setLoginData(patientId, token) {
    this.globalData.patientId = patientId
    this.globalData.token = token
    wx.setStorageSync('patientId', patientId)
    wx.setStorageSync('token', token)
  },

  clearLoginData() {
    this.globalData.patientId = null
    this.globalData.token = null
    this.globalData.userInfo = null
    wx.removeStorageSync('patientId')
    wx.removeStorageSync('token')
    wx.removeStorageSync('userInfo')
  }
})
