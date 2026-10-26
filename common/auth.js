/**
 * 登录状态管理工具（安全增强版）
 * 支持：会话过期、API认证头、自动刷新、统一登出
 */

const AuthManager = {
    // 存储键名
    STORAGE_KEYS: {
        CURRENT_USER: 'currentUser',
        LOGIN_TYPE: 'loginType',
        LOGIN_TIME: 'loginTime',
        SESSION_EXPIRE: 'sessionExpire',   // 过期时间戳
        AUTH_TOKEN: 'authToken',
        LEGACY_TOKEN: 'token'
    },

    // 配置。没有服务端 expires_at 时也只保守地缓存一天，不能把本地
    // 记忆当成服务端 token 的实际有效期。
    FALLBACK_SESSION_MS: 24 * 60 * 60 * 1000,
    WARNING_BEFORE_EXPIRE: 30 * 60 * 1000,   // 提前30分钟提醒

    /**
     * 存储登录用户信息（带时间戳）
     * @param {Object} userInfo - 用户信息对象
     * @param {string} loginType - 'patient' 或 'doctor'
     * @param {string|number} token - 服务端返回的 Bearer token
     * @param {string|number|Date} expiresAt - 服务端返回的 token 到期时间
     */
    setCurrentUser(userInfo, loginType, token, expiresAt) {
        const now = Date.now();
        const normalizedUser = Object.assign({}, userInfo || {});
        const resolvedToken = this.normalizeToken(token || normalizedUser.token);
        const resolvedExpiresAt = expiresAt !== undefined
            ? expiresAt
            : normalizedUser.expires_at;
        delete normalizedUser.token;
        delete normalizedUser.expires_at;
        localStorage.setItem(this.STORAGE_KEYS.CURRENT_USER, JSON.stringify(normalizedUser));
        localStorage.setItem(this.STORAGE_KEYS.LOGIN_TYPE, loginType || 'patient');
        localStorage.setItem(this.STORAGE_KEYS.LOGIN_TIME, now.toString());
        if (!resolvedToken) {
            localStorage.removeItem(this.STORAGE_KEYS.AUTH_TOKEN);
            localStorage.removeItem(this.STORAGE_KEYS.LEGACY_TOKEN);
            localStorage.removeItem(this.STORAGE_KEYS.SESSION_EXPIRE);
            return;
        }

        localStorage.setItem(this.STORAGE_KEYS.AUTH_TOKEN, resolvedToken);
        // Keep the old key for pages embedded by the mini-program.
        localStorage.setItem(this.STORAGE_KEYS.LEGACY_TOKEN, resolvedToken);

        const sessionExpire = this.resolveSessionExpiry(resolvedExpiresAt, resolvedToken, now);
        if (sessionExpire) {
            localStorage.setItem(this.STORAGE_KEYS.SESSION_EXPIRE, sessionExpire.toString());
        } else {
            localStorage.removeItem(this.STORAGE_KEYS.SESSION_EXPIRE);
        }
    },

    normalizeToken(token) {
        if (token === null || token === undefined) return '';
        return String(token).trim();
    },

    /**
     * 将服务端常见的 Unix 秒、Unix 毫秒或 RFC3339 时间统一为毫秒。
     */
    parseExpiry(value) {
        if (value instanceof Date) {
            const time = value.getTime();
            return Number.isFinite(time) && time > 0 ? time : null;
        }

        if (typeof value === 'number' && Number.isFinite(value)) {
            if (value <= 0) return null;
            return value < 100000000000 ? value * 1000 : value;
        }

        if (typeof value !== 'string') return null;
        const text = value.trim();
        if (!text) return null;
        if (/^\d+(?:\.\d+)?$/.test(text)) {
            return this.parseExpiry(Number(text));
        }

        const parsed = Date.parse(text);
        return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
    },

    /**
     * 仅用于客户端 UX/保守过期提示；服务端仍会验证签名和 exp。
     */
    getTokenExpiry(token) {
        const parts = this.normalizeToken(token).split('.');
        if (parts.length < 2) return null;

        try {
            const encoded = parts[1].replace(/-/g, '+').replace(/_/g, '/');
            const padded = encoded + '='.repeat((4 - encoded.length % 4) % 4);
            let payloadText = null;
            if (typeof atob === 'function') {
                payloadText = atob(padded);
            } else if (typeof Buffer !== 'undefined') {
                payloadText = Buffer.from(padded, 'base64').toString('utf8');
            }
            if (!payloadText) return null;

            const payload = JSON.parse(payloadText);
            const expiryMillis = this.parseExpiry(payload.exp_ms);
            return expiryMillis || this.parseExpiry(payload.exp);
        } catch (e) {
            return null;
        }
    },

    resolveSessionExpiry(expiresAt, token, baseTime) {
        const explicitExpiry = this.parseExpiry(expiresAt);
        if (explicitExpiry) return explicitExpiry;

        const start = Number.isFinite(baseTime) ? baseTime : Date.now();
        const conservativeExpiry = start + this.FALLBACK_SESSION_MS;
        const tokenExpiry = this.getTokenExpiry(token);
        return tokenExpiry ? Math.min(tokenExpiry, conservativeExpiry) : conservativeExpiry;
    },

    getStoredExpiry() {
        return this.parseExpiry(localStorage.getItem(this.STORAGE_KEYS.SESSION_EXPIRE));
    },

    /**
     * 获取当前访问令牌。令牌单独存储，避免把凭据混入页面展示用的用户对象。
     */
    getToken() {
        return this.normalizeToken(
            localStorage.getItem(this.STORAGE_KEYS.AUTH_TOKEN)
                || localStorage.getItem(this.STORAGE_KEYS.LEGACY_TOKEN)
                || ''
        );
    },

    /**
     * 获取当前登录用户信息
     * @returns {Object|null} 用户信息对象或null（过期返回null）
     */
    getCurrentUser() {
        if (!this.isLoggedIn()) return null;
        const userStr = localStorage.getItem(this.STORAGE_KEYS.CURRENT_USER);
        try {
            return JSON.parse(userStr);
        } catch (e) {
            this.logout();
            return null;
        }
    },

    /**
     * 获取登录类型
     */
    getLoginType() {
        return localStorage.getItem(this.STORAGE_KEYS.LOGIN_TYPE) || 'patient';
    },

    /**
     * 检查是否已登录（含过期检查）
     * @returns {boolean}
     */
    isLoggedIn() {
        const userStr = localStorage.getItem(this.STORAGE_KEYS.CURRENT_USER);
        const token = this.getToken();
        if (!userStr || !token) {
            this.logout();
            return false;
        }

        // 检查服务端 token 到期时间；旧会话若缺少本地记录，只能依据登录时
        // 间做一次不超过 24 小时的保守回退，不能在每次检查时重新续期。
        const now = Date.now();
        let sessionExpire = this.getStoredExpiry();
        if (!sessionExpire) {
            const loginTime = this.parseExpiry(localStorage.getItem(this.STORAGE_KEYS.LOGIN_TIME));
            if (!loginTime) {
                this.logout();
                return false;
            }
            sessionExpire = this.resolveSessionExpiry(undefined, token, loginTime);
            if (!sessionExpire) {
                this.logout();
                return false;
            }
            localStorage.setItem(this.STORAGE_KEYS.SESSION_EXPIRE, sessionExpire.toString());
        }

        // JWT payload 只作为客户端上限；真正的权限判断始终由服务端完成。
        const tokenExpire = this.getTokenExpiry(token);
        if (tokenExpire && tokenExpire < sessionExpire) {
            sessionExpire = tokenExpire;
            localStorage.setItem(this.STORAGE_KEYS.SESSION_EXPIRE, sessionExpire.toString());
        }
        if (now >= sessionExpire) {
            this.logout();
            return false;
        }

        // 验证用户数据完整性
        try {
            const user = JSON.parse(userStr);
            if (!user || !user.id || !user.phone) {
                this.logout();
                return false;
            }
        } catch (e) {
            this.logout();
            return false;
        }

        return true;
    },

    /**
     * 获取剩余会话时间（毫秒）
     */
    getRemainingTime() {
        const sessionExpire = this.getStoredExpiry();
        if (!sessionExpire) return 0;
        const tokenExpire = this.getTokenExpiry(this.getToken());
        const effectiveExpire = tokenExpire ? Math.min(sessionExpire, tokenExpire) : sessionExpire;
        return Math.max(0, effectiveExpire - Date.now());
    },

    /**
     * 获取剩余时间的人类可读格式
     */
    getRemainingTimeText() {
        const ms = this.getRemainingTime();
        if (ms <= 0) return '已过期';
        const minutes = Math.floor(ms / 60000);
        if (minutes >= 60) {
            const hours = Math.floor(minutes / 60);
            const mins = minutes % 60;
            return hours + '小时' + mins + '分钟';
        }
        return minutes + '分钟';
    },

    /**
     * 刷新会话（续期）
     */
    refreshSession() {
        const token = this.getToken();
        if (!token) {
            this.logout();
            return false;
        }

        if (!this.isLoggedIn()) return false;

        const now = Date.now();
        let sessionExpire = this.getStoredExpiry();
        const tokenExpire = this.getTokenExpiry(token);
        if (tokenExpire) sessionExpire = Math.min(sessionExpire, tokenExpire);
        if (!sessionExpire || now >= sessionExpire) {
            this.logout();
            return false;
        }

        // token 没有续期接口时，刷新本地活动时间不能改变服务端 expiry。
        localStorage.setItem(this.STORAGE_KEYS.LOGIN_TIME, now.toString());
        localStorage.setItem(this.STORAGE_KEYS.SESSION_EXPIRE, sessionExpire.toString());
        return true;
    },

    /**
     * 退出登录（清除所有认证数据）
     */
    logout() {
        localStorage.removeItem(this.STORAGE_KEYS.CURRENT_USER);
        localStorage.removeItem(this.STORAGE_KEYS.LOGIN_TYPE);
        localStorage.removeItem(this.STORAGE_KEYS.LOGIN_TIME);
        localStorage.removeItem(this.STORAGE_KEYS.SESSION_EXPIRE);
        localStorage.removeItem(this.STORAGE_KEYS.AUTH_TOKEN);
        localStorage.removeItem(this.STORAGE_KEYS.LEGACY_TOKEN);
    },

    /**
     * 重定向到登录页面
     */
    redirectToLogin(reason) {
        const currentUrl = encodeURIComponent(window.location.href);
        let loginPage;
        const loginType = this.getLoginType();
        // 根据当前登录类型跳转到对应登录页
        if (loginType === 'doctor') {
            loginPage = '../医生查看留言/doctor_login.html';
        } else if (loginType === 'admin') {
            loginPage = '../管理员/admin_login.html';
        } else {
            loginPage = '../患者留言/patient_login.html';
        }
        if (reason) {
            alert(reason);
        }
        window.location.href = loginPage + '?redirect=' + currentUrl;
    },

    /**
     * 检查登录状态，未登录或过期则跳转
     * @returns {boolean}
     */
    requireAuth() {
        if (!this.isLoggedIn()) {
            this.redirectToLogin('登录已过期，请重新登录');
            return false;
        }
        return true;
    },

    /**
     * 为 fetch 请求附加认证头
     * @param {Object} headers - 可选的已有 headers
     * @returns {Object} 增强后的 headers
     */
    getAuthHeaders(headers) {
        const h = {};
        if (headers) {
            if (typeof Headers !== 'undefined' && headers instanceof Headers) {
                headers.forEach((value, key) => { h[key] = value; });
            } else {
                Object.assign(h, headers);
            }
        }
        const user = this.getCurrentUser();
        const token = this.getToken();
        if (token) {
            h.Authorization = 'Bearer ' + token;
        }
        if (user) {
            h['X-Login-Type'] = this.getLoginType();
            h['X-User-Id'] = user.id.toString();
            h['X-Login-Time'] = localStorage.getItem(this.STORAGE_KEYS.LOGIN_TIME) || '';
        }
        return h;
    },

    /**
     * 安全的 fetch 封装（自动带认证头 + 处理401）
     * @param {string} url
     * @param {Object} options - fetch 选项
     * @returns {Promise<Response>}
     */
    async authFetch(url, options) {
        if (!this.isLoggedIn()) {
            this.redirectToLogin('登录已过期，请重新登录');
            return Promise.reject(new Error('未登录'));
        }

        const opts = Object.assign({}, options || {}, {
            headers: this.getAuthHeaders(options ? options.headers : {})
        });

        const response = await fetch(url, opts);

        // 处理 401 - 会话过期
        if (response.status === 401) {
            this.logout();
            this.redirectToLogin('登录已过期，请重新登录');
            return Promise.reject(new Error('会话过期'));
        }

        return response;
    },

    /**
     * 启动会话过期监听
     * @param {Function} onWarning - 即将过期回调
     * @param {Function} onExpired - 已过期回调
     */
    startSessionMonitor(onWarning, onExpired) {
        const checkInterval = 60 * 1000; // 每分钟检查一次

        setInterval(() => {
            const remaining = this.getRemainingTime();

            if (remaining <= 0) {
                if (typeof onExpired === 'function') onExpired();
                else this.redirectToLogin('登录已过期，请重新登录');
            } else if (remaining <= this.WARNING_BEFORE_EXPIRE) {
                if (typeof onWarning === 'function') {
                    onWarning(this.getRemainingTimeText());
                }
            }
        }, checkInterval);

        // 用户有任何操作时自动续期（可选，防止操作中断）
        const renewEvents = ['click', 'keydown', 'scroll', 'touchstart'];
        let renewTimer = null;
        const renewDebounce = () => {
            clearTimeout(renewTimer);
            renewTimer = setTimeout(() => {
                if (this.isLoggedIn()) {
                    this.refreshSession();
                }
            }, 5000);
        };
        renewEvents.forEach(event => {
            document.addEventListener(event, renewDebounce, { passive: true });
        });
    },

    /**
     * 生成 CSRF Token
     */
    generateCsrfToken() {
        const array = new Uint8Array(32);
        crypto.getRandomValues(array);
        return Array.from(array, b => b.toString(16).padStart(2, '0')).join('');
    },

    /**
     * 对删除等敏感操作进行二次确认
     * @param {string} message - 确认消息
     * @returns {boolean}
     */
    confirmSensitiveAction(message) {
        return confirm(message || '确定要执行此操作吗？此操作可能不可撤销。');
    }
};

// 导出
if (typeof module !== 'undefined' && module.exports) {
    module.exports = AuthManager;
}
