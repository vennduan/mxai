import { ref, watch } from 'vue'

const TEA_THEME_KEY = 'dujiao_theme'

type Theme = 'light' | 'dark'

const getSavedTheme = (): Theme | null => {
    return localStorage.getItem(TEA_THEME_KEY) as Theme | null
}

// MXAI 默认深色「void」主题;系统偏好仅在用户未设置过时作为参考
const theme = ref<Theme>(getSavedTheme() || 'dark')

const applyTheme = (newTheme: Theme) => {
    const root = document.documentElement
    if (newTheme === 'dark') {
        root.classList.add('dark')
    } else {
        root.classList.remove('dark')
    }
    localStorage.setItem(TEA_THEME_KEY, newTheme)
}

// Watch for changes and apply
watch(theme, (newVal) => {
    applyTheme(newVal)
}, { immediate: true })

export const useTheme = () => {
    const toggleTheme = () => {
        theme.value = theme.value === 'dark' ? 'light' : 'dark'
    }

    return {
        theme,
        toggleTheme
    }
}
