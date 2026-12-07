import { ref, watch } from 'vue'

const TEA_THEME_KEY = 'dujiao_theme'

// TokenX 风格只做暗色：主题恒定 dark，保留 useTheme 返回签名以免调用方报错。
// localStorage 仍记录，仅为兼容旧数据，不参与任何分支。
const theme = ref<'dark'>('dark')

const applyTheme = () => {
    document.documentElement.classList.add('dark')
    localStorage.setItem(TEA_THEME_KEY, 'dark')
}

watch(theme, () => {
    applyTheme()
}, { immediate: true })

export const useTheme = () => {
    // 主题开关已移除；保留空实现避免调用方改动。
    const toggleTheme = () => {}

    return {
        theme,
        toggleTheme
    }
}